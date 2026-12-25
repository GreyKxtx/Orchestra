package dbschema

import (
	"go/ast"
	gotoken "go/token"
	"slices"
	"strconv"
	"strings"
)

// goReader goes through the declarations of one Go file.
type goReader struct {
	path      string
	src       []byte
	file      *gotoken.File
	lines     []int
	consts    map[string]string
	out       goFile
	packages  map[string]string        // the imported ones, by the name they have here
	numbers   map[string]*ast.BasicLit // the whole numbers among this file's constants
	joined    map[string]bool          // see goFile.Joined
	passed    map[string]bool          // see goFile.Passed
	versions  map[versionNumber]int    // the places in out of those that are there
	own       map[string]bool          // the methods that are no database calls, see goFile.Continues
	continued map[string]bool          // those of this file
	used      int                      // of maxConstUse

	// Of the declaration being read.
	fn     string
	scope  scope
	names  map[ast.Expr]string // what a value is given to
	marks  map[ast.Expr]mark
	number versionReader
}

type mark int

const (
	seen  mark = iota + 1 // it is read already, as a part of a larger one
	built                 // it is one part of a text put together elsewhere
	prose                 // it is an error or a line of a log
)

// scope is the names a declaration makes for itself. Where in it each of them
// holds is not followed: one that is declared anywhere inside is never taken
// for the constant of the package.
type scope struct {
	declared map[string]bool
	consts   map[string]ast.Expr // declared here once, as a constant
	joined   map[string]bool     // put together with other text
	passed   map[string]bool     // given to what is not known, see fate
	fates    map[ast.Expr]fate
}

func (r *goReader) declaration(d ast.Decl) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		r.fn = shortName(d.Name.Name)
		if d.Recv != nil && len(d.Recv.List) > 0 {
			if t := typeName(d.Recv.List[0].Type); t != "" {
				r.fn = shortName(t) + "." + r.fn
			}
		}
		r.body(d, d.Name.Name)
		if d.Recv != nil && runs[d.Name.Name] && r.continues(d.Type.Params) {
			r.continued[d.Name.Name] = true
		}
	case *ast.GenDecl:
		if d.Tok == gotoken.IMPORT {
			return
		}
		for _, spec := range d.Specs {
			v, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, value := range v.Values {
				name := v.Names[min(i, len(v.Names)-1)].Name
				// A function kept in a variable goes by its name; a text does not.
				if r.fn = ""; hasFunction(value) {
					r.fn = shortName(name)
				}
				r.body(value, name)
			}
		}
	}
}

// continues reports whether one of the texts the declaration that was just read
// is given is put together with more there.
func (r *goReader) continues(params *ast.FieldList) bool {
	return slices.ContainsFunc(params.List, func(p *ast.Field) bool {
		t, ok := p.Type.(*ast.Ident)
		return ok && t.Name == "string" && slices.ContainsFunc(p.Names, func(n *ast.Ident) bool { return r.scope.joined[n.Name] })
	})
}

func hasFunction(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		_, is := n.(*ast.FuncLit)
		found = found || is
		return !found
	})
	return found
}

// typeName is the type of a receiver: *Store[K] is Store.
func typeName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// body reads a function, or a value declared outside of any. name is what the
// package knows it by.
func (r *goReader) body(n ast.Node, name string) {
	r.names, r.marks = map[ast.Expr]string{}, map[ast.Expr]mark{}
	r.scope = r.scopeOf(n, name)
	r.number = versionReader{names: map[string]bool{}}
	if e, ok := n.(ast.Expr); ok {
		r.names[e] = name
	}
	var stack []ast.Node
	ast.Inspect(n, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		r.node(n, name, stack)
		return true
	})
	if len(r.number.reads) > 0 {
		r.comparisons(n)
	}
}

// fate is what becomes of a value. The zero one is that it stays as it is: it
// is run, shown, or compared with.
type fate struct {
	how fateKind
	// names is the variables, fields and functions it is given to. One that is
	// no variable of the declaration for certain has a "." before it.
	names []string
	// more is said of a call when another one goes on with what it gives back:
	// db.Raw("…").Joins("…").
	more bool
}

type fateKind int

const (
	kept   fateKind = iota
	passed          // it goes where it is not followed: a pointer, a buffer, a function that is not known
	joined          // it is put together with other text
)

