package checks

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	contractsScriptVerb    = regexp.MustCompile(`^(?:get|post|put|patch|delete|del|head|options|all)$`)
	contractsScriptClient  = regexp.MustCompile(`(?i)(?:http|axios|api|client|\$|ky|got|superagent|request|fetch\w*)$`)
	contractsScriptServer  = regexp.MustCompile(`(?i)(?:app|router?s?|server|fastify|middlewares)$`)
	contractsScriptWrapper = regexp.MustCompile(`^(?:\w*[fF]etch\w*|api|http|\w+Api|request|useSWR)$`)
	contractsScriptHandler = regexp.MustCompile(`^(?:on|addListener|handle|once|register|registerMethod|onRequest|onNotification|addHandler|setRequestHandler|addMethod)$`)
	contractsScriptSender  = regexp.MustCompile(`^(?:send|request|call|notify|invoke|sendRequest|sendNotification)$`)
	contractsScriptTag     = regexp.MustCompile(`(?i)^(?:\w*method|\w*type|kind|action|event|cmd|command|op|topic|channel|name)$`)
	contractsNextApp       = regexp.MustCompile(`(?:^|/)app/(.*?)/?route\.[jt]sx?$`)
	contractsNextPages     = regexp.MustCompile(`(?:^|/)pages/(api/.*)\.[jt]s$`)
	contractsSvelte        = regexp.MustCompile(`(?:^|/)routes/(.*?)/?\+server\.[jt]s$`)
	contractsGroup         = regexp.MustCompile(`(?:^|/)\([^)/]*\)`) // a folder that is no part of the address
)

type contractsScriptReader struct {
	f     *rules.File
	facts *contractsFacts
	used  map[uint32]bool // where the texts of known uses start

	called  map[string]contractsScriptName // what the names of the file are
	set     map[string]bool                // what is set again, as it is written
	made    map[string]string              // the library a constant is a thing of
	routers map[string]bool                // the names of what looks like a router made here
	framed  map[string]bool                // and of those a known library made
	wires   map[string]bool                // and of channels
	isRoute bool                           // the file is a route by its place
}

func contractsReadScript(f *rules.File, facts *contractsFacts) {
	isRoute := false
	for _, of := range []*regexp.Regexp{contractsNextApp, contractsNextPages, contractsSvelte} {
		if m := of.FindStringSubmatch(f.Path); m != nil {
			isRoute = true
			address := contractsGroup.ReplaceAllString("/"+strings.TrimSuffix(m[1], "/index"), "")
			facts.Uses = append(facts.Uses, contractsUse{Form: contractsRoutes, Name: contractsName{{Lit: path.Clean("/" + address)}}, Line: 1})
			break
		}
	}
	root, err := f.Tree()
	if err != nil {
		return
	}
	r := &contractsScriptReader{f: f, facts: facts, used: map[uint32]bool{}, called: map[string]contractsScriptName{}, set: map[string]bool{},
		made: map[string]string{}, routers: map[string]bool{}, framed: map[string]bool{}, wires: map[string]bool{}, isRoute: isRoute}
	f.Walk(root, r.names)
	f.Walk(root, r.makes)
	f.Walk(root, r.visit)
}

func (r *contractsScriptReader) text(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	return n.Content(r.f.Src)
}

// parts are the named nodes right below n.
func (r *contractsScriptReader) parts(n *sitter.Node) (out []*sitter.Node) {
	top := true
	r.f.Walk(n, func(c *sitter.Node) bool {
		if top {
			top = false
			return true
		}
		if c.IsNamed() && c.Type() != "comment" {
			out = append(out, c)
		}
		return false
	})
	return out
}

