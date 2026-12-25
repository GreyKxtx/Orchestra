package dbschema

import (
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A new text of CREATE TABLE reaches a database that is there only if the
// program takes it that way. That is not a thing to guess, so the program is
// followed: from the function that asks for the version, with a version an older
// database may have, through its conditions and its own functions. What is not
// understood on the way makes the step uncertain, and an uncertain step is none.

// program is the functions of a package, to be followed.
type program struct {
	e      *editor
	src    map[string]string // the files
	funcs  map[string][]*goFunc
	all    []*goFunc
	values map[string]ast.Expr // the constants and variables of the package, by name
	asks   []*goFunc           // those that read the version
	cache  map[[2]int]*trace
	always map[Place]bool // see alwaysListed
}

type goFunc struct {
	file string
	decl *ast.FuncDecl
}

// trace is what was seen to run, in order.
type trace struct {
	ran   []ran
	lists []listRun
	bad   *Place // something that may change what runs is not understood
}

// ran is one statement. sure says that it runs whatever else is the case, and
// guarded that the program asks something first, as whether a field is there.
type ran struct {
	goStatement
	at            Place
	in            *goFunc
	known         bool // its text is
	sets          bool // it writes the version
	sure, guarded bool
}

// listRun is a list of new fields that is gone through. safe says that a field
// that is there already does no harm.
type listRun struct {
	end                 Place
	sure, guarded, safe bool
}

var (
	readsVersion = regexp.MustCompile(`(?i)^\s*PRAGMA\s+(?:main\.)?user_version\s*;?\s*$`)
	setsVersion  = regexp.MustCompile(`(?i)^\s*PRAGMA\s+(?:main\.)?user_version\s*=`)
	runsSQL      = regexp.MustCompile(`^(?:Must)?Exec(?:ute)?(?:Context|x|Script|Batch|Transient)?$`)
	isErr        = regexp.MustCompile(`^(?:e|err|[a-zA-Z0-9]*Err|err[A-Z0-9][a-zA-Z0-9]*)$`)
)

// maxFollowed is how many statements of Go are followed for one version.
const maxFollowed = 20000

// noVersion is for a program that is followed without one.
const noVersion = -1

// program reads the files of the package of the database.
func (e *editor) program() (*program, *Refusal) {
	g := e.goes
	if g.program != nil {
		return g.program, nil
	}
	p := &program{e: e, src: map[string]string{}, funcs: map[string][]*goFunc{}, values: map[string]ast.Expr{}, cache: map[[2]int]*trace{}, always: map[Place]bool{}}
	twice := map[string]bool{}
	for _, file := range e.packageFiles() {
		src, code := e.contentOf(file)
		if code != "" {
			return nil, refuse(code, &Place{File: file, Line: 1})
		}
		f, err := parser.ParseFile(gotoken.NewFileSet(), file, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, noWay(&Place{File: file, Line: 1})
		}
		p.src[file] = src
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body == nil {
					continue
				}
				fn := &goFunc{file, d}
				p.funcs[d.Name.Name] = append(p.funcs[d.Name.Name], fn)
				p.all = append(p.all, fn)
				reads := false
				ast.Inspect(d.Body, func(n ast.Node) bool {
					reads = reads || isLiteral(n, readsVersion)
					for _, name := range changedBy(n) { // a variable of the package may be another one then
						twice[name] = true
					}
					return true
				})
				if reads {
					p.asks = append(p.asks, fn)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					v, ok := s.(*ast.ValueSpec)
					for i := 0; ok && i < len(v.Names); i++ {
						name := v.Names[i].Name
						if _, known := p.values[name]; known {
							twice[name] = true // by the system it is built for
						}
						p.values[name] = nil
						if i < len(v.Values) {
							p.values[name] = placed{v.Values[i], file}
						}
					}
				}
			}
		}
	}
	for name := range twice {
		delete(p.values, name)
	}
	g.program = p
	return p, nil
}

// placed is an expression of a known file.
type placed struct {
	ast.Expr
	file string
}

