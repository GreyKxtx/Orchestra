package secreview

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Go has no types here: the parser alone reads it. What a name stands for is
// followed through declarations as they are written, and where that ends, the
// handler of an entry is not known. Files are read one at a time, so what they
// name is kept as a goRef and looked up when all of them were read.

// goCode is what is known of the project's Go declarations, by full name.
type goCode struct {
	values   map[string]goValue  // package variables and constants
	results  map[string][]string // the types of a function's results
	fields   map[string]string   // the type of T.field
	embeds   map[string][]string // the types embedded in T
	web      map[string]bool     // functions that take what a web server gives a handler
	input    map[string]bool     // functions that take a context or bytes, as handlers by name do
	uses     map[string][]goHandler
	pending  []goEntry
	services []goService
	handlers map[string]bool    // functions that take a request and nothing else
	changed  map[string][]piece // package variables that are assigned to, and where
	models   []goModel

	// See routers.go. A router is told by a key.
	mounts     []goMount
	passes     []goMount
	served     []goHandler
	params     map[string][]string // the keys of what a function is given
	returned   map[string]string   // the router a function gives back, "" for one of several
	returnedBy map[string]bool     // these routers
	isRouter   map[string]bool     // what routes were registered on

	types      map[string]bool
	has        map[string]bool            // T.field, and whether it may hold a function
	fieldNames map[string]bool            // the same by the name alone
	interfaces map[string][]string        // the methods an interface names itself
	embedded   map[string]bool            // types that others embed
	concrete   map[string]bool            // types somebody makes one of, or points to: they are no interfaces
	under      map[string]string          // what a type is made of, when it is a list or a map
	imports    map[string]map[string]bool // the packages the files of a folder import
}

func newGoCode() *goCode {
	return &goCode{values: map[string]goValue{}, results: map[string][]string{}, fields: map[string]string{}, embeds: map[string][]string{},
		web: map[string]bool{}, input: map[string]bool{}, uses: map[string][]goHandler{}, handlers: map[string]bool{}, changed: map[string][]piece{},
		params: map[string][]string{}, returned: map[string]string{}, returnedBy: map[string]bool{}, isRouter: map[string]bool{},
		types: map[string]bool{}, has: map[string]bool{}, fieldNames: map[string]bool{}, interfaces: map[string][]string{}, embedded: map[string]bool{},
		concrete: map[string]bool{}, under: map[string]string{}, imports: map[string]map[string]bool{}}
}

type goValue struct {
	ref   goRef
	name  written
	place piece
	state int8 // of working out the name: 1 begun, 2 done
	text  joined
	known bool
}

// goRef is a value as it is written: a declared name, and what is selected of
// it ("Name") or that it is called ("()").
type goRef struct {
	base  string // a full name; "" when it is not known
	typed bool   // base is the type of the value and not the value, with a star for one that is no interface
	ops   []string
}

// written is a text put together from literals and constants.
type written struct {
	parts []writtenPart
	loose bool // there is something else in it
}

type writtenPart struct {
	text, constant string
	// src is the file the text stands in, from one byte to another. nil for one
	// that no file has.
	src      *source
	from, to int
}

// goHandler is what is registered: a function written there, the name of one,
// or a call that wraps one or makes it.
type goHandler struct {
	lit     *piece
	web     bool // the function written there takes a request
	input   bool
	ref     goRef
	args    []goHandler // of a call; ref or lit is what is called
	call    bool
	written string
	key     string // of the router it may be
}

type goEntry struct {
	kind, method string
	name         written
	at           piece
	fn           string // the function it is written in
	handler      goHandler
	goUnder           // but for the prefix, which is in the name
	serves       bool // everything a server gets, unless it is a router
	// sure: it is a registration by its form. Else it is one when the handler
	// turns out to take a request, or to be a function at all with maybe.
	sure, maybe bool
	unordered   bool // which of its functions is the handler goes by the version
	table       bool // of a list: only the functions of the project count
	first       bool // the name is the first word
}

// goService is a value whose exported methods are called from outside.
type goService struct {
	ref goRef
	at  piece
}

type goModel struct {
	at    piece
	owner bodyKey
	users []piece     // the functions that use an address declared outside of them
	tools []goHandler // what the model may call, when it is named beside the call
}

// goFile is one file while it is read.
type goFile struct {
	*collector
	src     *source
	set     *token.FileSet
	pkg     string            // the package as the graph names it
	imports map[string]string // the name here to the path
	known   map[string]bool   // these paths
	fn      string            // full name of the function being read
	owner   bodyKey
	top     map[*ast.ValueSpec]bool // declared outside of functions
	// What has to be known before the registrations are read.
	// The keys of the next two are the objects of the parser.
	changed  map[any]bool          // variables assigned to more than once
	children map[any]*ast.CallExpr // a router that a function gets from Route or Group
	named    map[*ast.CompositeLit]string
	run      map[*ast.CompositeLit]ast.Expr
	methods  map[*ast.CallExpr]string // .Methods("GET") behind a call
	stdin    map[ast.Expr]bool        // os.Stdin handed to a program that is started
	finder   *modelFinder
	steps    int             // left for the handler being read
	words    int             // left for the name being read
	database bool            // the file imports a library of one
	reads    map[string]bool // kinds of outside reading the function has already
}

const (
	maxDepth        = 16  // of what is followed through declarations and calls
	maxTextSteps    = 256 // for one name: a constant in it may be made of constants
	maxHandlerSteps = 64  // for one handler: a name in a wrapper may stand for a wrapper with names
)

func (c *collector) goFile(file *File) (whole bool, err error) {
	set := token.NewFileSet()
	tree, parseErr := parser.ParseFile(set, "", file.Text, parser.AllErrors)
	if tree == nil {
		return false, c.ctx.Err()
	}
	g := &goFile{collector: c, src: c.index.files[file.Path], set: set, imports: map[string]string{},
		changed: map[any]bool{}, children: map[any]*ast.CallExpr{}, named: map[*ast.CompositeLit]string{},
		top: map[*ast.ValueSpec]bool{}, run: map[*ast.CompositeLit]ast.Expr{}, methods: map[*ast.CallExpr]string{}, stdin: map[ast.Expr]bool{}}
	g.pkg = c.goPackage(file.Path)
	known := map[string]bool{}
	for _, s := range tree.Imports {
		p, err := strconv.Unquote(s.Path.Value)
		if err != nil {
			continue
		}
		known[p] = true
		g.noteFramework(goFrameworks, file.Path, p)
		g.database = g.database || reGoDB.MatchString(p)
		name := importName(p)
		if s.Name != nil {
			name = s.Name.Name
		}
		g.imports[name] = p
	}
	g.known = known
	dir := dirOf(file.Path)
	if c.goCode.imports[dir] == nil {
		c.goCode.imports[dir] = map[string]bool{}
	}
	maps.Copy(c.goCode.imports[dir], known)
	g.finder = newGoModelFinder(tree)
	for _, d := range tree.Decls {
		if d, ok := d.(*ast.GenDecl); ok {
			for _, s := range d.Specs {
				if s, ok := s.(*ast.ValueSpec); ok {
					g.top[s] = true
				}
			}
		}
	}
	for _, d := range tree.Decls {
		g.declare(d)
		g.enter(d)
		g.each(d, g.noteChange)
		g.each(d, g.prepare)
		if err := g.ctx.Err(); err != nil {
			return false, err
		}
	}
	for _, d := range tree.Decls {
		g.enter(d)
		g.each(d, g.visit)
		if err := g.ctx.Err(); err != nil {
			return false, err
		}
	}
	g.modelCalls(tree)
	g.noteUses(tree, parseErr)
	return parseErr == nil, c.ctx.Err()
}

