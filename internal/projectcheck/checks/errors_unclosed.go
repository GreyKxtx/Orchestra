package checks

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "errors.unclosed", Rev: 1,
		On: true,
		// Whether a timer nobody stops matters the go.mod says, and nobody asks
		// it here: from Go 1.23 on it does not.
		Trial: "five projects and a collection of some 280 modules, in Go: 23 found, all looked at, 22 right; timers and tickers are not looked at",
		Langs: []string{"go"},
		File:  placeHits("errors.unclosed"),
	})
}

const (
	unclosedFileNote = "opened here and closed on no path out of the function"
	unclosedBodyNote = "the body of the answer is closed on no path: its connection may not be used again"
	unclosedRowsNote = "the rows are closed on no path: leaving the loop early keeps the connection"
	unclosedLockNote = "locked here and unlocked on no path out of the function"
)

// unclosedUse is what a function does with a name. A name is one thing in all
// of the function, though it may be several: then what is done with one is
// believed of the others, and the check says less.
type unclosedUse struct {
	closed   bool // or somebody was told how to close it
	escaped  bool // somebody else has it, and may close it
	returned bool
	next     bool            // gone through as the rows of a query are
	in       map[string]bool // the readers and writers made around it
}

// unclosedSite is a place something was opened.
type unclosedSite struct {
	hit  fault
	name string // "" when nobody keeps it
	rows bool
}

// unclosedFunc is all that is known of a function once it was gone through.
type unclosedFunc struct {
	uses     map[string]*unclosedUse
	requests map[string]bool // made by net/http in this function
	sites    []unclosedSite
	locks    []unclosedSite // name is the lock and how it is locked: "s.mu.RLock"
	locked   map[string]bool
	unlocked map[string]bool            // by the same names
	lets     bool                       // it lets go of a lock in a way that cannot be read
	calls    []string                   // methods and functions of the file it may call
	opens    map[token.Pos]unclosedSite // calls that give something to close and an error
	types    map[string]string          // see swallowedTypes; made when first asked
	foreign  map[string]string          // the packages of names of a type of another one
}

func (u *unclosedFunc) of(name string) *unclosedUse {
	use := u.uses[name]
	if use == nil {
		use = &unclosedUse{in: map[string]bool{}}
		u.uses[name] = use
	}
	return use
}

// unclosedFaults finds what a function opens and closes on no path. Whatever may
// have been closed by somebody else is passed over: what was given back, put
// away, or given to a function that is not known to leave it alone.
func unclosedFaults(c *codeFile) []fault {
	g := c.g
	if g == nil {
		return nil
	}
	var faults []fault
	fns := g.funcs()
	of := make([]*unclosedFunc, len(fns))
	releases := map[string]bool{} // functions of the file that unlock what they did not lock
	for i, fn := range fns {
		of[i] = unclosedLook(g, fn)
		for name := range of[i].unlocked {
			if fn.decl != nil && !of[i].locked[name] {
				releases[fn.decl.Name.Name] = true
			}
		}
	}
	for i, fn := range fns {
		u := of[i]
		program := g.file.Name.Name == "main" && fn.name == "main" // all is closed when it ends
		for _, s := range u.sites {
			g.f.Checkpoint()
			if !program && u.leaks(fn, s) {
				faults = append(faults, s.hit)
			}
		}
		if u.lets || unclosedIsLocker(fn) || slices.ContainsFunc(u.calls, func(name string) bool {
			return releases[name] || name != "Unlock" && name != "RUnlock" && unclosedSays(name, "unlock", "release")
		}) {
			continue
		}
		for _, s := range u.locks {
			base, _, _ := strings.Cut(s.name, ".")
			if !u.unlocked[s.name] && !u.of(base).returned {
				faults = append(faults, s.hit)
			}
		}
	}
	return faults
}

func (u *unclosedFunc) leaks(fn *goFunc, s unclosedSite) bool {
	if s.name == "" {
		return true
	}
	use := u.of(s.name)
	if !fn.locals[s.name] || fn.returnsNamed(s.name) || use.closed || use.escaped || use.returned || s.rows && !use.next {
		return false
	}
	for name := range use.in {
		if in := u.of(name); in.escaped || in.returned || !fn.locals[name] {
			return false
		}
	}
	return true
}

