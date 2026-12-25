package ckg

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// scriptImports finds what a TypeScript or JavaScript file imports, and calls
// add with the line of each.
//
// It goes by the words that load a file, not by the forms they are used in, so
// that no use of them is silent: each is read; or loads nothing, as typeof
// require, require.main, require.cache, a property or a declaration of the
// name, import.meta.url and the like that is not called; or is told as an
// import nobody can say the target of. The words are import, require and
// createRequire, the names bound straight to these two, and new URL(…,
// import.meta.url). What else a name may be bound to is not asked: AMD and
// bundles hand the loader in as a parameter called require.
//
// Not looked for, since they use none of the words: define([…]),
// importScripts(…), jest.mock(…), Module._load(…), and in comments
// /// <reference/> and import(…).
func scriptImports(fc *fileCtx, root *sitter.Node, add func(line int, i Import)) {
	s := &loaderSearch{fc: fc, add: add, require: loader{here: true}, found: map[string]*loader{}, unread: -1}
	// Whoever makes a loader comes first: it may be called require.
	eachWord(fc.src, root, func(w string) bool { return w == "createRequire" }, func(p trail, _ int) { s.word(p, loader{maker: true}) })
	if own := s.found["require"]; own != nil && !own.maker {
		s.require.here = own.here
	}
	eachWord(fc.src, root, func(w string) bool { return w == "require" || w == "import" || w == "from" || w == "URL" }, s.any)
	// A name bound to a bound name, and one to that, but not without end.
	done := map[string]bool{"require": true, "createRequire": true}
	for range 4 {
		names := map[string]*loader{}
		for name, l := range s.found {
			if !done[name] {
				names[name], done[name] = l, true
			}
		}
		if len(names) == 0 {
			return
		}
		eachWord(fc.src, root, func(w string) bool { return names[w] != nil }, func(p trail, at int) {
			leaf := p[len(p)-1]
			if l := names[string(s.text(leaf.node))]; l != nil && leaf.typ != "property_identifier" && l.from <= at && at < l.to {
				s.word(p, *l)
			}
		})
	}
	for name, l := range s.found {
		if !done[name] {
			add(l.line, Import{Raw: asValue("require")})
		}
	}
}

// loader is what loads files as require does, or, a maker, makes such a one as
// createRequire does.
type loader struct {
	maker    bool
	here     bool // what is relative is so to this file's folder
	from, to int  // where its name is known: the functions it is bound in
	line     int
}

type loaderSearch struct {
	fc      *fileCtx
	add     func(line int, i Import)
	require loader
	found   map[string]*loader // by the name bound to it
	unread  int                // where the last statement that could not be read begins
}

func (s *loaderSearch) text(n *sitter.Node) []byte { return s.fc.src[n.StartByte():n.EndByte()] }

func (s *loaderSearch) bind(name *sitter.Node, at step, l loader) {
	l.from, l.to, l.line = at.from, at.to, at.line()
	if had := s.found[string(s.text(name))]; had != nil {
		had.from, had.to, had.here = min(had.from, l.from), max(had.to, l.to), had.here && l.here
		return
	}
	s.found[string(s.text(name))] = &l
}

// step is a node on the way from the root to a word, and trail the whole way.
type step struct {
	node     *sitter.Node
	typ      string
	field    string // what it is to the node above
	lazy     bool   // it runs when a function around it does
	from, to int    // that function, or the file
}

type trail []step

func (s step) line() int { return int(s.node.StartPoint().Row) + 1 }

func (p trail) called(k int) bool {
	return k > 0 && p[k-1].typ == "call_expression" && p[k].field == "function"
}

// outer is the node that has the same value as p[k]: without brackets, "!",
// "as" and what stands before a comma.
func (p trail) outer(k int) int {
	for ; k > 0; k-- {
		switch p[k-1].typ {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression", "type_assertion":
		case "sequence_expression":
			if p[k].node.EndByte() != p[k-1].node.EndByte() {
				return k
			}
		default:
			return k
		}
	}
	return k
}