// each visits a node and what is below it until the context ends.
func (g *goFile) each(n ast.Node, visit func(ast.Node)) {
	eachGo(g.ctx.Err, n, visit)
}

func eachGo(stop func() error, n ast.Node, visit func(ast.Node)) {
	stopped := false
	ast.Inspect(n, func(n ast.Node) bool {
		tick()
		if stopped = stopped || stop() != nil; stopped {
			return false
		}
		if n != nil {
			visit(n)
		}
		return true
	})
}

// goPackage is the name the graph has for the package of a file. A folder
// without functions, with constants alone, is named as its module is.
func (c *collector) goPackage(file string) string {
	if c.packages == nil {
		c.packages, c.modules, c.moduleNames = map[string]string{}, map[string]string{}, map[string]bool{}
		for _, s := range c.index.facts.Symbols {
			if s.Language == "go" && !strings.HasSuffix(s.File, "_test.go") {
				if d := dirOf(s.File); c.packages[d] == "" {
					c.packages[d] = packageOf(s.FQN)
					root, module := d, c.packages[d]
					for root != "" && path.Base(root) == path.Base(module) {
						root, module = dirOf(root), dirOf(module)
					}
					c.modules[root] = module
					c.moduleNames[module] = true
				}
			}
		}
	}
	dir := dirOf(file)
	if p := c.packages[dir]; p != "" {
		return p
	}
	name := dir
	for root := dir; ; root = dirOf(root) {
		if m, ok := c.modules[root]; ok {
			name = path.Join(m, strings.TrimPrefix(dir, root))
			break
		}
		if root == "" {
			break
		}
	}
	c.packages[dir] = name
	return name
}

var reVersion = regexp.MustCompile(`^v\d+$`)

// importName is what a package is called when the import does not say.
func importName(p string) string {
	base := path.Base(p)
	if reVersion.MatchString(base) && base != p {
		base = path.Base(path.Dir(p))
	}
	base, _, _ = strings.Cut(base, ".") // yaml.v3
	return strings.TrimSuffix(strings.TrimPrefix(base, "go-"), "-go")
}

func (g *goFile) piece(n ast.Node, name string) piece {
	line, end := g.set.Position(n.Pos()).Line, g.set.Position(n.End()).Line
	last := g.src.lines()
	line = min(max(line, 1), last)
	return piece{file: g.src.Path, line: line, end: min(max(end, line), last), name: name, owner: g.owner, part: g.owner.fqn != ""}
}

// enter notes the function a declaration is.
func (g *goFile) enter(d ast.Decl) {
	g.fn, g.owner, g.reads = "", bodyKey{}, map[string]bool{}
	f, ok := d.(*ast.FuncDecl)
	if !ok {
		return
	}
	name := f.Name.Name
	if f.Recv != nil && len(f.Recv.List) > 0 {
		if recv := g.typeName(f.Recv.List[0].Type); recv != "" {
			name = lastName(recv) + "." + name
		}
	}
	g.fn = g.pkg + "." + name
	// The graph names a method of a generic type otherwise.
	line := g.set.Position(f.Pos()).Line
	if s, ok := g.index.enclosing(g.src.Path, line); ok && s.Line == line && lastName(s.FQN) == f.Name.Name {
		g.fn = s.FQN
	}
	g.owner = bodyKey{g.fn, g.src.Path}
}

// declare keeps what a declaration says to the rest of the project.
func (g *goFile) declare(d ast.Decl) {
	code := g.goCode
	switch d := d.(type) {
	case *ast.FuncDecl:
		g.enter(d)
		if d.Type.Results != nil {
			var types []string
			for _, r := range d.Type.Results.List[:min(len(d.Type.Results.List), maxDepth)] {
				of := g.typeOf(r.Type)
				for range min(max(len(r.Names), 1), maxDepth) {
					types = append(types, of)
				}
			}
			code.results[g.fn] = types
		}
		var keys []string
		for _, p := range d.Type.Params.List {
			for _, n := range p.Names {
				keys = append(keys, g.router(n))
			}
			if len(p.Names) == 0 {
				keys = append(keys, "")
			}
		}
		code.params[g.fn] = keys[:min(len(keys), maxDepth)]
		if d.Body != nil && d.Type.Results != nil {
			g.returns(d.Body)
		}
		web, input := g.takes(d.Type)
		code.web[g.fn], code.input[g.fn] = web, input
		if g.isHandler(d.Type) {
			code.handlers[g.fn] = true
		}
	case *ast.GenDecl:
		g.fn, g.owner = "", bodyKey{}
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.ValueSpec:
				for i, n := range s.Names {
					v := goValue{place: g.piece(s, n.Name)}
					if len(s.Values) == len(s.Names) {
						v.ref = g.ref(s.Values[i], 0)
						if d.Tok == token.CONST {
							v.name = g.text(s.Values[i], 0)
						} else {
							v.name.loose = true // it may be changed
						}
					} else {
						v.name.loose = true
					}
					if s.Type != nil && d.Tok == token.VAR {
						v.ref = goRef{base: g.typeOf(s.Type), typed: true}
					}
					code.values[g.pkg+"."+n.Name] = v
				}
			case *ast.TypeSpec:
				t := g.pkg + "." + s.Name.Name
				code.types[t] = true
				if it, ok := s.Type.(*ast.InterfaceType); ok {
					code.interfaces[t] = []string{}
					for _, m := range it.Methods.List {
						for _, n := range m.Names {
							code.interfaces[t] = append(code.interfaces[t], n.Name)
						}
					}
				}
				st, ok := s.Type.(*ast.StructType)
				if !ok {
					if of := g.typeOf(s.Type); strings.HasPrefix(of, "[]") {
						code.under[t] = of
					}
					continue
				}
				for _, f := range st.Fields.List {
					of, callable := g.typeOf(f.Type), mayBeCalled(f.Type)
					for _, n := range f.Names {
						code.has[t+"."+n.Name] = callable
						if of != "" {
							code.fields[t+"."+n.Name] = of
						}
					}
					if plain := strings.TrimPrefix(of, "*"); len(f.Names) == 0 && of != "" {
						code.fields[t+"."+lastName(plain)] = of
						code.has[t+"."+lastName(plain)] = false
						code.embeds[t] = append(code.embeds[t], plain)
						code.embedded[plain] = true
					}
				}
			}
		}
	}
}

