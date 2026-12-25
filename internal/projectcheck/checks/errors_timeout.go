package checks

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "errors.no_timeout", Rev: 1,
		On:    true,
		Trial: "eight projects and two collections of some 280 packages each, in Go, TypeScript and JavaScript: 166 found, 83 looked at, 80 right",
		Langs: append([]string{"go"}, rules.Scripts...),
		File:  placeHits("errors.no_timeout"),
	})
}

const (
	timeoutRequestNote = "nothing in this file limits the wait for the answer: it may last as long as the other side likes"
	timeoutCommandNote = "it waits for the program for as long as that runs"
	timeoutServerNote  = "without ReadHeaderTimeout a client that sends nothing holds its connection for ever"
)

// timeoutFaults finds what waits for another side and has no limit. Tests have
// one of their own, and are not looked at.
func timeoutFaults(c *codeFile) []fault {
	if c.g != nil {
		return timeoutGoFaults(c.g)
	}
	return timeoutScriptFaults(c.f)
}

// --- Go ---

// timeoutFile is what the whole file says of limits.
type timeoutFile struct {
	contexts bool // requests are made with a context
	bare     bool // and without one
	defaults bool // the client of the package was given a limit
	headers  bool // a transport has a limit of its own
	limited  map[string]bool
}

// timeoutCalls are the methods called on a variable, as far as they matter.
type timeoutCalls struct {
	waits   bool // it is asked for something, without a context
	context bool // it is a request that was given one
	in      map[*ast.FuncLit]*timeoutProgram
}

// timeoutProgram is what one closure does with a command.
type timeoutProgram struct{ ends, starts, waits bool }

func timeoutGoFaults(g *goCode) []fault {
	fns := g.funcs()
	file := timeoutLookAtFile(g, fns)
	var faults []fault
	for _, fn := range fns {
		faults = append(faults, timeoutGoFunc(g, fn, file)...)
	}
	return faults
}

func timeoutLookAtFile(g *goCode, fns []*goFunc) *timeoutFile {
	file := &timeoutFile{limited: map[string]bool{}}
	for _, fn := range fns {
		g.f.Inspect(fn.node, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				of, name := g.called(fn, n)
				file.bare = file.bare || of == "net/http" && name == "NewRequest"
				file.contexts = file.contexts || of == "net/http" && name == "NewRequestWithContext"
			case *ast.SelectorExpr:
				file.contexts = file.contexts || n.Sel.Name == "WithContext"
			case *ast.Ident:
				file.headers = file.headers || n.Name == "ResponseHeaderTimeout"
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					s, ok := l.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					of, name := g.member(fn, s)
					on, field := g.member(fn, s.X)
					switch {
					case of == "net/http" && name == "DefaultClient", on == "net/http" && field == "DefaultClient" && s.Sel.Name == "Timeout":
						file.defaults = true
					case slices.Contains([]string{"Timeout", "ReadHeaderTimeout", "ReadTimeout"}, s.Sel.Name):
						file.limited[timeoutLast(goCodePath(s.X))] = true
					}
				}
			}
			return true
		})
	}
	return file
}

func timeoutLast(path string) string { return path[strings.LastIndex(path, ".")+1:] }

