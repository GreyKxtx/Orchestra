package checks

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

// taintedDeep is how deep an expression is followed, taintedMany how many ends
// of a file are kept, and taintedAbout how many values one may be made of.
// What goes beyond is said.
const (
	taintedDeep  = 200
	taintedMany  = 5000
	taintedAbout = 200
)

// What a value is that is no text yet.
const (
	taintedIsRequest = "request" // *http.Request
	taintedIsURL     = "url"
	taintedIsForm    = "form" // url.Values, http.Header, mux.Vars
	taintedIsContext = "context"
	taintedIsStream  = "stream" // the body, or a file of settings
	taintedIsData    = "data"   // what was read from it
	taintedIsDecoder = "decoder"
	taintedIsStruct  = "struct" // what it was decoded into, and the fields of that
	taintedIsList    = "list"
	taintedIsFlag    = "flag" // a pointer to text
	taintedIsClient  = "client"
)

// taintedValue is what is known of an expression. Without a from it may be
// anything the program made itself.
type taintedValue struct {
	from   *taintedFrom
	is     string // "" for text
	name   string // of a thing that is no text: "r.URL"
	shape  taintedShape
	scheme bool // it is http:// or https://
	root   bool // it is "/"
	rooted bool // it stands after "/"
	steps  []int
	// about are the keys of all it was made of, whether it can be followed or
	// not: whoever decides by it has looked at those. In order.
	about []int
	// exact is set by who made it, for eval: what the expression has in it is
	// not what it is about.
	exact bool
}

func (v taintedValue) text() bool { return v.from != nil && (v.is == "" || v.is == taintedIsStruct) }

// taintedKey is a thing that can be looked at. Whoever looks at one has looked
// at what is in it.
type taintedKey struct {
	in      int // the key of what it is in, 0 for nothing
	name    string
	checked bool
	made    bool // by a function of the package that was given nothing from outside
}

// taintedVar is one variable. Another of its name further in is another.
type taintedVar struct {
	taintedValue
	given bool // the function was given it
}

type taintedWalk struct {
	g     *goCode
	fn    *goFunc
	types *unclosedFunc
	fact  *taintedFact
	flags map[string]taintedValue // of the file
	env   map[string]*taintedVar
	undo  []taintedHidden // what the blocks one is in declared
	keys  []taintedKey
	known map[taintedKey]int
	about []int // of what was gone through of the expression one is in
	lits  int   // the closures one is in
	depth int
}

// taintedHidden is the variable a declaration hid, nil for none.
type taintedHidden struct {
	name string
	was  *taintedVar
}

// taintedLook goes through the functions of a file once, in the order the
// code is written, and follows what comes from outside.
func taintedLook(g *goCode) *taintedFact {
	fact := &taintedFact{}
	flags := map[string]taintedValue{}
	fns := g.funcs()
	for _, fn := range fns {
		if fn.decl == nil {
			w := newTaintedWalk(g, fn, fact, nil)
			w.decl(fn.node)
			for name, v := range w.env {
				if v.is == taintedIsFlag {
					flags[name] = taintedValue{from: v.from, is: v.is, name: v.name}
				}
			}
		}
	}
	for _, fn := range fns {
		if fn.decl == nil {
			continue
		}
		fact.decls = append(fact.decls, fn.name)
		if fn.decl.Body == nil {
			continue
		}
		w := newTaintedWalk(g, fn, fact, flags)
		if fn.decl.Recv != nil {
			w.given(fn.decl.Recv)
		}
		w.params(fn.decl.Type, true)
		w.block(fn.decl.Body)
	}
	return fact
}

func newTaintedWalk(g *goCode, fn *goFunc, fact *taintedFact, flags map[string]taintedValue) *taintedWalk {
	w := &taintedWalk{g: g, fn: fn, fact: fact, flags: flags, env: map[string]*taintedVar{}, keys: make([]taintedKey, 1), known: map[taintedKey]int{}}
	w.types = &unclosedFunc{types: swallowedTypes(g, fn), foreign: unclosedForeign(g, fn)}
	return w
}

// key is the number of a thing by its name and what it is in.
func (w *taintedWalk) key(in int, name string) int {
	k := taintedKey{in: in, name: name}
	n, ok := w.known[k]
	if !ok {
		n = len(w.keys)
		w.keys, w.known[k] = append(w.keys, k), n
	}
	return n
}

// keyAt is the key of what begins at a place of the file, and nowhere else.
func (w *taintedWalk) keyAt(in int, name string, at token.Pos) int {
	return w.key(in, name+" "+strconv.Itoa(int(at)))
}

// looked reports that somebody has decided by a value, by one it was made of
// or by what one of them is in.
func (w *taintedWalk) looked(about []int) bool {
	for _, k := range about {
		for ; k != 0; k = w.keys[k].in {
			if w.keys[k].checked {
				return true
			}
		}
	}
	return false
}

// union is what a value made of two is about. When that is more than can be
// kept, all of it is taken for checked: nothing false is said of it.
func (w *taintedWalk) union(a, b []int) []int {
	switch {
	case len(b) == 0:
		return a
	case len(a) == 0 || len(a) == 1 && len(b) == 1 && a[0] == b[0]:
		return b
	}
	out := slices.Concat(a, b)
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > taintedAbout {
		// A table of what the program makes itself loses nothing by it.
		w.fact.cut = w.fact.cut || slices.ContainsFunc(out, func(k int) bool { return !w.keys[k].made })
		w.check(out)
		out = out[:1]
	}
	return slices.Clip(out)
}

