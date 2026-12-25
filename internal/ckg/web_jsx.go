package ckg

import (
	"context"
	"os"
	"regexp"
	"strings"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// React components in the graph's web picture.
//
// A component styles its elements through className and the stylesheets it
// imports (import './App.css'), where a page has a class attribute and a
// <link>. The same relations follow:
//
//	file     -imports->   stylesheet   import './App.css' (a change to the
//	                                    sheet parses the component again)
//	element  -styled_by-> rule         "<rel>::.class", "<rel>::#id"
//
// Only the classes and ids a rule of an imported sheet styles become
// elements: a utility-class component (Tailwind) would otherwise add a symbol
// per utility, none of them styled by anything the graph can see.

// isJSXHost reports the files whose JSX may carry className.
func isJSXHost(ext string) bool {
	switch ext {
	case ".jsx", ".tsx", ".js", ".ts":
		return true
	}
	return false
}

var (
	cssClassName     = regexp.MustCompile(`^-?[_a-zA-Z][_a-zA-Z0-9-]*$`)
	templateSubstExp = regexp.MustCompile(`\$\{[^}]*\}`)
)

// jsxStyles is what a component says of its styling: the stylesheets it
// imports, and the names in its className and id attributes.
type jsxStyles struct {
	sheets []jsxSheet
	names  []jsxName
}

type jsxSheet struct{ rel, abs, root string }

type jsxName struct {
	key  string // ".class" or "#id"
	line int
}

// gatherJSXStyles reads them from the component's tree.
func gatherJSXStyles(fc *fileCtx, root *sitter.Node) jsxStyles {
	var out jsxStyles
	fc.walkTree(root, func(n, _ *sitter.Node) {
		if n.Type() != "import_statement" {
			return
		}
		src := n.ChildByFieldName("source")
		if src == nil {
			return
		}
		spec := unquoteJS(src.Content(fc.src))
		if !strings.HasSuffix(strings.ToLower(spec), ".css") || !strings.HasPrefix(spec, ".") && !strings.HasPrefix(spec, "/") {
			return // a package's stylesheet is not the workspace's
		}
		if r, abs := localRef(fc.rootDir, fc.filePath, spec); r != "" {
			out.sheets = append(out.sheets, jsxSheet{rel: r, abs: abs, root: fc.rootDir})
		}
	})
	if len(out.sheets) == 0 {
		return out
	}
	// The words of an attribute are those anywhere in its value, so also those
	// of an element in it; of two such attributes of a kind, one in the other,
	// the outer one has them all.
	var attrs [][]jsxName
	open := map[string]int{}            // ".", "#" → the attribute of attrs being read
	opened := map[*sitter.Node]string{} // its value → its kind
	fc.read.Walk(root, func(n, parent *sitter.Node) bool {
		if kind := jsxAttrKind(n, parent, fc.src); kind != "" {
			if _, inside := open[kind]; !inside {
				open[kind], opened[n] = len(attrs), kind
				attrs = append(attrs, []jsxName{{line: int(parent.StartPoint().Row) + 1}})
			}
		}
		if len(open) == 0 {
			return true
		}
		for _, name := range jsxStrings(fc, n) {
			for kind, i := range open {
				fc.read.Keep(len(name) + nodeSize)
				attrs[i] = append(attrs[i], jsxName{key: kind + name, line: attrs[i][0].line})
			}
		}
		return true
	}, func(n *sitter.Node) {
		if kind, ok := opened[n]; ok {
			delete(open, kind)
		}
	})
	for _, names := range attrs {
		out.names = append(out.names, names[1:]...)
	}
	return out
}

// jsxAttrKind is "." when n is the value of a className, "#" of an id.
func jsxAttrKind(n, parent *sitter.Node, src []byte) string {
	if parent == nil || parent.Type() != "jsx_attribute" {
		return ""
	}
	if value := parent.NamedChild(1); value == nil || !value.Equal(n) {
		return ""
	}
	switch parent.NamedChild(0).Content(src) {
	case "className", "class":
		return "."
	case "id":
		return "#"
	}
	return ""
}

// links returns the elements and relations of the component's styling. It
// parses the stylesheets, so the component's own tree is closed by now.
func (s jsxStyles) links(ctx context.Context, fileFQN string) (_ []Node, _ []Edge, err error) {
	if len(s.sheets) == 0 {
		return nil, nil, nil
	}
	defer func() { err = withSheets(err, true) }()
	var edges []Edge
	var rules []cssRule
	for _, sheet := range s.sheets {
		edges = append(edges, Edge{SourceFQN: fileFQN, TargetFQN: sheet.rel, Relation: "imports"})
		real, _, err := fsutil.ResolveInWorkspace(sheet.root, sheet.abs)
		if err != nil {
			continue
		}
		if data, err := os.ReadFile(real); err == nil {
			if rules, err = addRules(ctx, rules, linkedRules(ctx, sheet.rel, data)); err != nil {
				return nil, nil, err
			}
		}
	}

	// What the rules style, by name.
	styledBy := map[string][]string{} // ".class" / "#id" → rule FQNs
	for _, r := range rules {
		for _, t := range r.targets {
			if t.id != "" {
				styledBy["#"+t.id] = append(styledBy["#"+t.id], r.fqn)
			}
			for _, c := range t.classes {
				styledBy["."+c] = append(styledBy["."+c], r.fqn)
			}
		}
	}

	var nodes []Node
	seen := map[string]bool{}
	for _, n := range s.names {
		targets, styled := styledBy[n.key]
		if !styled || seen[n.key] {
			continue
		}
		seen[n.key] = true
		fqn := fileFQN + "::" + n.key
		nodes = append(nodes, Node{FQN: fqn, ShortName: n.key, Kind: "element", LineStart: n.line, LineEnd: n.line})
		if err := keepNames(ctx, fqn, n.key); err != nil {
			return nil, nil, err
		}
		for _, rule := range targets {
			edges = append(edges, Edge{SourceFQN: fqn, TargetFQN: rule, Relation: "styled_by"})
			if err := keepNames(ctx, rule); err != nil {
				return nil, nil, err
			}
		}
	}
	return nodes, dedupeEdges(edges), nil
}

// jsxStrings returns the names a string literal in an attribute's value spells
// out, wherever it sits in it — "a b", {"a"}, {clsx("a", on && "b")},
// {`a ${x}`}.
func jsxStrings(fc *fileCtx, n *sitter.Node) []string {
	var text string
	switch n.Type() {
	case "string":
		text = unquoteJS(n.Content(fc.src))
	case "template_string":
		// One in another is read with that one too.
		if !fc.read.Step(int(n.EndByte()-n.StartByte()) / 16) {
			return nil
		}
		text = templateSubstExp.ReplaceAllString(strings.Trim(n.Content(fc.src), "`"), " ")
	default:
		return nil
	}
	var out []string
	for _, w := range strings.Fields(text) {
		if cssClassName.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

func unquoteJS(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		switch s[0] {
		case '"', '\'', '`':
			if s[len(s)-1] == s[0] {
				return s[1 : len(s)-1]
			}
		}
	}
	return s
}
