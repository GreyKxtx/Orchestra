package checks

import (
	"regexp"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

var (
	// contractsScriptFiles are the names of what answers all below an address.
	contractsScriptFiles = regexp.MustCompile(`^(?:static|serveStatic|\w*[pP]roxy\w*)$`)
	// contractsScriptDrives are the libraries that drive a browser: a path is
	// one of the page that is open there.
	contractsScriptDrives = regexp.MustCompile(`^(?:@playwright/test|playwright(?:-\w+)?|puppeteer(?:-\w+)?|selenium-webdriver|webdriverio)$`)
)

// contractsScriptName is what a name is in the file.
type contractsScriptName struct {
	made     int    // how often it is made
	constant bool   // as a constant, the last time
	top      bool   // of the file, and of no function
	from     string // or imported from this module
	whole    bool   // as all of it, or by another name than it has there
}

// names notes what every name of the file is made as. A constant is known by
// its name only when nothing nearer can have it.
func (r *contractsScriptReader) names(n *sitter.Node) bool {
	switch n.Type() {
	case "type_annotation", "interface_declaration", "type_alias_declaration":
		return false
	case "import_statement":
		module := strings.Trim(r.text(n.ChildByFieldName("source")), "`\"'")
		r.facts.Drives = r.facts.Drives || contractsScriptDrives.MatchString(module)
		r.f.Walk(n, func(c *sitter.Node) bool {
			switch c.Type() {
			case "import_specifier":
				name, as := c.ChildByFieldName("name"), c.ChildByFieldName("alias")
				if as == nil {
					as = name
				}
				r.bind(as, contractsScriptName{from: module, whole: r.text(as) != r.text(name)})
				return false
			case "namespace_import":
				r.binds(c)
				return false
			case "identifier":
				r.bind(c, contractsScriptName{from: module, whole: true})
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
			r.bind(name, contractsScriptName{from: module, whole: true})
			return
		}
		for _, p := range r.parts(name) {
			if p.Type() == "shorthand_property_identifier_pattern" {
				r.bind(p, contractsScriptName{from: module})
			} else {
				r.binds(p)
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

// ref is a name of a constant: a.b by what a is.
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

// mount reads use, register and route: something is put below an address.
func (r *contractsScriptReader) mount(args []*sitter.Node) {
	if t := args[0].Type(); t != "string" && t != "template_string" {
		return
	}
	r.below(args[0])
	for _, a := range args[1:] {
		if contractsScriptFiles.MatchString(r.last(a)) {
			r.under(args[0])
		}
	}
}

// below notes the address a router is put below.
func (r *contractsScriptReader) below(name *sitter.Node) {
	r.spend(name)
	r.facts.Below = append(r.facts.Below, r.name(name))
}

// under notes an address when all below it is answered.
func (r *contractsScriptReader) under(name *sitter.Node) {
	r.spend(name)
	r.facts.Under = append(r.facts.Under, r.name(name))
}

var (
	contractsScriptMakes = regexp.MustCompile(`^(?:\w*Router|express|Hono|[fF]astify|Koa)$`)
	// contractsScriptServes makes a server, or a router of one, unless it is
	// of a library for pages.
	contractsScriptServes   = regexp.MustCompile(`^(?:Router|express|Hono|[fF]astify|Koa|createServer)$`)
	contractsScriptForPages = regexp.MustCompile(`(?i)(?:vue|react|preact|svelte|angular|solid)`)
)

// makes notes that the file has a server, or a router of one.
func (r *contractsScriptReader) makes(what *sitter.Node) {
	if r.facts.Serves || !contractsScriptServes.MatchString(r.last(what)) {
		return
	}
	root, _, _ := strings.Cut(r.text(what), ".")
	r.facts.Serves = !contractsScriptForPages.MatchString(r.called[root].from)
}

// router notes the name of a router made here, and the address it is below.
func (r *contractsScriptReader) router(n *sitter.Node) {
	name, value := n.ChildByFieldName("name"), n.ChildByFieldName("value")
	if value == nil {
		return
	}
	made := value.ChildByFieldName("function")
	if value.Type() == "new_expression" {
		made = value.ChildByFieldName("constructor")
	}
	switch what := r.last(made); {
	case what == "basePath":
		for _, a := range r.parts(value.ChildByFieldName("arguments")) {
			r.below(a)
		}
		r.routers[r.text(name)] = true
	case contractsScriptMakes.MatchString(what):
		r.routers[r.text(name)] = true
	}
}