func (w *taintedWalk) check(about []int) {
	for _, k := range about {
		w.keys[k].checked = true
	}
}

// scope goes through what may declare names that are gone after it.
func (w *taintedWalk) scope(in func()) {
	n := len(w.undo)
	in()
	for len(w.undo) > n {
		last := w.undo[len(w.undo)-1]
		w.undo = w.undo[:len(w.undo)-1]
		if last.was == nil {
			delete(w.env, last.name)
		} else {
			w.env[last.name] = last.was
		}
	}
}

func (w *taintedWalk) declare(name string, v taintedValue, given bool) {
	w.undo = append(w.undo, taintedHidden{name, w.env[name]})
	w.env[name] = &taintedVar{v, given}
}

// variable is what a name stands for, made when it is of the package.
func (w *taintedWalk) variable(name string) *taintedVar {
	if v := w.env[name]; v != nil {
		return v
	}
	v := &taintedVar{taintedValue: w.flag(name), given: true}
	w.env[name] = v
	return v
}

func (w *taintedWalk) flag(name string) taintedValue {
	v, ok := w.flags[name]
	if !ok {
		return taintedValue{}
	}
	from := *v.from
	from.key = w.key(0, "flag "+name)
	v.from = &from
	return v
}

// given are names of a function nothing is known of.
func (w *taintedWalk) given(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, p := range list.List {
		for _, id := range p.Names {
			w.declare(id.Name, taintedValue{}, true)
		}
	}
}

// params are what a function is given. A request is one that came in when
// there is somebody to answer beside it; else whoever calls must have got it.
func (w *taintedWalk) params(t *ast.FuncType, declared bool) {
	w.given(t.Params)
	w.given(t.Results)
	if t.Params == nil {
		return
	}
	answers, command := false, false
	for _, p := range t.Params.List {
		of, name := w.typed(p.Type)
		answers = answers || of == "net/http" && name == "ResponseWriter"
		command = command || of == "github.com/spf13/cobra" && name == "Command"
	}
	i := -1
	for _, p := range t.Params.List {
		of, name := w.typed(p.Type)
		for range max(1, len(p.Names)) {
			i++
		}
		for j, id := range p.Names {
			from := &taintedFrom{kind: taintedRequest, key: w.keyAt(0, id.Name, id.Pos()), name: id.Name, line: w.g.line(id.Pos()), index: i - len(p.Names) + 1 + j}
			v := taintedValue{from: from, name: id.Name}
			switch {
			case of == "net/http" && name == "Request" && answers:
				v.is = taintedIsRequest
			case of == "net/http" && name == "Request" && declared:
				from.kind, v.is = taintedParam, taintedIsRequest
			case of == "net/http" && name == "Client":
				v = taintedValue{is: taintedIsClient, name: id.Name}
			case taintedIsRouter(of) && (name == "Context" || name == "Ctx"):
				v.is = taintedIsContext
			case command && taintedIsStrings(p.Type):
				from.kind, v.is = taintedArgs, taintedIsList
			case declared && goCodePath(p.Type) == "string":
				from.kind = taintedParam
				v = taintedValue{from: from, shape: taintedShape{lead: true}}
			default:
				continue
			}
			w.env[id.Name].taintedValue = v
		}
	}
}

// typed is the package and the name of a type of another package, or a
// pointer to one.
func (w *taintedWalk) typed(t ast.Expr) (of, name string) {
	if p, ok := t.(*ast.StarExpr); ok {
		t = p.X
	}
	return w.g.member(&goFunc{}, t)
}

func taintedIsRouter(of string) bool {
	return strings.HasPrefix(of, "github.com/gin-gonic/gin") || strings.HasPrefix(of, "github.com/labstack/echo") ||
		strings.HasPrefix(of, "github.com/gofiber/fiber")
}

func taintedIsStrings(t ast.Expr) bool {
	a, ok := t.(*ast.ArrayType)
	return ok && a.Len == nil && goCodePath(a.Elt) == "string"
}

// --- statements ---

func (w *taintedWalk) block(b *ast.BlockStmt) {
	if b != nil {
		w.scope(func() { w.list(b.List) })
	}
}

func (w *taintedWalk) list(list []ast.Stmt) {
	for _, s := range list {
		w.stmt(s)
	}
}

func (w *taintedWalk) stmt(s ast.Stmt) {
	w.g.f.Checkpoint()
	switch s := s.(type) {
	case *ast.BlockStmt:
		w.block(s)
	case *ast.LabeledStmt:
		w.stmt(s.Stmt)
	case *ast.ExprStmt:
		w.eval(s.X)
	case *ast.GoStmt:
		w.eval(s.Call)
	case *ast.DeferStmt:
		w.eval(s.Call)
	case *ast.SendStmt:
		w.eval(s.Chan)
		w.eval(s.Value)
	case *ast.IncDecStmt:
		w.eval(s.X)
	case *ast.AssignStmt:
		w.assign(s.Lhs, s.Rhs, s.Tok, w.g.line(s.Pos()))
	case *ast.DeclStmt:
		w.decl(s.Decl)
	case *ast.ReturnStmt:
		w.gives(s)
	case *ast.IfStmt:
		w.scope(func() {
			w.head(s.Init, s.Cond)
			w.block(s.Body)
			if s.Else != nil {
				w.stmt(s.Else)
			}
		})
	case *ast.ForStmt:
		w.scope(func() {
			w.head(s.Init, s.Cond)
			w.block(s.Body)
			if s.Post != nil {
				w.stmt(s.Post)
			}
		})
	case *ast.RangeStmt:
		w.scope(func() { w.ranges(s) })
	case *ast.SwitchStmt:
		w.scope(func() {
			w.head(s.Init, s.Tag)
			w.block(s.Body)
		})
	case *ast.TypeSwitchStmt:
		w.scope(func() {
			w.head(s.Init, nil)
			w.stmt(s.Assign)
			w.block(s.Body)
		})
	case *ast.SelectStmt:
		w.block(s.Body)
	case *ast.CaseClause:
		for _, e := range s.List {
			w.decides(w.eval(e))
		}
		w.scope(func() { w.list(s.Body) })
	case *ast.CommClause:
		w.scope(func() {
			w.head(s.Comm, nil)
			w.list(s.Body)
		})
	}
}

