package checks

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The ways a route comes into a server written in Go, other than a method of a
// router called with an address. Those that are not read say so in Open or in
// Hands: a call with no route is then for a person.

// given is a router, or what makes one, that gets all below an address. Of the
// project's own the routes are read where they are.
func (g *contractsGo) given(e ast.Expr) {
	switch e := e.(type) {
	case *ast.FuncLit:
		return
	case *ast.Ident:
		if contractsGoServer.MatchString(e.Name) {
			return
		}
	case *ast.CallExpr:
		if _, ok := e.Fun.(*ast.Ident); ok {
			return // a function of this package
		}
		if f, ok := e.Fun.(*ast.SelectorExpr); ok && g.isPackage(f.X) {
			g.facts.Hands = append(g.facts.Hands, g.imports[f.X.(*ast.Ident).Name])
			return
		}
	case *ast.SelectorExpr:
		if g.isPackage(e.X) {
			g.facts.Hands = append(g.facts.Hands, g.imports[e.X.(*ast.Ident).Name])
			return
		}
	}
	g.facts.Open = true
}

// wrapped is something every request goes through. A library's may answer
// some by itself.
func (g *contractsGo) wrapped(e ast.Expr) {
	g.f.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BasicLit:
			g.facts.Open = g.facts.Open || g.isPath(n)
		case *ast.SelectorExpr:
			if g.isPackage(n.X) && !contractsGoHarmless(g.imports[n.X.(*ast.Ident).Name], n.Sel.Name) {
				g.facts.Hands = append(g.facts.Hands, g.imports[n.X.(*ast.Ident).Name])
			}
		}
		return true
	})
}

// answers is all of a server: its routes are read where they are, but for one
// a library made.
func (g *contractsGo) answers(e ast.Expr) {
	made, ok := e.(*ast.CallExpr)
	if !ok {
		return
	}
	f, ok := made.Fun.(*ast.SelectorExpr)
	if !ok || !g.isPackage(f.X) {
		return
	}
	of := g.imports[f.X.(*ast.Ident).Name]
	if !contractsGoStandard(of) && !contractsGoHarmless(of, f.Sel.Name) {
		g.facts.Hands = append(g.facts.Hands, of)
	}
	for _, a := range made.Args {
		g.answers(a)
	}
}

// hands notes the packages a router is handed to: they may give it routes. A
// name is a router's by its type or by what made it, in the function it is in:
// r is the router here and the request there.
func (g *contractsGo) hands(of *ast.FuncType, body *ast.BlockStmt, routers map[string]bool) {
	if body == nil {
		return
	}
	routers = maps.Clone(routers)
	for _, p := range of.Params.List {
		kind := p.Type
		if star, ok := kind.(*ast.StarExpr); ok {
			kind = star.X
		}
		is := contractsGoTypes.MatchString(contractsGoLast(kind))
		for _, name := range p.Names {
			routers[name.Name] = is
		}
	}
	g.f.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			g.hands(n.Type, n.Body, routers)
			return false
		case *ast.AssignStmt:
			for i, to := range n.Lhs {
				name, ok := to.(*ast.Ident)
				if !ok || len(n.Rhs) != len(n.Lhs) {
					continue
				}
				if made, ok := n.Rhs[i].(*ast.CallExpr); ok && contractsGoMakes.MatchString(contractsGoLast(made.Fun)) {
					routers[name.Name] = contractsGoServer.MatchString(name.Name)
				}
			}
		case *ast.CallExpr:
			f, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || !g.isPackage(f.X) {
				return true
			}
			pkg := g.imports[f.X.(*ast.Ident).Name]
			if contractsGoStandard(pkg) || contractsGoHarmless(pkg, f.Sel.Name) {
				return true
			}
			for _, a := range n.Args {
				name, isName := a.(*ast.Ident)
				field, isField := a.(*ast.SelectorExpr)
				if isName && routers[name.Name] || isField && !g.isPackage(field.X) && contractsGoRoutes.MatchString(field.Sel.Name) {
					g.facts.Hands = append(g.facts.Hands, pkg)
				}
			}
		}
		return true
	})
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
			continue
		}
		switch contractsGoLast(kv.Key) {
		case "Addr":
			g.facts.Listens = append(g.facts.Listens, g.name(kv.Value))
		case "Handler":
			g.answers(kv.Value)
		}
	}
}

// contractsGoHarmless reports what a library puts around a router that gives
// it no route.
func contractsGoHarmless(pkg, name string) bool {
	return (contractsGoWraps.MatchString(pkg) || contractsGoKnown.MatchString(pkg)) && !contractsGoGives.MatchString(name)
}

// contractsGoStandard reports a package of the standard library that gives a
// router nothing.
func contractsGoStandard(pkg string) bool {
	return pkg == "net/http" || pkg == "fmt" || pkg == "log" || pkg == "context" || pkg == "errors" || pkg == "reflect"
}

func (g *contractsGo) isPackage(e ast.Expr) bool {
	x, ok := e.(*ast.Ident)
	return ok && g.imports[x.Name] != ""
}

// isPath reports a text that starts like an address.
func (g *contractsGo) isPath(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && len(lit.Value) > 2 && lit.Value[1] == '/'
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

// contractsGoPath reports the path of a request.
func contractsGoPath(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.SelectorExpr)
	return s.Sel.Name == "RequestURI" || ok && s.Sel.Name == "Path" && x.Sel.Name == "URL"
}

// isKnown reports a text one can read, or the name of a constant.
func (g *contractsGo) isKnown(e ast.Expr) bool {
	name := g.name(e)
	return len(name) > 0 && !slices.Contains(name, contractsPart{})
}

// compared notes the path of a request that is held against a known one: the
// text it is held against stands as a name.
func (g *contractsGo) compared(path, with ast.Expr) {
	if contractsGoPath(path) && g.isKnown(with) {
		g.used[path] = true
	}
}

// path is a call that is given the path of a request.
func (g *contractsGo) path(what, on string, n *ast.CallExpr) {
	for i, a := range n.Args {
		if !contractsGoPath(a) {
			continue
		}
		switch {
		case contractsGoLog.MatchString(on):
			g.used[a] = true
		case on == "strings" && (what == "HasPrefix" || what == "TrimPrefix" || what == "CutPrefix") && i == 0 && len(n.Args) == 2 && g.isKnown(n.Args[1]):
			g.used[a] = true
			// All that starts so.
			g.facts.Named = append(g.facts.Named, append(slices.Clip(g.name(n.Args[1])), contractsPart{Lit: "/"}))
		}
	}
}
