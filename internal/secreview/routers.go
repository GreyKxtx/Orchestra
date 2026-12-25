package secreview

import (
	"go/ast"
	"regexp"
	"slices"
	"strings"
)

// A Go router is often made in one function, given its checks in another and
// its routes in a third. Here the three are put together where it is certain,
// and where it is not, the entry says so: a check that stands before a route
// and is not in its packet would be reported as missing.

var (
	joinedPath = strings.NewReplacer("//", "/")
	// reVerbInside is a method that a prefix was put before: /apiGET /x.
	reVerbInside = regexp.MustCompile(`^(/\S*)(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) (/.*)$`)
)

const unknownBefore = "what stands before the router is not known"

// goUnder is what a route or a router is under.
type goUnder struct {
	prefix  written
	behind  []goHandler
	routers []string // all on the way, in uses
	types   []string // what is known of their types
	// root is the last of them, and what it was given where that is a local
	// name.
	root  string
	made  goRef
	given bool // to the function around
}

// goMount puts a router under another one.
type goMount struct {
	goUnder
	child goHandler
	// strips: the child's routes do not have the prefix in them.
	strips bool
	// Of a router given to a function: which function, and which of its
	// arguments.
	callee goRef
	index  int
}

// call notes where a router is given to a function, put under another one, or
// served.
func (g *goFile) tie(n *ast.CallExpr) {
	name := ""
	if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
		name = sel.Sel.Name
		switch {
		case name == "Mount" && len(n.Args) == 2, name == "Handle" && len(n.Args) == 2 && !g.takesFunction(n.Args[1]):
			m := goMount{goUnder: g.under(sel.X), child: g.handler(n.Args[1], 0), strips: name == "Mount"}
			m.prefix = m.prefix.plus(g.text(n.Args[0], 0))
			g.goCode.mounts = append(g.goCode.mounts, m)
			return
		case name == "Handler" && len(n.Args) == 1:
			if m := (goMount{goUnder: g.under(sel.X), child: g.handler(n.Args[0], 0)}); len(m.prefix.parts) > 0 {
				g.goCode.mounts = append(g.goCode.mounts, m)
				return
			}
		case strings.HasPrefix(name, "ListenAndServe") || name == "Serve" || name == "ServeTLS":
			for _, a := range n.Args[:min(len(n.Args), 4)] {
				g.serves(a, n)
			}
		}
	}
	var callee goRef
	for i, a := range n.Args[:min(len(n.Args), maxDepth)] {
		switch a.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.CallExpr:
		default:
			continue
		}
		if t := g.ref(a, 0).String(); !reRouterLib.MatchString(t) && !reRouterName.MatchString(t) && !g.isChild(a) {
			continue
		}
		if callee.base == "" {
			if callee = g.ref(n.Fun, 0); callee.base == "" {
				return
			}
		}
		g.goCode.passes = append(g.goCode.passes, goMount{goUnder: g.under(a), callee: callee, index: i})
	}
}

// isChild: a name that Route or Group gave a function written there.
func (g *goFile) isChild(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Obj != nil && g.children[id.Obj] != nil
}

// returns notes the router a function gives back.
func (g *goFile) returns(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		tick()
		if _, inner := n.(*ast.FuncLit); inner || g.ctx.Err() != nil {
			return false
		}
		r, ok := n.(*ast.ReturnStmt)
		if !ok || len(r.Results) == 0 {
			return true
		}
		if id, ok := r.Results[0].(*ast.Ident); ok && id.Name == "nil" && id.Obj == nil {
			return true
		}
		key := g.router(r.Results[0])
		if had, ok := g.goCode.returned[g.fn]; ok && had != key {
			key = ""
		}
		g.goCode.returned[g.fn] = key
		g.goCode.returnedBy[key] = true
		return true
	})
}

func (g *goFile) takesFunction(e ast.Expr) bool {
	_, lit := e.(*ast.FuncLit)
	return lit
}

// serves notes what a server gives all it gets to: auth(log(mux)), or a
// function for every path.
func (g *goFile) serves(e ast.Expr, at ast.Node) {
	h := g.handler(e, 0)
	g.goCode.served = append(g.goCode.served, h)
	g.pend(goEntry{kind: "http", name: written{parts: []writtenPart{{text: "/"}}}, at: g.piece(at, ""), handler: h, serves: true})
}

// ---- when all files were read ----

