package checks

import (
	"regexp"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// How it is shown that a script has no way to answer an address but the routes
// that were read, that a call goes where it seems to, and that a channel has
// no end that is not seen. What is not shown says so in the facts.

var (
	contractsScriptMakes = regexp.MustCompile(`^(?:\w*Router|express|Hono|[fF]astify|Koa)$`)
	contractsScriptFrame = regexp.MustCompile(`^(?:express|koa|@koa/router|koa-router|hono|fastify)$`)
	// contractsScriptWraps are the libraries a server puts before its routes
	// that answer nothing themselves, and contractsScriptParts what a framework
	// itself has of the kind.
	contractsScriptWraps = regexp.MustCompile(`^(?:cors|helmet|morgan|compression|cookie-parser|cookie-session|body-parser|express-session|express-rate-limit|csurf|hpp|passport|multer|response-time|connect-timeout|errorhandler|pino-http|@koa/cors|koa-(?:bodyparser|logger|helmet|compress|session)|@fastify/.*|hono/.*)$`)
	contractsScriptParts = regexp.MustCompile(`^(?:json|urlencoded|raw|text)$`)
	// contractsScriptEmits are the channels that never leave a program.
	contractsScriptEmits = map[string]string{"events": "EventEmitter", "node:events": "EventEmitter", "eventemitter3": "EventEmitter", "mitt": "mitt"}
	contractsScriptWire  = map[string]bool{"on": true, "once": true, "addListener": true, "off": true, "removeListener": true, "emit": true}
	contractsScriptPlain = map[string]bool{"string": true, "template_string": true, "number": true, "true": true, "false": true, "null": true, "undefined": true, "object": true, "regex": true, "unary_expression": true}
	// contractsScriptHarmless are the methods of a router, of a page's as well,
	// that give it no route.
	contractsScriptHarmless = map[string]bool{"set": true, "enable": true, "disable": true, "engine": true, "param": true, "close": true, "ready": true, "on": true, "once": true, "off": true, "setErrorHandler": true, "onError": true, "decorate": true, "decorateRequest": true, "decorateReply": true,
		"push": true, "replace": true, "back": true, "navigate": true, "navigateByUrl": true, "prefetch": true}

	// The functions and files a framework or a cloud serves by their names.
	contractsScriptGives  = regexp.MustCompile(`^export\s+(?:default\s+)?(?:async\s+)?(?:function\*?|const|let)\s+(?:loader|action|onRequest\w*|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|ALL|handler)\b`)
	contractsScriptPlaces = regexp.MustCompile(`(?:^|/)server/(?:api|routes|middleware)/|(?:^|/)functions/|^api/|(?:^|/)middleware\.[jt]s$|(?:^|/)\+page\.server\.[jt]s$`)
	contractsScriptKeys   = map[string]bool{"rewrites": true, "routes": true, "handler": true, "fetch": true}
)

// contractsScriptName is what a name is in the file.
type contractsScriptName struct {
	made     int    // how often it is made
	constant bool   // as a constant, the last time
	top      bool   // of the file, and of no function
	from     string // or imported from this module
	whole    bool   // as all of it, or by another name than it has there
	there    string // the name it has there, "" for all of it
}

// names notes what every name of the file is made as. A constant is known by
// its name only when nothing nearer can have it.
func (r *contractsScriptReader) names(n *sitter.Node) bool {
	switch n.Type() {
	case "type_annotation", "interface_declaration", "type_alias_declaration":
		return false
	case "import_statement":
		module := strings.Trim(r.text(n.ChildByFieldName("source")), "`\"'")
		r.library(module)
		r.f.Walk(n, func(c *sitter.Node) bool {
			switch c.Type() {
			case "import_specifier":
				name, as := c.ChildByFieldName("name"), c.ChildByFieldName("alias")
				if as == nil {
					as = name
				}
				r.bind(as, contractsScriptName{from: module, whole: r.text(as) != r.text(name), there: r.text(name)})
				return false
			case "namespace_import":
				r.takes(module)
				r.binds(c)
				return false
			case "identifier":
				r.bind(c, contractsScriptName{from: module, whole: true, there: "default"})
			}
			return true
		})
		return false
	case "variable_declarator":
		r.variable(n)
	case "function_declaration", "generator_function_declaration", "class_declaration", "enum_declaration":
		r.bind(n.ChildByFieldName("name"), contractsScriptName{top: r.isTop(n)})
	case "formal_parameters":
		r.binds(n)
	case "arrow_function", "catch_clause":
		r.binds(n.ChildByFieldName("parameter"))
	case "for_in_statement":
		r.binds(n.ChildByFieldName("left"))
	case "assignment_expression", "augmented_assignment_expression":
		// What is set again says nothing for certain, and neither does its owner.
		left := n.ChildByFieldName("left")
		if r.last(left) == "fetch" {
			r.facts.Rebased = true
		}
		if left != nil && left.Type() == "identifier" {
			r.bind(left, contractsScriptName{})
		}
		r.set[r.text(left)] = true
	}
	return true
}

// variable is one, or several made of the parts of a thing.
func (r *contractsScriptReader) variable(n *sitter.Node) {
	name, value := n.ChildByFieldName("name"), n.ChildByFieldName("value")
	if name == nil {
		return
	}
	up := n.Parent()
	constant := up != nil && strings.HasPrefix(string(r.f.Src[up.StartByte():min(up.EndByte(), up.StartByte()+6)]), "const")
	if module := r.required(value); module != "" && constant {
		if name.Type() == "identifier" {
			r.bind(name, contractsScriptName{from: module, whole: true, there: "default"})
			r.takes(module)
			return
		}
		for _, p := range r.parts(name) {
			if p.Type() == "shorthand_property_identifier_pattern" {
				r.bind(p, contractsScriptName{from: module, there: r.text(p)})
			} else {
				r.binds(p)
				r.takes(module)
			}
		}
		return
	}
	if name.Type() != "identifier" {
		r.binds(name)
		return
	}
	r.bind(name, contractsScriptName{constant: constant, top: up != nil && r.isTop(up)})
}

func (r *contractsScriptReader) isTop(n *sitter.Node) bool {
	up := n.Parent()
	return up == nil || up.Type() == "program" || up.Type() == "export_statement"
}

func (r *contractsScriptReader) bind(name *sitter.Node, as contractsScriptName) {
	if name == nil {
		return
	}
	called := r.text(name)
	as.made = r.called[called].made + 1
	r.called[called] = as
	if called == "fetch" && as.top {
		r.facts.Rebased = true // for the scripts of the page beside it as well
	}
}

// binds are all the names in a list of parameters or in the parts of a thing.
func (r *contractsScriptReader) binds(n *sitter.Node) {
	if n == nil {
		return
	}
	r.f.Walk(n, func(c *sitter.Node) bool {
		switch c.Type() {
		case "type_annotation":
			return false
		case "identifier", "shorthand_property_identifier_pattern":
			r.bind(c, contractsScriptName{})
		}
		return true
	})
}

// library is a module of somebody else, that may serve by itself.
func (r *contractsScriptReader) library(module string) {
	if !contractsScriptOwn(module) && !contractsScriptLibs.MatchString(module) {
		r.facts.Open = true
	}
}

func (r *contractsScriptReader) takes(module string) {
	if contractsScriptOwn(module) {
		r.facts.Takes = append(r.facts.Takes, module)
	}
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

// known is what a name is in the file, when it is one thing alone.
func (r *contractsScriptReader) known(name string) (is contractsScriptName, ok bool) {
	is = r.called[name]
	return is, is.made == 1
}

// ref is a name of a constant or of a channel: a.b by what a is.
func (r *contractsScriptReader) ref(text string) contractsPart {
	root, _, dotted := strings.Cut(text, ".")
	is := r.called[root]
	switch {
	case r.set[text] || r.set[root], is.made > 1:
		return contractsPart{}
	case is.made == 0:
		return contractsPart{Ref: text}
	case is.from != "":
		if is.whole && !dotted {
			return contractsPart{}
		}
		if is.whole {
			return contractsPart{Ref: text}
		}
		return contractsPart{Ref: text, From: is.from}
	case !is.constant:
		return contractsPart{}
	}
	return contractsPart{Ref: text, Here: true}
}

// source is the module at the root of an expression, "" when there is none.
func (r *contractsScriptReader) source(n *sitter.Node) string {
	for n != nil {
		r.f.Checkpoint()
		switch n.Type() {
		case "call_expression":
			if module := r.required(n); module != "" {
				return module
			}
			n = n.ChildByFieldName("function")
		case "new_expression":
			n = n.ChildByFieldName("constructor")
		case "member_expression":
			n = n.ChildByFieldName("object")
		case "await_expression", "parenthesized_expression", "as_expression", "non_null_expression":
			n = r.first(n)
		case "identifier":
			if is, ok := r.known(r.text(n)); ok {
				if is.from == "" {
					return r.made[r.text(n)]
				}
				return is.from
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}

func (r *contractsScriptReader) first(n *sitter.Node) *sitter.Node {
	if in := r.parts(n); len(in) > 0 {
		return in[0]
	}
	return nil
}

// makes follows a constant to what it is made of: a router, a channel, or a
// thing of a library.
func (r *contractsScriptReader) makes(n *sitter.Node) bool {
	if n.Type() != "variable_declarator" {
		return true
	}
	name, value := n.ChildByFieldName("name"), n.ChildByFieldName("value")
	if name == nil || value == nil || name.Type() != "identifier" {
		return true
	}
	for value != nil && value.Type() == "await_expression" {
		value = r.first(value)
	}
	what := ""
	switch {
	case value == nil:
		return true
	case value.Type() == "call_expression":
		what = r.last(value.ChildByFieldName("function"))
	case value.Type() == "new_expression":
		what = r.last(value.ChildByFieldName("constructor"))
	default:
		return true
	}
	if what == "basePath" {
		what = "Hono"
		for _, a := range r.parts(value.ChildByFieldName("arguments")) {
			r.below(a)
		}
	}
	called, from := r.text(name), r.source(value)
	is, once := r.known(called)
	switch {
	case contractsScriptMakes.MatchString(what):
		r.routers[called] = true
		if contractsScriptFrame.MatchString(from) {
			r.made[called] = from
			r.framed[called] = once && is.constant
		}
	case contractsScriptEmits[from] == what && what != "":
		if once && is.constant {
			r.facts.Makes = append(r.facts.Makes, contractsMade{Name: called, Local: !is.top})
			r.wires[called] = true
		}
	case from != "":
		r.made[called] = from
	}
	return true
}

func (r *contractsScriptReader) serves(on string) bool {
	return on != "" && (r.routers[on] || contractsScriptServer.MatchString(on))
}

// mounted is what answers all, or all below an address: a router of this file,
// one of a file that has to make one, or nobody can tell what.
func (r *contractsScriptReader) mounted(n *sitter.Node, wraps bool) {
	from, name := r.source(n), r.text(n)
	is, once := r.known(name)
	switch {
	case n.Type() == "object":
	case n.Type() == "identifier" && r.framed[name]:
	case n.Type() == "call_expression" && wraps && slices.Contains([]string{"routes", "allowedMethods"}, r.last(n)) && r.isRouter(n.ChildByFieldName("function")):
	case n.Type() == "identifier" && once && is.there != "" && contractsScriptOwn(from):
		r.facts.Mounts = append(r.facts.Mounts, contractsPart{Ref: is.there, From: from})
	case r.required(n) != "" && contractsScriptOwn(from):
		r.facts.Mounts = append(r.facts.Mounts, contractsPart{Ref: "default", From: from})
	case wraps && (contractsScriptWraps.MatchString(from) || contractsScriptFrame.MatchString(from) && contractsScriptParts.MatchString(r.last(n))):
	default:
		r.facts.Open = true
	}
}

// isRouter reports a method of a router of this file.
func (r *contractsScriptReader) isRouter(fn *sitter.Node) bool {
	return fn != nil && fn.Type() == "member_expression" && r.framed[r.text(fn.ChildByFieldName("object"))]
}

// mount reads use, register and route: something is put before the routes, or
// below an address.
func (r *contractsScriptReader) mount(args []*sitter.Node) {
	rest, path := args, false
	switch args[0].Type() {
	case "string", "template_string":
		r.below(args[0])
		rest, path = args[1:], true
	}
	for _, a := range rest {
		r.mounted(a, !path)
	}
}

// below notes the address a router is put below.
func (r *contractsScriptReader) below(name *sitter.Node) {
	r.spend(name)
	r.facts.Below = append(r.facts.Below, r.name(name))
}

// unread is a call nothing is known of: with an address and what may be a
// handler it is a route in a way of its own, and so it is with what may be an
// address when a router is told.
func (r *contractsScriptReader) unread(args []*sitter.Node, router bool) {
	address, handler := false, false
	for _, a := range args {
		switch t := a.Type(); {
		case t == "string", t == "template_string":
			address = address || strings.HasPrefix(strings.Trim(r.text(a), "`\"'"), "/")
		case t == "regex", t == "array" && !address:
			address = true
		default:
			handler = handler || r.handles(a)
		}
	}
	r.facts.Open = r.facts.Open || address && handler || router && (address || handler)
}

// handles reports what may be a handler: all that is no plain value.
func (r *contractsScriptReader) handles(n *sitter.Node) bool {
	return !contractsScriptPlain[n.Type()]
}

// tells reports a call that may give a router a route in a way that is not
// read.
func (r *contractsScriptReader) tells(on, what string) bool {
	return !contractsScriptHarmless[what] && r.serves(on) && (r.made[on] == "" || contractsScriptFrame.MatchString(r.made[on]))
}

// ways looks at a node for what serves by its place or by its name.
func (r *contractsScriptReader) ways(n *sitter.Node) {
	switch n.Type() {
	case "decorator":
		r.facts.Open = true
	case "assignment_expression": // module.exports = router
		if value := n.ChildByFieldName("right"); r.text(n.ChildByFieldName("left")) == "module.exports" && value != nil {
			r.gives(value, "default")
			if value.Type() == "object" {
				for _, p := range r.parts(value) {
					r.gives(p, r.text(p))
				}
			}
		}
	case "export_statement":
		if from := n.ChildByFieldName("source"); from != nil {
			module := strings.Trim(r.text(from), "`\"'")
			r.library(module)
			r.takes(module)
		}
		r.exports(n)
		text := r.f.Src[n.StartByte():min(n.EndByte(), n.StartByte()+120)]
		if !r.isRoute && (contractsScriptGives.Match(text) || contractsScriptPlaces.MatchString(r.f.Path)) {
			r.facts.Open = true
		}
	case "pair":
		key, value := strings.Trim(r.text(n.ChildByFieldName("key")), `"'`), n.ChildByFieldName("value")
		if key == "prefix" && value != nil {
			r.below(value)
		}
		r.facts.Open = r.facts.Open || contractsScriptKeys[key]
	case "method_definition", "function_declaration":
		r.facts.Open = r.facts.Open || contractsScriptKeys[r.text(n.ChildByFieldName("name"))]
	case "new_expression":
		if name := r.last(n.ChildByFieldName("constructor")); strings.HasSuffix(name, "Server") || name == "URLPattern" {
			r.facts.Open = true
		}
	case "identifier":
		r.slips(n)
	}
}

// exports notes the routers other files can have from this one, by the name
// they have there.
func (r *contractsScriptReader) exports(n *sitter.Node) {
	if n.ChildByFieldName("source") != nil {
		return
	}
	r.gives(n.ChildByFieldName("value"), "default")
	for _, in := range r.parts(n) {
		switch in.Type() {
		case "lexical_declaration":
			for _, d := range r.parts(in) {
				name := d.ChildByFieldName("name")
				r.gives(name, r.text(name))
			}
		case "export_clause":
			for _, s := range r.parts(in) {
				name, as := s.ChildByFieldName("name"), s.ChildByFieldName("alias")
				if as == nil {
					as = name
				}
				r.gives(name, r.text(as))
			}
		}
	}
}

func (r *contractsScriptReader) gives(what *sitter.Node, as string) {
	if t := r.text(what); r.framed[t] && r.called[t].top {
		r.facts.Routers = append(r.facts.Routers, as)
	}
}

// slips notes a channel that is used in another way than to send and to
// handle: then somebody else may do it, too.
func (r *contractsScriptReader) slips(n *sitter.Node) {
	name := r.text(n)
	is, once := r.known(name)
	if !r.wires[name] && (!once || is.from == "" || !contractsScriptOwn(is.from)) {
		return
	}
	up := n.Parent()
	if up != nil {
		switch up.Type() {
		case "member_expression":
			call := up.Parent()
			what := r.text(up.ChildByFieldName("property"))
			if call != nil && call.Type() == "call_expression" && contractsScriptWire[what] && call.ChildByFieldName("function").Equal(up) &&
				(!contractsScriptHandler.MatchString(what) || len(r.parts(call.ChildByFieldName("arguments"))) > 1) {
				return
			}
		case "variable_declarator":
			if at := up.ChildByFieldName("name"); at != nil && at.Equal(n) {
				return
			}
		case "export_specifier":
			if up.ChildByFieldName("alias") == nil {
				return
			}
		}
	}
	slip := contractsPart{Ref: name, From: is.from, Here: is.from == ""}
	if !slices.Contains(r.facts.Slips, slip) {
		r.facts.Slips = append(r.facts.Slips, slip)
	}
}
