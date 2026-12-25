package checks

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

// taintedDeep is how deep an expression is followed, and taintedMany how many
// ends of a file are kept. What goes beyond is said.
const (
	taintedDeep = 200
	taintedMany = 5000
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
	// taintedIsAnswer is what a function nobody knows made of it: no text to
	// follow, but whoever decides by it has looked at the value.
	taintedIsAnswer = "answer"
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
	asked  []*taintedFrom // what an answer is about
}

func (v taintedValue) text() bool { return v.from != nil && (v.is == "" || v.is == taintedIsStruct) }

type taintedWalk struct {
	g       *goCode
	fn      *goFunc
	types   *unclosedFunc
	fact    *taintedFact
	env     map[string]taintedValue
	checked map[string]bool // keys of values somebody decided by
	lits    int             // the closures one is in
	depth   int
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
					flags[name] = v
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
		w.params(fn.decl.Type, true)
		w.block(fn.decl.Body)
	}
	return fact
}

func newTaintedWalk(g *goCode, fn *goFunc, fact *taintedFact, flags map[string]taintedValue) *taintedWalk {
	w := &taintedWalk{g: g, fn: fn, fact: fact, env: map[string]taintedValue{}, checked: map[string]bool{}}
	w.types = &unclosedFunc{types: swallowedTypes(g, fn), foreign: unclosedForeign(g, fn)}
	for name, v := range flags {
		if !fn.locals[name] {
			w.env[name] = v
		}
	}
	return w
}

// params are what a function is given. A request is one that came in when
// there is somebody to answer beside it; else whoever calls must have got it.
func (w *taintedWalk) params(t *ast.FuncType, declared bool) {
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
			delete(w.env, id.Name)
			index := i - len(p.Names) + 1 + j
			from := &taintedFrom{kind: taintedRequest, key: id.Name, name: id.Name, line: w.g.line(id.Pos()), index: index}
			switch {
			case of == "net/http" && name == "Request" && answers:
				w.env[id.Name] = taintedValue{from: from, is: taintedIsRequest, name: id.Name}
			case of == "net/http" && name == "Request" && declared:
				from.kind = taintedParam
				w.env[id.Name] = taintedValue{from: from, is: taintedIsRequest, name: id.Name}
			case taintedIsRouter(of) && (name == "Context" || name == "Ctx"):
				w.env[id.Name] = taintedValue{from: from, is: taintedIsContext, name: id.Name}
			case command && taintedIsStrings(p.Type):
				from.kind = taintedArgs
				w.env[id.Name] = taintedValue{from: from, is: taintedIsList, name: id.Name}
			case declared && goCodePath(p.Type) == "string":
				from.kind = taintedParam
				w.env[id.Name] = taintedValue{from: from, shape: taintedShape{lead: true}}
			}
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
		w.list(b.List)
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
		if s.Init != nil {
			w.stmt(s.Init)
		}
		w.decides(w.eval(s.Cond))
		w.block(s.Body)
		if s.Else != nil {
			w.stmt(s.Else)
		}
	case *ast.ForStmt:
		if s.Init != nil {
			w.stmt(s.Init)
		}
		if s.Cond != nil {
			w.decides(w.eval(s.Cond))
		}
		w.block(s.Body)
		if s.Post != nil {
			w.stmt(s.Post)
		}
	case *ast.RangeStmt:
		w.ranges(s)
	case *ast.SwitchStmt:
		if s.Init != nil {
			w.stmt(s.Init)
		}
		if s.Tag != nil {
			w.decides(w.eval(s.Tag))
		}
		w.block(s.Body)
	case *ast.TypeSwitchStmt:
		if s.Init != nil {
			w.stmt(s.Init)
		}
		w.stmt(s.Assign)
		w.block(s.Body)
	case *ast.SelectStmt:
		w.block(s.Body)
	case *ast.CaseClause:
		for _, e := range s.List {
			w.decides(w.eval(e))
		}
		w.list(s.Body)
	case *ast.CommClause:
		if s.Comm != nil {
			w.stmt(s.Comm)
		}
		w.list(s.Body)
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
	switch {
	case len(from) == 0:
		for _, l := range to {
			w.put(l, taintedValue{}, line)
		}
	case len(to) == len(from):
		values := make([]taintedValue, len(from))
		for i, e := range from {
			values[i] = w.eval(e)
		}
		for i, l := range to {
			if tok == token.ADD_ASSIGN {
				values[i] = taintedJoin(w.eval(l), values[i])
			}
			w.put(l, values[i], line)
		}
	case len(from) == 1:
		v := w.eval(from[0])
		for i, l := range to {
			w.put(l, v.result(i), line)
		}
	default: // it does not compile
		for _, e := range from {
			w.eval(e)
		}
	}
}

