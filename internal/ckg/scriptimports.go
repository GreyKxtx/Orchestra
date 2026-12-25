package ckg

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	sitter "github.com/smacker/go-tree-sitter"
)

// scriptImports finds what a TypeScript or JavaScript file imports, and calls
// add with the line of each.
//
// It goes by the words that load a file, not by the forms they are used in, so
// that no use of them is silent: each is read; or loads nothing, as typeof
// require, a condition, a comparison, require.main, require.cache, a property or
// a declaration of the name, import.meta.url; or is told as an import nobody can
// say the target of. The words are import, require and createRequire, the names
// that are given one of these, or a function of import.meta, anywhere in the
// file, and new URL(…, import.meta.url). What else a name may be given is not
// asked: AMD and bundles hand the loader in as a parameter called require.
//
// Not looked for, since they use none of the words as code: define([…]),
// importScripts(…), jest.mock(…), Module._load(…), eval("require"), module[name], a word
// written with escapes, a property that was given a loader (that it was is
// told), import.meta or module handed on whole, import.meta.url kept in a
// property, and in comments /// <reference/> and import(…).
func scriptImports(fc *fileCtx, root *sitter.Node, add func(line int, i Import)) {
	s := &loaderSearch{fc: fc, names: map[string]loader{
		"require":       {kind: loads, name: "require", here: true, to: len(fc.src)},
		"createRequire": {kind: makes, name: "createRequire", to: len(fc.src)},
	}}
	// Each round knows the names of the one before, until there is nothing new.
	const most = 8
	for range most {
		s.rows, s.news, s.unread, s.export = nil, nil, -1, -1
		eachWord(fc.src, root, func(w []byte) bool {
			switch string(w) {
			case "import", "from", "URL", "export":
				return true
			}
			_, ok := s.names[string(w)]
			return ok
		}, s.take)
		if len(s.news) == 0 {
			break
		}
	}
	for _, r := range s.rows {
		add(r.Line, r)
	}
	for _, line := range s.news { // names given to names without end
		add(line, Import{Raw: asValue("require")})
	}
}

// loaderKind is what a value does for who has it.
type loaderKind int

const (
	loads      loaderKind = iota // as require
	makes                        // makes a loader, as createRequire
	resolves                     // says where a file is, as require.resolve
	otherwise                    // another function of import.meta
	mainModule                   // has a loader, as require.main
	meta                         // import.meta
	fileURL                      // import.meta.url
)

// loader is a value that loads files, or leads to one that does.
type loader struct {
	kind     loaderKind
	name     string // how it is told
	here     bool   // what is relative is so to this file's folder
	mixed    bool   // its name is given values of several kinds
	given    bool   // its name is given to it in this file
	from, to int    // where its name is known: the function it is declared in, or the file
}

// idle reports a value that is no loader itself: handing it on is not told.
func (l loader) idle() bool { return l.kind >= mainModule }

type loaderSearch struct {
	fc     *fileCtx
	names  map[string]loader
	rows   []Import
	news   map[string]int // the names learnt something of in this round, and where
	unread int            // where the last statement that could not be read begins
	export int            // the last word export
}

func (s *loaderSearch) text(n *sitter.Node) []byte { return s.fc.src[n.StartByte():n.EndByte()] }

func (s *loaderSearch) add(line int, i Import) {
	i.Line = line
	s.rows = append(s.rows, i)
}

// tell tells of a loader that is handed on, by the node that is its value.
func (s *loaderSearch) tell(at step, l loader) { s.add(at.line(), Import{Raw: asValue(l.name)}) }

