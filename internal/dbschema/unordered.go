package dbschema

import (
	"maps"
	"slices"
	"strings"
)

// ddlText is a text of SQL that makes or changes tables, one of several that
// are run in an order nobody can tell: strings of Go, files of a folder.
type ddlText struct {
	toks   []token
	closed bool
	ends   bool // it is a file: a transaction it leaves open is not known to be kept
	// doubt says that it may be the way back, by its name: whether it is ever
	// run is not known, and what it is about is not whole.
	doubt bool
	at    func(start, end int) Place
	// lists is the lists of fields a statement of this text may take the names
	// from that it does not have.
	lists []columnList
}

// unordered is the schema several texts make together. The statements of one
// text run one after another; what a text makes, all the others may add to.
// Nothing is dropped or renamed but by the text that made it: in another one it
// may be the way back, or stand before the table is made again.
type unordered struct {
	*schemaState
	// others is the tables the texts change and none of them makes. They have
	// only what is added to them.
	others *schemaState
	later  []laterStatement
	listed map[Place]bool // the lists that are taken in
	left   elsewhere
	any    *Place // the first statement about a table whose name is not known
}

// laterStatement is one about a table that another text makes.
type laterStatement struct {
	ifThere bool // it does nothing when there is no such table
	guess   bool // see ddlText.doubt
	session session
	toks    []token
	at      func(start, end int) Place
	target  sqlName
	doubt   bool // a part of it is not known
}

// fields is the folded names of the fields of a table.
func (s *schemaState) fields(t *Table) map[string]bool {
	names := make(map[string]bool, len(t.Columns))
	for i := range s.steps(len(t.Columns)) {
		names[s.fold(t.Columns[i].Name)] = true
	}
	return names
}

// mayBeAny keeps where the first statement stands that may change any table.
func (u *unordered) mayBeAny(s *schemaState, at Place) {
	if s.anyTable && u.any == nil {
		u.any = &at
	}
}

func (l *laterStatement) place() Place {
	if len(l.toks) == 0 {
		return l.at(l.target.start, l.target.end)
	}
	return placeOf(l.toks, l.at)
}

func readUnordered(dialect string, texts []ddlText) *unordered {
	u := &unordered{schemaState: newSchemaState(dialect), others: newSchemaState(dialect), listed: map[Place]bool{}}
	for _, text := range texts {
		u.text(text)
	}
	u.forgetNames()
	u.loose, u.others.loose = true, true
	u.asides = nil
	// What a block changes may be made elsewhere, as any other table.
	u.keeps, u.made = true, map[string]bool{}
	made := map[string]map[string]bool{}
	for i := range u.tables {
		key := u.fold(u.tables[i].Name)
		made[key], u.made[key] = u.fields(&u.tables[i]), true
	}
	for _, l := range u.later {
		u.change(l)
	}
	u.session = session{}
	for _, text := range texts {
		for _, list := range text.lists {
			if u.listed[list.End] {
				u.listed[list.End] = false
				u.addList(list)
			}
		}
	}
	u.loosely = map[string]map[string]bool{}
	for i := range u.tables {
		key, all := u.fold(u.tables[i].Name), u.fields(&u.tables[i])
		maps.DeleteFunc(all, func(name string, _ bool) bool { return made[key][name] })
		u.loosely[key] = all
	}
	u.left = u.schemaState.left()
	u.left.any = u.any
	if u.why == WhyDynamicDDL && u.whyAt == nil {
		u.whyAt = u.any
	}
	for _, t := range u.others.tables {
		u.left.changed = append(u.left.changed, changed{Table: t})
	}
	u.left.gone = append(u.left.gone, u.others.become...)
	return u
}

// text runs one text in a schema of its own, and puts what it made beside the rest.
func (u *unordered) text(text ddlText) {
	own := newSchemaState(u.dialect)
	own.work = u.work
	if !text.closed {
		own.partial(WhyUnclosed)
	}
	for _, stmt := range split(text.toks) {
		if own.tired() {
			break
		}
		u.statement(own, stmt, text)
		if own.anyTable && u.any == nil {
			u.mayBeAny(own, placeOf(stmt, text.at))
		}
	}
	if text.ends {
		own.endFile()
	} // whoever runs a string may end its transaction with another one
	u.work = own.work
	if !own.whole {
		u.partial(own.why)
	}
	if u.home == "" {
		u.home = own.home
	}
	for _, g := range own.dropped {
		g.doubt = text.doubt
		u.dropped = append(u.dropped, g)
	}
	u.hand = append(u.hand, own.hand...)
	u.aside = append(u.aside, slices.DeleteFunc(own.aside, func(a aside) bool { return a.kind != "temp" })...)
	for i := range own.tables {
		if text.doubt {
			own.tables[i].partialAt(WhyUnplaced, &own.tables[i].At)
		}
		u.adopt(own, own.tables[i])
	}
}