// result is one of several a call gave.
func (v taintedValue) result(i int) taintedValue {
	switch {
	case i == 0 || v.is == taintedIsAnswer:
		return v
	case v.from != nil && v.from.kind == taintedCall:
		from := *v.from
		from.index = i
		from.key += "#" + strconv.Itoa(i)
		v.from = &from
		return v
	}
	return taintedValue{}
}

func (w *taintedWalk) put(to ast.Expr, v taintedValue, line int) {
	id, ok := ast.Unparen(to).(*ast.Ident)
	if !ok {
		if old := w.eval(to); old.text() {
			w.checked[old.from.key] = true // it is something else from here on
		}
		return
	}
	if v.from != nil && (len(v.steps) == 0 && v.from.line != line || len(v.steps) > 0 && v.steps[len(v.steps)-1] != line) {
		v.steps = append(slices.Clip(v.steps), line)
		if len(v.steps) > 2*taintedMost {
			v.steps = v.steps[1:]
		}
	}
	w.env[id.Name] = v
}

func (w *taintedWalk) ranges(s *ast.RangeStmt) {
	v := w.eval(s.X)
	if id, ok := s.Key.(*ast.Ident); ok {
		w.put(id, taintedValue{}, 0)
	}
	if id, ok := s.Value.(*ast.Ident); ok {
		switch v.is {
		case taintedIsList:
			v.is, v.shape = "", taintedShape{lead: true}
		case taintedIsStruct:
		default:
			v = taintedValue{}
		}
		w.put(id, v, w.g.line(s.Pos()))
	}
	w.block(s.Body)
}