// head is what a statement does first, and what it decides by.
func (w *taintedWalk) head(first ast.Stmt, by ast.Expr) {
	if first != nil {
		w.stmt(first)
	}
	if by != nil {
		w.decides(w.eval(by))
	}
}

func (w *taintedWalk) decl(n ast.Node) {
	d, ok := n.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, s := range d.Specs {
		if v, ok := s.(*ast.ValueSpec); ok {
			names := make([]ast.Expr, len(v.Names))
			for i, id := range v.Names {
				names[i] = id
			}
			w.assign(names, v.Values, token.DEFINE, w.g.line(v.Pos()))
		}
	}
}

func (w *taintedWalk) assign(to, from []ast.Expr, tok token.Token, line int) {
	new := tok == token.DEFINE
	switch {
	case len(from) == 0:
		for _, l := range to {
			w.put(l, taintedValue{}, line, new)
		}
	case len(to) == len(from):
		values := make([]taintedValue, len(from))
		for i, e := range from {
			values[i] = w.eval(e)
		}
		if !new && tok != token.ASSIGN {
			w.grows(to[0], values[0], tok, line)
			return
		}
		for i, l := range to {
			w.put(l, values[i], line, new)
		}
	case len(from) == 1:
		v := w.eval(from[0])
		for i, l := range to {
			w.put(l, v.result(i), line, new)
		}
	default: // it does not compile
		for _, e := range from {
			w.eval(e)
		}
	}
}

// result is one of several a call gave. An error beside a value that can be
// followed only says whether there is one.
func (v taintedValue) result(i int) taintedValue {
	switch {
	case i == 0 || v.from == nil:
		return v
	case v.from.kind == taintedCall:
		from := *v.from
		from.index = i
		v.from = &from
		return v
	}
	return taintedValue{}
}

// grows is x += v and its like.
func (w *taintedWalk) grows(to ast.Expr, v taintedValue, tok token.Token, line int) {
	old := w.eval(to)
	id, ok := ast.Unparen(to).(*ast.Ident)
	if !ok {
		w.set(to, old, v)
		return
	}
	about := w.union(old.about, v.about)
	if v = taintedJoin(old, v); tok != token.ADD_ASSIGN {
		v = taintedValue{}
	}
	v.about = about
	w.put(id, v, line, false)
}

// set is a field or an element that is something else from here on.
func (w *taintedWalk) set(to ast.Expr, old, v taintedValue) {
	if old.text() {
		w.check(old.about)
	}
	w.adds(to, v.about, true)
}

func (w *taintedWalk) put(to ast.Expr, v taintedValue, line int, new bool) {
	id, ok := ast.Unparen(to).(*ast.Ident)
	if !ok {
		w.set(to, w.eval(to), v)
		return
	}
	if id.Name == "_" {
		return
	}
	if v.from != nil && (len(v.steps) == 0 && v.from.line != line || len(v.steps) > 0 && v.steps[len(v.steps)-1] != line) {
		v.steps = append(slices.Clip(v.steps), line)
		if len(v.steps) > 2*taintedMost {
			v.steps = v.steps[1:]
		}
	}
	if new {
		w.declare(id.Name, v, false)
		return
	}
	w.variable(id.Name).taintedValue = v
}

// adds notes that something is kept in a variable from here on: in a field of
// it, or wherever a function put it. Of what a function was given only the
// first is known.
func (w *taintedWalk) adds(to ast.Expr, about []int, field bool) {
	if len(about) == 0 {
		return
	}
	if v := w.keptIn(to); v != nil && v.from == nil && (field || !v.given) {
		v.about = w.union(v.about, about)
	}
}

// keptIn is the variable a field or an element is of, nil for none.
func (w *taintedWalk) keptIn(e ast.Expr) *taintedVar {
	for range taintedDeep {
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.Ident:
			return w.variable(x.Name)
		default:
			return nil
		}
	}
	return nil
}

func (w *taintedWalk) ranges(s *ast.RangeStmt) {
	v := w.eval(s.X)
	new, line := s.Tok == token.DEFINE, w.g.line(s.Pos())
	key, value := taintedValue{about: v.about}, taintedValue{about: v.about}
	switch v.is {
	case taintedIsList:
		v.is, v.shape = "", taintedShape{lead: true}
		key, value = taintedValue{}, v
	case taintedIsStruct:
		key, value = taintedValue{}, v
	}
	if s.Key != nil {
		w.put(s.Key, key, line, new)
	}
	if s.Value != nil {
		w.put(s.Value, value, line, new)
	}
	w.block(s.Body)
}

