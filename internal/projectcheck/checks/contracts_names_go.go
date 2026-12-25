package checks

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	contractsGoVerb   = regexp.MustCompile(`%[-+# 0]*[\d*]*(?:\.[\d*]+)?[a-zA-Z]`)
	contractsGoClient = regexp.MustCompile(`(?i)client$`)
	contractsGoTag    = regexp.MustCompile(`(?i)^(?:\w*method|\w*type|kind|action|event|cmd|command|op|topic|msg|message|name)$`)
	contractsGoRouter = map[string]bool{"Get": true, "Post": true, "Put": true, "Patch": true, "Delete": true, "Head": true, "Options": true,
		"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true, "Any": true}
	contractsGoHandler = map[string]bool{"HandleFunc": true, "Handle": true, "Register": true, "RegisterMethod": true, "RegisterHandler": true, "On": true, "OnRequest": true, "OnNotification": true}
	contractsGoSender  = map[string]bool{"call": true, "request": true, "send": true, "notify": true, "invoke": true, "sendrequest": true, "sendnotification": true}
)

type contractsGo struct {
	f       *rules.File
	set     *token.FileSet
	facts   *contractsFacts
	imports map[string]string
	symbol  string
	used    map[ast.Node]bool // texts that are part of a known use
}

func contractsReadGo(f *rules.File, facts *contractsFacts) {
	set, file, err := f.Go()
	if err != nil {
		return
	}
	g := &contractsGo{f: f, set: set, facts: facts, imports: map[string]string{}, used: map[ast.Node]bool{}}
	for _, i := range file.Imports {
		of, _ := strconv.Unquote(i.Path.Value)
		called := of[strings.LastIndex(of, "/")+1:]
		if i.Name != nil {
			called = i.Name.Name
		}
		g.imports[called] = of
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			g.symbol = fn.Name.Name
		} else {
			g.symbol = ""
		}
		f.Inspect(d, g.visit)
	}
}

func (g *contractsGo) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.ImportSpec:
		return false
	case *ast.GenDecl:
		if n.Tok == token.CONST {
			g.constants(n)
		}
	case *ast.CallExpr:
		g.call(n)
	case *ast.CompositeLit:
		if _, ok := n.Type.(*ast.MapType); ok || n.Type == nil {
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok && contractsGoHandles(kv.Value) {
					g.use(contractsHandles, kv.Key)
				}
			}
		}
	case *ast.SwitchStmt:
		if n.Tag != nil && contractsGoTag.MatchString(contractsGoLast(n.Tag)) {
			for _, c := range n.Body.List {
				for _, name := range c.(*ast.CaseClause).List {
					g.use(contractsHandles, name)
				}
			}
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL && contractsGoTag.MatchString(contractsGoLast(n.X)) {
			g.use(contractsHandles, n.Y)
		}
	case *ast.Field:
		if n.Tag != nil {
			g.used[n.Tag] = true
		}
	case *ast.BasicLit:
		if n.Kind == token.STRING && !g.used[n] {
			g.named(n)
		}
	case *ast.SelectorExpr:
		// A constant of another package handed on is a name in use, too.
		if x, ok := n.X.(*ast.Ident); ok && !g.used[n] && g.imports[x.Name] != "" && ast.IsExported(n.Sel.Name) {
			g.facts.Named = append(g.facts.Named, g.name(n))
		}
	}
	return true
}

// named notes a text that looks like a name.
func (g *contractsGo) named(n *ast.BasicLit) {
	name := g.name(n)
	text := ""
	for _, p := range name {
		text += p.Lit + "x"
	}
	if strings.ContainsAny(text, "/.:") && len(text) < 200 && !strings.ContainsAny(text, " \n\t") {
		g.facts.Named = append(g.facts.Named, name)
	}
}

func (g *contractsGo) constants(d *ast.GenDecl) {
	for _, s := range d.Specs {
		spec, ok := s.(*ast.ValueSpec)
		if !ok || len(spec.Values) != len(spec.Names) {
			continue
		}
		for i, v := range spec.Values {
			name := g.name(v)
			if len(name) == 1 && name[0] == (contractsPart{}) {
				continue
			}
			g.spend(v)
			g.facts.Consts = append(g.facts.Consts, contractsConst{Name: spec.Names[i].Name, Value: name, Line: g.set.Position(spec.Pos()).Line})
		}
	}
}

