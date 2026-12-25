package secreview

import (
	"context"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"unicode"

	sitter "github.com/smacker/go-tree-sitter"
)

// webTop is what a file declares outside of its functions.
type webTop struct {
	line, end int
	class     bool
	// plain: to make one of the class runs nothing of the project but its
	// constructor.
	plain   bool
	changed []piece // where it is given something else
}

// webDecl is a name as one scope has it.
type webDecl struct {
	line, end int
	given     bool
	outside   bool // of every function and block
	changed   bool
	at        []piece
}

type webScope struct {
	end   uint32
	names map[string]*webDecl
	in    bool // a function, which "var" belongs to
}

// span is a node, by where it is: the same expression is met as another node
// each time it is asked for.
type span [2]uint32

func spanOf(n *sitter.Node) span { return span{n.StartByte(), n.EndByte()} }

// webUses notes the names of a script. It goes over the tree twice: a name may
// be declared below the place it is used in.
type webUses struct {
	*webFile
	noted
	scopes map[uint32][]*webScope // by where their nodes begin, from outer to inner
	bound  map[uint32]bool        // where a name is declared, and not used
	called map[span]bool
	picked map[span]bool
	passed map[span]bool
	based  map[span]bool // only something of it is used
	names  map[string][]*webDecl
}

// typesOnly are the parts of TypeScript that are gone when it runs.
var typesOnly = []string{"type_annotation", "type_arguments", "type_parameters", "interface_declaration", "type_alias_declaration", "function_signature",
	"method_signature", "abstract_method_signature", "ambient_declaration", "implements_clause", "import_statement", "comment", "asserts_annotation", "type_predicate_annotation"}

func isFunctionNode(kind string) bool {
	switch kind {
	case "function_declaration", "function", "function_expression", "arrow_function", "method_definition", "generator_function_declaration", "generator_function":
		return true
	}
	return false
}

func isScopeNode(kind string) bool {
	switch kind {
	case "program", "statement_block", "for_statement", "for_in_statement", "catch_clause", "switch_body", "class_static_block":
		return true
	}
	return isFunctionNode(kind)
}

func (w *webFile) noteUses() error {
	u := &webUses{webFile: w, noted: newNoted(), scopes: map[uint32][]*webScope{}, bound: map[uint32]bool{},
		called: map[span]bool{}, picked: map[span]bool{}, passed: map[span]bool{}, based: map[span]bool{}, names: map[string][]*webDecl{}}
	root := w.tree.RootNode()
	var open []*webScope
	leave := func(n *sitter.Node, closed func(*webScope)) {
		for len(open) > 1 && n.StartByte() >= open[len(open)-1].end {
			if closed != nil {
				closed(open[len(open)-1])
			}
			open = open[:len(open)-1]
		}
	}
	err := walkInto(w.ctx, root, func(n *sitter.Node) bool {
		tick()
		kind := n.Type()
		if slices.Contains(typesOnly, kind) {
			return false
		}
		leave(n, nil)
		u.declare(open, n, kind)
		if isScopeNode(kind) {
			s := &webScope{end: n.EndByte(), names: map[string]*webDecl{}, in: isFunctionNode(kind) || kind == "program"}
			u.scopes[n.StartByte()] = append(u.scopes[n.StartByte()], s)
			open = append(open, s)
			u.given(s, n, kind)
		}
		return true
	})
	if err != nil {
		return err
	}
	open = nil
	next := map[uint32]int{}
	err = walkInto(w.ctx, root, func(n *sitter.Node) bool {
		tick()
		kind := n.Type()
		if slices.Contains(typesOnly, kind) {
			return false
		}
		leave(n, func(s *webScope) {
			for name := range s.names {
				u.names[name] = u.names[name][:len(u.names[name])-1]
			}
		})
		if isScopeNode(kind) {
			at := n.StartByte()
			s := u.scopes[at][next[at]]
			next[at]++
			for name, d := range s.names {
				u.names[name] = append(u.names[name], d)
			}
			open = append(open, s)
		}
		u.visit(n, kind)
		return true
	})
	if err != nil {
		return err
	}
	if len(u.scopes[root.StartByte()]) > 0 {
		for name, d := range u.scopes[root.StartByte()][0].names {
			t := w.facts.tops[name]
			t.line, t.end, t.changed = d.line, d.end, d.at
			w.facts.tops[name] = t
		}
	}
	w.index.uses[w.src.Path] = u.done()
	return nil
}

