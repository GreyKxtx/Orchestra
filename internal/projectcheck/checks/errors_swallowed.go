package checks

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "errors.swallowed", Rev: 1,
		On:    true,
		Trial: "eight projects and two collections of some 280 packages each, in Go, TypeScript and JavaScript: 325 found, 135 looked at, 86 right; in scripts alone 30 of 56",
		Langs: append([]string{"go"}, rules.Scripts...),
		Join: &rules.Join{
			Collect: swallowedCollect,
			Done:    swallowedDone,
			// A finding rests on the call and on the declaration it calls, and
			// names both. A file nobody saw makes neither wrong.
			CouldHold: func(arch.Finding, rules.Unseen) bool { return false },
		},
	})
}

const (
	swallowedDroppedNote  = "the error is thrown away, and what came with it is used as if there had been none"
	swallowedOverNote     = "the error is replaced by the next one before anybody looked at it"
	swallowedUnreadNote   = "nobody looks at this error"
	swallowedCatchNote    = "whatever goes wrong in the try is not seen by anybody"
	swallowedCatchNilNote = "whatever goes wrong in the try looks like there being nothing"
)

// swallowedFact is what a file tells of errors.
type swallowedFact struct {
	hits  []rules.Hit     // that need no other file
	sites []swallowedSite // that hang on what is called
	decls []swallowedDecl // of a Go file
}

// swallowedSite is a result thrown away. It is an error if the function called
// gives one there.
type swallowedSite struct {
	hit      rules.Hit
	of       string // the path of the import, "" for the file's own package
	name     string // "Load", "Store.Load"
	results  int
	position int // which of them is thrown away
}

// swallowedDecl is a function of more than one result.
type swallowedDecl struct {
	name    string
	line    int
	results int
	errors  []int // which of them are errors
}

func swallowedCollect(f *rules.File) any {
	fact := &swallowedFact{}
	switch {
	case f.Test:
		return nil
	case f.Language == "go":
		g, ok := goCodeOf(f)
		if !ok {
			return nil
		}
		fact = swallowedGo(g)
	default:
		fact.hits = swallowedCatches(f)
	}
	if len(fact.hits)+len(fact.sites)+len(fact.decls) == 0 {
		return nil
	}
	return fact
}

func swallowedDone(p *rules.Project, got []rules.Got) rules.Outcome {
	type at struct{ dir, name string }
	type declared struct {
		swallowedDecl
		file string
	}
	decls := map[at][]declared{}
	for _, g := range got {
		for _, d := range g.Fact.(*swallowedFact).decls {
			k := at{path.Dir(g.Path), d.name}
			decls[k] = append(decls[k], declared{d, g.Path})
		}
	}
	type imported struct{ file, of string }
	folders := map[imported]string{}
	for _, l := range p.Imports {
		if l.State == ckg.ImportLinked && l.Language == "go" {
			folders[imported{l.File, l.Raw}] = l.Target
		}
	}
	type found struct {
		hit rules.Hit
		by  []arch.Place
	}
	o := rules.Outcome{State: rules.StateDone}
	for _, g := range got {
		fact := g.Fact.(*swallowedFact)
		var all []found
		for _, h := range fact.hits {
			all = append(all, found{hit: h})
		}
		for _, s := range fact.sites {
			dir := path.Dir(g.Path)
			if s.of != "" {
				var ok bool
				if dir, ok = folders[imported{g.Path, s.of}]; !ok {
					continue
				}
			}
			// There may be one for each system: they must all say the same.
			of := decls[at{dir, s.name}]
			if len(of) == 0 || slices.ContainsFunc(of, func(d declared) bool {
				return d.results != s.results || !slices.Contains(d.errors, s.position)
			}) {
				continue
			}
			f := found{hit: s.hit}
			for _, d := range of {
				if d.file != g.Path {
					f.by = append(f.by, arch.Place{File: d.file, Line: d.line})
				}
			}
			all = append(all, f)
		}
		// FindingsOf puts them in this order too.
		slices.SortStableFunc(all, func(a, b found) int { return a.hit.Line - b.hit.Line })
		hits := make([]rules.Hit, len(all))
		for i, f := range all {
			hits[i] = f.hit
		}
		findings := rules.FindingsOf("errors.swallowed", g.Path, hits)
		for i := range findings {
			findings[i].Places = append(findings[i].Places, all[i].by...)
		}
		o.Findings = append(o.Findings, findings...)
	}
	return o
}

