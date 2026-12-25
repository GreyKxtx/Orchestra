package apidiff

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

// A call of Go code is a route only when it is known, from its file alone, that
// it is made on a router. That is one of a library that is known here: made
// there, given with its type, held by a type of the file, or a group of
// another. What looks like a route and is called on something else is said to
// be unread, for the name of a method alone tells nothing: clients and caches
// have a Get and a Delete too.

// library is what is known of a package that serves routes.
type library struct {
	name  string // of the package
	types map[string]bool
	makes map[string]bool // functions and variables that give a router
}

var libraries = map[string]library{
	"net/http":                            {"http", setOf("ServeMux"), setOf("NewServeMux DefaultServeMux")},
	"github.com/go-chi/chi":               {"chi", setOf("Router Mux"), setOf("NewRouter NewMux")},
	"github.com/gin-gonic/gin":            {"gin", setOf("Engine RouterGroup IRouter IRoutes"), setOf("New Default")},
	"github.com/labstack/echo":            {"echo", setOf("Echo Group"), setOf("New")},
	"github.com/gorilla/mux":              {"mux", setOf("Router Route"), setOf("NewRouter")},
	"github.com/gofiber/fiber":            {"fiber", setOf("App Group Router"), setOf("New")},
	"github.com/julienschmidt/httprouter": {"httprouter", setOf("Router"), setOf("New")},
	"github.com/fasthttp/router":          {"router", setOf("Router Group"), setOf("New")},
}

var (
	majorAt = regexp.MustCompile(`/v\d+$`)
	// derived are the methods of a router that give one again.
	derived = setOf("Group With Route PathPrefix Subrouter Host Methods Schemes Queries Headers Name StrictSlash UseEncodedPath SkipClean MatcherFunc NewRoute Path Use")
	// verbFirst are those that take the verb before the path.
	verbFirst    = setOf("Handle Add Method MethodFunc Handler HandlerFunc")
	likeRouter   = regexp.MustCompile(`(?i)^(?:r|e|g|m|app|api|mux|srv|server|routes?|group|v\d+|\w*(?:router|mux|group|engine))$`)
	keepsThings  = regexp.MustCompile(`(?i)client|cache|store|storage|db|database|req|resp|request|response|ctx|context|conn|session|header|params|values|config|registry|map$`)
	whyWhoServes = "it has calls that look like routes, but on what they are made cannot be told from it"
)

// what is known of a value.
type known struct {
	router bool
	other  bool   // it is surely none
	named  string // the type, of this file or of a package that is not known
}

type binding struct {
	name string
	had  known
	was  bool
}

// scope reads the routes of a file. The names that are known where the reading
// is stand in vars; undo takes back those of a block at its end.
type scope struct {
	*goFile
	imports map[string]string
	types   map[string]ast.Expr
	fields  map[string]map[string]ast.Expr
	gives   map[string]ast.Expr // functions → the type of their result
	routers map[string]bool     // types of the file; false while it is worked out
	vars    map[string]known
	undo    []binding
	begins  []int // of the blocks in undo, -1 for nodes that are none
	library bool  // one is imported that serves routes and little else
	said    bool
}

// mostSteps bounds how far one value is followed.
const mostSteps = 30

func (g *goFile) routes(file *ast.File) {
	s := scope{goFile: g, imports: map[string]string{}, types: map[string]ast.Expr{}, fields: map[string]map[string]ast.Expr{},
		gives: map[string]ast.Expr{}, routers: map[string]bool{}, vars: map[string]known{}}
	for _, i := range file.Imports {
		at := majorAt.ReplaceAllString(unquote(i.Path), "")
		name := at[strings.LastIndexByte(at, '/')+1:]
		if l, ok := libraries[at]; ok {
			name = l.name
			s.library = s.library || at != "net/http"
		}
		if i.Name != nil {
			name = i.Name.Name
		}
		s.imports[name] = at
	}
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok && f.Recv == nil && f.Type.Results != nil && len(f.Type.Results.List) > 0 {
			s.gives[f.Name.Name] = f.Type.Results.List[0].Type
		}
		if d, ok := d.(*ast.GenDecl); ok && d.Tok == token.TYPE {
			for _, one := range d.Specs {
				s.declare(one.(*ast.TypeSpec))
			}
		}
	}
	for _, d := range file.Decls {
		if d, ok := d.(*ast.GenDecl); ok && d.Tok == token.VAR {
			for _, one := range d.Specs {
				s.variables(one.(*ast.ValueSpec))
			}
		}
	}
	s.undo = nil // those hold to the end
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			s.leave()
			return false
		}
		if !g.spend(1) {
			return false
		}
		s.enter(n)
		return true
	})
}

func (s *scope) declare(t *ast.TypeSpec) {
	s.types[t.Name.Name] = t.Type
	of, ok := t.Type.(*ast.StructType)
	if !ok || of.Fields == nil {
		return
	}
	fields := map[string]ast.Expr{}
	for _, f := range of.Fields.List {
		for _, n := range f.Names {
			fields[n.Name] = f.Type
		}
		if len(f.Names) == 0 {
			fields[named(f.Type)] = f.Type
		}
	}
	s.fields[t.Name.Name] = fields
}

