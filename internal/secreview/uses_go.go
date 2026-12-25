package secreview

import (
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// goUses notes the names of one declaration.
type goUses struct {
	*goFile
	noted
	called, passed, picked map[ast.Expr]bool
	skip                   map[*ast.Ident]bool
	keys                   map[*ast.Ident]bool // of a value whose type the file does not say
	based                  map[*ast.Ident]bool // only something of it is used
}

func (g *goFile) noteUses(tree *ast.File, parseErr error) {
	n := newNoted()
	if list, ok := parseErr.(scanner.ErrorList); ok {
		for _, e := range list {
			n.add(e.Pos.Line, use{name: "code that cannot be read", kind: useLost})
		}
	}
	for _, d := range tree.Decls {
		if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}
		g.enter(d)
		u := &goUses{goFile: g, noted: n, called: map[ast.Expr]bool{}, passed: map[ast.Expr]bool{}, picked: map[ast.Expr]bool{},
			skip: map[*ast.Ident]bool{}, keys: map[*ast.Ident]bool{}, based: map[*ast.Ident]bool{}}
		if f, ok := d.(*ast.FuncDecl); ok {
			u.skip[f.Name] = true
			if f.Body == nil {
				u.note(d, use{name: f.Name.Name, kind: useLost}) // written in another language
			}
		}
		g.each(d, u.visit)
	}
	g.fn, g.owner = "", bodyKey{}
	g.index.uses[g.src.Path] = n.done()
}

func (u *goUses) note(n ast.Node, of use) { u.add(u.set.Position(n.Pos()).Line, of) }

func bare(e ast.Expr) ast.Expr {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.UnaryExpr:
			e = x.X
		default:
			return e
		}
	}
}

func (u *goUses) pass(exprs ...ast.Expr) {
	for _, e := range exprs {
		u.passed[bare(e)] = true
	}
}

func (u *goUses) visit(n ast.Node) {
	tick()
	switch n := n.(type) {
	case *ast.CallExpr:
		f, picked := bare(n.Fun), false
		for {
			switch x := f.(type) {
			case *ast.IndexExpr:
				f, picked = bare(x.X), true
				continue
			case *ast.IndexListExpr:
				f = bare(x.X)
				continue
			}
			break
		}
		u.called[f], u.picked[f] = true, picked
		u.pass(n.Args...)
	case *ast.CompositeLit:
		if n.Type != nil {
			if t := u.typeName(n.Type); t != "" {
				u.goCode.concrete[t] = true
			}
		}
		_, plain := n.Type.(*ast.MapType)
		if a, ok := n.Type.(*ast.ArrayType); ok || a != nil {
			plain = true
		}
		for _, e := range n.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok && !plain {
					u.keys[k] = true
				}
				e = kv.Value
			}
			u.pass(e)
		}
	case *ast.AssignStmt:
		u.pass(n.Rhs...)
	case *ast.StarExpr:
		if t := u.typeName(n.X); t != "" {
			u.goCode.concrete[t] = true
		}
	case *ast.ValueSpec:
		u.pass(n.Values...)
		for _, name := range n.Names {
			u.skip[name] = true
		}
	case *ast.TypeSpec:
		u.skip[n.Name] = true
	case *ast.ReturnStmt:
		u.pass(n.Results...)
	case *ast.SendStmt:
		u.pass(n.Value)
	case *ast.StructType:
		for _, f := range n.Fields.List {
			for _, name := range f.Names {
				u.skip[name] = true
				u.goCode.fieldNames[name.Name] = u.goCode.fieldNames[name.Name] || mayBeCalled(f.Type)
			}
		}
	case *ast.InterfaceType:
		for _, f := range n.Methods.List {
			for _, name := range f.Names {
				u.skip[name] = true
			}
		}
	case *ast.LabeledStmt:
		u.skip[n.Label] = true
	case *ast.BranchStmt:
		if n.Label != nil {
			u.skip[n.Label] = true
		}
	case *ast.BadExpr, *ast.BadStmt, *ast.BadDecl:
		u.note(n, use{name: "code that cannot be read", kind: useLost})
	case *ast.SelectorExpr:
		u.skip[n.Sel] = true
		if x, ok := bare(n.X).(*ast.Ident); ok {
			if p := u.imports[x.Name]; p != "" && x.Obj == nil {
				u.skip[x] = true
				u.note(n, use{name: x.Name + "." + n.Sel.Name, ref: goRef{base: p + "." + n.Sel.Name}, called: u.called[n]})
				return
			}
			u.based[x] = true
		}
		if u.called[n] || u.passed[n] {
			u.add(u.set.Position(n.Sel.Pos()).Line, use{name: n.Sel.Name, kind: useMember, ref: u.ref(n, 0), called: u.called[n], picked: u.picked[n]})
		}
	case *ast.Ident:
		u.ident(n)
	}
}

func (u *goUses) ident(id *ast.Ident) {
	if u.skip[id] || id.Name == "_" {
		return
	}
	if id.Obj == nil || u.isPackageLevel(id) {
		if !u.keys[id] || id.Obj != nil {
			u.note(id, use{name: id.Name, ref: goRef{base: u.pkg + "." + id.Name}, called: u.called[id]})
		}
		return
	}
	of := use{name: id.Name, kind: useLocal, changed: u.changed[id.Obj]}
	var at ast.Node
	switch d := id.Obj.Decl.(type) {
	case *ast.Field:
		if u.based[id] {
			return // its type says what it is
		}
		of.kind, at = useGiven, d
	case *ast.AssignStmt:
		at = d
	case *ast.ValueSpec:
		at = d
	case *ast.TypeSpec, *ast.LabeledStmt:
		return
	default:
		of.kind = useLost
		u.note(id, of)
		return
	}
	of.line, of.end = int32(u.set.Position(at.Pos()).Line), int32(u.set.Position(at.End()).Line)
	if of.line == int32(u.set.Position(id.Pos()).Line) {
		return // no piece has the one without the other
	}
	u.note(id, of)
}

