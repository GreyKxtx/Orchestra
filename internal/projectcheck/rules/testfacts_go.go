package rules

import (
	"bytes"
	"go/ast"
	"go/build"
	"go/token"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// goTests is a Go file while its tests are looked at. Names are not resolved:
// a package is told by the imports.
type goTests struct {
	f        *File
	set      *token.FileSet
	packages map[string]string // paths of the imports by their names here
	code     *TestCode
}

// goTestCode is nil for a file that can hold neither a test nor a helper.
func goTestCode(f *File) *TestCode {
	set, file, err := f.Go()
	if err != nil {
		return &TestCode{Unread: true}
	}
	g := &goTests{f: f, set: set, packages: map[string]string{}, code: &TestCode{}}
	helps := strings.HasSuffix(f.Path, "_test.go")
	for _, i := range file.Imports {
		of, err := strconv.Unquote(i.Path.Value)
		if err != nil {
			continue
		}
		name := goPackageName(of)
		if i.Name != nil {
			name = i.Name.Name
		}
		g.packages[name] = of
		helps = helps || of == "testing" || strings.HasPrefix(of, "github.com/stretchr/testify")
	}
	if !helps {
		return nil // nothing here is handed a test
	}
	free := !goHasCondition(f)
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			fn := g.function(d.Name.Name, d.Pos(), d.Type, d.Body)
			if t, of := g.testOf(d); of != "" && strings.HasSuffix(f.Path, "_test.go") {
				fn.Test = true
				fn.Crash = saysCrash(fn.Name, g.text(d.Body)) || d.Doc != nil && saysCrash("", g.text(d.Doc))
				if free {
					m := len(g.code.Marks)
					g.skips(d.Body.List, t, d.Name.Name, len(fn.checks) > 0)
					for _, mark := range g.code.Marks[m:] {
						fn.Off = fn.Off || mark.Name == d.Name.Name
					}
				}
			}
			g.code.Funcs = append(g.code.Funcs, fn)
		case *ast.GenDecl: // var check = func(t *testing.T) {…}
			for _, s := range d.Specs {
				v, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range v.Names {
					if i < len(v.Values) {
						g.code.Funcs = append(g.code.Funcs, g.function(name.Name, name.Pos(), nil, v.Values[i]))
					}
				}
			}
		}
	}
	return g.code
}

// goPackageName is what a package is most likely called by its path.
func goPackageName(of string) string {
	name := path.Base(of)
	if v, ok := strings.CutPrefix(name, "v"); ok && strings.Contains(of, "/") {
		if _, err := strconv.Atoi(v); err == nil {
			name = path.Base(path.Dir(of))
		}
	}
	if i := strings.LastIndex(name, ".v"); i > 0 {
		name = name[:i]
	}
	return name
}

// goHasCondition reports a file that is built on some machines, or with some
// tags, only: what is skipped in it is skipped there.
func goHasCondition(f *File) bool {
	head, _, _ := bytes.Cut(append([]byte("\n"), f.Src...), []byte("\npackage "))
	if bytes.Contains(head, []byte("//go:build")) || bytes.Contains(head, []byte("+build")) {
		return true
	}
	// The rest is said by the name; no system is called so.
	c := build.Context{GOOS: "none", GOARCH: "none", Compiler: "gc", OpenFile: emptyGoFile}
	ok, err := c.MatchFile("", path.Base(f.Path))
	return err == nil && !ok
}

func emptyGoFile(string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("package a\n")), nil
}

// testOf is the name of a test's parameter and the type of it: T, or F of a
// fuzz test. "" for any other function.
func (g *goTests) testOf(d *ast.FuncDecl) (param, of string) {
	params := d.Type.Params
	if d.Recv != nil || params == nil || len(params.List) != 1 || len(params.List[0].Names) > 1 || d.Type.Results != nil && len(d.Type.Results.List) > 0 {
		return "", ""
	}
	of = g.testingType(params.List[0].Type)
	if !(of == "T" && isGoTestName(d.Name.Name, "Test") || of == "F" && isGoTestName(d.Name.Name, "Fuzz")) {
		return "", ""
	}
	return goParamName(params.List[0]), of
}

func goParamName(p *ast.Field) string {
	if len(p.Names) == 0 {
		return ""
	}
	return p.Names[0].Name
}

// testingType is the last name of a type of package testing that a test is
// handed on as, "" of any other.
func (g *goTests) testingType(e ast.Expr) string {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	x, ok := s.X.(*ast.Ident)
	if !ok || g.packages[x.Name] != "testing" {
		return ""
	}
	switch s.Sel.Name {
	case "T", "B", "F", "TB":
		return s.Sel.Name
	}
	return ""
}

