package checks

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	contractsScriptVerb    = regexp.MustCompile(`^(?:get|post|put|patch|delete|del|head|options|all)$`)
	contractsScriptClient  = regexp.MustCompile(`(?i)(?:http|axios|api|client|\$|ky|got|superagent|request|fetch\w*)$`)
	contractsScriptServer  = regexp.MustCompile(`(?i)(?:app|router?s?|server|fastify|middlewares)$`)
	contractsScriptWrapper = regexp.MustCompile(`^(?:\w*[fF]etch\w*|api|http|\w+Api|request|useSWR)$`)
	contractsScriptHandler = regexp.MustCompile(`^(?:on|handle|once|register|registerMethod|onRequest|onNotification|addHandler|setRequestHandler|addMethod)$`)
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

	from    map[string]string // the module a name comes from
	routers map[string]bool   // the names of routers made here
	paths   map[uint32]bool   // where the paths of requests start that were understood
	isPage  bool              // the file is a page's: an address in it is no request's
	frame   bool              // a framework that is read is imported: a router may have any name
	isRoute bool              // the file is a route by its place
	byFile  bool              // it is one by a rule that is not read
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
	r := &contractsScriptReader{f: f, facts: facts, used: map[uint32]bool{}, from: map[string]string{}, routers: map[string]bool{}, paths: map[uint32]bool{}, isRoute: isRoute,
		isPage: contractsScriptPages.Match(f.Src) && !contractsScriptServes.Match(f.Src)}
	f.Walk(root, r.visit)
	facts.Open = facts.Open || r.byFile && len(r.routers) == 0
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
		if from := n.ChildByFieldName("source"); from != nil {
			r.imported(n, strings.Trim(r.text(from), "`\"'"))
		}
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
				r.use(contractsFetches, args[0])
			case "WebSocketServer", "WebSocket.Server", "ws.Server", "URLPattern":
				r.facts.Open = true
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
		for _, p := range r.parts(value) {
			if p.Type() == "pair" {
				r.constant(name+"."+strings.Trim(r.text(p.ChildByFieldName("key")), `"'`), p.ChildByFieldName("value"), depth+1)
			}
		}
	case "string", "template_string", "binary_expression", "identifier", "member_expression":
		if t := value.Type(); t != "identifier" && t != "member_expression" {
			r.spend(value)
		}
		r.facts.Consts = append(r.facts.Consts, contractsConst{Name: name, Value: r.name(value), Line: int(value.StartPoint().Row) + 1})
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
	what, on := r.last(fn), ""
	if fn.Type() == "member_expression" {
		on = r.last(fn.ChildByFieldName("object"))
	}
	last := args[len(args)-1]
	if strings.Contains(strings.ToLower(what), "proxy") {
		r.facts.Open = true
	}
	server := r.serves(on)
	if fn.Type() == "subscript_expression" && r.serves(r.last(fn.ChildByFieldName("object"))) {
		r.facts.Open = true // app[method](…)
		return
	}
	if module := r.source(fn); module != "" && !contractsScriptPlain.MatchString(module) {
		for _, a := range args {
			if a.Type() == "identifier" && (r.routers[r.text(a)] || r.text(a) == "app") {
				r.facts.Open = true // a library that is given the server
			}
		}
	}
	switch {
	case what == "defineEventHandler" || what == "eventHandler" || what == "defineCachedEventHandler" || what == "rewrite" && on == "NextResponse":
		r.facts.Open = true
	case (what == "createServer" || what == "serve") && !r.isOwn(last, false):
		r.facts.Open = true
	case what == "fetch":
		r.use(contractsFetches, args[0])
	case on == "" && what == "axios", on == "axios" && contractsScriptVerb.MatchString(what):
		r.use(contractsFetches, args[0])
	case on == "" && contractsScriptWrapper.MatchString(what):
		r.asks(args[0])
	case what == "sendBeacon":
		r.use(contractsFetches, args[0])
	case what == "open" && len(args) > 1 && args[0].Type() == "string":
		r.asks(args[1])
	case what == "route" && on != "":
		if last.Type() == "object" {
			r.facts.Open = true
			return
		}
		if len(args) > 1 {
			r.serverCall(what, args)
			return
		}
		r.use(contractsRoutes, args[0])
		r.opens()
	case contractsScriptVerb.MatchString(what) && on != "":
		switch client := !server && contractsScriptClient.MatchString(on); {
		case len(args) > 1 && !client && (r.isFunction(last) || server && last.Type() != "object" || r.frame && last.Type() == "identifier" && on != "_"):
			r.use(contractsRoutes, args[0])
			if text := r.text(args[0]); text == "''" || text == `""` {
				r.facts.Uses[len(r.facts.Uses)-1].Name = contractsName{{Lit: "/"}} // the top of a router
			}
			if text := r.text(last); server || r.frame || contractsScriptTakes.MatchString(text[:min(len(text), 80)]) {
				r.opens()
			}
		case client:
			r.asks(args[0])
			// The api of one file is a router and that of the next a client.
			r.facts.Open = r.facts.Open || on == "api" && len(args) > 1 && r.isFunction(last)
		}
	case server && !contractsScriptHandler.MatchString(what), server && what == "register":
		r.serverCall(what, args)
	case contractsScriptHandler.MatchString(what) && len(args) > 1:
		r.use(contractsHandles, args[0])
		r.facts.Uses[len(r.facts.Uses)-1].OpensMessages = what != "on" && what != "once" && !contractsScriptSaid.MatchString(r.last(last))
	case contractsScriptSender.MatchString(what):
		if t := args[0].Type(); t == "string" || t == "template_string" || t == "member_expression" || t == "identifier" {
			r.use(contractsSends, args[0])
		}
	}
}

// opens: should nobody be able to tell the name just noted, there are routes
// nobody can see.
func (r *contractsScriptReader) opens() { r.facts.Uses[len(r.facts.Uses)-1].Opens = true }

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
			return contractsName{{Ref: text}}
		}
	}
	return contractsName{{}}
}
