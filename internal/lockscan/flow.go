package lockscan

import (
	"go/ast"
	"go/token"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// collector reads the declarations of a file and goes through its functions.
type collector struct {
	facts   Facts
	fset    *token.FileSet
	imports map[string]string      // name in the file → path
	unlocks map[string][]token.Pos // where a lock is let go, by how it is written
	env     map[string]variable
	undo    []undone
	depth   int
	ids     int
	hidden  map[string]bool // type names that mean something else in this function
	steps   int
	// Of the function with a name that is read now:
	declared int
	loose    []loosened
	lastly   map[string]int // instance → its last place in loose, and one more
}

// loosened is a lock let go by another function than the one that took it.
type loosened struct {
	instance string
	lock     int
}

type variable struct {
	value    value
	instance string
	depth    int
}

type undone struct {
	name string
	was  variable
	had  bool
}

func collect(name string, fset *token.FileSet, file *ast.File) (Facts, int) {
	c := &collector{fset: fset, imports: map[string]string{}, unlocks: map[string][]token.Pos{}, env: map[string]variable{}, hidden: map[string]bool{}}
	c.facts = Facts{Path: name, dir: dirOf(name), types: map[string]typeInfo{}, twice: map[string]bool{}, vars: map[string]string{}}
	if file == nil || fset == nil || file.Name == nil {
		return c.facts, 0
	}
	c.facts.Package = c.facts.dir + " " + file.Name.Name
	for _, s := range file.Imports {
		c.addImport(s)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		c.steps++
		if s, ok := n.(*ast.SelectorExpr); ok && (s.Sel.Name == "Unlock" || s.Sel.Name == "RUnlock") {
			name := written(s.X)
			c.unlocks[name] = append(c.unlocks[name], s.Sel.Pos())
		}
		return true
	})
	for _, all := range c.unlocks {
		slices.Sort(all)
	}
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok {
			c.declarations(g)
		}
	}
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok {
			c.function(f)
		}
	}
	return c.facts, c.steps
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

func (c *collector) addImport(s *ast.ImportSpec) {
	p, err := strconv.Unquote(s.Path.Value)
	if err != nil || strings.Contains(p, " ") {
		return
	}
	name := path.Base(p)
	if majorVersion.MatchString(name) {
		name = path.Base(path.Dir(p))
	}
	if s.Name != nil {
		name = s.Name.Name
	}
	c.imports[name] = p
}

// lastName is the name an expression ends with.
func lastName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.SelectorExpr:
			return x.Sel.Name
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return ""
		}
	}
}

// written is an expression without what is in its brackets.
func written(e ast.Expr) string {
	var names []string
	for len(names) <= mostSteps {
		switch x := e.(type) {
		case *ast.Ident:
			names = append(names, x.Name)
			slices.Reverse(names)
			return strings.Join(names, ".")
		case *ast.SelectorExpr:
			names, e = append(names, x.Sel.Name), x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return ""
		}
	}
	return ""
}

// notWritten is what an instance has and the source has not.
var notWritten = regexp.MustCompile(`#[0-9]+|\[[^\]]*\]`)

func (c *collector) line(p token.Pos) int { return c.fset.PositionFor(p, false).Line }

func (c *collector) declarations(g *ast.GenDecl) {
	for _, s := range g.Specs {
		c.steps++
		switch s := s.(type) {
		case *ast.TypeSpec:
			info := typeInfo{}
			if st, ok := s.Type.(*ast.StructType); ok {
				info.fields, info.aStruct = c.fields(s.Name.Name, st, 0), true
			} else {
				info.under = c.typ(s.Type, "")
			}
			c.addType(s.Name.Name, info)
		case *ast.ValueSpec:
			if g.Tok != token.VAR {
				continue
			}
			for i, n := range s.Names {
				t := ""
				if s.Type != nil {
					t = c.typ(s.Type, n.Name)
				} else if i < len(s.Values) && len(s.Values) == len(s.Names) {
					t = c.made(s.Values[i])
				}
				c.facts.vars[n.Name] = t
			}
		}
	}
}

func (c *collector) addType(name string, info typeInfo) {
	if had, ok := c.facts.types[name]; ok && !reflect.DeepEqual(had, info) {
		c.facts.twice[name] = true
	}
	c.facts.types[name] = info
}