func (w *taintedWalk) gives(s *ast.ReturnStmt) {
	results := s.Results
	if named := w.fn.decl; len(results) == 0 && named != nil && named.Type.Results != nil {
		for _, field := range named.Type.Results.List {
			for _, id := range field.Names {
				results = append(results, id)
			}
		}
	}
	for i, e := range results {
		v := w.eval(e)
		if w.lits > 0 || !v.text() || v.from.kind == taintedCall {
			continue
		}
		if len(w.fact.gives) >= taintedMany {
			w.fact.cut = true
			return
		}
		w.fact.gives = append(w.fact.gives, taintedPass{
			fn: w.fn.name, index: i, in: w.fn.name, from: *v.from, shape: v.shape, steps: v.steps, line: w.g.line(s.Pos()),
		})
	}
}

// decides notes that the program goes one way or another by a value. Whether
// that is a check of what matters nobody can tell: it is believed, of the
// value and of all it was made of.
func (w *taintedWalk) decides(v taintedValue) { w.check(v.about) }

// --- expressions ---

// eval tells what an expression is, and notes the calls in it. It goes
// through every expression once.
func (w *taintedWalk) eval(e ast.Expr) taintedValue {
	if e == nil {
		return taintedValue{}
	}
	if w.depth >= taintedDeep {
		w.fact.cut = true
		return taintedValue{}
	}
	w.depth++
	defer func() { w.depth-- }()
	w.g.f.Checkpoint()
	before := w.about
	w.about = nil
	v := w.value(e)
	if !v.exact {
		v.about = w.union(v.about, w.about)
	}
	v.exact = false
	// Of a request nearly everything a handler does is about.
	if v.from != nil && v.is != taintedIsRequest && v.is != taintedIsContext {
		v.about = w.union(v.about, []int{v.from.key})
	}
	if w.looked(v.about) {
		v = taintedValue{shape: taintedShape{sql: v.shape.sql}}
	}
	if w.about = nil; w.depth > 1 {
		w.about = w.union(before, v.about)
	}
	return v
}

// taintedNothing is what tells nothing of what it was made of.
var taintedNothing = taintedValue{exact: true}

func (w *taintedWalk) value(e ast.Expr) taintedValue {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return w.eval(e.X)
	case *ast.BasicLit:
		return taintedLiteral(e)
	case *ast.Ident:
		if v := w.env[e.Name]; v != nil {
			return v.taintedValue
		}
		return w.flag(e.Name)
	case *ast.SelectorExpr:
		return w.selected(e)
	case *ast.StarExpr:
		v := w.eval(e.X)
		if v.is == taintedIsFlag {
			v.is, v.shape = "", taintedShape{lead: true}
		}
		return v
	case *ast.UnaryExpr:
		return w.eval(e.X)
	case *ast.BinaryExpr:
		return w.binary(e)
	case *ast.IndexExpr:
		v := w.eval(e.X)
		w.eval(e.Index)
		switch {
		case v.is == taintedIsForm:
			out := w.read(v, v.name, e.Index, w.g.line(e.Pos()))
			if w.keys[v.from.key].name != "path" {
				out.is, out.name = taintedIsList, v.name // each may be there more than once
			}
			return out
		case v.is == taintedIsList:
			v.is, v.shape = "", taintedShape{lead: true}
			return v
		case v.is == taintedIsStruct:
			return v
		}
	case *ast.SliceExpr:
		v := w.eval(e.X)
		w.eval(e.Low)
		w.eval(e.High)
		w.eval(e.Max)
		return v
	case *ast.TypeAssertExpr:
		return w.eval(e.X)
	case *ast.CompositeLit:
		for _, x := range e.Elts {
			w.eval(x)
		}
		if of, name := w.g.member(w.fn, e.Type); of == "net/http" && name == "Client" {
			return taintedValue{is: taintedIsClient}
		}
	case *ast.KeyValueExpr:
		w.eval(e.Key)
		w.eval(e.Value)
	case *ast.FuncLit:
		w.lits++
		w.scope(func() {
			w.params(e.Type, false)
			w.block(e.Body)
		})
		w.lits--
	case *ast.CallExpr:
		v := w.call(e)
		if !v.exact {
			w.leaves(e)
		}
		return v
	}
	return taintedValue{}
}

func taintedLiteral(lit *ast.BasicLit) taintedValue {
	text := taintedText(lit)
	return taintedValue{shape: taintedShape{sql: taintedIsStatement(text)}, scheme: text == "http://" || text == "https://", root: text == "/"}
}

// taintedText is what a literal says, "" for anything else.
func taintedText(e ast.Expr) string {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return text
}

// taintedIsStatement reports the beginning of a statement in SQL: its first
// word, and the one that belongs to it.
func taintedIsStatement(text string) bool {
	words := strings.Fields(strings.ToLower(text[:min(len(text), 500)]))
	if len(words) < 2 {
		return false
	}
	switch words[0] {
	case "select":
		return slices.Contains(words, "from")
	case "insert", "replace":
		return words[1] == "into"
	case "delete":
		return words[1] == "from"
	case "update":
		return slices.Contains(words, "set")
	case "drop", "create", "alter", "truncate":
		return words[1] == "table" || words[1] == "database" || words[1] == "index" || words[1] == "view"
	}
	return false
}

// leaves notes that a call may have left what it was given in anything it can
// get at, and may have set right what it was given the address of.
func (w *taintedWalk) leaves(c *ast.CallExpr) {
	about := w.about // of all that is in the call
	if fun, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok {
		if of, _ := w.g.member(w.fn, fun); of == "" {
			w.adds(fun.X, about, false)
		}
	}
	for _, a := range c.Args {
		if u, ok := ast.Unparen(a).(*ast.UnaryExpr); ok && u.Op == token.AND {
			a = u.X
			if v := w.keptIn(a); v != nil && v.text() {
				w.check([]int{v.from.key})
			}
		}
		w.adds(a, about, false)
	}
}