// unclosedIsLocker reports a function that locks for its caller.
func unclosedIsLocker(fn *goFunc) bool {
	if fn.decl == nil || unclosedSays(fn.decl.Name.Name, "lock", "rlock", "locked", "acquire", "begin", "enter", "hold", "start", "suspend", "freeze", "pause") {
		return true
	}
	if r := fn.decl.Type.Results; r != nil {
		for _, field := range r.List {
			if _, ok := field.Type.(*ast.FuncType); ok {
				return true
			}
		}
	}
	return fn.decl.Doc != nil && strings.Contains(strings.ToLower(fn.decl.Doc.Text()), "unlock")
}

func unclosedSays(name string, words ...string) bool {
	return slices.ContainsFunc(goCodeWords(name), func(w string) bool { return slices.Contains(words, w) })
}

func unclosedLook(g *goCode, fn *goFunc) *unclosedFunc {
	if u := g.opened[fn]; u != nil {
		return u
	}
	u := &unclosedFunc{uses: map[string]*unclosedUse{}, opens: map[token.Pos]unclosedSite{}, requests: map[string]bool{}, locked: map[string]bool{}, unlocked: map[string]bool{}}
	g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			u.use(g, fn, n, above)
		case *ast.SelectorExpr:
			if n.Sel.Name == "Unlock" || n.Sel.Name == "RUnlock" {
				lock := goCodePath(n.X)
				u.lets = u.lets || lock == ""
				u.unlocked[lock+"."+strings.Replace(n.Sel.Name, "Unl", "L", 1)] = true
			}
		case *ast.CallExpr:
			switch fun := n.Fun.(type) {
			case *ast.Ident:
				u.calls = append(u.calls, fun.Name)
			case *ast.SelectorExpr:
				u.calls = append(u.calls, fun.Sel.Name)
			}
		case *ast.AssignStmt:
			if len(n.Rhs) == 1 {
				u.opened(g, fn, n.Lhs, n.Rhs[0])
				break
			}
			for i, r := range n.Rhs {
				if len(n.Lhs) == len(n.Rhs) { // or it does not compile
					u.opened(g, fn, n.Lhs[i:i+1], r)
				}
			}
		case *ast.ExprStmt:
			u.opened(g, fn, nil, n.X)
			call, ok := n.X.(*ast.CallExpr)
			if !ok || len(call.Args) > 0 {
				break
			}
			if s, ok := call.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "Lock" || s.Sel.Name == "RLock") {
				if of, _ := g.called(fn, call); of != "" {
					break
				}
				if lock := goCodePath(s.X); lock != "" {
					name := lock + "." + s.Sel.Name
					u.locked[name] = true
					u.locks = append(u.locks, unclosedSite{name: name, hit: fault{rules.Hit{
						Kind: "unclosed", Line: g.line(n.Pos()), Symbol: fn.name, Subject: name, Note: unclosedLockNote,
					}, []int{int(n.Pos())}}})
				}
			}
		}
		return true
	})
	if g.opened == nil {
		g.opened = map[*goFunc]*unclosedFunc{}
	}
	g.opened[fn] = u
	return u
}

// gives reports a call that gives something to close and an error, which its
// name and what is done with it tell, and what to call it.
func (u *unclosedFunc) gives(call *ast.CallExpr) (subject string, ok bool) {
	s, ok := u.opens[call.Pos()]
	return s.hit.Subject, ok && (!s.rows || u.of(s.name).next)
}

// unclosedHTTP are the functions of net/http that answer.
var unclosedHTTP = []string{"Get", "Head", "Post", "PostForm"}