func timeoutGoFunc(g *goCode, fn *goFunc, file *timeoutFile) (faults []fault) {
	calls := map[string]*timeoutCalls{}
	sent := map[string][]string{} // the requests a client is given
	requests := map[string]bool{} // made without a context
	var stopped, person bool      // a program ended by hand, or one a person sits at
	g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if s, ok := n.Fun.(*ast.SelectorExpr); ok {
				if on := goCodePath(s.X); on != "" {
					c := calls[on]
					if c == nil {
						c = &timeoutCalls{in: map[*ast.FuncLit]*timeoutProgram{}}
						calls[on] = c
					}
					switch name := s.Sel.Name; {
					case slices.Contains(unclosedHTTP, name):
						c.waits = true
					case name == "Do" && len(n.Args) > 0:
						sent[on] = append(sent[on], goCodePath(n.Args[0]))
					case name == "WithContext", name == "Clone":
						c.context = true
					case timeoutEnds(name), name == "Start", name == "Wait":
						in := timeoutClosure(above)
						p := c.in[in]
						if p == nil {
							p = &timeoutProgram{}
							c.in[in] = p
						}
						p.ends, p.starts, p.waits = p.ends || timeoutEnds(name), p.starts || name == "Start", p.waits || name == "Wait"
					}
				}
			}
		case *ast.SelectorExpr:
			stopped = stopped || n.Sel.Name == "Process" || n.Sel.Name == "Cancel"
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "Stdin" && i < len(n.Rhs) {
					from, ok := n.Rhs[i].(*ast.SelectorExpr) // os.Stdin, or that of a session
					person = person || ok && from.Sel.Name == "Stdin"
				}
			}
			if len(n.Rhs) == 1 {
				if call, ok := n.Rhs[0].(*ast.CallExpr); ok {
					if of, name := g.called(fn, call); of == "net/http" && name == "NewRequest" {
						requests[goCodePath(n.Lhs[0])] = true
					}
				}
			}
		}
		return true
	})
	// bare reports a request that was given no context in this function.
	bare := func(name string) bool {
		return requests[name] && (calls[name] == nil || !calls[name].context)
	}
	for on, all := range sent {
		calls[on].waits = calls[on].waits || slices.ContainsFunc(all, bare)
	}
	add := func(at ast.Node, subject, note string) {
		faults = append(faults, fault{
			rules.Hit{Kind: "no_timeout", Line: g.line(at.Pos()), Symbol: fn.name, Subject: subject, Note: note}, []int{int(at.Pos())},
		})
	}
	g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			switch of, name := g.called(fn, n); {
			case of == "net/http" && slices.Contains(unclosedHTTP, name):
				if !file.defaults {
					add(n, "http."+name, timeoutRequestNote)
				}
			case of == "net/http" && slices.Contains([]string{"ListenAndServe", "ListenAndServeTLS", "Serve", "ServeTLS"}, name):
				add(n, "http."+name, timeoutServerNote)
			case of == "net" && name == "Dial":
				if len(n.Args) == 2 && !timeoutNeverWaits(n.Args[0]) {
					add(n, "net.Dial", timeoutRequestNote)
				}
			case of == "os/exec" && name == "Command":
				if !stopped && !person && timeoutWaitsForProgram(n, above, calls) {
					add(n, "exec.Command", timeoutCommandNote)
				}
			case of == "":
				s, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || file.defaults {
					break
				}
				if of, name := g.member(fn, s.X); of == "net/http" && name == "DefaultClient" &&
					(slices.Contains(unclosedHTTP, s.Sel.Name) || s.Sel.Name == "Do" && len(n.Args) == 1 && bare(goCodePath(n.Args[0]))) {
					add(n, "http.DefaultClient."+s.Sel.Name, timeoutRequestNote)
				}
			}
		case *ast.CompositeLit:
			of, name := g.member(fn, n.Type)
			if of != "net/http" || name != "Client" && name != "Server" {
				break
			}
			target, method, arg := timeoutPutInto(n, above)
			if file.limited[timeoutLast(target)] && target != "" {
				break
			}
			if name == "Server" {
				if !timeoutHasField(n, "ReadHeaderTimeout", "ReadTimeout") {
					add(n, "http.Server", timeoutServerNote)
				}
				break
			}
			if timeoutHasField(n, "Timeout") || file.headers {
				break
			}
			switch {
			case method != "":
				if slices.Contains(unclosedHTTP, method) || method == "Do" && bare(arg) {
					add(n, "http.Client", timeoutRequestNote)
				}
			case calls[target] != nil && calls[target].waits, file.bare && !file.contexts && !fn.locals[target]:
				add(n, "http.Client", timeoutRequestNote)
			}
		}
		return true
	})
	return faults
}

func timeoutEnds(method string) bool {
	return method == "Run" || method == "Output" || method == "CombinedOutput"
}

func timeoutClosure(above []ast.Node) *ast.FuncLit {
	for i := len(above) - 1; i >= max(0, len(above)-60); i-- {
		if lit, ok := above[i].(*ast.FuncLit); ok {
			return lit
		}
	}
	return nil
}

// timeoutNeverWaits reports a network that is there or not, and says so at
// once.
func timeoutNeverWaits(network ast.Expr) bool {
	b, ok := network.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return false
	}
	name, err := strconv.Unquote(b.Value)
	return err == nil && (strings.HasPrefix(name, "udp") || strings.HasPrefix(name, "unix") || strings.HasPrefix(name, "ip"))
}

// timeoutWaitsForProgram reports a command that is waited for where it is made.
// One that is started here and waited for elsewhere is meant to run long.
func timeoutWaitsForProgram(call *ast.CallExpr, above []ast.Node, calls map[string]*timeoutCalls) bool {
	target, method, _ := timeoutPutInto(call, above)
	if method != "" {
		return timeoutEnds(method)
	}
	if target == "" || calls[target] == nil {
		return false
	}
	p := calls[target].in[timeoutClosure(above)]
	return p != nil && (p.ends || p.starts && p.waits)
}