func (w *taintedWalk) selected(e *ast.SelectorExpr) taintedValue {
	if of, name := w.g.member(w.fn, e); of != "" {
		switch {
		case of == "os" && name == "Args":
			from := &taintedFrom{kind: taintedArgs, key: w.key(0, "os.Args"), name: "os.Args", line: w.g.line(e.Pos())}
			return taintedValue{from: from, is: taintedIsList}
		case of == "net/http" && name == "DefaultClient":
			return taintedValue{is: taintedIsClient}
		}
		return taintedValue{}
	}
	v := w.eval(e.X)
	name, line := e.Sel.Name, w.g.line(e.Pos())
	switch v.is {
	case taintedIsContext:
		if name == "Request" {
			v.is, v.name, v.exact = taintedIsRequest, v.name+".Request", true
			return v
		}
		return taintedNothing
	case taintedIsRequest:
		switch name {
		case "URL":
			return w.part(v, taintedIsURL, v.name+"."+name, "url")
		case "Form", "PostForm":
			return w.part(v, taintedIsForm, v.name+"."+name, "url", "form")
		case "Header":
			return w.part(v, taintedIsForm, v.name+"."+name, "header")
		case "Body":
			return w.part(v, taintedIsStream, v.name+"."+name, "body")
		case "RequestURI":
			return taintedValue{about: []int{w.key(v.from.key, "url")}}
		}
		return taintedNothing
	case taintedIsURL:
		switch name {
		case "Path", "RawPath":
			return w.read(w.part(v, v.is, v.name, "path"), v.name+"."+name, nil, line)
		case "RawQuery":
			return w.read(w.part(v, v.is, v.name, "form"), v.name+"."+name, nil, line)
		}
		return taintedNothing
	case taintedIsStruct:
		if !w.mayBeText(goCodePath(e)) {
			return taintedNothing
		}
		from := *v.from
		from.key = w.key(from.key, name)
		v.from, v.about, v.exact = &from, nil, true
		return v
	}
	return taintedValue{}
}

// part is something of a request, by what it is in: whoever looks at the whole
// path has looked at each part of it.
func (w *taintedWalk) part(v taintedValue, is, name string, in ...string) taintedValue {
	from := *v.from
	for _, part := range in {
		from.key = w.key(from.key, part)
	}
	return taintedValue{from: &from, is: is, name: name, steps: v.steps, exact: true}
}

// mayBeText is false for a field the file declares as a number or the like.
func (w *taintedWalk) mayBeText(name string) bool {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return true
	}
	own, _ := w.types.typeOf(w.g, w.fn, name[:i])
	t, ok := w.g.fieldOf(own, name[i+1:]).(*ast.Ident)
	if !ok {
		return true
	}
	switch t.Name {
	case "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "byte", "rune":
		return false
	}
	return true
}

// read is text taken from a part of a request. by is the name it is asked for
// by, and however it is asked for, it is the same.
func (w *taintedWalk) read(v taintedValue, name string, by ast.Expr, line int) taintedValue {
	from := *v.from
	from.name, from.line, from.reads = name, line, from.kind == taintedParam
	if by != nil {
		from.key = w.key(from.key, "("+taintedWritten(by)+")")
	}
	return taintedValue{from: &from, shape: taintedShape{lead: true}, exact: true}
}

// taintedWritten is how an argument is written, as far as that is short.
func taintedWritten(e ast.Expr) string {
	if text := taintedText(e); text != "" {
		return strconv.Quote(text)
	}
	return goCodePath(e)
}

func (w *taintedWalk) binary(e *ast.BinaryExpr) taintedValue {
	x := w.eval(e.X)
	if e.Op == token.LAND || e.Op == token.LOR {
		w.decides(x) // what is after it is gone through only then
	}
	y := w.eval(e.Y)
	switch e.Op {
	case token.ADD:
		return taintedJoin(x, y)
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		if taintedThereIsOne(x, e.Y) || taintedThereIsOne(y, e.X) {
			return taintedNothing
		}
	}
	return taintedValue{}
}

// taintedThereIsOne reports a value compared with nothing: whether there is
// one at all is no check of it. Whether somebody had something against it is.
func taintedThereIsOne(v taintedValue, by ast.Expr) bool {
	if v.from == nil || !swallowedIsNothing(by) {
		return false
	}
	return v.from.kind != taintedCall || goCodePath(by) != "nil" &&
		!slices.ContainsFunc(v.from.given, func(p taintedPass) bool { return !p.request })
}

// taintedJoin is one text after another.
func taintedJoin(a, b taintedValue) taintedValue {
	switch {
	case a.text():
		a.shape.joined = true
		return a
	case b.text():
		b.shape = taintedShape{lead: b.shape.lead && a.scheme, joined: true, sql: a.shape.sql}
		b.rooted = a.root
		return b
	}
	return taintedValue{shape: taintedShape{sql: a.shape.sql}}
}

// taintedThrough are the functions that give back the text they were given,
// or a longer one with it in: by which argument.
var taintedThrough = map[string]bool{
	"strings.TrimSpace": true, "strings.Trim": true, "strings.TrimLeft": true, "strings.TrimRight": true, "strings.TrimPrefix": true, "strings.TrimSuffix": true,
	"strings.ToLower": true, "strings.ToUpper": true, "strings.Clone": true,
	"net/url.QueryUnescape": true, "net/url.PathUnescape": true,
	"path/filepath.FromSlash": true, "path/filepath.ToSlash": true, "path/filepath.Abs": true, "path/filepath.Clean": true, "path.Clean": true,
}