// tied is a router with what is known of its place.
type tied struct {
	mounts []goMount
	served bool
	same   []string // the names it has in the functions it is given to
}

// routers looks up what was noted of them.
func (c *collector) routers() map[string]*tied {
	code := c.goCode
	out := map[string]*tied{}
	of := func(key string) *tied {
		if out[key] == nil {
			out[key] = &tied{}
		}
		return out[key]
	}
	for _, e := range code.pending {
		for _, r := range e.routers {
			code.isRouter[r] = true
		}
	}
	for _, m := range slices.Concat(code.mounts, code.passes) {
		tick()
		for _, r := range m.routers {
			code.isRouter[r] = true
		}
	}
	for _, p := range code.passes {
		tick()
		fn, _ := c.resolve(p.callee)
		if keys := code.params[fn]; p.index < len(keys) {
			key := keys[p.index]
			code.isRouter[key] = true
			of(key).mounts = append(of(key).mounts, p)
			if len(p.routers) > 0 {
				of(p.routers[0]).same = append(of(p.routers[0]).same, key)
			}
		}
	}
	for _, m := range code.mounts {
		if key, around, strips, ok := c.routerOf(m.child, 0); ok {
			m.behind = append(slices.Clip(m.behind), around...)
			m.strips = m.strips || strips
			of(key).mounts = append(of(key).mounts, m)
		}
	}
	for _, h := range code.served {
		if key, around, _, ok := c.routerOf(h, 0); ok {
			code.uses[key] = append(code.uses[key], around...)
			of(key).served = true
		}
	}
	return out
}

// routerOf finds the router a value is, or has in its wrappers.
func (c *collector) routerOf(h goHandler, depth int) (key string, around []goHandler, strips, ok bool) {
	tick()
	if h.key != "" && c.goCode.isRouter[h.key] {
		return h.key, nil, false, true
	}
	if !h.call || depth > maxDepth/2 {
		return "", nil, false, false
	}
	fn, _ := c.resolve(h.ref)
	if key = c.makes(fn); key != "" {
		return key, nil, false, true
	}
	for _, a := range slices.Backward(h.args) {
		if key, around, strips, ok = c.routerOf(a, depth+1); ok {
			if h.ref.base == "net/http.StripPrefix" {
				return key, around, true, true
			}
			return key, append([]goHandler{{lit: h.lit, ref: h.ref, web: h.web, input: h.input, written: h.written}}, around...), strips, true
		}
	}
	return "", nil, false, false
}

// makes is the router a function made and gives back. One it was given is not.
func (c *collector) makes(fn string) string {
	key := c.goCode.returned[fn]
	if fn == "" || slices.Contains(c.goCode.params[fn], key) {
		return ""
	}
	return key
}

// before is all that stands before the routes of a router, and the prefix they
// are under. known is false when there may be more.
func (c *collector) before(u goUnder, ties map[string]*tied) (prefix written, behind []goHandler, known bool) {
	code := c.goCode
	prefix, behind = u.prefix, slices.Clip(u.behind)
	uses := func(keys []string) {
		for _, key := range keys {
			tick()
			behind = append(behind, code.uses[key][:min(len(code.uses[key]), maxBehind+1)]...)
			if t := ties[key]; t != nil { // what a function did to it that it was given to
				for _, same := range t.same[:min(len(t.same), maxDepth)] {
					behind = append(behind, code.uses[same][:min(len(code.uses[same]), maxBehind+1)]...)
				}
			}
		}
	}
	uses(u.routers)
	for range maxDepth {
		tick()
		var t tied
		if ties[u.root] != nil {
			t = *ties[u.root]
		}
		if n := len(u.made.ops); n > 0 && len(t.mounts) == 0 {
			fn, _ := c.resolve(goRef{base: u.made.base, typed: u.made.typed, ops: u.made.ops[:n-1]})
			if key := c.makes(fn); key != "" && key != u.root {
				uses([]string{key})
			}
		}
		if len(t.mounts) == 0 {
			_, returned := code.returnedBy[u.root]
			return prefix, behind, t.served || !u.given && !returned
		}
		if len(t.mounts) > 1 {
			return prefix, behind, false
		}
		m := t.mounts[0]
		if m.callee.base != "" || m.strips {
			prefix = m.prefix.plus(prefix)
		}
		behind = append(behind, m.behind...)
		uses(m.routers)
		u = m.goUnder
	}
	return prefix, behind, false
}
