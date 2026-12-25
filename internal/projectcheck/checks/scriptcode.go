package checks

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// scriptFunc is a function of a script while a check goes through it.
type scriptFunc struct {
	name string // its own, or of the nearest around it that has one
	up   *scriptFunc
}

// scriptAbove is a node around the one a check looks at.
type scriptAbove struct {
	node *sitter.Node
	from uint32 // its bytes
	to   uint32
	kind string
	fn   *scriptFunc // what is in it is in this function
}

// scriptIsMinified reports a file a program wrote for programs, which no name
// and no first line says: people do not write lines like that. As a file
// marked as generated it is not the project's to mend. One with a long line of
// data and more than a few others, which a licence has too, is a person's.
func scriptIsMinified(f *rules.File) bool {
	if len(f.Src) <= 250*max(f.Lines, 1) {
		return false
	}
	short := 0
	for line := range bytes.Lines(f.Src) {
		if n := len(bytes.TrimSpace(line)); n > 0 && n < 250 {
			short++
		}
	}
	return short < 50
}

// scriptWalk is Walk that also tells what a node is in, the nearest last, and
// in which function. A node knows its parent, but looks for it from the root.
// What the parser could make nothing of is passed over. above is only good
// during the call.
func scriptWalk(f *rules.File, root *sitter.Node, visit func(n *sitter.Node, kind string, above []scriptAbove, fn *scriptFunc) bool) {
	top := &scriptFunc{}
	var above []scriptAbove
	f.Walk(root, func(n *sitter.Node) bool {
		from, to := n.StartByte(), n.EndByte()
		for len(above) > 0 && (from < above[len(above)-1].from || above[len(above)-1].to < to) {
			above = above[:len(above)-1]
		}
		kind := n.Type()
		if kind == "ERROR" {
			return false
		}
		fn := top
		if len(above) > 0 {
			fn = above[len(above)-1].fn
		}
		if !visit(n, kind, above, fn) {
			return false
		}
		if scriptIsFunc(kind) {
			fn = &scriptFunc{name: scriptFuncName(f, n, above, fn.name), up: fn}
		}
		above = append(above, scriptAbove{n, from, to, kind, fn})
		return true
	})
}

func scriptIsFunc(kind string) bool {
	switch kind {
	case "function_declaration", "generator_function_declaration", "function", "function_expression", "generator_function", "arrow_function", "method_definition":
		return true
	}
	return false
}

// scriptFuncName is the function's own name, or that of what it is put into.
func scriptFuncName(f *rules.File, n *sitter.Node, above []scriptAbove, around string) string {
	if name := n.ChildByFieldName("name"); name != nil {
		return scriptText(f, name)
	}
	if len(above) > 0 {
		if name := scriptTarget(f, above[len(above)-1]); name != "" {
			return name
		}
	}
	return around
}

// scriptTarget is the name of the variable, field or key a node gives a value
// to, "" when it is none of these.
func scriptTarget(f *rules.File, in scriptAbove) string {
	field := ""
	switch in.kind {
	case "variable_declarator", "public_field_definition":
		field = "name"
	case "field_definition":
		field = "property"
	case "assignment_expression", "augmented_assignment_expression":
		field = "left"
	case "pair":
		field = "key"
	default:
		return ""
	}
	n := in.node.ChildByFieldName(field)
	if name := scriptName(f, n); scriptKind(n) != "string" || codeIsName(name) {
		return name
	}
	return ""
}

// codeIsName reports what is a name though it stands in quotes, as the key of a
// map does: a sentence there may be anything, and is not repeated.
func codeIsName(s string) bool {
	return s != "" && len(s) <= 60 && !strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_-.$", r)
	})
}

// scriptKind is the type of a node, "" for none: a tree with errors in it lacks
// what its grammar promises.
func scriptKind(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	return n.Type()
}

// scriptName is the last name of an expression: of a.b.c it is c, of list[i]
// it is list, and of what has none it is "".
func scriptName(f *rules.File, n *sitter.Node) string {
	for range 8 {
		if n == nil {
			return ""
		}
		switch n.Type() {
		case "identifier", "property_identifier", "private_property_identifier", "shorthand_property_identifier":
			return strings.TrimPrefix(scriptText(f, n), "#")
		case "string":
			return scriptString(f, n)
		case "member_expression":
			n = n.ChildByFieldName("property")
		case "subscript_expression":
			n = n.ChildByFieldName("object")
		case "non_null_expression", "parenthesized_expression", "as_expression", "satisfies_expression", "await_expression":
			n = n.NamedChild(0)
		default:
			return ""
		}
	}
	return ""
}

// scriptText is cut: a name is short.
func scriptText(f *rules.File, n *sitter.Node) string {
	if n == nil {
		return ""
	}
	from, to := n.StartByte(), n.EndByte()
	if to-from > 100 {
		to = from + 100
		for to > from && !utf8.RuneStart(f.Src[to]) {
			to--
		}
	}
	return string(f.Src[from:to])
}

// scriptString is what stands in the quotes, "" when it is no plain string.
func scriptString(f *rules.File, n *sitter.Node) string {
	if n == nil || n.Type() != "string" {
		return ""
	}
	return strings.Trim(scriptText(f, n), "\"'")
}

// scriptArgs are the arguments of a call, at most the first eight.
func scriptArgs(f *rules.File, call *sitter.Node) []*sitter.Node {
	if call == nil {
		return nil
	}
	var out []*sitter.Node
	args := call.ChildByFieldName("arguments")
	if args == nil {
		return nil
	}
	f.Walk(args, func(n *sitter.Node) bool {
		if n.Equal(args) {
			return n.Type() == "arguments"
		}
		if n.IsNamed() && n.Type() != "comment" && len(out) < 8 {
			out = append(out, n)
		}
		return false
	})
	return out
}

// scriptKeys are the keys of an object written out. open says that it holds
// more than can be read off it.
func scriptKeys(f *rules.File, object *sitter.Node) (keys map[string]*sitter.Node, open bool) {
	keys = map[string]*sitter.Node{}
	if object == nil {
		return keys, true
	}
	f.Walk(object, func(n *sitter.Node) bool {
		if n.Equal(object) {
			return true
		}
		switch n.Type() {
		case "pair":
			key := scriptName(f, n.ChildByFieldName("key"))
			keys[key], open = n.ChildByFieldName("value"), open || key == ""
		case "shorthand_property_identifier":
			keys[scriptText(f, n)] = n
		case "method_definition":
			keys[scriptName(f, n.ChildByFieldName("name"))] = n
		case "spread_element", "ERROR":
			open = true
		}
		return false
	})
	return keys, open
}

func scriptLine(n *sitter.Node) int { return int(n.StartPoint().Row) + 1 }
