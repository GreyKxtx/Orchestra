package secreview

import (
	"context"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/execpolicy"
)

// TypeScript and JavaScript are read from their tree-sitter tree. A name that
// is declared more than once in a file, a parameter too, is not followed: the
// tree does not say which one is meant.

// parseTime is how long one file may take. A grammar can need far more for a
// text made for it than its size says.
const parseTime = 10 * time.Second

// parseTree is the one place this package parses with tree-sitter. nil when
// the text took too long.
func parseTree(ctx context.Context, ext string, src []byte) (*sitter.Tree, error) {
	lang := ckg.SitterLanguageFor(ext)
	if lang == nil {
		return nil, nil
	}
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)
	limited, cancel := context.WithTimeout(ctx, parseTime)
	defer cancel()
	tree, err := p.ParseCtx(limited, nil, src)
	if ctx.Err() != nil {
		if tree != nil {
			tree.Close()
		}
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, nil
	}
	return tree, nil
}

// walk visits a node and all below it with a cursor: no text is nested too
// deep for it, and it stops with the context.
func walk(ctx context.Context, n *sitter.Node, visit func(*sitter.Node)) error {
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	for {
		tick()
		if err := ctx.Err(); err != nil {
			return err
		}
		visit(c.CurrentNode())
		if c.GoToFirstChild() {
			continue
		}
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return nil
			}
		}
	}
}

// kids are the named children of a node, without the comments. Asked one by
// one they would be counted from the first each time.
func kids(n *sitter.Node) []*sitter.Node {
	if n == nil {
		return nil
	}
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	var out []*sitter.Node
	for ok := c.GoToFirstChild(); ok; ok = c.GoToNextSibling() {
		tick()
		if k := c.CurrentNode(); k.IsNamed() && k.Type() != "comment" {
			out = append(out, k)
		}
	}
	return out
}

func nodePlace(file string, n *sitter.Node) Place {
	return Place{File: file, Line: int(n.StartPoint().Row) + 1, EndLine: int(n.EndPoint().Row) + 1}
}

// webCode is what is known of the project's scripts, by file.
type webCode struct {
	files    map[string]*webFacts
	pending  []webEntry
	uses     map[string][]webHandler // what stands before all routes of a router
	mounts   []webMount
	parts    map[string][]webMount // what stands before the routes of a router under a prefix
	switches []webSwitch
	models   []webModel
	members  map[string]bool // names that were given something that may be a function
	global   bool            // something stands before all of an application
	shared   map[string]bool // names assigned to and declared nowhere in the file
}

func newWebCode() *webCode {
	return &webCode{files: map[string]*webFacts{}, uses: map[string][]webHandler{}, parts: map[string][]webMount{}, members: map[string]bool{}, shared: map[string]bool{}}
}

// webFacts is what a file says to the others. Nothing here is of its tree.
type webFacts struct {
	texts    map[string]*webText   // constants, and members of constant objects as a.b
	values   map[string]webHandler // what a name, or a.b, was given
	made     map[string][]string   // the class of what "new" made
	imports  map[string]webImport
	places   map[string]piece // of declarations outside of functions
	standard []string         // the default export, by its name
	tops     map[string]webTop
	routers  map[string]webRouter
	module   bool            // its names are its own
	request  map[string]bool // functions whose first parameter is named as a request
}

type webText struct {
	written
	state int8
	text  joined
	known bool
}

type webImport struct {
	file string // of the project, "" when it is none
	name string // "*" for all of it, "default"
	from string
}

// webHandler is what is registered; see goHandler.
type webHandler struct {
	lit     *piece
	request bool // the function written there names its parameters as one of a server
	path    []string
	args    []webHandler
	call    bool
	written string
	from    string // the file it is written in
}

type webEntry struct {
	kind, method string
	name         written
	at           piece
	handler      webHandler
	behind       []webHandler
	router       string
	given        bool // the router is nothing the file declares
	// sure: the receiver is a router for certain. Else a function that takes a
	// request says so, and any other function makes the place one to look at.
	sure    bool
	quiet   bool   // not sure is not worth a look
	message bool   // its handler may choose by the name of a message
	first   bool   // the name is the first word
	found   bool   // it is an entry when its handler is found, and nothing else
	class   *piece // the class the handler is a method of
}

type webMount struct {
	parent string
	child  webHandler
	key    string // of the child in its file
	prefix written
	behind []webHandler
	given  bool // see webEntry
	at     string
}

// webRouter is a router as it was made.
type webRouter struct {
	prefix written
	part   bool // it is to be put under another one
}

type webSwitch struct {
	at    piece
	cases []webCase
}

type webCase struct {
	name written
	at   piece
}

type webModel struct {
	at    piece
	users []piece
	tools []webHandler
}

// webFile is one file while it is read.
type webFile struct {
	*collector
	src        *source
	tree       *sitter.Tree
	text       []byte
	facts      *webFacts
	many       map[string]bool         // names declared more than once
	decls      map[string]*sitter.Node // the values of the others
	outside    map[string]bool         // declared outside of every function
	calls      []*sitter.Node
	news       []*sitter.Node
	assigns    []*sitter.Node
	choices    []*sitter.Node
	strings    []*sitter.Node // with an address of a model's service
	members    []*sitter.Node
	exports    []*sitter.Node
	classes    []webClass
	above      map[uint32][]*sitter.Node // the decorators of an exported class, by where it begins
	directives []*sitter.Node            // "use server"
	called     map[span]string           // calls that are the value of a name in an object
	requires   []*sitter.Node            // const { a, b: c } = require("x")
	library    map[string]bool           // names imported from a library of models
	from       []string                  // the modules it imports
	first      *sitter.Node              // the import of one
	users      map[string][]piece
	guards     bool // it names the guards of a whole application
}