// --- Go ---

// swallowedKnown are functions of the standard library whose last result is an
// error that tells something, and how many results they have. Left out is what
// fails only for a mistake in the program, as json.Marshal does, or next to
// never, as filepath.Abs and Rel, and strconv.ParseBool: what is not true is
// false.
var swallowedKnown = map[string]int{
	"os.Open": 2, "os.Create": 2, "os.OpenFile": 2, "os.CreateTemp": 2, "os.MkdirTemp": 2, "os.ReadFile": 2, "os.ReadDir": 2,
	"os.Stat": 2, "os.Lstat": 2, "os.Readlink": 2, "os.UserHomeDir": 2, "os.UserConfigDir": 2, "os.UserCacheDir": 2,
	"io.ReadAll": 2, "io.Copy": 2, "io.CopyN": 2, "io.ReadFull": 2, "io/ioutil.ReadAll": 2, "io/ioutil.ReadFile": 2, "io/ioutil.ReadDir": 2,
	"net/http.Get": 2, "net/http.Head": 2, "net/http.Post": 2, "net/http.PostForm": 2, "net/http.NewRequest": 2, "net/http.NewRequestWithContext": 2,
	"net/url.Parse": 2, "net/url.ParseQuery": 2, "net/url.QueryUnescape": 2, "net/url.PathUnescape": 2,
	"strconv.Atoi": 2, "strconv.ParseInt": 2, "strconv.ParseUint": 2, "strconv.ParseFloat": 2, "strconv.Unquote": 2,
	"time.Parse": 2, "time.ParseInLocation": 2, "time.ParseDuration": 2, "time.LoadLocation": 2,
	"encoding/hex.DecodeString": 2, "net.Dial": 2, "net.DialTimeout": 2, "net.Listen": 2, "net.ParseCIDR": 3, "net.SplitHostPort": 3,
	"net.LookupHost": 2, "net.LookupIP": 2, "net.ResolveTCPAddr": 2, "net.ResolveUDPAddr": 2,
	"os/exec.LookPath": 2, "path/filepath.EvalSymlinks": 2, "regexp.Compile": 2, "database/sql.Open": 2,
}

// swallowedLines are the lines of a Go file with an error of the standard
// library thrown away. What else is wrong at the same place other checks leave
// to this one: a place is one finding.
func swallowedLines(g *goCode) map[int]bool {
	lines := map[int]bool{}
	for _, h := range swallowedGo(g).hits {
		if h.Kind == "dropped_error" {
			lines[h.Line] = true
		}
	}
	return lines
}

func swallowedGo(g *goCode) *swallowedFact {
	fact := &swallowedFact{}
	for _, fn := range g.funcs() {
		if fn.decl != nil {
			fact.declares(g, fn.name, fn.decl.Type, fn.decl.Name.Pos(), swallowedNeverFails(g, fn.decl))
		}
		swallowedDropped(g, fn, fact)
		if fn.decl != nil && fn.decl.Body != nil {
			fact.hits = append(fact.hits, swallowedOverwritten(g, fn)...)
		}
	}
	for _, d := range g.file.Decls {
		types, ok := d.(*ast.GenDecl)
		if !ok || types.Tok != token.TYPE {
			continue
		}
		for _, s := range types.Specs {
			s := s.(*ast.TypeSpec)
			if i, ok := s.Type.(*ast.InterfaceType); ok {
				for _, m := range i.Methods.List {
					if t, ok := m.Type.(*ast.FuncType); ok && len(m.Names) == 1 {
						fact.declares(g, s.Name.Name+"."+m.Names[0].Name, t, m.Pos(), false)
					}
				}
			}
		}
	}
	return fact
}