// changedBy is the variables a node gives another value, or may let others give one.
func changedBy(n ast.Node) (names []string) {
	add := func(x ast.Expr) {
		if id, ok := ast.Unparen(x).(*ast.Ident); ok {
			names = append(names, id.Name)
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, l := range n.Lhs {
			if n.Tok != gotoken.DEFINE {
				add(l)
			}
		}
	case *ast.IncDecStmt:
		add(n.X)
	case *ast.UnaryExpr:
		if n.Op == gotoken.AND {
			add(n.X)
		}
	}
	return names
}

func isLiteral(n ast.Node, is *regexp.Regexp) bool {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != gotoken.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && is.MatchString(s)
}

// value is what is known of an expression.
type goValue struct {
	kind  goKind
	text  string // of a text; whole says that no part of it is missing
	whole bool
	n     int
	is    bool
	list  *ast.CompositeLit
	file  string
}

type goKind int

const (
	isUnknown goKind = iota
	isTextOf
	isNumberOf
	isVersion
	isTruth
	isList
)

// flow is how a list of statements ends.
type flow struct {
	leaves, mayLeave bool // the function
	breaks, mayBreak bool // the loop, or the round of it
}

func (f flow) ends() bool { return f.leaves || f.breaks }

// may turns what happens into what may happen.
func (f flow) may() flow {
	return flow{mayLeave: f.leaves || f.mayLeave, mayBreak: f.breaks || f.mayBreak}
}

func (f flow) with(o flow) flow {
	return flow{f.leaves || o.leaves, f.mayLeave || o.mayLeave, f.breaks || o.breaks, f.mayBreak || o.mayBreak}
}

// frame is a function while it is followed.
type frame struct {
	fn            *goFunc
	names         *goScope
	sure, guarded bool
}

// scope is the names of a block, and of those around it.
type goScope struct {
	own map[string]goValue
	up  *goScope
}

func (s *goScope) in() *goScope { return &goScope{map[string]goValue{}, s} }

func (s *goScope) of(name string) *goScope {
	for ; s != nil; s = s.up {
		if _, ok := s.own[name]; ok {
			return s
		}
	}
	return nil
}

func (s *goScope) set(name string, v goValue) {
	if at := s.of(name); at != nil {
		at.own[name] = v
	}
}

// forget is for what runs several times, or at another time: what a name has
// when it begins is not known.
func (s *goScope) forget(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		for _, name := range changedBy(n) {
			s.set(name, goValue{})
		}
		return true
	})
}

type walker struct {
	p       *program
	version int // that the database has
	number  int // that the program knows
	out     *trace
	stack   []*goFunc
	steps   int
	alone   bool // the functions it calls are left out
}

// follow runs a function in mind with a database of a version, when the program
// has the number it is given.
func (p *program) follow(fn *goFunc, version, number int) *trace {
	key := [2]int{version, number}
	if len(p.asks) == 1 && fn == p.asks[0] {
		if known := p.cache[key]; known != nil {
			return known
		}
	}
	w := &walker{p: p, version: version, number: number, out: &trace{}}
	w.call(fn, nil, true, false)
	if len(p.asks) == 1 && fn == p.asks[0] {
		p.cache[key] = w.out
	}
	return w.out
}

func (w *walker) placeOf(f *frame, n ast.Node) Place { return placeIn(w.p.src, f.fn.file, n) }

func placeIn(src map[string]string, file string, n ast.Node) Place {
	from, to := int(n.Pos())-1, min(int(n.End())-1, len(src[file]))
	return Place{File: file, Line: 1 + strings.Count(src[file][:from], "\n"), Start: from, End: to}
}

func (w *walker) lost(f *frame, n ast.Node) {
	if w.out.bad == nil {
		at := w.placeOf(f, n)
		w.out.bad = &at
	}
}

func (w *walker) call(fn *goFunc, args []goValue, sure, guarded bool) {
	if w.alone && len(w.stack) > 0 {
		return
	}
	if slices.Contains(w.stack, fn) || len(w.stack) > 8 {
		return
	}
	w.stack = append(w.stack, fn)
	names, i := (*goScope)(nil).in(), 0
	for _, list := range []*ast.FieldList{fn.decl.Recv, fn.decl.Type.Params, fn.decl.Type.Results} {
		for k := 0; list != nil && k < len(list.List); k++ {
			for _, n := range list.List[k].Names {
				names.own[n.Name] = goValue{}
				if list == fn.decl.Type.Params && i < len(args) {
					names.own[n.Name] = args[i]
				}
				if list == fn.decl.Type.Params {
					i++
				}
			}
		}
	}
	f := &frame{fn: fn, names: names, sure: sure, guarded: guarded}
	w.block(fn.decl.Body.List, f)
	w.stack = w.stack[:len(w.stack)-1]
}

// unsure follows what may run, or run several times.
func (w *walker) unsure(list []ast.Stmt, f *frame, guarded bool) flow {
	in := *f
	in.sure, in.guarded = false, f.guarded || guarded
	return w.block(list, &in)
}