func (r *contractsScriptReader) visit(n *sitter.Node) bool {
	r.ways(n)
	switch n.Type() {
	case "import_statement":
		return false
	case "type_annotation", "interface_declaration", "type_alias_declaration":
		return false
	case "lexical_declaration":
		if !bytes.HasPrefix(r.f.Src[n.StartByte():], []byte("const")) {
			break
		}
		for _, d := range r.parts(n) {
			if d.Type() == "variable_declarator" {
				r.constant(r.text(d.ChildByFieldName("name")), d.ChildByFieldName("value"), 0)
			}
		}
	case "call_expression":
		r.call(n)
	case "new_expression":
		if args := r.parts(n.ChildByFieldName("arguments")); len(args) > 0 {
			switch r.text(n.ChildByFieldName("constructor")) {
			case "WebSocket", "EventSource":
				r.use(contractsAsks, args[0])
			}
		}
	case "pair":
		if r.isFunction(n.ChildByFieldName("value")) {
			r.use(contractsHandles, n.ChildByFieldName("key"))
		}
	case "method_definition":
		if name := n.ChildByFieldName("name"); name != nil && name.Type() == "string" {
			r.use(contractsHandles, name)
		}
	case "switch_statement":
		r.cases(n)
	case "binary_expression":
		if op := r.text(n.ChildByFieldName("operator")); (op == "===" || op == "==") && contractsScriptTag.MatchString(r.last(n.ChildByFieldName("left"))) {
			r.use(contractsHandles, n.ChildByFieldName("right"))
		}
	case "string", "template_string":
		if !r.used[n.StartByte()] {
			r.named(n)
		}
		return n.Type() != "string"
	case "member_expression":
		// A constant handed on is a name in use, too.
		if c := r.f.Src[n.StartByte()]; !r.used[n.StartByte()] && n.EndByte()-n.StartByte() < 80 && c >= 'A' && c <= 'Z' {
			r.facts.Named = append(r.facts.Named, r.name(n))
		}
	}
	return true
}

// constant notes what a constant says, and what those say that are in it:
// API.users of const API = {users: "/users"}.
func (r *contractsScriptReader) constant(name string, value *sitter.Node, depth int) {
	if value == nil || name == "" || depth > 3 {
		return
	}
	switch value.Type() {
	case "as_expression", "satisfies_expression", "parenthesized_expression":
		if in := r.parts(value); len(in) > 0 {
			r.constant(name, in[0], depth)
		}
	case "call_expression": // Object.freeze({…})
		if args := r.parts(value.ChildByFieldName("arguments")); r.text(value.ChildByFieldName("function")) == "Object.freeze" && len(args) == 1 {
			r.constant(name, args[0], depth)
		}
	case "object":
		if slices.ContainsFunc(r.parts(value), func(p *sitter.Node) bool { return p.Type() == "spread_element" }) {
			return // it has more, and may have the same again
		}
		for _, p := range r.parts(value) {
			if p.Type() == "pair" {
				r.constant(name+"."+strings.Trim(r.text(p.ChildByFieldName("key")), `"'`), p.ChildByFieldName("value"), depth+1)
			}
		}
	case "string", "template_string", "binary_expression", "identifier", "member_expression":
		root, _, _ := strings.Cut(name, ".")
		is, once := r.known(root)
		if !once || !is.constant || r.set[root] || r.set[name] {
			return // nobody can tell which of that name is meant
		}
		if t := value.Type(); t != "identifier" && t != "member_expression" {
			r.spend(value)
		}
		r.facts.Consts = append(r.facts.Consts, contractsConst{Name: name, Value: r.name(value), Line: int(value.StartPoint().Row) + 1, Local: !is.top})
	}
}

func (r *contractsScriptReader) use(form contractsForm, name *sitter.Node) {
	if name == nil {
		return
	}
	r.spend(name)
	r.facts.Uses = append(r.facts.Uses, contractsUse{Form: form, Name: r.name(name), Line: int(name.StartPoint().Row) + 1, Symbol: r.around(name)})
}

// spend takes the texts of a name out of those in no known use.
func (r *contractsScriptReader) spend(name *sitter.Node) {
	r.f.Walk(name, func(n *sitter.Node) bool { r.used[n.StartByte()] = true; return true })
}

// around is the function a node is in.
func (r *contractsScriptReader) around(n *sitter.Node) string {
	for up := n.Parent(); up != nil; up = up.Parent() {
		r.f.Checkpoint()
		switch up.Type() {
		case "function_declaration", "method_definition", "generator_function_declaration":
			return r.text(up.ChildByFieldName("name"))
		case "variable_declarator":
			if v := up.ChildByFieldName("value"); r.isFunction(v) {
				return r.text(up.ChildByFieldName("name"))
			}
		}
	}
	return ""
}