func (s *scope) enter(n ast.Node) {
	begins := -1
	switch n := n.(type) {
	case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.CaseClause, *ast.CommClause:
		begins = len(s.undo)
	case *ast.RangeStmt:
		begins = len(s.undo)
		for _, e := range []ast.Expr{n.Key, n.Value} {
			if id, ok := e.(*ast.Ident); ok {
				s.bind(id.Name, known{})
			}
		}
	case *ast.FuncDecl:
		begins = len(s.undo)
		s.parameters(n.Recv)
		s.parameters(n.Type.Params)
		s.parameters(n.Type.Results)
	case *ast.FuncLit:
		begins = len(s.undo)
		s.parameters(n.Type.Params)
		s.parameters(n.Type.Results)
	case *ast.DeclStmt:
		if d, ok := n.Decl.(*ast.GenDecl); ok && d.Tok == token.VAR {
			for _, one := range d.Specs {
				s.variables(one.(*ast.ValueSpec))
			}
		}
	case *ast.AssignStmt:
		s.assign(n)
	case *ast.CallExpr:
		s.call(n)
	}
	s.begins = append(s.begins, begins)
}

func (s *scope) leave() {
	at := s.begins[len(s.begins)-1]
	s.begins = s.begins[:len(s.begins)-1]
	if at < 0 {
		return
	}
	for len(s.undo) > at {
		b := s.undo[len(s.undo)-1]
		s.undo = s.undo[:len(s.undo)-1]
		if b.was {
			s.vars[b.name] = b.had
		} else {
			delete(s.vars, b.name)
		}
	}
}

func (s *scope) bind(name string, v known) {
	if name == "_" {
		return
	}
	had, was := s.vars[name]
	s.undo = append(s.undo, binding{name, had, was})
	s.vars[name] = v
}

func (s *scope) parameters(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, f := range list.List {
		v := s.typ(f.Type, 0)
		for _, n := range f.Names {
			s.bind(n.Name, v)
		}
	}
}

func (s *scope) variables(v *ast.ValueSpec) {
	for i, n := range v.Names {
		switch {
		case v.Type != nil:
			s.bind(n.Name, s.typ(v.Type, 0))
		case i < len(v.Values):
			s.bind(n.Name, s.value(v.Values[i], 0))
		default:
			s.bind(n.Name, known{})
		}
	}
}

func (s *scope) assign(a *ast.AssignStmt) {
	values := make([]known, len(a.Lhs))
	for i := range a.Lhs {
		if i < len(a.Rhs) { // the first of several results is what counts
			values[i] = s.value(a.Rhs[i], 0)
		}
	}
	for i, e := range a.Lhs {
		id, ok := e.(*ast.Ident)
		if !ok {
			continue
		}
		if a.Tok == token.DEFINE {
			s.bind(id.Name, values[i])
		} else if had, ok := s.vars[id.Name]; ok && !had.router && !had.other {
			s.vars[id.Name] = values[i] // it lasts as long as the variable
		}
	}
}

// typ tells of a value by its type.
func (s *scope) typ(e ast.Expr, deep int) known {
	for ; deep < mostSteps; deep++ {
		switch t := e.(type) {
		case *ast.ParenExpr:
			e = t.X
		case *ast.StarExpr:
			e = t.X
		case *ast.Ident:
			if _, ok := s.types[t.Name]; ok {
				return known{router: s.holds(t.Name), named: t.Name}
			}
			return known{other: ownTypes[t.Name], named: t.Name}
		case *ast.SelectorExpr:
			p, ok := t.X.(*ast.Ident)
			if !ok {
				return known{}
			}
			if l, ok := libraries[s.imports[p.Name]]; ok {
				return known{router: l.types[t.Sel.Name], other: !l.types[t.Sel.Name]}
			}
			return known{named: t.Sel.Name, other: !likeRouter.MatchString(t.Sel.Name)}
		case *ast.StructType, *ast.InterfaceType:
			return known{}
		default:
			return known{other: true}
		}
	}
	return known{}
}

// holds reports that a type of the file is a router, or has one in it.
func (s *scope) holds(name string) bool {
	if is, ok := s.routers[name]; ok {
		return is
	}
	s.routers[name] = false
	if len(s.routers) > 10_000 || !s.spend(1) {
		return false
	}
	var inside []*ast.Field
	is := false
	switch t := s.types[name].(type) {
	case *ast.StructType:
		inside = t.Fields.List
	case *ast.InterfaceType:
		inside = t.Methods.List
	default:
		is = s.typ(t, 0).router
	}
	for _, f := range inside {
		if is || !s.spend(1) {
			break
		}
		is = len(f.Names) == 0 && s.typ(f.Type, 0).router
	}
	s.routers[name] = is
	return is
}