func (c *collector) fields(of string, st *ast.StructType, deep int) []field {
	var out []field
	if st.Fields == nil {
		return nil
	}
	for _, f := range st.Fields.List {
		c.steps++
		if len(f.Names) == 0 {
			e := f.Type
			if s, ok := e.(*ast.StarExpr); ok {
				e = s.X
			}
			out = append(out, field{lastName(e), c.typ(f.Type, ""), true})
			continue
		}
		// Structs within structs are types without a name of their own: all
		// fields of one line have the same.
		t := ""
		if deep < mostSteps {
			t = c.typeAt(f.Type, of+"."+f.Names[0].Name, deep+1)
		}
		for _, n := range f.Names {
			out = append(out, field{n.Name, t, false})
		}
	}
	return out
}

func (c *collector) typ(e ast.Expr, name string) string { return c.typeAt(e, name, 0) }

// typeAt writes a type down. A struct without a name gets the one given.
func (c *collector) typeAt(e ast.Expr, name string, deep int) string {
	before := ""
	for range mostSteps {
		c.steps++
		switch x := e.(type) {
		case *ast.Ident:
			if c.hidden[x.Name] {
				return ""
			}
			return before + typeNamed + x.Name
		case *ast.SelectorExpr:
			p, ok := x.X.(*ast.Ident)
			if !ok || c.imports[p.Name] == "" {
				return ""
			}
			if c.imports[p.Name] == "sync" {
				switch x.Sel.Name {
				case "Mutex":
					return before + typeMutex
				case "RWMutex":
					return before + typeRWMutex
				}
				return ""
			}
			return before + typeOther + c.imports[p.Name] + " " + x.Sel.Name
		case *ast.StructType:
			if name == "" {
				return ""
			}
			c.addType(name+"{}", typeInfo{fields: c.fields(name, x, deep), aStruct: true})
			return before + typeNamed + name + "{}"
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.StarExpr:
			before, e = before+"*", x.X
		case *ast.ArrayType:
			before, e = before+stepElement, x.Elt
		case *ast.Ellipsis:
			before, e = before+stepElement, x.Elt
		case *ast.MapType:
			before, e = before+stepElement, x.Value
		case *ast.ChanType:
			before, e = before+stepElement, x.Value
		default:
			return ""
		}
	}
	return ""
}