const maxFateNames = 4

// also is the fate with one more name.
func (f fate) also(name string) fate {
	switch {
	case name == "" || name == "." || name == "_":
	case len(f.names) == maxFateNames:
		f.how = max(f.how, passed)
	default:
		f.names = append(f.names[:len(f.names):len(f.names)], name)
	}
	return f
}

func (f fate) nothing() bool { return f.how == kept && len(f.names) == 0 && !f.more }

// scopeOf goes over a declaration once before it is read: what is put to a
// text further down matters to the text above. name is what the package knows
// the declaration by.
func (r *goReader) scopeOf(n ast.Node, name string) scope {
	s := scope{
		declared: map[string]bool{}, consts: map[string]ast.Expr{}, joined: map[string]bool{}, passed: map[string]bool{}, fates: map[ast.Expr]fate{},
	}
	r.scope = s
	declare := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok && id != nil {
			delete(s.consts, id.Name)
			s.declared[id.Name] = true
		}
	}
	mark := func(name string, how fateKind) {
		if name != "" && how != kept {
			if s.passed[name] = true; how == joined {
				s.joined[name] = true
			}
		}
	}
	given := map[string][]string{} // by the name a value is given to, those it had before
	lits, deepest := []bool{}, 1   // functions inside functions
	if e, ok := n.(ast.Expr); ok {
		s.fates[e] = fate{names: []string{"." + name}}
	} else {
		deepest = 0
	}
	depth := 0
	ast.Inspect(n, func(n ast.Node) bool {
		if n == nil {
			if lits[len(lits)-1] {
				depth--
			}
			lits = lits[:len(lits)-1]
			return true
		}
		_, lit := n.(*ast.FuncLit)
		if lits = append(lits, lit); lit {
			depth++
		}
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == gotoken.DEFINE {
				for _, e := range n.Lhs {
					declare(e)
				}
			}
		case *ast.RangeStmt:
			if n.Tok == gotoken.DEFINE {
				declare(n.Key)
				declare(n.Value)
			}
		case *ast.Field:
			for _, name := range n.Names {
				declare(name)
			}
		case *ast.GenDecl:
			for _, spec := range n.Specs {
				v, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range v.Names {
					again := s.declared[name.Name]
					if declare(name); n.Tok == gotoken.CONST && !again && i < len(v.Values) {
						s.consts[name.Name] = v.Values[i]
					}
				}
			}
		}
		if ret, ok := n.(*ast.ReturnStmt); ok {
			f := fate{names: []string{"." + name}}
			if depth > deepest {
				f = fate{how: passed}
			}
			for _, e := range ret.Results {
				s.fates[e] = f
			}
		} else {
			r.hand(n, s.fates)
		}
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		f := s.fates[e]
		if f.nothing() {
			return true
		}
		from := ""
		switch e := e.(type) {
		case *ast.Ident:
			from = e.Name
		case *ast.SelectorExpr:
			if id, ok := e.X.(*ast.Ident); ok {
				if r.packages[id.Name] != "" && !s.declared[id.Name] {
					return true
				}
				if s.declared[id.Name] { // c.sql, of a c that is one of a list
					mark(id.Name, f.how)
				}
			}
			from = "." + e.Sel.Name
		}
		if from == "" || from == "nil" || from == "true" || from == "false" {
			return true
		}
		mark(from, f.how)
		for _, to := range f.names {
			given[to] = append(given[to], from)
		}
		return true
	})
	// What is given on has the fate of what it was given to. That of a name
	// from outside is not known here.
	for to, froms := range given {
		if !s.declared[to] {
			for _, from := range froms {
				if from != to {
					mark(from, passed)
				}
			}
		}
	}
	for _, names := range []map[string]bool{s.passed, s.joined} {
		todo := make([]string, 0, len(names))
		for name := range names {
			todo = append(todo, name)
		}
		for len(todo) > 0 {
			to := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, from := range given[to] {
				if !names[from] {
					names[from] = true
					todo = append(todo, from)
				}
			}
		}
	}
	for name := range s.passed {
		if !s.declared[name] {
			outside := strings.TrimPrefix(name, ".")
			r.passed[outside] = true
			if s.joined[name] {
				r.joined[outside] = true
			}
		}
	}
	return s
}