func (w *walker) block(list []ast.Stmt, f *frame) (out flow) {
	before := *f
	defer func() { *f = before }()
	f.names = f.names.in()
	for _, s := range list {
		if w.steps++; w.steps > maxFollowed || w.steps%1000 == 0 && w.p.e.p.stopped() {
			w.lost(f, s)
			return flow{leaves: true}
		}
		got := w.stmt(s, f)
		out = out.with(got)
		if got.ends() {
			return out
		}
		if got.mayLeave || got.mayBreak {
			f.sure, f.guarded = false, true
		}
	}
	return out
}

func (w *walker) stmt(s ast.Stmt, f *frame) flow {
	switch s := s.(type) {
	case nil, *ast.EmptyStmt:
	case *ast.ExprStmt:
		w.expr(s.X, f)
		if c, ok := s.X.(*ast.CallExpr); ok {
			switch name := givenName(c.Fun); {
			case name == "panic", name == "Exit", name == "Goexit", strings.HasPrefix(name, "Fatal"), strings.HasPrefix(name, "Panic"):
				return flow{leaves: true}
			}
		}
	case *ast.AssignStmt:
		w.assign(s, f)
	case *ast.DeclStmt:
		if d, ok := s.Decl.(*ast.GenDecl); ok {
			for _, spec := range d.Specs {
				v, ok := spec.(*ast.ValueSpec)
				for i := 0; ok && i < len(v.Names); i++ {
					is := goValue{}
					if i < len(v.Values) {
						w.expr(v.Values[i], f)
						is = w.value(v.Values[i], f)
					}
					f.names.own[v.Names[i].Name] = is
				}
			}
		}
	case *ast.IncDecStmt:
		f.names.forget(s)
	case *ast.ReturnStmt:
		for _, r := range s.Results {
			w.expr(r, f)
		}
		return flow{leaves: true}
	case *ast.BlockStmt:
		return w.block(s.List, f)
	case *ast.LabeledStmt:
		w.lost(f, s)
		return w.stmt(s.Stmt, f)
	case *ast.BranchStmt:
		if s.Label != nil || s.Tok == gotoken.GOTO || s.Tok == gotoken.FALLTHROUGH {
			w.lost(f, s)
		}
		return flow{breaks: true}
	case *ast.IfStmt:
		in := *f
		in.names = f.names.in()
		return w.when(s, &in)
	case *ast.SwitchStmt:
		in := *f
		in.names = f.names.in()
		return w.choose(s, &in)
	case *ast.ForStmt:
		in := *f
		in.names = f.names.in()
		f = &in
		w.stmt(s.Init, f)
		f.names.forget(s)
		w.expr(s.Cond, f)
		out := w.unsure(s.Body.List, f, false)
		return flow{mayLeave: out.leaves || out.mayLeave}
	case *ast.RangeStmt:
		in := *f
		in.names = f.names.in()
		return w.each(s, &in)
	case *ast.DeferStmt:
		w.expr(s.Call, &frame{fn: f.fn, names: f.names, guarded: f.guarded})
	case *ast.GoStmt:
		w.expr(s.Call, &frame{fn: f.fn, names: f.names, guarded: f.guarded})
	case *ast.TypeSwitchStmt:
		return w.unsure(s.Body.List, f, true).may()
	case *ast.SelectStmt:
		return w.unsure(s.Body.List, f, true).may()
	case *ast.CaseClause:
		return w.unsure(s.Body, f, true).may()
	case *ast.CommClause:
		return w.unsure(s.Body, f, true).may()
	case *ast.SendStmt:
		w.expr(s.Value, f)
	}
	return flow{}
}

