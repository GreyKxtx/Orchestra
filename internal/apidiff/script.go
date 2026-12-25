package apidiff

import (
	"bytes"
	"context"
	"path"
	"regexp"
	"strings"
	"time"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/ckg"
)

// Parse makes a tree of a script. It is the only place where this package
// parses with tree-sitter, whose parser and readers end the whole program on a
// script that is nested deep enough. Whoever has one that does not puts it
// here, once, before the first use.
var Parse = func(ctx context.Context, lang *sitter.Language, src []byte) (*sitter.Tree, error) {
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)
	return p.ParseCtx(ctx, nil, src)
}

const mostParsing = 10 * time.Second

var (
	someRoute = regexp.MustCompile("\\.\\s*(?:get|post|put|patch|delete|all)\\s*\\(\\s*[\"'`]/")
	aTypedef  = regexp.MustCompile(`\}[ \t]+([A-Za-z_$][\w$]*)[ \t]*(?:\*/|\r?\n)`) // where a "@typedef {…} Name" ends
	aRouter   = regexp.MustCompile(`(?i)^(?:app|server|fastify|routes?|\w*router)$`)
	scriptExt = map[string]string{".mts": ".ts", ".cts": ".ts", ".mjs": ".js", ".cjs": ".js"}
	sameParts = map[string]bool{"Array": true, "ReadonlyArray": true, "Promise": true, "Partial": true, "Required": true, "Readonly": true, "Set": true, "NonNullable": true}
)

// scriptFile reads the exported types of TypeScript, and routes.
type scriptFile struct {
	*builder
	src      []byte
	exported map[string]bool     // names a list gives out as they are
	aliases  map[string][]string // and under others
	out      bool                // the type that is read is exported
	above    []string            // the kinds of the nodes around the one walk is at
}

func (b *builder) script(src []byte) string {
	if b.family == plainJS && bytes.Contains(src, []byte("@typedef")) {
		for _, m := range aTypedef.FindAllSubmatch(src, -1) {
			b.link(TypeScript, string(m[1]), "?typedef") // its fields are not read
		}
	}
	routes := someRoute.Match(src)
	if !routes && (b.family == plainJS || !bytes.Contains(src, []byte("export"))) {
		return ""
	}
	ext := strings.ToLower(path.Ext(b.file))
	if other := scriptExt[ext]; other != "" {
		ext = other
	}
	ctx, cancel := context.WithTimeout(context.Background(), mostParsing)
	defer cancel()
	tree, err := Parse(ctx, ckg.SitterLanguageFor(ext), src)
	if err != nil || tree == nil {
		return whyBroken
	}
	defer tree.Close()
	root := tree.RootNode()
	f := scriptFile{builder: b, src: src, exported: map[string]bool{}, aliases: map[string][]string{}}
	if b.family == script {
		f.walk(root, f.lists)
	}
	f.walk(root, func(n *sitter.Node) bool {
		if n.Type() == "call_expression" {
			f.route(n)
		}
		return b.family != script || f.declared(n)
	})
	if root.HasError() {
		return whyInPart
	}
	return ""
}

// walk goes through a tree without recursion; enter says whether to look inside.
func (f *scriptFile) walk(root *sitter.Node, enter func(*sitter.Node) bool) {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	f.above = nil
	for f.spend(1) {
		n := c.CurrentNode()
		if enter(n) && c.GoToFirstChild() {
			f.above = append(f.above, n.Type())
			continue
		}
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return
			}
			f.above = f.above[:len(f.above)-1]
		}
	}
}

func (f *scriptFile) children(n *sitter.Node, each func(*sitter.Node)) {
	if n == nil {
		return
	}
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	for ok := c.GoToFirstChild(); ok && f.spend(1); ok = c.GoToNextSibling() {
		if child := c.CurrentNode(); child.IsNamed() && child.Type() != "comment" {
			each(child)
		}
	}
}

func (f *scriptFile) text(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	s := string(f.src[n.StartByte():min(n.EndByte(), n.StartByte()+2*longName)])
	if t := n.Type(); (t == "string" || t == "template_string") && len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}

func line(n *sitter.Node) int { return int(n.StartPoint().Row) + 1 }

// lists reads "export { A, B as C }".
func (f *scriptFile) lists(n *sitter.Node) bool {
	switch n.Type() {
	case "program", "internal_module", "statement_block", "expression_statement":
		return true
	case "export_statement":
	default:
		return false
	}
	from := n.ChildByFieldName("source") != nil
	f.children(n, func(list *sitter.Node) {
		if list.Type() != "export_clause" {
			return
		}
		f.children(list, func(one *sitter.Node) {
			name, as := f.text(one.ChildByFieldName("name")), f.text(one.ChildByFieldName("alias"))
			if as == "" {
				as = name
			}
			if name == "" || !f.fits(name) || !f.fits(as) {
				return
			}
			// Whether it is a type may be told in another file only.
			f.s.quiet[key(TypeScript, as)] = true
			f.link(TypeScript, as, name)
			switch {
			case from:
			case as == name:
				f.exported[name] = true
			default:
				f.aliases[name] = append(f.aliases[name], as)
			}
		})
	})
	return true
}