// declares reports a name that is given here, not used.
func (p trail) declares(k int) bool {
	if p[k].typ == "shorthand_property_identifier_pattern" {
		return true
	}
	if k == 0 {
		return false
	}
	switch field := p[k].field; p[k-1].typ {
	case "formal_parameters", "rest_pattern", "array_pattern", "catch_clause", "import_specifier", "import_clause", "namespace_import",
		"import_require_clause", "import_alias", "namespace_export":
		return true
	case "function_declaration", "function_expression", "generator_function", "generator_function_declaration", "function_signature",
		"class_declaration", "class", "enum_declaration", "internal_module", "variable_declarator":
		return field == "name"
	case "required_parameter", "optional_parameter":
		return field == "pattern"
	case "arrow_function":
		return field == "parameter"
	case "assignment_pattern", "object_assignment_pattern", "assignment_expression", "for_in_statement":
		return field == "left"
	case "pair_pattern":
		return field == "value"
	case "export_specifier":
		return field == "alias"
	}
	return false
}

// any takes one of the words the language has for loading.
func (s *loaderSearch) any(p trail, at int) {
	k := len(p) - 1
	switch word := s.fc.src[at:]; {
	case bytes.HasPrefix(word, []byte("import")):
		s.importWord(p, at)
	case bytes.HasPrefix(word, []byte("from")):
		s.fromWord(p, at)
	case bytes.HasPrefix(word, []byte("URL")):
		if s.owner(p, k) != "" {
			k--
		}
		s.newURL(p, p.outer(k))
	default:
		s.word(p, s.require)
	}
}

// owner is x of x.name, for the name p[k].
func (s *loaderSearch) owner(p trail, k int) string {
	const most = 40
	if k > 0 && p[k-1].typ == "member_expression" && p[k].field == "property" {
		if x := p[k-1].node.ChildByFieldName("object"); x != nil {
			return string(s.text(x)[:min(most, x.EndByte()-x.StartByte())])
		}
	}
	return ""
}

// word takes a word that is a loader's name, if it is one here.
func (s *loaderSearch) word(p trail, l loader) {
	k := len(p) - 1
	switch p[k].typ {
	case "property_identifier":
		if k > 0 && p[k-1].typ == "pair_pattern" { // const { require: name } = module
			if name := p[k-1].node.ChildByFieldName("value"); name != nil && name.Type() == "identifier" {
				s.bind(name, p[k-1], l)
			}
			return
		}
		switch s.owner(p, k) {
		case "":
			return
		case "module", "globalThis", "window", "global", "self":
		case "require.main", "process.mainModule":
			l.here = false
		default:
			if !l.maker {
				return
			}
		}
		s.use(p, k-1, l)
	case "identifier", "shorthand_property_identifier", "ERROR":
		if k > 0 && p[k-1].typ == "import_specifier" && l.maker {
			if name := p[k-1].node.ChildByFieldName("alias"); name != nil && p[k].field == "name" {
				s.bind(name, p[0], l)
			}
			return
		}
		if !p.declares(k) {
			s.use(p, k, l)
		}
	}
}

// use says what becomes of a loader, the value of p[k].
func (s *loaderSearch) use(p trail, k int, l loader) {
	name := "require"
	if l.maker {
		name = "createRequire"
	}
	k = p.outer(k)
	if k == 0 {
		s.add(p[k].line(), Import{Raw: asValue(name)})
		return
	}
	switch up := p[k-1]; up.typ {
	case "call_expression":
		if !p.called(k) {
			break
		}
		if !l.maker {
			s.load(p[k-1], name, l.here, up.lazy)
			return
		}
		here := false
		if args := s.arguments(up.node, 1); len(args) > 0 {
			from := string(s.text(args[0]))
			here = from == "import.meta.url" || from == "__filename"
		}
		s.use(p, k-1, loader{here: here})
		return
	case "member_expression", "subscript_expression":
		if p[k].field != "object" || l.maker {
			break
		}
		o := p.outer(k - 1)
		if prop := up.node.ChildByFieldName("property"); prop != nil {
			switch string(s.text(prop)) {
			case "main", "cache":
				return
			case "resolve":
				if p.called(o) {
					s.load(p[o-1], "require.resolve", l.here, true)
					return
				}
			}
		}
		end := up.node.EndByte()
		if p.called(o) {
			end = p[o-1].node.EndByte()
		}
		s.add(up.line(), Import{Raw: asCall(name, s.fc.src[p[k].node.EndByte():end]), Lazy: up.lazy})
		return
	case "variable_declarator", "assignment_expression":
		to := up.node.ChildByFieldName("name")
		if to == nil {
			to = up.node.ChildByFieldName("left")
		}
		exported := k > 2 && p[k-3].typ == "export_statement"
		if (p[k].field == "value" || p[k].field == "right") && to != nil && to.Type() == "identifier" && !exported {
			s.bind(to, up, l)
			return
		}
	case "type_query":
		return
	case "unary_expression":
		if bytes.HasPrefix(s.text(up.node), []byte("typeof")) {
			return
		}
	}
	s.add(p[k].line(), Import{Raw: asValue(name)})
}

