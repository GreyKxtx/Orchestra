package checks

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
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
	contractsGoServer  = regexp.MustCompile(`(?i)^(?:r|e|g|m|v\d+|app|api|srv|\w*(?:router|mux|engine|group|routes|server|echo|fiber)|with|group)$`)
	contractsGoMessage = map[string]bool{"Register": true, "RegisterMethod": true, "RegisterHandler": true, "OnRequest": true, "OnNotification": true}
	// contractsGoFirst takes the method of HTTP before the address.
	contractsGoFirst   = map[string]bool{"Handle": true, "HandleFunc": true, "Handler": true, "HandlerFunc": true, "Add": true, "Method": true, "MethodFunc": true, "HandlePath": true, "Match": true}
	contractsGoMethods = regexp.MustCompile(`^[A-Z]+(?:, ?[A-Z]+)*$`)
	// contractsGoLog is what only writes a path down.
	contractsGoLog = regexp.MustCompile(`(?i)^(?:log|logger|slog|zap|zerolog|l|lg|span|trace|tracer|metrics?|fmt|t)$`)
	// contractsGoWraps are the packages that put something around a router and
	// give it no route, contractsGoGives what gives some all the same.
	contractsGoWraps  = regexp.MustCompile(`(?:^|/)(?:middleware|cors|gorilla/handlers|nosurf|csrf|sessions?|gzip|compress|secure|httprate|tollbooth|otel\w*|sentry\w*|sentry-go/\w+|h2c|alice|http3|autotls|httplog|requestid|logger|recover|limiter|helmet|etag|timeout)(?:/v\d+)?$`)
	contractsGoGives  = regexp.MustCompile(`Static|Proxy|Rewrite|Profiler|FileSystem`)
	contractsGoTypes  = regexp.MustCompile(`^(?:I?Router|ServeMux|Mux|Engine|Echo|App|RouterGroup|IRoutes|IRouter|Group)$`)
	contractsGoMakes  = regexp.MustCompile(`^(?:New(?:Router|ServeMux|Mux|WithConfig)?|Default|Group|Subrouter|DefaultServeMux)$`)
	contractsGoRoutes = regexp.MustCompile(`(?i)^(?:\w*(?:router|mux|engine))$`)
	// contractsGoOther are frameworks whose routes are not read, and the
	// packages that give the default mux routes by being imported.
	contractsGoOther = regexp.MustCompile(`(?i)(?:beego|revel|goa\.design|go-zero|go-kratos|fasthttp|/iris|gobuffalo|/huma|gqlgen|connectrpc|twirp|go-restful|ogen-go|go-swagger|gorilla/rpc)|^(?:net/http/pprof|expvar)$`)
	// contractsGoKnown are the routers that are read: in a file with one, a
	// router may have any name.
	contractsGoKnown  = regexp.MustCompile(`go-chi/chi|gin-gonic/gin|labstack/echo|gofiber/fiber|gorilla/mux|julienschmidt/httprouter`)
	contractsGoSender = map[string]bool{"call": true, "request": true, "send": true, "notify": true, "invoke": true, "sendrequest": true, "sendnotification": true}
)

