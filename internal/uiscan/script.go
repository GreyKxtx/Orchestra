package uiscan

import (
	"context"
	"html"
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

const (
	mostParsing = 10 * time.Second

	whyNotParsed = "it cannot be parsed"
	whyInPart    = "a part of it cannot be parsed"
)

// script parses a file; why is set when that is not possible.
func script(ctx context.Context, file string, src []byte) (tree *sitter.Tree, why string) {
	if len(src) > mostBytes {
		return nil, whyLarge
	}
	lang := ckg.SitterLanguageFor(strings.ToLower(path.Ext(file)))
	if lang == nil {
		return nil, whyNotParsed
	}
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, mostParsing)
	defer cancel()
	tree, err := Parse(ctx, lang, src)
	if outer.Err() != nil {
		if tree != nil {
			tree.Close()
		}
		return nil, whyOver
	}
	if err != nil || tree == nil {
		return nil, whyNotParsed
	}
	return tree, ""
}

// walk goes through a tree without recursion. enter says whether to look
// inside a node; leave is called for each one that was entered.
func walk(root *sitter.Node, enter func(*sitter.Node) bool, leave func()) {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	for {
		if enter(c.CurrentNode()) && c.GoToFirstChild() {
			continue
		}
		leave()
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return
			}
			leave()
		}
	}
}

// children gives the parts of a node that have a name, one by one.
func children(n *sitter.Node, each func(*sitter.Node)) {
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	for ok := c.GoToFirstChild(); ok; ok = c.GoToNextSibling() {
		if child := c.CurrentNode(); child.IsNamed() && child.Type() != "comment" {
			each(child)
		}
	}
}

func lineOf(n *sitter.Node) int { return int(n.StartPoint().Row) + 1 }

type mark struct {
	typ    string
	opened bool // an element
}

type scriptReader struct {
	src   []byte
	page  page
	open  []int  // the elements that are open; -1 for "<>"
	marks []mark // the nodes that were entered
	icons map[string]bool
}

// readScript takes the elements out of a script with JSX.
func readScript(root *sitter.Node, src []byte) *page {
	r := &scriptReader{src: src, icons: map[string]bool{}}
	walk(root, r.enter, func() {
		if r.marks[len(r.marks)-1].opened {
			r.open = r.open[:len(r.open)-1]
		}
		r.marks = r.marks[:len(r.marks)-1]
	})
	return &r.page
}

var fromIcons = regexp.MustCompile(`(?i)icon|lucide|feather`)

func (r *scriptReader) text(n *sitter.Node) string {
	return string(r.src[n.StartByte():min(n.EndByte(), n.StartByte()+4*longSubject)])
}

// top is the element that is open, nil when there is none.
func (r *scriptReader) top() *element {
	if n := len(r.open); n > 0 && r.open[n-1] >= 0 {
		return &r.page.elements[r.open[n-1]]
	}
	return nil
}

func (r *scriptReader) enter(n *sitter.Node) bool {
	opened, inside, typ := false, true, n.Type()
	switch typ {
	case "import_statement":
		if from := n.ChildByFieldName("source"); from != nil && fromIcons.MatchString(r.text(from)) {
			r.imported(n)
		}
		inside = false
	case "jsx_element", "jsx_self_closing_element", "jsx_fragment":
		opened = true
		r.element(n)
	case "jsx_attribute":
		if e := r.top(); e != nil {
			r.attribute(e, n)
		}
	case "jsx_text":
		if e := r.top(); e != nil {
			r.words(e, n)
		}
	case "jsx_expression":
		e := r.top()
		if e == nil || len(r.marks) == 0 {
			break
		}
		switch r.marks[len(r.marks)-1].typ {
		case "jsx_element", "jsx_fragment":
			children(n, func(part *sitter.Node) { r.content(e, part, 0) })
		case "jsx_opening_element", "jsx_self_closing_element": // {...props}
			e.unknown = true
		}
	}
	r.marks = append(r.marks, mark{typ, opened})
	return inside
}

// imported notes the names of icons.
func (r *scriptReader) imported(n *sitter.Node) {
	walk(n, func(n *sitter.Node) bool {
		if n.Type() == "identifier" {
			r.icons[r.text(n)] = true
		}
		return true
	}, func() {})
}