func lineOf(n *sitter.Node) int { return int(n.StartPoint().Row) + 1 }

// declare notes the names a node declares in the scopes around it.
func (u *webUses) declare(open []*webScope, n *sitter.Node, kind string) {
	if len(open) == 0 {
		return
	}
	top := open[len(open)-1]
	switch kind {
	case "variable_declaration": // var is of the whole function
		for i := len(open) - 1; i >= 0 && i > len(open)-maxLook; i-- {
			if open[i].in {
				top = open[i]
				break
			}
		}
		fallthrough
	case "lexical_declaration":
		for _, d := range kids(n) {
			u.bind(top, d.ChildByFieldName("name"), d, false, len(open) == 1)
		}
	case "function_declaration", "generator_function_declaration", "enum_declaration", "class_declaration", "abstract_class_declaration":
		name := n.ChildByFieldName("name")
		u.bind(top, name, n, false, len(open) == 1)
		if len(open) == 1 && strings.HasSuffix(kind, "class_declaration") {
			u.facts.tops[u.word(name)] = webTop{class: true, plain: u.plainClass(n)}
		}
	}
}

// given notes what a function, a loop or a catch gives to its own code.
func (u *webUses) given(s *webScope, n *sitter.Node, kind string) {
	switch {
	case kind == "catch_clause":
		u.bind(s, n.ChildByFieldName("parameter"), n, true, false)
	case kind == "for_in_statement" && n.ChildByFieldName("kind") != nil:
		u.bind(s, n.ChildByFieldName("left"), n, true, false)
	case isFunctionNode(kind):
		if name := n.ChildByFieldName("name"); name != nil && (kind == "function" || kind == "function_expression" || kind == "generator_function") {
			u.bind(s, name, n, false, false)
		}
		u.bind(s, n.ChildByFieldName("parameter"), n, true, false)
		for _, p := range kids(n.ChildByFieldName("parameters")) {
			q := p
			if of := p.ChildByFieldName("pattern"); of != nil {
				q = of
				if c := p.NamedChild(0); c != nil && c.Type() == "accessibility_modifier" {
					u.web.members[u.word(q)] = true // it is a member as well
				}
			}
			u.bind(s, q, p, true, false)
		}
	}
}

// bind notes the names of a pattern. What stands for a name that is not given
// is used and not declared.
func (u *webUses) bind(s *webScope, pattern, decl *sitter.Node, given, outside bool) {
	if pattern == nil {
		return
	}
	at := nodePlace("", decl)
	left := []*sitter.Node{pattern}
	for len(left) > 0 {
		n := left[len(left)-1]
		left = left[:len(left)-1]
		tick()
		switch n.Type() {
		case "identifier", "type_identifier", "shorthand_property_identifier_pattern":
			name := u.word(n)
			u.bound[n.StartByte()] = true
			if had := s.names[name]; had != nil {
				had.changed = true
			} else {
				s.names[name] = &webDecl{line: at.Line, end: at.EndLine, given: given, outside: outside}
			}
		case "assignment_pattern", "object_assignment_pattern":
			if l := n.ChildByFieldName("left"); l != nil {
				left = append(left, l)
			}
		case "pair_pattern":
			if v := n.ChildByFieldName("value"); v != nil {
				left = append(left, v)
			}
		case "object_pattern", "array_pattern", "rest_pattern":
			left = append(left, kids(n)...)
		}
	}
}

