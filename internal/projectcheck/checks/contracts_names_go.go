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
	// contractsGoFirst takes the method of HTTP before the address.
	contractsGoFirst   = map[string]bool{"Handle": true, "HandleFunc": true, "Handler": true, "HandlerFunc": true, "Add": true, "Method": true, "MethodFunc": true, "HandlePath": true, "Match": true}
	contractsGoMethods = regexp.MustCompile(`^[A-Z]+(?:, ?[A-Z]+)*$`)
	contractsGoSender  = map[string]bool{"call": true, "request": true, "send": true, "notify": true, "invoke": true, "sendrequest": true, "sendnotification": true}
)

type contractsGo struct {
	f       *rules.File
	set     *token.FileSet
	facts   *contractsFacts
	imports map[string]string
	symbol  string
	used    map[ast.Node]bool // what is part of a known use
	bound   map[string]int    // how often a name is made here, as anything but a constant
	consts  map[string]int    // and as one
	told    map[string]bool   // constants handed on
}

func contractsReadGo(f *rules.File, facts *contractsFacts) {
	set, file, err := f.Go()
	if err != nil {
		return
	}
	g := &contractsGo{f: f, set: set, facts: facts, imports: map[string]string{}, used: map[ast.Node]bool{},
		bound: map[string]int{}, consts: map[string]int{}, told: map[string]bool{}}
	for _, i := range file.Imports {
		of, _ := strconv.Unquote(i.Path.Value)
		called := contractsGoCalled(of)
		if i.Name != nil {
			called = i.Name.Name
		}
		g.imports[called] = strings.Clone(of)
	}
	f.Inspect(file, g.names)
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			g.symbol = fn.Name.Name
		} else {
			g.symbol = ""
		}
		f.Inspect(d, g.visit)
	}
}

var contractsGoVersion = regexp.MustCompile(`/v\d+$|\.v\d+$`)

// contractsGoCalled is what a package calls itself, as a rule.
func contractsGoCalled(pkg string) string {
	pkg = contractsGoVersion.ReplaceAllString(pkg, "")
	return pkg[strings.LastIndex(pkg, "/")+1:]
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
					g.use(contractsHears, name)
				}
			}
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL && contractsGoTag.MatchString(contractsGoLast(n.X)) {
			g.use(contractsHears, n.Y)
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
	case *ast.Ident: // and one of this file may be an address
		if g.consts[n.Name] == 1 && g.bound[n.Name] == 0 && !g.used[n] && !g.told[n.Name] {
			g.told[n.Name] = true
			g.facts.Handed = append(g.facts.Handed, g.name(n))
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
		if !ok {
			continue
		}
		for _, name := range spec.Names {
			g.used[name] = true
		}
		if len(spec.Values) != len(spec.Names) {
			continue
		}
		for i, v := range spec.Values {
			name, called := g.name(v), spec.Names[i].Name
			if len(name) == 1 && name[0] == (contractsPart{}) || g.bound[called] > 0 || g.consts[called] > 1 {
				continue // nothing, or nobody can tell which of that name is meant
			}
			g.spend(v)
			g.facts.Consts = append(g.facts.Consts, contractsConst{Name: called, Value: name, Line: g.set.Position(spec.Pos()).Line, Local: g.symbol != ""})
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
	last := len(args) > 0 && contractsGoHandles(args[len(args)-1])
	web := g.imports[on] == "net/http" && g.bound[on] == 0
	switch {
	case web && (what == "Get" || what == "Post" || what == "Head" || what == "PostForm") && len(args) > 0:
		g.use(contractsCalls, args[0])
	case web && what == "NewRequest" && len(args) == 3:
		g.use(contractsCalls, args[1])
	case web && what == "NewRequestWithContext" && len(args) == 4:
		g.use(contractsCalls, args[2])
	case what == "HasPrefix" && len(args) == 2 && contractsGoTag.MatchString(contractsGoLast(args[0])):
		g.facts.Uses = append(g.facts.Uses, contractsStart(g.name(args[1]), g.set.Position(n.Pos()).Line))
	case contractsGoRouter[what] && contractsGoClient.MatchString(on) && len(args) > 0:
		g.use(contractsCalls, args[0])
	case contractsGoFirst[what] && len(args) > 2 && last && (g.isMethod(args[0]) || !g.isPath(args[0]) && !contractsGoContext(args[0])):
		g.route(args[1])
	case contractsGoRouter[what] && len(args) > 1 && last && !contractsGoContext(args[0]):
		g.route(args[0])
	case contractsGoHandler[what] && len(args) > 1 && last && !contractsGoContext(args[0]):
		g.use(contractsHandles, args[0])
		g.facts.Uses[len(g.facts.Uses)-1].Web = what == "HandleFunc" || what == "Handle"
	case what == "Path" && len(args) == 1 && g.isPath(args[0]):
		g.route(args[0])
	case what == "PathPrefix" && len(args) == 1:
		g.below(args[0])
	case (what == "Route" || what == "Group") && len(args) > 0:
		g.below(args[0])
	case what == "Mount" && len(args) > 0:
		g.below(args[0])
		if g.isFiles(args[len(args)-1]) {
			g.under(args[0])
		}
	case (what == "Handler" || what == "HandlerFunc") && len(args) == 1:
		if f, ok := n.Fun.(*ast.SelectorExpr); ok && contractsGoLast(f.X) == "PathPrefix" {
			if at, ok := f.X.(*ast.CallExpr); ok && len(at.Args) == 1 && g.isFiles(args[0]) { // PathPrefix("/x").Handler(files)
				g.under(at.Args[0])
			}
		}
	case len(args) > 1 && g.isPath(args[0]) && contractsGoFiles.MatchString(what):
		g.under(args[0])
	case contractsGoSender[strings.ToLower(what)]:
		// The context comes first, and then the name.
		for _, a := range args[:min(2, len(args))] {
			if name := g.name(a); len(name) > 0 && (name[0].Lit != "" || name[0].Ref != "" && !contractsGoContext(a)) {
				g.use(contractsSends, a)
				return
			}
		}
	}
}

func (g *contractsGo) route(name ast.Expr) {
	g.use(contractsRoutes, name)
	if lit, ok := name.(*ast.BasicLit); ok && lit.Value == `""` {
		g.facts.Uses[len(g.facts.Uses)-1].Name = contractsName{{Lit: "/"}} // the top of a group
	}
}

// contractsGoHandles reports what may be a handler: all that is no plain
// value.
func contractsGoHandles(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return contractsGoHandles(e.X)
	case *ast.BasicLit, *ast.BinaryExpr:
		return false
	case *ast.UnaryExpr:
		return e.Op == token.AND || e.Op == token.ARROW
	case *ast.Ident:
		return e.Name != "nil" && e.Name != "true" && e.Name != "false"
	}
	return true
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
		if g.bound[e.Name] == 0 && g.consts[e.Name] < 2 {
			return contractsName{{Ref: e.Name, Here: g.consts[e.Name] == 1}}
		}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && g.isPackage(x) {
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