// timeoutPutInto is the name a value is given, or the method called on it at
// once, with the name of that call's first argument.
func timeoutPutInto(n ast.Expr, above []ast.Node) (name, method, arg string) {
	for i := len(above) - 1; i >= 0; i-- {
		switch p := above[i].(type) {
		case *ast.ParenExpr, *ast.UnaryExpr:
			continue
		case *ast.SelectorExpr:
			if i > 0 {
				if call, ok := above[i-1].(*ast.CallExpr); ok && call.Fun == p {
					if len(call.Args) > 0 {
						arg = goCodePath(call.Args[0])
					}
					return "", p.Sel.Name, arg
				}
			}
		case *ast.KeyValueExpr:
			if id, ok := p.Key.(*ast.Ident); ok {
				return id.Name, "", ""
			}
		case *ast.AssignStmt:
			for j, r := range p.Rhs {
				if r.Pos() <= n.Pos() && n.End() <= r.End() && len(p.Lhs) == len(p.Rhs) {
					return goCodePath(p.Lhs[j]), "", ""
				}
			}
		case *ast.ValueSpec:
			for j, v := range p.Values {
				if v.Pos() <= n.Pos() && n.End() <= v.End() && j < len(p.Names) {
					return p.Names[j].Name, "", ""
				}
			}
		}
		break
	}
	return "", "", ""
}

func timeoutHasField(lit *ast.CompositeLit, names ...string) bool {
	return slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return true // all of them are given, by their order
		}
		id, ok := kv.Key.(*ast.Ident)
		return ok && slices.Contains(names, id.Name)
	})
}

// --- TypeScript and JavaScript ---

// timeoutNames are what a script calls the functions that wait.
type timeoutNames struct {
	programs map[string]string // functions of child_process, by their names here
	modules  map[string]bool   // names of child_process itself
	ownFetch bool              // fetch is something else here
}