// plainClass: nothing but its constructor runs when one of the class is made.
func (u *webUses) plainClass(n *sitter.Node) bool {
	for _, k := range kids(n) {
		if k.Type() == "class_heritage" {
			return false
		}
	}
	for _, k := range kids(n.ChildByFieldName("body")) {
		if k.Type() != "public_field_definition" && k.Type() != "field_definition" {
			continue
		}
		if v := k.ChildByFieldName("value"); v != nil {
			switch v.Type() {
			case "string", "number", "true", "false", "null", "undefined", "arrow_function", "function", "function_expression", "regex":
			default:
				if !slices.Contains([]string{"object", "array"}, v.Type()) || len(kids(v)) > 0 {
					return false
				}
			}
		}
	}
	return true
}

func (u *webUses) inner(n *sitter.Node) *sitter.Node {
	for n != nil {
		switch n.Type() {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression", "await_expression", "spread_element":
			if n = n.NamedChild(0); n == nil {
				return nil
			}
			continue
		}
		break
	}
	return n
}

func (u *webUses) pass(n *sitter.Node) {
	if n = u.inner(n); n != nil {
		u.passed[spanOf(n)] = true
	}
}

// holds says whether a value given to a member may be a function.
func holds(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	switch n.Type() {
	case "string", "number", "true", "false", "null", "undefined", "object", "array", "template_string", "regex", "binary_expression", "unary_expression", "new_expression":
		return false
	}
	return true
}

func (u *webUses) visit(n *sitter.Node, kind string) {
	switch kind {
	case "call_expression":
		if f := u.inner(n.ChildByFieldName("function")); f != nil {
			for f != nil && f.Type() == "subscript_expression" {
				f = u.inner(f.ChildByFieldName("object"))
				if f != nil {
					u.picked[spanOf(f)] = true
				}
			}
			if f != nil {
				u.called[spanOf(f)] = true
			}
		}
		if a := n.ChildByFieldName("arguments"); a != nil && a.Type() == "arguments" {
			for _, k := range kids(a) {
				u.pass(k)
			}
		}
	case "new_expression":
		c := u.inner(n.ChildByFieldName("constructor"))
		if names := u.webFile.names(c); names != nil && names[0] != "this" {
			u.note(n, use{name: strings.Join(names, "."), kind: useNew, called: true, ref: goRef{ops: u.pathOf(names)}})
			u.based[spanOf(c)] = len(names) == 1
		} else if c != nil {
			u.called[spanOf(c)] = true
		}
		for _, k := range kids(n.ChildByFieldName("arguments")) {
			u.pass(k)
		}
	case "pair":
		v := n.ChildByFieldName("value")
		u.pass(v)
		if holds(v) {
			u.web.members[u.key(n)] = true
		}
	case "public_field_definition", "field_definition":
		v := n.ChildByFieldName("value")
		u.pass(v)
		if holds(v) {
			for _, field := range []string{"name", "property"} {
				if name := n.ChildByFieldName(field); name != nil {
					u.web.members[u.word(name)] = true
				}
			}
		}
	case "method_definition":
		u.web.members[u.word(n.ChildByFieldName("name"))] = true
	case "variable_declarator":
		u.pass(n.ChildByFieldName("value"))
	case "assignment_expression", "augmented_assignment_expression":
		l, r := u.inner(n.ChildByFieldName("left")), n.ChildByFieldName("right")
		u.pass(r)
		if l != nil && l.Type() == "member_expression" && holds(r) {
			u.web.members[u.word(l.ChildByFieldName("property"))] = true
		}
		u.change(l, n)
	case "update_expression":
		u.change(u.inner(n.ChildByFieldName("argument")), n)
	case "return_statement", "array", "jsx_expression":
		for _, k := range kids(n) {
			u.pass(k)
		}
	case "arrow_function":
		u.pass(n.ChildByFieldName("body"))
	case "jsx_opening_element", "jsx_closing_element", "jsx_self_closing_element":
		if name := n.ChildByFieldName("name"); name != nil && name.Type() == "identifier" {
			if s := u.word(name); s == "" || !unicode.IsUpper([]rune(s)[0]) || kind == "jsx_closing_element" {
				u.bound[name.StartByte()] = true // an element of the page
			}
		}
	case "member_expression":
		o := u.inner(n.ChildByFieldName("object"))
		if o == nil {
			break
		}
		u.based[spanOf(o)] = true
		at := spanOf(n)
		names := u.webFile.names(n)
		if !u.called[at] && !u.passed[at] && (len(names) != 2 || u.facts.imports[names[0]].file == "") {
			break
		}
		p := n.ChildByFieldName("property")
		of := use{name: u.word(p), kind: useMember, called: u.called[at], picked: u.picked[at]}
		if names != nil {
			if names[0] == "this" {
				if s, ok := u.index.enclosing(u.src.Path, lineOf(n)); ok && len(names) == 2 {
					if class, _, in := strings.Cut(s.Name, "."); in {
						of.ref.ops = []string{"this", class, names[1]}
					}
				}
			} else {
				of.ref.ops = u.pathOf(names)
			}
		}
		u.note(p, of)
	case "export_specifier": // whoever takes it looks it up
		for _, k := range kids(n) {
			u.bound[k.StartByte()] = true
		}
	case "super":
		if u.called[spanOf(n)] {
			u.note(n, use{name: "super", kind: useLost})
		}
	case "ERROR":
		u.note(n, use{name: "code that cannot be read", kind: useLost})
	case "identifier", "shorthand_property_identifier":
		u.ident(n)
	}
	if n.IsMissing() {
		u.note(n, use{name: "code that cannot be read", kind: useLost})
	}
}