func (r *contractsScriptReader) call(n *sitter.Node) {
	fn := n.ChildByFieldName("function")
	args := r.parts(n.ChildByFieldName("arguments"))
	if fn == nil || len(args) == 0 {
		return
	}
	if module := r.required(n); module != "" {
		r.library(module)
	} else if t := r.text(fn); t == "require" || t == "import" && args[0].Type() != "string" {
		r.facts.Open = true // nobody can tell what comes in
	} else if t == "import" {
		module := strings.Trim(r.text(args[0]), "`\"'")
		r.library(module)
		r.takes(module)
	}
	what, on := r.last(fn), ""
	var object *sitter.Node
	if fn.Type() == "member_expression" {
		object = fn.ChildByFieldName("object")
		on = r.last(object)
	}
	last := args[len(args)-1]
	first := strings.Trim(r.text(args[0]), "`\"'")
	server := r.serves(on)
	switch {
	case what == "fetch":
		if r.isGlobal(fn, object) {
			r.use(contractsFetches, args[0])
		} else {
			r.asks(args[0])
		}
	case on == "" && what == "axios", on == "axios" && contractsScriptVerb.MatchString(what):
		if is, ok := r.known("axios"); ok && is.from == "axios" {
			r.use(contractsFetches, args[0])
		} else {
			r.asks(args[0])
		}
	case on == "" && contractsScriptWrapper.MatchString(what), what == "sendBeacon":
		r.asks(args[0])
	case what == "open" && len(args) > 1 && args[0].Type() == "string":
		r.asks(args[1])
	case what == "createServer" || what == "serve":
		for _, a := range args {
			r.mounted(a, false)
		}
	case what == "defineEventHandler" || what == "eventHandler" || what == "defineCachedEventHandler":
		r.facts.Open = true
	case len(args) > 1 && on != "" && (first == "request" || first == "fetch"):
		r.facts.Open = true // every request, by hand
	case what == "route" && on != "" && len(args) == 1:
		r.facts.Open = r.facts.Open || last.Type() == "object"
		r.use(contractsRoutes, args[0])
		r.facts.Uses[len(r.facts.Uses)-1].Opens = true
	case contractsScriptVerb.MatchString(what) && on != "":
		r.verb(args, on, server, strings.ContainsAny(first, ":*"))
	case what == "use" && on != "", what == "register" && args[0].Type() != "string", server && (what == "register" || what == "route"):
		r.mount(args)
	case server && (what == "prefix" || what == "basePath"):
		r.below(args[0])
	case what == "listen":
		if last := r.name(args[0]); args[0].Type() == "number" {
			r.facts.Listens = append(r.facts.Listens, contractsName{{Lit: r.text(args[0])}})
		} else if args[0].Type() == "identifier" {
			r.facts.Listens = append(r.facts.Listens, last)
		}
	case what == "emit":
		if object != nil && object.Type() == "identifier" {
			r.use(contractsSends, args[0])
			u := &r.facts.Uses[len(r.facts.Uses)-1]
			u.Emit, u.On = true, r.ref(r.text(object))
		}
	case contractsScriptHandler.MatchString(what) && len(args) > 1:
		r.use(contractsHandles, args[0])
		if object != nil && object.Type() == "identifier" {
			r.facts.Uses[len(r.facts.Uses)-1].On = r.ref(r.text(object))
		}
		r.unread(args[1:], false)
	case contractsScriptSender.MatchString(what):
		if t := args[0].Type(); t == "string" || t == "template_string" || t == "member_expression" || t == "identifier" {
			r.use(contractsSends, args[0])
		}
		r.unread(args, false)
	case fn.Type() == "subscript_expression" && len(args) > 1:
		r.facts.Open = true // app[method](…)
	default:
		r.unread(args, r.tells(on, what))
	}
}

// isGlobal reports the fetch of the browser.
func (r *contractsScriptReader) isGlobal(fn, object *sitter.Node) bool {
	if object == nil {
		return fn.Type() == "identifier" && r.called["fetch"].made == 0
	}
	on := r.text(object)
	return (on == "window" || on == "globalThis" || on == "self") && r.called[on].made == 0
}

