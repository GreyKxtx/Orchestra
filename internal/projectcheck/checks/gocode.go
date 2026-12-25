package checks

import (
	"go/ast"
	"go/token"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// goCode is a Go file as the checks that look at calls need it. Nobody
// resolved its names: a package is told by the imports, and by no local of the
// function being called the same.
type goCode struct {
	f         *rules.File
	set       *token.FileSet
	file      *ast.File
	packages  map[string]string // the paths of the imports, by their names in the file
	commented map[int]bool      // lines with a comment on them; made when first asked
	// What was found out once is not again, whichever check asked first.
	declared []*goFunc
	methods  map[string]*ast.FuncType // by "Type.Method"
	fields   map[string]ast.Expr      // the types of those of structs, by "Type.field"
	opened   map[*goFunc]*unclosedFunc
	errors   *swallowedFact
}

// goFunc is a function declared at the top of a file with all that is in it,
// or another declaration there, whose name is then "".
type goFunc struct {
	name   string // "Type.Method" of a method
	decl   *ast.FuncDecl
	node   ast.Node
	locals map[string]bool // what is declared in it, wherever
}

func goCodeOf(f *rules.File) (*goCode, bool) {
	set, file, err := f.Go()
	if err != nil {
		return nil, false // the run says it was not looked at
	}
	g := &goCode{f: f, set: set, file: file, packages: map[string]string{}}
	for _, i := range file.Imports {
		of, err := strconv.Unquote(i.Path.Value)
		if err != nil {
			continue
		}
		name := goCodePackageName(of)
		if i.Name != nil {
			name = i.Name.Name
		}
		// A package may be called otherwise than its folder, one of the
		// standard library never is.
		if had, twice := g.packages[name]; twice && !strings.Contains(had, ".") {
			continue
		}
		g.packages[name] = of
	}
	return g, true
}

// goCodePackageName is what a package is most likely called by its path.
func goCodePackageName(of string) string {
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

// funcs are the declarations of the file but its imports.
func (g *goCode) funcs() []*goFunc {
	if g.declared != nil {
		return g.declared
	}
	out := []*goFunc{}
	for _, d := range g.file.Decls {
		fn := &goFunc{node: d, locals: map[string]bool{}}
		switch d := d.(type) {
		case *ast.FuncDecl:
			fn.decl, fn.name = d, goCodeFuncName(d)
		case *ast.GenDecl:
			if d.Tok != token.VAR {
				continue
			}
		}
		g.f.Inspect(d, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Field:
				fn.declares(n.Names...)
			case *ast.ValueSpec:
				if fn.decl != nil {
					fn.declares(n.Names...)
				}
			case *ast.TypeSpec:
				fn.declares(n.Name)
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE {
					for _, l := range n.Lhs {
						fn.declaresExpr(l)
					}
				}
			case *ast.RangeStmt:
				if n.Tok == token.DEFINE {
					fn.declaresExpr(n.Key)
					fn.declaresExpr(n.Value)
				}
			}
			return true
		})
		out = append(out, fn)
	}
	g.declared = out
	return out
}

// method is the type of a method declared in this file, nil for any other.
func (g *goCode) method(name string) *ast.FuncType {
	if g.methods == nil {
		g.methods = map[string]*ast.FuncType{}
		for _, fn := range g.funcs() {
			if fn.decl != nil && fn.decl.Recv != nil {
				g.methods[fn.name] = fn.decl.Type
			}
		}
	}
	return g.methods[name]
}

// fieldOf is the type of a field of a struct declared at the top of this file,
// nil for any other. What a struct is in for another is not looked into.
func (g *goCode) fieldOf(of, name string) ast.Expr {
	if g.fields == nil {
		g.fields = map[string]ast.Expr{}
		for _, d := range g.file.Decls {
			types, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range types.Specs {
				t, ok := s.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if st, ok := t.Type.(*ast.StructType); ok && st.Fields != nil {
					for _, field := range st.Fields.List {
						for _, n := range field.Names {
							g.fields[t.Name.Name+"."+n.Name] = field.Type
						}
					}
				}
			}
		}
	}
	return g.fields[of+"."+name]
}

