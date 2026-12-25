package dbschema

import (
	"cmp"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"slices"
	"strconv"
	"strings"
)

// A schema that stands in strings of Go is edited where it stands. That changes
// no database there is already, so an edit needs a way for those: a list of
// fields the program adds where they are not there, or a version by which it
// makes the table again. An index is the one thing they may keep.

// inGo is what the editor knows of a package.
type inGo struct {
	pkg    *goPackage
	reader *queryReader
	stmts  []goStatement
	made   map[int]int // how many fields CREATE TABLE gives a table, by its number
	// What is to be written, see goChanges. version is one more in every place the
	// number stands in.
	lists   map[int]*columnList // of the tables that get new fields; nil for one that is made again
	defs    map[int][]string    // of the new fields all but the name, in order
	spots   map[int]map[string][]spot
	cuts    map[string][]splice
	left    map[*goText]int // how many statements are left of a text
	version map[string][]splice
	number  int                // the one it has
	raised  bool               // it is to have the next one
	again   map[int]bool       // the tables that have to be made again
	rebuilt []string           // those that are, when it has the next one
	rows    map[Place][]string // the new elements of a list, by its end
	program *program
}

// goStatement is a statement of the texts that make the schema.
type goStatement struct {
	file  *packageFile
	text  *goText
	sees  textUse
	toks  []token
	after token // the ";", when there is one
	verb  string
	index bool
	table string // its name, or that of the index
	on    string // the table of an index
	keeps bool   // IF NOT EXISTS
	rest  int    // where what follows the name begins
}

// spot is the name of a field in a file; quotes says that one in double quotes
// can stand there.
type spot struct {
	file   string
	tok    token
	at     Place
	quotes bool
}

func (s *goStatement) place(start, end int) Place { return s.text.place(s.file.path, start, end) }

func (s *goStatement) whole() Place { return s.place(s.toks[0].start, s.toks[len(s.toks)-1].end) }

// editable reports whether the statement can be changed in its file: it stands
// in one literal and has no escape in it.
func (s *goStatement) editable() bool {
	from := s.toks[0].start
	return s.text.plain() && s.text.partOf(from).literal && s.toks[len(s.toks)-1].end <= s.text.partOf(from).to
}

func noWay(at *Place) *Refusal { return refuse(RefuseNoUpgradePath, at) }

// openGo looks at the statements of the package that is the database.
func (e *editor) openGo() *Refusal {
	g := &inGo{
		made: map[int]int{}, lists: map[int]*columnList{}, defs: map[int][]string{}, spots: map[int]map[string][]spot{},
		cuts: map[string][]splice{}, left: map[*goText]int{}, rows: map[Place][]string{}, again: map[int]bool{},
	}
	for _, pkg := range e.p.packages {
		if slices.ContainsFunc(pkg.files, func(f packageFile) bool { return f.path == e.db.Sources[0].File }) {
			g.pkg = pkg
		}
	}
	if g.pkg == nil {
		return refuse(RefuseNotVerified, nil)
	}
	e.goes, e.facts = g, newFacts()
	for i := range g.pkg.files {
		f := &g.pkg.files[i]
		for n := range f.texts {
			if !f.sees[n].changes {
				continue
			}
			if e.p.stopped() {
				return nil
			}
			t := &f.texts[n]
			toks, _ := lexFor(e.dialect, t.SQL)
			for k, stmt := range split(toks) {
				if k%1000 == 0 && e.p.stopped() {
					return nil
				}
				s := goStatement{file: f, text: t, sees: f.sees[n], toks: code(e.dialect, stmt)}
				if len(s.toks) == 0 {
					continue
				}
				e.goes.left[t]++
				last := s.toks[len(s.toks)-1].end
				at, _ := slices.BinarySearchFunc(toks, last, func(t token, at int) int { return cmp.Compare(t.start, at) })
				for ; at < len(toks) && toks[at].kind == comment; at++ {
				}
				if at < len(toks) && toks[at].ends() {
					s.after = toks[at]
				}
				if s.name(e.dialect); s.sees.use() {
					e.facts.look(e.dialect, s.toks, s.place)
					e.facts.lookAtTypes(e.dialect, s.toks, false)
				}
				g.stmts = append(g.stmts, s)
			}
		}
	}
	e.facts.settings = nil // the statements stay where they are, and mean what they did
	return nil
}