// mayBeCalled: a value of this type may be a function.
func mayBeCalled(t ast.Expr) bool {
	switch t := t.(type) {
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.StructType, *ast.InterfaceType:
		return false
	case *ast.Ident:
		return t.Obj != nil || types.Universe.Lookup(t.Name) == nil
	}
	return true
}

// goUse looks up a name of a Go file.
func (l *lookup) goUse(u *use) {
	c, code := l.of, l.of.goCode
	if u.kind == useMember {
		l.goMember(u)
		return
	}
	full := u.ref.base
	pkg := packageOf(full)
	switch v, declared := code.values[full]; {
	case len(l.in[full]) > 0:
		if !l.function(l.bodiesOf(full)) {
			l.unsure(u.name)
		}
	case declared:
		l.code(v.place, true)
		l.changes(u.name, code.changed[full])
	case code.types[full]:
	case pkg == c.goPackage(l.src.Path):
		if types.Universe.Lookup(u.name) == nil {
			l.unsure(u.name)
		}
	case !c.outside(pkg):
		l.unsure(u.name)
	}
}

// goMember looks up what is called on a value, or taken from it as a function.
func (l *lookup) goMember(u *use) {
	c, code := l.of, l.of.goCode
	typ := ""
	if n := len(u.ref.ops); n > 0 && !(n == 1 && len(l.in[u.ref.base]) > 0 && !u.ref.typed) {
		on := goRef{base: u.ref.base, typed: u.ref.typed, ops: u.ref.ops[:n-1]}
		_, typ = c.resolve(on)
	}
	var keep func(bodyKey) bool
	if typ != "" {
		plain := strings.TrimPrefix(typ, "*")
		if fn, _ := c.member(plain, u.name, 0); fn != "" {
			if !l.function(l.bodiesOf(fn)) {
				l.unsure(u.name)
			}
			return
		}
		if callable, has := c.field(plain, u.name, 0); has {
			if u.called && callable || u.picked {
				l.unsure(u.name) // a function that was put there
			}
			return
		}
		if methods, ok := code.interfaces[plain]; ok {
			keep = func(key bodyKey) bool { return c.implements(key, methods) }
		} else if (typ != plain || code.concrete[plain]) && c.outside(packageOf(plain)) {
			return // it is no interface: the method is of that module
		} else if !code.types[plain] && types.Universe.Lookup(lastName(plain)) != nil && packageOf(plain) == c.goPackage(l.src.Path) {
			return // a word of the language: an error says what it is
		}
	}
	callable, field := code.fieldNames[u.name]
	method := nameKey{u.name, "go", true}
	if !u.called && field {
		if len(l.named[method]) > 0 {
			l.unsure(u.name) // a value, or a method
			l.c.guessed = append(l.c.guessed, u.name)
		}
		return
	}
	l.guess(u.name, keep, method)
	if keep == nil && (u.called && callable || u.picked && field) {
		l.unsure(u.name)
	}
}

// outside says whether a package is known to be of another module or of the
// standard library.
func (c *collector) outside(pkg string) bool {
	if c.own == nil {
		c.own = map[string]bool{}
		for _, p := range c.packages {
			c.own[p] = true
		}
	}
	if pkg == "" || pkg == "C" || c.own[pkg] {
		return false
	}
	for p := pkg; p != "" && p != "."; p = dirOf(p) {
		if c.moduleNames[p] {
			return false
		}
	}
	return true
}

// field says whether a type has a field of this name, of its own or of what is
// embedded, and whether that may be a function.
func (c *collector) field(typ, name string, depth int) (callable, has bool) {
	if callable, has = c.goCode.has[typ+"."+name]; has || depth >= 3 {
		return callable, has
	}
	for _, e := range c.goCode.embeds[typ][:min(len(c.goCode.embeds[typ]), maxDepth)] {
		if callable, has = c.field(e, name, depth+1); has {
			return callable, has
		}
	}
	return false, false
}

// implements says whether the type of a method may have all of these.
func (c *collector) implements(key bodyKey, methods []string) bool {
	typ := key.fqn[:max(strings.LastIndexByte(key.fqn, '.'), 0)]
	if !c.goCode.types[typ] || len(c.goCode.embeds[typ]) > 0 || c.goCode.embedded[typ] {
		return true // it may get them, or give them, by embedding
	}
	return !slices.ContainsFunc(methods[:min(len(methods), maxLook)], func(m string) bool {
		tick()
		return len(c.index.in[typ+"."+m]) == 0
	})
}

// importedFolders are where the packages are that the files of a folder import.
func (c *collector) importedFolders(dir string) (out []string) {
	if c.folders == nil {
		c.folders = map[string]string{}
		for d, p := range c.packages {
			if had, ok := c.folders[p]; !ok || d < had {
				c.folders[p] = d
			}
		}
	}
	for p := range c.goCode.imports[dir] {
		if d, ok := c.folders[p]; ok {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

func (c *collector) importedFiles(file string) (out []string) {
	f := c.web.files[file]
	if f == nil {
		return nil
	}
	for _, m := range f.imports {
		if m.file != "" {
			out = append(out, m.file)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
