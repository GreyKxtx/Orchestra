package dbschema

import (
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// hole stands in the SQL of a Go string for a part that is not known. It is a
// letter to lex, so a name with a part missing ("user_" + kind) stays one word
// that has the mark in it, and no table is taken for user_.
const hole = "\ue000"

func hasHole(s string) bool { return strings.Contains(s, hole) }

// goText is a string of a Go file with the way back to its bytes.
type goText struct {
	SQL   string // with hole where a part is not known
	Whole bool   // every part of it is known, and nothing is seen to be put to it later
	Func  string // the function around it, "Type.Method" for a method, "" for none
	// Name is what gives the text to the rest of the package: a constant, a
	// variable, a field, a function that returns it. See goFile.Joined.
	Name  string
	Line  int
	raw   bool
	at    []int    // offset in the file of every byte of SQL, and one past the last
	names []string // where else it is given to: a map, a list
	asks  bool     // more can be put to it and it stays a statement, see asks
	// at alone does not tell the end of a literal from an escape, nor a byte of
	// the file from one of a constant: those all stand where the constant is named.
	parts []textPart
	lines []int // where every line of the file begins
}

// textPart is a stretch of SQL that comes from one place.
type textPart struct {
	from, to int // in SQL
	stop     int // in the file: the closing quote, or the end of what is not a literal
	literal  bool
	raw      bool
}

// goFile is what a Go file has to say about a database.
type goFile struct {
	Package         string
	Imports, Embeds []string
	Texts           []goText
	Lists           []columnList
	Versions        []versionNumber
	// Joined names what this file puts together with other text and does not
	// declare in a function: a text of that Name in another file of the package
	// is only a part of a query, although its own file cannot know.
	Joined []string
	// Passed names, in the same way, what this file gives to something that is
	// not followed: a pointer, a function that is not known. A query of that
	// name may be continued there, so it is not Whole either; a statement that
	// makes or changes a table is. Those of Joined are among them.
	Passed []string
	// Continues names the methods declared here that are called as the ones that
	// run a query, see runs, and put their text together with more: a call of
	// that name anywhere in the package may be one of theirs, so the text given
	// to it is only a part. This goes by the name alone: a method Get that joins
	// a path makes every Get of the package doubtful. Who reads a package gives those of all its files to
	// readGoOf.
	Continues []string
}

// columnList is a composite literal whose elements begin with {"table",
// "column", "definition"}. End is where another element can be put.
type columnList struct {
	Rows []columnRow
	End  Place
	Func string // the function around it, "" for none
}

// columnRow is one element of it. The places are inside the quotes.
type columnRow struct {
	Table, Column, Def string
	At                 [3]Place
}

// versionNumber is compared with, or written to, PRAGMA user_version. Value is
// -1 when there is one that cannot be read; the 0 of a database that was never
// given a version is left out.
type versionNumber struct {
	Value int
	At    Place
	// Const names the constant when another file declares it. At is then where
	// the constant is used, not where the number stands.
	Const string
	// Compared says that a database with a lower number, or with another one, is
	// told apart by it.
	Compared bool
}

// Constants are put into texts as often as they are named, and into each other:
// b = a + a, c = b + b and so on doubles. These bound what may come of it.
const (
	maxConst      = 64 << 10 // of one constant
	maxConstBytes = 4 << 20  // of all the constants of a package
	maxConstUse   = 1 << 20  // put into the texts of one file
	maxConstDepth = 16       // constants made of constants
)

// goConsts is the constants of one package that are texts, and those that are
// whole numbers, as decimals. One with two values, by build tags, is left out,
// and so is a file that does not parse.
func goConsts(files map[string][]byte) map[string]string {
	fset := gotoken.NewFileSet()
	var parsed []*ast.File
	for path, src := range files {
		if f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution); err == nil {
			parsed = append(parsed, f)
		}
	}
	return constsOf(parsed)
}