// bind gives a value to a name: at a declaration in the function it stands in,
// or at an assignment to one that may be declared anywhere.
func (s *loaderSearch) bind(name *sitter.Node, at step, declared bool, l loader) {
	l.from, l.to, l.given = 0, len(s.fc.src), true
	if declared {
		l.from, l.to = at.from, at.to
	}
	key := string(s.text(name))
	had, ok := s.names[key]
	if ok {
		l.from, l.to, l.here = min(had.from, l.from), max(had.to, l.to), had.here && l.here
		if l.mixed = l.mixed || had.mixed || had.kind != l.kind || had.name != l.name; l.mixed {
			if had.kind < l.kind {
				l.kind = had.kind
			}
			l.name = "require"
		}
	}
	if !ok || had != l {
		s.names[key] = l
		if s.news == nil {
			s.news = map[string]int{}
		}
		s.news[key] = at.line()
	}
}

// known is the loader an expression is the name of.
func (s *loaderSearch) known(n *sitter.Node) (loader, bool) {
	if n = unwrapped(n); n.Type() != "identifier" {
		return loader{}, false
	}
	l, ok := s.names[string(s.text(n))]
	at := int(n.StartByte())
	return l, ok && !l.mixed && l.from <= at && at < l.to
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
	case "assignment_pattern", "object_assignment_pattern", "assignment_expression", "augmented_assignment_expression", "for_in_statement":
		return field == "left"
	case "pair_pattern":
		return field == "value"
	case "export_specifier":
		return field == "alias"
	}
	return false
}

// exported reports a name that is declared for others to import, by itself or
// in a pattern.
func (p trail) exported(k int) bool {
	for k--; k > 0 && strings.HasSuffix(p[k].typ, "_pattern"); k-- {
	}
	return k > 1 && p[k].typ == "variable_declarator" && p[k-2].typ == "export_statement"
}

// take takes a word with the way to it.
func (s *loaderSearch) take(p trail, at int) {
	end := at
	for end < len(s.fc.src) {
		n := inWord(s.fc.src[end:])
		if n == 0 {
			break
		}
		end += n
	}
	word := string(s.fc.src[at:end])
	switch k := len(p) - 1; word {
	case "import":
		s.importWord(p, at)
	case "from":
		s.fromWord(p, at)
	case "export":
		s.export = at
	case "URL":
		if s.owner(p, k) != "" {
			k--
		}
		s.newURL(p, p.outer(k))
	}
	if l, ok := s.names[word]; ok && l.from <= at && at < l.to {
		s.word(p, word, l)
	}
}

// property is the name of the property a member or a subscript asks for, or "".
func (s *loaderSearch) property(n *sitter.Node) string {
	if p := n.ChildByFieldName("property"); p != nil {
		return string(s.text(p))
	}
	if i := n.ChildByFieldName("index"); i != nil {
		if text, ok := s.literal(i); ok {
			return text
		}
	}
	return ""
}

// owner is x of x.name or x["name"], for the name p[k].
func (s *loaderSearch) owner(p trail, k int) string {
	const most = 60
	if k == 0 || !(p[k-1].typ == "member_expression" && p[k].field == "property" || p[k-1].typ == "subscript_expression" && p[k].field == "index") {
		return ""
	}
	x := p[k-1].node.ChildByFieldName("object")
	if x == nil {
		return ""
	}
	x = unwrapped(x)
	text := string(s.text(x)[:min(most, x.EndByte()-x.StartByte())])
	text = strings.NewReplacer("?.", ".", "!", "", " ", "").Replace(text)
	for _, global := range []string{"globalThis.", "window.", "global.", "self."} {
		text = strings.TrimPrefix(text, global)
	}
	return text
}