func (fact *swallowedFact) declares(g *goCode, name string, t *ast.FuncType, at token.Pos, never bool) {
	if t.Results == nil {
		return
	}
	d := swallowedDecl{name: name, line: g.line(at)}
	for _, field := range t.Results.List {
		id, ok := field.Type.(*ast.Ident)
		for range max(1, len(field.Names)) {
			if ok && id.Name == "error" && !never {
				d.errors = append(d.errors, d.results)
			}
			d.results++
		}
	}
	if d.results > 1 {
		fact.decls = append(fact.decls, d)
	}
}

// swallowedNeverFails reports a function with nil for the error at every return:
// it has one only to look like others. One with names for its results may set
// them as it ends.
func swallowedNeverFails(g *goCode, decl *ast.FuncDecl) bool {
	if decl.Body == nil || decl.Type.Results == nil || len(decl.Type.Results.List[0].Names) > 0 {
		return false
	}
	returns, fails := 0, false
	g.f.Inspect(decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			returns++
			fails = fails || len(n.Results) < 2 || goCodePath(n.Results[len(n.Results)-1]) != "nil"
		}
		return !fails
	})
	return returns > 0 && !fails
}

// swallowedDropped finds the calls whose error is put into _ while something
// else they give is kept. It adds to fact.hits what it knows, and to
// fact.sites what hangs on a declaration.
func swallowedDropped(g *goCode, fn *goFunc, fact *swallowedFact) {
	types := swallowedTypes(g, fn)
	told := map[string]token.Pos{} // where a name was last compared with nothing
	matched := map[string]bool{}   // what a pattern found: its numbers are numbers
	type drop struct {
		site  swallowedSite
		kept  []string
		known bool
		end   token.Pos
	}
	var drops []drop
	g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			switch n.Op {
			case token.EQL, token.NEQ, token.GTR, token.LSS, token.GEQ, token.LEQ:
				for _, side := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
					x, long := side[0], false
					if call, ok := x.(*ast.CallExpr); ok && len(call.Args) == 1 {
						id, ok := call.Fun.(*ast.Ident)
						x, long = call.Args[0], ok && id.Name == "len"
					}
					if name := goCodePath(x); name != "" && (long || swallowedIsNothing(side[1])) {
						told[name] = max(told[name], n.Pos())
					}
				}
			}
		case *ast.AssignStmt:
			if len(n.Rhs) != 1 {
				break
			}
			call, ok := ast.Unparen(n.Rhs[0]).(*ast.CallExpr)
			if !ok {
				break
			}
			if s, ok := call.Fun.(*ast.SelectorExpr); ok && strings.Contains(s.Sel.Name, "Submatch") {
				matched[goCodePath(n.Lhs[0])] = true
			}
			if len(n.Lhs) < 2 {
				break
			}
			if len(call.Args) > 0 {
				if swallowedIsPartOf(call.Args[0], matched) {
					break
				}
			}
			d := drop{end: n.End()}
			d.site.position = -1
			for i, l := range n.Lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
					d.site.position = i
				} else {
					d.kept = append(d.kept, goCodePath(l))
				}
			}
			if d.site.position < 0 || len(d.kept) == 0 {
				break
			}
			subject := ""
			d.site.results = len(n.Lhs)
			d.site.of, d.site.name, subject, d.known = swallowedCallee(g, fn, types, call, len(n.Lhs))
			if d.known && d.site.position != len(n.Lhs)-1 || d.site.name == "" || g.explained(n) ||
				swallowedAskedAtOnce(n, d.kept, above) || swallowedOnTheWayOut(fn, above) || swallowedIsForThat(fn, d.kept, above) {
				break
			}
			d.site.hit = rules.Hit{Kind: "dropped_error", Line: g.line(n.Pos()), Symbol: fn.name, Subject: subject, Note: swallowedDroppedNote}
			drops = append(drops, d)
		}
		return true
	})
	for _, d := range drops {
		if slices.ContainsFunc(d.kept, func(name string) bool { return name != "" && told[name] > d.end }) {
			continue // the value tells whether there was an error
		}
		if d.known {
			fact.hits = append(fact.hits, d.site.hit)
		} else {
			fact.sites = append(fact.sites, d.site)
		}
	}
}