func (w *taintedWalk) gives(s *ast.ReturnStmt) {
	for i, e := range s.Results {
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
// that is a check of what matters nobody can tell: it is believed.
func (w *taintedWalk) decides(v taintedValue) {
	for _, from := range v.asked {
		w.checked[from.key] = true
	}
	if v.from == nil {
		return
	}
	for _, given := range v.from.given {
		if !given.request {
			w.checked[given.from.key] = true
		}
	}
	switch v.is {
	case "", taintedIsStruct, taintedIsList, taintedIsData:
		w.checked[v.from.key] = true
	}
}

// unchecked reports a value nobody has decided by, nor by what it is in.
func (w *taintedWalk) unchecked(from *taintedFrom) bool {
	key := from.key
	for {
		if w.checked[key] {
			return false
		}
		i := strings.LastIndexByte(key, '.')
		if i < 0 {
			return true
		}
		key = key[:i]
	}
}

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
	v := w.value(e)
	if v.from != nil && v.is != taintedIsAnswer && !w.unchecked(v.from) {
		return taintedValue{shape: taintedShape{sql: v.shape.sql}}
	}
	return v
}

func (w *taintedWalk) value(e ast.Expr) taintedValue {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return w.eval(e.X)
	case *ast.BasicLit:
		return taintedLiteral(e)
	case *ast.Ident:
		return w.env[e.Name]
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
		v, by := w.eval(e.X), w.eval(e.Index)
		switch {
		case v.is == taintedIsForm:
			return w.read(v, v.name, e.Index, w.g.line(e.Pos()))
		case v.is == taintedIsList:
			v.is, v.shape = "", taintedShape{lead: true}
			return v
		case v.text():
			return v
		}
		return taintedAnswer(by) // what is kept under that name, or whether there is one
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
	case *ast.KeyValueExpr:
		w.eval(e.Value)
	case *ast.FuncLit:
		w.lits++
		w.params(e.Type, false)
		w.block(e.Body)
		w.lits--
	case *ast.CallExpr:
		return w.call(e)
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

func (w *taintedWalk) selected(e *ast.SelectorExpr) taintedValue {
	if of, name := w.g.member(w.fn, e); of != "" {
		if of == "os" && name == "Args" {
			line := w.g.line(e.Pos())
			return taintedValue{from: &taintedFrom{kind: taintedArgs, key: "os.Args", name: "os.Args", line: line}, is: taintedIsList}
		}
		return taintedValue{}
	}
	v := w.eval(e.X)
	name, line := e.Sel.Name, w.g.line(e.Pos())
	switch v.is {
	case taintedIsContext:
		if name == "Request" {
			v.is, v.name = taintedIsRequest, v.name+".Request"
			return v
		}
	case taintedIsRequest:
		is := map[string]string{"URL": taintedIsURL, "Form": taintedIsForm, "PostForm": taintedIsForm, "Header": taintedIsForm, "Body": taintedIsStream}[name]
		if is != "" {
			v.is, v.name = is, v.name+"."+name
			return v
		}
	case taintedIsURL:
		if name == "Path" || name == "RawPath" || name == "RawQuery" {
			return w.read(v, v.name+"."+name, nil, line)
		}
	case taintedIsStruct:
		if !w.mayBeText(goCodePath(e)) {
			return taintedValue{}
		}
		from := *v.from
		from.key += "." + name
		v.from = &from
		return v
	}
	return taintedValue{}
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

// read is text taken from a request. by is the name it is asked for by.
func (w *taintedWalk) read(v taintedValue, name string, by ast.Expr, line int) taintedValue {
	from := *v.from
	from.key, from.name, from.line, from.reads = name, name, line, from.kind == taintedParam
	from.key = strings.ReplaceAll(from.key, ".", "/") // it is one thing, not a field of the request
	if by != nil {
		from.key += "(" + goCodePath(by) + taintedText(by) + ")"
		from.key = strings.ReplaceAll(from.key, ".", "/")
	}
	return taintedValue{from: &from, shape: taintedShape{lead: true}}
}

func (w *taintedWalk) binary(e *ast.BinaryExpr) taintedValue {
	x, y := w.eval(e.X), w.eval(e.Y)
	switch e.Op {
	case token.ADD:
		return taintedJoin(x, y)
	case token.LAND, token.LOR:
		w.decides(x)
		w.decides(y)
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		for _, side := range []struct {
			v  taintedValue
			by ast.Expr
		}{{x, e.Y}, {y, e.X}} {
			// Whether there is one at all is no check of it; whether somebody
			// had something against it is.
			if swallowedIsNothing(side.by) && side.v.is != taintedIsAnswer &&
				(side.v.from == nil || side.v.from.kind != taintedCall || goCodePath(side.by) != "nil") {
				continue
			}
			w.decides(side.v)
		}
	}
	return taintedValue{}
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

// taintedAnswer is what somebody unknown says of values.
func taintedAnswer(about ...taintedValue) taintedValue {
	out := taintedValue{is: taintedIsAnswer}
	for _, v := range about {
		out.asked = append(out.asked, v.asked...)
		if v.from == nil {
			continue
		}
		for _, given := range v.from.given {
			if !given.request {
				out.asked = append(out.asked, &given.from)
			}
		}
		switch v.is {
		case "", taintedIsStruct, taintedIsList, taintedIsData:
			out.asked = append(out.asked, v.from)
		}
	}
	if len(out.asked) == 0 {
		return taintedValue{}
	}
	if len(out.asked) > 20 {
		out.asked = out.asked[len(out.asked)-20:]
	}
	return out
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
// arguments name it.
var taintedFiles = map[string][]int{
	"os.Open": {0}, "os.OpenFile": {0}, "os.Create": {0}, "os.ReadFile": {0}, "os.WriteFile": {0}, "os.ReadDir": {0},
	"os.Remove": {0}, "os.RemoveAll": {0}, "os.Rename": {0, 1}, "os.Mkdir": {0}, "os.MkdirAll": {0},
	"io/ioutil.ReadFile": {0}, "io/ioutil.WriteFile": {0}, "io/ioutil.ReadDir": {0}, "net/http.ServeFile": {2},
}

var taintedAddresses = map[string]int{
	"net/http.Get": 0, "net/http.Head": 0, "net/http.Post": 0, "net/http.PostForm": 0, "net/http.NewRequest": 1, "net/http.NewRequestWithContext": 2,
}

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
	id, plain := ast.Unparen(c.Fun).(*ast.Ident)
	if plain && !w.fn.locals[id.Name] {
		switch id.Name {
		case "string":
			if len(args) == 1 {
				return args[0]
			}
		case "len", "cap", "append", "copy", "panic", "print", "println", "delete", "make", "new", "close":
			return taintedValue{}
		}
		return w.own(id.Name, args, line)
	}
	if !method {
		return taintedAnswer(args...)
	}
	if v, ok := w.asked(on, fun.Sel.Name, c, args, line); ok {
		return v
	}
	if own, _ := w.types.typeOf(w.g, w.fn, goCodePath(fun.X)); own != "" {
		if on.is == taintedIsStruct {
			w.decides(on) // a method of its own may check it, or set it right
		}
		return w.own(own+"."+fun.Sel.Name, args, line)
	}
	if i, ok := taintedQueries[fun.Sel.Name]; ok && i < len(args) && (args[i].shape.sql || args[i].from != nil) {
		w.reaches("query", "db."+fun.Sel.Name, args[i], c, line)
		if args[i].shape.sql {
			return taintedValue{}
		}
	}
	return taintedAnswer(append([]taintedValue{on}, args...)...)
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
		if name == "FormValue" || name == "PostFormValue" || name == "PathValue" {
			return w.read(on, full, by, line), true
		}
	case taintedIsURL:
		if name == "Query" {
			on.is, on.name = taintedIsForm, full
			return on, true
		}
	case taintedIsForm:
		if name == "Get" {
			return w.read(on, full, by, line), true
		}
	case taintedIsContext:
		switch name {
		case "Param", "Params", "Query", "DefaultQuery", "QueryParam", "PostForm", "DefaultPostForm", "FormValue", "GetHeader":
			if by != nil {
				return w.read(on, full, by, line), true
			}
		case "Request":
			on.is, on.name = taintedIsRequest, full
			return on, true
		case "Bind", "BindJSON", "ShouldBind", "ShouldBindJSON", "ShouldBindQuery", "BodyParser":
			if by != nil {
				w.decodes(on, full, by, line)
			}
			return taintedValue{}, true
		}
	case taintedIsDecoder:
		if name == "Decode" && by != nil {
			w.decodes(on, on.name, by, line)
			return taintedValue{}, true
		}
	default:
		return taintedValue{}, false
	}
	return taintedValue{}, true
}

// decodes puts what came in into a variable.
func (w *taintedWalk) decodes(v taintedValue, name string, to ast.Expr, line int) {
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
	from.key, from.name, from.line, from.reads = id.Name, name, line, from.kind == taintedParam
	delete(w.checked, id.Name)
	w.env[id.Name] = taintedValue{from: &from, is: taintedIsStruct, shape: taintedShape{lead: true}}
}

// own is a call of a function of the package.
func (w *taintedWalk) own(name string, args []taintedValue, line int) taintedValue {
	from := taintedFrom{kind: taintedCall, key: "call " + name + " " + strconv.Itoa(line), name: name, line: line, callee: name}
	for i, v := range args {
		request := v.is == taintedIsRequest && v.from.kind == taintedRequest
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
		return taintedValue{}
	}
	if i, ok := taintedAddresses[full]; ok {
		w.reaches("address", short, arg(i), c, line)
		return taintedValue{}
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
		return taintedPrinted(name, c, args)
	case of == "fmt", of == "log", of == "log/slog", of == "context", full == "os.Stat", full == "os.Lstat", full == "os.IsNotExist":
		return taintedValue{} // it says something, and decides nothing
	case of == "os/exec" && (name == "Command" || name == "CommandContext"):
		w.command(short, c, args, line)
		return taintedValue{}
	case of == "flag":
		from := &taintedFrom{kind: taintedArgs, key: "flag " + strconv.Itoa(int(c.Pos())), name: short, line: line}
		switch name {
		case "Arg":
			return taintedValue{from: from, shape: taintedShape{lead: true}}
		case "Args":
			return taintedValue{from: from, is: taintedIsList, name: short}
		case "String":
			return taintedValue{from: from, is: taintedIsFlag, name: short}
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
			return taintedValue{}
		}
	case strings.HasPrefix(of, "github.com/go-chi/chi") && name == "URLParam" && len(c.Args) > 1:
		if v := arg(0); v.is == taintedIsRequest {
			return w.read(v, short, c.Args[1], line)
		}
	case of == "github.com/gorilla/mux" && name == "Vars":
		if v := arg(0); v.is == taintedIsRequest {
			v.is, v.name = taintedIsForm, short
			return v
		}
	}
	return taintedAnswer(args...)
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

// taintedPrinted is what Sprintf and the like make. A number cannot carry
// anything, nor can what is put into quotes.
func taintedPrinted(name string, c *ast.CallExpr, args []taintedValue) taintedValue {
	if !strings.HasSuffix(name, "f") {
		var out taintedValue
		for i, v := range args {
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
		return taintedValue{}
	}
	v := taintedValue{from: &taintedFrom{kind: taintedSettings, key: "settings " + strconv.Itoa(line), name: name, line: line}, is: taintedIsStream, name: name}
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
