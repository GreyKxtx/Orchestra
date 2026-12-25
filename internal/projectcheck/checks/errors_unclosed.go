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
		On:    true,
		Trial: "five projects and a collection of some 280 modules, in Go: 25 found, all looked at, 24 right",
		Langs: []string{"go"},
		File: func(f *rules.File) []rules.Hit {
			g, ok := goCodeOf(f)
			if !ok || f.Test {
				return nil
			}
			hits := unclosedHits(g)
			if len(hits) == 0 {
				return nil
			}
			// One place is one finding: an error thrown away is errors.swallowed's.
			taken := swallowedLines(g)
			return slices.DeleteFunc(hits, func(h rules.Hit) bool { return taken[h.Line] })
		},
	})
}

const (
	unclosedFileNote  = "opened here and closed on no path out of the function"
	unclosedBodyNote  = "the body of the answer is closed on no path: its connection is not used again"
	unclosedRowsNote  = "the rows are closed on no path: leaving the loop early keeps the connection"
	unclosedTimerNote = "stopped on no path: before Go 1.23 it is never let go"
	unclosedLockNote  = "locked here and unlocked on no path out of the function"
)

// unclosedUse is what a function does with a name. A name is one thing in all
// of the function, though it may be several: then what is done with one is
// believed of the others, and the check says less.
type unclosedUse struct {
	closed   bool // or somebody was told how to close it
	escaped  bool // somebody else has it, and may close it
	returned bool
	fired    bool            // a timer that was waited for
	next     bool            // gone through as the rows of a query are
	in       map[string]bool // the readers and writers made around it
}

// unclosedSite is a place something was opened.
type unclosedSite struct {
	hit  rules.Hit
	name string // "" when nobody keeps it
	rows bool
	tick bool
}

// unclosedFunc is all that is known of a function once it was gone through.
type unclosedFunc struct {
	uses     map[string]*unclosedUse
	requests map[string]bool // made by net/http in this function
	sites    []unclosedSite
	locks    []unclosedSite // name is the lock and how it is locked: "s.mu.RLock"
	locked   map[string]bool
	unlocked map[string]bool // by the same names
	lets     bool            // it lets go of a lock in a way that cannot be read
	calls    []string        // methods and functions of the file it may call
	loops    token.Pos       // where a loop without an end starts
	leaves   token.Pos       // the last return or break
}

func (u *unclosedFunc) of(name string) *unclosedUse {
	use := u.uses[name]
	if use == nil {
		use = &unclosedUse{in: map[string]bool{}}
		u.uses[name] = use
	}
	return use
}

// unclosedHits finds what a function opens and closes on no path. Whatever may
// have been closed by somebody else is passed over: what was given back, put
// away, or given to a function that is not known to leave it alone.
func unclosedHits(g *goCode) []rules.Hit {
	var hits []rules.Hit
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
				hits = append(hits, s.hit)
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
				hits = append(hits, s.hit)
			}
		}
	}
	return hits
}

func (u *unclosedFunc) leaks(fn *goFunc, s unclosedSite) bool {
	if s.name == "" {
		return true
	}
	use := u.of(s.name)
	if !fn.locals[s.name] || fn.returnsNamed(s.name) || use.closed || use.escaped || use.returned || s.rows && !use.next {
		return false
	}
	if s.tick && (use.fired || u.loops.IsValid() && u.leaves < u.loops) {
		return false // it ran out, or runs for as long as the program does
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
	u := &unclosedFunc{uses: map[string]*unclosedUse{}, requests: map[string]bool{}, locked: map[string]bool{}, unlocked: map[string]bool{}}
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
				u.opened(g, fn, n.Lhs[i:i+1], r)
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
					u.locks = append(u.locks, unclosedSite{name: name, hit: rules.Hit{
						Kind: "unclosed", Line: g.line(n.Pos()), Symbol: fn.name, Subject: name, Note: unclosedLockNote,
					}})
				}
			}
		case *ast.ForStmt:
			if n.Cond == nil {
				u.loops = max(u.loops, n.Pos())
			}
		case *ast.RangeStmt:
			if s, ok := n.X.(*ast.SelectorExpr); ok && s.Sel.Name == "C" {
				u.loops = max(u.loops, n.Pos())
			}
		case *ast.ReturnStmt, *ast.BranchStmt:
			if b, ok := n.(*ast.BranchStmt); !ok || b.Tok == token.GOTO || b.Tok == token.BREAK && b.Label != nil {
				u.leaves = max(u.leaves, n.Pos())
			}
		}
		return true
	})
	return u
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
	s := unclosedSite{hit: rules.Hit{Kind: "unclosed", Line: g.line(call.Pos()), Symbol: fn.name, Subject: of[strings.LastIndex(of, "/")+1:] + "." + name}}
	results := 2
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
	case of == "time" && (name == "NewTicker" || name == "NewTimer"):
		s.hit.Note, s.tick, results = unclosedTimerNote, true, 1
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
			if len(to) != 2 || len(call.Args) == 0 {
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
		if !s.tick {
			u.sites = append(u.sites, s)
		}
		return
	}
	id, ok := to[0].(*ast.Ident)
	if !ok || len(to) != results {
		return // put into a field: whoever has it closes it
	}
	if id.Name != "_" {
		s.name = id.Name
		s.hit.Subject += " " + id.Name
	} else if s.tick || s.rows {
		return
	}
	u.sites = append(u.sites, s)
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
		case "Close", "Stop":
			use.closed = true
			return
		case "Next":
			use.next = true
			return
		case "Body", "C":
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
		case *ast.UnaryExpr:
			if p.Op == token.ARROW {
				if i > 0 {
					_, alone := above[i-1].(*ast.ExprStmt)
					if alone && i > 1 {
						_, chosen := above[i-2].(*ast.CommClause)
						alone = !chosen
					}
					use.fired = use.fired || alone
				}
				return
			}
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