func (r *scriptReader) element(n *sitter.Node) {
	parent := -1
	for i := len(r.open) - 1; i >= 0 && i >= len(r.open)-50; i-- {
		if r.open[i] >= 0 {
			parent = r.open[i]
			break
		}
	}
	tag := n
	if n.Type() == "jsx_element" {
		if tag = n.ChildByFieldName("open_tag"); tag == nil {
			tag = n.NamedChild(0)
		}
	}
	name := ""
	if tag != nil {
		if of := tag.ChildByFieldName("name"); of != nil {
			name = r.text(of)
		}
	}
	if name == "" { // "<>": what is in it is in the element around it
		at := -1
		if len(r.open) > 0 {
			at = r.open[len(r.open)-1]
		}
		r.open = append(r.open, at)
		return
	}
	r.page.elements = append(r.page.elements, element{tag: name, line: lineOf(n), parent: parent, open: n.HasError(), icon: r.icons[name]})
	r.open = append(r.open, len(r.page.elements)-1)
}

func (r *scriptReader) attribute(e *element, n *sitter.Node) {
	name := n.NamedChild(0)
	if name == nil {
		return
	}
	if len(e.attrs) >= mostAttrs {
		e.unknown = true
		return
	}
	a := attr{name: strings.ToLower(r.text(name))}
	switch a.name {
	case "htmlfor":
		a.name = "for"
	case "classname":
		a.name = "class"
	}
	switch value := n.NamedChild(1); {
	case value == nil:
		a.value = "true"
	case value.Type() == "string":
		a.value = r.literal(value)
	case value.Type() == "jsx_expression":
		inner := value.NamedChild(0)
		if inner != nil && (inner.Type() == "string" || inner.Type() == "template_string" && !hasPart(inner, "template_substitution")) {
			a.value = r.literal(inner)
		} else if inner != nil {
			a.value, a.some = r.text(inner), true
			if a.value == "true" || a.value == "false" || inner.Type() == "number" {
				a.some = false
			}
		}
	default:
		a.value, a.some = r.text(value), true
	}
	e.attrs = append(e.attrs, a)
}

func hasPart(n *sitter.Node, typ string) (has bool) {
	children(n, func(part *sitter.Node) { has = has || part.Type() == typ })
	return has
}

// literal is a text without its quotes.
func (r *scriptReader) literal(n *sitter.Node) string {
	s := r.text(n)
	return html.UnescapeString(s[min(1, len(s)):max(len(s)-1, min(1, len(s)))])
}

func (r *scriptReader) words(e *element, n *sitter.Node) {
	s := r.text(n)
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed != "" {
		line := lineOf(n) + strings.Count(s[:len(s)-len(trimmed)], "\n")
		e.texts = append(e.texts, text{html.UnescapeString(strings.TrimSpace(trimmed)), line})
	}
}

// content looks at what an expression puts among the content of an element.
// Elements in it are met on the way through the tree.
func (r *scriptReader) content(e *element, n *sitter.Node, deep int) {
	if n == nil {
		return
	}
	switch typ := n.Type(); {
	case deep > 50:
		e.some = true
	case strings.HasPrefix(typ, "jsx_") && typ != "jsx_expression", typ == "null", typ == "undefined", typ == "true", typ == "false":
	case typ == "string", typ == "template_string" && !hasPart(n, "template_substitution"):
		if s := strings.TrimSpace(r.literal(n)); s != "" {
			e.texts = append(e.texts, text{s, lineOf(n)})
		}
	case typ == "parenthesized_expression":
		children(n, func(part *sitter.Node) { r.content(e, part, deep+1) })
	case typ == "ternary_expression":
		r.content(e, n.ChildByFieldName("consequence"), deep+1)
		r.content(e, n.ChildByFieldName("alternative"), deep+1)
	case typ == "binary_expression":
		if sign := n.ChildByFieldName("operator"); sign != nil && sign.Type() == "&&" {
			r.content(e, n.ChildByFieldName("right"), deep+1)
			return
		}
		e.some = true
	default:
		e.some = true
	}
}