func (w *walker) assign(s *ast.AssignStmt, f *frame) {
	for _, r := range s.Rhs {
		w.expr(r, f)
	}
	for i, l := range s.Lhs {
		id, ok := ast.Unparen(l).(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		var v goValue
		if len(s.Rhs) == len(s.Lhs) {
			v = w.value(s.Rhs[i], f)
		}
		if s.Tok == gotoken.DEFINE {
			f.names.own[id.Name] = v
			continue
		}
		if s.Tok == gotoken.ADD_ASSIGN {
			v = concat(w.value(id, f), v)
		} else if s.Tok != gotoken.ASSIGN {
			v = goValue{}
		}
		if !f.sure {
			v = goValue{} // it has this one or the one from before
		}
		f.names.set(id.Name, v)
	}
}

func concat(a, b goValue) goValue {
	if len(a.text)+len(b.text) > maxFile {
		return goValue{}
	}
	if a.kind != isTextOf || b.kind != isTextOf {
		return goValue{kind: isTextOf, text: a.text + string(hole) + b.text}
	}
	return goValue{kind: isTextOf, text: a.text + b.text, whole: a.whole && b.whole}
}

func (w *walker) when(s *ast.IfStmt, f *frame) flow {
	w.stmt(s.Init, f)
	w.expr(s.Cond, f)
	is := w.value(s.Cond, f)
	var other []ast.Stmt
	if s.Else != nil {
		other = []ast.Stmt{s.Else}
	}
	if is.kind == isTruth {
		if is.is {
			return w.block(s.Body.List, f)
		}
		return w.block(other, f)
	}
	then, no := w.unsure(s.Body.List, f, true), w.unsure(other, f, true)
	if then.leaves && no.leaves {
		return flow{leaves: true}
	}
	return then.may().with(no.may())
}

func (w *walker) choose(s *ast.SwitchStmt, f *frame) flow {
	w.stmt(s.Init, f)
	tag := goValue{kind: isTruth, is: true}
	if s.Tag != nil {
		w.expr(s.Tag, f)
		tag = w.value(s.Tag, f)
	}
	known := true
	var chosen, otherwise *ast.CaseClause
	for _, c := range s.Body.List {
		c, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		if c.List == nil {
			otherwise = c
		}
		for _, e := range c.List {
			if chosen != nil || !known {
				break
			}
			v := w.value(e, f)
			is, ok := w.compare(gotoken.EQL, tag, v)
			if tag.kind == isTruth && v.kind == isTruth {
				is, ok = tag.is == v.is, true
			}
			if known = ok; ok && is {
				chosen = c
			}
		}
	}
	if chosen == nil {
		chosen = otherwise
	}
	if known {
		if chosen == nil {
			return flow{}
		}
		out := w.block(chosen.Body, f)
		return flow{leaves: out.leaves && !out.mayBreak, mayLeave: out.mayLeave || out.leaves && out.mayBreak}
	}
	var out flow
	for _, c := range s.Body.List {
		got := w.stmt(c, f)
		out.mayLeave = out.mayLeave || got.mayLeave
	}
	return out
}

// each follows a loop. One over a list of new fields is known by its end.
func (w *walker) each(s *ast.RangeStmt, f *frame) flow {
	w.expr(s.X, f)
	over := w.value(s.X, f)
	before := len(w.out.ran)
	for _, v := range []ast.Expr{s.Key, s.Value} {
		if id, ok := v.(*ast.Ident); ok {
			f.names.own[id.Name] = goValue{}
		}
	}
	f.names.forget(s.Body)
	out := w.unsure(s.Body.List, f, false)
	if over.kind == isList {
		end := Place{File: over.file, Start: int(over.list.Rbrace) - 1}
		for at := range w.p.e.goes.pkg.schema.listed {
			if at.File != end.File || at.Start != end.Start {
				continue
			}
			safe := minds(s.Body) || !slices.ContainsFunc(w.out.ran[before:], func(r ran) bool { return !r.guarded })
			w.out.lists = append(w.out.lists, listRun{at, f.sure, f.guarded, safe})
			// That is the ALTER TABLE of it; anything else it runs stays.
			if i := slices.IndexFunc(w.out.ran[before:], func(r ran) bool { return !r.known }); i >= 0 {
				w.out.ran = slices.Delete(w.out.ran, before+i, before+i+1)
			}
		}
	}
	return flow{mayLeave: out.leaves || out.mayLeave}
}

// minds reports whether what a loop runs may fail and the program goes on: its
// error is not taken, or more is asked of it than whether there is one.
func minds(body *ast.BlockStmt) bool {
	goesOn := true
	inspectWith(body, func(n ast.Node, stack []ast.Node) {
		c, ok := n.(*ast.CallExpr)
		if !ok || !runsSQL.MatchString(givenName(c.Fun)) {
			return
		}
		fine := false
		for i := len(stack) - 1; i >= 0; i-- {
			switch s := stack[i].(type) {
			case *ast.ExprStmt:
				fine = s.X == ast.Expr(c)
			case *ast.AssignStmt:
				fine = !slices.ContainsFunc(s.Lhs, func(l ast.Expr) bool { return givenName(l) != "_" })
				if i > 0 && !fine {
					if of, ok := stack[i-1].(*ast.IfStmt); ok && of.Init == ast.Stmt(s) {
						b, ok := ast.Unparen(of.Cond).(*ast.BinaryExpr)
						fine = ok && b.Op == gotoken.LAND && of.Else == nil
					}
				}
			default:
				continue
			}
			break
		}
		goesOn = goesOn && fine
	})
	return goesOn
}

func inspectWith(root ast.Node, see func(n ast.Node, stack []ast.Node)) {
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		see(n, stack)
		stack = append(stack, n)
		return true
	})
}