// taintedFiles are the functions that touch a file, by which of their
// arguments name it. Those that hand out files, http.ServeFile and its like,
// are not among them: they look at the path of a request themselves.
var taintedFiles = map[string][]int{
	"os.Open": {0}, "os.OpenFile": {0}, "os.Create": {0}, "os.ReadFile": {0}, "os.WriteFile": {0}, "os.ReadDir": {0},
	"os.Remove": {0}, "os.RemoveAll": {0}, "os.Rename": {0, 1}, "os.Mkdir": {0}, "os.MkdirAll": {0},
	"io/ioutil.ReadFile": {0}, "io/ioutil.WriteFile": {0}, "io/ioutil.ReadDir": {0},
}

var taintedAddresses = map[string]int{
	"net/http.Get": 0, "net/http.Head": 0, "net/http.Post": 0, "net/http.PostForm": 0, "net/http.NewRequest": 1, "net/http.NewRequestWithContext": 2,
}

// taintedAsks are the methods of a client that ask a server.
var taintedAsks = []string{"Get", "Head", "Post", "PostForm"}

// taintedQueries are the methods that take a query, by which argument is its
// text. That it is a database's the text shows.
var taintedQueries = map[string]int{
	"Query": 0, "QueryRow": 0, "Exec": 0, "Prepare": 0, "Raw": 0, "QueryContext": 1, "QueryRowContext": 1, "ExecContext": 1, "PrepareContext": 1,
}

func (w *taintedWalk) call(c *ast.CallExpr) taintedValue {
	line := w.g.line(c.Pos())
	of, name := w.g.called(w.fn, c)
	var on taintedValue
	fun, method := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if of == "" && method {
		on = w.eval(fun.X)
	} else if lit, ok := ast.Unparen(c.Fun).(*ast.FuncLit); ok {
		w.eval(lit)
	}
	args := make([]taintedValue, len(c.Args))
	for i, a := range c.Args {
		args[i] = w.eval(a)
	}
	if of != "" {
		return w.packageCall(c, of, name, args, line)
	}
	if _, ok := ast.Unparen(c.Fun).(*ast.ArrayType); ok && len(args) == 1 {
		return args[0]
	}
	if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
		if w.fn.locals[id.Name] {
			w.eval(id)
			return taintedValue{}
		}
		switch id.Name {
		case "string":
			if len(args) == 1 {
				return args[0]
			}
		case "len", "cap":
			// How many there are, or how much came in, says nothing of one.
			if len(args) == 1 && (args[0].is == taintedIsList || args[0].is == taintedIsData) {
				return taintedNothing
			}
			return taintedValue{}
		case "append", "copy", "panic", "print", "println", "delete", "make", "new", "close", "min", "max":
			return taintedValue{}
		}
		return w.own(id.Name, c, args, line)
	}
	if !method {
		return taintedValue{}
	}
	name = fun.Sel.Name
	if v, ok := w.asked(on, name, c, args, line); ok {
		return v
	}
	if on.is == taintedIsClient && slices.Contains(taintedAsks, name) && len(args) > 0 {
		w.reaches("address", goCodePath(fun), args[0], c, line)
		return taintedNothing
	}
	if on.is == taintedIsStruct {
		w.decides(on) // a method of its own may check it, or set it right
	}
	if own, _ := w.types.typeOf(w.g, w.fn, goCodePath(fun.X)); own != "" {
		return w.own(own+"."+name, c, args, line)
	}
	if i, ok := taintedQueries[name]; ok && i < len(args) {
		// Some have a context before it under the same name.
		if i == 0 && len(args) > 1 && args[1].shape.sql && args[0].from == nil && !args[0].shape.sql {
			i = 1
		}
		if args[i].shape.sql || args[i].from != nil {
			w.reaches("query", "db."+name, args[i], c, line)
		}
		if args[i].shape.sql {
			return taintedNothing
		}
	}
	return taintedValue{}
}

// asked is a method of something that belongs to a request, or reads what
// came in.
func (w *taintedWalk) asked(on taintedValue, name string, c *ast.CallExpr, args []taintedValue, line int) (taintedValue, bool) {
	var by ast.Expr
	if len(c.Args) > 0 {
		by = c.Args[0]
	}
	full := on.name + "." + name
	switch on.is {
	case taintedIsRequest:
		switch name {
		case "FormValue", "PostFormValue":
			return w.read(w.part(on, on.is, on.name, "url", "form"), full, by, line), true
		case "PathValue":
			return w.read(w.part(on, on.is, on.name, "url", "path"), full, by, line), true
		}
	case taintedIsURL:
		switch name {
		case "Query":
			return w.part(on, taintedIsForm, full, "form"), true
		case "String", "EscapedPath", "RequestURI":
			return taintedValue{}, true // not followed, but made of it
		}
	case taintedIsForm:
		switch name {
		case "Get":
			return w.read(on, full, by, line), true
		case "Encode":
			return taintedValue{}, true
		}
	case taintedIsContext:
		in := []string{"url", "form"}
		switch name {
		case "Param", "Params":
			in[1] = "path"
			fallthrough
		case "Query", "DefaultQuery", "QueryParam", "PostForm", "DefaultPostForm", "FormValue":
			if by != nil {
				return w.read(w.part(on, on.is, on.name, in...), full, by, line), true
			}
		case "GetHeader":
			if by != nil {
				return w.read(w.part(on, on.is, on.name, "header"), full, by, line), true
			}
		case "Request":
			on.is, on.name, on.exact = taintedIsRequest, full, true
			return on, true
		case "Bind", "BindJSON", "ShouldBind", "ShouldBindJSON", "ShouldBindQuery", "BodyParser":
			if by != nil {
				w.decodes(w.part(on, on.is, on.name, "body"), full, by, line)
			}
		}
	case taintedIsDecoder:
		if name == "Decode" && by != nil {
			w.decodes(on, on.name, by, line)
		}
	default:
		return taintedValue{}, false
	}
	return taintedNothing, true
}