func (fn *goFunc) declares(names ...*ast.Ident) {
	for _, n := range names {
		fn.locals[n.Name] = true
	}
}

func (fn *goFunc) declaresExpr(e ast.Expr) {
	if id, ok := e.(*ast.Ident); ok {
		fn.declares(id)
	}
}

// returnsNamed reports a name the function gives back without a word.
func (fn *goFunc) returnsNamed(name string) bool {
	if fn.decl == nil || fn.decl.Type.Results == nil {
		return false
	}
	for _, field := range fn.decl.Type.Results.List {
		for _, n := range field.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

func goCodeFuncName(d *ast.FuncDecl) string {
	if of := goCodeReceiver(d); of != "" {
		return of + "." + d.Name.Name
	}
	return d.Name.Name
}

// goCodeReceiver is the type a method is of, "" for a function.
func goCodeReceiver(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	return goCodeTypeName(d.Recv.List[0].Type)
}

// goCodeTypeName is the name of a type of the same package, or a pointer to
// one, and "" for any other.
func goCodeTypeName(t ast.Expr) string {
	t = ast.Unparen(t)
	if p, ok := t.(*ast.StarExpr); ok {
		t = ast.Unparen(p.X)
	}
	switch x := t.(type) {
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// called is the function of another package a call is of: "net/http", "Get".
// Both are "" for anything else.
func (g *goCode) called(fn *goFunc, call *ast.CallExpr) (of, name string) {
	return g.member(fn, call.Fun)
}

// member is called of what is not called: a type, a value.
func (g *goCode) member(fn *goFunc, e ast.Expr) (of, name string) {
	e = ast.Unparen(e)
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	x, ok := s.X.(*ast.Ident)
	if !ok || fn.locals[x.Name] || g.packages[x.Name] == "" {
		return "", ""
	}
	return g.packages[x.Name], s.Sel.Name
}

// walk is Inspect that also tells what a node is in, the nearest last. above
// is only good during the call.
func (g *goCode) walk(node ast.Node, visit func(n ast.Node, above []ast.Node) bool) {
	var above []ast.Node
	g.f.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			above = above[:len(above)-1]
			return true
		}
		if !visit(n, above) {
			return false
		}
		above = append(above, n)
		return true
	})
}

// line is where something stands in the file, whatever a //line comment says:
// one may name a line that is not there, or a million of them.
func (g *goCode) line(at token.Pos) int { return g.set.PositionFor(at, false).Line }

// explained reports a comment on the lines of a statement or on the one
// before it.
func (g *goCode) explained(n ast.Node) bool {
	if g.commented == nil {
		g.commented = map[int]bool{}
		for _, of := range g.file.Comments {
			for _, c := range of.List {
				if !strings.ContainsFunc(strings.Trim(c.Text, "/*"), unicode.IsLetter) {
					continue
				}
				for l := g.line(c.Pos()); l <= g.line(c.End()); l++ {
					g.commented[l] = true
				}
			}
		}
	}
	first, last := g.line(n.Pos()), g.line(n.End())
	return g.commented[first-1] || g.commented[first] || g.commented[last]
}

// goCodePath is a name and the fields after it as they are written, "s.mu",
// and "" for anything else.
func goCodePath(e ast.Expr) string {
	var parts []string
	for range 8 {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			parts = append(parts, x.Name)
			for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
				parts[i], parts[j] = parts[j], parts[i]
			}
			return strings.Join(parts, ".")
		case *ast.SelectorExpr:
			parts = append(parts, x.Sel.Name)
			e = x.X
		default:
			return ""
		}
	}
	return ""
}

// goCodeWords are the words a name is made of, in small letters: "newAPIKey2"
// is new, api, key2.
func goCodeWords(name string) []string {
	var words []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = nil
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			continue
		case unicode.IsUpper(r) && i > 0 && (!unicode.IsUpper(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])):
			flush()
		}
		word = append(word, r)
	}
	flush()
	return words
}