func constsOf(files []*ast.File) map[string]string {
	type constant struct {
		exprs []ast.Expr
		value string
		state int // 0 not known yet, 1 known, 2 never
	}
	all := map[string]*constant{}
	for _, f := range files {
		eachConst(f, func(name string, value ast.Expr) {
			c := all[name]
			if c == nil {
				c = &constant{}
				all[name] = c
			}
			if c.exprs = append(c.exprs, value); value == nil {
				c.state = 2
			}
		})
	}
	// In one order, so that the bound cuts the same ones every time.
	names := make([]string, 0, len(all))
	for name := range all {
		names = append(names, name)
	}
	slices.Sort(names)

	total := 0
	out := map[string]string{}
	eval := func(e ast.Expr) (string, int) {
		if n, ok := intLiteral(e); ok {
			return strconv.Itoa(n), 1
		}
		var b strings.Builder
		operands, _ := chain(e)
		for _, o := range operands {
			part := ""
			switch o := o.(type) {
			case *ast.BasicLit:
				v, err := strconv.Unquote(o.Value)
				if o.Kind != gotoken.STRING || err != nil {
					return "", 2
				}
				part = v
			case *ast.Ident:
				c := all[o.Name]
				if c == nil {
					return "", 2
				}
				if c.state != 1 {
					return "", c.state
				}
				part = c.value
			default:
				return "", 2
			}
			if b.Len()+len(part) > maxConst {
				return "", 2
			}
			b.WriteString(part)
		}
		return b.String(), 1
	}
	for range maxConstDepth {
		again := false
		for _, name := range names {
			c := all[name]
			if c.state != 0 {
				continue
			}
			value, state := "", 0
			for i, e := range c.exprs {
				v, s := eval(e)
				if s != 1 || i > 0 && v != value {
					if state = s; s == 1 {
						state = 2
					}
					break
				}
				value, state = v, 1
			}
			if state == 1 {
				if total += len(value); total > maxConstBytes {
					return out
				}
				out[name] = value
			}
			c.value, c.state = value, state
			again = again || state != 0
		}
		if !again {
			break
		}
	}
	return out
}

// eachConst goes over the constants of a file; one whose value is not written
// beside it comes with nil.
func eachConst(f *ast.File, visit func(name string, value ast.Expr)) {
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != gotoken.CONST {
			continue
		}
		for _, spec := range g.Specs {
			v, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range v.Names {
				if i < len(v.Values) {
					visit(name.Name, v.Values[i])
				} else {
					visit(name.Name, nil)
				}
			}
		}
	}
}

func intLiteral(e ast.Expr) (int, bool) {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != gotoken.INT {
		return 0, false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 32)
	return int(n), err == nil
}

// chain is what is joined by "+", from left to right, and the nodes that join
// it. A single operand is a chain too. The tree may be a hundred thousand
// deep, so it goes down by a list of its own.
func chain(e ast.Expr) (operands, joints []ast.Expr) {
	todo := []ast.Expr{e}
	for len(todo) > 0 {
		e := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		switch e := e.(type) {
		case *ast.ParenExpr:
			joints = append(joints, e)
			todo = append(todo, e.X)
			continue
		case *ast.BinaryExpr:
			if e.Op == gotoken.ADD {
				joints = append(joints, e)
				todo = append(todo, e.Y, e.X)
				continue
			}
		}
		operands = append(operands, e)
	}
	return operands, joints
}

// readGo reads a Go file. consts is the constants of its package, see
// goConsts; nil takes those of the file itself.
func readGo(path string, src []byte, consts map[string]string) (goFile, error) {
	return readGoOf(path, src, consts, nil)
}

// readGoOf is readGo for a package that has methods of its own that put more
// to a query, see goFile.Continues.
func readGoOf(path string, src []byte, consts map[string]string, own map[string]bool) (goFile, error) {
	fset := gotoken.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return goFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	if consts == nil {
		consts = constsOf([]*ast.File{f})
	}
	r := &goReader{
		path: path, src: src, file: fset.File(f.FileStart), consts: consts,
		out:      goFile{Package: f.Name.Name},
		packages: map[string]string{}, numbers: map[string]*ast.BasicLit{}, joined: map[string]bool{}, passed: map[string]bool{},
		versions: map[versionNumber]int{}, own: own, continued: map[string]bool{},
	}
	r.lines = r.file.Lines()
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		r.out.Imports = append(r.out.Imports, p)
		name := p[strings.LastIndexByte(p, '/')+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		r.packages[name] = p
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if rest, ok := strings.CutPrefix(c.Text, "//go:embed"); ok {
				r.out.Embeds = append(r.out.Embeds, embedPatterns(rest)...)
			}
		}
	}
	eachConst(f, func(name string, value ast.Expr) {
		if value == nil {
			return
		}
		if lit, ok := ast.Unparen(value).(*ast.BasicLit); ok && lit.Kind == gotoken.INT {
			r.numbers[name] = lit
		}
	})
	for _, d := range f.Decls {
		r.declaration(d)
	}
	for name := range r.continued {
		r.out.Continues = append(r.out.Continues, name)
	}
	slices.Sort(r.out.Continues)
	if slices.ContainsFunc(r.out.Continues, func(name string) bool { return !own[name] }) {
		// Only now it is known what the calls above were.
		maps.Copy(r.continued, own)
		return readGoOf(path, src, consts, r.continued)
	}
	for i := range r.out.Texts {
		t := &r.out.Texts[i]
		for _, name := range append(t.names, t.Name) {
			if r.joined[name] || t.asks && r.passed[name] {
				t.Whole = false
			}
		}
	}
	for name := range r.joined {
		r.out.Joined = append(r.out.Joined, name)
	}
	slices.Sort(r.out.Joined)
	for name := range r.passed {
		r.out.Passed = append(r.out.Passed, name)
	}
	slices.Sort(r.out.Passed)
	return r.out, nil
}