// The methods that run a query, or make it ready to be run. What type they are
// of is not known: a method of the project's own that is called so is taken for
// one of these, but for those in goFile.Continues. A function of an imported package is
// one only in the packages that are known to run queries.
var runs = map[string]bool{
	"Query": true, "QueryContext": true, "QueryRow": true, "QueryRowContext": true, "Exec": true, "ExecContext": true,
	"Prepare": true, "PrepareContext": true, "Queryx": true, "QueryxContext": true, "QueryRowx": true, "QueryRowxContext": true,
	"NamedExec": true, "NamedExecContext": true, "NamedQuery": true, "NamedQueryContext": true, "PrepareNamed": true, "PrepareNamedContext": true,
	"Preparex": true, "PreparexContext": true, "MustExec": true, "MustExecContext": true, "Get": true, "GetContext": true,
	"Select": true, "SelectContext": true, "Queue": true, "Raw": true,
}

// What can follow such a call and adds nothing to the query.
var reads = map[string]bool{
	"Scan": true, "ScanContext": true, "StructScan": true, "MapScan": true, "SliceScan": true, "ScanStruct": true, "Err": true, "Error": true,
	"Close": true, "Rows": true, "Row": true, "Find": true, "First": true, "Last": true, "Take": true, "Exec": true, "Query": true, "QueryRow": true,
	"RowsAffected": true, "LastInsertId": true, "All": true, "One": true, "Next": true, "ExecContext": true, "QueryContext": true, "QueryRowContext": true,
}

// Functions of strings and bytes that look at a text and give no text back.
var looks = map[string]bool{
	"Contains": true, "ContainsAny": true, "ContainsRune": true, "HasPrefix": true, "HasSuffix": true, "EqualFold": true, "Equal": true,
	"Index": true, "IndexByte": true, "IndexAny": true, "LastIndex": true, "Count": true, "Compare": true,
}

// goesTo is givenName for a fate.
func goesTo(e ast.Expr) string {
	name := givenName(e)
	for {
		switch t := e.(type) {
		case *ast.ParenExpr:
			e = t.X
			continue
		case *ast.IndexExpr:
			e = t.X
			continue
		case *ast.SelectorExpr:
			return "." + name
		}
		return name
	}
}