// expr follows the calls of an expression, the inner ones first.
func (w *walker) expr(x ast.Expr, f *frame) {
	if x == nil {
		return
	}
	var visit func(n ast.Node)
	visit = func(n ast.Node) {
		ast.Inspect(n, func(in ast.Node) bool {
			switch in := in.(type) {
			case *ast.UnaryExpr:
				for _, name := range changedBy(in) {
					f.names.set(name, goValue{})
				}
			case *ast.FuncLit:
				f.names.forget(in.Body)
				w.unsure(in.Body.List, f, false)
				return false
			case *ast.CallExpr:
				visit(in.Fun)
				for _, a := range in.Args {
					visit(a)
				}
				w.called(in, f)
				return false
			}
			return true
		})
	}
	visit(x)
}

func (w *walker) called(c *ast.CallExpr, f *frame) {
	name := givenName(c.Fun)
	args := make([]goValue, len(c.Args))
	for i, a := range c.Args {
		args[i] = w.value(a, f)
	}
	// QueryRow("PRAGMA user_version").Scan(&v), Get(&v, "PRAGMA user_version")
	reads := false
	ast.Inspect(c, func(n ast.Node) bool {
		reads = reads || isLiteral(n, readsVersion)
		return !reads
	})
	if reads {
		for _, a := range c.Args {
			if u, ok := a.(*ast.UnaryExpr); ok && u.Op == gotoken.AND && w.version != noVersion {
				if id, ok := u.X.(*ast.Ident); ok && f.sure {
					f.names.set(id.Name, goValue{kind: isVersion, n: w.version})
				}
			}
		}
		return
	}
	if !runsSQL.MatchString(name) {
		if own := w.p.funcs[name]; len(own) > 0 {
			for _, fn := range own {
				if len(own) > 1 {
					args = nil
				}
				w.call(fn, args, f.sure && len(own) == 1, f.guarded)
			}
			return
		}
		if s, ok := c.Fun.(*ast.SelectorExpr); ok && harmlessPackages[givenName(s.X)] {
			return
		}
		// What another package does with the database is not known.
		other := makesSchema.MatchString(name)
		for i, a := range args {
			other = other || a.kind == isUnknown && isDatabase.MatchString(givenName(c.Args[i]))
			if a.kind == isTextOf && a.whole && (changesTables(a.text) || setsVersion.MatchString(a.text)) {
				w.ran(a, c, f)
				return
			}
		}
		if other {
			w.ran(goValue{}, c, f)
		}
		return
	}
	for i, a := range args {
		if i < len(args)-1 && a.kind == isUnknown && isContext(c.Args[i]) {
			continue
		}
		w.ran(a, c, f)
		return
	}
}

var (
	harmlessPackages = map[string]bool{"fmt": true, "errors": true, "log": true, "slog": true, "strings": true, "strconv": true}
	makesSchema      = regexp.MustCompile(`(?i)migrat|schema|upgrade`)
	isDatabase       = regexp.MustCompile(`(?i)^(?:db|tx|conn|database)$|[a-z](?:DB|Tx|Conn)$`)
)

func isContext(x ast.Expr) bool {
	if c, ok := x.(*ast.CallExpr); ok {
		s, ok := c.Fun.(*ast.SelectorExpr)
		return ok && (givenName(s.X) == "context" || s.Sel.Name == "Context")
	}
	return strings.Contains(strings.ToLower(givenName(x)), "ctx") || isDatabase.MatchString(givenName(x))
}

func changesTables(sql string) bool {
	toks, _ := lex(sql)
	makes, changes := aboutTables(toks)
	return makes || changes
}

// ran puts down the statements of a text that is run.
func (w *walker) ran(v goValue, c ast.Node, f *frame) {
	one := ran{at: w.placeOf(f, c), in: f.fn, sure: f.sure, guarded: f.guarded}
	if v.kind != isTextOf || !v.whole && !setsVersion.MatchString(v.text) {
		w.out.ran = append(w.out.ran, one)
		return
	}
	e := w.p.e
	if w.steps += len(v.text) / 100; e.p.stopped() {
		w.lost(f, c)
		return
	}
	toks, _ := lexFor(e.dialect, v.text)
	for _, stmt := range split(toks) {
		s := one
		if s.toks = code(e.dialect, stmt); len(s.toks) == 0 {
			continue
		}
		s.known = true
		s.name(e.dialect)
		s.sets = setsVersion.MatchString(v.text[s.toks[0].start:s.toks[len(s.toks)-1].end])
		w.out.ran = append(w.out.ran, s)
	}
}