// swallowedAskedAtOnce reports if v, _ := f(); v { … }: the value is the
// answer, and without one it is no.
func swallowedAskedAtOnce(a *ast.AssignStmt, kept []string, above []ast.Node) bool {
	s, ok := above[len(above)-1].(*ast.IfStmt)
	if !ok || s.Init != ast.Stmt(a) {
		return false
	}
	sides := []ast.Expr{s.Cond}
	if b, ok := s.Cond.(*ast.BinaryExpr); ok {
		sides = []ast.Expr{b.X, b.Y}
	}
	return slices.ContainsFunc(sides, func(e ast.Expr) bool {
		if u, ok := e.(*ast.UnaryExpr); ok {
			e = u.X
		}
		return slices.Contains(kept, goCodePath(e)) && goCodePath(e) != ""
	})
}

// swallowedOnTheWayOut reports a branch that ends by giving back an error: the
// one thrown away came up while that was put into words.
func swallowedOnTheWayOut(fn *goFunc, above []ast.Node) bool {
	if len(above) < 2 {
		return false
	}
	block, ok := above[len(above)-1].(*ast.BlockStmt)
	if _, branch := above[len(above)-2].(*ast.IfStmt); !ok || !branch {
		return false
	}
	out, ok := block.List[len(block.List)-1].(*ast.ReturnStmt)
	if !ok || len(out.Results) == 0 {
		return false
	}
	if id, ok := out.Results[len(out.Results)-1].(*ast.Ident); ok && id.Name == "nil" {
		return false
	}
	var gives *ast.FuncType
	if fn.decl != nil {
		gives = fn.decl.Type
	}
	for i := len(above) - 1; i >= 0; i-- {
		if lit, ok := above[i].(*ast.FuncLit); ok {
			gives = lit.Type
			break
		}
	}
	if gives == nil || gives.Results == nil {
		return false
	}
	id, ok := gives.Results.List[len(gives.Results.List)-1].Type.(*ast.Ident)
	return ok && id.Name == "error"
}

// swallowedIsForThat reports a function that is another one without its error,
// and nothing else: whoever calls it chose it over that one.
func swallowedIsForThat(fn *goFunc, kept []string, above []ast.Node) bool {
	if fn.decl == nil || fn.decl.Body == nil || len(fn.decl.Body.List) != 2 || above[len(above)-1] != ast.Node(fn.decl.Body) {
		return false
	}
	out, ok := fn.decl.Body.List[1].(*ast.ReturnStmt)
	return ok && !slices.ContainsFunc(out.Results, func(e ast.Expr) bool {
		name := goCodePath(e)
		return name == "" || !slices.Contains(kept, name)
	})
}

// swallowedIsPartOf reports m[1] and m[0][1] of an m that is among the names.
func swallowedIsPartOf(e ast.Expr, names map[string]bool) bool {
	part := false
	for range 3 {
		x, ok := e.(*ast.IndexExpr)
		if !ok {
			break
		}
		e, part = x.X, true
	}
	return part && names[goCodePath(e)]
}

// swallowedIsNothing reports nil, "" and 0.
func swallowedIsNothing(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name == "nil"
	case *ast.BasicLit:
		return e.Value == `""` || e.Value == "0"
	}
	return false
}

// swallowedCallee says what is called: known for the standard library, else
// for Done to look up. name is "" for what cannot be told without types.
func swallowedCallee(g *goCode, fn *goFunc, types map[string]string, call *ast.CallExpr, results int) (of, name, subject string, known bool) {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	if id, ok := fun.(*ast.Ident); ok {
		if fn.locals[id.Name] {
			return "", "", "", false
		}
		return "", id.Name, id.Name, false
	}
	of, name = g.called(fn, call)
	if of != "" {
		subject = goCodePackageName(of) + "." + name
		if swallowedKnown[of+"."+name] == results {
			// What is written out was right when it was written.
			known = !strings.Contains(name, "Parse") && name != "Compile" && name != "LoadLocation" || slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
				_, written := a.(*ast.BasicLit)
				return !written
			})
			if !known {
				return "", "", "", false
			}
		}
		return of, name, subject, known
	}
	s, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", "", false
	}
	switch x := s.X.(type) {
	case *ast.Ident:
		if t := types[x.Name]; t != "" {
			return "", t + "." + s.Sel.Name, x.Name + "." + s.Sel.Name, false
		}
	case *ast.CallExpr:
		if of, name := g.called(fn, x); of == "os/exec" && (name == "Command" || name == "CommandContext") &&
			(s.Sel.Name == "Output" || s.Sel.Name == "CombinedOutput") && results == 2 {
			return of, s.Sel.Name, "exec." + name + "." + s.Sel.Name, true
		}
	}
	return "", "", "", false
}