// embedPatterns parts what stands after //go:embed, where a pattern may be quoted.
func embedPatterns(s string) []string {
	var out []string
	if s == "" || s[0] != ' ' && s[0] != '\t' {
		return nil
	}
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		q, err := strconv.QuotedPrefix(s)
		if err != nil {
			pattern, rest, _ := strings.Cut(strings.ReplaceAll(s, "\t", " "), " ")
			out, s = append(out, pattern), rest
			continue
		}
		if pattern, err := strconv.Unquote(q); err == nil {
			out = append(out, pattern)
		}
		s = s[len(q):]
	}
	return out
}

// textHole is where in SQL a part is not known, and what the code puts there;
// nil when that is not known either.
type textHole struct {
	at   int
	expr ast.Expr
}

// textMaker puts a goText together.
type textMaker struct {
	sql   []byte
	at    []int
	parts []textPart
	holes []textHole
}

func (m *textMaker) hole(offset, stop int, expr ast.Expr) {
	from := len(m.sql)
	m.holes = append(m.holes, textHole{from, expr})
	m.sql = append(m.sql, hole...)
	for range len(hole) {
		m.at = append(m.at, offset)
	}
	m.parts = append(m.parts, textPart{from: from, to: len(m.sql), stop: stop})
}

// constant puts in a text that stands in another place.
func (m *textMaker) constant(value string, offset, stop int, args *formatArgs) {
	at := make([]int, len(value))
	for i := range at {
		at[i] = offset
	}
	m.add([]byte(value), at, textPart{stop: stop}, args)
}

// add puts in the bytes of one part; with args they are a format.
func (m *textMaker) add(sql []byte, at []int, part textPart, args *formatArgs) {
	flush := func(to int, stop int) {
		if to > 0 {
			p := part
			p.from = len(m.sql)
			m.sql, m.at = append(m.sql, sql[:to]...), append(m.at, at[:to]...)
			p.to, p.stop = len(m.sql), stop
			m.parts = append(m.parts, p)
		}
	}
	for i := 0; args != nil && i < len(sql); {
		if sql[i] != '%' {
			i++
			continue
		}
		n, takes := verb(sql[i:])
		if takes == 0 { // %%, of which one is meant
			flush(i, at[i])
			from := len(m.sql)
			m.sql, m.at = append(m.sql, '%'), append(m.at, at[i])
			m.parts = append(m.parts, textPart{from: from, to: from + 1, stop: at[i+n-1] + 1, literal: part.literal})
		} else {
			flush(i, at[i])
			stop := part.stop
			if i+n < len(sql) {
				stop = at[i+n]
			}
			m.hole(at[i], stop, args.next(takes))
		}
		sql, at, i = sql[i+n:], at[i+n:], 0
	}
	flush(len(sql), part.stop)
}

// formatArgs is what a format is given.
type formatArgs struct {
	exprs []ast.Expr
	lost  bool // which one comes next is not known
}

func (a *formatArgs) next(takes int) ast.Expr {
	if takes != 1 || a.lost {
		a.lost = true
		return nil
	}
	if len(a.exprs) == 0 {
		return nil
	}
	e := a.exprs[0]
	a.exprs = a.exprs[1:]
	return e
}

// verb is the length of the verb of fmt that s begins with, and how many
// arguments it takes; more than one when it says itself which.
func verb(s []byte) (n, takes int) {
	takes = 1
	for n = 1; n < len(s) && strings.IndexByte("+-# 0123456789.*[]", s[n]) >= 0; n++ {
		if s[n] == '*' || s[n] == '[' {
			takes = 2
		}
	}
	if n >= len(s) {
		return len(s), 2
	}
	if s[n] == '%' {
		return n + 1, 0
	}
	_, size := utf8.DecodeRune(s[n:])
	return n + size, takes
}

