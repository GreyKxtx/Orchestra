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
// importScripts(…), jest.mock(…), vi.mock(…), Module._load(…), eval("require"),
// module[name], a word written with escapes, a property that was given a loader
// (that it was is told), import.meta, module or module.parent handed on whole,
// import.meta.url handed on or kept in a property, and in comments
// /// <reference/> and import(…).
func scriptImports(fc *fileCtx, root *sitter.Node, add func(line int, i Import)) {
	s := &loaderSearch{fc: fc, names: map[string]map[int]loader{
		"require":       {wholeFile: {kind: loads, name: "require", here: true, sure: true}},
		"createRequire": {wholeFile: {kind: makes, name: "createRequire", sure: true}},
	}}
	// Each round knows the names of the one before, until there is nothing new.
	const most = 8
	for round := 1; round <= most; round++ {
		s.rows, s.news, s.changed, s.unread, s.export = nil, nil, false, -1, -1
		s.givenAt, s.loaderAt, s.last = map[nameIn]int{}, map[nameIn]int{}, round == most
		eachWord(fc.src, root, func(w []byte) bool {
			switch string(w) {
			case "import", "from", "URL", "export":
				return true
			}
			_, ok := s.names[string(w)]
			return ok
		}, s.take)
		if !s.changed && !s.doubt() {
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
	nothing                      // a parameter, whatever it is given
)

// loader is a value that loads files, or leads to one that does.
type loader struct {
	kind  loaderKind
	name  string // how it is told
	here  bool   // what is relative is taken for relative to this file's folder
	sure  bool   // and that is so: it is this file's own, and its name is given nothing else
	mixed bool   // its name is given values of several kinds
	given bool   // its name is given to it in this file
}

// wholeFile is where a name is known that no function declares; the others are
// told by where the function begins.
const wholeFile = -1

// nameIn is a name in a function.
type nameIn struct {
	name string
	in   int
}

// idle reports a value that is no loader itself: handing it on is not told.
func (l loader) idle() bool { return l.kind >= mainModule }

type loaderSearch struct {
	fc     *fileCtx
	names  map[string]map[int]loader // by the function that declares it
	rows   []Import
	unread int // where the last statement that could not be read begins
	export int // the last word export

	// Of this round:
	changed           bool
	last              bool
	news              map[string]int // the names that were given a loader not known of before, and where
	givenAt, loaderAt map[nameIn]int // how often a name is given something, and how often a loader
}

func (s *loaderSearch) text(n *sitter.Node) []byte { return s.fc.src[n.StartByte():n.EndByte()] }

func (s *loaderSearch) add(line int, i Import) {
	i.Line = line
	s.rows = append(s.rows, i)
}

// tell tells of a loader that is handed on, by the node that is its value.
func (s *loaderSearch) tell(at step, l loader) { s.add(at.line(), Import{Raw: asValue(l.name)}) }

// in is where the function around p[k] begins, or wholeFile.
func (p trail) in(k int) int {
	if p[k].fn < 0 {
		return wholeFile
	}
	return int(p[p[k].fn].node.StartByte())
}

// known is what a name stands for at p[k], as the innermost function that
// declares it says, and which one that is.
func (s *loaderSearch) known(p trail, k int, name string) (l loader, in int, ok bool) {
	all := s.names[name]
	l, ok = all[wholeFile]
	if len(all) == 0 || len(all) == 1 && ok {
		return l, wholeFile, ok
	}
	const most = 100 // functions in one another; deeper ones are told
	at := p[k].fn
	for range most {
		if at < 0 {
			return l, wholeFile, ok
		}
		if l, ok := all[p.in(at)]; ok {
			return l, p.in(at), true
		}
		at = p[at-1].fn // the root is no function
	}
	return loader{kind: loads, name: "require", mixed: true}, wholeFile, true
}

// valueOf is what an expression beside p[k] is, if it is a name.
func (s *loaderSearch) valueOf(p trail, k int, n *sitter.Node) (loader, bool) {
	if n = unwrapped(n); n.Type() != "identifier" {
		return loader{}, false
	}
	l, _, ok := s.known(p, k, string(s.text(n)))
	return l, ok && !l.mixed
}

// doubt takes the names that are given anything but loaders for not surely one
// of this file, once all of them are known, and reports whether there are new
// ones.
func (s *loaderSearch) doubt() bool {
	for at, n := range s.givenAt {
		if l := s.names[at.name][at.in]; l.sure && n != s.loaderAt[at] {
			l.sure = false
			s.names[at.name][at.in] = l
			s.changed = true
		}
	}
	return s.changed
}

// bind gives a value to a name, at p[k]: at a declaration in the function it
// stands in, or at an assignment to one that may be declared anywhere.
func (s *loaderSearch) bind(name *sitter.Node, p trail, k int, declared bool, l loader) {
	key, in := string(s.text(name)), p.in(k)
	if !declared {
		_, in, _ = s.known(p, k, key)
	}
	l.given = true
	s.loaderAt[nameIn{key, in}]++
	had, ok := s.names[key][in]
	if ok && had.kind == nothing {
		l.sure = false
	} else if ok {
		l.here, l.sure = had.here && l.here, had.sure && l.sure
		if l.mixed = l.mixed || had.mixed || had.kind != l.kind || had.name != l.name; l.mixed {
			if had.kind < l.kind {
				l.kind = had.kind
			}
			l.name = "require"
		}
	}
	if !ok || had != l {
		s.set(key, in, l)
		if s.news == nil {
			s.news = map[string]int{}
		}
		s.news[key] = p[k].line()
	}
}

func (s *loaderSearch) set(name string, in int, l loader) {
	if s.names[name] == nil {
		s.names[name] = map[int]loader{}
	}
	s.names[name][in] = l
	s.changed = true
}

// step is a node on the way from the root to a word, and trail the whole way.
type step struct {
	node  *sitter.Node
	typ   string
	field string // what it is to the node above
	lazy  bool   // it runs when a function around it does
	fn    int    // where in the trail that function is, or -1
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
	k := len(p) - 1
	if p[k].typ != "property_identifier" && word != "require" && word != "createRequire" && p.parameter(k) {
		if in := p.in(k); s.names[word] != nil {
			if _, ok := s.names[word][in]; !ok {
				s.set(word, in, loader{kind: nothing})
			}
		}
	}
	l, in, ok := s.known(p, k, word)
	if !ok || l.kind == nothing {
		return
	}
	// The name createRequire is imported before it is used.
	if word != "createRequire" && strings.Contains(p[k].typ, "identifier") && p.declares(k) {
		s.givenAt[nameIn{word, in}]++
	}
	l.sure = l.sure && !s.last
	s.word(p, word, l)
}

// parameter reports the name of a parameter of the function around it, by
// itself or in a pattern. AMD and bundles call the loader so, thus it is not
// asked of require.
func (p trail) parameter(k int) bool {
	if !p.declares(k) {
		return false
	}
	for k > 0 && (strings.HasSuffix(p[k-1].typ, "_pattern") || p[k-1].typ == "required_parameter" || p[k-1].typ == "optional_parameter") {
		k--
	}
	fn := p[k].fn
	return fn >= 0 && (p[k-1].typ == "formal_parameters" && fn == k-2 || p[k-1].typ == "arrow_function" && fn == k-1 && p[k].field == "parameter")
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
	if k == 0 || !(p[k-1].typ == "member_expression" && p[k].field == "property" || p[k-1].typ == "subscript_expression" && p[k].field == "index") {
		return ""
	}
	if x := p[k-1].node.ChildByFieldName("object"); x != nil {
		return s.path(x)
	}
	return ""
}

// path is a.b.c as it is written, without types and the global object.
func (s *loaderSearch) path(x *sitter.Node) string {
	const most = 60
	x = unwrapped(x)
	text := string(s.text(x)[:min(most, x.EndByte()-x.StartByte())])
	text = strings.NewReplacer("?.", ".", "!", "", " ", "").Replace(text)
	for _, global := range []string{"globalThis.", "window.", "global.", "self."} {
		text = strings.TrimPrefix(text, global)
	}
	return text
}

// ofModule reports whose require x.require is: of a module, and of this one.
func (s *loaderSearch) ofModule(p trail, k int, x *sitter.Node) (here, ok bool) {
	switch path := s.path(x); {
	case slices.Contains([]string{"module", "globalThis", "window", "global", "self"}, path):
		return true, true
	case strings.HasPrefix(path, "module.") && path != "module.exports", strings.HasPrefix(path, "require.main"), strings.HasPrefix(path, "process.mainModule"):
		return false, true
	}
	l, ok := s.valueOf(p, k, x)
	return false, ok && l.kind == mainModule
}

// takenFrom says the same of a name taken out of something by the pattern p[k]
// is in. Out of what is not known to be a module, it is taken for this one's.
func (s *loaderSearch) takenFrom(p trail, k int) (here bool) {
	i := k
	for i > 0 && strings.HasSuffix(p[i-1].typ, "_pattern") {
		i--
	}
	if i == 0 || i < k-1 {
		return i > 0 && !strings.Contains(p[i-1].typ, "assignment_expression") && p[i-1].typ != "variable_declarator"
	}
	from := p[i-1].node.ChildByFieldName("value")
	if from == nil {
		from = p[i-1].node.ChildByFieldName("right")
	}
	if from == nil {
		return true
	}
	here, ok := s.ofModule(p, i-1, from)
	return here || !ok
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
			l.sure, l.here = false, l.here && s.takenFrom(p, k-1)
			s.give(p[k-1].node.ChildByFieldName("value"), p, k-1, l)
		}
	case property:
		if s.owner(p, k) == "" {
			return
		}
		here, ok := s.ofModule(p, k, p[k-1].node.ChildByFieldName("object"))
		if !ok && word == "require" {
			return
		}
		if ok {
			l.here = l.here && here
		}
		if word == "require" {
			l.sure = false
		}
		s.use(p, k-1, l)
	case p[k].typ == "identifier", p[k].typ == "shorthand_property_identifier", p[k].typ == "shorthand_property_identifier_pattern", p[k].typ == "ERROR":
		switch {
		case k > 0 && p[k-1].typ == "import_specifier" && l.kind == makes:
			if name := p[k-1].node.ChildByFieldName("alias"); name != nil && p[k].field == "name" {
				s.bind(name, p, 0, true, l)
			}
		case !p.declares(k):
			s.use(p, k, l)
		case p[k].typ == "shorthand_property_identifier_pattern" && l.kind == loads && word == "require" && l.here && !s.takenFrom(p, k):
			l.here = false
			s.bind(p[k].node, p, k, !p.assigned(k), l) // const { require } = require.main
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
	s.bind(to, p, k, !p.assigned(k), l)
}

// assigned reports a pattern, or a name in one, that declares nothing.
func (p trail) assigned(k int) bool {
	for k > 0 && strings.HasSuffix(p[k].typ, "_pattern") {
		k--
	}
	return p[k].typ == "assignment_expression" || p[k].typ == "for_in_statement"
}

// ofMeta is what import.meta has under a name; false: nothing that loads.
func ofMeta(name string) (loader, bool) {
	l := loader{kind: otherwise, name: "import.meta." + name, sure: true}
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
			s.load(up, l, up.lazy)
			return
		case resolves: // a second argument may name other folders
			l.sure = l.sure && len(s.arguments(up.node, 2)) < 2
			s.load(up, l, true)
			return
		case otherwise:
			s.add(up.line(), Import{Raw: l.told(asCall(l.name, s.fc.src[p[k].node.EndByte():up.node.EndByte()])), Lazy: true})
			return
		case makes:
			made := loader{kind: loads, name: "require"}
			if args := s.arguments(up.node, 1); len(args) > 0 {
				made.here, made.sure = s.isThisFile(p, k, args[0])
				made.sure = made.sure && l.sure
			}
			s.use(p, k-1, made)
			return
		}
	case (up.typ == "member_expression" || up.typ == "subscript_expression") && p[k].field == "object":
		s.member(p, k, l)
		return
	case up.typ == "variable_declarator" && p[k].field == "value":
		if s.given(up.node.ChildByFieldName("name"), p, k-1, true, l) {
			return
		}
	case (up.typ == "assignment_expression" || up.typ == "augmented_assignment_expression") && p[k].field == "right":
		if s.given(up.node.ChildByFieldName("left"), p, k-1, false, l) {
			s.use(p, k-1, l) // it is the assignment's value too
			return
		}
	}
	if !l.idle() && !p.looked(k) {
		s.tell(p[k], l)
	}
}