func (s *loaderSearch) importWord(p trail, at int) {
	k := len(p) - 1
	if k > 0 && p[k-1].typ == "import" { // the one of import(…) is a node around the word
		k--
	}
	up := step{}
	if k > 0 {
		up = p[k-1]
	}
	switch {
	case p[k].typ == "ERROR" || up.typ == "ERROR" && (p[k].typ == "import" || p[k].typ == "identifier"):
		s.notRead(at, at)
	case p[k].typ != "import" || up.typ == "import_alias":
	case up.typ == "import_statement":
		s.statement(up, at)
	case p.called(k):
		s.load(up, "import", true, true)
	case up.typ == "member_expression":
		prop := up.node.ChildByFieldName("property")
		if prop == nil {
			return
		}
		// import.defer(…), import.meta.glob(…); import.meta.env.MODE.trim() is none.
		name, o := "import."+string(s.text(prop)), k-1
		if name == "import.meta" {
			if p[o].field != "object" || p[o-1].typ != "member_expression" {
				return
			}
			o--
			if prop = p[o].node.ChildByFieldName("property"); prop == nil {
				return
			}
			name += "." + string(s.text(prop))
		}
		if o = p.outer(o); !p.called(o) {
			return
		}
		switch name {
		case "import.defer", "import.source", "import.meta.resolve":
			s.load(p[o-1], name, true, true)
		default:
			s.add(p[o-1].line(), Import{Raw: asCall("", s.text(p[o-1].node)), Lazy: true})
		}
	default:
		s.notRead(at, at)
	}
}

// fromWord takes the from of export … from "x", or of a statement the grammar
// could not read.
func (s *loaderSearch) fromWord(p trail, at int) {
	k := len(p) - 1
	if k == 0 || p[k].typ != "from" && p[k].typ != "identifier" && p[k].typ != "ERROR" {
		return
	}
	if p[k].typ == "from" && p[k-1].typ == "export_statement" {
		s.statement(p[k-1], at)
		return
	}
	if p[k-1].typ != "ERROR" && p[k].typ != "ERROR" || k > 1 && p[k-2].typ == "import_statement" {
		return
	}
	next := bytes.TrimLeft(s.fc.src[at+len("from"):], " \t\r\n")
	if len(next) == 0 || next[0] != '"' && next[0] != '\'' {
		return
	}
	const most = 2000 // bytes: longer than any list of names worth showing
	begin := max(0, at-most)
	before := s.fc.src[begin:at]
	if s.unread >= begin && !bytes.ContainsRune(s.fc.src[s.unread:at], ';') && !bytes.Contains(s.fc.src[s.unread:at], []byte("export")) {
		return // told by its import
	}
	if i := bytes.LastIndex(before, []byte("export")); i >= 0 {
		s.notRead(begin+i, at)
		return
	}
	s.notRead(at, at)
}