// swallowedTypes are the types of the package the names of a function are of,
// as far as it writes them out, and "" for a name that is of two.
func swallowedTypes(g *goCode, fn *goFunc) map[string]string {
	types := map[string]string{}
	say := func(name *ast.Ident, t string) {
		if had, ok := types[name.Name]; ok && had != t {
			t = ""
		}
		types[name.Name] = t
	}
	g.f.Inspect(fn.node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			for _, name := range n.Names {
				say(name, goCodeTypeName(n.Type))
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				switch {
				case n.Type != nil:
					say(name, goCodeTypeName(n.Type))
				case i < len(n.Values):
					say(name, swallowedMade(n.Values[i]))
				default:
					say(name, "")
				}
			}
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				break
			}
			for i, l := range n.Lhs {
				if id, ok := l.(*ast.Ident); ok {
					t := ""
					if len(n.Lhs) == len(n.Rhs) {
						t = swallowedMade(n.Rhs[i])
					}
					say(id, t)
				}
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if id, ok := e.(*ast.Ident); ok && n.Tok == token.DEFINE {
					say(id, "")
				}
			}
		}
		return true
	})
	return types
}

// swallowedMade is the type of T{} and &T{}.
func swallowedMade(e ast.Expr) string {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	if lit, ok := e.(*ast.CompositeLit); ok && lit.Type != nil {
		return goCodeTypeName(lit.Type)
	}
	return ""
}

// swallowedMention is a place an error is named at.
type swallowedMention struct {
	at    token.Pos
	write *ast.AssignStmt // that gives it a value, nil when it is read
	call  bool            // the value is what a call gave
	list  ast.Node        // the statements the assignment is one of, nil when it is in an if or the like
	loop  bool
}

// swallowedOverwritten finds errors that a call gave and nobody looked at:
// another took their place in the same run of statements, or the function says
// no more of them. A closure that shares the name may look at any time.
func swallowedOverwritten(g *goCode, fn *goFunc) []rules.Hit {
	type variable struct {
		name string
		in   *ast.FuncLit
	}
	mentions := map[variable][]swallowedMention{}
	var order []variable
	shared := map[string]bool{}
	var jumps, bare bool
	var lits []*ast.FuncLit // the closures one is in, by their ends
	g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
		for len(lits) > 0 && n.Pos() >= lits[len(lits)-1].End() {
			lits = lits[:len(lits)-1]
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			lits = append(lits, n)
		case *ast.BranchStmt:
			jumps = jumps || n.Tok == token.GOTO
		case *ast.ReturnStmt:
			bare = bare || len(n.Results) == 0
		case *ast.Ident:
			if !swallowedIsError(n.Name) || len(above) == 0 {
				break
			}
			in := (*ast.FuncLit)(nil)
			if len(lits) > 0 {
				in = lits[len(lits)-1]
			}
			m := swallowedMention{at: n.Pos()}
			own := false
			switch p := above[len(above)-1].(type) {
			case *ast.SelectorExpr:
				if p.Sel == n {
					return true // a field
				}
			case *ast.Field, *ast.ValueSpec:
				own = true
			case *ast.UnaryExpr:
				shared[n.Name] = shared[n.Name] || p.Op == token.AND
			case *ast.AssignStmt:
				if i := slices.Index(p.Lhs, ast.Expr(n)); i >= 0 && (p.Tok == token.ASSIGN || p.Tok == token.DEFINE) {
					own = p.Tok == token.DEFINE
					m.write, m.call = p, swallowedGives(g, fn, p, i)
					m.list, m.loop = swallowedList(p, above[:len(above)-1])
				}
			}
			v := variable{n.Name, in}
			if mentions[v] == nil {
				order = append(order, v)
				// The closure has one of its own only if it begins with it.
				shared[n.Name] = shared[n.Name] || in != nil && !own
			}
			mentions[v] = append(mentions[v], m)
		}
		return true
	})
	if jumps {
		return nil
	}
	var hits []rules.Hit
	for _, v := range order {
		named := fn.returnsNamed(v.name)
		if shared[v.name] || !fn.locals[v.name] || named && (bare || v.in != nil) {
			continue
		}
		ms := mentions[v]
		for i, m := range ms {
			g.f.Checkpoint()
			if m.write == nil || !m.call || m.list == nil {
				continue
			}
			note := ""
			switch {
			case i+1 == len(ms):
				if !m.loop && !named {
					note = swallowedUnreadNote
				}
			case ms[i+1].write != nil && ms[i+1].list == m.list && ms[i+1].write != m.write &&
				(i+2 == len(ms) || ms[i+2].at >= ms[i+1].write.End()):
				note = swallowedOverNote
			}
			if note != "" && !g.explained(m.write) {
				hits = append(hits, rules.Hit{Kind: "overwritten_error", Line: g.line(m.write.Pos()), Symbol: fn.name, Subject: v.name, Note: note})
			}
		}
	}
	return hits
}

