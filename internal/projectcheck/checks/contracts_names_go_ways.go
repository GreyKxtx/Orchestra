package checks

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// names counts what a name is made as in the file. A constant is known by its
// name only when nothing nearer can have it.
func (g *contractsGo) names(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl:
		if n.Recv != nil {
			for _, f := range n.Recv.List {
				for _, name := range f.Names {
					g.bound[name.Name]++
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
					g.bound[name.Name]++
				}
			}
		}
	case *ast.AssignStmt:
		for _, to := range n.Lhs {
			if name, ok := to.(*ast.Ident); ok {
				g.bound[name.Name]++
			}
		}
	case *ast.RangeStmt:
		for _, to := range []ast.Expr{n.Key, n.Value} {
			if name, ok := to.(*ast.Ident); ok {
				g.bound[name.Name]++
			}
		}
	case *ast.GenDecl:
		for _, s := range n.Specs {
			spec, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range spec.Names {
				if n.Tok == token.CONST {
					g.consts[name.Name]++
				} else {
					g.bound[name.Name]++
				}
			}
		}
	}
	return true
}

// below notes the address a router is put below.
func (g *contractsGo) below(name ast.Expr) {
	g.spend(name)
	g.facts.Below = append(g.facts.Below, g.name(name))
}

// contractsGoFiles are the names of what answers all below an address.
var contractsGoFiles = regexp.MustCompile(`^(?:Static\w*|FileServer\w*|Profiler|\w*ReverseProxy)$`)

// isFiles reports what answers all below an address, as files do.
func (g *contractsGo) isFiles(e ast.Expr) (is bool) {
	g.f.Inspect(e, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		is = is || ok && contractsGoFiles.MatchString(id.Name)
		return !is
	})
	return is
}

// under notes an address all below which is answered.
func (g *contractsGo) under(name ast.Expr) {
	g.spend(name)
	g.facts.Under = append(g.facts.Under, g.name(name))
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