// notRead tells of a statement that begins at begin, goes on past at and was
// not understood.
func (s *loaderSearch) notRead(begin, at int) {
	s.unread = begin
	src := s.fc.src
	text := src[begin:min(len(src), max(at, begin)+maxCallText)]
	if i := bytes.IndexAny(text[at-begin:], ";\n"); i >= 0 {
		text = text[:at-begin+i]
	}
	raw := clipped(text)
	if !statementNotRead(raw) {
		raw = "import " + raw
	}
	s.add(bytes.Count(src[:begin], []byte("\n"))+1, Import{Raw: raw})
}

// statement takes an import or a re-export that was understood.
func (s *loaderSearch) statement(st step, at int) {
	from := st.node.ChildByFieldName("source")
	if from == nil { // import name = require("x")
		for _, c := range firstChildren(st.node, 4) {
			if c.Type() == "import_require_clause" {
				from = c.ChildByFieldName("source")
			}
		}
	}
	if from == nil {
		s.notRead(int(st.node.StartByte()), at)
		return
	}
	i := Import{TypeOnly: typesOnly(st.node)}
	if raw, ok := s.literal(from); ok {
		i.Raw = raw
	} else {
		i.Raw = asCall("import", append(append([]byte("("), s.text(from)...), ')'))
	}
	s.add(st.line(), i)
}

// load takes a call that loads what its first argument says.
func (s *loaderSearch) load(call step, name string, here, lazy bool) {
	args := s.arguments(call.node, 1)
	if len(args) == 0 {
		return
	}
	raw, ok := s.literal(args[0])
	if !ok || !here && strings.HasPrefix(raw, ".") {
		raw = callOf(name, s.text(args[0]))
	}
	s.add(call.line(), Import{Raw: raw, Lazy: lazy})
}

// newURL takes new URL("./x.js", import.meta.url), the usual name of a
// worker's file. One of what is no script is a file of data, and a folder is
// told: what is taken from it nobody can say.
func (s *loaderSearch) newURL(p trail, k int) {
	if k == 0 || p[k-1].typ != "new_expression" || p[k].field != "constructor" {
		return
	}
	args := s.arguments(p[k-1].node, 2)
	if len(args) < 2 || args[1].EndByte()-args[1].StartByte() > 100 || !bytes.Contains(s.text(args[1]), []byte("import.meta.url")) {
		return
	}
	raw, ok := s.literal(args[0])
	if ok {
		if strings.Contains(raw, ":") || strings.HasPrefix(raw, "//") {
			return // of the net
		}
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		ext := path.Ext(path.Base(raw))
		folder := strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, ".") || ext == ""
		if !folder && !slices.Contains(scriptExts, ext) {
			return
		}
		if !strings.HasPrefix(raw, ".") && !strings.HasPrefix(raw, "/") {
			raw = "./" + raw
		}
		ok = !folder
	}
	if !ok {
		raw = callOf("new URL", s.text(args[0]))
	}
	s.add(p[k-1].line(), Import{Raw: raw, Lazy: true})
}

// arguments are the first few arguments of a call, without brackets and types.
func (s *loaderSearch) arguments(call *sitter.Node, most int) []*sitter.Node {
	args := call.ChildByFieldName("arguments")
	if args == nil {
		return nil
	}
	out := []*sitter.Node{args} // require`x`
	if args.Type() != "template_string" {
		out = firstChildren(args, most)
	}
	for i, n := range out {
		for n != nil && slices.Contains([]string{"parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression"}, n.Type()) {
			inner := firstChildren(n, 1)
			if len(inner) == 0 {
				break
			}
			n = inner[0]
		}
		out[i] = n
	}
	return out
}

// firstChildren are the first few named children that are no comments.
func firstChildren(n *sitter.Node, most int) []*sitter.Node {
	at := sitter.NewTreeCursor(n) // NamedChild(i) counts from the first one each time
	defer at.Close()
	var out []*sitter.Node
	for more := at.GoToFirstChild(); more && len(out) < most; more = at.GoToNextSibling() {
		if c := at.CurrentNode(); c.IsNamed() && c.Type() != "comment" {
			out = append(out, c)
		}
	}
	return out
}