// word takes a word that is a loader's name, if it is one here.
func (s *loaderSearch) word(p trail, word string, l loader) {
	k := len(p) - 1
	property := p[k].typ == "property_identifier"
	if p[k].typ == "string_fragment" && k > 0 && (p[k-1].field == "index" || p[k-1].field == "key") {
		text, ok := s.literal(p[k-1].node)
		k, property = k-1, ok && text == word
	}
	switch {
	case property && word != "require" && word != "createRequire": // of another thing
	case property && k > 0 && p[k-1].typ == "pair_pattern": // const { require: name } = module
		if p[k].field == "key" {
			s.give(p[k-1].node.ChildByFieldName("value"), p, k-1, l)
		}
	case property:
		switch owner := s.owner(p, k); {
		case owner == "":
			return
		case slices.Contains([]string{"module", "globalThis", "window", "global", "self"}, owner):
		case strings.HasPrefix(owner, "module.") && owner != "module.exports", strings.HasPrefix(owner, "require.main"), strings.HasPrefix(owner, "process.mainModule"):
			l.here = false
		default:
			if x, ok := s.known(p[k-1].node.ChildByFieldName("object")); ok && x.kind == mainModule {
				l.here = false
			} else if word == "require" {
				return
			}
		}
		s.use(p, k-1, l)
	case p[k].typ == "identifier", p[k].typ == "shorthand_property_identifier", p[k].typ == "shorthand_property_identifier_pattern", p[k].typ == "ERROR":
		switch {
		case k > 0 && p[k-1].typ == "import_specifier" && l.kind == makes:
			if name := p[k-1].node.ChildByFieldName("alias"); name != nil && p[k].field == "name" {
				s.bind(name, p[0], true, l)
			}
		case !p.declares(k):
			s.use(p, k, l)
		case (l.given || p[k].typ == "shorthand_property_identifier_pattern") && !l.idle() && p.exported(k):
			s.tell(p[k], l) // whoever imports it loads through it
		}
	}
}

// give gives a value to what stands for it in the pattern p[k] is of, a name
// or one with a default.
func (s *loaderSearch) give(to *sitter.Node, p trail, k int, l loader) {
	if to != nil && (to.Type() == "assignment_pattern" || to.Type() == "object_assignment_pattern") {
		to = to.ChildByFieldName("left")
	}
	if to == nil || to.Type() != "identifier" && to.Type() != "shorthand_property_identifier_pattern" {
		if !l.idle() {
			s.tell(p[k], l)
		}
		return
	}
	i := k
	for i > 0 && strings.HasSuffix(p[i].typ, "_pattern") {
		i--
	}
	s.bind(to, p[k], p[i].typ != "assignment_expression" && p[i].typ != "for_in_statement", l)
}

// ofMeta is what import.meta has under a name; false: nothing that loads.
func ofMeta(name string) (loader, bool) {
	l := loader{kind: otherwise, name: "import.meta." + name}
	switch name {
	case "url":
		l.kind = fileURL
	case "resolve":
		l.kind, l.here = resolves, true
	case "env", "dirname", "filename", "main", "hot", "webpackHot", "webpack", "vitest", "dir", "path", "file",
		"server", "client", "browser", "dev", "prod", "test":
		return l, false
	case "":
		l.name = "import.meta[…]"
	}
	return l, true
}

// use says what becomes of a loader, the value of p[k].
func (s *loaderSearch) use(p trail, k int, l loader) {
	k = p.outer(k)
	if k == 0 {
		if !l.idle() {
			s.tell(p[k], l)
		}
		return
	}
	up := p[k-1]
	switch {
	case l.mixed:
	case p.called(k):
		switch l.kind {
		case loads:
			s.load(up, l.name, l.here, up.lazy)
			return
		case resolves:
			s.load(up, l.name, l.here, true)
			return
		case otherwise:
			s.add(up.line(), Import{Raw: asCall(l.name, s.fc.src[p[k].node.EndByte():up.node.EndByte()]), Lazy: true})
			return
		case makes:
			here := false
			if args := s.arguments(up.node, 1); len(args) > 0 {
				here = s.isThisFile(args[0])
			}
			s.use(p, k-1, loader{kind: loads, name: "require", here: here})
			return
		}
	case (up.typ == "member_expression" || up.typ == "subscript_expression") && p[k].field == "object":
		s.member(p, k, l)
		return
	case up.typ == "variable_declarator" && p[k].field == "value":
		if s.given(up.node.ChildByFieldName("name"), up, true, l) {
			return
		}
	case (up.typ == "assignment_expression" || up.typ == "augmented_assignment_expression") && p[k].field == "right":
		if s.given(up.node.ChildByFieldName("left"), up, false, l) {
			s.use(p, k-1, l) // it is the assignment's value too
			return
		}
	}
	if !l.idle() && !p.looked(k) {
		s.tell(p[k], l)
	}
}