// function goes through a function with all that stands in it.
func (g *goTests) function(name string, at token.Pos, typ *ast.FuncType, body ast.Node) TestFunc {
	fn := TestFunc{Name: name, Line: g.line(at), body: textSum(g.text(body))}
	tests := map[string]bool{}     // what the test is called in it
	asserters := map[string]bool{} // what an assertion package made of one
	params := func(t *ast.FuncType) {
		if t == nil || t.Params == nil {
			return
		}
		for _, p := range t.Params.List {
			if g.testingType(p.Type) != "" {
				for _, n := range p.Names {
					tests[n.Name] = true
				}
			}
		}
	}
	params(typ)
	refs := &distinct{}
	fine := map[*ast.Ident]bool{} // mentions of the test that hand it to nobody unknown
	called := map[ast.Expr]bool{}
	isTest := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && tests[id.Name]
	}
	g.f.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			params(n.Type)
		case *ast.Field:
			for _, name := range n.Names {
				fine[name] = true
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok {
				fine[key] = true
			}
		case *ast.CompositeLit:
			// A type of the package's own: its methods are looked at by name.
			if _, own := n.Type.(*ast.Ident); own {
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						e = kv.Value
					}
					if id, ok := e.(*ast.Ident); ok {
						fine[id] = true
					}
				}
			}
		case *ast.ValueSpec:
			if n.Type != nil && len(n.Names) == 1 && n.Names[0].Name == "_" {
				fn.Away = true // var _ Key = key: the compiler compares
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				if id, ok := n.Lhs[0].(*ast.Ident); ok && g.isAssertion(n.Rhs[0]) {
					asserters[id.Name] = true
				}
			}
		case *ast.SelectorExpr:
			fine[n.Sel] = true
			if isTest(n.X) && isGoFailure(n.Sel.Name, 1) && !called[n] {
				fn.Away = true // whoever is given t.Fatal may call it
			}
			if x, ok := n.X.(*ast.Ident); ok {
				fine[x] = true
				if g.packages[x.Name] == "" {
					refs.add(n.Sel.Name)
				}
			} else {
				refs.add(n.Sel.Name)
			}
		case *ast.CallExpr:
			called[n.Fun] = true
			g.call(&fn, n, isTest, asserters, fine)
		case *ast.Ident:
			refs.add(n.Name)
			if tests[n.Name] && !fine[n] {
				fn.Away = true
			}
		}
		return true
	})
	fn.Refs = refs.list
	return fn
}