// adopt takes in a table another schema has made.
func (u *unordered) adopt(own *schemaState, t Table) {
	key := own.fold(t.Name)
	old := u.table(t.Name)
	if old == nil {
		u.addTable(t)
		u.rules[key] = own.rules[key]
		return
	}
	if !u.sameTable(old, &t) {
		old.partial(WhyDefinedTwice)
	}
	if !t.Whole {
		if old.Whole {
			old.WhyAt = t.WhyAt
		}
		old.partial(t.Why)
	}
	for _, x := range t.Indexes {
		if !x.Implicit {
			u.addIndex(old, x)
		}
	}
}

func (u *unordered) statement(own *schemaState, stmt []token, text ddlText) {
	toks := code(u.dialect, stmt)
	if len(toks) == 0 {
		return
	}
	run := func(toks []token) {
		own.apply(toks, text.at)
	}
	whole := text.at(toks[0].start, toks[len(toks)-1].end)
	dynamic := func(table string) {
		u.hand = append(u.hand, Hand{Table: table, Reason: HandDynamicDDL, At: whole})
	}
	c := &cursor{toks: toks}
	verb, index, ok := tableStatement(c)
	switch {
	case !ok && slices.ContainsFunc(toks, holed):
		return // whatever it is, it makes no table that could be told
	case !ok && !c.toks[0].in(changes) && !c.toks[0].is("DO"), c.toks[0].is("DROP") && len(toks) > 1 && (toks[1].is("SCHEMA") || toks[1].is("DATABASE")):
		run(stmt)
		return
	case !ok: // a view, a trigger: it is about tables that may be made elsewhere
		u.later = append(u.later, laterStatement{session: own.session, toks: stmt, at: text.at})
		return
	}
	if index && verb != "CREATE" { // it is known by its own name alone
		if slices.ContainsFunc(toks, holed) {
			dynamic("")
		} else {
			run(stmt)
		}
		return
	}
	for index && !c.done() && !c.take("ON") {
		c.next()
	}
	_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
	c.take("ONLY")
	own.at = text.at
	begins := c.i
	target, ok := own.name(c)

	doubt := slices.ContainsFunc(toks, holed)
	if doubt {
		if verb == "DROP" {
			dynamic("")
			return
		}
		if !ok || slices.ContainsFunc(toks[begins:c.i], holed) {
			u.nameless(c, verb, text, dynamic)
			return
		}
		var described bool
		if toks, described = u.withoutHoles(toks, c.i, verb, index, target, text); described && len(toks) == 0 {
			return
		}
		doubt = !described
		if doubt {
			dynamic(target.text)
		}
		stmt = toks
	}
	mine := verb == "CREATE" && !index || !ok || own.table(target.text) != nil || own.isAside(target.text)
	if verb == "DROP" || mine {
		if len(stmt) > 0 {
			run(stmt)
		}
		if t := own.table(target.text); t != nil && doubt {
			t.partial(WhyDynamicDDL)
		}
		return
	}
	u.later = append(u.later, laterStatement{session: own.session, toks: stmt, at: text.at, target: target, doubt: doubt, guess: text.doubt})
}

// nameless is a statement about a table whose name is put in while the code runs.
func (u *unordered) nameless(c *cursor, verb string, text ddlText, dynamic func(string)) {
	if verb == "ALTER" {
		if !isName(c.toks[c.i-1]) { // no name could be read: %s.%s has one after all
			for c.at(0, ".") || holed(c.peek()) {
				c.next()
			}
		}
		if addsUnknown(c.toks[c.i:]) && u.describe(text, nil) || c.peek().in(harmlessActions) && !c.see("SET", "SCHEMA") {
			return
		}
	}
	dynamic("")
	u.partial(WhyDynamicDDL)
	if at := placeOf(c.toks, text.at); verb != "CREATE" && u.any == nil {
		u.any = &at
	}
	u.anyTable = u.any != nil // a table that is made is none of those there are
}

// addsUnknown reports whether an action of ALTER TABLE adds a field, and only
// that, whose name is not known.
func addsUnknown(action []token) bool {
	c := &cursor{toks: action}
	if !c.take("ADD") {
		return false
	}
	c.take("COLUMN")
	c.take("IF", "NOT", "EXISTS")
	return holed(c.peek()) && len(splitCommas(c.rest())) == 1
}