// opened notes what a call opens. to is what its results are put into, nil
// when they are not.
func (u *unclosedFunc) opened(g *goCode, fn *goFunc, to []ast.Expr, e ast.Expr) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return
	}
	of, name := g.called(fn, call)
	s := unclosedSite{hit: fault{
		rules.Hit{Kind: "unclosed", Line: g.line(call.Pos()), Symbol: fn.name, Subject: of[strings.LastIndex(of, "/")+1:] + "." + name}, []int{int(call.Pos())},
	}}
	switch {
	case of == "net/http" && (name == "NewRequest" || name == "NewRequestWithContext"):
		if len(to) == 2 {
			u.requests[goCodePath(to[0])] = true
		}
		return
	case of == "os" && slices.Contains([]string{"Open", "Create", "OpenFile", "CreateTemp"}, name):
		s.hit.Note = unclosedFileNote
	case of == "net/http" && slices.Contains(unclosedHTTP, name):
		s.hit.Note = unclosedBodyNote
	case of == "":
		fun, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		if of, name := g.member(fn, fun.X); of == "net/http" && name == "DefaultClient" && slices.Contains(unclosedHTTP, fun.Sel.Name) {
			s.hit.Note, s.hit.Subject = unclosedBodyNote, "http.DefaultClient."+fun.Sel.Name
			break
		}
		on := goCodePath(fun.X)
		if on == "" {
			return
		}
		s.hit.Subject = on + "." + fun.Sel.Name
		switch fun.Sel.Name {
		case "Do":
			if len(call.Args) != 1 || !u.requests[goCodePath(call.Args[0])] {
				return
			}
			s.hit.Note = unclosedBodyNote
		case "Query", "QueryContext":
			if len(to) != 2 || !u.asksDatabase(g, fn, fun, call) {
				return
			}
			s.hit.Note, s.rows = unclosedRowsNote, true
		default:
			return
		}
	default:
		return
	}
	if to == nil {
		u.sites = append(u.sites, s)
		return
	}
	id, ok := to[0].(*ast.Ident)
	if len(to) == 2 {
		opens := s
		if ok {
			opens.name = id.Name
		}
		u.opens[call.Pos()] = opens
	}
	if !ok || len(to) != 2 {
		return // put into a field: whoever has it closes it
	}
	if id.Name != "_" {
		s.name = id.Name
		s.hit.Subject += " " + id.Name
	} else if s.rows {
		return
	}
	u.sites = append(u.sites, s)
}

// asksDatabase reports a call of a method named Query that a database answers.
// The name alone does not tell. What does is, the first there is of it: the
// declaration of the method, if it is in this file; a statement written out in
// the call; the type of what is asked, if it is another package's; that the
// file has to do with database/sql.
func (u *unclosedFunc) asksDatabase(g *goCode, fn *goFunc, fun *ast.SelectorExpr, call *ast.CallExpr) bool {
	if u.types == nil {
		u.types, u.foreign = swallowedTypes(g, fn), unclosedForeign(g, fn)
	}
	own, of := u.typeOf(g, fn, goCodePath(fun.X))
	if d := g.method(own + "." + fun.Sel.Name); d != nil {
		return unclosedGivesRows(d)
	}
	if slices.ContainsFunc(call.Args, unclosedIsSQL) {
		return true
	}
	if of != "" {
		return of == unclosedSQL
	}
	for _, of := range g.packages {
		if of == unclosedSQL {
			return len(call.Args) > 0
		}
	}
	return false
}

// typeOf is the type of a name and the fields after it, as far as the file
// writes them out: own is one of this package, or of is the package it is of.
func (u *unclosedFunc) typeOf(g *goCode, fn *goFunc, name string) (own, of string) {
	parts := strings.Split(name, ".")
	own, of = u.types[parts[0]], u.foreign[parts[0]]
	for _, part := range parts[1:] {
		if own == "" {
			return "", "" // what is in another package is not here
		}
		t := g.fieldOf(own, part)
		if t == nil {
			return "", ""
		}
		if p, ok := t.(*ast.StarExpr); ok {
			t = p.X
		}
		own = goCodeTypeName(t)
		of, _ = g.member(&goFunc{}, t)
	}
	return own, of
}

const unclosedSQL = "database/sql"

// unclosedForeign are the packages the types of a function's names are of, as
// far as it writes them out.
func unclosedForeign(g *goCode, fn *goFunc) map[string]string {
	out := map[string]string{}
	say := func(names []*ast.Ident, t ast.Expr) {
		if p, ok := t.(*ast.StarExpr); ok {
			t = p.X
		}
		if of, _ := g.member(fn, t); of != "" {
			for _, name := range names {
				out[name.Name] = of
			}
		}
	}
	g.f.Inspect(fn.node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			say(n.Names, n.Type)
		case *ast.ValueSpec:
			say(n.Names, n.Type)
		}
		return true
	})
	return out
}