// readWeb parses a file and collects what the rules look at. nil when it
// cannot be parsed; whole is false when a part of it could not.
func readWeb(ctx context.Context, f *File) (w *webFile, whole bool, err error) {
	ext := strings.ToLower(path.Ext(f.Path))
	if ckg.LanguageFromExt(ext) != f.Language {
		ext = map[string]string{"typescript": ".ts", "tsx": ".tsx", "javascript": ".js", "jsx": ".jsx"}[f.Language]
	}
	w = &webFile{text: []byte(f.Text), many: map[string]bool{}, decls: map[string]*sitter.Node{}, outside: map[string]bool{}, library: map[string]bool{},
		above: map[uint32][]*sitter.Node{}, called: map[span]string{}}
	if w.tree, err = parseTree(ctx, ext, w.text); err != nil || w.tree == nil {
		return nil, false, err
	}
	root := w.tree.RootNode()
	w.facts = &webFacts{texts: map[string]*webText{}, values: map[string]webHandler{}, made: map[string][]string{}, imports: map[string]webImport{}, places: map[string]piece{}, tops: map[string]webTop{}, routers: map[string]webRouter{}, request: map[string]bool{}}
	params := map[string]bool{}
	var depth []uint32 // where the functions we are in end
	err = walk(ctx, root, func(n *sitter.Node) {
		for len(depth) > 0 && n.StartByte() >= depth[len(depth)-1] {
			depth = depth[:len(depth)-1]
		}
		switch n.Type() {
		case "function_declaration", "function", "function_expression", "arrow_function", "method_definition", "generator_function_declaration", "generator_function":
			depth = append(depth, n.EndByte())
			if name := n.ChildByFieldName("name"); name != nil && n.Type() == "function_declaration" && w.takesRequest(n) {
				w.facts.request[w.word(name)] = true
			}
			if p := n.ChildByFieldName("parameter"); p != nil {
				params[w.word(p)] = true
			}
		case "variable_declarator":
			name := n.ChildByFieldName("name")
			if name != nil && name.Type() == "object_pattern" && w.required(n.ChildByFieldName("value")) != "" {
				w.requires = append(w.requires, n)
			}
			if name == nil || name.Type() != "identifier" {
				break
			}
			w.declareName(w.word(name), n.ChildByFieldName("value"), len(depth) == 0)
		case "formal_parameters":
			for _, p := range kids(n) {
				if q := p.ChildByFieldName("pattern"); q != nil {
					p = q
				}
				if p.Type() == "identifier" {
					params[w.word(p)] = true
				}
			}
		case "call_expression":
			w.calls = append(w.calls, n)
		case "new_expression":
			w.news = append(w.news, n)
		case "assignment_expression":
			w.assigns = append(w.assigns, n)
			if l := n.ChildByFieldName("left"); l != nil && l.Type() == "identifier" {
				w.many[w.word(l)] = true // it is given something else
			}
		case "switch_statement":
			w.choices = append(w.choices, n)
		case "member_expression":
			w.members = append(w.members, n)
		case "export_statement":
			w.facts.module = true
			w.exports = append(w.exports, n)
			if d := n.ChildByFieldName("declaration"); d != nil {
				for _, k := range kids(n) {
					if k.Type() == "decorator" {
						w.above[d.StartByte()] = append(w.above[d.StartByte()], k)
					}
				}
			}
		case "class_declaration", "abstract_class_declaration":
			w.noteClass(n)
		case "pair":
			if v := n.ChildByFieldName("value"); v != nil && v.Type() == "call_expression" {
				w.called[spanOf(v)] = w.key(n)
			}
		case "identifier":
			if n.EndByte()-n.StartByte() == 9 && w.word(n) == "APP_GUARD" {
				w.guards = true
			}
		case "string", "template_string":
			if s := w.word(n); s == "'use server'" || s == "\"use server\"" {
				w.directives = append(w.directives, n)
			}
			if reModelAddress.Match(w.text[n.StartByte():n.EndByte()]) {
				w.strings = append(w.strings, n)
			}
		case "import_statement":
			w.facts.module = true
			w.importOf(f.Path, n)
		}
	})
	if err != nil {
		w.tree.Close()
		return nil, false, err
	}
	for p := range params {
		w.many[p] = w.many[p] || w.decls[p] != nil
	}
	return w, !root.HasError(), nil
}

func (w *webFile) declareName(name string, value *sitter.Node, outside bool) {
	if _, had := w.decls[name]; had {
		w.many[name] = true
	}
	w.decls[name] = value
	w.outside[name] = outside
}

// word is a short name; "" for anything long, so that no large text is copied
// for each node it is in.
func (w *webFile) word(n *sitter.Node) string {
	if n == nil || n.EndByte()-n.StartByte() > 256 {
		return ""
	}
	return string(w.text[n.StartByte():n.EndByte()])
}

func unquoted(s string) string {
	if len(s) >= 2 && strings.ContainsRune("'\"`", rune(s[0])) {
		return s[1 : len(s)-1]
	}
	return s
}

func (w *webFile) importOf(file string, n *sitter.Node) {
	from := unquoted(w.word(n.ChildByFieldName("source")))
	if from == "" {
		return
	}
	types := n.ChildCount() > 1 && n.Child(1).Type() == "type"
	if !types && reWebModelLibrary.MatchString(from) && w.first == nil {
		w.first = n
	}
	for _, clause := range kids(n) {
		if clause.Type() != "import_clause" {
			continue
		}
		for _, k := range kids(clause) {
			switch k.Type() {
			case "identifier":
				w.imported(w.word(k), "default", from, types)
			case "namespace_import":
				for _, name := range kids(k) {
					w.imported(w.word(name), "*", from, types)
				}
			case "named_imports":
				for _, s := range kids(k) {
					name := w.word(s.ChildByFieldName("name"))
					local := name
					if a := s.ChildByFieldName("alias"); a != nil {
						local = w.word(a)
					}
					w.imported(local, name, from, types)
				}
			}
		}
	}
}

func (w *webFile) imported(local, name, from string, types bool) {
	if local == "" || types {
		return
	}
	w.from = append(w.from, from)
	w.facts.imports[local] = webImport{name: name, from: from}
	if reWebModelLibrary.MatchString(from) {
		w.library[local] = true
	}
}

// names is what a simple expression is written as, a.b.c in parts; nil for
// one with a call or an index in it.
func (w *webFile) names(n *sitter.Node) []string {
	var out []string
	for range 6 {
		tick()
		if n == nil {
			return nil
		}
		switch n.Type() {
		case "identifier", "this":
			out = append(out, w.word(n))
			slices.Reverse(out)
			return out
		case "member_expression":
			out = append(out, w.word(n.ChildByFieldName("property")))
			n = n.ChildByFieldName("object")
		case "non_null_expression", "parenthesized_expression", "as_expression", "satisfies_expression", "await_expression":
			k := kids(n)
			if len(k) == 0 {
				return nil
			}
			n = k[0]
		default:
			return nil
		}
	}
	return nil
}

// required is the module of require("x").
func (w *webFile) required(n *sitter.Node) string {
	if n == nil || n.Type() != "call_expression" || w.word(n.ChildByFieldName("function")) != "require" {
		return ""
	}
	if a := kids(n.ChildByFieldName("arguments")); len(a) == 1 && a[0].Type() == "string" {
		return unquoted(w.word(a[0]))
	}
	return ""
}

// modelCalls are the calls to a model, or the addresses, in the file.
func (w *webFile) modelCalls() []*sitter.Node {
	out := slices.Clone(w.strings)
	if w.first == nil {
		for _, n := range w.calls {
			if m := w.required(n); m != "" && reWebModelLibrary.MatchString(m) {
				w.first = n
				break
			}
		}
	}
	if w.first == nil {
		return out
	}
	calls := false
	for _, n := range w.calls {
		if reModelCall.MatchString(w.ending(n.ChildByFieldName("function"))) {
			out = append(out, n)
			calls = true
		}
	}
	if !calls {
		out = append(out, w.first)
	}
	return out
}

// ending is the end of what is called, whatever stands before it.
func (w *webFile) ending(n *sitter.Node) string {
	var parts []string
	for range 3 {
		tick()
		if n == nil {
			break
		}
		if n.Type() == "identifier" {
			parts = append(parts, w.word(n))
		}
		if n.Type() != "member_expression" {
			break
		}
		parts = append(parts, w.word(n.ChildByFieldName("property")))
		n = n.ChildByFieldName("object")
	}
	slices.Reverse(parts)
	return strings.Join(parts, ".")
}