// literal gives the bytes of a string of the file, each with its offset. It
// reads the file and not the value the parser made: that one has lost its "\r".
func literal(src []byte, offset int) (sql []byte, at []int, part textPart) {
	i := offset + 1
	if src[offset] == '`' {
		for ; i < len(src) && src[i] != '`'; i++ {
			if src[i] != '\r' {
				sql, at = append(sql, src[i]), append(at, i)
			}
		}
		return sql, at, textPart{stop: i, literal: true, raw: true}
	}
	for i < len(src) && src[i] != '"' {
		if src[i] != '\\' {
			sql, at = append(sql, src[i]), append(at, i)
			i++
			continue
		}
		s := string(src[i:min(i+10, len(src))]) // the longest escape is \U0010ffff
		r, multibyte, rest, err := strconv.UnquoteChar(s, '"')
		if err != nil {
			break // the parser has let it through, so this is not reached
		}
		from := len(sql)
		if multibyte {
			sql = utf8.AppendRune(sql, r)
		} else {
			sql = append(sql, byte(r))
		}
		for range len(sql) - from {
			at = append(at, i)
		}
		i += len(s) - len(rest)
	}
	return sql, at, textPart{stop: i, literal: true}
}

func (m *textMaker) text(lines []int) goText {
	t := goText{SQL: string(m.sql), at: m.at, parts: m.parts, lines: lines, raw: true}
	stop := 0
	for _, p := range m.parts {
		stop = p.stop
		t.raw = t.raw && p.raw
	}
	t.at = append(t.at, stop)
	if len(t.parts) > 0 {
		t.Line = lineAt(lines, t.at[0])
	}
	return t
}

// punch puts holes where stretches of SQL are not what they say; the
// stretches come in order.
func (t *goText) punch(stretches [][2]int) {
	m := &textMaker{}
	next := 0 // the part that is copied now
	keep := func(from, to int) {
		for ; next < len(t.parts) && from < to; next++ {
			p := t.parts[next]
			end := min(p.to, to)
			if end > from {
				if end < p.to {
					p.stop = t.fileEnd(end - 1)
				}
				p.from = len(m.sql)
				m.sql, m.at = append(m.sql, t.SQL[from:end]...), append(m.at, t.at[from:end]...)
				p.to = len(m.sql)
				m.parts = append(m.parts, p)
				from = end
			}
			if t.parts[next].to > to {
				return
			}
		}
	}
	done := 0
	for _, s := range stretches {
		keep(done, s[0])
		m.hole(t.at[s[0]], t.fileEnd(s[1]-1), nil)
		done = s[1]
	}
	keep(done, len(t.SQL))
	t.SQL, t.at, t.parts = string(m.sql), append(m.at, t.at[len(t.at)-1]), m.parts
}

// lineAt is the line an offset is in. Comments that give the file other line
// numbers do not count.
func lineAt(lines []int, offset int) int {
	i, found := slices.BinarySearch(lines, offset)
	if found {
		return i + 1
	}
	return i
}

// partOf is the part the byte i of SQL belongs to.
func (t goText) partOf(i int) textPart {
	n, _ := slices.BinarySearchFunc(t.parts, i, func(p textPart, i int) int {
		switch {
		case p.to <= i:
			return -1
		case p.from > i:
			return 1
		}
		return 0
	})
	if n >= len(t.parts) {
		return textPart{}
	}
	return t.parts[n]
}

// fileEnd is where in the file ends what the byte i of SQL was made of.
func (t goText) fileEnd(i int) int {
	p := t.partOf(i)
	if !p.literal {
		return p.stop
	}
	if p.raw {
		return t.at[i] + 1
	}
	for j := i + 1; j < p.to; j++ {
		if t.at[j] != t.at[i] {
			return t.at[j]
		}
	}
	return p.stop
}

// place is where a stretch of SQL stands in the file. What comes from a
// constant stands where the constant is named.
func (t goText) place(file string, start, end int) Place {
	last := len(t.at) - 1
	start = min(max(start, 0), last)
	end = min(max(end, start), last)
	from := t.at[start]
	p := Place{File: file, Start: from, End: from}
	if end > start {
		p.End = max(from, t.fileEnd(end-1))
	} else if start > 0 && t.partOf(start-1).literal && !t.partOf(start).literal {
		// Between a literal and what is put after it: still inside the quotes.
		p.Start = t.fileEnd(start - 1)
		p.End = p.Start
	}
	p.Line = lineAt(t.lines, p.Start)
	return p
}

// editable reports whether the stretch can be written over in the file as it
// is: it lies in one literal, with no escape inside and no end of a line
// written in two bytes.
func (t goText) editable(start, end int) bool {
	if start < 0 || end < start || end >= len(t.at) {
		return false
	}
	if start == end {
		return start < len(t.SQL) && t.partOf(start).literal || start > 0 && t.partOf(start-1).literal
	}
	p := t.partOf(start)
	if !p.literal || end > p.to {
		return false
	}
	for i := start; i < end; i++ {
		if t.fileEnd(i) != t.at[i]+1 || i > start && t.at[i] != t.at[i-1]+1 {
			return false
		}
	}
	return true
}
