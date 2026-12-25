package rules

import (
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// Whatever a script calls to compare is called so by nearly everybody: a name
// that begins with one of these is taken for a comparison, wherever it is from.
var (
	scriptCompares = regexp.MustCompile(`^(expect|assert|should|verify|ensure|must)|[sS]napshot`)
	// What these cannot find they fail for.
	scriptWaits = regexp.MustCompile(`^(getBy|getAllBy|findBy|findAllBy|waitFor|reject$|fail$)`)
	scriptPages = map[string]bool{"cy": true, "page": true, "browser": true, "screen": true, "$": true}
	// scriptAsserts are the packages all of whose names compare.
	scriptAsserts = regexp.MustCompile(`^(node:)?assert(/strict)?$|chai|^tap$|^ava$|^should$|^expect|^uvu/assert$|^power-assert$`)
	// What the parameter of a test has that compares nothing.
	scriptPlain = map[string]bool{"plan": true, "comment": true, "diagnostic": true, "log": true, "after": true, "before": true, "beforeEach": true,
		"afterEach": true, "teardown": true, "timeout": true, "setTimeout": true, "test": true, "mock": true, "context": true, "signal": true, "name": true, "skip": true, "todo": true}
)

// scriptTests are the words that make a test or a group of them, with what they
// say of it by themselves.
var scriptTests = map[string]struct {
	group     bool
	off, only bool
}{
	"it": {}, "test": {}, "specify": {},
	"describe": {group: true}, "suite": {group: true}, "context": {group: true},
	"xit": {off: true}, "xtest": {off: true}, "xspecify": {off: true}, "xdescribe": {group: true, off: true}, "xcontext": {group: true, off: true},
	"fit": {only: true}, "fdescribe": {group: true, only: true},
}

// scriptCase is a call that makes a test or a group.
type scriptCase struct {
	how             string // as it is written: "it.skip"
	title           string
	group, off, one bool // one: marked as the only to run
	table           bool // made for each row of one
	body            uint64
}

// scriptIn is a node around the one that is looked at.
type scriptIn struct {
	to     uint32
	fn     int    // whose code it is, by its place among the functions
	title  string // of the groups and tests around
	off    bool   // what is in it never runs
	one    bool
	unsure bool // what is in it may not be made at all, or by whoever calls it
}

// scriptTestCode is what a script holds of tests. Only a file of tests by its
// name has any; another has helpers.
func scriptTestCode(f *File) *TestCode {
	root, err := f.Tree()
	if err != nil || root.HasError() {
		return &TestCode{Unread: true}
	}
	c := &TestCode{Imports: map[string]string{}, Funcs: []TestFunc{{Line: 1}}}
	refs := []*distinct{{}}
	asserters := map[string]bool{} // names out of assertion packages, and the test itself
	var ones []bool                // by function, a test that is marked as the only one or is in such a group
	above := []scriptIn{{to: uint32(len(f.Src)) + 1}}
	tests := IsTestFile(f.Path) || strings.Contains(strings.ToLower(f.Path), ".cy.")
	mine := scriptOwnWords(f)
	add := func(fn TestFunc) int {
		c.Funcs, refs, ones = append(c.Funcs, fn), append(refs, &distinct{}), append(ones, false)
		return len(c.Funcs) - 1
	}
	ones = append(ones, false)
	f.Walk(root, func(n *sitter.Node) bool {
		from, to := n.StartByte(), n.EndByte()
		for len(above) > 1 && above[len(above)-1].to <= from {
			above = above[:len(above)-1]
		}
		in := above[len(above)-1]
		in.to = to
		fn := &c.Funcs[in.fn]
		switch kind := n.Type(); kind {
		case "import_statement":
			scriptImports(f, n, c.Imports, asserters)
			return false
		case "comment":
			fn.Away = fn.Away || strings.Contains(scriptText(f, n), "@ts-expect-error")
		case "if_statement", "ternary_expression", "switch_statement", "catch_clause", "binary_expression", "while_statement":
			in.unsure = true
			above = append(above, in)
		case "throw_statement":
			fn.checks = append(fn.checks, checkSum(f.Src[from:to]))
		case "function_declaration", "generator_function_declaration", "method_definition":
			name := scriptText(f, n.ChildByFieldName("name"))
			refs[in.fn].add(name)
			in.fn = add(TestFunc{Name: name, Line: scriptLine(n)})
			in.unsure = true
			above = append(above, in)
		case "variable_declarator", "assignment_expression", "pair", "public_field_definition", "field_definition":
			name, value := scriptGiven(f, n)
			if value == nil {
				break
			}
			switch value.Type() {
			case "arrow_function", "function", "function_expression", "generator_function", "class":
				refs[in.fn].add(name) // it may be handed on without a name
				in.fn = add(TestFunc{Name: name, Line: scriptLine(n)})
				in.unsure = true
				above = append(above, in)
			case "call_expression":
				scriptRequires(f, n, value, c.Imports, asserters)
			}
		case "identifier", "shorthand_property_identifier", "property_identifier", "type_identifier":
			name := scriptText(f, n)
			refs[in.fn].add(name)
		case "call_expression":
			t, ok := scriptCaseOf(f, n)
			root, _, _ := strings.Cut(t.how, ".")
			ok = ok && !mine[root] && (c.Imports[root] == "" || !scriptWordSays(root))
			if !ok || !tests {
				scriptCall(f, n, fn, asserters)
				// What a loop is given is called there and then; what anybody else
				// is given may never be.
				in.unsure = in.unsure || !scriptLoops(f, n)
				above = append(above, in)
				break
			}
			in.title = scriptTitle(in.title, t.title)
			in.off, in.one = in.off || t.off, in.one || t.one
			if (t.off || t.one) && !in.unsure {
				c.Marks = append(c.Marks, TestMark{Name: in.title, Line: scriptLine(n), How: t.how, Only: !t.off})
			}
			in.off = in.off && !in.unsure
			if !t.group {
				in.fn = add(TestFunc{Name: in.title, Test: true, Line: scriptLine(n), Off: in.off, body: t.body, Crash: saysCrash(in.title, f.Src[from:to])})
				ones[in.fn] = in.one && !in.unsure
				for _, a := range scriptArgs(f, n)[1:] { // it("a", ofTwo)
					if a.Type() == "identifier" {
						c.Funcs[in.fn].Handed = append(c.Funcs[in.fn].Handed, TestCall{scriptText(f, a), t.body})
					}
				}
				if name, whole := scriptParam(f, n); name != "" && !t.table {
					if whole {
						asserters[name] = true
					} else {
						c.Funcs[in.fn].Away = true // it waits to be told
					}
				}
			}
			above = append(above, in)
		}
		return true
	})
	some := false
	for _, one := range ones {
		some = some || one
	}
	for i := range c.Funcs {
		c.Funcs[i].Refs = refs[i].list
		// A test marked as the only one keeps the others of its file from running.
		if c.Funcs[i].Test && some && !ones[i] {
			c.Funcs[i].Off = true
		}
	}
	return c
}

// scriptWordSays reports fit, xit and the like. Imported from a file of the
// project they are no words of a runner; it and test are, as one widens them.
func scriptWordSays(word string) bool { return scriptTests[word].off || scriptTests[word].only }

var scriptOwnRe = regexp.MustCompile(`\b(?:function|const|let|var)\s+(xit|xtest|xspecify|xdescribe|xcontext|fit|fdescribe)\b`)

// scriptOwnWords are the words like fit that the file declares itself.
func scriptOwnWords(f *File) map[string]bool {
	mine := map[string]bool{}
	for _, m := range scriptOwnRe.FindAllSubmatch(f.Src, 100) {
		mine[string(m[1])] = true
	}
	return mine
}

func scriptTitle(around, own string) string {
	if around == "" {
		return own
	}
	return clip(around+" › "+own, 2*maxTitle)
}

// scriptCaseOf reads a call that makes a test or a group: it("a", …),
// describe.skip("a", …), it.each(table)("a", …), test.describe.only("a", …).
func scriptCaseOf(f *File, call *sitter.Node) (scriptCase, bool) {
	var t scriptCase
	callee := call.ChildByFieldName("function")
	if callee != nil && callee.Type() == "call_expression" { // each(table)
		if callee = callee.ChildByFieldName("function"); callee == nil || callee.Type() != "member_expression" {
			return t, false
		}
		if what := scriptText(f, callee.ChildByFieldName("property")); what != "each" && what != "for" {
			return t, false
		}
		t.table = true
	}
	var words []string
	for range 5 {
		if callee == nil || callee.Type() != "member_expression" {
			break
		}
		words = append(words, scriptText(f, callee.ChildByFieldName("property")))
		callee = callee.ChildByFieldName("object")
	}
	if callee == nil || callee.Type() != "identifier" {
		return t, false
	}
	root := scriptText(f, callee)
	made, ok := scriptTests[root]
	if !ok {
		return t, false
	}
	t.how, t.group, t.off, t.one = root, made.group, made.off, made.only
	todo := false
	for i := len(words) - 1; i >= 0; i-- {
		switch words[i] {
		case "skip", "fixme":
			t.off = true
		case "todo":
			t.off, todo = true, true
		case "only":
			t.one = true
		case "describe", "suite":
			t.group = true
		case "each", "for", "concurrent", "sequential", "serial", "parallel", "failing", "fails", "shuffle":
		default:
			return t, false // it.skipIf(…), test.beforeEach(…), test.step(…)
		}
		t.how += "." + words[i]
	}
	args := scriptArgs(f, call)
	if len(args) == 0 {
		return t, false
	}
	named := false
	switch args[0].Type() {
	case "string", "template_string":
		named = true
	case "identifier", "member_expression", "binary_expression", "call_expression":
	default:
		return t, false
	}
	t.title = clip(strings.Join(strings.Fields(strings.Trim(scriptText(f, args[0]), "\"'`")), " "), maxTitle)
	works := false
	for _, a := range args[1:] {
		switch a.Type() {
		case "arrow_function", "function", "function_expression", "generator_function":
			works = true
		case "identifier", "call_expression", "member_expression":
			works = works || named
		case "object":
			scriptOptions(f, a, &t)
		}
	}
	// test.skip(condition, "why") of Playwright names nothing.
	if !works && !(named && (todo || t.off) && len(args) == 1) || (t.off || t.one) && !named {
		return t, false
	}
	t.body = textSum(f.Src[args[0].EndByte():max(args[0].EndByte(), min(call.EndByte(), args[0].EndByte()+64<<10))])
	return t, true
}

// scriptOptions reads { skip: true } between the name of a test and its code.
func scriptOptions(f *File, object *sitter.Node, t *scriptCase) {
	f.Walk(object, func(n *sitter.Node) bool {
		if n.Type() == "object" && n.StartByte() == object.StartByte() {
			return true
		}
		if n.Type() != "pair" {
			return false
		}
		value := n.ChildByFieldName("value")
		if value == nil || value.Type() != "true" && value.Type() != "string" {
			return false
		}
		switch key := scriptText(f, n.ChildByFieldName("key")); key {
		case "skip", "todo":
			t.off = true
			t.how += " { " + key + " }"
		case "only":
			t.one = true
			t.how += " { only }"
		}
		return false
	})
}

// scriptParam is what the code of a test takes. whole: it is the test itself,
// t of ava or node:test, and not a callback for when it is done.
func scriptParam(f *File, call *sitter.Node) (name string, whole bool) {
	for _, a := range scriptArgs(f, call) {
		var p *sitter.Node
		switch a.Type() {
		case "arrow_function":
			if p = a.ChildByFieldName("parameter"); p != nil {
				break
			}
			fallthrough
		case "function", "function_expression":
			if ps := a.ChildByFieldName("parameters"); ps != nil {
				p = ps.NamedChild(0)
			}
		}
		if p != nil && p.Type() == "required_parameter" {
			p = p.ChildByFieldName("pattern")
		}
		if p != nil && p.Type() == "identifier" {
			name = scriptText(f, p)
			return name, name == "t" || name == "assert" || name == "ctx" || name == "tc"
		}
	}
	return "", false
}

// scriptCall says of a call whether it compares, or can fail in another way.
func scriptCall(f *File, call *sitter.Node, fn *TestFunc, asserters map[string]bool) {
	callee := call.ChildByFieldName("function")
	if callee == nil {
		return
	}
	compares := false
	switch callee.Type() {
	case "identifier":
		name := scriptText(f, callee)
		compares = scriptCompares.MatchString(name) || asserters[name]
		fn.Away = fn.Away || scriptWaits.MatchString(name)
	case "member_expression":
		name := scriptText(f, callee.ChildByFieldName("property"))
		compares = scriptCompares.MatchString(name)
		fn.Away = fn.Away || scriptWaits.MatchString(name)
		on := callee.ChildByFieldName("object")
		if on == nil {
			break
		}
		switch on.Type() {
		case "identifier":
			x := scriptText(f, on)
			compares = compares || scriptCompares.MatchString(x) || asserters[x] && !scriptPlain[name]
			fn.Away = fn.Away || scriptPages[x] || x == "process" && name == "exit"
		case "member_expression": // a.should.equal(b), t.assert.equal(a, b)
			x := scriptText(f, on.ChildByFieldName("property"))
			compares = compares || scriptCompares.MatchString(x)
		}
	}
	if compares {
		fn.checks = append(fn.checks, checkSum(f.Src[call.StartByte():call.EndByte()]))
	}
}

// scriptLoops reports a call that calls what it is given at once.
func scriptLoops(f *File, call *sitter.Node) bool {
	callee := call.ChildByFieldName("function")
	if callee == nil || callee.Type() != "member_expression" {
		return false
	}
	what := scriptText(f, callee.ChildByFieldName("property"))
	return what == "forEach" || what == "map"
}

// scriptImports notes the names an import brings in.
func scriptImports(f *File, n *sitter.Node, own map[string]string, asserters map[string]bool) {
	from := scriptString(f, n.ChildByFieldName("source"))
	if from == "" {
		return
	}
	scriptNames(f, n, from, own, asserters)
}

// scriptRequires notes the names of const { a } = require("./b").
func scriptRequires(f *File, n, call *sitter.Node, own map[string]string, asserters map[string]bool) {
	callee, args := call.ChildByFieldName("function"), scriptArgs(f, call)
	if callee == nil || len(args) != 1 || scriptText(f, callee) != "require" {
		return
	}
	name := n.ChildByFieldName("name")
	if from := scriptString(f, args[0]); from != "" && name != nil {
		scriptNames(f, name, from, own, asserters)
	}
}

func scriptNames(f *File, in *sitter.Node, from string, own map[string]string, asserters map[string]bool) {
	ours, asserts := strings.HasPrefix(from, ".") || strings.HasPrefix(from, "@/") || strings.HasPrefix(from, "~") || strings.HasPrefix(from, "#"), scriptAsserts.MatchString(from)
	if !ours && !asserts {
		return
	}
	f.Walk(in, func(n *sitter.Node) bool {
		switch n.Type() {
		case "identifier", "shorthand_property_identifier_pattern":
			if name := scriptText(f, n); ours {
				own[name] = from
			} else {
				asserters[name] = true
			}
		}
		return true
	})
}

// scriptGiven is the name and the value of what a node gives one to.
func scriptGiven(f *File, n *sitter.Node) (string, *sitter.Node) {
	name, value := "name", "value"
	switch n.Type() {
	case "assignment_expression":
		name, value = "left", "right"
	case "pair":
		name = "key"
	case "field_definition":
		name = "property"
	}
	to := n.ChildByFieldName(name)
	if to != nil && to.Type() == "member_expression" {
		to = to.ChildByFieldName("property")
	}
	return scriptText(f, to), n.ChildByFieldName(value)
}

// scriptArgs are the arguments of a call, at most the first four.
func scriptArgs(f *File, call *sitter.Node) []*sitter.Node {
	args := call.ChildByFieldName("arguments")
	if args == nil || args.Type() != "arguments" {
		return nil
	}
	var out []*sitter.Node
	f.Walk(args, func(n *sitter.Node) bool {
		if n.StartByte() == args.StartByte() && n.Type() == "arguments" {
			return true
		}
		if n.IsNamed() && n.Type() != "comment" && len(out) < 4 {
			out = append(out, n)
		}
		return false
	})
	return out
}

// scriptText is cut: a name is short.
func scriptText(f *File, n *sitter.Node) string {
	if n == nil {
		return ""
	}
	return strings.ToValidUTF8(string(f.Src[n.StartByte():min(n.EndByte(), n.StartByte()+300)]), "")
}

func scriptString(f *File, n *sitter.Node) string {
	if n == nil || n.Type() != "string" {
		return ""
	}
	return strings.Trim(scriptText(f, n), "\"'")
}

func scriptLine(n *sitter.Node) int { return int(n.StartPoint().Row) + 1 }