// made is the type of a value that says it itself, as T{} and new(T) do.
func (c *collector) made(e ast.Expr) string {
	star := ""
	for range mostSteps {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return ""
			}
			star, e = "*", x.X
		case *ast.CompositeLit:
			if t := c.typ(x.Type, ""); t != "" {
				return star + t
			}
			return ""
		case *ast.TypeAssertExpr:
			if x.Type == nil {
				return ""
			}
			return c.typ(x.Type, "")
		case *ast.CallExpr:
			if f, ok := x.Fun.(*ast.Ident); ok && len(x.Args) > 0 && !c.isVariable(f.Name) {
				switch f.Name {
				case "new":
					if t := c.typ(x.Args[0], ""); t != "" {
						return "*" + t
					}
				case "make":
					return c.typ(x.Args[0], "")
				}
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}

func (c *collector) isVariable(name string) bool {
	_, ok := c.env[name]
	return ok
}

func (c *collector) open() int { c.depth++; return len(c.undo) }
func (c *collector) close(mark int) {
	c.depth--
	for len(c.undo) > mark {
		u := c.undo[len(c.undo)-1]
		c.undo = c.undo[:len(c.undo)-1]
		if u.had {
			c.env[u.name] = u.was
		} else {
			delete(c.env, u.name)
		}
	}
}

func (c *collector) declare(name string, v value, instance string) {
	if name == "_" {
		return
	}
	if instance == "" {
		c.ids++
		instance = name + "#" + strconv.Itoa(c.ids)
	}
	was, had := c.env[name]
	c.undo = append(c.undo, undone{name, was, had})
	c.env[name] = variable{v, instance, c.depth}
}

// find says how to come to the value of an expression and which one it is
// within the function. Both are "" when that cannot be told.
func (c *collector) find(e ast.Expr) (value, string) {
	var steps, names []string // from the end
	var root value
	instance := ""
	for ; ; c.steps++ {
		if len(steps) > mostSteps || len(names) > mostSteps {
			return value{}, ""
		}
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			names = append(names, "")
			continue
		case *ast.StarExpr:
			e = x.X
			names = append(names, "")
			continue
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				e = x.X
				names = append(names, "")
				continue
			}
		case *ast.IndexExpr:
			steps, names = append(steps, stepElement), append(names, "["+c.index(x.Index)+"]")
			e = x.X
			continue
		case *ast.SelectorExpr:
			if p, ok := x.X.(*ast.Ident); ok && !c.isVariable(p.Name) && c.imports[p.Name] != "" {
				root, instance = value{root: rootOther + c.imports[p.Name] + " " + x.Sel.Name}, p.Name+"/"+x.Sel.Name
				break
			}
			steps, names = append(steps, x.Sel.Name), append(names, "."+x.Sel.Name)
			e = x.X
			continue
		case *ast.CallExpr:
			switch f := x.Fun.(type) {
			case *ast.Ident:
				if !c.isVariable(f.Name) {
					root.root = rootCall + f.Name
				}
			case *ast.SelectorExpr:
				if p, ok := f.X.(*ast.Ident); ok && !c.isVariable(p.Name) && c.imports[p.Name] != "" {
					root.root = rootOtherCall + c.imports[p.Name] + " " + f.Sel.Name
					break
				}
				c.ids++
				steps, names = append(steps, stepMethod+f.Sel.Name), append(names, "()#"+strconv.Itoa(c.ids))
				e = f.X
				continue
			}
			if t := c.made(x); t != "" {
				root.root = rootType + t
			}
			c.ids++
			instance = "()#" + strconv.Itoa(c.ids)
		case *ast.CompositeLit, *ast.TypeAssertExpr:
			if t := c.made(x); t != "" {
				root.root = rootType + t
			}
			c.ids++
			instance = "{}#" + strconv.Itoa(c.ids)
		case *ast.Ident:
			if v, ok := c.env[x.Name]; ok {
				root, instance = v.value, v.instance
			} else {
				root, instance = value{root: rootVar + x.Name}, x.Name
			}
		}
		break
	}
	if root.root == "" || len(root.steps)+len(steps) > mostSteps || len(instance) > 1000 {
		return value{}, ""
	}
	slices.Reverse(steps)
	slices.Reverse(names)
	return value{root.root, slices.Concat(root.steps, steps)}, instance + strings.Join(names, "")
}

func (c *collector) index(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if len(x.Value) < 50 {
			return x.Value
		}
	case *ast.Ident:
		if v, ok := c.env[x.Name]; ok {
			return v.instance
		}
		return x.Name
	}
	c.ids++
	return "#" + strconv.Itoa(c.ids)
}

// flow goes through one function in the order it runs.
type flow struct {
	*collector
	function int
	locked   map[string]bool
	unlocked map[string]int // instance → lock
	deferred map[string]token.Pos
	borrowed map[string]bool // let go before it was taken: whoever calls has it and gets it back
	targets  []target
	// Of the whole declaration, with the functions inside it:
	whole *whole
}

type whole struct {
	locked map[string]bool
	kept   []keeping
}

// state is what is held at a place for sure, whichever way led there.
type state struct {
	held []held
	dead bool // nobody comes here
}

type target struct {
	label  string
	loop   bool
	breaks *state
}

func (c *collector) function(d *ast.FuncDecl) {
	if d.Body == nil {
		return
	}
	fn := function{name: d.Name.Name, shown: d.Name.Name}
	mark := c.open()
	defer c.close(mark)
	if len(c.hidden) > 0 { // to empty a large map costs as much each time
		c.hidden = map[string]bool{}
	}
	c.declared, c.loose, c.lastly = len(c.facts.funcs), nil, map[string]int{}
	if d.Type.TypeParams != nil {
		for _, f := range d.Type.TypeParams.List {
			for _, n := range f.Names {
				c.hidden[n.Name] = true
			}
		}
	}
	if d.Recv != nil && len(d.Recv.List) == 1 {
		f := d.Recv.List[0]
		t := c.typ(f.Type, "")
		fn.receiver = strings.TrimPrefix(strings.TrimPrefix(t, "*"), typeNamed)
		fn.shown = fn.receiver + "." + fn.shown
		if len(f.Names) == 1 {
			c.declare(f.Names[0].Name, value{root: rootType + t}, "")
			fn.instance = c.env[f.Names[0].Name].instance
		}
	}
	if r := d.Type.Results; r != nil && len(r.List) > 0 {
		fn.result = c.typ(r.List[0].Type, "")
	}
	w := &whole{locked: map[string]bool{}}
	from := len(c.facts.given)
	at := c.body(fn, d.Type, d.Body, w)
	for i, l := range c.loose {
		c.steps++
		if !w.locked[l.instance] && c.lastly[l.instance] == i+1 {
			c.facts.funcs[at].alone = append(c.facts.funcs[at].alone, l.lock)
		}
	}
	for _, k := range w.kept {
		if c.lastly[c.facts.locks[k.lock].instance] == 0 {
			c.facts.kept = append(c.facts.kept, k)
		}
	}
	// Only the locks it takes itself matter.
	own := slices.DeleteFunc(c.facts.given[from:], func(g giving) bool {
		c.steps++
		return !w.locked[g.instance]
	})
	c.facts.given = c.facts.given[:from+len(own)]
}

