package checks

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/version"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "errors.unclosed", Rev: 1,
		On:    true,
		Trial: "five projects and a collection of some 280 modules, in Go: 23 found, all looked at, 22 right; no timer or ticker was among them, which count only in a module below Go 1.23",
		Langs: []string{"go"},
		// All but a timer is told by one file. Whether that matters the go.mod
		// says.
		Join: &rules.Join{
			Collect: unclosedCollect,
			Done:    unclosedDone,
			CouldHold: func(f arch.Finding, u rules.Unseen) bool {
				return unclosedIsTimer(f.Note) && path.Base(u.Path) == "go.mod" && codeIsUnder(path.Dir(f.Places[0].File), path.Dir(u.Path))
			},
		},
	})
}

const (
	unclosedFileNote   = "opened here and closed on no path out of the function"
	unclosedBodyNote   = "the body of the answer is closed on no path: its connection may not be used again"
	unclosedRowsNote   = "the rows are closed on no path: leaving the loop early keeps the connection"
	unclosedTickerNote = "stopped on no path: the module asks for a Go before 1.23, where it is never let go"
	unclosedTimerNote  = "stopped on no path: the module asks for a Go before 1.23, where it is kept until it runs out"
	unclosedLockNote   = "locked here and unlocked on no path out of the function"
)

func unclosedIsTimer(note string) bool {
	return note == unclosedTickerNote || note == unclosedTimerNote
}

func unclosedCollect(f *rules.File) any {
	c := codeFileOf(f)
	if !c.ok {
		return nil
	}
	if hits := hitsOf(c.free("errors.unclosed", unclosedFaults(c))); len(hits) > 0 {
		return hits
	}
	return nil
}

// unclosedDone leaves out the timers of modules whose Go collects them when
// nobody has them any more.
func unclosedDone(p *rules.Project, got []rules.Got) rules.Outcome {
	o := rules.Outcome{State: rules.StateDone}
	modules := map[string]unclosedModule{} // by folder
	unclear := map[string]bool{}
	for _, g := range got {
		var module unclosedModule
		hits := slices.DeleteFunc(slices.Clone(g.Fact.([]rules.Hit)), func(h rules.Hit) bool {
			if !unclosedIsTimer(h.Note) {
				return false
			}
			module = unclosedModuleOf(p, path.Dir(g.Path), modules)
			unclear[module.file] = unclear[module.file] || module.unclear
			return !module.old
		})
		findings := rules.FindingsOf("errors.unclosed", g.Path, hits)
		for i := range findings {
			if unclosedIsTimer(findings[i].Note) {
				findings[i].Places = append(findings[i].Places, arch.Place{File: module.file, Line: module.line})
			}
		}
		o.Findings = append(o.Findings, findings...)
	}
	for _, file := range slices.Sorted(maps.Keys(unclear)) {
		if unclear[file] {
			o.Unseen = append(o.Unseen, file)
		}
	}
	if len(o.Unseen) > 0 {
		o.Partial = "timers, where go.mod does not say which Go it asks for: " + strings.Join(o.Unseen[:min(len(o.Unseen), 5)], ", ")
	}
	return o
}

// unclosedModule is what a go.mod says of the version of Go.
type unclosedModule struct {
	file    string // "" when there is none
	line    int    // 0 when it says nothing, which means an old one
	old     bool   // before 1.23
	unclear bool
}

// unclosedModuleOf reads the nearest go.mod above a folder.
func unclosedModuleOf(p *rules.Project, dir string, had map[string]unclosedModule) unclosedModule {
	var below []string
	var m unclosedModule
	for {
		known, ok := had[dir]
		if ok {
			m = known
			break
		}
		below = append(below, dir)
		file := path.Join(dir, "go.mod")
		if src, ok := p.Read(file); ok {
			m = unclosedVersion(file, src)
			break
		}
		if up := path.Dir(dir); up != dir {
			dir = up
			continue
		}
		break
	}
	for _, d := range below {
		had[d] = m
	}
	return m
}

func unclosedVersion(file string, src []byte) unclosedModule {
	n := 0
	for line := range bytes.Lines(src) {
		n++
		text, _, _ := strings.Cut(string(line), "//")
		words := strings.Fields(text)
		if len(words) != 2 || words[0] != "go" {
			continue
		}
		v := version.Lang("go" + words[1])
		return unclosedModule{file: file, line: n, unclear: v == "", old: v != "" && version.Compare(v, "go1.23") < 0}
	}
	return unclosedModule{file: file, old: true}
}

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
	hit  fault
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
	unlocked map[string]bool            // by the same names
	lets     bool                       // it lets go of a lock in a way that cannot be read
	calls    []string                   // methods and functions of the file it may call
	opens    map[token.Pos]unclosedSite // calls that give something to close and an error
	loops    token.Pos                  // where a loop without an end starts
	leaves   token.Pos                  // the last return or break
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
		if name == "NewTicker" {
			s.hit.Note = unclosedTickerNote
		}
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
	if results == 2 && len(to) == 2 {
		opens := s
		if ok {
			opens.name = id.Name
		}
		u.opens[call.Pos()] = opens
	}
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