// decodes puts what came in into a variable.
func (w *taintedWalk) decodes(v taintedValue, name string, to ast.Expr, line int) {
	at := to.Pos()
	if u, ok := ast.Unparen(to).(*ast.UnaryExpr); ok && u.Op == token.AND {
		to = u.X
	}
	id, ok := ast.Unparen(to).(*ast.Ident)
	if !ok {
		return
	}
	from := *v.from
	if from.kind == taintedRequest {
		from.kind = taintedBody
	}
	from.key = w.keyAt(from.key, id.Name, at)
	from.name, from.line, from.reads = name, line, from.kind == taintedParam
	w.variable(id.Name).taintedValue = taintedValue{from: &from, is: taintedIsStruct, shape: taintedShape{lead: true}}
}

// own is a call of a function of the package. The same call twice gives the
// same.
func (w *taintedWalk) own(name string, c *ast.CallExpr, args []taintedValue, line int) taintedValue {
	from := taintedFrom{kind: taintedCall, name: name, line: line, callee: name}
	in, written := 0, "call "+name
	for i, v := range args {
		written += "," + taintedWritten(c.Args[i])
		request := v.is == taintedIsRequest && v.from.kind == taintedRequest
		if request {
			in = v.from.key
		}
		if !request && (!v.text() || v.from.kind == taintedCall) {
			continue
		}
		p := taintedPass{fn: name, index: i, in: w.fn.name, from: *v.from, shape: v.shape, request: request, steps: v.steps, line: line}
		if len(w.fact.passes) >= taintedMany {
			w.fact.cut = true
			break
		}
		w.fact.passes = append(w.fact.passes, p)
		from.given = append(from.given, p)
	}
	from.key = w.key(in, written)
	w.keys[from.key].made = len(from.given) == 0
	return taintedValue{from: &from, shape: taintedShape{lead: true}}
}

func (w *taintedWalk) packageCall(c *ast.CallExpr, of, name string, args []taintedValue, line int) taintedValue {
	full := of + "." + name
	short := goCodePackageName(of) + "." + name
	arg := func(i int) taintedValue {
		if i < len(args) {
			return args[i]
		}
		return taintedValue{}
	}
	if at, ok := taintedFiles[full]; ok {
		for _, i := range at {
			w.reaches("file", short, arg(i), c, line)
		}
		if name == "Open" || name == "ReadFile" {
			return w.settings(short, name == "ReadFile", c, line)
		}
		return taintedNothing
	}
	if i, ok := taintedAddresses[full]; ok {
		w.reaches("address", short, arg(i), c, line)
		return taintedNothing
	}
	switch {
	case taintedThrough[full]:
		if v := arg(0); name != "Clean" || !v.rooted { // "/" + name cannot lead out once it is clean
			if v.is == "" || v.is == taintedIsStruct {
				return v
			}
		}
		return taintedValue{}
	case (of == "path" || of == "path/filepath") && name == "Join":
		return taintedJoined(args)
	case of == "fmt" && strings.HasPrefix(name, "Sprint"), of == "fmt" && name == "Errorf":
		return w.printed(name, c, args)
	case of == "fmt" && strings.HasPrefix(name, "Print"), of == "log", of == "log/slog", full == "os.Stat", full == "os.Lstat", full == "os.IsNotExist":
		return taintedNothing // it says something, and decides nothing
	case of == "os/exec" && (name == "Command" || name == "CommandContext"):
		w.command(short, c, args, line)
		return taintedNothing
	case of == "flag" && len(c.Args) == 0 && name != "Args":
		return taintedValue{}
	case of == "flag":
		from := &taintedFrom{kind: taintedArgs, key: w.keyAt(0, "flag", c.Pos()), name: short, line: line}
		switch name {
		case "Arg":
			return taintedValue{from: from, shape: taintedShape{lead: true}}
		case "Args":
			return taintedValue{from: from, is: taintedIsList, name: short}
		case "String":
			return taintedValue{from: from, is: taintedIsFlag, name: short}
		case "StringVar":
			if to, ok := ast.Unparen(c.Args[0]).(*ast.UnaryExpr); ok {
				if id, ok := ast.Unparen(to.X).(*ast.Ident); ok {
					w.variable(id.Name).taintedValue = taintedValue{from: from, shape: taintedShape{lead: true}}
				}
			}
			return taintedNothing
		}
		return taintedValue{}
	case full == "io.ReadAll", full == "io/ioutil.ReadAll":
		if v := arg(0); v.is == taintedIsStream {
			v.is = taintedIsData
			return v
		}
	case full == "io.LimitReader", full == "bufio.NewReader":
		if v := arg(0); v.is == taintedIsStream {
			return v
		}
	case full == "net/http.MaxBytesReader":
		if v := arg(1); v.is == taintedIsStream {
			return v
		}
	case name == "NewDecoder":
		if v := arg(0); v.is == taintedIsStream {
			v.is, v.name = taintedIsDecoder, short
			return v
		}
	case name == "Unmarshal" && len(c.Args) > 1:
		if v := arg(0); v.is == taintedIsData || v.is == "" && v.from != nil {
			w.decodes(v, short, c.Args[1], line)
			return taintedNothing
		}
	case strings.HasPrefix(of, "github.com/go-chi/chi") && name == "URLParam" && len(c.Args) > 1:
		if v := arg(0); v.is == taintedIsRequest {
			return w.read(w.part(v, v.is, v.name, "url", "path"), short, c.Args[1], line)
		}
	case of == "github.com/gorilla/mux" && name == "Vars":
		if v := arg(0); v.is == taintedIsRequest {
			return w.part(v, taintedIsForm, short, "url", "path")
		}
	}
	return taintedValue{}
}