func (u *webUses) note(n *sitter.Node, of use) { u.add(lineOf(n), of) }

// pathOf is a path that means the same outside of the function it stands in.
// Else nil, but for a name of the function that the file has only once.
func (u *webUses) pathOf(names []string) []string {
	if in := u.names[names[0]]; len(in) > 0 && !in[len(in)-1].outside {
		if _, imported := u.facts.imports[names[0]]; imported || u.many[names[0]] {
			return nil
		}
	}
	return names
}

func (u *webUses) change(n, by *sitter.Node) {
	for n != nil && n.Type() == "subscript_expression" { // allowed["x"] = true
		n = u.inner(n.ChildByFieldName("object"))
	}
	if n == nil {
		return
	}
	if n.Type() == "identifier" {
		if in := u.names[u.word(n)]; len(in) > 0 {
			d := in[len(in)-1]
			if d.changed = true; d.outside && len(d.at) <= maxGuesses {
				d.at = append(d.at, u.piece(by, u.word(n)+" is given something"))
			}
		} else {
			u.web.shared[u.word(n)] = true
		}
	}
}

func (u *webUses) ident(n *sitter.Node) {
	name, at := u.word(n), spanOf(n)
	if u.bound[n.StartByte()] {
		return
	}
	if n.Type() == "shorthand_property_identifier" {
		u.web.members[name] = true
	}
	in := u.names[name]
	if len(in) == 0 || in[len(in)-1].outside {
		if u.based[at] && !u.called[at] && len(in) == 0 {
			if _, imported := u.facts.imports[name]; imported {
				return // what is taken of it is looked up
			}
		}
		u.note(n, use{name: name, ref: goRef{ops: []string{name}}, called: u.called[at], picked: u.based[at]})
		return
	}
	d := in[len(in)-1]
	if d.line == lineOf(n) || d.given && u.based[at] && !u.called[at] {
		return
	}
	of := use{name: name, kind: useLocal, line: int32(d.line), end: int32(d.end), changed: d.changed}
	if d.given {
		of.kind = useGiven
	}
	u.note(n, of)
}

// walkInto is walk that goes below a node only when visit says so.
func walkInto(ctx context.Context, n *sitter.Node, visit func(*sitter.Node) bool) error {
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visit(c.CurrentNode()) && c.GoToFirstChild() {
			continue
		}
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return nil
			}
		}
	}
}

// ---- when all files were read ----