func (c *collector) webFile(file *File) (whole bool, err error) {
	w, whole, err := readWeb(c.ctx, file)
	if err != nil || w == nil {
		return false, err
	}
	defer w.tree.Close()
	w.collector, w.src = c, c.index.files[file.Path]
	for _, n := range w.requires {
		from := w.required(n.ChildByFieldName("value"))
		for _, k := range kids(n.ChildByFieldName("name")) {
			switch k.Type() {
			case "shorthand_property_identifier_pattern":
				w.imported(w.word(k), w.word(k), from, false)
			case "pair_pattern":
				if v := k.ChildByFieldName("value"); v != nil && v.Type() == "identifier" {
					w.imported(w.word(v), w.word(k.ChildByFieldName("key")), from, false)
				}
			}
		}
	}
	c.web.files[file.Path] = w.facts
	for local, m := range w.facts.imports {
		m.file = c.moduleFile(file.Path, m.from)
		w.facts.imports[local] = m
	}
	for _, n := range w.calls {
		if from := w.required(n); from != "" {
			w.from = append(w.from, from)
		}
	}
	for _, from := range w.from {
		c.noteFramework(webFrameworks, file.Path, from)
	}
	c.web.global = c.web.global || w.guards
	steps := []func(){w.declarations, w.madeRouters, w.evals, w.routes, w.assignments, w.switches, w.routeFile, w.byExport, w.decorated, w.others, w.models}
	for _, step := range steps {
		step()
		if err := c.ctx.Err(); err != nil {
			return false, err
		}
	}
	return whole, w.noteUses()
}

// moduleFile is the file of the project that a relative import names.
func (c *collector) moduleFile(file, from string) string {
	if !strings.HasPrefix(from, ".") {
		return ""
	}
	base := path.Join(path.Dir(file), from)
	stem := base
	if ext := path.Ext(base); ext == ".js" || ext == ".jsx" { // TypeScript names what it is compiled to
		stem = strings.TrimSuffix(base, ext)
	}
	for _, p := range []string{base, stem + ".ts", stem + ".tsx", stem + ".js", stem + ".jsx", base + "/index.ts", base + "/index.tsx", base + "/index.js", base + "/index.jsx"} {
		if f := c.index.files[p]; f != nil && isWeb(f.Language) {
			return p
		}
	}
	return ""
}

func (w *webFile) piece(n *sitter.Node, name string) piece {
	tick()
	at := nodePlace(w.src.Path, n)
	last := w.src.lines()
	p := piece{file: w.src.Path, line: min(at.Line, last), end: min(at.EndLine, last), name: name}
	if s, ok := w.index.enclosing(p.file, p.line); ok && s.EndLine >= p.end {
		p.owner, p.part = bodyKey{s.FQN, s.File}, true
	}
	return p
}

func (w *webFile) funcAt(n *sitter.Node) string { return w.piece(n, "").owner.fqn }

// declarations keep what the names of the file are.
func (w *webFile) declarations() {
	f := w.facts
	for name, value := range w.decls {
		tick()
		if value == nil || w.many[name] {
			continue
		}
		if w.outside[name] {
			f.places[name] = w.piece(value, name)
		}
		w.value(name, value, 0)
	}
	for _, n := range w.exports {
		if v := n.ChildByFieldName("value"); v != nil { // export default x
			if f.standard = w.names(v); f.standard == nil {
				w.value("default", v, 0)
				f.standard = []string{"default"}
			}
		} else if d := n.ChildByFieldName("declaration"); d != nil && n.ChildCount() > 1 && n.Child(1).Type() == "default" {
			if name := d.ChildByFieldName("name"); name != nil {
				f.standard = []string{w.word(name)}
			}
		}
	}
	for _, n := range w.assigns {
		to, value := w.names(n.ChildByFieldName("left")), n.ChildByFieldName("right")
		if len(to) > 1 && to[0] == "module" && to[1] == "exports" {
			to = to[1:]
		}
		if len(to) == 0 || to[0] != "exports" || value == nil {
			continue
		}
		f.module = true
		if len(to) == 2 {
			w.value(to[1], value, 0)
		} else if len(to) == 1 {
			if f.standard = w.names(value); f.standard == nil {
				w.value("default", value, 0)
				f.standard = []string{"default"}
				for _, k := range w.objectOf(value) {
					w.member("", k, 1)
				}
			}
		}
	}
}

// value keeps what a name was given: a text, a function, an object or what a
// class made.
func (w *webFile) value(name string, n *sitter.Node, depth int) {
	f := w.facts
	if from := w.required(n); from != "" {
		f.imports[name] = webImport{name: "default", from: from, file: w.moduleFile(w.src.Path, from)}
		return
	}
	switch n.Type() {
	case "string", "template_string", "binary_expression":
		if _, had := f.texts[name]; !had {
			f.texts[name] = &webText{written: w.written(n, 0)}
		}
	case "new_expression":
		f.made[name] = w.names(n.ChildByFieldName("constructor"))
	case "as_expression", "satisfies_expression", "parenthesized_expression":
		if k := kids(n); len(k) > 0 && depth < 4 {
			w.value(name, k[0], depth+1)
		}
	case "object":
		if depth == 0 {
			for _, k := range kids(n) {
				w.member(name+".", k, depth+1)
			}
		}
	default:
		if h := w.handler(n, 0); h.lit != nil || h.path != nil || h.call {
			if _, had := f.values[name]; !had {
				f.values[name] = h
			}
		}
	}
}

func (w *webFile) objectOf(n *sitter.Node) []*sitter.Node {
	if n.Type() == "object" {
		return kids(n)
	}
	return nil
}

func (w *webFile) member(prefix string, k *sitter.Node, depth int) {
	switch k.Type() {
	case "pair":
		if key, v := w.key(k), k.ChildByFieldName("value"); key != "" && v != nil {
			w.value(prefix+key, v, depth)
		}
	case "shorthand_property_identifier":
		if name := w.word(k); prefix != "" {
			w.facts.values[prefix+name] = webHandler{path: []string{name}, written: name}
		}
	case "method_definition":
		p := w.piece(k, w.word(k.ChildByFieldName("name")))
		w.facts.values[prefix+p.name] = webHandler{lit: &p}
	}
}

// key is the name of a pair, "" when it is computed.
func (w *webFile) key(pair *sitter.Node) string {
	k := pair.ChildByFieldName("key")
	if k == nil || k.Type() == "computed_property_name" {
		return ""
	}
	return unquoted(w.word(k))
}

// written reads a name that is put together from literals and constants.
func (w *webFile) written(n *sitter.Node, depth int) written {
	tick()
	loose := written{loose: true}
	if n == nil || depth > 4*maxDepth || n.EndByte()-n.StartByte() > 4*maxNameBytes {
		return loose
	}
	switch n.Type() {
	case "string":
		return written{parts: []writtenPart{w.literal(n.StartByte()+1, n.EndByte()-1)}}
	case "template_string":
		out, at := written{}, n.StartByte()+1
		for _, k := range kids(n) {
			if k.Type() != "template_substitution" {
				continue
			}
			inner := kids(k)
			if len(inner) != 1 {
				return loose
			}
			out = out.plus(written{parts: []writtenPart{w.literal(at, k.StartByte())}}).plus(w.written(inner[0], depth+1))
			at = k.EndByte()
		}
		return out.plus(written{parts: []writtenPart{w.literal(at, n.EndByte()-1)}})
	case "binary_expression":
		if w.word(n.ChildByFieldName("operator")) == "+" {
			left := w.written(n.ChildByFieldName("left"), depth+1)
			if left.loose {
				return left
			}
			return left.plus(w.written(n.ChildByFieldName("right"), depth+1))
		}
	case "parenthesized_expression", "as_expression":
		if k := kids(n); len(k) > 0 {
			return w.written(k[0], depth+1)
		}
	case "identifier", "member_expression":
		if names := w.names(n); names != nil && !w.many[names[0]] {
			return written{parts: []writtenPart{{constant: w.pathOf() + "\x00" + strings.Join(names, ".")}}}
		}
	}
	return loose
}