// swallowedIsError reports what people call a variable for an error.
func swallowedIsError(name string) bool {
	return strings.TrimRight(name, "0123456789") == "err" || strings.HasSuffix(name, "Err")
}

// swallowedGives reports an assignment that puts what a call gave into its
// i-th name. An error made on the spot is there to begin with.
func swallowedGives(g *goCode, fn *goFunc, a *ast.AssignStmt, i int) bool {
	if len(a.Rhs) == 1 {
		i = 0
	}
	if i >= len(a.Rhs) {
		return false
	}
	call, ok := a.Rhs[i].(*ast.CallExpr)
	if !ok {
		return false
	}
	of, _ := g.called(fn, call)
	return of != "errors" && of != "fmt"
}

// swallowedList is the run of statements a is one of, and whether it is gone
// through more than once.
func swallowedList(a *ast.AssignStmt, above []ast.Node) (list ast.Node, loop bool) {
	if len(above) == 0 {
		return nil, false
	}
	switch p := above[len(above)-1].(type) {
	case *ast.BlockStmt, *ast.CaseClause:
		list = p
	case *ast.CommClause:
		if p.Comm != ast.Stmt(a) {
			list = p
		}
	}
	for i := len(above) - 1; i >= 0; i-- {
		switch above[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return list, true
		case *ast.FuncLit:
			return list, false
		}
	}
	return list, false
}

// --- TypeScript and JavaScript ---