// typeOf is typeName with a star before a type that is a pointer, and with []
// before that of what a list or a map has.
func (g *goFile) typeOf(e ast.Expr) string {
	lists := ""
	for range maxDepth {
		tick()
		switch t := e.(type) {
		case *ast.ArrayType:
			e, lists = t.Elt, lists+"[]"
			continue
		case *ast.MapType:
			e, lists = t.Value, lists+"[]"
			continue
		case *ast.Ellipsis:
			e, lists = t.Elt, lists+"[]"
			continue
		}
		break
	}
	name := g.typeName(e)
	if name == "" {
		return ""
	}
	if _, ok := e.(*ast.StarExpr); ok {
		name = "*" + name
	}
	return lists + name
}

// typeName is the full name of a type, behind a pointer or not; "" for one
// that has no name.
func (g *goFile) typeName(e ast.Expr) string {
	for range maxDepth {
		tick()
		switch t := e.(type) {
		case *ast.ParenExpr:
			e = t.X
		case *ast.StarExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return g.pkg + "." + t.Name
		case *ast.SelectorExpr:
			if x, ok := t.X.(*ast.Ident); ok && g.imports[x.Name] != "" {
				return g.imports[x.Name] + "." + t.Sel.Name
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}

var requestTypes = []string{"net/http.ResponseWriter", "net/http.Request", "github.com/gin-gonic/gin.Context", "github.com/labstack/echo.Context",
	"github.com/labstack/echo/v4.Context", "github.com/gofiber/fiber.Ctx", "github.com/gofiber/fiber/v2.Ctx", "github.com/gofiber/fiber/v3.Ctx",
	"github.com/valyala/fasthttp.RequestCtx"}

// takes says what a function is given: a web request, or something a handler
// found by a name is given.
func (g *goFile) takes(t *ast.FuncType) (web, input bool) {
	if t.Params == nil {
		return
	}
	for _, p := range t.Params.List {
		if a, ok := p.Type.(*ast.ArrayType); ok && a.Len == nil {
			if of, ok := a.Elt.(*ast.Ident); ok && of.Name == "byte" {
				input = true
			}
		}
		name := g.typeName(p.Type)
		web = web || slices.Contains(requestTypes, name)
		input = input || web || name == "context.Context" || name == "encoding/json.RawMessage"
	}
	return
}

// isHandler: the function takes what a web server gives and nothing else.
func (g *goFile) isHandler(t *ast.FuncType) bool {
	var types []string
	for _, p := range t.Params.List {
		for range max(len(p.Names), 1) {
			if types = append(types, g.typeName(p.Type)); len(types) > 2 {
				return false
			}
		}
	}
	switch len(types) {
	case 1:
		return slices.Contains(requestTypes[2:], types[0])
	case 2:
		return types[0] == requestTypes[0] && types[1] == requestTypes[1]
	}
	return false
}

// ref follows a value to a declared name.
func (g *goFile) ref(e ast.Expr, depth int) goRef {
	tick()
	if depth > maxDepth {
		return goRef{}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return g.ref(e.X, depth+1)
	case *ast.StarExpr:
		return g.ref(e.X, depth+1)
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return g.ref(e.X, depth+1)
		}
	case *ast.CompositeLit:
		if e.Type != nil {
			if of := g.typeOf(e.Type); strings.HasPrefix(of, "[]") {
				return goRef{base: of, typed: true}
			}
			return goRef{typed: true}.of("*" + g.typeName(e.Type))
		}
	case *ast.TypeAssertExpr:
		if e.Type != nil {
			return goRef{base: g.typeOf(e.Type), typed: true}
		}
	case *ast.IndexExpr: // one of a list, or a function with its type arguments
		return g.ref(e.X, depth+1).then("[]")
	case *ast.SliceExpr:
		return g.ref(e.X, depth+1)
	case *ast.Ident:
		return g.identRef(e, depth)
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && x.Obj == nil && g.imports[x.Name] != "" {
			return goRef{base: g.imports[x.Name] + "." + e.Sel.Name}
		}
		return g.ref(e.X, depth+1).then(e.Sel.Name)
	case *ast.CallExpr:
		if f, ok := e.Fun.(*ast.Ident); ok && f.Name == "new" && f.Obj == nil && len(e.Args) == 1 {
			return goRef{typed: true}.of("*" + g.typeName(e.Args[0]))
		}
		return g.ref(e.Fun, depth+1).then("()")
	}
	return goRef{}
}

func (r goRef) of(typ string) goRef {
	if typ != "*" {
		r.base = typ
	}
	return r
}

func (r goRef) then(op string) goRef {
	if r.base == "" || len(r.ops) >= maxDepth {
		return goRef{}
	}
	return goRef{base: r.base, typed: r.typed, ops: append(slices.Clip(r.ops), op)}
}

func (r goRef) String() string {
	return strings.TrimPrefix(r.base, "*") + "|" + strings.Join(r.ops, ".")
}

func (g *goFile) identRef(e *ast.Ident, depth int) goRef {
	if e.Obj == nil || g.isPackageLevel(e) {
		if e.Name == "nil" {
			return goRef{}
		}
		return goRef{base: g.pkg + "." + e.Name}
	}
	if f, ok := e.Obj.Decl.(*ast.Field); ok {
		return goRef{base: g.typeOf(f.Type), typed: true}
	}
	if v, t := g.local(e); t != nil {
		return goRef{base: g.typeOf(t), typed: true}
	} else if v != nil {
		return g.ref(v, depth+1)
	}
	a, ok := e.Obj.Decl.(*ast.AssignStmt)
	if !ok || g.changed[e.Obj] || len(a.Rhs) != 1 || len(a.Lhs) > maxDepth {
		return goRef{}
	}
	i := slices.IndexFunc(a.Lhs, func(l ast.Expr) bool { id, ok := l.(*ast.Ident); return ok && id.Obj == e.Obj })
	switch v := a.Rhs[0].(type) {
	case *ast.UnaryExpr:
		if v.Op == token.RANGE && i == 1 {
			return g.ref(v.X, depth+1).then("[]")
		}
	case *ast.CallExpr: // the second of its results
		if i > 0 {
			return g.ref(v.Fun, depth+1).then("()" + strconv.Itoa(i))
		}
	}
	return goRef{}
}

// isPackageLevel: the parser gives these the declaration they have at the top
// of the file, and every other file knows them by the package.
func (g *goFile) isPackageLevel(id *ast.Ident) bool {
	switch d := id.Obj.Decl.(type) {
	case *ast.FuncDecl:
		return true
	case *ast.ValueSpec:
		return g.top[d]
	}
	return false
}

// local is what a local variable was given, or the type it was declared with.
// Nothing for one that is given something else later.
func (g *goFile) local(e *ast.Ident) (value, typ ast.Expr) {
	if e.Obj == nil {
		return nil, nil
	}
	if g.changed[e.Obj] {
		if d, ok := e.Obj.Decl.(*ast.ValueSpec); ok {
			return nil, d.Type // it keeps that
		}
		return nil, nil
	}
	switch d := e.Obj.Decl.(type) {
	case *ast.AssignStmt:
		if len(d.Lhs) > maxDepth {
			return nil, nil
		}
		for i, l := range d.Lhs {
			tick()
			if id, ok := l.(*ast.Ident); ok && id.Obj == e.Obj && (len(d.Rhs) == len(d.Lhs) || i == 0) {
				if u, ok := d.Rhs[i].(*ast.UnaryExpr); ok && u.Op == token.RANGE {
					return nil, nil // the number of one, or its key
				}
				return d.Rhs[i], nil
			}
		}
	case *ast.ValueSpec:
		if d.Type != nil {
			return nil, d.Type
		}
		for i, n := range d.Names[:min(len(d.Names), maxDepth)] {
			tick()
			if n.Obj == e.Obj && len(d.Values) == len(d.Names) {
				return d.Values[i], nil
			}
		}
	}
	return nil, nil
}

// text reads a name that is put together from literals and constants.
func (g *goFile) text(e ast.Expr, depth int) written {
	tick()
	if depth == 0 {
		g.words = maxTextSteps
	}
	if g.words--; g.words < 0 || depth > 4*maxDepth {
		return written{loose: true}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return g.text(e.X, depth+1)
	case *ast.BasicLit:
		if e.Kind == token.STRING && len(e.Value) <= maxNameBytes {
			if s, err := strconv.Unquote(e.Value); err == nil {
				at := g.set.Position(e.Pos()).Offset + 1
				return written{parts: []writtenPart{{text: s, src: g.src, from: at, to: at + len(e.Value) - 2}}}
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			left := g.text(e.X, depth+1)
			if left.loose {
				return left
			}
			return left.plus(g.text(e.Y, depth+1))
		}
	case *ast.Ident:
		if e.Obj == nil || g.isPackageLevel(e) {
			return written{parts: []writtenPart{{constant: g.pkg + "." + e.Name}}}
		}
		if s, ok := e.Obj.Decl.(*ast.ValueSpec); ok && e.Obj.Kind == ast.Con {
			for i, n := range s.Names[:min(len(s.Names), maxDepth)] {
				if n.Obj == e.Obj && i < len(s.Values) {
					return g.text(s.Values[i], depth+1)
				}
			}
		}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && x.Obj == nil && g.imports[x.Name] != "" {
			p := g.imports[x.Name]
			if m, ok := strings.CutPrefix(e.Sel.Name, "Method"); ok && p == "net/http" {
				return written{parts: []writtenPart{{text: strings.ToUpper(m)}}}
			}
			return written{parts: []writtenPart{{constant: p + "." + e.Sel.Name}}}
		}
	case *ast.CallExpr: // string(Name)
		if f, ok := e.Fun.(*ast.Ident); ok && f.Name == "string" && len(e.Args) == 1 {
			return g.text(e.Args[0], depth+1)
		}
	}
	return written{loose: true}
}

func (n written) plus(more written) written {
	if n.loose || more.loose || len(n.parts)+len(more.parts) > 64 {
		return written{loose: true}
	}
	return written{parts: append(slices.Clip(n.parts), more.parts...)}
}

// handler reads what is given as a handler.
func (g *goFile) handler(e ast.Expr, depth int) goHandler {
	tick()
	h := goHandler{}
	if depth == 0 {
		g.steps = maxHandlerSteps
	}
	if g.steps--; g.steps < 0 || depth > maxDepth/2 {
		return h
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return g.handler(e.X, depth+1)
	case *ast.FuncLit:
		p := g.piece(e, "")
		h.lit = &p
		h.web, h.input = g.takes(e.Type)
		return h
	case *ast.CallExpr:
		h = g.handler(e.Fun, depth+1)
		h.call = true
		for _, a := range e.Args[:min(len(e.Args), maxDepth/2)] {
			if _, plain := a.(*ast.BasicLit); !plain {
				h.args = append(h.args, g.handler(a, depth+1))
			}
		}
		return h
	case *ast.Ident:
		h.written, h.key = e.Name, g.router(e)
		if e.Obj != nil && !g.isPackageLevel(e) {
			if v, _ := g.local(e); v != nil {
				of := g.handler(v, depth+1)
				if of.lit != nil && !of.call {
					of.lit.name = e.Name
				}
				of.written, of.key = e.Name, h.key
				return of
			}
		}
	case *ast.SelectorExpr:
		h.written, h.key = e.Sel.Name, g.router(e)
		if x, ok := e.X.(*ast.Ident); ok {
			h.written = x.Name + "." + e.Sel.Name
		}
	}
	h.ref = g.ref(e, 0)
	return h
}

// router is what tells one router of the file, or of the package when it is a
// field or a variable of it, from another.
func (g *goFile) router(e ast.Expr) string {
	for range maxDepth {
		tick()
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	if id, ok := e.(*ast.Ident); ok {
		if id.Obj != nil && !g.isPackageLevel(id) {
			return g.src.Path + "|" + strconv.Itoa(int(id.Obj.Pos()))
		}
		if p := g.imports[id.Name]; p != "" && id.Obj == nil {
			return p
		}
	}
	if r := g.ref(e, 0); r.base != "" {
		return r.String()
	}
	return ""
}

// under is what a route of e is under, as far as the function says.
func (g *goFile) under(e ast.Expr) (u goUnder) {
	for range maxDepth {
		tick()
		r := g.ref(e, 0)
		u.types = append(u.types, r.String())
		if key := g.router(e); key != "" {
			u.routers = append(u.routers, key)
			u.root, u.made, u.given = key, r, false
			if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
				_, u.given = id.Obj.Decl.(*ast.Field)
			}
		}
		var call *ast.CallExpr
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.CallExpr:
			call = x
		case *ast.Ident:
			if x.Obj != nil {
				if call = g.children[x.Obj]; call == nil {
					if v, _ := g.local(x); v != nil {
						call, _ = v.(*ast.CallExpr)
					}
				}
			}
		}
		if call == nil {
			break
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			break
		}
		args := call.Args
		switch sel.Sel.Name {
		case "Group", "Route", "PathPrefix":
			if len(args) > 0 {
				if _, lit := args[0].(*ast.FuncLit); !lit {
					u.prefix = g.text(args[0], 0).plus(u.prefix)
					args = args[1:]
				}
			}
			fallthrough
		case "With":
			for _, a := range args[:min(len(args), maxDepth)] {
				if _, lit := a.(*ast.FuncLit); !lit || sel.Sel.Name != "Route" && sel.Sel.Name != "Group" {
					u.behind = append(u.behind, g.handler(a, 0))
				}
			}
		case "Subrouter":
		default:
			return
		}
		e = sel.X
	}
	return
}

var (
	reRouterLib    = regexp.MustCompile(`(go-chi/chi|gin-gonic/gin|labstack/echo|gofiber/fiber|gorilla/mux|/httprouter|/bunrouter|^net/http\.(NewServeMux|ServeMux))`)
	reEcho         = regexp.MustCompile(`labstack/echo`)
	reFiber3       = regexp.MustCompile(`gofiber/fiber/v3`)
	reRouterName   = regexp.MustCompile(`(?i)(router|mux)\w*(\||$)`)
	reGoVerb       = regexp.MustCompile(`^(Get|Post|Put|Patch|Delete|Head|Options|Connect|Trace|Any|All|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|CONNECT|TRACE)$`)
	reVerb         = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|CONNECT|TRACE)$`)
	reTableOf      = regexp.MustCompile(`(?i)(method|handler|rpc|command|cmd|route|action|dispatch|endpoint)`)
	reServiceOf    = regexp.MustCompile(`^Register\w+Server$`)
	runKeys        = []string{"RunE", "Run", "Action"}
	archiveReaders = map[string]bool{"archive/zip.OpenReader": true, "archive/zip.NewReader": true, "archive/tar.NewReader": true}
)

// noteChange finds the variables that are not always what they were first.
func (g *goFile) noteChange(n ast.Node) {
	a, ok := n.(*ast.AssignStmt)
	if !ok || a.Tok == token.DEFINE {
		return
	}
	change := func(name string) {
		if had := g.goCode.changed[name]; len(had) <= maxGuesses {
			g.goCode.changed[name] = append(had, g.piece(a, lastName(name)+" is given something"))
		}
	}
	for _, l := range a.Lhs {
		for { // allowed["x"] = true
			i, ok := l.(*ast.IndexExpr)
			if !ok {
				break
			}
			if id, ok := i.X.(*ast.Ident); ok && id.Obj != nil && !g.isPackageLevel(id) {
				break
			}
			l = i.X
		}
		switch l := l.(type) {
		case *ast.Ident:
			if l.Obj != nil && !g.isPackageLevel(l) {
				g.changed[l.Obj] = true
			} else {
				change(g.pkg + "." + l.Name)
			}
		case *ast.SelectorExpr:
			if x, ok := l.X.(*ast.Ident); ok && x.Obj == nil && g.imports[x.Name] != "" {
				change(g.imports[x.Name] + "." + l.Sel.Name)
			}
		}
	}
}

// prepare notes what the registrations need, wherever it stands in the file.
func (g *goFile) prepare(n ast.Node) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		for i, l := range n.Lhs {
			switch l := l.(type) {
			case *ast.Ident:
				if i < len(n.Rhs) {
					g.name(n.Rhs[i], l.Name)
				}
			case *ast.SelectorExpr:
				if i >= len(n.Rhs) {
					continue
				}
				if l.Sel.Name == "Stdin" {
					g.stdin[n.Rhs[i]] = true
				}
				if x, ok := l.X.(*ast.Ident); ok && slices.Contains(runKeys, l.Sel.Name) {
					if v, _ := g.local(x); v != nil {
						if u, ok := v.(*ast.UnaryExpr); ok {
							v = u.X
						}
						if lit, ok := v.(*ast.CompositeLit); ok {
							g.run[lit] = n.Rhs[i]
						}
					}
				}
			}
		}
	case *ast.ValueSpec:
		for i, v := range n.Values {
			if i < len(n.Names) {
				g.name(v, n.Names[i].Name)
			}
		}
	case *ast.KeyValueExpr:
		if k, ok := n.Key.(*ast.Ident); ok {
			g.name(n.Value, k.Name)
			if k.Name == "Stdin" {
				g.stdin[n.Value] = true
			}
		}
	case *ast.CallExpr:
		sel, ok := n.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		switch name := sel.Sel.Name; {
		case name == "Use":
			if key := g.router(sel.X); key != "" {
				for _, a := range n.Args[:min(len(n.Args), maxDepth)] {
					g.goCode.uses[key] = append(g.goCode.uses[key], g.handler(a, 0))
				}
			}
		case (name == "Route" || name == "Group") && len(n.Args) > 0:
			if f, ok := n.Args[len(n.Args)-1].(*ast.FuncLit); ok && len(f.Type.Params.List) == 1 && len(f.Type.Params.List[0].Names) == 1 {
				if o := f.Type.Params.List[0].Names[0].Obj; o != nil {
					g.children[o] = n
				}
			}
		case name == "Methods" && len(n.Args) > 0:
			inner := sel.X
			for range maxDepth { // .HandleFunc(…).Name(…).Methods(…)
				call, ok := inner.(*ast.CallExpr)
				if !ok {
					break
				}
				g.methods[call] = goVerbs(n.Args)
				s, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					break
				}
				inner = s.X
			}
		}
	}
}

func goVerbs(args []ast.Expr) string {
	var verbs []string
	for _, a := range args[:min(len(args), maxDepth)] {
		switch a := a.(type) {
		case *ast.BasicLit:
			if s, err := strconv.Unquote(a.Value); err == nil && reVerb.MatchString(s) {
				verbs = append(verbs, s)
			}
		case *ast.SelectorExpr:
			if s := strings.ToUpper(strings.TrimPrefix(a.Sel.Name, "Method")); reVerb.MatchString(s) {
				verbs = append(verbs, s)
			}
		}
	}
	return strings.Join(verbs, ",")
}

func (g *goFile) name(v ast.Expr, name string) {
	if u, ok := v.(*ast.UnaryExpr); ok {
		v = u.X
	}
	if lit, ok := v.(*ast.CompositeLit); ok {
		g.named[lit] = name
	}
}

func (g *goFile) visit(n ast.Node) {
	switch n := n.(type) {
	case *ast.CallExpr:
		g.tie(n)
		g.call(n)
	case *ast.KeyValueExpr:
		if k, ok := n.Key.(*ast.Ident); ok && k.Name == "Handler" {
			g.serves(n.Value, n)
		}
	case *ast.AssignStmt:
		for i, l := range n.Lhs[:min(len(n.Lhs), len(n.Rhs))] {
			if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "Handler" {
				g.serves(n.Rhs[i], n)
			}
		}
	case *ast.CompositeLit:
		if t, ok := n.Type.(*ast.MapType); ok {
			g.table(n, t)
		} else if n.Type != nil && strings.HasSuffix(g.typeName(n.Type), "Command") {
			g.command(n)
		}
	case *ast.SelectorExpr:
		if x, ok := n.X.(*ast.Ident); ok && x.Name == "os" && n.Sel.Name == "Args" && g.imports["os"] == "os" {
			g.arguments(n)
		}
	}
}

func (g *goFile) pend(e goEntry) {
	e.fn = g.fn
	g.goCode.pending = append(g.goCode.pending, e)
}

func (g *goFile) call(n *ast.CallExpr) {
	g.sink(n)
	for _, a := range n.Args {
		if x, ok := a.(*ast.SelectorExpr); ok && x.Sel.Name == "Stdin" && !g.stdin[a] && g.ref(x, 0).base == "os.Stdin" {
			g.reading("stdin", n)
		}
	}
	sel, ok := n.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name, args := sel.Sel.Name, n.Args
	pkg := ""
	if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil {
		pkg = g.imports[x.Name]
	}
	full := pkg + "." + name
	switch {
	case archiveReaders[full]:
		g.reading("archive", n)
	case name == "FormFile" && len(args) == 1, name == "MultipartReader" && len(args) == 0:
		g.reading("upload", n)
	case name == "Accept" && len(args) == 0 && g.importsPackage("net"), name == "Upgrade" && len(args) >= 3,
		name == "Accept" && strings.Contains(pkg, "websocket"):
		g.reading("connection", n)
	case strings.HasPrefix(name, "Start") && pkg == "github.com/aws/aws-lambda-go/lambda" && len(args) > 0:
		g.pend(goEntry{kind: "message", name: literalName("lambda"), at: g.piece(n, ""), handler: g.handler(args[len(args)-1], 0), sure: true})
	case (name == "Subscribe" || name == "QueueSubscribe") && len(args) >= 2:
		g.pend(goEntry{kind: "message", name: g.text(args[0], 0), at: g.piece(n, ""), handler: g.handler(args[len(args)-1], 0), maybe: true})
	case full == "flag.Parse", full == "github.com/spf13/pflag.Parse":
		g.arguments(n)
	case reServiceOf.MatchString(name) && len(args) == 2:
		g.goCode.services = append(g.goCode.services, goService{ref: g.ref(args[1], 0), at: g.piece(n, "")})
	case (full == "net/rpc.Register" || full == "net/rpc.RegisterName") && len(args) > 0:
		g.goCode.services = append(g.goCode.services, goService{ref: g.ref(args[len(args)-1], 0), at: g.piece(n, "")})
	case (name == "Handle" || name == "HandleFunc") && len(args) >= 2,
		(name == "Method" || name == "MethodFunc" || name == "Add") && len(args) >= 3 && goVerbs(args[:1]) != "",
		reGoVerb.MatchString(name) && len(args) >= 2 && pkg == "":
		g.route(n, sel, name)
	}
}

// route is the registration of a handler for a path.
func (g *goFile) route(n *ast.CallExpr, sel *ast.SelectorExpr, name string) {
	args, method := n.Args, g.methods[n]
	verb := reGoVerb.MatchString(name)
	if verb {
		if method = strings.ToUpper(name); method == "ANY" || method == "ALL" {
			method = ""
		}
	} else if m := goVerbs(args[:1]); m != "" && len(args) >= 3 {
		method, args = m, args[1:]
	}
	u := g.under(sel.X)
	e := goEntry{kind: "http", method: method, name: u.prefix.plus(g.text(args[0], 0)), at: g.piece(n, ""), goUnder: u,
		sure: slices.ContainsFunc(u.types, reRouterLib.MatchString), maybe: !verb || slices.ContainsFunc(u.types, reRouterName.MatchString)}
	e.sure = e.sure || name == "HandleFunc" || name == "Handle" && g.router(sel.X) == "net/http"
	// The handler is the last; echo has it first, and behind it what stands
	// before it.
	at := len(args) - 1
	if at > 1 && slices.ContainsFunc(u.types, reEcho.MatchString) {
		at = 1
	}
	e.unordered = at > 1 && slices.ContainsFunc(u.types, reFiber3.MatchString)
	e.handler = g.handler(args[at], 0)
	e.behind = slices.Clip(e.behind)
	for i, a := range args[1:min(len(args), maxDepth)] {
		if i+1 != at {
			e.behind = append(e.behind, g.handler(a, 0))
		}
	}
	g.pend(e)
}

// table is a list of functions by a name.
func (g *goFile) table(n *ast.CompositeLit, t *ast.MapType) {
	if k, ok := t.Key.(*ast.Ident); !ok || k.Name != "string" {
		return
	}
	switch v := t.Value.(type) {
	case *ast.InterfaceType:
		return
	case *ast.Ident:
		if v.Obj == nil && types.Universe.Lookup(v.Name) != nil {
			return // a table of values, a function may have made one of them
		}
	}
	of := g.typeName(t.Value)
	said := reTableOf.MatchString(g.named[n]) || of != "" && reTableOf.MatchString(lastName(of))
	for _, el := range n.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if _, plain := kv.Value.(*ast.BasicLit); plain {
			return
		}
		g.pend(goEntry{kind: "rpc", name: g.text(kv.Key, 0), at: g.piece(kv, ""), handler: g.handler(kv.Value, 0), sure: said, table: true})
	}
}

// command is a value that says how a command is called and what it runs.
func (g *goFile) command(n *ast.CompositeLit) {
	var use, run ast.Expr
	for _, el := range n.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch {
		case k.Name == "Use" || k.Name == "Name" && use == nil:
			use = kv.Value
		case slices.Contains(runKeys, k.Name) && (run == nil || k.Name == "RunE"):
			run = kv.Value
		}
	}
	if run == nil {
		run = g.run[n]
	}
	if use == nil || run == nil {
		return // a group of commands, or no command at all
	}
	g.pend(goEntry{kind: "command", name: g.text(use, 0), at: g.piece(n, ""), handler: g.handler(run, 0), sure: true, first: true})
}

// arguments is a program that reads its own: a command named by its folder.
func (g *goFile) arguments(n ast.Node) {
	if g.fn == "" || g.reads["arguments"] {
		return
	}
	g.reads["arguments"] = true
	name := path.Base(dirOf(g.src.Path))
	if name == "." || name == "" {
		name = "main"
	}
	g.whole("command", name, n)
}

func (g *goFile) reading(what string, n ast.Node) {
	if g.reads[what] {
		return
	}
	g.reads[what] = true
	g.whole("file", what+" "+strings.TrimPrefix(g.fn, g.pkg+"."), n)
}

// whole is an entry whose code is the function around it.
func (g *goFile) whole(kind, name string, n ast.Node) {
	p := g.piece(n, "")
	o := origin{handler: []piece{p}}
	if bodies := g.index.bodiesIn(g.fn, g.src.Path); len(bodies) > 0 {
		o.handler = bodies
	}
	g.add(kind, name, p, g.fn, o)
}

func (g *goFile) importsPackage(p string) bool { return g.known[p] }

func (g *goFile) modelCalls(tree *ast.File) {
	asked := 0
	for _, at := range g.finder.places(g.ctx.Err, tree) {
		in := g.enterAt(tree, at)
		m := goModel{at: g.piece(at, ""), owner: g.owner}
		if g.fn == "" {
			if asked++; asked <= maxDepth {
				m.users = g.usersOf(tree, in, at)
			}
		} else if call, ok := at.(*ast.CallExpr); ok {
			for _, a := range call.Args[:min(len(call.Args), maxDepth)] {
				m.tools = append(m.tools, g.toolsIn(a)...)
			}
		}
		g.goCode.models = append(g.goCode.models, m)
	}
}

// toolsIn is what an argument of a call to a model says it may call. Only the
// argument itself is looked at: a call may stand in a call.
func (g *goFile) toolsIn(e ast.Expr) (out []goHandler) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	for _, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok && (k.Name == "Tools" || k.Name == "Functions") {
				out = append(out, g.handler(kv.Value, 0))
			}
		}
	}
	return out
}

// enterAt enters the declaration that holds the node.
func (g *goFile) enterAt(tree *ast.File, n ast.Node) ast.Decl {
	i, ok := slices.BinarySearchFunc(tree.Decls, n.Pos(), func(d ast.Decl, at token.Pos) int {
		switch {
		case d.End() <= at:
			return -1
		case d.Pos() > at:
			return 1
		}
		return 0
	})
	if ok {
		g.enter(tree.Decls[i])
		return tree.Decls[i]
	}
	g.fn, g.owner = "", bodyKey{}
	return nil
}

// usersOf are the functions of the file that use the name an address was
// given outside of them, three at most.
func (g *goFile) usersOf(tree *ast.File, in ast.Decl, at ast.Node) []piece {
	var name string
	if gen, ok := in.(*ast.GenDecl); ok {
		for _, s := range gen.Specs {
			tick()
			if v, ok := s.(*ast.ValueSpec); ok && v.Pos() <= at.Pos() && at.End() <= v.End() && len(v.Names) == 1 {
				name = v.Names[0].Name
			}
		}
	}
	if name == "" {
		return nil
	}
	if g.finder.used == nil {
		g.finder.used = map[string][]piece{}
		for _, d := range tree.Decls {
			if _, ok := d.(*ast.FuncDecl); !ok {
				continue
			}
			g.enter(d)
			bodies := g.index.bodiesIn(g.fn, g.src.Path)
			if len(bodies) == 0 {
				continue
			}
			g.each(d, func(n ast.Node) {
				if id, ok := n.(*ast.Ident); ok {
					if had := g.finder.used[id.Name]; len(had) < 3 && !slices.Contains(had, bodies[0]) {
						g.finder.used[id.Name] = append(had, bodies[0])
					}
				}
			})
		}
		g.fn, g.owner = "", bodyKey{}
	}
	return g.finder.used[name]
}

// ---- when all files were read ----

// joined is a name put together: raw to judge what it is, and open to be told.
type joined struct{ raw, open string }

// textOf puts a name together; constant says what a constant is.
func textOf(n written, constant func(name string) (joined, bool)) (joined, bool) {
	if n.loose {
		return joined{}, false
	}
	var raw, open strings.Builder
	for _, p := range n.parts {
		tick()
		s := joined{p.text, p.open()}
		if p.constant != "" {
			var ok bool
			if s, ok = constant(p.constant); !ok {
				return joined{}, false
			}
		}
		raw.WriteString(s.raw)
		if open.WriteString(s.open); max(raw.Len(), open.Len()) > maxNameBytes {
			return joined{}, false
		}
	}
	return joined{raw.String(), open.String()}, true
}

// constant works each constant out once, however many are made of it.
func (code *goCode) constant(name string) (joined, bool) {
	v, ok := code.values[name]
	if !ok || v.state == 1 {
		return joined{}, false
	}
	if v.state == 0 {
		v.state = 1
		code.values[name] = v
		v.text, v.known = textOf(v.name, code.constant)
		v.state = 2
		code.values[name] = v
	}
	return v.text, v.known
}

// resolve finds the function a value is, or the type it has, with a star when
// that is no interface.
func (c *collector) resolve(r goRef) (fn, typ string) {
	code := c.goCode
	for range maxDepth {
		tick()
		if r.base == "" {
			return "", ""
		}
		if r.typed {
			typ = r.base
			break
		}
		if len(c.index.in[r.base]) > 0 {
			fn = r.base
			break
		}
		v, ok := code.values[r.base]
		if len(code.changed[r.base]) > 0 && !v.ref.typed { // it keeps its type
			return "", ""
		}
		if !ok { // of another module, or the name of a type
			typ = r.base
			break
		}
		r = goRef{base: v.ref.base, typed: v.ref.typed, ops: append(slices.Clip(v.ref.ops), r.ops...)}
		if len(r.ops) > 2*maxDepth {
			return "", ""
		}
	}
	for _, op := range r.ops {
		tick()
		switch {
		case strings.HasPrefix(op, "()") && fn != "":
			i, _ := strconv.Atoi(op[2:])
			if of := code.results[fn]; i < len(of) {
				fn, typ = "", of[i]
			} else {
				return "", ""
			}
		case op == "()": // T(x) has the type T
		case op == "[]" && fn != "": // its type arguments
		case op == "[]":
			if of := code.under[typ]; of != "" {
				typ = of
			}
			var list bool
			if typ, list = strings.CutPrefix(typ, "[]"); !list {
				return "", ""
			}
		case typ != "":
			fn, typ = c.member(typ, op, 0)
		default:
			return "", ""
		}
	}
	return fn, typ
}

// member is a method or the type of a field, its own or of what is embedded.
func (c *collector) member(typ, name string, depth int) (fn, of string) {
	tick()
	typ = strings.TrimPrefix(typ, "*")
	if full := typ + "." + name; len(c.index.in[full]) > 0 {
		return full, ""
	} else if of = c.goCode.fields[full]; of != "" {
		return "", of
	}
	if depth < 3 {
		for _, e := range c.goCode.embeds[typ][:min(len(c.goCode.embeds[typ]), maxDepth)] {
			if fn, of = c.member(e, name, depth+1); fn != "" || of != "" {
				return fn, of
			}
		}
	}
	return "", ""
}

// settled is a handler looked up.
type settled struct {
	fn         string
	body       []piece
	web, input bool
	through    []piece
	missing    []string
	outside    []string // wrappers of a library
}

// settle finds the function behind a handler. Of a call it is an argument
// that is a function, with the called one around it, or else what is called:
// it makes the handler.
func (c *collector) settle(h goHandler) (s settled, ok bool) {
	tick()
	if h.call {
		around, has := c.settle(goHandler{lit: h.lit, ref: h.ref, web: h.web, input: h.input, written: h.written})
		for _, a := range slices.Backward(h.args) {
			if s, ok = c.settle(a); ok {
				s.through = append(s.through, around.body...)
				switch {
				case has || h.written == "" || h.ref.base == "net/http.HandlerFunc":
				case c.foreign(h.ref):
					s.outside = append(s.outside, h.written)
				default:
					s.missing = append(s.missing, h.written)
				}
				return s, true
			}
		}
		if has {
			return around, true
		}
		if _, typ := c.resolve(h.ref.then("()")); typ != "" {
			typ = strings.TrimPrefix(typ, "*")
			if len(c.index.in[typ+".ServeHTTP"]) > 0 {
				return c.function(typ + ".ServeHTTP"), true
			}
		}
		return settled{missing: around.missing}, false
	}
	if h.lit != nil {
		return settled{fn: h.lit.owner.fqn, body: []piece{*h.lit}, web: h.web, input: h.input}, true
	}
	fn, typ := c.resolve(h.ref)
	typ = strings.TrimPrefix(typ, "*")
	if fn == "" && typ != "" && len(c.index.in[typ+".ServeHTTP"]) > 0 {
		fn = typ + ".ServeHTTP"
	}
	if fn == "" {
		if h.written != "" {
			s.missing = []string{h.written}
		}
		return s, false
	}
	return c.function(fn), true
}

func (c *collector) function(fn string) settled {
	return settled{fn: fn, body: c.index.bodiesOf(fn), web: c.goCode.web[fn], input: c.goCode.input[fn]}
}

// foreign says whether a name is of another module or of the standard library.
func (c *collector) foreign(r goRef) bool {
	return r.base != "" && (!r.typed || r.base[0] == '*') && c.outside(packageOf(strings.TrimPrefix(r.base, "*")))
}

const maxBehind = 16 // of what stands before a handler

func (c *collector) finishGo() error {
	code := c.goCode
	registered := map[string]bool{}
	ties := c.routers()
	for _, e := range code.pending {
		tick()
		if err := c.ctx.Err(); err != nil {
			return err
		}
		if e.kind == "http" {
			if _, _, _, router := c.routerOf(e.handler, 0); router {
				continue // its routes are the entries
			}
		}
		s, ok := c.settle(e.handler)
		if e.serves && !(ok && s.web) {
			continue
		}
		// A path that starts with / is no proof: a client has one too.
		said, known := textOf(e.name, code.constant)
		path := strings.Contains(said.raw, "/")
		behind, beforeKnown := e.behind, true
		if e.kind == "http" && !e.serves {
			under := e.goUnder
			under.prefix = e.name
			var before written
			before, behind, beforeKnown = c.before(under, ties)
			said, known = textOf(before, code.constant)
		}
		if name := joinedPath.Replace(said.open); e.kind == "http" {
			said.open = reVerbInside.ReplaceAllString(name, "$2 $1$3")
		}
		name := said.open
		if !e.sure && !(ok && (e.maybe || s.web || e.table && s.input)) && !(e.maybe && path) || e.table && !ok {
			continue
		}
		if ok && len(s.body) > 0 && !s.body[0].part {
			registered[s.fn] = true
		}
		if !known {
			c.loose(e.at)
			continue
		}
		kind := e.kind
		if kind == "http" && !path && !s.web && !(e.sure && e.method != "") {
			if !ok {
				continue // Handle is what many things are called
			}
			kind = "message"
		}
		if e.first {
			if name, _, _ = strings.Cut(strings.TrimSpace(name), " "); name == "" {
				c.loose(e.at)
				continue
			}
		}
		if e.method != "" {
			name = strings.TrimSpace(e.method + " " + name)
		}
		o := origin{handler: s.body, through: s.through, missing: s.missing, outside: s.outside}
		if len(s.body) == 0 {
			o.handler = nil
			if len(o.missing) == 0 {
				o.missing = []string{"the handler of " + name}
			}
		}
		// The value of a command is mostly its help, and not sent for its own sake.
		if len(s.body) == 0 || kind != "command" && !e.at.covers(s.body[0]) {
			at := e.at
			at.name = "registration"
			o.through = append([]piece{at}, o.through...)
		} else if kind != "command" {
			whole := e.at // with what the handler is wrapped in
			whole.name = s.body[0].name
			o.handler = []piece{whole}
		}
		if !beforeKnown {
			o.missing = append(o.missing, unknownBefore)
		}
		if e.unordered {
			o.missing = append(o.missing, "which function of the route is the handler")
		}
		for i, b := range behind {
			tick()
			if i == maxBehind {
				o.missing = append(o.missing, "more of what stands before "+shown(name))
				break
			}
			m, ok := c.settle(b)
			if ok && len(m.body) > 0 && !m.body[0].part {
				registered[m.fn] = true // it is before the entry, and none itself
			}
			o.through = append(append(o.through, m.body...), m.through...)
			o.outside = append(o.outside, m.outside...)
			switch {
			case !ok && c.foreign(b.ref):
				o.outside = append(o.outside, b.written)
			case !ok && len(m.missing) == 0:
				o.missing = append(o.missing, "something that stands before "+shown(name))
			default:
				o.missing = append(o.missing, m.missing...)
			}
		}
		c.add(kind, name, e.at, s.fn, o)
	}
	c.finishServices(registered)
	c.unregistered(registered)
	for _, m := range code.models {
		o := origin{handler: c.index.bodiesIn(m.owner.fqn, m.owner.file)}
		fn := m.owner.fqn
		if len(o.handler) == 0 {
			if o.handler = m.users; len(m.users) > 0 {
				fn = m.users[0].owner.fqn
			}
			o.handler = append(slices.Clip(o.handler), m.at)
		}
		for _, t := range m.tools {
			if s, ok := c.settle(t); ok {
				o.through = append(o.through, s.body...)
			} else if v, ok := code.values[t.ref.base]; ok && len(t.ref.ops) == 0 {
				o.through = append(o.through, v.place)
			} else {
				o.missing = append(o.missing, s.missing...)
			}
		}
		c.addModel(m.at, fn, o)
	}
	return nil
}

func (p piece) covers(q piece) bool { return p.file == q.file && p.line <= q.line && q.end <= p.end }

// addModel adds a call to a model: one entry for a function, and one for all
// of a file that is in none.
func (c *collector) addModel(at piece, fn string, o origin) {
	c.inv.Sinks = append(c.inv.Sinks, Sink{Kind: "model", At: at.place(), Func: fn})
	key := bodyKey{fn, at.file}
	if c.models[key] {
		return
	}
	if c.models == nil {
		c.models = map[bodyKey]bool{}
	}
	c.models[key] = true
	name := lastName(fn)
	if fn == "" {
		name = path.Base(at.file)
	}
	c.add("model", name, at, fn, o)
}

// finishServices makes entries of the methods of a registered service.
func (c *collector) finishServices(registered map[string]bool) {
	var methods map[string][]string
	done := map[string]bool{}
	for _, s := range c.goCode.services {
		_, typ := c.resolve(s.ref)
		typ = strings.TrimPrefix(typ, "*")
		if typ != "" && done[typ] {
			continue // its methods are listed once
		}
		done[typ] = true
		if methods == nil {
			methods = map[string][]string{}
			had := map[string]bool{}
			for _, sym := range c.index.facts.Symbols {
				tick()
				if !had[sym.FQN] && sym.Kind == "method" && sym.Language == "go" && unicode.IsUpper([]rune(lastName(sym.FQN) + " ")[0]) {
					t := sym.FQN[:strings.LastIndexByte(sym.FQN, '.')]
					had[sym.FQN] = true
					methods[t] = append(methods[t], sym.FQN)
				}
			}
		}
		n := 0
		for _, fn := range methods[typ] {
			if !registered[fn] && c.goCode.input[fn] {
				registered[fn] = true
				at := s.at
				at.name = "registration"
				c.add("rpc", lastName(typ)+"."+lastName(fn), s.at, fn, origin{handler: c.index.bodiesOf(fn), through: []piece{at}})
				n++
			}
		}
		if n == 0 {
			c.loose(s.at)
		}
	}
}

// unregistered adds the functions that have the form of a web handler and are
// neither registered in a way read here nor called by the project: one of a
// list of routes, or one handed over by a name that could not be followed.
func (c *collector) unregistered(registered map[string]bool) {
	called := map[string]bool{}
	for file, uses := range c.index.uses {
		if c.index.files[file].Language != "go" {
			continue
		}
		for _, u := range uses.list {
			tick()
			if u.called && u.kind == useMember {
				called["."+u.name] = true
			} else if u.called {
				called[u.ref.base] = true
			}
		}
	}
	for _, s := range c.index.facts.Symbols {
		if s.Language != "go" || !c.goCode.handlers[s.FQN] || registered[s.FQN] || called[s.FQN] || s.Kind == "method" && called["."+lastName(s.FQN)] {
			continue
		}
		src := c.index.files[s.File]
		if src == nil || src.Test || src.Generated {
			continue
		}
		bodies := c.index.bodiesIn(s.FQN, s.File)
		if len(bodies) == 0 {
			continue
		}
		registered[s.FQN] = true
		c.add("http", s.Name, bodies[0], s.FQN, origin{handler: bodies})
	}
}