// verb is get, post and the like: a route when it has a handler, and otherwise
// a call. When nobody can tell which, it is a call that may be a route.
func (r *contractsScriptReader) verb(args []*sitter.Node, on string, server, pattern bool) {
	last := args[len(args)-1]
	switch {
	case len(args) > 1 && (r.isFunction(last) || (server || pattern) && last.Type() != "object"):
		r.use(contractsRoutes, args[0])
		u := &r.facts.Uses[len(r.facts.Uses)-1]
		u.Opens = true
		if text := r.text(args[0]); text == "''" || text == `""` {
			u.Name = contractsName{{Lit: "/"}} // the top of a router
		}
		return
	case contractsScriptClient.MatchString(on):
		r.asks(args[0])
	}
	r.facts.Open = r.facts.Open || len(args) > 1 && r.handles(last)
}

// asks is a call by what may be a client: only when the name says something.
func (r *contractsScriptReader) asks(name *sitter.Node) {
	if n := r.name(name); len(n) > 1 || n[0] != (contractsPart{}) {
		r.use(contractsAsks, name)
	}
}

func (r *contractsScriptReader) cases(n *sitter.Node) {
	on := n.ChildByFieldName("value")
	if on == nil {
		return
	}
	if in := r.parts(on); len(in) != 1 || !contractsScriptTag.MatchString(r.last(in[0])) {
		return
	}
	for _, c := range r.parts(n.ChildByFieldName("body")) {
		if c.Type() == "switch_case" {
			r.use(contractsHandles, c.ChildByFieldName("value"))
		}
	}
}

// named notes a text that looks like a name.
func (r *contractsScriptReader) named(n *sitter.Node) {
	if n.EndByte()-n.StartByte() > 200 {
		return
	}
	if text := r.text(n); strings.ContainsAny(text, "/.:") && !strings.ContainsAny(text, " \n\t") {
		r.facts.Named = append(r.facts.Named, r.name(n))
	}
}

func (r *contractsScriptReader) isFunction(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	switch n.Type() {
	case "arrow_function", "function", "function_expression", "generator_function":
		return true
	}
	return false
}

// last is the last word of a.b.c.
func (r *contractsScriptReader) last(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	switch n.Type() {
	case "member_expression":
		return r.text(n.ChildByFieldName("property"))
	case "call_expression":
		return r.last(n.ChildByFieldName("function"))
	case "identifier":
		return r.text(n)
	}
	return ""
}

// name reads an expression as a name.
func (r *contractsScriptReader) name(n *sitter.Node) contractsName {
	r.f.Checkpoint()
	if n == nil {
		return contractsName{{}}
	}
	switch n.Type() {
	case "string":
		if text := strings.Trim(r.text(n), `"'`); text != "" {
			return contractsName{{Lit: text}}
		}
	case "template_string":
		var out contractsName
		done := n.StartByte() + 1
		say := func(to uint32) {
			if to > done {
				out = append(out, contractsPart{Lit: string(r.f.Src[done:to])})
			}
		}
		for _, p := range r.parts(n) {
			if p.Type() != "template_substitution" {
				continue
			}
			say(p.StartByte())
			done = p.EndByte()
			if in := r.parts(p); len(in) == 1 {
				out = append(out, r.name(in[0])...)
			} else {
				out = append(out, contractsPart{})
			}
		}
		if say(n.EndByte() - 1); len(out) > 0 {
			return out
		}
	case "binary_expression":
		if r.text(n.ChildByFieldName("operator")) == "+" {
			return append(r.name(n.ChildByFieldName("left")), r.name(n.ChildByFieldName("right"))...)
		}
	case "parenthesized_expression", "as_expression", "non_null_expression":
		if in := r.parts(n); len(in) > 0 {
			return r.name(in[0])
		}
	case "identifier", "member_expression":
		if text := r.text(n); !strings.ContainsAny(text, "()[]? \n") {
			return contractsName{r.ref(text)}
		}
	}
	return contractsName{{}}
}