func (w *walker) value(x ast.Expr, f *frame) goValue {
	switch x := x.(type) {
	case placed:
		return w.value(x.Expr, &frame{fn: &goFunc{file: x.file}, names: nil})
	case *ast.ParenExpr:
		return w.value(x.X, f)
	case *ast.BasicLit:
		switch x.Kind {
		case gotoken.STRING:
			if s, err := strconv.Unquote(x.Value); err == nil {
				return goValue{kind: isTextOf, text: s, whole: true}
			}
		case gotoken.INT:
			if w.p.e.isNumberAt(f.fn.file, int(x.Pos())-1) {
				return goValue{kind: isNumberOf, n: w.number}
			}
			if n, ok := intLiteral(x); ok {
				return goValue{kind: isNumberOf, n: n}
			}
		}
	case *ast.Ident:
		if x.Name == "true" || x.Name == "false" {
			return goValue{kind: isTruth, is: x.Name == "true"}
		}
		if at := f.names.of(x.Name); at != nil {
			return at.own[x.Name]
		}
		if of := w.p.values[x.Name]; of != nil {
			w.steps++
			if w.steps < maxFollowed {
				return w.value(of, f)
			}
		}
	case *ast.CompositeLit:
		return goValue{kind: isList, list: x, file: f.fn.file}
	case *ast.UnaryExpr:
		v := w.value(x.X, f)
		if x.Op == gotoken.NOT && v.kind == isTruth {
			v.is = !v.is
			return v
		}
		if x.Op == gotoken.AND && v.kind == isList {
			return v
		}
	case *ast.CallExpr:
		return w.result(x, f)
	case *ast.BinaryExpr:
		return w.binary(x, f)
	}
	return goValue{}
}

func (w *walker) result(c *ast.CallExpr, f *frame) goValue {
	if len(c.Args) == 0 {
		return goValue{}
	}
	if s, ok := c.Fun.(*ast.SelectorExpr); ok && givenName(s.X) == "errors" && (s.Sel.Name == "Is" || s.Sel.Name == "As") {
		return goValue{kind: isTruth} // see binary
	}
	switch name := givenName(c.Fun); name {
	case "int", "int32", "int64", "uint", "uint32", "uint64":
		return w.value(c.Args[0], f)
	case "Itoa", "Sprint", "FormatInt":
		if v := w.value(c.Args[0], f); v.kind == isNumberOf {
			return goValue{kind: isTextOf, text: strconv.Itoa(v.n), whole: true}
		}
	case "string":
		return w.value(c.Args[0], f)
	case "Sprintf":
		if v := w.value(c.Args[0], f); v.kind == isTextOf {
			v.whole = v.whole && !strings.Contains(v.text, "%")
			return v
		}
	}
	return goValue{}
}

func (w *walker) binary(x *ast.BinaryExpr, f *frame) goValue {
	a, b := w.value(x.X, f), w.value(x.Y, f)
	switch x.Op {
	case gotoken.ADD:
		if a.kind == isTextOf || b.kind == isTextOf {
			return concat(a, b)
		}
	case gotoken.LAND, gotoken.LOR:
		ends := x.Op == gotoken.LOR
		if a.kind == isTruth && a.is == ends || b.kind == isTruth && b.is == ends {
			return goValue{kind: isTruth, is: ends}
		}
		if a.kind == isTruth && b.kind == isTruth {
			return goValue{kind: isTruth, is: !ends}
		}
	case gotoken.EQL, gotoken.NEQ, gotoken.LSS, gotoken.LEQ, gotoken.GTR, gotoken.GEQ:
		// What fails ends the program, and is no way to go on.
		for _, pair := range [2][2]ast.Expr{{x.X, x.Y}, {x.Y, x.X}} {
			if id, ok := pair[1].(*ast.Ident); ok && id.Name == "nil" && isErr.MatchString(givenName(pair[0])) {
				return goValue{kind: isTruth, is: x.Op == gotoken.EQL}
			}
		}
		if is, ok := w.compare(x.Op, a, b); ok {
			return goValue{kind: isTruth, is: is}
		}
	}
	return goValue{}
}

func (w *walker) compare(op gotoken.Token, a, b goValue) (is, ok bool) {
	number := func(v goValue) bool { return v.kind == isNumberOf || v.kind == isVersion }
	if !number(a) || !number(b) {
		return false, false
	}
	switch op {
	case gotoken.EQL:
		return a.n == b.n, true
	case gotoken.NEQ:
		return a.n != b.n, true
	case gotoken.LSS:
		return a.n < b.n, true
	case gotoken.LEQ:
		return a.n <= b.n, true
	case gotoken.GTR:
		return a.n > b.n, true
	case gotoken.GEQ:
		return a.n >= b.n, true
	}
	return false, false
}