// literal is what a plain string stands for.
func (s *loaderSearch) literal(n *sitter.Node) (string, bool) {
	text := s.text(n)
	switch n.Type() {
	case "template_string":
		if bytes.Contains(text, []byte("${")) {
			return "", false
		}
	case "string":
	default:
		return "", false
	}
	if len(text) < 2 {
		return "", false
	}
	return unescapeJS(string(text[1 : len(text)-1]))
}

// maxCallText bounds, in bytes, what is kept of a call or a statement: calls
// inside calls must not repeat the file.
const maxCallText = 120

func clipped(text []byte) string {
	more := ""
	if len(text) > maxCallText {
		text, more = text[:maxCallText], "…"
	}
	return strings.Join(strings.Fields(strings.ToValidUTF8(string(text), "")), " ") + more
}

// callOf writes a call whose target only running it tells.
func callOf(name string, arg []byte) string { return name + "(" + clipped(arg) + ")" }

// asCall writes what is done with a loader: ".context(…)", or "[x]".
func asCall(name string, rest []byte) string {
	out := name + clipped(rest)
	switch {
	case strings.HasSuffix(out, "…"):
		return out + ")"
	case !strings.HasSuffix(out, ")"):
		return asValue(out)
	}
	return out
}

func asValue(name string) string { return name + " (as a value)" }

var (
	callText      = regexp.MustCompile(`^(?:(?:require|createRequire)(?:[(.\[!]|\?\.| \()|import[(.]|new URL\().*\)$`)
	statementText = regexp.MustCompile(`^(?:import|export)[ {*"']`)
)

// onlyRunningTells reports an import that does not say what it is for, by its
// Raw. No path and no package is written so.
func onlyRunningTells(raw string) bool { return callText.MatchString(raw) }

// statementNotRead reports, by its Raw, an import or a re-export that could
// not be understood.
func statementNotRead(raw string) bool { return statementText.MatchString(raw) }

// Untold reports an import that names no target: Raw is the code instead.
func (i Import) Untold() bool { return onlyRunningTells(i.Raw) || statementNotRead(i.Raw) }

// eachWord finds the words asked for in the tree, each with the way to it, and
// where it stands in the text. A word the grammar could not place has the ERROR
// it is in for a leaf. What has none of the words in it is not walked, and
// nothing is walked twice.
func eachWord(src []byte, root *sitter.Node, asked func(string) bool, fn func(p trail, at int)) {
	var words []int
	for i := 0; i < len(src); {
		if !inWord(src[i]) {
			i++
			continue
		}
		start := i
		for i < len(src) && inWord(src[i]) {
			i++
		}
		if asked(string(src[start:i])) {
			words = append(words, start)
		}
	}
	if len(words) == 0 {
		return
	}
	cur := sitter.NewTreeCursor(root)
	defer cur.Close()
	var p trail
	var visit func(up step)
	visit = func(up step) {
		n := cur.CurrentNode()
		st := step{node: n, typ: n.Type(), field: cur.CurrentFieldName(), lazy: up.lazy, from: up.from, to: up.to}
		switch st.typ {
		case "function_declaration", "function_expression", "arrow_function", "method_definition", "generator_function", "generator_function_declaration":
			st.lazy, st.from, st.to = true, int(n.StartByte()), int(n.EndByte())
		}
		p = append(p, st)
		// passed are the words before end that no child holds.
		passed := func(end uint32) {
			for ; len(words) > 0 && words[0] < int(end); words = words[1:] {
				if st.typ == "ERROR" {
					fn(p, words[0])
				}
			}
		}
		if cur.GoToFirstChild() {
			for more := true; more && len(words) > 0; more = cur.GoToNextSibling() {
				c := cur.CurrentNode()
				passed(c.StartByte())
				if len(words) > 0 && words[0] < int(c.EndByte()) {
					visit(st)
				}
			}
			cur.GoToParent()
		} else if len(words) > 0 && words[0] == int(n.StartByte()) {
			fn(p, words[0])
			words = words[1:]
		}
		passed(n.EndByte())
		p = p[:len(p)-1]
	}
	visit(step{from: 0, to: len(src)})
}

func inWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c >= 0x80
}