// name reads what a statement about a table is about.
func (s *goStatement) name(dialect string) {
	c := &cursor{toks: s.toks}
	verb, index, ok := tableStatement(c)
	if !ok {
		return
	}
	named := func() string {
		name := nameOf(dialect, c.next())
		for c.sign(".") {
			name = nameOf(dialect, c.next())
		}
		return lastName(name)
	}
	s.verb, s.index = verb, index
	c.take("CONCURRENTLY")
	s.keeps = c.take("IF", "NOT", "EXISTS")
	_ = c.take("IF", "EXISTS") || c.take("ONLY")
	if index && c.see("ON") {
		return
	}
	s.table = named()
	if index && verb == "CREATE" {
		for !c.done() && !c.take("ON") {
			c.next()
		}
		c.take("ONLY")
		s.on = named()
	}
	s.rest = c.i
}

// creates gives the statements that make a table.
func (e *editor) creates(n int) (out []*goStatement) {
	for i := range e.goes.stmts {
		if s := &e.goes.stmts[i]; s.sees.use() && s.verb == "CREATE" && !s.index && s.table == lastName(e.tables[n].Name) {
			out = append(out, s)
		}
	}
	return out
}

// fieldItems gives the parts of CREATE TABLE between its brackets, and how many
// of them are fields before the first that is a rule.
func (e *editor) fieldItems(s *goStatement) (items [][]token, fields int, tail []token, ok bool) {
	c := &cursor{toks: s.toks, i: s.rest}
	list, ok := c.group()
	if !ok || slices.ContainsFunc(s.toks, holed) {
		return nil, 0, nil, false
	}
	items = splitCommas(list)
	for fields < len(items) && len(items[fields]) > 0 && !e.s.atRule(&cursor{toks: items[fields]}) {
		fields++
	}
	return items, fields, c.rest(), fields > 0
}

// strictIn reports whether a table of SQLite takes only a few types.
func (e *editor) strictIn(n int) bool {
	return slices.ContainsFunc(e.creates(n), func(s *goStatement) bool {
		_, _, tail, _ := e.fieldItems(s)
		return slices.ContainsFunc(tail, func(t token) bool { return t.is("STRICT") })
	})
}

// addInGo looks for a way to add a field to the databases that are there, and
// gives its number among the fields.
func (e *editor) addInGo(n int, name, def string) (int, *Refusal) {
	g := e.goes
	t := &e.tables[n]
	creates := e.creates(n)
	if len(creates) == 0 {
		return 0, noWay(&t.At)
	}
	for _, s := range creates {
		at := s.whole()
		_, fields, _, ok := e.fieldItems(s)
		if !ok || !s.editable() || g.made[n] == 0 && fields > len(t.Columns) || !s.text.raw && strings.ContainsAny(name+def, "\"\\") {
			return 0, noWay(&at)
		}
		g.made[n] = max(g.made[n], fields)
	}
	if g.lists[n] == nil {
		list, refused := e.listOf(n)
		if refused != nil {
			return 0, refused
		}
		if g.lists[n] = list; list == nil {
			if refused := e.madeAgain(n, creates); refused != nil {
				return 0, refused
			}
		}
	}
	if refused := e.way(); refused != nil {
		return 0, refused
	}
	g.defs[n] = append(g.defs[n], def)
	return g.made[n] + len(g.defs[n]) - 1, nil
}

// listOf is the list the program gives a table its new fields out of, nil when
// there is none.
func (e *editor) listOf(n int) (list *columnList, refused *Refusal) {
	for i := range e.goes.pkg.files {
		f := &e.goes.pkg.files[i]
		for k := range f.lists {
			l := &f.lists[k]
			if _, used := e.goes.pkg.schema.listed[l.End]; !used || e.rowOf(l, n) < 0 {
				continue
			}
			if list != nil && list.End != l.End {
				return nil, noWay(&l.End) // which of them an old database goes through is not known
			}
			list = l
		}
	}
	if list == nil {
		return nil, nil
	}
	src, code := e.contentOf(list.End.File)
	if code != "" {
		return nil, refuse(code, &list.End)
	}
	if lit := literalAt(list.End, src); lit == nil || slices.ContainsFunc(lit.Elts, func(x ast.Expr) bool {
		row := rowLiteral(x)
		return row == nil || len(row.Elts) != 3
	}) {
		return nil, noWay(&list.End)
	}
	return list, nil
}

func (e *editor) rowOf(l *columnList, n int) int {
	return slices.IndexFunc(l.Rows, func(r columnRow) bool { return lastName(r.Table) == lastName(e.tables[n].Name) })
}