func (w *webFile) literal(from, to uint32) writtenPart {
	to = max(from, to)
	return writtenPart{text: string(w.text[from:to]), src: w.src, from: int(from), to: int(to)}
}

func (w *webFile) pathOf() string {
	if w.src == nil {
		return ""
	}
	return w.src.Path
}

var reRequestParam = regexp.MustCompile(`^_?(req|request|ctx|c|context)$`)

// handler reads what is given as a handler.
func (w *webFile) handler(n *sitter.Node, depth int) webHandler {
	tick()
	if n == nil || depth > maxDepth/2 {
		return webHandler{}
	}
	switch n.Type() {
	case "arrow_function", "function", "function_expression", "generator_function":
		p := w.piece(n, "")
		return webHandler{lit: &p, request: w.takesRequest(n)}
	case "call_expression":
		f := n.ChildByFieldName("function")
		if names := w.names(f); len(names) > 1 && names[len(names)-1] == "bind" {
			return w.handler(f.ChildByFieldName("object"), depth+1)
		}
		h := w.handler(f, depth+1)
		h.call = true
		a := kids(n.ChildByFieldName("arguments"))
		for _, a := range a[:min(len(a), maxDepth/2)] {
			switch a.Type() {
			case "string", "number", "template_string", "object", "true", "false":
			default:
				h.args = append(h.args, w.handler(a, depth+1))
			}
		}
		return h
	case "as_expression", "parenthesized_expression", "non_null_expression":
		if k := kids(n); len(k) > 0 {
			return w.handler(k[0], depth+1)
		}
	case "identifier", "member_expression":
		names := w.names(n)
		if names == nil {
			return webHandler{written: w.ending(n)}
		}
		h := webHandler{written: strings.Join(names, ".")}
		if names[0] == "this" {
			if s, ok := w.index.enclosing(w.src.Path, int(n.StartPoint().Row)+1); ok {
				if class, _, in := strings.Cut(s.Name, "."); in && len(names) == 2 {
					h.path = []string{"this", class, names[1]}
				}
			}
		} else if !w.many[names[0]] {
			h.path = names
		}
		return h
	}
	return webHandler{}
}

// takesRequest: the first parameter of a function has the name a request has.
func (w *webFile) takesRequest(n *sitter.Node) bool {
	one := n.ChildByFieldName("parameter")
	if one == nil {
		if k := kids(n.ChildByFieldName("parameters")); len(k) > 0 {
			if one = k[0]; one.ChildByFieldName("pattern") != nil {
				one = one.ChildByFieldName("pattern")
			}
		}
	}
	return one != nil && reRequestParam.MatchString(w.word(one))
}

// router is what tells one router from another. A name that is declared more
// than once is another one in each function.
func (w *webFile) router(n *sitter.Node) string {
	names := w.names(n)
	if names == nil {
		return ""
	}
	key := w.src.Path + "|" + strings.Join(names, ".")
	if w.many[names[0]] || names[0] == "this" {
		key += "|" + w.funcAt(n)
	}
	return key
}