func timeoutScriptFaults(f *rules.File) []fault {
	if scriptIsMinified(f) {
		return nil
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	names := timeoutScriptNames(f, root)
	var faults []fault
	scriptWalk(f, root, func(n *sitter.Node, kind string, above []scriptAbove, fn *scriptFunc) bool {
		if kind != "call_expression" {
			return true
		}
		add := func(subject, note string) {
			faults = append(faults, fault{
				rules.Hit{Kind: "no_timeout", Line: scriptLine(n), Symbol: fn.name, Subject: subject, Note: note}, []int{int(n.StartByte())},
			})
		}
		callee := n.ChildByFieldName("function")
		if timeoutIsFetch(f, names, callee) {
			if timeoutFetchWaits(f, n) && !timeoutInRace(f, above) {
				add("fetch", timeoutRequestNote)
			}
		} else if program := names.program(f, callee); program != "" && timeoutProgramWaits(f, n, program) {
			add(program, timeoutCommandNote)
		}
		return true
	})
	return faults
}

// timeoutScriptNames goes through the file for what its names mean.
func timeoutScriptNames(f *rules.File, root *sitter.Node) *timeoutNames {
	names := &timeoutNames{programs: map[string]string{}, modules: map[string]bool{}}
	from := "" // the module of the import one is in
	scriptWalk(f, root, func(n *sitter.Node, kind string, above []scriptAbove, _ *scriptFunc) bool {
		text := func(field string) string { return scriptName(f, n.ChildByFieldName(field)) }
		in, up := "", ""
		if len(above) > 0 {
			in = above[len(above)-1].kind
		}
		if len(above) > 1 {
			up = above[len(above)-2].kind
		}
		switch kind {
		case "import_statement":
			from = scriptString(f, n.ChildByFieldName("source"))
		case "import_specifier":
			name, as := text("name"), text("alias")
			if as == "" {
				as = name
			}
			if timeoutIsPrograms(from) {
				names.programs[as] = name
			}
			names.ownFetch = names.ownFetch || as == "fetch" && !timeoutIsFetchModule(from)
			return false
		case "identifier":
			name := scriptText(f, n)
			switch in {
			case "import_clause", "namespace_import":
				if timeoutIsPrograms(from) {
					names.modules[name] = true
				}
				names.ownFetch = names.ownFetch || name == "fetch" && !timeoutIsFetchModule(from)
			case "required_parameter", "optional_parameter", "formal_parameters", "function_declaration":
				names.ownFetch = names.ownFetch || name == "fetch"
			}
		case "shorthand_property_identifier_pattern":
			name := scriptText(f, n)
			if of := timeoutRequired(f, above); of != "" && timeoutIsPrograms(of) {
				names.programs[name] = name
			} else {
				names.ownFetch = names.ownFetch || name == "fetch" && !timeoutIsFetchModule(of)
			}
		case "pair_pattern":
			if as := text("value"); as != "" && in == "object_pattern" && up == "variable_declarator" && timeoutIsPrograms(timeoutRequired(f, above)) {
				names.programs[as] = text("key")
			}
		case "variable_declarator":
			name, value := text("name"), n.ChildByFieldName("value")
			if name == "" || value == nil {
				break
			}
			of := timeoutRequire(f, value)
			names.ownFetch = names.ownFetch || name == "fetch" && !timeoutIsFetchModule(of)
			if timeoutIsPrograms(of) {
				names.modules[name] = true
			}
			if value.Type() == "call_expression" && scriptName(f, value.ChildByFieldName("function")) == "promisify" {
				if args := scriptArgs(f, value); len(args) == 1 {
					if program := names.program(f, args[0]); program != "" {
						names.programs[name] = program
					}
				}
			}
		}
		return true
	})
	return names
}

func timeoutIsPrograms(module string) bool {
	return module == "child_process" || module == "node:child_process"
}

// timeoutIsFetchModule reports a module that gives what the browser has.
func timeoutIsFetchModule(module string) bool {
	return slices.Contains([]string{"node-fetch", "undici", "cross-fetch", "isomorphic-fetch"}, module)
}

// timeoutRequired is the module the names of a pattern are taken from.
func timeoutRequired(f *rules.File, above []scriptAbove) string {
	for i := len(above) - 1; i >= max(0, len(above)-3); i-- {
		if above[i].kind == "variable_declarator" {
			return timeoutRequire(f, above[i].node.ChildByFieldName("value"))
		}
	}
	return ""
}

// timeoutRequire is the module require is asked for, also through a helper a
// compiler puts around it.
func timeoutRequire(f *rules.File, n *sitter.Node) string {
	for range 2 {
		if n == nil || n.Type() != "call_expression" {
			return ""
		}
		args := scriptArgs(f, n)
		if len(args) == 0 {
			return ""
		}
		if scriptName(f, n.ChildByFieldName("function")) == "require" {
			return scriptString(f, args[0])
		}
		n = args[0]
	}
	return ""
}

// program is the function of child_process a name or a member is, if it waits.
func (names *timeoutNames) program(f *rules.File, n *sitter.Node) string {
	if n == nil {
		return ""
	}
	name := ""
	switch n.Type() {
	case "identifier":
		name = names.programs[scriptText(f, n)]
	case "member_expression":
		if x := n.ChildByFieldName("object"); scriptKind(x) == "identifier" && names.modules[scriptText(f, x)] {
			name = scriptName(f, n)
		}
	}
	// spawn gives back a program that runs: whoever has it waits, or does not.
	if slices.Contains([]string{"exec", "execFile", "execSync", "execFileSync", "spawnSync"}, name) {
		return name
	}
	return ""
}

func timeoutProgramWaits(f *rules.File, call *sitter.Node, program string) bool {
	args := scriptArgs(f, call)
	for i, a := range args {
		if i == 0 {
			continue
		}
		switch a.Type() {
		case "object":
			keys, open := scriptKeys(f, a)
			stdio := scriptString(f, keys["stdio"])
			return !open && keys["timeout"] == nil && keys["signal"] == nil && stdio != "inherit"
		case "array", "arrow_function", "function", "function_expression":
		case "identifier":
			// The words of the command come second, or a callback at the end.
			name := strings.ToLower(scriptText(f, a))
			if strings.Contains(name, "opt") || strings.Contains(name, "conf") {
				return false
			}
			list := i == 1 && program != "exec" && program != "execSync"
			if !list && (strings.HasSuffix(program, "Sync") || i != len(args)-1) {
				return false
			}
		default:
			if i > 1 || program == "exec" || program == "execSync" {
				return false
			}
		}
	}
	return len(args) > 0
}

func timeoutIsFetch(f *rules.File, names *timeoutNames, callee *sitter.Node) bool {
	if callee == nil || scriptName(f, callee) != "fetch" {
		return false
	}
	switch callee.Type() {
	case "identifier":
		return !names.ownFetch
	case "member_expression":
		x := callee.ChildByFieldName("object")
		return scriptKind(x) == "identifier" && slices.Contains([]string{"window", "globalThis", "self"}, scriptText(f, x))
	}
	return false
}

func timeoutFetchWaits(f *rules.File, call *sitter.Node) bool {
	args := scriptArgs(f, call)
	if len(args) == 0 {
		return false
	}
	// A request made elsewhere may be one that can be stopped.
	if args[0].Type() == "new_expression" || slices.ContainsFunc(goCodeWords(scriptName(f, args[0])), func(w string) bool {
		return w == "request" || w == "req"
	}) {
		return false
	}
	if len(args) == 1 {
		return args[0].Type() != "spread_element"
	}
	if args[1].Type() != "object" {
		return false
	}
	keys, open := scriptKeys(f, args[1])
	return !open && keys["signal"] == nil && keys["timeout"] == nil
}

// timeoutInRace reports a promise that something else may win over.
func timeoutInRace(f *rules.File, above []scriptAbove) bool {
	for i := len(above) - 1; i >= max(0, len(above)-12); i-- {
		if above[i].kind == "call_expression" && scriptName(f, above[i].node.ChildByFieldName("function")) == "race" {
			return true
		}
	}
	return false
}