// given gives a value to a name, or the parts of import.meta to several.
func (s *loaderSearch) given(to *sitter.Node, p trail, k int, declared bool, l loader) bool {
	if to == nil {
		return false
	}
	if to.Type() == "identifier" {
		s.bind(to, p, k, declared, l)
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
		part.sure = l.sure
		switch {
		case !ok:
		case name.Type() == "identifier" || name.Type() == "shorthand_property_identifier_pattern":
			s.bind(name, p, k, declared, part)
		case !part.idle():
			s.tell(p[k], part)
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
			part.sure = l.sure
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
			s.use(p, k-1, loader{kind: resolves, name: "require.resolve", here: l.here, sure: l.sure})
			return
		}
	}
	if o := p.outer(k - 1); p.looked(o) {
		return
	} else if p.called(o) {
		up = p[o-1]
	}
	s.add(p[k-1].line(), Import{Raw: l.told(asCall(l.name, s.fc.src[p[k].node.EndByte():up.node.EndByte()])), Lazy: up.lazy})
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

// isThisFile reports the address of this file, or its name, for an expression
// in p[k-1], and whether it surely is that.
func (s *loaderSearch) isThisFile(p trail, k int, n *sitter.Node) (is, sure bool) {
	switch string(s.text(n)) {
	case "import.meta.url", "import.meta.filename", "__filename":
		return true, true
	}
	if n.Type() == "member_expression" {
		l, ok := s.valueOf(p, k, n.ChildByFieldName("object"))
		return ok && l.kind == meta && (s.property(n) == "url" || s.property(n) == "filename"), l.sure
	}
	l, ok := s.valueOf(p, k, n)
	return ok && l.kind == fileURL, l.sure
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
		s.load(up, loader{name: "import", here: true, sure: true}, true)
	case up.typ == "member_expression":
		name, o := s.property(up.node), p.outer(k-1)
		switch {
		case name == "meta":
			s.use(p, k-1, loader{kind: meta, name: "import.meta", sure: true})
		case !p.called(o):
		case name == "defer" || name == "source":
			s.load(p[o-1], loader{name: "import." + name, here: true, sure: true}, true)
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
func (s *loaderSearch) load(call step, l loader, lazy bool) {
	args := s.arguments(call.node, 1)
	if len(args) == 0 {
		return
	}
	raw, ok := s.literal(args[0])
	if !ok || !l.here && strings.HasPrefix(raw, ".") {
		raw = l.told(callOf(l.name, s.text(args[0])))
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
	if len(args) < 2 || !s.ofThisFile(p, k, args[1]) {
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
		if is, sure := s.isThisFile(p, k, args[1]); !is || !sure {
			raw += unknownFolder
		}
	}
	s.add(p[k-1].line(), Import{Raw: raw, Lazy: true})
}

// ofThisFile reports what is put together from this file's address.
func (s *loaderSearch) ofThisFile(p trail, k int, n *sitter.Node) bool {
	const most = 100
	if text := s.text(n); len(text) > most {
		return false
	} else if bytes.Contains(text, []byte("import.meta.url")) {
		return true
	}
	var in func(n *sitter.Node) bool
	in = func(n *sitter.Node) bool {
		is, _ := s.isThisFile(p, k, n)
		return is || slices.ContainsFunc(firstChildren(n, most), in)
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

// unknownFolder ends what is told of a relative path that is of another
// folder than the file's, or may be.
const unknownFolder = " (from an unknown folder)"

var relativeText = regexp.MustCompile("[\"'`]\\.")

// told is a call to l as it is told.
func (l loader) told(call string) string {
	if l.sure || strings.HasSuffix(call, " (as a value)") || !relativeText.MatchString(call) {
		return call
	}
	return call + unknownFolder
}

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
		st := step{node: n, typ: n.Type(), field: cur.CurrentFieldName(), lazy: up.lazy, fn: up.fn}
		switch st.typ {
		case "function_declaration", "function_expression", "arrow_function", "method_definition", "generator_function", "generator_function_declaration":
			st.lazy, st.fn = true, len(p)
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
	visit(step{fn: -1})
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