// body goes through a function, with a name or without, and gives its number.
func (c *collector) body(fn function, typ *ast.FuncType, body *ast.BlockStmt, w *whole) int {
	at := len(c.facts.funcs)
	fn.declared = c.declared
	c.facts.funcs = append(c.facts.funcs, fn)
	mark := c.open()
	defer c.close(mark)
	for _, list := range []*ast.FieldList{typ.Params, typ.Results} {
		if list == nil {
			continue
		}
		for _, f := range list.List {
			t := c.typ(f.Type, "")
			if list == typ.Params {
				for range max(len(f.Names), 1) {
					c.facts.funcs[at].params = append(c.facts.funcs[at].params, t)
				}
			}
			for _, n := range f.Names {
				v := value{}
				if t != "" {
					v.root = rootType + t
				}
				c.declare(n.Name, v, "")
			}
		}
	}
	f := &flow{collector: c, function: at, locked: map[string]bool{}, unlocked: map[string]int{}, deferred: map[string]token.Pos{}, borrowed: map[string]bool{}, whole: w}
	end := f.block(body.List, state{})
	f.leave(end, body.Rbrace, nil)
	for instance := range f.locked {
		w.locked[instance] = true
	}
	for instance, lock := range f.unlocked {
		if !f.locked[instance] {
			c.loosen(instance, lock)
		}
	}
	return at
}

func (c *collector) loosen(instance string, lock int) {
	c.loose = append(c.loose, loosened{instance, lock})
	c.lastly[instance] = len(c.loose)
}

func (f *flow) giveUp() { f.facts.funcs[f.function].unsure = true }

// leave notes what is still held where the function ends.
func (f *flow) leave(s state, at token.Pos, given []string) {
	if s.dead {
		return
	}
	for _, h := range s.held {
		f.steps++
		instance := f.facts.locks[h.lock].instance
		if p, ok := f.deferred[instance]; ok && p < at || f.borrowed[instance] || slices.ContainsFunc(given, func(g string) bool { return within(instance, g) }) {
			continue
		}
		if slices.ContainsFunc(f.whole.kept[max(0, len(f.whole.kept)-mostHeld):], func(k keeping) bool { return k.lock == h.lock }) {
			continue // one way out is enough
		}
		f.whole.kept = append(f.whole.kept, keeping{f.function, h.lock, h.line, f.line(at)})
	}
}

// within reports a lock that is the value itself or a part of it.
func within(lock, value string) bool {
	return value != "" && strings.HasPrefix(lock, value) && (len(lock) == len(value) || lock[len(value)] == '.' || lock[len(value)] == '[')
}

func (f *flow) without(s state, drop func(instance string) bool) state {
	var kept []held
	for i, h := range s.held {
		f.steps++
		if drop(f.facts.locks[h.lock].instance) {
			if kept == nil {
				kept = slices.Clone(s.held[:i])
			}
		} else if kept != nil {
			kept = append(kept, h)
		}
	}
	if kept != nil {
		s.held = kept
	}
	return s
}

// both is what is held whichever of two ways was taken.
func (f *flow) both(a, b state) state {
	if a.dead {
		return b
	}
	if b.dead {
		return a
	}
	return f.without(a, func(instance string) bool {
		return !slices.ContainsFunc(b.held, func(h held) bool { f.steps++; return f.facts.locks[h.lock].instance == instance })
	})
}

func (f *flow) block(list []ast.Stmt, s state) state {
	mark := f.open()
	defer f.close(mark)
	for _, st := range list {
		s = f.statement(st, s, "")
	}
	return s
}

