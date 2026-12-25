package apidiff

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

var (
	methodName = regexp.MustCompile(`^Method[A-Z0-9_]`)
	aHandler   = regexp.MustCompile(`(?i)(?:handler|handlerfunc|method|func)$`)
	verbs      = map[string]string{"GET": "GET", "Get": "GET", "POST": "POST", "Post": "POST", "PUT": "PUT", "Put": "PUT", "PATCH": "PATCH", "Patch": "PATCH",
		"DELETE": "DELETE", "Delete": "DELETE", "HEAD": "HEAD", "Head": "HEAD", "OPTIONS": "OPTIONS", "Options": "OPTIONS",
		"Handle": "", "HandleFunc": "", "Any": "", "All": ""}
	ownTypes = map[string]bool{"any": true, "bool": true, "byte": true, "complex128": true, "complex64": true, "error": true, "float32": true, "float64": true,
		"int": true, "int16": true, "int32": true, "int64": true, "int8": true, "rune": true, "string": true, "uint": true, "uint16": true, "uint32": true,
		"uint64": true, "uint8": true, "uintptr": true}
)

type goFile struct {
	*builder
	fset *token.FileSet
	src  []byte
	used map[*ast.BasicLit]bool // texts that are a method or a route
}

func (b *builder) golang(src []byte) string {
	g := goFile{b, token.NewFileSet(), src, map[*ast.BasicLit]bool{}}
	file, err := parser.ParseFile(g.fset, b.file, src, parser.SkipObjectResolution)
	if err != nil || file == nil {
		return whyBroken
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil || !b.spend(1) {
			return false
		}
		switch n := n.(type) {
		case *ast.TypeSpec:
			b.s.types[key(JSON, n.Name.Name)] = true
			g.fields(n.Name.Name, n.Type)
		case *ast.GenDecl:
			if n.Tok == token.CONST || n.Tok == token.VAR {
				g.constants(n)
			}
		case *ast.CompositeLit:
			if m, ok := n.Type.(*ast.MapType); ok && isHandler(m.Value) {
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						g.method(kv.Key)
					}
				}
			}
		case *ast.SwitchStmt:
			if strings.EqualFold(named(n.Tag), "method") {
				for _, s := range n.Body.List {
					if c, ok := s.(*ast.CaseClause); ok {
						for _, e := range c.List {
							g.method(e)
						}
					}
				}
			}
		case *ast.CallExpr:
			g.route(n)
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.BasicLit); ok && s.Kind == token.STRING && !g.used[s] {
			if text := unquote(s); len(text) <= longName && !strings.ContainsAny(text, " \n") {
				if strings.HasPrefix(text, "/") {
					text = plainPath(text)
				}
				b.s.loose[text] = true
			}
		}
		return b.left > 0
	})
	return ""
}

func unquote(s *ast.BasicLit) string {
	text, err := strconv.Unquote(s.Value)
	if err != nil {
		return ""
	}
	return text
}

func (g *goFile) line(n ast.Node) int { return g.fset.Position(n.Pos()).Line }

// named is the last name of an expression, "" when it has none.
func named(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.StarExpr:
		return named(e.X)
	case *ast.IndexExpr:
		return named(e.X)
	case *ast.IndexListExpr:
		return named(e.X)
	}
	return ""
}

func isHandler(e ast.Expr) bool {
	if _, ok := e.(*ast.FuncType); ok {
		return true
	}
	return aHandler.MatchString(named(e))
}

// inside is the type of the parts of a list, a map or a pointer.
func inside(e ast.Expr) ast.Expr {
	for range mostDeep {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.ArrayType:
			e = t.Elt
		case *ast.MapType:
			e = t.Value
		default:
			return e
		}
	}
	return e
}

// fields takes the fields of a type; prefix is its name, or that of the field
// that has it. A prefix is never longer than longName, which bounds the depth.
func (g *goFile) fields(prefix string, e ast.Expr) {
	e = inside(e)
	s, ok := e.(*ast.StructType)
	if !ok {
		if name := named(e); name != "" && !ownTypes[name] {
			g.link(JSON, prefix, name)
		}
		return
	}
	if s.Fields == nil {
		return
	}
	for _, f := range s.Fields.List {
		if !g.spend(1) {
			return
		}
		tag, tagged := "", false
		if f.Tag != nil {
			tag, tagged = reflect.StructTag(unquote(f.Tag)).Lookup("json")
		}
		if tag == "-" {
			continue
		}
		tag, _, _ = strings.Cut(tag, ",")
		if len(f.Names) == 0 {
			if tag != "" {
				if g.add(JSON, prefix+"."+tag, g.line(f)) {
					g.fields(prefix+"."+tag, f.Type)
				}
			} else if name := named(f.Type); name != "" {
				g.link(JSON, prefix, name) // its fields are fields of this one
			}
			continue
		}
		for _, n := range f.Names {
			if !n.IsExported() {
				continue
			}
			name := prefix + "." + n.Name
			if tag != "" {
				name = prefix + "." + tag
			}
			if !tagged {
				if !g.fits(name) {
					return
				}
				g.s.quiet[key(JSON, name)] = true
			} else if !g.add(JSON, name, g.line(f)) {
				return
			}
			g.fields(name, f.Type)
			if tag != "" {
				break // the others have the same name
			}
		}
	}
}

func (g *goFile) constants(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok || len(v.Names) != len(v.Values) {
			continue
		}
		for i, name := range v.Names {
			lit, isText := v.Values[i].(*ast.BasicLit)
			isText = isText && lit.Kind == token.STRING
			if d.Tok == token.CONST && isText && methodName.MatchString(name.Name) {
				g.method(lit)
			}
			from, to := g.fset.Position(v.Values[i].Pos()).Offset, g.fset.Position(v.Values[i].End()).Offset
			if from < to && to <= len(g.src) && to-from <= longName {
				value := string(g.src[from:to])
				if isText {
					value = unquote(lit)
				}
				g.number(name.Name, value)
			}
		}
	}
}

func (g *goFile) method(e ast.Expr) {
	if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING && !g.used[lit] {
		if name := unquote(lit); name != "" && !verbNames[name] {
			g.used[lit] = true
			g.add(Method, name, g.line(lit))
		}
	}
}

// verbNames are the methods of HTTP itself: "switch r.Method" asks for them.
var verbNames = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true, "TRACE": true, "CONNECT": true}

func (g *goFile) route(c *ast.CallExpr) {
	f, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || len(c.Args) < 2 {
		return
	}
	verb, ok := verbs[f.Sel.Name]
	lit, isText := c.Args[0].(*ast.BasicLit)
	if !ok || !isText || lit.Kind != token.STRING {
		return
	}
	path := unquote(lit)
	if m := aVerb.FindStringSubmatch(path); m != nil && verb == "" {
		verb, path = m[1], m[2]
	}
	if strings.HasPrefix(path, "/") {
		g.used[lit] = true
		g.addRoute(verb, path, g.line(lit))
	}
}
