package checks

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// How it is shown that a file of Go has no way to answer an address but the
// routes that were read. What is not shown says so in Open.

// names counts what a name is made as in the file. A constant is known by its
// name only when nothing nearer can have it.
func (g *contractsGo) names(n ast.Node) bool {
	bind := func(name *ast.Ident, router bool) {
		g.bound[name.Name]++
		if router {
			g.routers[name.Name]++
		}
	}
	switch n := n.(type) {
	case *ast.FuncDecl:
		if n.Recv != nil {
			for _, f := range n.Recv.List {
				for _, name := range f.Names {
					bind(name, false)
				}
			}
		}
	case *ast.FuncType:
		for _, of := range []*ast.FieldList{n.Params, n.Results} {
			if of == nil {
				continue
			}
			for _, f := range of.List {
				for _, name := range f.Names {
					bind(name, g.isRouterType(f.Type))
					if g.isRequest(f.Type) {
						g.others[name.Name]++
					}
				}
			}
		}
	case *ast.AssignStmt:
		for i, to := range n.Lhs {
			if name, ok := to.(*ast.Ident); ok {
				bind(name, len(n.Lhs) == len(n.Rhs) && g.isRouter(n.Rhs[i]))
			}
		}
	case *ast.RangeStmt:
		for _, to := range []ast.Expr{n.Key, n.Value} {
			if name, ok := to.(*ast.Ident); ok {
				bind(name, false)
			}
		}
	case *ast.GenDecl:
		for _, s := range n.Specs {
			spec, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range spec.Names {
				if n.Tok == token.CONST {
					g.consts[name.Name]++
				} else {
					bind(name, spec.Type != nil && g.isRouterType(spec.Type) || len(spec.Values) == len(spec.Names) && g.isRouter(spec.Values[i]))
				}
			}
		}
	}
	return true
}

// isRequest reports the type of a request or of its answer.
func (g *contractsGo) isRequest(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	s, ok := e.(*ast.SelectorExpr)
	return ok && g.isPackage(s.X) && g.imports[contractsGoLast(s.X)] == "net/http" && (s.Sel.Name == "Request" || s.Sel.Name == "ResponseWriter")
}

func (g *contractsGo) isRouterType(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	s, ok := e.(*ast.SelectorExpr)
	return ok && g.isPackage(s.X) && contractsGoKnown.MatchString(g.imports[contractsGoLast(s.X)]) && contractsGoTypes.MatchString(s.Sel.Name)
}

// isRouter reports a router that is read: one a known library makes, or that
// bears the name of one.
func (g *contractsGo) isRouter(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return g.routers[e.Name] > 0 && g.routers[e.Name] == g.bound[e.Name]
	case *ast.SelectorExpr:
		if g.isPackage(e.X) {
			return g.imports[contractsGoLast(e.X)] == "net/http" && e.Sel.Name == "DefaultServeMux"
		}
		return contractsGoMuxes.MatchString(e.Sel.Name)
	case *ast.CallExpr:
		s, ok := e.Fun.(*ast.SelectorExpr)
		return ok && g.isPackage(s.X) && contractsGoKnown.MatchString(g.imports[contractsGoLast(s.X)]) && contractsGoMakes.MatchString(s.Sel.Name)
	}
	return false
}

// answers is what answers for a whole server, or for all below an address: a
// router, or nobody can tell what. Without one a server has the default mux.
func (g *contractsGo) answers(e ast.Expr, server bool) {
	name, ok := e.(*ast.Ident)
	if !(ok && server && name.Name == "nil") && !g.isRouter(e) {
		g.facts.Open = true
	}
}

// below notes the address a router is put below.
func (g *contractsGo) below(name ast.Expr) {
	g.spend(name)
	g.facts.Below = append(g.facts.Below, g.name(name))
}

// server reads the settings of one: where it listens and what answers.
func (g *contractsGo) server(n *ast.CompositeLit) {
	for _, e := range n.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			g.facts.Open = true
			continue
		}
		switch contractsGoLast(kv.Key) {
		case "Addr":
			if s, ok := n.Type.(*ast.SelectorExpr); !ok || !g.isPackage(s.X) || g.imports[contractsGoLast(s.X)] != "net/http" {
				continue // of another kind
			}
			g.facts.Listens = append(g.facts.Listens, g.name(kv.Value))
		case "Handler":
			g.answers(kv.Value, true)
		}
	}
}