// literalAt is the composite literal that ends at a place. The places of the
// tree are one more than the offsets, as the file is alone in its set.
func literalAt(end Place, src string) (found *ast.CompositeLit) {
	f, err := parser.ParseFile(gotoken.NewFileSet(), end.File, src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok && int(lit.Rbrace)-1 == end.Start {
			found = lit
		}
		return found == nil
	})
	return found
}

func rowLiteral(x ast.Expr) *ast.CompositeLit {
	if u, ok := x.(*ast.UnaryExpr); ok {
		x = u.X
	}
	lit, _ := x.(*ast.CompositeLit)
	return lit
}

// madeAgain asks for the table to be made anew by a new version of the program;
// see way.
func (e *editor) madeAgain(n int, creates []*goStatement) *Refusal {
	for _, s := range creates {
		if at := s.whole(); s.keeps || !s.editable() {
			return noWay(&at)
		}
	}
	e.goes.again[n] = true
	return nil
}

// packageFiles is the files of the package of the database, but for its tests
// and what a program writes.
func (e *editor) packageFiles() (files []string) {
	pkg := e.goes.pkg
	name := e.p.now.gos[pkg.files[0].path].name
	for _, file := range e.p.gos[pkg.folder] {
		if of := e.p.now.gos[file]; of != nil && !of.skipped && of.name == name {
			files = append(files, file)
		}
	}
	return files
}

// nextNumber finds the version of the database in the package, and every place
// it stands in.
func (e *editor) nextNumber() *Refusal {
	g := e.goes
	if g.version != nil {
		return nil
	}
	var numbers []versionNumber
	files := e.packageFiles()
	for _, file := range files {
		of := e.p.now.gos[file]
		read := &of.alone
		if of.joinedKey != "" {
			read = &of.joined
		}
		numbers = append(numbers, read.Versions...)
	}
	for i, v := range numbers {
		if v.Value < 0 || v.Value != numbers[0].Value {
			return noWay(&numbers[i].At)
		}
	}
	if len(numbers) == 0 {
		return noWay(nil)
	}
	was := strconv.Itoa(numbers[0].Value)
	places := map[string][]splice{}
	constants := map[string]Place{}
	for _, v := range numbers {
		at := v.At
		if v.Const != "" {
			if _, known := constants[v.Const]; !known {
				constants[v.Const] = e.constant(files, v.Const)
			}
			if at = constants[v.Const]; at.File == "" {
				return noWay(&v.At)
			}
		}
		src, code := e.contentOf(at.File)
		if code != "" {
			return refuse(code, &at)
		}
		if at.End > len(src) || src[at.Start:at.End] != was {
			return noWay(&at)
		}
		places[at.File] = append(places[at.File], splice{start: at.Start, end: at.End, was: was, text: strconv.Itoa(numbers[0].Value + 1)})
	}
	g.version, g.number = places, numbers[0].Value
	return nil
}