func (f *flow) statement(st ast.Stmt, s state, label string) state {
	f.steps++
	switch st := st.(type) {
	case nil:
	case *ast.BlockStmt:
		return f.block(st.List, s)
	case *ast.LabeledStmt:
		return f.statement(st.Stmt, s, st.Label.Name)
	case *ast.ExprStmt:
		s = f.expression(st.X, s)
		if call, ok := st.X.(*ast.CallExpr); ok && f.ends(call) {
			s = state{dead: true}
		}
	case *ast.AssignStmt:
		return f.assign(st, s)
	case *ast.DeclStmt:
		return f.local(st, s)
	case *ast.DeferStmt:
		return f.later(st, s)
	case *ast.GoStmt:
		for _, a := range st.Call.Args {
			s = f.expression(a, s)
		}
		f.give(st.Call)
		if lit, ok := st.Call.Fun.(*ast.FuncLit); ok {
			return f.literal(lit, s, false)
		}
	case *ast.ReturnStmt:
		var given []string
		for _, r := range st.Results {
			s = f.expression(r, s)
			given = append(given, f.given(r)...)
		}
		f.leave(s, st.Pos(), given)
		return state{dead: true}
	case *ast.BranchStmt:
		return f.branch(st, s)
	case *ast.IfStmt:
		mark := f.open()
		defer f.close(mark)
		s = f.statement(st.Init, s, "")
		s = f.expression(st.Cond, s)
		yes := f.block(st.Body.List, s)
		if st.Else != nil {
			s = f.statement(st.Else, s, "")
		}
		return f.both(yes, s)
	case *ast.ForStmt:
		mark := f.open()
		defer f.close(mark)
		s = f.statement(st.Init, s, "")
		s = f.before(st, s)
		if st.Cond != nil {
			s = f.expression(st.Cond, s)
		}
		return f.loop(st.Body, st.Post, s, label, st.Cond == nil)
	case *ast.RangeStmt:
		return f.ranges(st, s, label)
	case *ast.SwitchStmt:
		mark := f.open()
		defer f.close(mark)
		s = f.statement(st.Init, s, "")
		if st.Tag != nil {
			s = f.expression(st.Tag, s)
		}
		return f.cases(st.Body, s, label, false)
	case *ast.TypeSwitchStmt:
		mark := f.open()
		defer f.close(mark)
		s = f.statement(st.Init, s, "")
		s = f.statement(st.Assign, s, "")
		return f.cases(st.Body, s, label, false)
	case *ast.SelectStmt:
		return f.cases(st.Body, s, label, true)
	case *ast.SendStmt:
		f.giveTo(st.Value, call{}, 0)
		return f.expression(st.Value, f.expression(st.Chan, s))
	case *ast.IncDecStmt:
		return f.expression(st.X, s)
	}
	return s
}

// before drops the locks a loop lets go somewhere: when it comes round again
// they may be gone.
func (f *flow) before(loop ast.Node, s state) state {
	return f.without(s, func(instance string) bool {
		at := f.unlocks[notWritten.ReplaceAllString(instance, "")]
		i, _ := slices.BinarySearch(at, loop.Pos())
		return i < len(at) && at[i] < loop.End()
	})
}

func (f *flow) loop(body *ast.BlockStmt, post ast.Stmt, s state, label string, forever bool) state {
	t := target{label: label, loop: true, breaks: &state{dead: true}}
	f.targets = append(f.targets, t)
	end := f.block(body.List, s)
	if post != nil && !end.dead {
		end = f.statement(post, end, "")
	}
	f.targets = f.targets[:len(f.targets)-1]
	if forever {
		return *t.breaks
	}
	return f.both(f.both(s, end), *t.breaks)
}

func (f *flow) ranges(st *ast.RangeStmt, s state, label string) state {
	mark := f.open()
	defer f.close(mark)
	s = f.before(st, f.expression(st.X, s))
	if st.Tok == token.DEFINE {
		if k, ok := st.Key.(*ast.Ident); ok {
			f.declare(k.Name, value{}, "")
		}
		if v, ok := st.Value.(*ast.Ident); ok {
			of, _ := f.find(st.X)
			if of.root != "" {
				of.steps = append(of.steps, stepElement, stepAssigned)
			}
			f.declare(v.Name, of, "")
		}
	} else {
		for _, e := range []ast.Expr{st.Key, st.Value} {
			if e != nil {
				s = f.assigned(e, s)
			}
		}
	}
	return f.loop(st.Body, nil, s, label, false)
}