type contractsGo struct {
	f       *rules.File
	set     *token.FileSet
	facts   *contractsFacts
	imports map[string]string
	symbol  string
	routes  bool              // a router that is read is imported
	used    map[ast.Node]bool // texts that are part of a known use, and paths of requests that were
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
		g.imports[called] = strings.Clone(of)
		facts.Open = facts.Open || contractsGoOther.MatchString(of)
		g.routes = g.routes || contractsGoKnown.MatchString(of)
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			g.symbol = fn.Name.Name
			g.hands(fn.Type, fn.Body, map[string]bool{})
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
	case *ast.AssignStmt:
		for i, to := range n.Lhs {
			if s, ok := to.(*ast.SelectorExpr); ok && s.Sel.Name == "Handler" && len(n.Lhs) == len(n.Rhs) {
				g.answers(n.Rhs[i])
			}
		}
	case *ast.CompositeLit:
		if contractsGoLast(n.Type) == "Server" {
			g.server(n)
		}
		if _, ok := n.Type.(*ast.MapType); ok || n.Type == nil {
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok && contractsGoHandles(kv.Value) {
					g.use(contractsHandles, kv.Key)
				}
			}
		}
	case *ast.SwitchStmt:
		if n.Tag != nil && contractsGoPath(n.Tag) {
			g.used[n.Tag] = !slices.ContainsFunc(n.Body.List, func(c ast.Stmt) bool {
				return slices.ContainsFunc(c.(*ast.CaseClause).List, func(e ast.Expr) bool { return !g.isKnown(e) })
			})
		}
		if n.Tag != nil && contractsGoTag.MatchString(contractsGoLast(n.Tag)) {
			for _, c := range n.Body.List {
				for _, name := range c.(*ast.CaseClause).List {
					g.use(contractsHandles, name)
				}
			}
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			g.compared(n.X, n.Y)
			g.compared(n.Y, n.X)
		}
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
		if n.Sel.Name == "ReverseProxy" || contractsGoPath(n) && !g.used[n] {
			g.facts.Open = true // by hand, in a way of its own
		}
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
	g.path(what, on, n)
	last := len(args) > 0 && contractsGoHandles(args[len(args)-1])
	serves := contractsGoServer.MatchString(on)
	switch {
	case on == "http" && (what == "Get" || what == "Post" || what == "Head" || what == "PostForm") && len(args) > 0:
		g.use(contractsFetches, args[0])
	case on == "http" && what == "NewRequest" && len(args) == 3:
		g.use(contractsFetches, args[1])
	case on == "http" && what == "NewRequestWithContext" && len(args) == 4:
		g.use(contractsFetches, args[2])
	case contractsGoRouter[what] && contractsGoClient.MatchString(on) && len(args) > 0:
		g.use(contractsAsks, args[0])
	case contractsGoFirst[what] && len(args) > 2 && last && (g.isMethod(args[0]) || serves && what != "Add" && !g.isPath(args[0])):
		g.route(args[1], true)
	case contractsGoRouter[what] && len(args) > 1 && last:
		_, function := args[len(args)-1].(*ast.FuncLit)
		g.route(args[0], serves || function || what == strings.ToUpper(what) || g.routes && contractsGoLast(args[0]) != "ctx")
	case contractsGoHandler[what] && len(args) > 1 && last:
		_, variable := args[0].(*ast.Ident) // Handle(ctx, …) and the like
		g.use(contractsHandles, args[0])
		g.facts.Uses[len(g.facts.Uses)-1].Opens = what == "HandleFunc" || what == "Handle" && (serves || !variable)
		g.facts.Uses[len(g.facts.Uses)-1].OpensMessages = contractsGoMessage[what]
	case what == "Path" && len(args) == 1 && g.isPath(args[0]):
		g.route(args[0], true)
	case what == "Subrouter":
		if f, ok := n.Fun.(*ast.SelectorExpr); ok {
			g.used[f.X] = true // a prefix, and routes below it that are read
		}
	case what == "PathPrefix" && len(args) == 1:
		g.below(args[0])
		g.facts.Open = g.facts.Open || !g.used[n]
	case (what == "Route" || what == "Group") && len(args) > 0:
		g.below(args[0])
		for _, a := range args[1:] {
			g.given(a)
		}
	case what == "Mount" && len(args) > 0:
		g.below(args[0])
		g.given(args[len(args)-1])
	case what == "Use" && serves:
		for _, a := range args {
			g.wrapped(a)
		}
	case (what == "NotFound" || what == "NoRoute" || what == "NotFoundHandler") && serves && last:
		g.facts.Rest = true
	case (what == "ListenAndServe" || what == "ListenAndServeTLS" || serves && (what == "Run" || what == "Start" || what == "StartTLS")) && len(args) > 0:
		g.facts.Listens = append(g.facts.Listens, g.name(args[0]))
		if len(args) > 1 {
			g.answers(args[len(args)-1])
		}
	case what == "Listen" && (serves || on == "net" || on == "tls") && len(args) > 0:
		g.facts.Listens = append(g.facts.Listens, g.name(args[min(1, len(args)-1)]))
	case contractsGoSender[strings.ToLower(what)]:
		// The context comes first, and then the name.
		for _, a := range args[:min(2, len(args))] {
			if name := g.name(a); len(name) > 0 && (name[0].Lit != "" || name[0].Ref != "" && contractsGoLast(a) != "ctx") {
				g.use(contractsSends, a)
				return
			}
		}
	case serves && slices.ContainsFunc(args, g.isPath):
		g.facts.Open = true // Static("/assets", …) and what else there is
	}
}

func (g *contractsGo) route(name ast.Expr, opens bool) {
	g.use(contractsRoutes, name)
	if lit, ok := name.(*ast.BasicLit); ok && lit.Value == `""` {
		g.facts.Uses[len(g.facts.Uses)-1].Name = contractsName{{Lit: "/"}} // the top of a group
	}
	g.facts.Uses[len(g.facts.Uses)-1].Opens = opens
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