// taintedJoined is a path of parts. One that starts at "/" cannot lead out of
// it, for Join makes it clean.
func taintedJoined(args []taintedValue) taintedValue {
	for i, v := range args {
		if !v.text() {
			continue
		}
		if i > 0 && args[0].root {
			return taintedValue{}
		}
		v.shape.lead = v.shape.lead && i == 0
		v.shape.joined = v.shape.joined || len(args) > 1
		v.rooted = false
		return v
	}
	return taintedValue{}
}

// printed is what Sprintf and the like make. A number cannot carry
// anything, nor can what is put into quotes.
func (w *taintedWalk) printed(name string, c *ast.CallExpr, args []taintedValue) taintedValue {
	if !strings.HasSuffix(name, "f") {
		var out taintedValue
		for i, v := range args {
			if v.is == taintedIsStruct {
				v = taintedValue{} // a field may be a number
			}
			if i == 0 {
				out = v
			} else {
				out = taintedJoin(out, v)
			}
		}
		return out
	}
	if len(args) == 0 {
		return taintedValue{}
	}
	format := taintedText(c.Args[0])
	if format == "" || strings.Contains(format, "%[") || strings.Contains(format, "*") {
		return taintedValue{} // which goes where is not plain
	}
	arg := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		start := i
		for i++; i < len(format) && strings.IndexByte("+-# 0123456789.", format[i]) >= 0; i++ {
		}
		if i >= len(format) {
			break
		}
		if format[i] == '%' {
			continue
		}
		arg++
		if arg >= len(args) {
			break
		}
		v := args[arg]
		if !v.text() || format[i] != 's' && (format[i] != 'v' || v.is == taintedIsStruct) {
			continue
		}
		before := format[:start]
		v.shape = taintedShape{
			lead:   v.shape.lead && (before == "" || before == "http://" || before == "https://"),
			joined: v.shape.joined || len(format) > 2,
			sql:    v.shape.sql && before == "" || taintedIsStatement(before) || taintedIsStatement(format) && before != "",
		}
		v.rooted = before == "/"
		return v
	}
	return taintedValue{shape: taintedShape{sql: taintedIsStatement(format)}}
}

// settings is what is read from a file of settings: one called so, or written
// out with an ending such files have.
func (w *taintedWalk) settings(name string, data bool, c *ast.CallExpr, line int) taintedValue {
	if len(c.Args) == 0 {
		return taintedValue{}
	}
	at := ast.Unparen(c.Args[0])
	if join, ok := at.(*ast.CallExpr); ok && len(join.Args) > 0 {
		if _, how := w.g.called(w.fn, join); how == "Join" {
			at = ast.Unparen(join.Args[len(join.Args)-1])
		}
	}
	text, called := taintedText(at), goCodePath(at)
	if !slices.Contains([]string{".json", ".yaml", ".yml", ".toml"}, path.Ext(text)) &&
		!slices.ContainsFunc(goCodeWords(called[strings.LastIndexByte(called, '.')+1:]), func(word string) bool {
			return word == "config" || word == "settings" || word == "cfg" || word == "conf"
		}) {
		return taintedNothing
	}
	v := taintedValue{from: &taintedFrom{kind: taintedSettings, key: w.keyAt(0, "settings", c.Pos()), name: name, line: line}, is: taintedIsStream, name: name, exact: true}
	if data {
		v.is = taintedIsData
	}
	return v
}

// command looks at what is started. The arguments of a program are its own
// affair, unless it is a shell and reads one of them as a program.
func (w *taintedWalk) command(name string, c *ast.CallExpr, args []taintedValue, line int) {
	first := 0
	if strings.HasSuffix(name, "Context") {
		first = 1
	}
	if first >= len(args) {
		return
	}
	if args[first].from != nil {
		w.reaches("program", name, args[first], c, line)
		return
	}
	program := strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(taintedText(c.Args[first]), `\`, "/"))), ".exe")
	flags, rest := []string{"-c", "-lc", "-ec"}, false
	switch program {
	case "sh", "bash", "zsh", "dash", "ash", "ksh":
	case "cmd":
		flags, rest = []string{"/c", "/k"}, true
	case "powershell", "pwsh":
		flags, rest = []string{"-command", "-c"}, true
	default:
		return
	}
	for i := first + 1; i < len(args); i++ {
		if !slices.Contains(flags, strings.ToLower(taintedText(c.Args[i]))) {
			continue
		}
		for j := i + 1; j < len(args); j++ {
			w.reaches("shell", name, args[j], c, line)
			if !rest {
				break // the others are arguments of the script
			}
		}
		return
	}
}

// reaches notes a value at a place.
func (w *taintedWalk) reaches(place, call string, v taintedValue, c *ast.CallExpr, line int) {
	if !v.text() {
		return
	}
	if len(w.fact.reaches) >= taintedMany {
		w.fact.cut = true
		return
	}
	w.fact.reaches = append(w.fact.reaches, taintedReach{
		in: w.fn.name, from: *v.from, shape: v.shape, steps: v.steps, place: place, call: call, line: line, at: int(c.Pos()),
	})
}