// unclosedGivesRows reports a function that gives rows, of whatever package,
// and an error.
func unclosedGivesRows(t *ast.FuncType) bool {
	var gives []ast.Expr
	if t.Results != nil {
		for _, field := range t.Results.List {
			for range max(1, len(field.Names)) {
				gives = append(gives, field.Type)
			}
		}
	}
	if len(gives) != 2 || goCodePath(gives[1]) != "error" {
		return false
	}
	rows := gives[0]
	if p, ok := rows.(*ast.StarExpr); ok {
		rows = p.X
	}
	return strings.HasSuffix(goCodePath(rows), "Rows")
}

// unclosedIsSQL reports a query in SQL, or the beginning of one.
func unclosedIsSQL(e ast.Expr) bool {
	for range 100 {
		b, ok := e.(*ast.BinaryExpr)
		if !ok {
			break
		}
		e = b.X
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	words := strings.Fields(strings.ToLower(strings.Trim(lit.Value, "`\"")))
	return len(words) > 1 && (words[0] == "select" || words[0] == "with" && slices.Contains(words, "select"))
}

// use notes what is done with a name.
func (u *unclosedFunc) use(g *goCode, fn *goFunc, id *ast.Ident, above []ast.Node) {
	if len(above) == 0 || !fn.locals[id.Name] {
		return
	}
	at := len(above) - 1
	switch p := above[at].(type) {
	case *ast.KeyValueExpr:
		if p.Key == id {
			return // a field of the same name
		}
	case *ast.SelectorExpr:
		if p.Sel == id {
			return
		}
		use := u.of(id.Name)
		switch p.Sel.Name {
		case "Close":
			use.closed = true
			return
		case "Next":
			use.next = true
			return
		case "Body":
			if at > 0 {
				if up, ok := above[at-1].(*ast.SelectorExpr); ok && up.Sel.Name == "Close" {
					use.closed = true
					return
				}
			}
			at--
		default:
			return // asked for something, or told to do it
		}
	case *ast.Field, *ast.ValueSpec, *ast.FuncDecl:
		if v, ok := p.(*ast.ValueSpec); !ok || slices.Contains(v.Names, id) {
			return
		}
	}
	u.goes(g, fn, id, id.Name, above[:at+1])
}

// goes tells where a value goes from the place it stands at, or a reader made
// around it.
func (u *unclosedFunc) goes(g *goCode, fn *goFunc, at ast.Node, name string, above []ast.Node) {
	use := u.of(name)
	wrapped := false
	for i := len(above) - 1; i >= 0; i-- {
		switch p := above[i].(type) {
		case *ast.ParenExpr:
			continue
		case *ast.CallExpr:
			if p.Fun.Pos() <= at.Pos() && at.End() <= p.Fun.End() {
				return
			}
			borrows, around := unclosedBorrows(g.called(fn, p))
			switch {
			case borrows:
				return
			case around:
				wrapped = true
				continue
			}
		case *ast.SelectorExpr, *ast.BinaryExpr, *ast.ExprStmt, *ast.CommClause, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.CaseClause:
			return
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l.Pos() <= at.Pos() && at.End() <= l.End() {
					return
				}
			}
			if wrapped {
				for j, r := range p.Rhs {
					if j < len(p.Lhs) && r.Pos() <= at.Pos() && at.End() <= r.End() {
						if id, ok := p.Lhs[j].(*ast.Ident); ok {
							use.in[id.Name] = true
							return
						}
					}
				}
			}
		case *ast.ReturnStmt:
			use.returned = true
			return
		}
		break
	}
	use.escaped = true
}

// unclosedBorrows tells what a function of the standard library does with a
// file it is given: borrows says it is done with it when it returns, around
// that what it returns goes on with it. Neither closes it.
func unclosedBorrows(of, name string) (borrows, around bool) {
	switch of {
	case "io":
		switch name {
		case "LimitReader", "TeeReader", "MultiReader", "MultiWriter", "NewSectionReader":
			return false, true
		case "NopCloser":
			return false, false
		}
		return true, false
	case "io/ioutil":
		return name == "ReadAll", false
	case "fmt":
		return strings.HasPrefix(name, "Fprint") || strings.HasPrefix(name, "Fscan"), false
	case "encoding/binary":
		return name == "Read" || name == "Write", false
	case "bufio", "encoding/json", "encoding/csv", "encoding/xml", "encoding/gob", "encoding/hex", "encoding/base64",
		"compress/gzip", "compress/zlib", "compress/flate", "compress/bzip2", "archive/tar", "archive/zip":
		return false, strings.HasPrefix(name, "New")
	}
	return false, false
}