// given gives a value to a name, or the parts of import.meta to several.
func (s *loaderSearch) given(to *sitter.Node, at step, declared bool, l loader) bool {
	if to == nil {
		return false
	}
	if to.Type() == "identifier" {
		s.bind(to, at, declared, l)
		return true
	}
	if to.Type() != "object_pattern" || l.kind != meta {
		return false
	}
	for _, c := range firstChildren(to, 1000) {
		name, key := c, c
		if c.Type() == "pair_pattern" {
			name, key = c.ChildByFieldName("value"), c.ChildByFieldName("key")
		}
		if name != nil && strings.HasSuffix(name.Type(), "assignment_pattern") {
			if name = name.ChildByFieldName("left"); c.Type() != "pair_pattern" {
				key = name
			}
		}
		if name == nil || key == nil || c.Type() == "rest_pattern" {
			continue
		}
		called, ok := s.literal(key)
		if !ok {
			called = string(s.text(key))
		}
		part, ok := ofMeta(called)
		switch {
		case !ok:
		case name.Type() == "identifier" || name.Type() == "shorthand_property_identifier_pattern":
			s.bind(name, at, declared, part)
		case !part.idle():
			s.tell(at, part)
		}
	}
	return true
}

// member takes a property asked of a loader, p[k-1].
func (s *loaderSearch) member(p trail, k int, l loader) {
	up := p[k-1]
	name := s.property(up.node)
	switch l.kind {
	case mainModule, fileURL: // the word require in it is looked at by itself
		return
	case meta:
		if part, ok := ofMeta(name); ok {
			s.use(p, k-1, part)
		}
		return
	case resolves:
		if name == "paths" {
			return
		}
	case loads:
		switch name {
		case "cache":
			return
		case "main":
			s.use(p, k-1, loader{kind: mainModule, name: "require.main"})
			return
		case "resolve":
			s.use(p, k-1, loader{kind: resolves, name: "require.resolve", here: l.here})
			return
		}
	}
	if o := p.outer(k - 1); p.looked(o) {
		return
	} else if p.called(o) {
		up = p[o-1]
	}
	s.add(p[k-1].line(), Import{Raw: asCall(l.name, s.fc.src[p[k].node.EndByte():up.node.EndByte()]), Lazy: up.lazy})
}

// looked reports a value that is only looked at, or dropped: a condition, a
// comparison, typeof. One deep in a long expression is not followed out of it.
func (p trail) looked(k int) bool {
	for range 50 {
		if k = p.outer(k); k == 0 {
			return false
		}
		field := p[k].field
		switch up := p[k-1]; up.typ {
		case "expression_statement", "sequence_expression", "unary_expression", "type_query":
			return true
		case "if_statement", "while_statement", "do_statement", "for_statement":
			return true // its body is no value
		case "ternary_expression":
			if field == "condition" {
				return true
			}
		case "binary_expression":
			op := up.node.ChildByFieldName("operator")
			if op == nil {
				return false
			}
			switch op.Type() {
			case "&&":
				if field == "left" {
					return true
				}
			case "||", "??":
			default:
				return true
			}
		default:
			return false
		}
		k--
	}
	return false
}