var (
	reWebVerb     = regexp.MustCompile(`^(get|post|put|patch|delete|del|head|options|all)$`)
	reWebRouter   = regexp.MustCompile(`(?i)^\W*(new\s+)?(\w+\.)?(express|router|hono|openapihono|fastify|polka|koa\w*|createserver|elysia)\s*(\(|<)`)
	rePartRouter  = regexp.MustCompile(`(?i)^\W*(new\s+)?(\w+\.)?router\s*(\(|<)`)
	reRouterWord  = regexp.MustCompile(`(?i)(^|\.)(app|server|fastify|\w*router|\w*routes)$`)
	reClient      = regexp.MustCompile(`(?i)(^|\.)(\$|jquery|axios|http|https|\w*client|\w*cache|\w*api|\w*storage|request|superagent)$`)
	reBus         = regexp.MustCompile(`(?i)(^|\.)(ipcMain|ipcRenderer|\w*socket|ws|io|\w*bus|connection|conn)$`)
	reLifecycle   = regexp.MustCompile(`^(connect|connection|disconnect|disconnecting|open|close|end|error|connect_error|drain|finish|listening|upgrade|ping|pong|timeout|lookup|ready|data)$`)
	reListener    = regexp.MustCompile(`^(onMessage|onDidReceiveMessage|onMessageExternal|onRendererMessage)$`)
	reRPCRegister = regexp.MustCompile(`^(onRequest|onNotification|addMethod|registerMethod|setRequestHandler)$`)
	reWebTable    = regexp.MustCompile(`(?i)(handlers|methods|commands|actions|listeners|dispatch|dispatchers|routes|procedures)$`)
	reChoice      = regexp.MustCompile(`(?i)(^|\.)\w*(type|kind|command|cmd|method|action|event|op|topic|channel)$`)
	reVerbExport  = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)$`)
)

// below finds the call of this name in a chain: route("/x") in
// app.route("/x").get(a).post(b).
func (w *webFile) below(n *sitter.Node, name string) *sitter.Node {
	for range maxDepth {
		tick()
		if n == nil || n.Type() != "call_expression" {
			return nil
		}
		f := n.ChildByFieldName("function")
		if f == nil || f.Type() != "member_expression" {
			return nil
		}
		if w.word(f.ChildByFieldName("property")) == name {
			return n
		}
		n = f.ChildByFieldName("object")
	}
	return nil
}

func (w *webFile) isRouter(n *sitter.Node) bool {
	names := w.names(n)
	if names == nil {
		return false
	}
	if v := w.decls[names[0]]; len(names) == 1 && v != nil && !w.many[names[0]] {
		if reWebRouter.Match(w.text[v.StartByte():min(v.EndByte(), v.StartByte()+80)]) {
			return true
		}
	}
	return reRouterWord.MatchString(strings.Join(names, "."))
}

// isGiven: the file does not say what the router is, or there are several.
func (w *webFile) isGiven(n *sitter.Node) bool {
	names := w.names(n)
	if names == nil {
		return true
	}
	if _, imported := w.facts.imports[names[0]]; imported {
		return false
	}
	return w.decls[names[0]] == nil || w.many[names[0]]
}

// madeRouters keeps what the routers of the file were made with.
func (w *webFile) madeRouters() {
	for name, value := range w.decls {
		tick()
		if value == nil || w.many[name] {
			continue
		}
		text := w.text[value.StartByte():min(value.EndByte(), value.StartByte()+80)]
		if !reWebRouter.Match(text) {
			continue
		}
		r := webRouter{prefix: written{}, part: rePartRouter.Match(text)}
		call := value
		if base := w.below(value, "basePath"); base != nil {
			call = nil
			if a := kids(base.ChildByFieldName("arguments")); len(a) == 1 {
				r.prefix = w.written(a[0], 0)
			}
		}
		if call != nil {
			for _, a := range kids(call.ChildByFieldName("arguments")) {
				for _, k := range w.objectOf(a) {
					if key := w.pairKey(k); key == "prefix" {
						r.prefix = w.written(k.ChildByFieldName("value"), 0)
					}
				}
			}
		}
		w.facts.routers[name] = r
	}
}

// pairKey is key for anything in an object.
func (w *webFile) pairKey(k *sitter.Node) string {
	if k.Type() != "pair" {
		return ""
	}
	return w.key(k)
}

func (w *webFile) pend(e webEntry) { w.web.pending = append(w.web.pending, e) }

func (w *webFile) handlers(nodes []*sitter.Node) []webHandler {
	var out []webHandler
	for _, n := range nodes[:min(len(nodes), maxDepth)] {
		each := []*sitter.Node{n}
		if n.Type() == "array" {
			each = kids(n)
		}
		for _, n := range each[:min(len(each), maxDepth)] {
			h := w.handler(n, 0)
			h.from = w.src.Path
			out = append(out, h)
		}
	}
	return out
}

// routes reads the registrations that are calls.
func (w *webFile) routes() {
	for _, n := range w.calls {
		tick()
		if w.ctx.Err() != nil {
			return
		}
		f := n.ChildByFieldName("function")
		if f == nil {
			continue
		}
		args := kids(n.ChildByFieldName("arguments"))
		callee := strings.Join(w.names(f), ".")
		w.sinkOf(w.imports(callee), n)
		name := w.word(f)
		var on *sitter.Node
		if f.Type() == "member_expression" {
			name, on = w.word(f.ChildByFieldName("property")), f.ChildByFieldName("object")
		}
		if len(args) == 0 {
			continue
		}
		last := len(args) - 1
		at := w.piece(n, "")
		e := webEntry{at: at, handler: w.handler(args[last], 0)}
		switch {
		case on != nil && reWebVerb.MatchString(name):
			e.kind, e.method = "http", strings.ToUpper(name)
			switch name {
			case "del":
				e.method = "DELETE"
			case "all":
				e.method = ""
			}
			if route := w.below(on, "route"); route != nil {
				path := kids(route.ChildByFieldName("arguments"))
				if len(path) == 0 {
					continue
				}
				on = route.ChildByFieldName("function").ChildByFieldName("object")
				e.name, e.behind = w.written(path[0], 0), w.handlers(args[:last])
			} else if last == 0 {
				continue // app.get("setting")
			} else {
				e.name, e.behind = w.written(args[0], 0), w.handlers(args[1:last])
			}
			e.router, e.sure, e.given = w.router(on), w.isRouter(on), w.isGiven(on)
			e.quiet = reClient.MatchString(strings.Join(w.names(on), "."))
			w.pend(e)
		case name == "createServer", name == "serve", name == "route" && args[0].Type() == "object", name == "on" && last >= 2 && w.word(args[0]) == strings.ToUpper(w.word(args[0])),
			name == "query", name == "mutation", name == "subscription", strings.HasPrefix(name, "useGlobal"):
			w.moreCalls(n, on, name, args, e)
		case name == "use" && on != nil, name == "route" && on != nil && last == 1 && w.isRouter(on):
			w.use(on, args, e)
		case name == "addEventListener" && last >= 1:
			if t, ok := w.plain(args[0]); !ok || t != "message" {
				continue
			}
			e.kind, e.name, e.handler, e.sure, e.message = "message", w.written(args[0], 0), w.handler(args[1], 0), true, true
			w.pend(e)
		case reListener.MatchString(name), name == "addListener" && on != nil && reListener.MatchString(lastName(w.ending(on))):
			if name == "addListener" {
				name = lastName(w.ending(on))
			}
			e.kind, e.name, e.handler, e.sure, e.message = "message", written{parts: []writtenPart{{text: name}}}, w.handler(args[0], 0), true, true
			w.pend(e)
		case (name == "on" || name == "handle" || name == "once") && on != nil && last >= 1:
			t, ok := w.plain(args[0])
			bus := reBus.MatchString(strings.Join(w.names(on), "."))
			if !(ok && t == "message") && (!bus || ok && reLifecycle.MatchString(t)) {
				continue
			}
			e.kind, e.name, e.sure, e.message = "message", w.written(args[0], 0), true, true
			if name == "handle" {
				e.kind = "rpc"
			}
			w.pend(e)
		case name == "registerCommand" && last >= 1:
			e.kind, e.name, e.handler, e.sure = "command", w.written(args[0], 0), w.handler(args[1], 0), true
			w.pend(e)
		case reRPCRegister.MatchString(name) && last >= 1:
			e.kind, e.name, e.sure = "rpc", w.written(args[0], 0), true
			if names := w.names(args[0]); names != nil { // a schema or a type stands for its name
				e.name = written{parts: []writtenPart{{text: names[len(names)-1]}}}
			}
			w.pend(e)
		case name == "action" && on != nil:
			if c := w.below(on, "command"); c != nil {
				if a := kids(c.ChildByFieldName("arguments")); len(a) > 0 {
					e.kind, e.name, e.sure, e.first = "command", w.written(a[0], 0), true, true
					w.pend(e)
				}
			}
		}
	}
}

// imports is a callee with the module of its name before it, for the parts of
// Node that do harm: exec from child_process.
func (w *webFile) imports(callee string) string {
	if m, had := w.facts.imports[callee]; had && m.name != "*" && m.name != "default" {
		switch from := strings.TrimPrefix(m.from, "node:"); from {
		case "child_process", "vm", "net", "http", "https":
			return from + "." + m.name
		case "fs", "fs/promises", "fs-extra":
			return "fs." + m.name
		}
	}
	return callee
}

func (w *webFile) plain(n *sitter.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	if n.Type() != "string" {
		return "", false
	}
	return unquoted(w.word(n)), true
}

// use puts something before a router, or a router under a path.
func (w *webFile) use(on *sitter.Node, args []*sitter.Node, e webEntry) {
	key := w.router(on)
	if key == "" {
		return
	}
	prefix := written{}
	switch args[0].Type() {
	case "string", "template_string":
		prefix = w.written(args[0], 0)
		args = args[1:]
	}
	if len(args) == 0 {
		return
	}
	last := args[len(args)-1]
	h := w.handler(last, 0)
	if n := len(h.path); h.call && n > 1 && (h.path[n-1] == "routes" || h.path[n-1] == "middleware") && len(h.args) == 0 { // of koa
		last = last.ChildByFieldName("function").ChildByFieldName("object")
		h = webHandler{path: h.path[:n-1], written: h.written}
	}
	if len(prefix.parts) > 0 || prefix.loose {
		w.web.parts[key] = append(w.web.parts[key], webMount{prefix: prefix, behind: w.handlers(args)})
	}
	if h.path != nil && !h.call && (len(prefix.parts) > 0 || w.isRouter(last)) || h.call && w.required(last) != "" {
		if from := w.required(last); from != "" {
			w.facts.imports["\x00"+from] = webImport{name: "default", from: from, file: w.moduleFile(w.src.Path, from)}
			h = webHandler{path: []string{"\x00" + from}}
		}
		w.web.mounts = append(w.web.mounts, webMount{parent: key, child: h, key: w.router(last), prefix: prefix, behind: w.handlers(args[:len(args)-1]), given: w.isGiven(on)})
		return
	}
	if len(prefix.parts) > 0 && h.lit != nil && !h.call {
		e.kind, e.name, e.behind, e.router, e.sure = "http", prefix, w.handlers(args[:len(args)-1]), key, w.isRouter(on)
		w.pend(e)
		return
	}
	if len(prefix.parts) == 0 {
		w.web.uses[key] = append(w.web.uses[key], w.handlers(args)...)
	}
}

func (w *webFile) assignments() {
	for _, n := range w.assigns {
		left := n.ChildByFieldName("left")
		if left == nil || left.Type() != "member_expression" {
			continue
		}
		if p := w.word(left.ChildByFieldName("property")); p == "onmessage" {
			h := w.handler(n.ChildByFieldName("right"), 0)
			if h.lit != nil || h.path != nil {
				w.pend(webEntry{kind: "message", name: written{parts: []writtenPart{{text: p}}}, at: w.piece(n, ""), handler: h, sure: true, message: true})
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(w.decls)) {
		value := w.decls[name]
		if value == nil || w.many[name] || value.Type() != "object" {
			continue
		}
		w.resolvers(name, value)
		if !reWebTable.MatchString(name) {
			continue
		}
		for _, k := range kids(value) {
			switch k.Type() {
			case "pair":
				v := k.ChildByFieldName("value")
				h := w.handler(v, 0)
				if h.lit == nil && h.path == nil || len(h.path) > 0 && isUpper(h.path[len(h.path)-1]) {
					continue // a class, or a part of the page
				}
				e := webEntry{kind: "message", name: written{loose: true}, at: w.piece(k, ""), handler: h, quiet: true}
				if key := w.key(k); key != "" {
					e.name = written{parts: []writtenPart{{text: key}}}
				} else if in := kids(k.ChildByFieldName("key")); len(in) == 1 {
					e.name = w.written(in[0], 0)
				}
				w.pend(e)
			case "method_definition":
				p := w.piece(k, w.word(k.ChildByFieldName("name")))
				w.pend(webEntry{kind: "message", name: written{parts: []writtenPart{{text: p.name}}}, at: p, handler: webHandler{lit: &p}, quiet: true})
			}
		}
	}
}

// switches keeps the choices by the name of a message. They are entries when
// they turn out to stand in the handler of messages.
func (w *webFile) switches() {
	for _, n := range w.choices {
		value := n.ChildByFieldName("value")
		if k := kids(value); value != nil && value.Type() == "parenthesized_expression" && len(k) == 1 {
			value = k[0]
		}
		if !reChoice.MatchString(w.ending(value)) {
			continue
		}
		s := webSwitch{at: w.piece(n, "")}
		cases := kids(n.ChildByFieldName("body"))
		end := s.at.end
		for _, k := range slices.Backward(cases) {
			if k.Type() != "switch_case" {
				continue
			}
			c := webCase{name: w.written(k.ChildByFieldName("value"), 0), at: w.piece(k, "")}
			if len(kids(k)) > 1 {
				end = c.at.end
			}
			c.at.end = max(end, c.at.end) // case "a": case "b": … is the code of both
			s.cases = append(s.cases, c)
		}
		slices.Reverse(s.cases)
		w.web.switches = append(w.web.switches, s)
	}
}

// routeFile reads the files whose place is the address: the exports of a
// route.ts below app, the default export of what is below pages/api.
func (w *webFile) routeFile() {
	p := w.src.Path
	base := path.Base(p)
	stem := strings.TrimSuffix(base, path.Ext(base))
	folder := "/" + dirOf(p) + "/"
	name := func(method, address string) string {
		var parts []string
		for _, s := range strings.Split(address, "/") {
			if s != "" && !strings.HasPrefix(s, "(") {
				parts = append(parts, s)
			}
		}
		return strings.TrimSpace(method + " /" + strings.Join(parts, "/"))
	}
	if i := strings.Index(folder, "/pages/api/"); i >= 0 && w.facts.standard != nil {
		address := folder[i+len("/pages"):]
		if stem != "index" {
			address += stem
		}
		w.exported(name("", address), w.tree.RootNode(), webHandler{path: w.facts.standard, written: strings.Join(w.facts.standard, ".")})
	}
	if strings.HasPrefix(folder, "/api/") && w.facts.standard != nil { // of a service that runs each file by itself
		at := w.piece(w.tree.RootNode(), "")
		at.end = at.line
		address := strings.TrimPrefix(folder, "/api")
		if stem != "index" {
			address += stem
		}
		w.pend(webEntry{kind: "http", name: literalName(name("", address)), at: at, quiet: true, handler: webHandler{path: w.facts.standard, written: strings.Join(w.facts.standard, ".")}})
	}
	at, next := strings.Index(folder, "/app/"), stem == "route"
	if stem == "+server" {
		at, next = strings.Index(folder, "/routes/"), true
	}
	if !next || at < 0 {
		return
	}
	address := folder[at+1:]
	address = address[strings.IndexByte(address, '/'):]
	for _, n := range w.exports {
		for _, k := range kids(n) {
			switch k.Type() {
			case "function_declaration":
				if f := w.word(k.ChildByFieldName("name")); reVerbExport.MatchString(f) {
					w.exported(name(f, address), k, webHandler{path: []string{f}, written: f})
				}
			case "lexical_declaration", "variable_declaration":
				for _, d := range kids(k) {
					n := d.ChildByFieldName("name")
					names := []*sitter.Node{n}
					if n != nil && n.Type() == "object_pattern" {
						names = kids(n)
					}
					for _, n := range names {
						if f := w.word(n); reVerbExport.MatchString(f) {
							w.exported(name(f, address), d, webHandler{path: []string{f}, written: f})
						}
					}
				}
			case "export_clause":
				for _, s := range kids(k) {
					f := w.word(s.ChildByFieldName("name"))
					as := f
					if a := s.ChildByFieldName("alias"); a != nil {
						as = w.word(a)
					}
					if reVerbExport.MatchString(as) {
						if from := unquoted(w.word(n.ChildByFieldName("source"))); from != "" {
							w.facts.imports[as] = webImport{name: f, from: from, file: w.moduleFile(p, from)}
							f = as
						}
						w.exported(name(as, address), s, webHandler{path: []string{f}, written: f})
					}
				}
			}
		}
	}
}

func (w *webFile) exported(name string, n *sitter.Node, h webHandler) {
	at := w.piece(n, "")
	if n.Type() == "program" {
		at.end, at.owner, at.part = at.line, bodyKey{}, false
	}
	w.pend(webEntry{kind: "http", name: written{parts: []writtenPart{{text: name}}}, at: at, handler: h, sure: true})
}

// others are the arguments and the input of a program, and secrets.
func (w *webFile) others() {
	had := map[string]bool{}
	for _, n := range w.members {
		if w.ctx.Err() != nil {
			return
		}
		names := w.names(n)
		if len(names) < 2 || names[0] != "process" {
			continue
		}
		if names[1] == "env" {
			if len(names) == 3 && execpolicy.IsSecretEnvName(names[2]) {
				w.inv.Sinks = append(w.inv.Sinks, Sink{Kind: "secret", At: nodePlace(w.src.Path, n), Func: w.funcAt(n)})
			}
			continue
		}
		kind, name := "", ""
		switch names[1] {
		case "argv":
			kind, name = "command", strings.TrimSuffix(path.Base(w.src.Path), path.Ext(w.src.Path))
		case "stdin":
			kind, name = "file", "stdin "+path.Base(w.src.Path)
		default:
			continue
		}
		at := w.piece(n, "")
		if had[kind+at.owner.fqn] {
			continue
		}
		had[kind+at.owner.fqn] = true
		o := origin{handler: w.index.bodiesIn(at.owner.fqn, at.file)}
		if len(o.handler) == 0 {
			o.handler = []piece{at}
		}
		w.add(kind, name, at, at.owner.fqn, o)
	}
}

func (w *webFile) models() {
	asked := 0
	for _, n := range w.modelCalls() {
		m := webModel{at: w.piece(n, "")}
		if m.at.owner.fqn == "" && n.Type() != "call_expression" {
			if asked++; asked <= maxDepth {
				m.users = w.usersOf(n)
			}
		}
		if n.Type() == "call_expression" {
			for _, a := range kids(n.ChildByFieldName("arguments")) {
				for _, k := range w.objectOf(a) {
					switch {
					case k.Type() == "pair" && w.key(k) == "tools":
						m.tools = append(m.tools, w.handler(k.ChildByFieldName("value"), 0))
					case k.Type() == "shorthand_property_identifier" && w.word(k) == "tools":
						m.tools = append(m.tools, webHandler{path: []string{"tools"}, written: "tools"})
					}
				}
			}
		}
		w.web.models = append(w.web.models, m)
	}
}

// usersOf are the functions of the file that use the constant an address is
// in, three at most.
func (w *webFile) usersOf(n *sitter.Node) []piece {
	var name string
	for decl, value := range w.decls {
		tick()
		if value != nil && !w.many[decl] && w.outside[decl] && value.StartByte() <= n.StartByte() && n.EndByte() <= value.EndByte() {
			name = decl
		}
	}
	if name == "" {
		return nil
	}
	if w.users == nil {
		w.users = map[string][]piece{}
		_ = walk(w.ctx, w.tree.RootNode(), func(n *sitter.Node) {
			if n.Type() != "identifier" {
				return
			}
			s, ok := w.index.enclosing(w.src.Path, int(n.StartPoint().Row)+1)
			if !ok {
				return
			}
			body := piece{file: s.File, line: s.Line, end: s.EndLine, name: s.Name, owner: bodyKey{s.FQN, s.File}}
			if had := w.users[w.word(n)]; len(had) < 3 && !slices.Contains(had, body) {
				w.users[w.word(n)] = append(had, body)
			}
		})
	}
	return w.users[name]
}

// ---- when all files were read ----

// constant is a text by its file and its name.
func (code *webCode) constant(key string) (joined, bool) {
	file, name, _ := strings.Cut(key, "\x00")
	for range maxDepth {
		tick()
		f := code.files[file]
		if f == nil {
			return joined{}, false
		}
		if t := f.texts[name]; t != nil {
			if t.state == 0 {
				t.state = 1
				t.text, t.known = textOf(t.written, code.constant)
				t.state = 2
			}
			return t.text, t.known
		}
		first, rest, more := strings.Cut(name, ".")
		m, ok := f.imports[first]
		if !ok || m.file == "" {
			return joined{}, false
		}
		file = m.file
		if name = m.name; m.name == "*" || m.name == "default" {
			name = rest
		} else if more {
			name += "." + rest
		}
	}
	return joined{}, false
}

// find is the function a path of names leads to from a file.
func (c *collector) find(file string, names []string, depth int) (s settled, ok bool) {
	tick()
	f := c.web.files[file]
	if f == nil || len(names) == 0 || depth > maxDepth/2 {
		return s, false
	}
	if names[0] == "this" {
		return c.scriptFunction(file, names[1]+"."+names[2])
	}
	whole := strings.Join(names, ".")
	if s, ok = c.scriptFunction(file, whole); ok && len(names) <= 2 {
		return s, true
	}
	if h, had := f.values[whole]; had {
		return c.settleWeb(file, h, depth+1)
	}
	if class := f.made[names[0]]; class != nil && len(names) == 2 {
		return c.method(file, class, names[1], depth+1)
	}
	m, had := f.imports[names[0]]
	if !had || m.file == "" {
		return s, false
	}
	rest := names[1:]
	switch m.name {
	case "*":
		return c.find(m.file, rest, depth+1)
	case "default":
		if to := c.web.files[m.file]; to != nil {
			if s, ok = c.find(m.file, append(slices.Clone(to.standard), rest...), depth+1); ok {
				return s, true
			}
		}
		return c.find(m.file, rest, depth+1) // what module.exports has
	}
	return c.find(m.file, append([]string{m.name}, rest...), depth+1)
}

// canonical is the key of a router in the file that declares it.
func (c *collector) canonical(key string) string {
	file, name, _ := strings.Cut(key, "|")
	if f := c.web.files[file]; f != nil && !strings.Contains(name, "|") {
		names := strings.Split(name, ".")
		if m, had := f.imports[names[0]]; had && m.file != "" {
			if in, name := c.declaredIn(file, names); in != "" {
				return in + "|" + name
			}
		}
	}
	return key
}

func (c *collector) method(file string, class []string, name string, depth int) (settled, bool) {
	if len(class) != 1 {
		return settled{}, false
	}
	if s, ok := c.scriptFunction(file, class[0]+"."+name); ok {
		return s, true
	}
	m := c.web.files[file].imports[class[0]]
	if m.file == "" || depth > maxDepth/2 {
		return settled{}, false
	}
	if m.name == "default" {
		if to := c.web.files[m.file]; to != nil && len(to.standard) == 1 {
			return c.scriptFunction(m.file, to.standard[0]+"."+name)
		}
		return settled{}, false
	}
	return c.scriptFunction(m.file, m.name+"."+name)
}

func (c *collector) scriptFunction(file, name string) (settled, bool) {
	fn := file + "::" + name
	body := c.index.bodiesIn(fn, file)
	if len(body) == 0 {
		return settled{}, false // no name that the graph has not
	}
	f := c.web.files[file]
	return settled{fn: fn, body: body, web: f != nil && f.request[name]}, true
}

// settleWeb is settle for the scripts.
func (c *collector) settleWeb(file string, h webHandler, depth int) (s settled, ok bool) {
	tick()
	if depth == 0 {
		c.steps = 2 * maxHandlerSteps
	}
	if c.steps--; c.steps < 0 {
		return settled{missing: []string{h.written}}, false
	}
	if h.call {
		around, has := c.settleWeb(file, webHandler{lit: h.lit, path: h.path, written: h.written}, depth+1)
		for _, a := range slices.Backward(h.args) {
			if s, ok = c.settleWeb(file, a, depth+1); ok {
				s.through = append(s.through, around.body...)
				switch {
				case has:
				case c.ownName(file, h.path):
					s.missing = append(s.missing, h.written)
				default:
					s.outside = append(s.outside, h.written)
				}
				return s, true
			}
		}
		if has {
			return around, true
		}
		return settled{missing: around.missing}, false
	}
	if h.lit != nil {
		return settled{fn: h.lit.owner.fqn, body: []piece{*h.lit}, web: h.request}, true
	}
	if s, ok = c.find(file, h.path, depth+1); ok {
		return s, true
	}
	if h.written != "" {
		s.missing = []string{h.written}
	}
	return s, false
}

// ownName says whether a name may be of the project and not of a library.
func (c *collector) ownName(file string, names []string) bool {
	if len(names) == 0 {
		return true // it was not a name that can be followed
	}
	f := c.web.files[file]
	if f == nil {
		return true
	}
	m, had := f.imports[names[0]]
	return !had || m.file != "" || !c.outsideModule(m.from)
}

func (c *collector) finishWeb() error {
	code := c.web
	mounts := map[string][]webMount{}
	isRouter := map[string]bool{}
	for _, m := range code.mounts {
		m.at, m.parent = m.parent, c.canonical(m.parent)
		key := c.canonical(m.key)
		if len(m.child.path) > 0 && strings.HasPrefix(m.child.path[0], "\x00") { // require("./x") written there
			file, _, _ := strings.Cut(m.at, "|")
			if in, name := c.declaredIn(file, m.child.path); in != "" {
				key = in + "|" + name
			}
		}
		mounts[key] = append(mounts[key], m)
	}
	for _, e := range code.pending {
		isRouter[c.canonical(e.router)] = true
	}
	uses := map[string][]webHandler{}
	for _, key := range slices.Sorted(maps.Keys(code.uses)) {
		to := c.canonical(key)
		uses[to] = append(uses[to], code.uses[key]...)
	}
	parts := map[string][]webMount{}
	for _, key := range slices.Sorted(maps.Keys(code.parts)) {
		to := c.canonical(key)
		parts[to] = append(parts[to], code.parts[key]...)
	}
	type handled struct {
		piece
		o    origin
		name string
	}
	messages := map[string][]handled{}
	for _, e := range code.pending {
		tick()
		if err := c.ctx.Err(); err != nil {
			return err
		}
		file := e.at.file
		s, ok := c.settleWeb(file, e.handler, 0)
		if e.found && !ok {
			continue
		}
		if !e.sure && !e.found && !(ok && (s.web || e.quiet && e.kind == "message")) {
			// Something with a path is given a function: a client's callback, or
			// a server of a kind not known here.
			if name, known := textOf(e.name, code.constant); ok && !e.quiet && known && strings.HasPrefix(name.raw, "/") {
				c.loose(e.at)
			}
			continue
		}
		said, known := textOf(e.name, code.constant)
		name, beforeKnown := said.open, true
		behind := e.behind
		if e.kind == "http" {
			at, given := c.canonical(e.router), e.given
			for i := 0; ; i++ {
				tick()
				behind = append(slices.Clip(behind), uses[at][:min(len(uses[at]), maxBehind+1)]...)
				for _, p := range parts[at][:min(len(parts[at]), maxLook)] {
					// What is not known to be for others is before this one too.
					if prefix, ok := textOf(p.prefix, code.constant); ok && known && !strings.HasPrefix(said.raw, strings.TrimSuffix(prefix.raw, "/")) {
						continue
					}
					for _, b := range p.behind {
						if tick(); !isRouter[c.canonical(b.from+"|"+strings.Join(b.path, "."))] {
							behind = append(behind, b)
						}
					}
				}
				file, router, _ := strings.Cut(at, "|")
				made := webRouter{}
				if f := code.files[file]; f != nil {
					made = f.routers[router]
				}
				under := mounts[at]
				if len(under) != 1 || i > maxDepth/2 {
					beforeKnown = len(under) == 0 && !given && !made.part
					under = under[:min(len(under), 1)]
				}
				prefixes := []written{made.prefix}
				if len(under) > 0 {
					prefixes = append(prefixes, under[0].prefix)
				}
				for _, p := range prefixes {
					prefix, ok := textOf(p, code.constant)
					known = known && ok
					said = joined{strings.TrimSuffix(prefix.raw, "/") + said.raw, strings.TrimSuffix(prefix.open, "/") + said.open}
				}
				if len(under) == 0 || i > maxDepth/2 {
					break
				}
				behind = append(slices.Clip(behind), under[0].behind...)
				at, given = under[0].parent, under[0].given
			}
			name = said.open
		}
		if !known {
			if ok || e.sure && e.kind == "http" {
				c.loose(e.at)
			}
			continue
		}
		if e.first {
			name, _, _ = strings.Cut(strings.TrimSpace(name), " ")
		}
		if e.method != "" {
			name = strings.TrimSpace(e.method + " " + name)
		}
		o := origin{handler: s.body, through: s.through, missing: s.missing, outside: s.outside}
		if !beforeKnown {
			o.missing = append(o.missing, unknownBefore)
		}
		registration := e.at
		registration.name = "registration"
		switch {
		case !ok:
			o.handler = nil
			if len(o.missing) == 0 {
				o.missing = []string{"the handler of " + name}
			}
			o.through = append([]piece{registration}, o.through...)
		case e.at.covers(s.body[0]):
			at := e.at
			at.name = s.body[0].name
			if o.handler = []piece{at}; e.class != nil {
				o.through = append(o.through, *e.class)
				if code.global {
					o.missing = append(o.missing, "what stands before the whole application")
				}
			}
		default:
			o.through = append([]piece{registration}, o.through...)
		}
		for i, b := range behind {
			tick()
			if i == maxBehind {
				o.missing = append(o.missing, "more of what stands before "+shown(name))
				break
			}
			// Behind a route all of a wrapper is of interest, what it makes too.
			m, ok := c.settleWeb(b.from, b, 0)
			o.through = append(append(o.through, m.body...), m.through...)
			o.outside = append(o.outside, m.outside...)
			switch {
			case !ok && !c.ownName(b.from, b.path):
				o.outside = append(o.outside, b.written)
			case !ok && len(m.missing) == 0:
				o.missing = append(o.missing, "something that stands before "+shown(name))
			default:
				o.missing = append(o.missing, m.missing...)
			}
		}
		if c.add(e.kind, name, e.at, s.fn, o) && e.message && ok {
			messages[s.body[0].file] = append(messages[s.body[0].file], handled{piece: s.body[0], o: o, name: name})
		}
	}
	for _, sw := range code.switches {
		tick()
		if err := c.ctx.Err(); err != nil {
			return err
		}
		// The innermost handler around it.
		best := -1
		in := messages[sw.at.file]
		for i, h := range in {
			tick()
			if h.covers(sw.at) && (best < 0 || h.end-h.line < in[best].end-in[best].line) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		for _, k := range sw.cases {
			name, known := textOf(k.name, code.constant)
			if !known {
				c.loose(k.at)
				continue
			}
			// What stands before the choice is for all of them: whoever sent it
			// is looked at there.
			before := in[best].piece
			before.end, before.name, before.part = sw.at.line, "before the choice", true
			o := origin{handler: []piece{k.at}, through: append([]piece{before}, in[best].o.through...), missing: in[best].o.missing, outside: in[best].o.outside}
			c.add("message", name.open, k.at, k.at.owner.fqn, o)
		}
	}
	for _, m := range code.models {
		fn := m.at.owner.fqn
		o := origin{handler: c.index.bodiesIn(fn, m.at.file)}
		if len(o.handler) == 0 {
			if o.handler = slices.Clone(m.users); len(m.users) > 0 {
				fn = m.users[0].owner.fqn
			}
			o.handler = append(o.handler, m.at)
		}
		for _, t := range m.tools {
			if s, ok := c.settleWeb(m.at.file, t, 0); ok {
				o.through = append(o.through, s.body...)
			} else if len(t.path) > 0 {
				if p, had := c.placeOf(m.at.file, t.path[0]); had {
					o.through = append(o.through, p)
				} else {
					o.missing = append(o.missing, s.missing...)
				}
			}
		}
		c.addModel(m.at, fn, o)
	}
	return nil
}

// placeOf is where a name is declared, here or in the file it comes from.
func (c *collector) placeOf(file, name string) (piece, bool) {
	f := c.web.files[file]
	if p, ok := f.places[name]; ok {
		return p, true
	}
	if m, ok := f.imports[name]; ok && c.web.files[m.file] != nil {
		p, ok := c.web.files[m.file].places[m.name]
		return p, ok
	}
	return piece{}, false
}