func (f *flow) cases(body *ast.BlockStmt, s state, label string, all bool) state {
	t := target{label: label, breaks: &state{dead: true}}
	f.targets = append(f.targets, t)
	out := state{dead: true}
	fell := state{dead: true}
	for _, c := range body.List {
		mark := f.open()
		in := s
		var list []ast.Stmt
		switch c := c.(type) {
		case *ast.CaseClause:
			for _, e := range c.List {
				in = f.expression(e, in)
			}
			all = all || c.List == nil
			list = c.Body
		case *ast.CommClause:
			in = f.statement(c.Comm, in, "")
			list = c.Body
		}
		end := f.block(list, f.both(in, fell))
		fell = state{dead: true}
		if n := len(list); n > 0 {
			if b, ok := list[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				fell, end = end, fell
			}
		}
		out = f.both(out, end)
		f.close(mark)
	}
	f.targets = f.targets[:len(f.targets)-1]
	if !all {
		out = f.both(out, s)
	}
	return f.both(out, *t.breaks)
}

func (f *flow) branch(st *ast.BranchStmt, s state) state {
	switch st.Tok {
	case token.GOTO:
		f.giveUp()
	case token.BREAK:
		for i := len(f.targets) - 1; i >= 0; i-- {
			f.steps++
			if t := f.targets[i]; st.Label == nil || t.label == st.Label.Name {
				*t.breaks = f.both(*t.breaks, s)
				break
			}
			if len(f.targets)-i > mostHeld {
				f.giveUp()
				break
			}
		}
	case token.FALLTHROUGH:
		return s
	}
	return state{dead: true}
}

// ends reports a call after which nothing follows.
func (f *flow) ends(call *ast.CallExpr) bool {
	switch x := call.Fun.(type) {
	case *ast.Ident:
		return x.Name == "panic" && !f.isVariable("panic")
	case *ast.SelectorExpr:
		p, ok := x.X.(*ast.Ident)
		if !ok {
			return strings.HasPrefix(x.Sel.Name, "Fatal")
		}
		switch x.Sel.Name {
		case "Exit":
			return p.Name == "os"
		case "Goexit":
			return p.Name == "runtime"
		case "FailNow", "SkipNow", "Skip", "Skipf":
			return p.Name == "t" || p.Name == "b" || p.Name == "tb"
		}
		return strings.HasPrefix(x.Sel.Name, "Fatal") || strings.HasPrefix(x.Sel.Name, "Panic") && p.Name == "log"
	}
	return false
}

// given are the values a result hands over as they are.
func (f *flow) given(e ast.Expr) []string {
	var out []string
	ast.Inspect(e, func(n ast.Node) bool {
		f.steps++
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectorExpr:
			if _, instance := f.find(x); instance != "" {
				out = append(out, instance)
			}
			_, plain := x.X.(*ast.Ident)
			return !plain
		case *ast.Ident:
			if v, ok := f.env[x.Name]; ok {
				out = append(out, v.instance)
			}
		}
		return true
	})
	return out
}

func (f *flow) local(st *ast.DeclStmt, s state) state {
	g, ok := st.Decl.(*ast.GenDecl)
	if !ok {
		return s
	}
	for _, spec := range g.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			f.hidden[spec.Name.Name] = true
		case *ast.ValueSpec:
			for _, v := range spec.Values {
				s = f.expression(v, s)
			}
			for i, n := range spec.Names {
				v, instance := value{}, ""
				if spec.Type != nil {
					if t := f.typ(spec.Type, ""); t != "" {
						v.root = rootType + t
					}
				} else if len(spec.Values) == len(spec.Names) {
					v, instance = f.find(spec.Values[i])
				}
				f.declare(n.Name, v, instance)
			}
		}
	}
	return s
}