// swallowedCatches finds the catch clauses that do nothing, or give back
// nothing, and do not say why.
func swallowedCatches(f *rules.File) []rules.Hit {
	if scriptIsMinified(f) {
		return nil
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	type clause struct {
		hit              rules.Hit
		try, first, last int
	}
	var found []clause
	commented := map[int]bool{}
	scriptWalk(f, root, func(n *sitter.Node, kind string, above []scriptAbove, fn *scriptFunc) bool {
		switch kind {
		case "comment":
			for l := scriptLine(n); l <= int(n.EndPoint().Row)+1; l++ {
				commented[l] = true
			}
		case "catch_clause":
			if len(above) == 0 {
				break
			}
			try := above[len(above)-1].node
			note := swallowedCatch(f, n.ChildByFieldName("body"))
			if body := try.ChildByFieldName("body"); note != "" && !swallowedTidiesUp(f, body) && !swallowedAsks(f, body) {
				found = append(found, clause{
					rules.Hit{Kind: "empty_catch", Line: scriptLine(n), Symbol: fn.name, Subject: "catch", Note: note},
					scriptLine(try), scriptLine(n), int(n.EndPoint().Row) + 1,
				})
			}
		}
		return true
	})
	var hits []rules.Hit
	for _, c := range found {
		if !commented[c.try-1] && !commented[c.first-1] && !commented[c.first] && !commented[c.last] {
			hits = append(hits, c.hit)
		}
	}
	return hits
}

// swallowedStatements are the first statements of a block. comment says that
// something is said in it.
func swallowedStatements(f *rules.File, block *sitter.Node, most int) (statements []*sitter.Node, comment bool) {
	f.Walk(block, func(n *sitter.Node) bool {
		if block.Equal(n) {
			return true
		}
		switch {
		case n.Type() == "comment":
			comment = true
		case n.IsNamed() && len(statements) < most:
			statements = append(statements, n)
		}
		return false
	})
	return statements, comment
}

// swallowedCatch is what is wrong with the body of a catch, or "".
func swallowedCatch(f *rules.File, body *sitter.Node) string {
	if body == nil {
		return ""
	}
	statements, comment := swallowedStatements(f, body, 2)
	switch {
	case comment || len(statements) > 1:
		return ""
	case len(statements) == 0:
		return swallowedCatchNote
	case statements[0].Type() != "return_statement":
		return ""
	}
	value := statements[0].NamedChild(0)
	if value == nil {
		return swallowedCatchNilNote
	}
	switch value.Type() {
	case "null", "undefined":
		return swallowedCatchNilNote
	case "identifier", "string", "array", "object":
		switch strings.Join(strings.Fields(scriptText(f, value)), "") {
		case "undefined", `""`, "''", "[]", "{}":
			return swallowedCatchNilNote
		}
	}
	return ""
}

// swallowedAsks reports a try that only asks whether something is there, or is
// what it should be: the error is the answer no. So does one that gives back
// true, and one that calls nothing.
func swallowedAsks(f *rules.File, body *sitter.Node) bool {
	if body == nil {
		return false
	}
	asks, does, yes, calls := false, false, false, false
	f.Walk(body, func(n *sitter.Node) bool {
		name, kind := "", n.Type()
		if scriptIsFunc(kind) {
			return false
		}
		switch kind {
		case "return_statement":
			value := n.NamedChild(0)
			yes = yes || value != nil && value.Type() == "true"
			return true
		case "call_expression":
			callee := n.ChildByFieldName("function")
			if callee != nil && callee.Type() == "call_expression" {
				return true // require("x")(y)
			}
			name = scriptName(f, callee)
		case "new_expression":
			// What is made of a thing shows whether it can be: new URL(s).
			calls = true
			if scriptName(f, n.ChildByFieldName("constructor")) == "Promise" {
				does = true
			}
			asks = true
			return true
		default:
			return true
		}
		calls = true
		switch name {
		case "stat", "statSync", "lstat", "lstatSync", "access", "accessSync", "require", "resolve":
			asks = true
		case "String", "Boolean", "trim", "replace", "toString", "toLowerCase", "isFile", "isDirectory", "isSymbolicLink":
		default:
			does = true
		}
		return true
	})
	return yes || !calls || asks && !does
}

// swallowedTidiesUp reports a try that only lets go of something: that it was
// gone already is no trouble, as with a deferred Close.
func swallowedTidiesUp(f *rules.File, body *sitter.Node) bool {
	if body == nil {
		return false
	}
	statements, _ := swallowedStatements(f, body, 4)
	for _, s := range statements {
		if s.Type() != "expression_statement" {
			return false
		}
		call := s.NamedChild(0)
		if call != nil && call.Type() == "await_expression" {
			call = call.NamedChild(0)
		}
		if call == nil || call.Type() != "call_expression" {
			return false
		}
		words := goCodeWords(scriptName(f, call.ChildByFieldName("function")))
		if len(words) == 0 || !slices.Contains([]string{
			"close", "destroy", "kill", "unlink", "rm", "rmdir", "remove", "abort", "cancel", "end", "dispose", "terminate", "release",
			"disconnect", "stop", "revoke", "unref", "cleanup",
		}, words[0]) {
			return false
		}
	}
	return len(statements) > 0 && len(statements) < 4
}