// asked is a word of something. The address of a request may be looked at by
// hand, unless it is asked for what is no path.
func (g *contractsGo) asked(n *ast.SelectorExpr) {
	if g.isPackage(n.X) {
		g.facts.Open = g.facts.Open || contractsGoGives.MatchString(n.Sel.Name) ||
			contractsGoMiddles.MatchString(g.imports[contractsGoLast(n.X)]) && !contractsGoMiddle.MatchString(n.Sel.Name)
		return
	}
	switch n.Sel.Name {
	case "Query", "RawQuery", "Host", "Scheme":
		g.used[n.X] = true
	case "URL", "RequestURI":
		g.facts.Open = g.facts.Open || !g.used[n]
	}
}

// unread is a call nothing is known of. With an address and what may be a
// handler it is a route in a way of its own, and so it is with what may be an
// address when a router is told. The standard library has none but in
// net/http.
func (g *contractsGo) unread(n *ast.CallExpr, args []ast.Expr) {
	if f, ok := n.Fun.(*ast.SelectorExpr); ok {
		if g.isPackage(f.X) {
			of := g.imports[contractsGoLast(f.X)]
			if first, _, _ := strings.Cut(of, "/"); !strings.Contains(first, ".") && of != "net/http" {
				return
			}
		} else if contractsGoGives.MatchString(f.Sel.Name) || !contractsGoHarmless[f.Sel.Name] && g.mayRoute(f.X) &&
			slices.ContainsFunc(args, func(e ast.Expr) bool { return g.isPath(e) || contractsGoHandles(e) && !contractsGoContext(e) }) {
			g.facts.Open = true
			return
		}
	}
	g.facts.Open = g.facts.Open || g.pairs(args)
}

// mayRoute reports what may be a router: one that is read, or a thing that is
// called like one and is not seen to be something else.
func (g *contractsGo) mayRoute(e ast.Expr) bool {
	if name, ok := e.(*ast.Ident); ok && g.others[name.Name] > 0 && g.others[name.Name] == g.bound[name.Name] {
		return false
	}
	return g.isRouter(e) || contractsGoServer.MatchString(contractsGoLast(e))
}

// table is a list of things. One that has an address and a handler is a route
// somebody makes out of it.
func (g *contractsGo) table(n *ast.CompositeLit) {
	of := make([]ast.Expr, 0, len(n.Elts))
	for _, e := range n.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		of = append(of, e)
	}
	g.facts.Open = g.facts.Open || g.pairs(of)
}

// pairs reports an address with what may be a handler beside it.
func (g *contractsGo) pairs(of []ast.Expr) bool {
	return slices.ContainsFunc(of, g.isPath) && slices.ContainsFunc(of, func(e ast.Expr) bool { return contractsGoHandles(e) && !contractsGoContext(e) })
}

func (g *contractsGo) isPackage(e ast.Expr) bool {
	x, ok := e.(*ast.Ident)
	return ok && g.imports[x.Name] != "" && g.bound[x.Name] == 0
}

// isPath reports a text that starts like an address, or like a method and one.
func (g *contractsGo) isPath(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	text, err := strconv.Unquote(lit.Value)
	return err == nil && strings.HasPrefix(contractsVerb.ReplaceAllString(text, ""), "/")
}

// isMethod reports a method of HTTP, or a list of them.
func (g *contractsGo) isMethod(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(e.Value)
		return err == nil && contractsGoMethods.MatchString(text)
	case *ast.SelectorExpr:
		return strings.HasPrefix(e.Sel.Name, "Method") && g.isPackage(e.X)
	case *ast.CompositeLit:
		return len(e.Elts) > 0 && !slices.ContainsFunc(e.Elts, func(e ast.Expr) bool { return !g.isMethod(e) })
	}
	return false
}

// contractsGoContext reports a context: what it is given to is asked for
// something, and is told no route.
func contractsGoContext(e ast.Expr) bool {
	switch contractsGoLast(e) {
	case "ctx", "Context", "Background", "TODO":
		return true
	}
	return false
}