// value tells of an expression.
func (s *scope) value(e ast.Expr, deep int) known {
	if deep > mostSteps || !s.spend(1) {
		return known{}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return s.value(e.X, deep+1)
	case *ast.StarExpr:
		return s.value(e.X, deep+1)
	case *ast.UnaryExpr:
		return s.value(e.X, deep+1)
	case *ast.CompositeLit:
		if e.Type != nil {
			return s.typ(e.Type, 0)
		}
	case *ast.TypeAssertExpr:
		if e.Type != nil {
			return s.typ(e.Type, 0)
		}
	case *ast.BasicLit, *ast.FuncLit, *ast.BinaryExpr:
		return known{other: true}
	case *ast.Ident:
		return s.vars[e.Name]
	case *ast.SelectorExpr:
		if l, ok := s.of(e); ok {
			return known{router: l.makes[e.Sel.Name]}
		}
		on := s.value(e.X, deep+1)
		if t, ok := s.fields[on.named][e.Sel.Name]; ok {
			return s.typ(t, 0)
		}
	case *ast.CallExpr:
		switch f := e.Fun.(type) {
		case *ast.Ident:
			if f.Name == "new" && len(e.Args) == 1 {
				return s.typ(e.Args[0], 0)
			}
			if t, ok := s.gives[f.Name]; ok {
				return s.typ(t, 0)
			}
		case *ast.SelectorExpr:
			if l, ok := s.of(f); ok {
				return known{router: l.makes[f.Sel.Name], other: !l.makes[f.Sel.Name]}
			}
			if on := s.value(f.X, deep+1); on.router && (derived[f.Sel.Name] || isRoute(f.Sel.Name)) {
				return known{router: true}
			}
		}
	}
	return known{}
}

func isRoute(name string) bool { _, ok := verbs[name]; return ok }

// of is the library a name is taken from.
func (s *scope) of(e *ast.SelectorExpr) (library, bool) {
	p, ok := e.X.(*ast.Ident)
	if !ok {
		return library{}, false
	}
	if _, ok := s.vars[p.Name]; ok {
		return library{}, false
	}
	l, ok := libraries[s.imports[p.Name]]
	return l, ok
}

// handles reports that an argument may be what answers; whole says that a value
// may be, and not a function only.
func handles(e ast.Expr, whole bool) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return handles(e.X, whole)
	case *ast.Ident:
		return e.Name != "nil" && e.Name != "true" && e.Name != "false"
	case *ast.FuncLit, *ast.SelectorExpr, *ast.IndexExpr, *ast.IndexListExpr:
		return true
	case *ast.UnaryExpr:
		return whole && e.Op == token.AND
	case *ast.CompositeLit:
		return whole
	case *ast.CallExpr:
		switch f := e.Fun.(type) {
		case *ast.ArrayType, *ast.MapType:
			return false
		case *ast.SelectorExpr:
			p, ok := f.X.(*ast.Ident)
			return !ok || p.Name != "bytes" && p.Name != "strings" && p.Name != "url"
		}
		return true
	}
	return false
}

// call reads one that may be a route.
func (s *scope) call(c *ast.CallExpr) {
	f, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || len(c.Args) < 2 {
		return
	}
	verb, ok := verbs[f.Sel.Name]
	at, rest := c.Args[0], c.Args[1:]
	if first, isText := at.(*ast.BasicLit); isText && len(rest) > 1 && verbFirst[f.Sel.Name] && verbNames[unquote(first)] {
		verb, ok = unquote(first), true
		at, rest = rest[0], rest[1:]
	}
	lit, isText := at.(*ast.BasicLit)
	if !ok || !isText || lit.Kind != token.STRING {
		return
	}
	path := unquote(lit)
	if m := aVerb.FindStringSubmatch(path); m != nil && verb == "" {
		verb, path = m[1], m[2]
	}
	whole := strings.HasPrefix(f.Sel.Name, "Handle") || f.Sel.Name == "Method"
	if !strings.HasPrefix(path, "/") || !handles(rest[0], whole) && !handles(rest[len(rest)-1], whole) {
		return
	}
	on := s.value(f.X, 0)
	if l, ok := s.of(f); ok {
		on = known{router: l.name == "http" && whole, other: true}
	}
	switch {
	case on.router:
		s.used[lit] = true
		s.addRoute(verb, path, s.line(lit))
	case on.other || !whole && !s.looksLike(f.X, on):
	default:
		if name := strings.TrimSpace(verb + " " + plainPath(path)); s.fits(name) {
			s.s.quiet[key(Route, name)] = true
		}
		if !s.said {
			s.said = true
			// It tells of routes only, and those are kept by their name.
			s.s.Unread = append(s.s.Unread, Gap{File: s.file, Why: whyWhoServes + ", the first in line " + strconv.Itoa(s.line(lit))})
		}
	}
}

// looksLike reports that something may be a router by how it is called.
func (s *scope) looksLike(e ast.Expr, on known) bool {
	name := named(e)
	if c, ok := e.(*ast.CallExpr); ok {
		name = named(c.Fun)
	}
	if keepsThings.MatchString(name) || keepsThings.MatchString(on.named) {
		return false
	}
	return s.library || likeRouter.MatchString(name) || likeRouter.MatchString(on.named)
}
