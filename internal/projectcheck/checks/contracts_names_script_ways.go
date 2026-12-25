package checks

import (
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// The ways a route comes into a server written in a script, other than a
// method of a router called with an address. Those that are not read say so in
// Open: a call with no route is then for a person.

var (
	contractsScriptMakes = regexp.MustCompile(`^(?:\w*Router|express|Hono|[fF]astify|Koa|polka|createApp|createServer)$`)
	// contractsScriptWraps are the usual libraries a server puts before its
	// routes, that answer nothing themselves, and contractsScriptParts what a
	// framework itself has of the kind.
	contractsScriptWraps = regexp.MustCompile(`^(?:(?:@koa/|@fastify/|koa-|hono/|fastify-|express-)?(?:cors|helmet|morgan|logger|compress|compression|cookie|cookies|cookie-parser|cookie-session|body|body-parser|bodyparser|formbody|multipart|session|rate-limit|ratelimit|slow-down|csrf|csrf-protection|csurf|hpp|multer|response-time|timeout|connect-timeout|errorhandler|error-handler|etag|jwt|sensible|secure-headers|request-id|validator|async-errors)|passport(?:-.*)?|pino-http|express-pino-logger|connect-flash|method-override|serve-favicon)$`)
	contractsScriptFrame = regexp.MustCompile(`^(?:express|koa|@koa/router|koa-router|hono|fastify|find-my-way|connect|polka)$`)
	contractsScriptParts = regexp.MustCompile(`^(?:json|urlencoded|raw|text|routes|allowedMethods|Router)$`)
	// contractsScriptOther are frameworks whose routes are not read.
	contractsScriptOther = regexp.MustCompile(`^(?:@nestjs/|routing-controllers|tsoa|@hapi/|hapi$|sails|@adonisjs/|@loopback/|@trpc/server|@feathersjs/|graphql-yoga|apollo-server|@apollo/server|next-connect|itty-router|elysia|h3$|nitropack|nitro$|@remix-run/|astro$|express-ws|express-openapi|swagger-express|restify|@tsed/|@marblejs/|moleculer)`)
	// contractsScriptPlain are given a server and add nothing to its routes.
	contractsScriptPlain  = regexp.MustCompile(`^(?:node:)?(?:https?2?|cluster|util|events)$|supertest|serverless|ngrok|socket\.io|^ws$`)
	contractsScriptKnown  = regexp.MustCompile(`^(?:use|listen|on|once|param|set|engine|close|enable|disable|render|redirect|emit|off|addHook|decorate|ready|inject|locals|push|replace|back|forward|prefetch|reload)$`)
	contractsScriptTakes  = regexp.MustCompile(`^(?:async\s+)?(?:function\s*\w*\s*)?\(?\s*(?:_?req\b|request\b|ctx\b|c\b|_\b|\w+(?:\s*:\s*[\w.<>]+)?\s*,)`)
	contractsScriptPlace  = regexp.MustCompile(`(?i)(?:location|history|window|router|navigation)$`)
	contractsScriptPages  = regexp.MustCompile(`\b(?:document|window|localStorage)\.`)
	contractsScriptServes = regexp.MustCompile(`\b(?:req|request|ctx)\b|createServer|\bserve\(|\b(?:Next)?Request\b`)
	// contractsScriptSaid is a message that is handed on, and no handler.
	contractsScriptSaid  = regexp.MustCompile(`^(?:msg|message|params|payload|data|event|notification)$`)
	contractsScriptAsked = regexp.MustCompile(`^(?:req|request|ctx)$`)
	contractsScriptRoute = regexp.MustCompile(`^(?:Controller|RestController|JsonController|Route|Get|Post|Put|Patch|Delete|All|Head|Options|Sse|RequestMapping)$`)
	contractsScriptEvent = regexp.MustCompile(`^(?:MessagePattern|EventPattern|SubscribeMessage|OnMessage|GrpcMethod)$`)

	contractsScriptGives  = regexp.MustCompile(`^export\s+(?:default\s+)?(?:async\s+)?(?:function|const|let)\s+(?:loader|action|onRequest\w*|GET|POST|PUT|PATCH|DELETE|ALL|handler)\b`)
	contractsScriptPage   = regexp.MustCompile(`(?:^|/)\+page\.server\.[jt]s$`)
	contractsScriptPlaces = regexp.MustCompile(`(?:^|/)server/(?:api|routes|middleware)/|(?:^|/)netlify/(?:edge-)?functions/|^api/`)
)

// imported notes where the names of an import, or of a require, come from.
func (r *contractsScriptReader) imported(names *sitter.Node, from string) {
	r.frame = r.frame || contractsScriptFrame.MatchString(from)
	if contractsScriptOther.MatchString(from) {
		r.facts.Open = true
	}
	r.f.Walk(names, func(n *sitter.Node) bool {
		switch n.Type() {
		case "identifier", "shorthand_property_identifier_pattern":
			r.from[r.text(n)] = from
		}
		return true
	})
}

// contractsScriptOwn reports a module that is a file of the project.
func contractsScriptOwn(module string) bool {
	return strings.HasPrefix(module, ".") || strings.HasPrefix(module, "/") || strings.HasPrefix(module, "@/") || strings.HasPrefix(module, "~") || strings.HasPrefix(module, "#")
}

// required is the module of require("x"), "" for anything else.
func (r *contractsScriptReader) required(n *sitter.Node) string {
	if n == nil || n.Type() != "call_expression" || r.text(n.ChildByFieldName("function")) != "require" {
		return ""
	}
	args := r.parts(n.ChildByFieldName("arguments"))
	if len(args) != 1 || args[0].Type() != "string" {
		return ""
	}
	return strings.Trim(r.text(args[0]), "`\"'")
}

// source says where what an expression gives comes from: the module at its
// root, "" for the project's own.
func (r *contractsScriptReader) source(n *sitter.Node) string {
	for n != nil {
		r.f.Checkpoint()
		switch n.Type() {
		case "call_expression":
			if module := r.required(n); module != "" {
				if contractsScriptOwn(module) {
					return ""
				}
				return module
			}
			n = n.ChildByFieldName("function")
		case "new_expression":
			n = n.ChildByFieldName("constructor")
		case "member_expression", "subscript_expression":
			n = n.ChildByFieldName("object")
		case "await_expression", "parenthesized_expression", "as_expression", "non_null_expression":
			in := r.parts(n)
			if len(in) == 0 {
				return ""
			}
			n = in[0]
		case "identifier":
			module := r.from[r.text(n)]
			if contractsScriptOwn(module) {
				return ""
			}
			return module
		default:
			return ""
		}
	}
	return ""
}

// declared follows a variable: a router, or a thing of a library.
func (r *contractsScriptReader) declared(n *sitter.Node) {
	name, value := n.ChildByFieldName("name"), n.ChildByFieldName("value")
	if name == nil || value == nil {
		return
	}
	if module := r.required(value); module != "" {
		r.imported(name, module)
		return
	}
	if on := r.last(value); name.Type() == "object_pattern" && !contractsScriptPlace.MatchString(on) {
		for _, p := range r.parts(name) {
			what := p
			if p.Type() == "pair_pattern" {
				what = p.ChildByFieldName("key")
			}
			switch r.text(what) {
			case "pathname":
				r.facts.Open = r.facts.Open || !r.isPage && !strings.HasPrefix(r.text(value), "use")
			case "url", "path", "originalUrl":
				r.facts.Open = r.facts.Open || contractsScriptAsked.MatchString(on)
			}
		}
	}
	if name.Type() != "identifier" {
		return
	}
	made := value
	for made.Type() == "await_expression" {
		in := r.parts(made)
		if len(in) == 0 {
			return
		}
		made = in[0]
	}
	what := ""
	switch made.Type() {
	case "call_expression":
		what = r.last(made.ChildByFieldName("function"))
	case "new_expression":
		what = r.last(made.ChildByFieldName("constructor"))
	default:
		return
	}
	if what == "basePath" {
		what = "Hono"
		for _, a := range r.parts(made.ChildByFieldName("arguments")) {
			r.below(a)
		}
	}
	if contractsScriptMakes.MatchString(what) {
		r.routers[r.text(name)] = true
	} else if from := r.source(made); from != "" {
		r.from[r.text(name)] = from
	}
}

func (r *contractsScriptReader) serves(on string) bool {
	return on != "" && (r.routers[on] || contractsScriptServer.MatchString(on))
}

// isOwn reports a handler or a router whose code is here, or one of those that
// answer nothing.
func (r *contractsScriptReader) isOwn(n *sitter.Node, wraps bool) bool {
	from := r.source(n)
	return r.isFunction(n) || from == "" || wraps && (contractsScriptWraps.MatchString(from) || contractsScriptFrame.MatchString(from) && contractsScriptParts.MatchString(r.last(n)))
}

// below notes the address a router is put below.
func (r *contractsScriptReader) below(name *sitter.Node) {
	r.spend(name)
	r.facts.Below = append(r.facts.Below, r.name(name))
}

// serverCall reads a call on a server or its router that is no route. It is
// false for one that is not on a server, or that it does not know.
func (r *contractsScriptReader) serverCall(what string, args []*sitter.Node) {
	first := args[0].Type()
	path := first == "string" || first == "template_string" || first == "regex" || first == "array"
	switch {
	case what == "use" || what == "register" || what == "route":
		if first == "identifier" && len(args) > 1 && what != "register" {
			path = r.source(args[0]) == "" && !r.routers[r.text(args[0])] && what == "route"
		}
		rest := args
		if path {
			r.below(args[0])
			rest = args[1:]
		}
		for _, a := range rest {
			switch {
			case a.Type() == "object":
			case !path && r.last(a) == "static":
				r.facts.Rest = true // a file of any name
			case path && r.isFunction(a), !r.isOwn(a, !path):
				r.facts.Open = true
			}
		}
	case what == "prefix" || what == "basePath":
		r.below(args[0])
	case what == "mount":
		r.facts.Open = true
	case what == "listen":
		r.facts.Listens = append(r.facts.Listens, contractsName{{Lit: r.text(args[0])}})
		if first == "identifier" {
			r.facts.Listens[len(r.facts.Listens)-1] = r.name(args[0])
		}
	case contractsScriptKnown.MatchString(what):
	case first == "string" && strings.HasPrefix(strings.Trim(r.text(args[0]), `"'`), "/"):
		r.facts.Open = true
	}
}

// ways looks at a node for a way in that is no call on a router.
func (r *contractsScriptReader) ways(n *sitter.Node) {
	switch n.Type() {
	case "variable_declarator":
		r.declared(n)
	case "decorator":
		for _, in := range r.parts(n) {
			name := r.last(in)
			r.facts.Open = r.facts.Open || contractsScriptRoute.MatchString(name)
			r.facts.OpenMessages = r.facts.OpenMessages || contractsScriptEvent.MatchString(name)
		}
	case "export_statement":
		text := r.f.Src[n.StartByte():min(n.EndByte(), n.StartByte()+120)]
		if !r.isRoute && (contractsScriptGives.Match(text) || contractsScriptPlaces.MatchString(r.f.Path) && strings.HasPrefix(string(text), "export default") || contractsScriptPage.MatchString(r.f.Path)) {
			r.byFile = true
		}
	case "pair":
		if key := strings.Trim(r.text(n.ChildByFieldName("key")), `"'`); key == "rewrites" {
			r.facts.Open = true
		} else if v := n.ChildByFieldName("value"); key == "prefix" && v != nil {
			r.below(v)
		} else if (key == "proxy" || key == "routes") && v != nil && (v.Type() == "object" || v.Type() == "array") {
			r.facts.Open = true
		}
	case "method_definition":
		r.facts.Open = r.facts.Open || r.text(n.ChildByFieldName("name")) == "rewrites"
	case "function_declaration":
		r.facts.Open = r.facts.Open || r.text(n.ChildByFieldName("name")) == "rewrites"
	case "binary_expression":
		switch r.text(n.ChildByFieldName("operator")) {
		case "==", "===", "!=", "!==":
			left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
			if right != nil && right.Type() == "string" || left != nil && left.Type() == "string" {
				r.knowPath(left)
				r.knowPath(right)
			}
		}
	case "new_expression":
		if r.text(n.ChildByFieldName("constructor")) == "URL" {
			for _, a := range r.parts(n.ChildByFieldName("arguments")) {
				r.knowPath(a) // what is taken out of it shows by its own name
			}
		}
	case "call_expression":
		r.pathCall(n)
	case "member_expression":
		if r.isPath(n) && !r.paths[n.StartByte()] {
			r.facts.Open = true // by hand, in a way of its own
		}
	}
}

func (r *contractsScriptReader) knowPath(n *sitter.Node) {
	if n != nil && r.isPath(n) {
		r.paths[n.StartByte()] = true
	}
}

// isPath reports the path of a request.
func (r *contractsScriptReader) isPath(n *sitter.Node) bool {
	if n.Type() != "member_expression" || n.EndByte()-n.StartByte() > 80 {
		return false
	}
	on := r.last(n.ChildByFieldName("object"))
	switch r.text(n.ChildByFieldName("property")) {
	case "pathname":
		return !r.isPage && !contractsScriptPlace.MatchString(on)
	case "url", "path", "originalUrl":
		return contractsScriptAsked.MatchString(on)
	}
	return false
}

// pathCall is a call that is given the path of a request, or is a method of it.
func (r *contractsScriptReader) pathCall(n *sitter.Node) {
	fn, args := n.ChildByFieldName("function"), r.parts(n.ChildByFieldName("arguments"))
	if fn == nil || fn.Type() != "member_expression" {
		return
	}
	on, what := fn.ChildByFieldName("object"), r.text(fn.ChildByFieldName("property"))
	if on != nil && what == "startsWith" && len(args) == 1 && args[0].Type() == "string" {
		if r.isPath(on) {
			// All that starts so.
			r.facts.Named = append(r.facts.Named, append(r.name(args[0]), contractsPart{Lit: "/"}))
		}
		r.knowPath(on)
	}
	if name := r.last(on); name == "console" || name == "log" || name == "logger" {
		for _, a := range args {
			r.knowPath(a)
		}
	}
}