func (g *contractsGo) use(form contractsForm, name ast.Expr) {
	g.spend(name)
	g.facts.Uses = append(g.facts.Uses, contractsUse{Form: form, Name: g.name(name), Line: g.set.Position(name.Pos()).Line, Symbol: g.symbol})
}

// spend takes the texts of a name out of those in no known use.
func (g *contractsGo) spend(name ast.Expr) {
	g.f.Inspect(name, func(n ast.Node) bool { g.used[n] = true; return true })
}

func (g *contractsGo) call(n *ast.CallExpr) {
	what, on := "", ""
	switch f := n.Fun.(type) {
	case *ast.Ident:
		what = f.Name
	case *ast.SelectorExpr:
		what, on = f.Sel.Name, contractsGoLast(f.X)
	case *ast.IndexExpr: // Call[T](…)
		what = contractsGoLast(f.X)
	}
	args := n.Args
	if strings.Contains(what, "ReverseProxy") {
		g.facts.Open = true
	}
	switch {
	case on == "http" && (what == "Get" || what == "Post" || what == "Head" || what == "PostForm") && len(args) > 0:
		g.use(contractsFetches, args[0])
	case on == "http" && what == "NewRequest" && len(args) == 3:
		g.use(contractsFetches, args[1])
	case on == "http" && what == "NewRequestWithContext" && len(args) == 4:
		g.use(contractsFetches, args[2])
	case contractsGoRouter[what] && contractsGoClient.MatchString(on) && len(args) > 0:
		g.use(contractsAsks, args[0])
	case contractsGoRouter[what] && len(args) > 1 && contractsGoHandles(args[len(args)-1]):
		g.use(contractsRoutes, args[0])
	case contractsGoHandler[what] && len(args) > 1 && contractsGoHandles(args[len(args)-1]):
		g.use(contractsHandles, args[0])
		_, variable := args[0].(*ast.Ident) // Handle(ctx, …) and the like
		g.facts.Uses[len(g.facts.Uses)-1].Opens = what == "HandleFunc" || what == "Handle" && !variable
	case (what == "Route" || what == "Group" || what == "Mount" || what == "PathPrefix") && len(args) > 0:
		g.spend(args[0])
	case contractsGoSender[strings.ToLower(what)]:
		// The context comes first, and then the name.
		for _, a := range args[:min(2, len(args))] {
			if name := g.name(a); len(name) > 0 && (name[0].Lit != "" || name[0].Ref != "" && contractsGoLast(a) != "ctx") {
				g.use(contractsSends, a)
				return
			}
		}
	}
}

// contractsGoHandles reports what may be a handler: a function, or what a call
// makes one of.
func contractsGoHandles(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.FuncLit:
		return true
	case *ast.Ident:
		return e.Name != "nil" && e.Name != "true" && e.Name != "false"
	case *ast.SelectorExpr, *ast.CallExpr:
		return true
	}
	return false
}

// contractsGoLast is the last word of a.b.c.
func contractsGoLast(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.CallExpr:
		return contractsGoLast(e.Fun)
	}
	return ""
}

// name reads an expression as a name.
func (g *contractsGo) name(e ast.Expr) contractsName {
	g.f.Checkpoint()
	switch e := e.(type) {
	case *ast.ParenExpr:
		return g.name(e.X)
	case *ast.BasicLit:
		if text, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING && text != "" {
			return contractsName{{Lit: strings.Clone(text)}}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return append(g.name(e.X), g.name(e.Y)...)
		}
	case *ast.Ident:
		return contractsName{{Ref: e.Name}}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && g.imports[x.Name] != "" {
			return contractsName{{Pkg: g.imports[x.Name], Ref: e.Sel.Name}}
		}
	case *ast.CallExpr:
		if contractsGoLast(e.Fun) != "Sprintf" || len(e.Args) == 0 {
			break
		}
		format := g.name(e.Args[0])
		if len(format) != 1 || format[0].Lit == "" {
			break
		}
		var out contractsName
		text, done := format[0].Lit, 0
		for i, at := range contractsGoVerb.FindAllStringIndex(text, -1) {
			if at[0] > done {
				out = append(out, contractsPart{Lit: text[done:at[0]]})
			}
			if done = at[1]; i+1 < len(e.Args) {
				out = append(out, g.name(e.Args[i+1])...)
			} else {
				out = append(out, contractsPart{})
			}
		}
		if done < len(text) {
			out = append(out, contractsPart{Lit: text[done:]})
		}
		return out
	}
	return contractsName{{}}
}