// describe takes in the lists of fields beside a statement that gets its names
// from one; about tells of which table, nil when that is not known either.
func (u *unordered) describe(text ddlText, about *sqlName) bool {
	found := false
	for _, list := range text.lists {
		if about != nil && !slices.ContainsFunc(list.Rows, func(r columnRow) bool { return u.same(r.Table, about.text) }) {
			continue
		}
		found = true
		u.listed[list.End] = true
	}
	return found
}

// holed reports whether the token has a part in it that is not known. In a text
// between quotes it is only a value.
func holed(t token) bool { return t.kind != text && t.kind != comment && hasHole(t.text) }

// withoutHoles leaves of a statement what is known; from is where the name of
// its table ends. described is true when nothing is lost by it.
func (u *unordered) withoutHoles(toks []token, from int, verb string, index bool, target sqlName, text ddlText) (known []token, described bool) {
	if index || verb == "RENAME" {
		return nil, false
	}
	known = slices.Clone(toks[:from])
	if verb == "ALTER" {
		described = true
		n := 0
		for _, item := range splitCommas(toks[from:]) {
			if slices.ContainsFunc(item, holed) {
				described = described && addsUnknown(item) && u.describe(text, &target)
				continue
			}
			if n++; n > 1 {
				known = append(known, comma(item[0]))
			}
			known = append(known, item...)
		}
		if n == 0 {
			known = nil
		}
		return known, described
	}
	c := &cursor{toks: toks, i: from}
	list, ok := c.group()
	if !ok {
		return nil, false
	}
	end := c.toks[c.i-1]
	known = append(known, toks[from])
	n := 0
	for _, item := range splitCommas(list) {
		if i := slices.IndexFunc(item, holed); i >= 0 {
			if i == 0 || u.atRule(&cursor{toks: item}) {
				continue
			}
			// The brackets the hole stands in go with it, and the word before
			// them when it says what kind of a rule it is.
			for !closed(item[:i]) {
				i--
			}
			for i > 1 && item[i-1].in(columnWords) {
				i--
			}
			item = item[:i]
		}
		if len(item) == 0 {
			continue
		}
		if n++; n > 1 {
			known = append(known, comma(item[0]))
		}
		known = append(known, item...)
	}
	if end.text == ")" {
		known = append(known, end)
	}
	for _, t := range c.rest() {
		if holed(t) {
			break
		}
		known = append(known, t)
	}
	return known, false
}

// comma is a sign put before a token.
func comma(before token) token {
	return token{kind: punct, text: ",", start: before.start, end: before.start}
}

// change runs a statement about a table that another text has made, now that
// all of them are there.
func (u *unordered) change(l laterStatement) {
	s := u.schemaState
	s.session = l.session
	name := l.target.text
	if l.target.plain != "" && s.table(name) == nil && !s.isAside(name) {
		// Made along the search path of the text that made it, or by no one here.
		s = u.others
		s.changeOther(l)
	} else if len(l.toks) > 0 {
		s.apply(l.toks, l.at)
	}
	u.mayBeAny(s, l.place())
	if t := s.table(name); l.target.plain != "" && t != nil {
		if l.doubt {
			t.partial(WhyDynamicDDL)
		}
		if at := l.place(); l.guess {
			t.partialAt(WhyUnplaced, &at)
		}
	}
}

// addList adds the fields of a list that the code goes over with ALTER TABLE.
func (u *unordered) addList(list columnList) {
	for _, row := range list.Rows {
		s := u.schemaState
		if s.table(row.Table) == nil {
			if s = u.others; s.table(row.Table) == nil {
				s.addTable(Table{Name: row.Table, Columns: []Column{}, Whole: true, At: row.At[1]})
			}
		}
		if s.tired() {
			s.giveUp()
			return
		}
		s.at = func(int, int) Place {
			at := row.At[1]
			at.End = max(at.End, row.At[2].End)
			return at
		}
		toks, _ := lexFor(u.dialect, row.Column+" "+row.Def)
		t := s.table(row.Table)
		s.addColumn(t, s.columnDef(&cursor{toks: code(u.dialect, toks)}), tableOptions{})
		if wasCut(row.Table) || wasCut(row.Column) {
			t.partial(WhyTooLarge)
		}
	}
}

// valuesOnly puts a sign for what is not known into texts between quotes, where
// it is only a value: the mark itself is never to be seen in a model.
func valuesOnly(toks []token) []token {
	for i := range toks {
		if toks[i].kind == text && hasHole(toks[i].text) {
			toks[i].text = strings.ReplaceAll(toks[i].text, hole, "…")
		}
	}
	return toks
}

// all gives every table the texts say something of, whoever makes it.
func (u *unordered) all() (tables []*Table) {
	for i := range u.tables {
		tables = append(tables, &u.tables[i])
	}
	return append(tables, u.left.tables()...)
}