func (l *lookup) webUse(u *use) {
	file, names := l.src.Path, u.ref.ops
	c := l.of
	if u.kind == useMember {
		l.webMember(u)
		return
	}
	if len(names) == 0 {
		l.unsure(u.name)
		return
	}
	f := c.web.files[file]
	if u.kind == useName {
		if s, ok := c.scriptFunction(file, names[0]); ok {
			l.function(s.body)
			return
		}
	}
	in, name := file, names[0]
	if m, had := f.imports[name]; had {
		if m.file == "" {
			if !c.outsideModule(m.from) {
				l.unsure(u.name)
			}
			return
		}
		if in, name = c.declaredIn(file, names); in == "" {
			l.unsure(u.name)
			return
		}
		if s, ok := c.scriptFunction(in, name); ok && u.kind != useNew {
			l.function(s.body)
			return
		}
	} else if len(names) > 1 && u.kind == useNew {
		if _, had := f.tops[name]; had || !webWords[name] {
			l.unsure(u.name)
		}
		return
	}
	top, had := c.web.files[in].tops[name]
	switch {
	case had && u.kind == useNew && top.class:
		if s, ok := c.scriptFunction(in, name+".constructor"); ok {
			l.function(s.body)
		}
		if !top.plain {
			l.unsure(u.name)
		}
	case had:
		p := piece{file: in, line: top.line, end: top.end, name: name}
		if u.picked && top.class { // a static member, which is looked up
			return
		}
		if p.covers(l.at) && !l.at.covers(p) {
			l.unsure(u.name)
			return
		}
		l.code(p, true)
		l.changes(u.name, top.changed)
		if u.kind == useNew {
			l.unsure(u.name)
		}
	case in != file:
		l.unsure(u.name)
	default:
		// A script that is no module has the names of all others of the page.
		found := l.guess(u.name, func(key bodyKey) bool { f := c.web.files[key.file]; return f == nil || !f.module }, nameKey{name, "script", false})
		if !found && !webWords[name] || c.web.shared[name] {
			l.unsure(u.name)
		}
	}
}

// webMember looks up what is called on a value, or taken from it.
func (l *lookup) webMember(u *use) {
	c, file, names := l.of, l.src.Path, u.ref.ops
	if len(names) > 0 {
		c.steps = 2 * maxHandlerSteps
		if s, ok := c.find(file, names, 0); ok && len(s.body) > 0 {
			l.function(s.body)
			return
		}
		f := c.web.files[file]
		_, top := f.tops[names[0]]
		if m, had := f.imports[names[0]]; had {
			if m.file == "" && c.outsideModule(m.from) {
				return
			}
			known := false
			for i := len(names); i > 0 && !known; i-- { // a value, or the object it is taken of
				in, name := c.declaredIn(file, names[:i])
				t, ok := c.web.files[in].top(name)
				if !ok {
					continue
				}
				if known = true; !t.class {
					l.code(piece{file: in, line: t.line, end: t.end, name: name}, true)
				}
				l.changes(u.name, t.changed)
				if i == len(names) {
					return
				}
			}
			if !known {
				l.unsure(u.name)
				return
			}
		} else if !top && names[0] != "this" && webWords[names[0]] && !webAll[names[0]] && len(names) == 2 {
			return
		}
	}
	method := nameKey{u.name, "script", true}
	if !u.called {
		if len(l.named[method]) > 0 {
			l.unsure(u.name) // a value, or a method
			l.c.guessed = append(l.c.guessed, u.name)
		}
		return
	}
	found := l.guess(u.name, nil, method)
	if u.picked || !found && c.web.members[u.name] {
		l.unsure(u.name) // a function that was put there
	}
}

func (f *webFacts) top(name string) (t webTop, ok bool) {
	if f != nil {
		t, ok = f.tops[name]
	}
	return t, ok
}

// declaredIn follows an import to the file that declares the name. "" when
// it does not get there.
func (c *collector) declaredIn(file string, names []string) (in, name string) {
	for range maxDepth {
		f := c.web.files[file]
		if f == nil || len(names) == 0 {
			return "", ""
		}
		m, had := f.imports[names[0]]
		if !had {
			if _, own := f.tops[names[0]]; own && len(names) == 1 {
				return file, names[0]
			}
			return "", ""
		}
		file = m.file
		switch m.name {
		case "*":
			names = names[1:]
		case "default":
			to := c.web.files[file]
			if to == nil {
				return "", ""
			}
			names = append(slices.Clone(to.standard), names[1:]...)
		default:
			names = append([]string{m.name}, names[1:]...)
		}
	}
	return "", ""
}