// call says of a call whether it compares, and to whom it hands the test.
func (g *goTests) call(fn *TestFunc, n *ast.CallExpr, isTest func(ast.Expr) bool, asserters map[string]bool, fine map[*ast.Ident]bool) {
	compares := func() { fn.checks = append(fn.checks, checkSum(g.text(n))) }
	callee := n.Fun
	switch f := callee.(type) { // of a generic function
	case *ast.IndexExpr:
		callee = f.X
	case *ast.IndexListExpr:
		callee = f.X
	}
	name, handed := "", false
	switch f := callee.(type) {
	case *ast.Ident:
		name = f.Name
		switch name {
		case "panic":
			fn.Away = true
			return
		case "Expect", "Ω", "Eventually", "Consistently": // gomega without its name
			compares()
			return
		}
	case *ast.SelectorExpr:
		name = f.Sel.Name
		x, plain := f.X.(*ast.Ident)
		if plain && g.packages[x.Name] == "os" && (name == "Getenv" || name == "LookupEnv") {
			fn.Away = true // another test starts it as a program, or it asks where it runs
		}
		if plain && g.packages[x.Name] != "" {
			of := g.packages[x.Name]
			switch base := goPackageName(of); {
			case base == "assert" || base == "require":
				if name == "New" {
					fn.Away = true
				} else {
					compares()
				}
			case of == "os" && name == "Exit" || of == "log" && (strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Panic")) || of == "runtime" && name == "Goexit":
				fn.Away = true
			}
			for _, a := range n.Args {
				fn.Away = fn.Away || isTest(a)
			}
			return
		}
		if plain && asserters[x.Name] {
			compares()
			return
		}
		if isGoFailure(name, len(n.Args)) {
			if isTest(f.X) || isGoTestField(f.X) {
				compares()
			} else {
				fn.Away = true // of a logger, or of what a test was put into
			}
			return
		}
	default:
		// What a function returned, or a function in place: arguments that are
		// the test are met as any other mention of it, but for the second.
		if _, ok := callee.(*ast.FuncLit); !ok {
			return
		}
	}
	for _, a := range n.Args {
		if isTest(a) {
			fine[a.(*ast.Ident)] = true
			handed = true
		}
	}
	if handed && name != "" {
		fn.Handed = append(fn.Handed, TestCall{name, checkSum(g.text(n))})
	}
}

func isGoFailure(name string, args int) bool {
	switch name {
	case "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
		return true
	case "Error":
		return args > 0 // without any it is that of an error
	}
	return false
}

// isGoTestField reports h.t and s.T().
func isGoTestField(e ast.Expr) bool {
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 0 {
		e = call.Fun
	}
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch s.Sel.Name {
	case "t", "T", "tb", "TB":
		return true
	}
	return false
}

// isAssertion reports require.New(t).
func (g *goTests) isAssertion(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	s, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != "New" {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	return ok && (path.Base(g.packages[x.Name]) == "assert" || path.Base(g.packages[x.Name]) == "require")
}

// skips finds what ends a test under no condition. It is true when some way
// out of the statements comes before: what is after it stands under one.
func (g *goTests) skips(list []ast.Stmt, t, name string, compared bool) (left bool) {
	for i, s := range list {
		had := len(g.code.Marks)
		switch s := s.(type) {
		case *ast.ExprStmt:
			call, ok := s.X.(*ast.CallExpr)
			if !ok {
				continue
			}
			f, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if x, ok := f.X.(*ast.Ident); !ok || t == "" || x.Name != t {
				continue
			}
			switch f.Sel.Name {
			case "Skip", "Skipf", "SkipNow":
				// With comparisons and nothing after it, all was compared.
				if i < len(list)-1 || !compared {
					g.code.Marks = append(g.code.Marks, TestMark{Name: name, Line: g.line(call.Pos()), How: "t." + f.Sel.Name, Late: i > 0})
				}
				return true
			case "Run":
				part, fn, ok := goPart(call)
				if ok {
					g.skips(fn.Body.List, goPartParam(fn), name+"/"+part, false)
				}
			}
		case *ast.BlockStmt:
			left = g.skips(s.List, t, name, compared)
		case *ast.ForStmt:
			left = g.loop(s.Body, t, name, compared, s.Cond != nil)
		case *ast.RangeStmt:
			left = g.loop(s.Body, t, name, compared, true)
		default:
			left = g.mayLeave(s)
		}
		for j, m := range g.code.Marks[had:] {
			g.code.Marks[had+j].Late = m.Late || i > 0 && m.Name == name
		}
		if left {
			return true
		}
	}
	return false
}

// loop is skips for the body of a loop. One with a condition, or over a list,
// may not run at all: what ends the test in it stands under that. Its parts
// stay: they do not run, however many there are.
func (g *goTests) loop(body *ast.BlockStmt, t, name string, compared, may bool) (left bool) {
	had := len(g.code.Marks)
	left = g.skips(body.List, t, name, compared)
	if may {
		parts := slices.DeleteFunc(slices.Clone(g.code.Marks[had:]), func(m TestMark) bool { return m.Name == name })
		g.code.Marks = append(g.code.Marks[:had], parts...)
	}
	return left
}

// goPart is the name and the body of a part of a test: t.Run("empty", func…).
func goPart(call *ast.CallExpr) (string, *ast.FuncLit, bool) {
	if len(call.Args) != 2 {
		return "", nil, false
	}
	fn, ok := call.Args[1].(*ast.FuncLit)
	if !ok {
		return "", nil, false
	}
	name := "…"
	if lit, ok := call.Args[0].(*ast.BasicLit); ok {
		if s, err := strconv.Unquote(lit.Value); err == nil {
			name = clip(s, maxTitle)
		}
	}
	return name, fn, true
}

func goPartParam(fn *ast.FuncLit) string {
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return ""
	}
	return goParamName(fn.Type.Params.List[0])
}

// mayLeave reports a statement that may end the function, or the loop, around.
func (g *goTests) mayLeave(s ast.Stmt) bool {
	leaves := false
	g.f.Inspect(s, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt, *ast.BranchStmt, *ast.LabeledStmt:
			leaves = true
		}
		return !leaves
	})
	return leaves
}

// line is where a position is in the file, whatever a line directive says.
func (g *goTests) line(at token.Pos) int { return g.set.PositionFor(at, false).Line }

// text is the source of a node.
func (g *goTests) text(n ast.Node) []byte {
	from, to := g.set.PositionFor(n.Pos(), false).Offset, g.set.PositionFor(n.End(), false).Offset
	if from < 0 || to > len(g.f.Src) || from > to {
		return nil
	}
	return g.f.Src[from:to]
}