// hand writes down the fate of what stands directly in a node. The node's own
// is written already.
func (r *goReader) hand(n ast.Node, fates map[ast.Expr]fate) {
	give := func(e ast.Expr, f fate) {
		if e != nil && !f.nothing() {
			fates[e] = f
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		for i, e := range n.Rhs {
			switch {
			case n.Tok == gotoken.ADD_ASSIGN:
				give(e, fate{how: joined})
				give(n.Lhs[0], fate{how: joined})
			case len(n.Lhs) == len(n.Rhs):
				give(e, fate{}.also(goesTo(n.Lhs[i])))
			}
		}
	case *ast.ValueSpec:
		for i, e := range n.Values {
			if i < len(n.Names) {
				give(e, fate{}.also(n.Names[i].Name))
			}
		}
	case *ast.RangeStmt:
		if n.Value != nil {
			give(n.X, fate{}.also(goesTo(n.Value)))
		}
	case *ast.SendStmt:
		give(n.Value, fate{how: passed})
	case *ast.ParenExpr:
		give(n.X, fates[n])
	case *ast.IndexExpr:
		give(n.X, fates[n])
	case *ast.SliceExpr:
		give(n.X, fate{how: passed})
	case *ast.TypeAssertExpr:
		give(n.X, fate{how: passed})
	case *ast.UnaryExpr:
		if n.Op == gotoken.AND {
			if _, ok := n.X.(*ast.CompositeLit); ok {
				give(n.X, fates[n])
			} else {
				give(n.X, fate{how: passed})
			}
		}
	case *ast.CompositeLit:
		for _, e := range n.Elts {
			give(e, fates[n])
		}
	case *ast.KeyValueExpr:
		give(n.Value, fates[n].also("."+givenName(n.Key)))
	case *ast.BinaryExpr:
		if n.Op == gotoken.ADD && !isLabel(n.X) {
			give(n.X, fate{how: joined})
			give(n.Y, fate{how: joined})
		}
	case *ast.SelectorExpr:
		if _, ok := n.X.(*ast.CallExpr); ok && !reads[n.Sel.Name] {
			give(n.X, fate{more: true})
		}
	case *ast.CallExpr:
		r.handOver(n, fates[n], give)
	}
}

// handOver is hand for the arguments of a call. f is the fate of what it gives
// back.
func (r *goReader) handOver(n *ast.CallExpr, f fate, give func(ast.Expr, fate)) {
	pkg, name := r.calls(n)
	all := func(f fate) {
		for _, a := range n.Args {
			give(a, f)
		}
	}
	_, bytes := n.Fun.(*ast.ArrayType)
	_, method := ast.Unparen(n.Fun).(*ast.SelectorExpr)
	ofText := pkg == "strings" || pkg == "bytes"
	switch {
	case bytes, pkg == "" && !method && name == "string", ofText && (strings.HasPrefix(name, "Trim") || strings.HasPrefix(name, "To") || name == "Clone"),
		method && name == "Rebind":
		all(f)
	case pkg == "" && !method && name == "append" && len(n.Args) > 0:
		if conv, ok := ast.Unparen(n.Args[0]).(*ast.CallExpr); n.Ellipsis.IsValid() || ok && len(conv.Args) == 1 {
			all(fate{how: joined})
			return
		}
		all(f)
		for _, a := range n.Args[1:] {
			give(a, f.also(goesTo(n.Args[0])))
		}
	case method && runs[name] && !r.own[name] && (pkg == "" || strings.Contains(pkg, "sqlx") || strings.Contains(pkg, "scany")):
		if f.more {
			all(fate{how: passed})
		}
	case r.builds(n):
		// strings.ReplaceAll(q, "word", x) has a word for people nowhere.
		if pkg != "fmt" || !slices.ContainsFunc(n.Args[:min(2, len(n.Args))], isLabel) {
			all(fate{how: joined})
		}
	case r.tells(n), ofText && looks[name], pkg == "" && !method && (name == "len" || name == "cap" || name == "make" || name == "new" || name == "delete"):
	default:
		all(fate{how: passed})
		if _, ok := n.Fun.(*ast.FuncLit); !ok {
			give(n.Fun, f) // list() + x: what the function gives is meant
		}
	}
}

// isLabel reports whether what is put after this text is only shown to a
// person: "query: " + q. A piece of SQL is none: "EXISTS (" + q. In doubt it is
// not one, and the text is then said to be known in part.
func isLabel(e ast.Expr) bool {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != gotoken.STRING {
		return false
	}
	text, err := strconv.Unquote(lit.Value)
	text = strings.TrimSpace(text)
	if err != nil || text == "" || !isLetter(rune(text[0])) || beginsSQL(text) || strings.ContainsAny(text, "(=<>,") {
		return false
	}
	return !slices.ContainsFunc(strings.Fields(strings.ToUpper(text)), func(w string) bool { return queryWords[w] || betweenWords[w] })
}

// givenName is the name a value is reached by: q, s.q, q(), s.q() and q[0].
func givenName(e ast.Expr) string {
	e = ast.Unparen(e)
	if call, ok := e.(*ast.CallExpr); ok {
		e = ast.Unparen(call.Fun)
	}
	for {
		at, ok := e.(*ast.IndexExpr)
		if !ok {
			break
		}
		e = ast.Unparen(at.X)
	}
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

// calls is the function a call names: its package, "" when it is not one of an
// imported package, and its name.
func (r *goReader) calls(c *ast.CallExpr) (pkg, name string) {
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		return "", f.Name
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok && !r.scope.declared[id.Name] {
			pkg = r.packages[id.Name]
		}
		return pkg, f.Sel.Name
	}
	return "", ""
}

// builds reports whether a call makes a larger text of its arguments.
func (r *goReader) builds(c *ast.CallExpr) bool {
	pkg, name := r.calls(c)
	switch pkg {
	case "fmt":
		return strings.HasPrefix(name, "Sprint") || strings.HasPrefix(name, "Fprint") || strings.HasPrefix(name, "Append")
	case "strings", "bytes":
		return name == "Join" || strings.HasPrefix(name, "Replace") || name == "NewReplacer" || name == "Repeat"
	}
	switch name {
	case "WriteString", "Write", "Replace", "ReplaceAll", "ReplaceAllString":
		return true
	case "Parse":
		return pkg != "" && strings.Contains(pkg, "template") || pkg == "" && len(c.Args) == 1
	}
	return false
}

// tells reports whether a call takes words for people.
func (r *goReader) tells(c *ast.CallExpr) bool {
	pkg, name := r.calls(c)
	switch pkg {
	case "errors", "log", "log/slog":
		return true
	case "fmt":
		return name == "Errorf" || strings.HasPrefix(name, "Print")
	}
	switch strings.TrimSuffix(name, "f") {
	case "Error", "Fatal", "Panic", "panic", "Log", "Skip", "Warn", "Warning", "Info", "Debug", "Trace", "Print", "Println":
		return true
	}
	return false
}

func (r *goReader) sprintf(e ast.Expr) (*ast.CallExpr, bool) {
	c, ok := e.(*ast.CallExpr)
	if !ok || len(c.Args) == 0 {
		return nil, false
	}
	pkg, name := r.calls(c)
	return c, pkg == "fmt" && name == "Sprintf"
}

// node takes in one node; the ones above it, itself last, are in stack.
func (r *goReader) node(n ast.Node, name string, stack []ast.Node) {
	switch n := n.(type) {
	case *ast.Field:
		if n.Tag != nil {
			r.marks[n.Tag] = seen
		}
	case *ast.AssignStmt:
		if n.Tok == gotoken.ADD_ASSIGN {
			r.marks[n.Rhs[0]] = built
		} else if len(n.Lhs) == len(n.Rhs) {
			for i, e := range n.Rhs {
				r.names[e] = givenName(n.Lhs[i])
			}
		}
	case *ast.ValueSpec:
		for i, e := range n.Values {
			if i < len(n.Names) {
				r.names[e] = n.Names[i].Name
			}
		}
	case *ast.ReturnStmt:
		for _, e := range n.Results {
			r.names[e] = name
		}
	case *ast.KeyValueExpr:
		if r.names[n.Value] = givenName(n.Key); r.names[n.Value] == "" {
			r.inherit(n.Value, n) // of a map: the name of the map
		}
	case *ast.CompositeLit:
		for _, e := range n.Elts {
			r.inherit(e, n)
		}
		r.list(n)
	case *ast.CallExpr:
		r.call(n)
		r.expr(n, stack)
	case *ast.BasicLit:
		r.expr(n, stack)
	case *ast.BinaryExpr:
		if n.Op == gotoken.ADD {
			r.expr(n, stack)
		}
	case *ast.ParenExpr:
		if r.inherit(n.X, n); r.marks[n] != seen {
			r.expr(n, stack)
		}
	}
}

// inherit hands on what is known of an expression to one inside it.
func (r *goReader) inherit(to, from ast.Expr) {
	if name, ok := r.names[from]; ok && r.names[to] == "" {
		r.names[to] = name
	}
	if m := r.marks[from]; m != 0 && m != seen && r.marks[to] == 0 {
		r.marks[to] = m
	}
}

func (r *goReader) call(n *ast.CallExpr) {
	args := n.Args
	switch _, format := r.sprintf(n); {
	case format:
		// The text of the format is read with the call, see expr.
		if !isLabel(args[0]) {
			for _, a := range args[1:] {
				r.marks[a] = built
			}
		}
	case r.tells(n):
		for _, a := range args {
			r.marks[a] = prose
		}
	case r.builds(n):
		for _, a := range args {
			r.marks[a] = built
		}
	case len(args) > 1 && givenName(n.Fun) == "append":
		for _, a := range args[1:] {
			if r.names[a] = givenName(args[0]); r.marks[n] != 0 {
				r.inherit(a, n)
			}
		}
	case len(args) == 1:
		// []byte("…"), strings.TrimSpace("…"). What is told of any other call is
		// what it gives back, and not its text: log.Fatal(db.Exec("…")).
		pkg, name := r.calls(n)
		_, bytes := n.Fun.(*ast.ArrayType)
		if r.marks[n] != prose || bytes || pkg == "strings" || pkg == "bytes" || pkg == "" && name == "string" {
			r.inherit(args[0], n)
		}
	}
}

// expr reads a text, if the expression is one.
func (r *goReader) expr(e ast.Expr, stack []ast.Node) {
	m := r.marks[e]
	if m == seen {
		return
	}
	operands, joints := chain(e)
	for _, j := range joints {
		r.marks[j] = seen
	}
	known := false // there is a text in it
	for _, o := range operands {
		switch o := o.(type) {
		case *ast.BasicLit:
			r.marks[o] = seen
			known = known || o.Kind == gotoken.STRING
		case *ast.Ident:
			_, is := r.constant(o)
			known = known || is && len(operands) > 1
		case *ast.CallExpr:
			if call, ok := r.sprintf(o); ok {
				r.marks[o] = seen
				format, inner := chain(call.Args[0])
				for _, j := range inner {
					r.marks[j] = seen
				}
				for _, f := range format {
					if lit, ok := f.(*ast.BasicLit); ok {
						r.marks[lit] = seen
						known = known || lit.Kind == gotoken.STRING
					}
				}
				// Its other operands and arguments are visited after it.
			}
		}
	}
	if !known || m == prose {
		return
	}
	first, headless := r.beginsSQL(operands)
	if first < 0 {
		return
	}
	t, holes := r.make(operands[first:])
	t.Func, t.Whole = r.fn, m != built && len(holes) == 0 && !headless
	if name := r.names[e]; !r.scope.declared[name] {
		t.Name = name
	} else if r.scope.joined[name] {
		t.Whole = false
	}
	if len(operands) == 1 && len(holes) == 0 {
		// A format or a template that is filled in where it is used.
		if stretches := gaps(t.SQL); len(stretches) > 0 {
			t.punch(stretches)
			t.Whole = false
		}
	}
	t.Whole = t.Whole && !hasHole(t.SQL)
	toks, _ := lex(t.SQL)
	if !likeSQL(toks, t.Whole) {
		return
	}
	t.asks = asks(toks)
	f := r.scope.fates[e]
	lost := f.how == joined || t.asks && f.how == passed
	for _, name := range f.names {
		if r.scope.declared[name] {
			lost = lost || r.scope.joined[name] || t.asks && r.scope.passed[name]
		} else {
			t.names = append(t.names, strings.TrimPrefix(name, "."))
		}
	}
	t.Whole = t.Whole && !lost
	r.out.Texts = append(r.out.Texts, t)
	r.versionIn(t, toks, holes, stack)
}

// constant is the text of a name, if it is a constant whose value is known.
func (r *goReader) constant(id *ast.Ident) (string, bool) {
	if !r.scope.declared[id.Name] {
		v, ok := r.consts[id.Name]
		return v, ok
	}
	lit, ok := r.scope.consts[id.Name].(*ast.BasicLit)
	if !ok || lit.Kind != gotoken.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil && len(v) <= maxConst
}

// beginsSQL looks at the first text of a chain alone: most strings of a
// program are something else, and are not read further. first is the operand
// that begins the statement, -1 for none; headless is true when one that is not
// known stands before it, as a hint or a comment does.
func (r *goReader) beginsSQL(operands []ast.Expr) (first int, headless bool) {
	for i, o := range operands {
		format := false
		if call, ok := r.sprintf(o); ok {
			parts, _ := chain(call.Args[0])
			o, format = parts[0], true
		}
		text, known := "", false
		switch o := o.(type) {
		case *ast.BasicLit:
			v, err := strconv.Unquote(o.Value)
			if o.Kind != gotoken.STRING || err != nil {
				return -1, false
			}
			text, known = v, true
		case *ast.Ident:
			text, known = r.constant(o)
		}
		switch {
		case !known:
			headless = true
			continue
		case blank(text):
			continue
		}
		if format {
			if verb := verbInText.FindString(strings.TrimSpace(text)); verb != "" {
				text = strings.TrimSpace(text)[len(verb):] // "%s SELECT …"
			}
		}
		if !beginsSQL(text) {
			return -1, false
		}
		if headless {
			return i, true
		}
		return 0, false
	}
	return -1, false
}

// make puts the text of a chain together.
func (r *goReader) make(operands []ast.Expr) (goText, []textHole) {
	m := &textMaker{}
	put := func(o ast.Expr, args *formatArgs) {
		from, to := r.file.Offset(o.Pos()), r.file.Offset(o.End())
		switch o := o.(type) {
		case *ast.BasicLit:
			if o.Kind == gotoken.STRING {
				sql, at, part := literal(r.src, from)
				m.add(sql, at, part, args)
				return
			}
		case *ast.Ident:
			if v, ok := r.constant(o); ok && r.used+len(v) <= maxConstUse {
				r.used += len(v)
				m.constant(v, from, to, args)
				return
			}
		}
		m.hole(from, to, o)
	}
	for _, o := range operands {
		if call, ok := r.sprintf(o); ok {
			args := &formatArgs{exprs: call.Args[1:]}
			format, _ := chain(call.Args[0])
			for _, f := range format {
				put(f, args)
			}
			continue
		}
		put(o, nil)
	}
	return m.text(r.lines), m.holes
}

func (r *goReader) placeOf(from, to gotoken.Pos) Place {
	p := Place{File: r.path, Start: r.file.Offset(from), End: r.file.Offset(to)}
	p.Line = lineAt(r.lines, p.Start)
	return p
}

// list reads a composite literal as fields to be added to tables. One element
// that is not of the kind, or not known, leaves nothing of it: half a list
// would look like all of it.
func (r *goReader) list(n *ast.CompositeLit) {
	if _, ok := n.Type.(*ast.MapType); ok || len(n.Elts) == 0 {
		return
	}
	rows := make([]columnRow, 0, min(len(n.Elts), 64))
	for _, e := range n.Elts {
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == gotoken.AND {
			e = u.X
		}
		c, ok := e.(*ast.CompositeLit)
		if !ok || len(c.Elts) < 3 {
			return
		}
		var row columnRow
		for i, into := range []*string{&row.Table, &row.Column, &row.Def} {
			lit, ok := c.Elts[i].(*ast.BasicLit)
			if !ok || lit.Kind != gotoken.STRING {
				return
			}
			sql, at, part := literal(r.src, r.file.Offset(lit.Pos()))
			*into = string(sql)
			from := part.stop
			if len(at) > 0 {
				from = at[0]
			}
			row.At[i] = Place{File: r.path, Line: lineAt(r.lines, from), Start: from, End: part.stop}
		}
		if !plainTable(row.Table) || !plainTable(row.Column) || strings.Contains(row.Column, ".") || !definesColumn(row.Def) {
			return
		}
		schema, table := cutSchema(row.Table)
		if row.Table, row.Column = shortName(table), shortName(row.Column); schema != "" {
			row.Table = shortName(schema) + "." + row.Table
		}
		rows = append(rows, row)
	}
	r.out.Lists = append(r.out.Lists, columnList{Rows: rows, End: r.placeOf(n.Rbrace, n.Rbrace), Func: r.fn})
}

func plainTable(s string) bool {
	for i, r := range s {
		if !isLetter(r) && r != '$' && (i == 0 || !isDigit(r) && r != '.') {
			return false
		}
	}
	return s != "" && !hasHole(s)
}

// versionReader is what a function does with the version of the database.
type versionReader struct {
	reads []Place         // the texts that ask for it
	names map[string]bool // the variables it came to
}

// versionIn looks for PRAGMA user_version in a text that is just read.
func (r *goReader) versionIn(t goText, toks []token, holes []textHole, stack []ast.Node) {
	toks = code(SQLite, toks)
	for i := range toks {
		c := &cursor{toks: toks, i: i}
		if !c.take("PRAGMA") {
			continue
		}
		if c.at(1, ".") {
			c.i += 2
		}
		if !c.take("user_version") {
			continue
		}
		if !c.sign("=") && !c.sign("(") {
			r.number.reads = append(r.number.reads, t.place(r.path, toks[i].start, c.toks[c.i-1].end))
			r.versionGoesTo(stack)
			continue
		}
		v := c.next()
		at := t.place(r.path, v.start, v.end)
		value, err := strconv.Atoi(v.text)
		if err == nil {
			r.addVersion(versionNumber{Value: value, At: at})
			continue
		}
		n, found := slices.BinarySearchFunc(holes, v.start, func(h textHole, at int) int { return h.at - at })
		if v.text == hole && found && holes[n].expr != nil {
			r.addVersion(r.versionOf(holes[n].expr))
		} else {
			r.addVersion(versionNumber{Value: -1, At: at})
		}
	}
}

func (r *goReader) addVersion(v versionNumber) {
	if v.Value == 0 {
		return
	}
	key := v
	key.Compared = false
	i, known := r.versions[key]
	if !known {
		i = len(r.out.Versions)
		r.versions[key] = i
		r.out.Versions = append(r.out.Versions, key)
	}
	if v.Compared {
		r.out.Versions[i].Compared = true
	}
}

// versionOf is the number an expression stands for.
func (r *goReader) versionOf(e ast.Expr) versionNumber {
	for range 4 { // strconv.Itoa(int(schemaVersion))
		if call, ok := ast.Unparen(e).(*ast.CallExpr); ok && len(call.Args) > 0 {
			switch _, name := r.calls(call); name {
			case "Itoa", "FormatInt", "Sprint", "int", "int32", "int64", "uint", "uint32", "uint64":
				e = call.Args[0]
				continue
			}
		}
		break
	}
	e = ast.Unparen(e)
	unknown := versionNumber{Value: -1, At: r.placeOf(e.Pos(), e.End())}
	id, named := e.(*ast.Ident)
	if named {
		switch {
		case r.scope.declared[id.Name]:
			if e = r.scope.consts[id.Name]; e == nil {
				return unknown
			}
		case r.numbers[id.Name] != nil && r.consts[id.Name] != "":
			e = r.numbers[id.Name]
		default:
			if n, err := strconv.Atoi(r.consts[id.Name]); err == nil {
				unknown.Value, unknown.Const = n, id.Name
			}
			return unknown
		}
	}
	n, ok := intLiteral(e)
	if !ok {
		return unknown
	}
	e = ast.Unparen(e)
	return versionNumber{Value: n, At: r.placeOf(e.Pos(), e.End())}
}

// versionGoesTo finds what a version just read is put into, from the calls
// around the text: QueryRow("PRAGMA user_version").Scan(&v).
func (r *goReader) versionGoesTo(stack []ast.Node) {
	const near = 12
	for i := len(stack) - 1; i >= 0 && i > len(stack)-near; i-- {
		switch n := stack[i].(type) {
		case *ast.CallExpr:
			if r.scanned(n) {
				return
			}
		case *ast.AssignStmt:
			r.number.names[givenName(n.Lhs[0])] = true
			return
		case ast.Stmt:
			return
		}
	}
}

// scanned takes in the variables a call is to fill.
func (r *goReader) scanned(c *ast.CallExpr) bool {
	found := false
	for _, a := range c.Args {
		if u, ok := a.(*ast.UnaryExpr); ok && u.Op == gotoken.AND {
			if name := givenName(u.X); name != "" {
				r.number.names[name] = true
				found = true
			}
		}
	}
	return found
}

// comparisons finds the numbers a version is compared with. A version that is
// read and not seen to be compared is compared somewhere else: that number is
// not known.
func (r *goReader) comparisons(n ast.Node) {
	names, found := r.number.names, false
	delete(names, "")
	is := func(e ast.Expr) bool { return names[givenName(e)] }
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			// row := db.QueryRow("PRAGMA user_version"); row.Scan(&v)
			if f, ok := n.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Scan" && is(f.X) {
				r.scanned(n)
			}
		case *ast.BinaryExpr:
			switch n.Op {
			case gotoken.EQL, gotoken.NEQ, gotoken.LSS, gotoken.LEQ, gotoken.GTR, gotoken.GEQ:
				x, y := is(n.X), is(n.Y)
				if x != y {
					number, newer := n.Y, gotoken.GTR
					if y {
						number, newer = n.X, gotoken.LSS
					}
					v := r.versionOf(number)
					v.Compared = n.Op != newer // that one is from a program to come
					r.addVersion(v)
				}
				found = found || x != y
			}
		case *ast.SwitchStmt:
			if n.Tag == nil || !is(n.Tag) {
				break
			}
			for _, s := range n.Body.List {
				if c, ok := s.(*ast.CaseClause); ok {
					for _, e := range c.List {
						v := r.versionOf(e)
						v.Compared = true
						r.addVersion(v)
						found = true
					}
				}
			}
		}
		return true
	})
	if !found {
		for _, at := range r.number.reads {
			r.addVersion(versionNumber{Value: -1, At: at})
		}
	}
}