// isNumberAt reports whether the version of the program stands at a place.
func (e *editor) isNumberAt(file string, start int) bool {
	return slices.ContainsFunc(e.goes.version[file], func(s splice) bool { return s.start == start })
}

// made is what a step leaves behind.
type made struct {
	tables  map[string]bool // that were dropped and made again
	names   []string        // those, in order
	written bool            // the version
}

// again looks whether all that runs can run on a database that has it already:
// what has no IF NOT EXISTS is dropped before, in the same function.
func (e *editor) again(t *trace) (out made, refused *Refusal) {
	out.tables = map[string]bool{}
	no := func(r *ran) {
		if refused == nil {
			at := r.at
			refused = noWay(&at)
		}
	}
	gone := map[string]*ran{} // what was dropped, by its kind and name
	drop := func(kind string, r *ran, names ...string) {
		for _, name := range names {
			gone[kind+name] = r
		}
	}
	// back is for one that is made: is there room for it?
	back := func(key string) bool {
		_, ok := gone[key]
		delete(gone, key)
		return ok
	}
	var in *goFunc
	for i := range t.ran {
		r := &t.ran[i]
		if r.sets {
			out.written = out.written || r.sure
			continue
		}
		if !r.known {
			if !r.guarded {
				no(r)
			}
			continue
		}
		c := &cursor{toks: r.toks}
		plain := !r.keeps && r.verb == "CREATE" && !r.index
		if plain || r.verb == "DROP" {
			if in == nil {
				in = r.in
			}
			if !r.sure || r.in != in {
				no(r)
			}
		}
		switch {
		case r.verb == "DROP" && !r.index:
			names := droppedBy(e.dialect, r)
			drop("", r, names...)
			for _, name := range names {
				delete(out.tables, name)
			}
		case r.verb == "DROP":
			drop("index ", r, r.table)
		case r.verb == "CREATE" && r.index:
			if !back("index "+r.table) && !r.keeps && !(out.tables[r.on] && r.sure) {
				no(r)
			}
		case r.verb == "CREATE":
			switch {
			case r.sure && back(r.table):
				if !out.tables[r.table] {
					out.tables[r.table] = true
					out.names = append(out.names, r.table)
				}
			case plain:
				no(r)
			}
		case r.verb == "ALTER":
			i := slices.IndexFunc(r.toks, func(t token) bool { return t.is("RENAME") })
			if moved := i >= 0 && i+1 < len(r.toks) && r.toks[i+1].is("TO"); moved || !out.tables[r.table] && !r.guarded {
				no(r)
			}
		case c.see("INSERT"), c.see("REPLACE"):
			again := c.take("REPLACE") || c.take("INSERT", "OR", "REPLACE") || c.take("INSERT", "OR", "IGNORE") ||
				slices.ContainsFunc(r.toks, func(t token) bool { return t.is("CONFLICT") })
			for !c.done() && !c.take("INTO") {
				c.next()
			}
			if !again && !r.guarded && !out.tables[lastName(nameOf(e.dialect, c.next()))] {
				no(r)
			}
		case c.take("DROP"):
			_ = c.take("VIEW") || c.take("TRIGGER")
			c.take("IF", "EXISTS")
			drop("other ", r, lastName(nameOf(e.dialect, c.next())))
		case c.take("CREATE"):
			_ = c.take("TEMP") || c.take("TEMPORARY")
			trigger := c.see("TRIGGER")
			if !c.take("VIEW") && !c.take("TRIGGER") {
				no(r)
				continue
			}
			keeps := c.take("IF", "NOT", "EXISTS")
			name := lastName(nameOf(e.dialect, c.next()))
			for trigger && !c.done() && !c.take("ON") {
				c.next()
			}
			on := lastName(nameOf(e.dialect, c.peek()))
			if !back("other "+name) && !keeps && !(trigger && r.sure && out.tables[on]) {
				no(r)
			}
		case !r.toks[0].in(repeatable) || r.toks[0].is("WITH") && slices.ContainsFunc(r.toks, func(t token) bool { return t.is("INSERT") }):
			no(r)
		}
	}
	for i := range t.ran { // one that is dropped for good is not there the next time
		r := &t.ran[i]
		for _, of := range gone {
			if c := (&cursor{toks: r.toks, i: 2}); of == r && !c.see("IF") {
				no(r)
			}
		}
	}
	return out, refused
}

// repeatable is the statements that do the same a second time, or nothing to what
// tables there are.
var repeatable = wordSet("SELECT UPDATE DELETE WITH PRAGMA BEGIN COMMIT END ROLLBACK SAVEPOINT RELEASE ANALYZE VACUUM REINDEX VALUES EXPLAIN")