// outsideModule says whether a script's import is known to be of no file of
// the project: it is a part of Node, or a package some package.json has from
// elsewhere. Any other may be another name for a folder of the project.
func (c *collector) outsideModule(from string) bool {
	if name, ok := strings.CutPrefix(from, "node:"); ok {
		from = name
	}
	first, rest, _ := strings.Cut(from, "/")
	if nodeModules[first] {
		return true
	}
	if strings.HasPrefix(first, "@") {
		second, _, _ := strings.Cut(rest, "/")
		first += "/" + second
	}
	if c.installed == nil {
		c.installed = map[string]bool{}
		own := []string{}
		for i := range c.index.facts.Files {
			f := &c.index.facts.Files[i]
			if path.Base(f.Path) != "package.json" || len(f.Text) > maxFileBytes {
				continue
			}
			var pkg struct {
				Name                                                                  string
				Dependencies, DevDependencies, PeerDependencies, OptionalDependencies map[string]string
			}
			if json.Unmarshal([]byte(f.Text), &pkg) != nil {
				continue
			}
			own = append(own, pkg.Name)
			for _, list := range []map[string]string{pkg.Dependencies, pkg.DevDependencies, pkg.PeerDependencies, pkg.OptionalDependencies} {
				for name, version := range list {
					local := strings.HasPrefix(version, "workspace:") || strings.HasPrefix(version, "file:") || strings.HasPrefix(version, "link:") || strings.HasPrefix(version, "portal:")
					if local {
						own = append(own, name)
					} else {
						c.installed[name] = true
					}
				}
			}
		}
		for _, name := range own {
			c.installed[name] = false
		}
	}
	return c.installed[first]
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// webWords are the names a script has without declaring them. One that is
// missing here is told as not known, and nothing is lost by it.
var webWords = words(`undefined NaN Infinity arguments globalThis window self global document navigator location history screen
	Object Function Array String Number Boolean Symbol BigInt Math Date RegExp JSON Map Set WeakMap WeakSet WeakRef Promise Proxy Reflect Intl Atomics
	ArrayBuffer SharedArrayBuffer DataView Int8Array Uint8Array Uint8ClampedArray Int16Array Uint16Array Int32Array Uint32Array Float32Array Float64Array BigInt64Array BigUint64Array
	Error TypeError RangeError SyntaxError ReferenceError EvalError URIError AggregateError DOMException
	eval parseInt parseFloat isNaN isFinite encodeURIComponent decodeURIComponent encodeURI decodeURI escape unescape
	setTimeout clearTimeout setInterval clearInterval setImmediate clearImmediate queueMicrotask requestAnimationFrame cancelAnimationFrame requestIdleCallback structuredClone
	console process Buffer require module exports __dirname __filename
	fetch Request Response Headers FormData URL URLSearchParams Blob File FileReader AbortController AbortSignal WebSocket EventSource XMLHttpRequest Worker MessageChannel BroadcastChannel
	TextEncoder TextDecoder ReadableStream WritableStream TransformStream crypto performance localStorage sessionStorage indexedDB caches atob btoa alert confirm prompt
	Event CustomEvent MessageEvent KeyboardEvent MouseEvent EventTarget Node Element HTMLElement DocumentFragment DOMParser XMLSerializer MutationObserver ResizeObserver IntersectionObserver
	getComputedStyle matchMedia addEventListener removeEventListener postMessage Image Audio Option CSS Notification chrome browser Deno Bun`)

// webAll have the names of all scripts of the page in them.
var webAll = words("window self global globalThis module exports")

var nodeModules = words(`assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain events fs http http2 https
	inspector module net os path perf_hooks process punycode querystring readline repl stream string_decoder sys test timers tls trace_events tty url util v8 vm
	wasi worker_threads zlib`)