// constant finds where the number of a constant of the package stands.
func (e *editor) constant(files []string, name string) (at Place) {
	for _, file := range files {
		src, code := e.contentOf(file)
		if code != "" || !strings.Contains(src, name) {
			continue
		}
		f, err := parser.ParseFile(gotoken.NewFileSet(), file, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		eachConst(f, func(own string, value ast.Expr) {
			if own != name || value == nil {
				return
			}
			if _, ok := intLiteral(value); ok {
				value = ast.Unparen(value)
				at = Place{File: file, Line: lineAt(linesOf(src), int(value.Pos())-1), Start: int(value.Pos()) - 1, End: int(value.End()) - 1}
			}
		})
	}
	return at
}

// renameInGo looks for every place a field has its name in, in the texts that
// make the schema; old is the name the files have.
func (e *editor) renameInGo(n int, old string) *Refusal {
	g := e.goes
	creates := e.creates(n)
	if len(creates) == 0 {
		return noWay(&e.tables[n].At)
	}
	if refused := e.madeAgain(n, creates); refused != nil {
		return refused
	}
	if refused := e.way(); refused != nil {
		return refused
	}
	if g.reader == nil {
		g.reader = newQueryReader(e.p.schemas[e.n].Tables, e.dialect)
	}
	table, folded := lastName(e.tables[n].Name), foldAs(e.dialect, old)
	is := func(t token) bool { return isName(t) && foldAs(e.dialect, nameOf(e.dialect, t)) == folded }
	var spots []spot
	for i := range g.stmts {
		if i%1000 == 0 && e.p.stopped() {
			return nil
		}
		s := &g.stmts[i]
		if s.sees.back && !s.sees.use() || !slices.ContainsFunc(s.toks, is) {
			continue
		}
		var found []token
		var other *token
		switch {
		case s.verb == "CREATE" && !s.index && s.table == table:
			found, other = e.inTable(s, table, is)
		case s.verb == "CREATE" && s.index && s.on == table:
			found = e.inExpression(s.toks[s.rest:], table, is)
		case s.verb == "CREATE", s.toks[0].is("CREATE"): // of another table; or a view or a trigger, which are told
		default:
			other = e.namesField(s, n, is)
		}
		if other != nil {
			at := s.place(other.start, other.end)
			return refuse(RefuseInUse, &at)
		}
		for _, t := range found {
			at := s.place(t.start, t.end)
			if !s.editable() {
				return noWay(&at)
			}
			spots = append(spots, spot{s.file.path, t, at, s.text.raw})
		}
	}
	for i := range g.pkg.files {
		f := &g.pkg.files[i]
		for k := range f.lists {
			if _, used := g.pkg.schema.listed[f.lists[k].End]; !used {
				continue
			}
			for _, r := range f.lists[k].Rows {
				if lastName(r.Table) != table {
					continue
				}
				if def := e.lexed(r.Def); slices.ContainsFunc(def[min(1, len(def)):], is) {
					return refuse(RefuseInUse, &r.At[2])
				}
				if t := (token{kind: word, text: r.Column}); is(t) {
					spots = append(spots, spot{f.path, t, r.At[1], false})
				}
			}
		}
	}
	if g.spots[n] == nil {
		g.spots[n] = map[string][]spot{}
	}
	g.spots[n][folded] = spots
	return nil
}

// namesField gives the place where a statement that is no part of a table, and
// runs with those that make it, uses a field: what it does then is not known.
func (e *editor) namesField(s *goStatement, n int, is func(token) bool) *token {
	if !slices.ContainsFunc(s.toks, func(t token) bool {
		return isName(t) && lastName(nameOf(e.dialect, t)) == lastName(e.tables[n].Name)
	}) {
		return nil
	}
	others := map[int]bool{}
	if s.verb == "" {
		from, to := s.toks[0].start, s.toks[len(s.toks)-1].end
		for _, u := range e.goes.reader.reads(s.text.SQL[from:to]).uses {
			others[from+u.At.Start] = u.Table != "" && u.Column != "" && !e.same(u.Table, e.tables[n].Name)
		}
	}
	for i := range s.toks {
		if t := &s.toks[i]; is(*t) && !others[t.start] {
			return t
		}
	}
	return nil
}

// inTable gives the places where CREATE TABLE names one of its fields. other is
// one that may be the field, or anything else.
func (e *editor) inTable(s *goStatement, table string, is func(token) bool) (found []token, other *token) {
	items, _, tail, ok := e.fieldItems(s)
	if !ok {
		return nil, &s.toks[0]
	}
	for i := range tail {
		if is(tail[i]) {
			return nil, &tail[i]
		}
	}
	for _, item := range items {
		c := &cursor{toks: item}
		rule := e.s.atRule(&cursor{toks: item})
		if !rule && !c.done() {
			if t := c.next(); is(t) {
				found = append(found, t)
			}
			for !c.done() && !atColumnWord(c) { // its type
				if c.at(0, "(") {
					c.group()
				} else {
					c.next()
				}
			}
		}
		for !c.done() {
			switch {
			case c.take("CONSTRAINT"), c.take("COLLATE"):
				c.next()
			case c.take("REFERENCES"):
				c.next()
				for c.sign(".") {
					c.next()
				}
				c.group()
			case c.take("DEFAULT"):
				if c.at(0, "(") {
					c.group()
				} else {
					c.next()
				}
			case c.at(0, "("):
				in, _ := c.group()
				found = append(found, e.inExpression(in, table, is)...)
			case rule && (c.see("KEY") || c.see("INDEX") || c.see("UNIQUE")):
				for c.next(); isName(c.peek()) && !c.see("KEY") && !c.see("USING"); { // its name
					c.next()
				}
			default:
				if t := &item[c.i]; is(*t) {
					return nil, t
				}
				c.next()
			}
		}
	}
	return found, nil
}

// inExpression gives the places where a list of fields or an expression names
// one: not a function, a type or a collation of that name.
func (e *editor) inExpression(toks []token, table string, is func(token) bool) (found []token) {
	for i, t := range toks {
		if !is(t) || t.kind == word && i+1 < len(toks) && toks[i+1].text == "(" || i+1 < len(toks) && toks[i+1].text == "." {
			continue
		}
		if i > 0 {
			before := toks[i-1]
			if before.is("AS") || before.is("COLLATE") || before.text == "::" || before.text == ":" ||
				before.text == "." && (i < 2 || !isName(toks[i-2]) || lastName(nameOf(e.dialect, toks[i-2])) != table) {
				continue
			}
		}
		found = append(found, t)
	}
	return found
}

// dropInGo takes every statement out that makes the index.
func (e *editor) dropInGo(t *Table, x *Index) *Refusal {
	g := e.goes
	found := false
	for i := range g.stmts {
		s := &g.stmts[i]
		if !s.index || s.verb != "CREATE" || !s.sees.use() || s.table != lastName(x.Name) || s.on != lastName(t.Name) {
			continue
		}
		at := s.whole()
		// Whether another server takes a text of nothing is not known.
		if g.left[s.text]--; !s.editable() || g.left[s.text] == 0 && e.dialect != SQLite {
			return noWay(&at)
		}
		src, code := e.contentOf(s.file.path)
		if code != "" {
			return refuse(code, &at)
		}
		part := s.text.partOf(s.toks[0].start)
		if s.after.text != "" && s.after.end <= part.to {
			at.End = s.place(s.after.start, s.after.end).End
		}
		from, to := cutOf(src, s.text.at[part.from], part.stop, at.Start, at.End)
		g.cuts[s.file.path] = append(g.cuts[s.file.path], splice{start: from, end: to, was: src[from:to]})
		found = true
	}
	if !found {
		return noWay(&x.At) // CREATE TABLE makes it
	}
	return nil
}

// cutOf is the stretch to take out for a statement at start:end of a literal
// that goes from first to last: the lines it has for itself, and else only the
// space beside it.
func cutOf(src string, first, last, start, end int) (from, to int) {
	blank := func(i int) bool { return src[i] == ' ' || src[i] == '\t' }
	from, to = start, end
	for from > first && blank(from-1) {
		from--
	}
	for to < last && blank(to) {
		to++
	}
	begins := from == first || src[from-1] == '\n'
	if to < last && src[to] == '\r' {
		to++
	}
	ends := to == last || src[to] == '\n'
	switch {
	case begins && ends && to < last:
		return from, to + 1
	case begins && ends:
		if from > first { // the end of the line before it
			from--
		}
		if from > first && src[from-1] == '\r' {
			from--
		}
		return from, to
	case begins:
		return start, to
	}
	return from, end
}

// goChanges writes down all the edits, at the places the files have them in.
func (e *editor) goChanges() *Refusal {
	g := e.goes
	for n, names := range e.renamings() {
		for old, name := range names {
			for _, s := range g.spots[n][old] {
				text, ok := written(s.tok, name, s.quotes)
				if !ok {
					return noWay(&s.at)
				}
				e.put(s.file, splice{start: s.at.Start, end: s.at.End, was: s.tok.text, text: text})
			}
		}
	}
	for n := range e.tables {
		defs := g.defs[n]
		if len(defs) == 0 {
			continue
		}
		names := make([]string, 0, len(defs))
		for i, old := range e.was[n] {
			if old == "" {
				names = append(names, e.tables[n].Columns[i].Name)
			}
		}
		for _, s := range e.creates(n) {
			src, code := e.contentOf(s.file.path)
			if code != "" {
				return refuse(code, &e.tables[n].At)
			}
			e.put(s.file.path, e.newFields(s, src, names, defs)...)
		}
		list := g.lists[n]
		if list == nil {
			continue
		}
		src, code := e.contentOf(list.End.File)
		if code != "" {
			return refuse(code, &list.End)
		}
		g.rows[list.End] = append(g.rows[list.End], e.newRows(list, src, n, names, defs)...)
	}
	for end, rows := range g.rows {
		src, code := e.contentOf(end.File)
		if code != "" {
			return refuse(code, &end)
		}
		e.put(end.File, rowsAt(literalAt(end, src), src, rows))
	}
	if g.raised {
		for file, list := range g.version {
			e.put(file, list...)
		}
		for _, name := range g.rebuilt {
			e.notes[NoteTableIsRebuilt] = true
			for _, t := range e.tables {
				if lastName(t.Name) == name {
					name = t.Name
				}
			}
			e.rebuilt = append(e.rebuilt, name)
		}
	}
	for file, list := range g.cuts {
		e.put(file, list...)
		e.notes[NoteOldDatabasesKeepIndex] = true
	}
	return nil
}

// newFields puts the fields after the last one of CREATE TABLE: on lines of
// their own when that one has its own, and what is said of it stays beside it.
func (e *editor) newFields(s *goStatement, src string, names, defs []string) []splice {
	items, fields, _, _ := e.fieldItems(s)
	item := items[fields-1]
	first, last := item[0], item[len(item)-1]
	i := slices.IndexFunc(s.toks, func(t token) bool { return t.start >= last.end })
	next := s.toks[i] // "," or ")"
	begin, end := s.place(first.start, first.end).Start, s.place(last.start, last.end).End
	comma := next.text == ","
	behind := end
	if comma {
		behind = s.place(next.start, next.end).End
		i++
	}
	// The line ends after nothing but comments, and none of them goes on.
	line := -1
	if at := strings.IndexByte(src[behind:], '\n'); at >= 0 && i < len(s.toks) && s.place(s.toks[i].start, s.toks[i].end).Start > behind+at {
		line = behind + at
		all, _ := lexFor(e.dialect, s.text.SQL)
		for _, t := range all {
			if t.kind == comment && t.start >= last.end && s.text.at[t.start] < line && s.place(t.start, t.end).End > line {
				line = -1
				break
			}
		}
	}
	from := begin
	for from > 0 && (src[from-1] == ' ' || src[from-1] == '\t') {
		from--
	}
	own := src[from-1] == '\n' && line >= 0
	width := 0
	if len(item) > 1 && item[1].start > first.end+1 {
		width = item[1].start - first.start
	}
	eol := "\n"
	if own && src[line-1] == '\r' {
		line, eol = line-1, "\r\n"
	}
	var b strings.Builder
	for k, name := range names {
		text, _ := written(token{kind: word}, name, true)
		if own {
			b.WriteString(eol + src[from:begin] + text + strings.Repeat(" ", max(1, width-len(text))) + defs[k])
			if comma || k < len(names)-1 {
				b.WriteString(",")
			}
			continue
		}
		if comma {
			b.WriteString(" " + text + " " + defs[k] + ",")
		} else {
			b.WriteString(", " + text + " " + defs[k])
		}
	}
	switch {
	case !own:
		return []splice{{start: behind, end: behind, text: b.String()}}
	case comma:
		return []splice{{start: line, end: line, text: b.String()}}
	case line == end:
		return []splice{{start: end, end: end, text: "," + b.String()}}
	}
	return []splice{{start: end, end: end, text: ","}, {start: line, end: line, text: b.String()}}
}

// newRows is the fields as elements of the list, written as the first one of
// their table.
func (e *editor) newRows(list *columnList, src string, n int, names, defs []string) (out []string) {
	i := e.rowOf(list, n)
	at := list.Rows[i].At[0]
	before := ""
	if x := literalAt(list.End, src).Elts[i]; rowLiteral(x) != nil {
		before = src[int(x.Pos())-1 : int(rowLiteral(x).Lbrace)-1]
	}
	for k, name := range names {
		out = append(out, before+"{"+src[at.Start-1:at.End+1]+", "+quoteGo(unquote(name))+", "+quoteGo(defs[k])+"}")
	}
	return out
}

// quoteGo is a text without a backslash as a literal of Go.
func quoteGo(s string) string {
	if strings.Contains(s, `"`) {
		return "`" + s + "`"
	}
	return `"` + s + `"`
}

// rowsAt puts elements at the end of a literal.
func rowsAt(lit *ast.CompositeLit, src string, rows []string) splice {
	last := lit.Elts[len(lit.Elts)-1]
	end, brace := int(last.End())-1, int(lit.Rbrace)-1
	line := strings.LastIndexByte(src[end:brace], '\n')
	if line < 0 {
		return splice{start: end, end: end, text: ", " + strings.Join(rows, ", ")}
	}
	line += end + 1
	begin := int(last.Pos()) - 1
	from := begin
	for from > 0 && (src[from-1] == ' ' || src[from-1] == '\t') {
		from--
	}
	indent, eol := src[from:begin], "\n"
	if src[from-1] != '\n' { // it stands behind another one
		indent = src[line:brace] + "\t"
	}
	if src[line-2] == '\r' {
		eol = "\r\n"
	}
	text := ""
	for _, r := range rows {
		text += indent + r + "," + eol
	}
	return splice{start: line, end: line, text: text}
}