func (f *flow) assign(st *ast.AssignStmt, s state) state {
	for _, e := range st.Rhs {
		s = f.expression(e, s)
	}
	type found struct {
		value    value
		instance string
	}
	from := make([]found, len(st.Lhs))
	for i, e := range st.Lhs {
		if _, ok := e.(*ast.Ident); !ok && i < len(st.Rhs) {
			f.giveTo(st.Rhs[i], call{}, 0)
		}
		if i < len(st.Rhs) && (i == 0 || len(st.Lhs) == len(st.Rhs)) {
			v, instance := f.find(st.Rhs[i])
			from[i] = found{v, instance}
			if st.Tok != token.DEFINE {
				// From here on the value has two names.
				if id, ok := st.Rhs[i].(*ast.Ident); ok && f.isVariable(id.Name) {
					s = f.without(s, func(lock string) bool { return within(lock, instance) })
				}
			}
		}
	}
	for i, e := range st.Lhs {
		id, ok := e.(*ast.Ident)
		if st.Tok != token.DEFINE || !ok {
			s = f.assigned(e, s)
			continue
		}
		if had, ok := f.env[id.Name]; ok && had.depth == f.depth {
			s = f.without(s, func(lock string) bool { return within(lock, had.instance) })
		}
		f.declare(id.Name, from[i].value, from[i].instance)
	}
	return s
}

// assigned is told that something else is in a place now.
func (f *flow) assigned(e ast.Expr, s state) state {
	id, ok := e.(*ast.Ident)
	if !ok {
		s = f.expression(e, s)
		if _, instance := f.find(e); instance != "" {
			s = f.without(s, func(lock string) bool { return within(lock, instance) })
		}
		return s
	}
	v, ok := f.env[id.Name]
	if !ok {
		return f.without(s, func(lock string) bool { return within(lock, id.Name) })
	}
	s = f.without(s, func(lock string) bool { return within(lock, v.instance) })
	if n := len(v.value.steps); n > 0 && v.value.steps[n-1] != stepAssigned || strings.HasPrefix(v.value.root, rootVar) {
		v.value.steps = append(slices.Clone(v.value.steps), stepAssigned)
		f.undo = append(f.undo, undone{id.Name, f.env[id.Name], true})
		f.env[id.Name] = v
	}
	return s
}

func (f *flow) later(st *ast.DeferStmt, s state) state {
	for _, a := range st.Call.Args {
		s = f.expression(a, s)
	}
	f.give(st.Call)
	switch x := st.Call.Fun.(type) {
	case *ast.FuncLit:
		return f.literal(x, s, true)
	case *ast.SelectorExpr:
		if x.Sel.Name == "Unlock" || x.Sel.Name == "RUnlock" {
			if n, instance := f.lockAt(x.X); instance != "" {
				f.unlocked[instance] = n
				f.isDeferred(instance, st.Pos())
				return s
			}
		}
		return f.expression(x.X, s)
	}
	return s
}

func (f *flow) isDeferred(instance string, at token.Pos) {
	if had, ok := f.deferred[instance]; !ok || at < had {
		f.deferred[instance] = at
	}
}

// literal goes through a function without a name. When it runs is not known,
// so it starts with nothing held.
func (f *flow) literal(lit *ast.FuncLit, s state, deferred bool) state {
	w := &whole{locked: f.whole.locked, kept: f.whole.kept}
	before := len(f.loose)
	f.body(function{shown: f.facts.funcs[f.function].shown}, lit.Type, lit.Body, w)
	f.whole.kept = w.kept
	if deferred || len(f.loose) == before {
		return s
	}
	return f.without(s, func(instance string) bool { return f.lastly[instance] > before })
}

// give notes the locks a call is given.
func (f *flow) give(of *ast.CallExpr) {
	if len(of.Args) == 0 {
		return
	}
	to := call{function: f.function}
	switch x := of.Fun.(type) {
	case *ast.Ident:
		if !f.isVariable(x.Name) {
			to.name = x.Name
		}
	case *ast.SelectorExpr:
		if p, ok := x.X.(*ast.Ident); ok && !f.isVariable(p.Name) && f.imports[p.Name] != "" {
			if f.imports[p.Name] == "sync" {
				return // sync.NewCond lets nothing go by itself
			}
			to.path, to.name = f.imports[p.Name], x.Sel.Name
		} else if v, instance := f.find(x.X); instance != "" {
			to.on, to.instance, to.method, to.name = v, instance, true, x.Sel.Name
		}
	}
	for i, a := range of.Args {
		f.giveTo(a, to, i)
	}
}

func (f *flow) giveTo(e ast.Expr, to call, argument int) {
	switch x := e.(type) {
	case *ast.BasicLit, *ast.FuncLit, *ast.CompositeLit, *ast.CallExpr, *ast.BinaryExpr:
		return
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			return
		}
	}
	if _, instance := f.find(e); instance != "" {
		f.facts.given = append(f.facts.given, giving{f.declared, instance, to, argument})
	}
}