// declared reads one type; false when it is looked at whole.
func (f *scriptFile) declared(n *sitter.Node) bool {
	kind := n.Type()
	switch kind {
	case "interface_declaration", "type_alias_declaration", "enum_declaration", "class_declaration", "abstract_class_declaration":
	case "variable_declarator":
		value := n.ChildByFieldName("value")
		for range mostDeep {
			if value == nil || value.Type() != "as_expression" && value.Type() != "satisfies_expression" {
				break
			}
			value = value.NamedChild(0)
		}
		if value != nil && (value.Type() == "number" || value.Type() == "string") {
			f.number(f.text(n.ChildByFieldName("name")), f.text(value))
		}
		return true
	default:
		return true
	}
	name := f.text(n.ChildByFieldName("name"))
	if name == "" || !f.fits(name) {
		return true
	}
	at := len(f.above) - 1
	if at > 0 && f.above[at] == "ambient_declaration" {
		at--
	}
	f.out = at >= 0 && f.above[at] == "export_statement" || f.exported[name]
	f.s.types[key(TypeScript, name)] = true
	f.name(name, line(n))
	for _, as := range f.aliases[name] {
		f.add(TypeScript, as, line(n))
	}
	switch kind {
	case "type_alias_declaration":
		f.fields(name, n.ChildByFieldName("value"), 0)
	case "enum_declaration":
		f.children(n.ChildByFieldName("body"), func(v *sitter.Node) {
			if v.Type() == "enum_assignment" {
				v = v.ChildByFieldName("name")
			}
			if v != nil {
				f.name(name+"."+f.text(v), line(v))
			}
		})
	default:
		f.children(n, func(part *sitter.Node) {
			switch part.Type() {
			case "extends_type_clause":
				f.children(part, func(t *sitter.Node) { f.fields(name, t, 0) })
			case "class_heritage":
				f.children(part, func(t *sitter.Node) {
					if from := t.ChildByFieldName("value"); t.Type() == "extends_clause" && from != nil {
						f.link(TypeScript, name, lastName(f.text(from)))
					}
				})
			case "interface_body", "object_type", "class_body":
				f.fields(name, part, 0)
			}
		})
	}
	return kind == "class_declaration" || kind == "abstract_class_declaration" // there is code in it
}

func lastName(s string) string {
	if s = s[strings.LastIndexByte(s, '.')+1:]; s == "" {
		return "?"
	}
	return s
}

// name keeps a name of the type that is read, exported or not.
func (f *scriptFile) name(name string, line int) bool {
	if f.out {
		return f.add(TypeScript, name, line)
	}
	if !f.fits(name) {
		return false
	}
	f.s.hidden[key(TypeScript, name)] = true
	return true
}

// fields reads what a type is made of.
func (f *scriptFile) fields(prefix string, n *sitter.Node, deep int) {
	if n == nil || !f.spend(1) {
		return
	}
	if deep > mostDeep {
		f.why = whyDeep
		return
	}
	switch n.Type() {
	case "object_type", "interface_body", "class_body", "intersection_type", "union_type", "parenthesized_type", "array_type", "readonly_type", "type_annotation", "type_arguments":
		f.children(n, func(part *sitter.Node) { f.fields(prefix, part, deep+1) })
	case "property_signature", "method_signature", "public_field_definition", "method_definition", "abstract_method_signature":
		f.field(prefix, n, deep)
	case "type_identifier":
		f.link(TypeScript, prefix, f.text(n))
	case "nested_type_identifier":
		f.link(TypeScript, prefix, lastName(f.text(n)))
	case "generic_type":
		name := lastName(f.text(n.ChildByFieldName("name")))
		if sameParts[name] {
			f.fields(prefix, n.ChildByFieldName("type_arguments"), deep+1)
			return
		}
		f.link(TypeScript, prefix, name)
	case "conditional_type", "lookup_type", "index_type_query", "type_query", "template_literal_type", "index_signature", "infer_type":
		// What fields come out of it is not told here.
		text := f.text(n)
		f.link(TypeScript, prefix, "?"+text[:min(len(text), 100)])
	}
}

func (f *scriptFile) field(prefix string, n *sitter.Node, deep int) {
	named := n.ChildByFieldName("name")
	if named == nil || named.Type() == "private_property_identifier" || named.Type() == "computed_property_name" || f.closed(n) {
		return
	}
	name := f.text(named)
	if name == "constructor" {
		f.children(n.ChildByFieldName("parameters"), func(p *sitter.Node) {
			if first := p.NamedChild(0); first != nil && first.Type() == "accessibility_modifier" && !f.closed(p) {
				f.name(prefix+"."+f.text(p.ChildByFieldName("pattern")), line(p))
			}
		})
		return
	}
	if n.Type() == "method_definition" || n.Type() == "abstract_method_signature" {
		return // it is called inside the program
	}
	if name = prefix + "." + name; f.name(name, line(n)) {
		f.fields(name, n.ChildByFieldName("type"), deep+1)
	}
}

func (f *scriptFile) closed(n *sitter.Node) bool {
	first := n.NamedChild(0)
	return first != nil && first.Type() == "accessibility_modifier" && f.text(first) != "public"
}

// route reads app.get("/path", …).
func (f *scriptFile) route(n *sitter.Node) {
	of, args := n.ChildByFieldName("function"), n.ChildByFieldName("arguments")
	if of == nil || args == nil || of.Type() != "member_expression" {
		return
	}
	path := args.NamedChild(0)
	if path == nil || args.NamedChild(1) == nil || path.Type() != "string" && path.Type() != "template_string" ||
		!aRouter.MatchString(lastName(f.text(of.ChildByFieldName("object")))) {
		return
	}
	verb := f.text(of.ChildByFieldName("property"))
	switch verb {
	case "get", "post", "put", "patch", "delete":
		verb = strings.ToUpper(verb)
	case "all":
		verb = ""
	default:
		return
	}
	if p := f.text(path); strings.HasPrefix(p, "/") && !strings.Contains(p, "${") {
		f.addRoute(verb, p, line(path))
	}
}