// droppedBy is the tables of DROP TABLE a, b.
func droppedBy(dialect string, r *ran) []string {
	out := []string{r.table}
	for i, item := range splitCommas(r.toks[r.rest:]) {
		if i > 0 && len(item) > 0 {
			out = append(out, lastName(nameOf(dialect, item[len(item)-1])))
		}
	}
	return out
}

// way looks whether every database there may be gets what is asked for so far: a
// new field by the list, or by a table that is made again, and another name only
// by that. If it takes a new version for it, there is one.
func (e *editor) way() *Refusal {
	g := e.goes
	p, refused := e.program()
	if refused != nil {
		return refused
	}
	var needs []int
	for n := range e.tables {
		if g.lists[n] != nil || g.again[n] {
			needs = append(needs, n)
		}
	}
	if !g.raised && !slices.ContainsFunc(needs, func(n int) bool { return g.again[n] || !e.alwaysListed(p, g.lists[n].End) }) {
		return nil
	}
	if refused := e.nextNumber(); refused != nil {
		if refused.At == nil {
			refused.At = e.noWayFor(needs[len(needs)-1]).At
		}
		return refused
	}
	if len(p.asks) != 1 { // which database has the number is not known
		var at Place
		for i, fn := range p.asks {
			if i < 2 {
				at = placeIn(p.src, fn.file, fn.decl.Name)
			}
		}
		if at.File == "" {
			return e.noWayFor(needs[0])
		}
		return noWay(&at)
	}
	if !g.raised && e.reaches(p, needs, false) == nil {
		return nil
	}
	g.raised = true
	return e.reaches(p, needs, true)
}

func (e *editor) noWayFor(n int) *Refusal {
	if l := e.goes.lists[n]; l != nil && !e.goes.again[n] {
		return noWay(&l.End)
	}
	at := e.creates(n)[0].whole()
	return noWay(&at)
}

// reaches follows the program with every version an older database may have.
// With raised it has the next number itself.
func (e *editor) reaches(p *program, needs []int, raised bool) *Refusal {
	g := e.goes
	number := g.number
	if raised {
		number++
	}
	for _, version := range slices.Compact([]int{1, max(1, g.number-1), g.number}) {
		t := p.follow(p.asks[0], version, number)
		if t.bad != nil {
			return noWay(t.bad)
		}
		done, refused := e.again(t)
		if raised && refused != nil {
			return refused
		}
		for _, n := range needs {
			byList := !g.again[n] && (e.alwaysListed(p, g.lists[n].End) || slices.ContainsFunc(t.lists, func(l listRun) bool {
				return l.end == g.lists[n].End && l.sure && !l.guarded && l.safe
			}))
			if !byList && !done.tables[lastName(e.tables[n].Name)] {
				return e.noWayFor(n)
			}
		}
		if raised && !done.written {
			return e.noWayFor(needs[0])
		}
		if raised && version == g.number {
			g.rebuilt = done.names
		}
	}
	return nil
}

// alwaysListed reports whether a list is gone through each time, whatever the
// version is: by the function it stands in, and by all that call it.
func (e *editor) alwaysListed(p *program, end Place) bool {
	if is, known := p.always[end]; known {
		return is
	}
	p.always[end] = false
	runs := func(fn *goFunc, alone bool) (found, always bool) {
		w := &walker{p: p, version: noVersion, out: &trace{}, alone: alone}
		w.call(fn, nil, true, false)
		for _, l := range w.out.lists {
			if l.end == end {
				found, always = true, always || l.sure && !l.guarded && l.safe && w.out.bad == nil
			}
		}
		return found, always
	}
	callers := map[string][]*goFunc{}
	var next []*goFunc
	for _, fn := range p.all {
		if e.p.stopped() {
			return false
		}
		ast.Inspect(fn.decl.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok && givenName(c.Fun) != fn.decl.Name.Name {
				callers[givenName(c.Fun)] = append(callers[givenName(c.Fun)], fn)
			}
			return true
		})
		if found, _ := runs(fn, true); found {
			next = append(next, fn)
		}
	}
	seen := map[*goFunc]bool{}
	any := false
	for len(next) > 0 {
		fn := next[0]
		next = next[1:]
		if seen[fn] {
			continue
		}
		seen[fn] = true
		if up := callers[fn.decl.Name.Name]; len(up) > 0 {
			next = append(next, up...)
			continue
		}
		if _, always := runs(fn, false); !always || e.p.stopped() {
			return false
		}
		any = true
	}
	p.always[end] = any
	return any
}