// expression goes through the calls of an expression, the inner ones first.
func (f *flow) expression(e ast.Expr, s state) state {
	if e == nil {
		return s
	}
	var open []ast.Node
	ast.Inspect(e, func(n ast.Node) bool {
		f.steps++
		if n != nil {
			if lit, ok := n.(*ast.FuncLit); ok {
				s = f.literal(lit, s, false)
				return false
			}
			open = append(open, n)
			return true
		}
		n = open[len(open)-1]
		open = open[:len(open)-1]
		switch n := n.(type) {
		case *ast.CallExpr:
			f.give(n)
			s = f.called(n, s)
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					e = kv.Value
				}
				f.giveTo(e, call{}, 0)
			}
		case *ast.SelectorExpr:
			if n.Sel.Name != "Unlock" && n.Sel.Name != "RUnlock" {
				break
			}
			if len(open) > 0 {
				if call, ok := open[len(open)-1].(*ast.CallExpr); ok && call.Fun == n {
					break
				}
			}
			// The function itself is handed to somebody.
			if lock, instance := f.lockAt(n.X); instance != "" {
				f.loosen(instance, lock)
				s = f.without(s, func(l string) bool { return l == instance })
			}
		}
		return true
	})
	return s
}

// lockAt writes a used lock down.
func (f *flow) lockAt(e ast.Expr) (int, string) {
	v, instance := f.find(e)
	if instance == "" {
		return 0, ""
	}
	f.facts.locks = append(f.facts.locks, lock{v, instance, lastName(e)})
	return len(f.facts.locks) - 1, instance
}

func (f *flow) called(call *ast.CallExpr, s state) state {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		if id, ok := call.Fun.(*ast.Ident); ok && len(s.held) > 0 && !f.isVariable(id.Name) {
			f.note(call, s, value{}, "", false, "", id.Name)
		}
		return s
	}
	name := sel.Sel.Name
	if p, ok := sel.X.(*ast.Ident); ok && !f.isVariable(p.Name) && f.imports[p.Name] != "" {
		if len(s.held) > 0 {
			f.note(call, s, value{}, "", false, f.imports[p.Name], name)
		}
		return s
	}
	if len(call.Args) == 0 {
		switch name {
		case "Lock", "RLock":
			return f.take(sel.X, name == "RLock", call, s)
		case "Unlock", "RUnlock":
			n, instance := f.lockAt(sel.X)
			if instance == "" {
				return state{dead: s.dead}
			}
			if _, ok := f.unlocked[instance]; !ok {
				f.unlocked[instance] = n
				f.borrowed[instance] = !f.locked[instance]
			}
			// Which of two of the same name it is may not be sure.
			last := instance[strings.LastIndexByte(instance, '.')+1:]
			return f.without(s, func(l string) bool {
				return l == instance || !f.locked[instance] && l[strings.LastIndexByte(l, '.')+1:] == last
			})
		case "TryLock", "TryRLock":
			if n, instance := f.lockAt(sel.X); instance != "" {
				f.locked[instance] = true
				f.loosen(instance, n)
			}
			return s
		}
	}
	if len(s.held) > 0 {
		if v, instance := f.find(sel.X); instance != "" {
			f.note(call, s, v, instance, true, "", name)
		}
	}
	return s
}

func (f *flow) note(at *ast.CallExpr, s state, on value, instance string, method bool, path, name string) {
	if !s.dead {
		f.facts.calls = append(f.facts.calls, call{f.function, f.line(at.Pos()), s.held, on, instance, method, path, name})
	}
}

func (f *flow) take(e ast.Expr, read bool, at *ast.CallExpr, s state) state {
	n, instance := f.lockAt(e)
	if instance == "" || s.dead {
		return s
	}
	f.locked[instance] = true
	h := held{n, f.line(at.Pos()), read}
	fn := &f.facts.funcs[f.function]
	fn.takes = append(fn.takes, h)
	if len(s.held) > 0 {
		f.facts.takes = append(f.facts.takes, taking{f.function, s.held, h})
	}
	s = f.without(s, func(l string) bool { return l == instance })
	if len(s.held) >= mostHeld {
		f.giveUp()
		return state{}
	}
	s.held = append(slices.Clone(s.held), h)
	return s
}
