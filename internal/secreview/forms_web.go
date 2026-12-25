package secreview

import (
	"path"
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// Entries of a script that are no call of a router: what a file exports under a
// name somebody outside knows, and what a decorator makes of a method.

// webClass is a class with decorators on it or in it.
type webClass struct {
	node    *sitter.Node
	marks   []*sitter.Node
	methods []webMethod
}

type webMethod struct {
	node  *sitter.Node
	marks []*sitter.Node
}

var (
	reHTTPMark    = regexp.MustCompile(`^(Get|Post|Put|Patch|Delete|Head|Options|All)$`)
	reMessageMark = regexp.MustCompile(`^(MessagePattern|EventPattern|SubscribeMessage|GrpcMethod|GrpcStreamMethod)$`)
	reCallMark    = regexp.MustCompile(`^(Query|Mutation|Subscription|ResolveField|FieldResolver)$`)
	// These say nothing of what comes in.
	reQuietMark = regexp.MustCompile(`^(Injectable|Module|Global|Catch|Controller|Resolver|WebSocketGateway)$`)
	reProcedure = regexp.MustCompile(`(?i)procedure$`)
	reResolvers = regexp.MustCompile(`(?i)resolvers?$`)
	reMarkName  = regexp.MustCompile(`^[A-Za-z_]\w{0,30}$`)
)

// noteClass keeps a class whose decorators have to be looked at. Those of an
// exported one hang on the export.
func (w *webFile) noteClass(n *sitter.Node) {
	c := webClass{node: n, marks: w.above[n.StartByte()]}
	found := len(c.marks) > 0
	for _, k := range kids(n) {
		if k.Type() == "decorator" {
			c.marks = append(c.marks, k)
			found = true
		}
	}
	var marks []*sitter.Node
	for _, k := range kids(n.ChildByFieldName("body")) {
		switch k.Type() {
		case "decorator":
			marks = append(marks, k)
			continue
		case "method_definition":
			if len(marks) > 0 {
				c.methods = append(c.methods, webMethod{k, marks})
				found = true
			}
		}
		marks = nil
	}
	if found {
		w.classes = append(w.classes, c)
	}
}

// mark is the name of a decorator and what it is given.
func (w *webFile) mark(n *sitter.Node) (name string, args []*sitter.Node) {
	k := kids(n)
	if len(k) == 0 {
		return "", nil
	}
	if k[0].Type() == "call_expression" {
		return lastName(w.ending(k[0].ChildByFieldName("function"))), kids(k[0].ChildByFieldName("arguments"))
	}
	return lastName(w.ending(k[0])), nil
}

func literalName(s string) written { return written{parts: []writtenPart{{text: s}}} }

// markPath is the path a decorator is given, in a text or as path or cmd.
func (w *webFile) markPath(args []*sitter.Node) written {
	if len(args) == 0 {
		return written{}
	}
	if args[0].Type() == "object" {
		for _, k := range kids(args[0]) {
			if key := w.pairKey(k); key == "path" || key == "cmd" {
				return w.written(k.ChildByFieldName("value"), 0)
			}
		}
		return written{}
	}
	return w.written(args[0], 0)
}

func slashed(p written) written {
	if len(p.parts) > 0 && !strings.HasPrefix(p.parts[0].text, "/") || p.loose {
		return literalName("/").plus(p)
	}
	return p
}

// decorated reads the classes with decorators.
func (w *webFile) decorated() {
	for _, c := range w.classes {
		tick()
		class := w.word(c.node.ChildByFieldName("name"))
		prefix, resolver := written{}, false
		for _, m := range c.marks {
			name, args := w.mark(m)
			switch name {
			case "Controller":
				prefix = slashed(w.markPath(args))
			case "Resolver":
				resolver = true
			}
			if !reQuietMark.MatchString(name) && len(c.methods) == 0 {
				w.notRead(name)
			}
		}
		head := w.piece(c.node, class) // the class without its body, for what stands before it
		if len(c.marks) > 0 {
			head.line = min(head.line, lineOf(c.marks[0]))
		}
		if body := c.node.ChildByFieldName("body"); body != nil {
			head.end = max(head.line, min(lineOf(body), head.end))
		}
		for _, m := range c.methods {
			method := class + "." + w.word(m.node.ChildByFieldName("name"))
			at := w.piece(m.node, method)
			at.line = min(at.line, lineOf(m.marks[0]))
			at.owner = bodyKey{w.src.Path + "::" + method, w.src.Path}
			h := webHandler{lit: &at, written: method}
			e := webEntry{at: at, handler: h, sure: true, class: &head}
			before := len(w.web.pending)
			var others []string
			for _, d := range m.marks {
				name, args := w.mark(d)
				switch {
				case reHTTPMark.MatchString(name):
					e.kind, e.method = "http", strings.ToUpper(name)
					if e.method == "ALL" {
						e.method = ""
					}
					e.name = prefix.plus(slashed(w.markPath(args)))
					if len(e.name.parts) == 0 && !e.name.loose {
						e.name = literalName("/")
					}
					w.pend(e)
				case reMessageMark.MatchString(name):
					e.kind, e.method, e.name = "message", "", w.markPath(args)
					w.pend(e)
				case reCallMark.MatchString(name) && resolver:
					e.kind, e.method, e.name = "rpc", "", literalName(method)
					w.pend(e)
				default:
					others = append(others, name)
				}
			}
			if len(w.web.pending) == before {
				for _, name := range others {
					w.notRead(name)
				}
			}
		}
	}
}

// notRead tells of a decorator that has no rules here.
func (c *collector) notRead(name string) {
	if !reMarkName.MatchString(name) {
		name = "other"
	}
	c.unreadForm("@" + name)
}

const maxNamedForms = 40 // a stranger's words, and a list of them has no end

func (c *collector) unreadForm(name string) {
	if c.inv.Unread[name] == 0 {
		if c.forms++; c.forms > maxNamedForms {
			name = "@other"
		}
	}
	c.inv.Unread[name]++
}

// exportedNames are the functions and constants a file exports where they are
// declared.
func (w *webFile) exportedNames(visit func(name string, at *sitter.Node)) {
	for _, n := range w.exports {
		for _, k := range kids(n) {
			switch k.Type() {
			case "function_declaration":
				visit(w.word(k.ChildByFieldName("name")), k)
			case "lexical_declaration", "variable_declaration":
				for _, d := range kids(k) {
					if name := d.ChildByFieldName("name"); name != nil && name.Type() == "identifier" {
						visit(w.word(name), d)
					}
				}
			}
		}
	}
}

// byExport reads what is known by the name it is exported under.
func (w *webFile) byExport() {
	named := func(kind, name, fn string, at *sitter.Node) {
		w.pend(webEntry{kind: kind, name: literalName(name), at: w.piece(at, ""), handler: webHandler{path: []string{fn}, written: fn}, found: true})
	}
	folder := "/" + dirOf(w.src.Path) + "/"
	routes := strings.Index(folder, "/app/routes/")
	w.exportedNames(func(name string, at *sitter.Node) {
		switch {
		case name == "handler":
			named("message", name, name, at)
		case routes >= 0 && (name == "action" || name == "loader"):
			stem := strings.TrimSuffix(path.Base(w.src.Path), path.Ext(w.src.Path))
			named("http", name+" "+folder[routes+len("/app/routes"):]+stem, name, at)
		}
	})
	for _, n := range w.assigns { // exports.handler = …
		if to := w.names(n.ChildByFieldName("left")); len(to) > 1 && to[len(to)-1] == "handler" && (to[0] == "exports" || to[0] == "module") {
			if h := w.handler(n.ChildByFieldName("right"), 0); h.lit != nil || h.path != nil {
				w.pend(webEntry{kind: "message", name: literalName("handler"), at: w.piece(n, ""), handler: h, found: true})
			}
		}
	}
	for _, n := range w.exports { // export default { fetch() {} }
		if v := n.ChildByFieldName("value"); v != nil {
			w.fetches(v)
		}
	}
	for _, n := range w.directives { // "use server"
		if at := w.piece(n, ""); at.owner.fqn != "" {
			w.pend(webEntry{kind: "rpc", name: literalName(lastName(at.owner.fqn)), at: at, handler: webHandler{path: []string{strings.TrimPrefix(at.owner.fqn, at.file+"::")}}, found: true})
			continue
		}
		w.exportedNames(func(name string, at *sitter.Node) { named("rpc", name, name, at) })
	}
}

// fetches is a server given as an object with what it does with a request.
func (w *webFile) fetches(n *sitter.Node) {
	for _, k := range w.objectOf(n) {
		h := webHandler{}
		switch {
		case k.Type() == "method_definition" && w.word(k.ChildByFieldName("name")) == "fetch":
			p := w.piece(k, "fetch")
			h.lit = &p
		case w.pairKey(k) == "fetch":
			h = w.handler(k.ChildByFieldName("value"), 0)
		default:
			continue
		}
		w.pend(webEntry{kind: "http", name: literalName("/"), at: w.piece(k, ""), handler: h, found: true})
	}
}

// moreCalls reads the calls that register something and are no router's.
func (w *webFile) moreCalls(n, on *sitter.Node, name string, args []*sitter.Node, e webEntry) {
	last := len(args) - 1
	switch {
	case name == "createServer":
		e.kind, e.name, e.quiet = "http", literalName("/"), true
		w.pend(e)
	case name == "serve" && last == 0:
		w.fetches(args[0])
	case name == "route" && on != nil && last == 0 && args[0].Type() == "object":
		e.kind, e.handler, e.router, e.given = "http", webHandler{}, w.router(on), w.isGiven(on)
		for _, k := range kids(args[0]) {
			v := k.ChildByFieldName("value")
			switch key := w.pairKey(k); key {
			case "url", "path":
				e.name = w.written(v, 0)
			case "method":
				if e.method, _ = w.plain(v); e.method == "" {
					e.method = "(several)"
				}
			case "handler":
				e.handler = w.handler(v, 0)
			case "preHandler", "onRequest", "preValidation", "preParsing":
				e.behind = append(e.behind, w.handlers([]*sitter.Node{v})...)
			}
			if k.Type() == "method_definition" && w.word(k.ChildByFieldName("name")) == "handler" {
				p := w.piece(k, "handler")
				e.handler = webHandler{lit: &p}
			}
		}
		if e.sure = true; len(e.name.parts) > 0 || e.name.loose {
			w.pend(e)
		}
	case name == "on" && on != nil && last >= 2:
		e.kind, e.method, e.name, e.sure = "http", w.verbs(args[0]), w.written(args[1], 0), true
		e.router, e.given, e.behind = w.router(on), w.isGiven(on), w.handlers(args[2:last])
		w.pend(e)
	case (name == "query" || name == "mutation" || name == "subscription") && on != nil:
		if key := w.called[spanOf(n)]; key != "" && reProcedure.MatchString(w.chained(on)) {
			e.kind, e.name, e.sure = "rpc", literalName(key), true
			w.pend(e)
		}
	case strings.HasPrefix(name, "useGlobal"):
		w.web.global = true
	}
}

// verbs is what a route given its verb as a word, or a list of them, is asked
// with; "" when it is no verb.
func (w *webFile) verbs(n *sitter.Node) string {
	if verb, ok := w.plain(n); ok && reVerb.MatchString(verb) {
		return verb
	}
	if n.Type() != "array" {
		return ""
	}
	several := ""
	for _, k := range kids(n) {
		if verb, _ := w.plain(k); !reVerb.MatchString(verb) {
			return ""
		}
		several = "(several)"
	}
	return several
}

// chained is the name a chain of calls begins with.
func (w *webFile) chained(n *sitter.Node) string {
	for range maxDepth {
		tick()
		if n == nil {
			return ""
		}
		switch n.Type() {
		case "call_expression":
			n = n.ChildByFieldName("function")
		case "member_expression":
			if p := w.word(n.ChildByFieldName("property")); reProcedure.MatchString(p) {
				return p
			}
			n = n.ChildByFieldName("object")
		default:
			return w.word(n)
		}
	}
	return ""
}

// resolvers reads const resolvers = { Query: { orders() {} } }.
func (w *webFile) resolvers(name string, value *sitter.Node) {
	if !reResolvers.MatchString(name) {
		return
	}
	for _, of := range w.objectOf(value) {
		kind := w.pairKey(of)
		if kind != "Query" && kind != "Mutation" && kind != "Subscription" {
			continue
		}
		for _, k := range w.objectOf(of.ChildByFieldName("value")) {
			e := webEntry{kind: "rpc", at: w.piece(k, ""), found: true}
			switch k.Type() {
			case "pair":
				e.name, e.handler = literalName(kind+"."+w.key(k)), w.handler(k.ChildByFieldName("value"), 0)
			case "method_definition":
				p := w.piece(k, w.word(k.ChildByFieldName("name")))
				e.name, e.handler = literalName(kind+"."+p.name), webHandler{lit: &p}
			case "shorthand_property_identifier":
				e.name, e.handler = literalName(kind+"."+w.word(k)), webHandler{path: []string{w.word(k)}, written: w.word(k)}
			default:
				continue
			}
			w.pend(e)
		}
	}
}