// isThisFile reports the address of this file, or its name.
func (s *loaderSearch) isThisFile(n *sitter.Node) bool {
	switch string(s.text(n)) {
	case "import.meta.url", "import.meta.filename", "__filename":
		return true
	}
	if n.Type() == "member_expression" {
		l, ok := s.known(n.ChildByFieldName("object"))
		return ok && l.kind == meta && (s.property(n) == "url" || s.property(n) == "filename")
	}
	l, ok := s.known(n)
	return ok && l.kind == fileURL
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
		name, o := s.property(up.node), p.outer(k-1)
		switch {
		case name == "meta":
			s.use(p, k-1, loader{kind: meta, name: "import.meta"})
		case !p.called(o):
		case name == "defer" || name == "source":
			s.load(p[o-1], "import."+name, true, true)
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
	next := s.fc.src[at+len("from"):]
	next = next[len(leadingGap.Find(next)):]
	if len(next) == 0 || next[0] != '"' && next[0] != '\'' {
		return
	}
	// export { a } with from on the next line: two statements to the grammar.
	if export := s.export; p[k].typ == "identifier" && export >= 0 {
		s.export = -1
		if exportedNames.Match(s.fc.src[export:at]) {
			s.notRead(export, at)
			return
		}
	}
	if p[k-1].typ != "ERROR" && p[k].typ != "ERROR" || k > 1 && p[k-2].typ == "import_statement" {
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
	if len(args) < 2 || !s.ofThisFile(args[1]) {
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

// ofThisFile reports what is put together from this file's address.
func (s *loaderSearch) ofThisFile(n *sitter.Node) bool {
	const most = 100
	if text := s.text(n); len(text) > most {
		return false
	} else if bytes.Contains(text, []byte("import.meta.url")) {
		return true
	}
	var in func(n *sitter.Node) bool
	in = func(n *sitter.Node) bool {
		return s.isThisFile(n) || slices.ContainsFunc(firstChildren(n, most), in)
	}
	return in(n)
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
		out[i] = unwrapped(n)
	}
	return out
}

// unwrapped is a value without brackets and types.
func unwrapped(n *sitter.Node) *sitter.Node {
	for slices.Contains([]string{"parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression"}, n.Type()) {
		inner := firstChildren(n, 1)
		if len(inner) == 0 {
			break
		}
		n = inner[0]
	}
	return n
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
	leadingGap    = regexp.MustCompile(`^` + jsGap)
	exportedNames = regexp.MustCompile(`^export` + jsGap + `(?:type` + jsGap + `)?\{(?:/\*(?:[^*]|\*+[^*/])*\*+/|//[^\n]*\n|[^{}])*\}` + jsGap + `$`)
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
func eachWord(src []byte, root *sitter.Node, asked func([]byte) bool, fn func(p trail, at int)) {
	// word is where the next one asked for stands. It is asked for only when it
	// is come to, so that what fn learns of names counts for those after it.
	word, end := 0, 0
	next := func() {
		for word = end; word < len(src); word = end {
			n := inWord(src[word:])
			if n == 0 {
				_, n = utf8.DecodeRune(src[word:])
				end = word + n
				continue
			}
			for end = word; n > 0; n = inWord(src[end:]) {
				end += n
			}
			if asked(src[word:end]) {
				return
			}
		}
	}
	next()
	if word == len(src) {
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
			for ; word < int(end); next() {
				if st.typ == "ERROR" {
					fn(p, word)
				}
			}
		}
		if cur.GoToFirstChild() {
			for more := true; more && word < len(src); more = cur.GoToNextSibling() {
				c := cur.CurrentNode()
				passed(c.StartByte())
				if word < int(c.EndByte()) {
					visit(st)
				}
			}
			cur.GoToParent()
		} else if word < len(src) && word == int(n.StartByte()) {
			fn(p, word)
			next()
		}
		passed(n.EndByte())
		p = p[:len(p)-1]
	}
	visit(step{from: 0, to: len(src)})
}

// inWord is the length of the character text begins with, if a name can have it
// in it, as the language says, and 0 if not. Bytes that are no text are none.
func inWord(text []byte) int {
	if len(text) == 0 {
		return 0
	}
	if c := text[0]; c < utf8.RuneSelf {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' {
			return 1
		}
		return 0
	}
	r, n := utf8.DecodeRune(text)
	if n > 1 && (r == '\u200c' || r == '\u200d' || unicode.In(r, unicode.L, unicode.Nl, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc,
		unicode.Other_ID_Start, unicode.Other_ID_Continue)) {
		return n
	}
	return 0
}
