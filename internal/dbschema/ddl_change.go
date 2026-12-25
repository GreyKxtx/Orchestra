package dbschema

import (
	"slices"
	"strings"
)

func (s *schemaState) alter(c *cursor) {
	if s.loose && !c.see("TABLE") && !c.see("FOREIGN") {
		if c.see("SCHEMA") {
			s.partial(WhyUnknownStatement)
		}
		return // an index is there under one name or the other
	}
	switch {
	case c.take("TABLE"), c.take("FOREIGN", "TABLE"):
		s.alterTable(c)
	case c.take("INDEX"):
		c.take("IF", "EXISTS")
		old, ok := s.name(c)
		if !ok || !c.take("RENAME", "TO") {
			return
		}
		tables, last := s.indexOwners(old.plain)
		for i := range s.steps(len(tables)) {
			s.renameIndex(tables[i], last, nameOf(s.dialect, c.peek()))
		}
	case c.take("SCHEMA"):
		old := nameOf(s.dialect, c.next())
		if c.take("RENAME", "TO") && isName(c.peek()) {
			s.renameSchema(old, nameOf(s.dialect, c.next()))
		}
	case c.see("VIEW"), c.see("MATERIALIZED"), c.see("TRIGGER"), c.see("ALGORITHM"), c.see("DEFINER"), c.see("SQL"):
	case !c.peek().in(harmlessThings):
		s.unknown(c.toks)
	}
}

func (s *schemaState) alterTable(c *cursor) {
	ifThere := c.take("IF", "EXISTS")
	c.take("ONLY")
	name, ok := s.name(c)
	if !ok {
		s.partial(WhyUnknownStatement)
		return
	}
	t := s.table(name.text)
	if t == nil {
		if !name.temp && !s.isAside(name.text) {
			s.missTable(name, c, ifThere)
		}
		return
	}
	if s.open {
		t.partial(WhyUnclosed)
	}
	c.sign("*")
	for _, item := range splitCommas(c.rest()) {
		if s.tired() {
			return
		}
		if len(item) > 0 {
			s.action(t, &cursor{toks: item})
		}
	}
}

// action takes in one action of ALTER TABLE.
func (s *schemaState) action(t *Table, c *cursor) {
	s.touch(t.Name)
	at := placeOf(c.toks, s.at)
	if own := s.loosely[s.fold(t.Name)]; len(own) > 0 && !c.see("ADD") && slices.ContainsFunc(c.toks, func(tok token) bool {
		return isName(tok) && own[s.fold(nameOf(s.dialect, tok))]
	}) {
		t.partialAt(WhyUnplaced, &at)
	}
	switch {
	case s.loose && !c.see("ADD") && (!c.peek().in(harmlessActions) || c.see("SET", "SCHEMA")):
		// It may run before what the other texts do, or after.
		t.partialAt(WhyUnplaced, &at)
		if c.take("RENAME", "TO") || c.take("RENAME", "AS") {
			s.mayBecome(c)
		}
	case c.take("ADD"):
		s.addAction(t, c)
	case c.take("DROP"):
		s.dropAction(t, c)
	case c.take("RENAME"):
		s.renameAction(t, c)
	case c.take("ALTER"):
		s.alterColumn(t, c)
	case c.take("MODIFY"):
		c.take("COLUMN")
		d := s.columnDef(c)
		s.redefine(t, d.column.Name, d)
	case c.take("CHANGE"):
		c.take("COLUMN")
		old := nameOf(s.dialect, c.next())
		s.redefine(t, old, s.columnDef(c))
	case c.take("INHERIT"):
		t.partial(WhyCopied)
	case c.take("SET", "SCHEMA"):
		schema := nameOf(s.dialect, c.next())
		_, last := cutSchema(t.Name)
		if s.isPlain(schema) {
			s.renameTable(t, last, t.At)
		} else {
			s.renameTable(t, s.inSchema(schema, last), t.At)
		}
	case !c.peek().in(harmlessActions):
		t.partial(WhyUnknownStatement)
	}
}

func (s *schemaState) addAction(t *Table, c *cursor) {
	isColumn := c.take("COLUMN")
	switch {
	case !isColumn && c.see("PARTITION"):
		return
	case !isColumn && s.atRule(c):
		s.addRules(t, c, tableOptions{})
		return
	}
	c.take("IF", "NOT", "EXISTS")
	if list, ok := c.group(); ok {
		s.define(t, splitCommas(list), tableOptions{})
		return
	}
	s.addColumn(t, s.columnDef(c), tableOptions{})
}

func (s *schemaState) dropAction(t *Table, c *cursor) {
	cascade := s.cascades(c.toks)
	named := func(drop func(name string) bool) {
		ifThere := c.take("IF", "EXISTS")
		if name := c.next(); (!isName(name) || !drop(nameOf(s.dialect, name))) && !ifThere {
			t.partial(WhyUnknownStatement)
		}
	}
	switch {
	case c.see("PARTITION"):
	case c.take("PRIMARY", "KEY"):
		s.dropRule(t, func(k constraint) bool { return k.kind == keyRule }, cascade)
	case c.take("FOREIGN", "KEY"):
		named(func(name string) bool {
			return s.dropRule(t, func(k constraint) bool { return k.kind == linkRule && s.same(k.name, name) }, false)
		})
	case c.take("CONSTRAINT"), c.see("CHECK") && isName(c.ahead(1)) && c.take("CHECK"):
		named(func(name string) bool {
			return s.dropRule(t, func(k constraint) bool { return k.kind != indexRule && s.same(k.name, name) }, cascade) || s.dropIndex(t, name, cascade)
		})
	case (c.see("INDEX") || c.see("KEY")) && isName(c.ahead(1)):
		c.next()
		c.take("IF", "EXISTS")
		s.dropIndex(t, nameOf(s.dialect, c.next()), cascade)
	default:
		c.take("COLUMN")
		ifThere := c.take("IF", "EXISTS")
		if name := c.next(); !isName(name) {
			t.partial(WhyUnknownStatement)
		} else if i := s.columnIndex(t, nameOf(s.dialect, name)); i >= 0 {
			s.dropColumn(t, i, cascade)
		} else if !ifThere && !s.based[s.fold(t.Name)] {
			t.partial(WhyUnknownColumn)
		}
	}
}

func (s *schemaState) renameAction(t *Table, c *cursor) {
	switch {
	case (c.see("INDEX") || c.see("KEY")) && c.at(2, "TO"):
		c.next()
		old := nameOf(s.dialect, c.next())
		c.next()
		s.renameIndex(t, old, nameOf(s.dialect, c.next()))
	case c.see("CONSTRAINT") && c.at(2, "TO"):
		c.next()
		old := nameOf(s.dialect, c.next())
		c.next()
		s.renameRule(t, old, nameOf(s.dialect, c.peek()))
	case c.take("TO"), c.take("AS"), len(c.toks) == c.i+1:
		if name, ok := s.name(c); ok {
			to := name.made
			if schema, _ := cutSchema(t.Name); s.dialect == Postgres {
				to = s.inSchema(schema, name.plain)
			}
			s.renameTable(t, to, s.at(name.start, name.end))
			return
		}
		t.partial(WhyUnknownStatement)
	default:
		c.take("COLUMN")
		old := nameOf(s.dialect, c.next())
		if !c.take("TO") || !isName(c.peek()) {
			t.partial(WhyUnknownStatement)
			return
		}
		to := c.next()
		if i := s.columnIndex(t, old); i >= 0 {
			s.renameColumn(t, i, nameOf(s.dialect, to), s.at(to.start, to.end))
		} else if !s.based[s.fold(t.Name)] || s.columnIndex(t, nameOf(s.dialect, to)) < 0 {
			t.partial(WhyUnknownColumn)
		}
	}
}

func (s *schemaState) alterColumn(t *Table, c *cursor) {
	if (c.see("INDEX") || c.see("CONSTRAINT") || c.see("CHECK")) && isName(c.ahead(1)) {
		return // whether it is used or held to, not what it is
	}
	c.take("COLUMN")
	col := s.column(t, nameOf(s.dialect, c.next()))
	if col == nil {
		t.partial(WhyUnknownColumn)
		return
	}
	switch {
	case c.take("TYPE"), c.take("SET", "DATA", "TYPE"):
		from := c.i
		for !c.done() && !atColumnWord(c) {
			c.pass()
		}
		col.Type = textOf(c.toks[from:c.i])
	case c.take("SET", "NOT", "NULL"):
		col.NotNull = true
	case c.take("DROP", "NOT", "NULL"):
		col.NotNull = false
	case c.take("SET", "DEFAULT"):
		v := defaultValue(c)
		col.Default = &v
	case c.take("DROP", "DEFAULT"):
		col.Default = nil
	case c.take("DROP", "EXPRESSION"):
		col.Generated = false
	case c.see("ADD", "GENERATED"), c.see("DROP", "IDENTITY"), c.see("SET"), c.see("RESET"), c.see("RESTART"):
	default:
		t.partial(WhyUnknownStatement)
	}
}

// redefine is MySQL's MODIFY and CHANGE: the field is written anew, and keeps
// its place in the key.
func (s *schemaState) redefine(t *Table, old string, d columnDef) {
	i := s.columnIndex(t, old)
	if i < 0 || !d.read {
		t.partial(WhyUnknownColumn)
		return
	}
	if !sameName(s.dialect, old, d.column.Name) {
		s.renameColumn(t, i, d.column.Name, d.column.At)
		if t.Columns[i].Name != d.column.Name {
			return // the name is taken
		}
	}
	s.spend(len(t.Key))
	inKey := slices.ContainsFunc(t.Key, func(k string) bool { return s.same(k, d.column.Name) })
	t.Columns[i] = d.column
	t.Columns[i].NotNull = d.column.NotNull || inKey
	s.move(t, d)
	own := []string{d.column.Name}
	if d.key {
		s.addKey(t, own, d.keyName, d.column.At, false, tableOptions{})
	}
	if d.unique {
		s.addUnique(t, own, d.uniqueName, d.column.At)
	}
}

// mayBecome says of a table that another one may be renamed to that it may be
// the other. That one may be made elsewhere, too.
func (s *schemaState) mayBecome(c *cursor) {
	if to, ok := s.name(c); ok {
		s.become = append(s.become, gone{to: to.text, at: placeOf(c.toks, s.at), ifThere: true})
		if other := s.table(to.text); other != nil {
			at := s.at(to.start, to.end)
			other.partialAt(WhyUnplaced, &at)
		}
	}
}

func (s *schemaState) drop(c *cursor) {
	if s.loose {
		return // it may stand in the way back, or before the table is made
	}
	c.take("TEMPORARY")
	ifThere := slices.ContainsFunc(c.toks, func(t token) bool { return t.is("EXISTS") })
	switch {
	case c.take("TABLE"), c.take("FOREIGN", "TABLE"):
		s.eachName(c, func(name sqlName, cascade bool) {
			if !s.forget(name.plain, "temp") && !name.temp {
				if s.table(name.text) == nil {
					s.missDropped(goneTable, name.text, c, ifThere, false)
				}
				s.dropTable(name.text, cascade)
			}
		})
	case c.take("INDEX"):
		c.take("CONCURRENTLY")
		s.eachName(c, func(name sqlName, cascade bool) {
			var on *Table
			if c.take("ON") { // MySQL
				if n, ok := s.name(c); ok {
					on = s.table(n.text)
				}
			}
			tables, last := s.indexOwners(name.plain)
			found := false
			for i := range s.steps(len(tables)) {
				if on == nil || on == tables[i] {
					found = s.dropIndex(tables[i], last, cascade) || found
				}
			}
			if !found {
				s.missDropped(goneIndex, last, c, ifThere, false)
			}
		})
	case c.take("VIEW"), c.take("MATERIALIZED", "VIEW"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.text, "view") })
	case c.take("TRIGGER"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.plain, "trigger") })
	case c.take("SCHEMA"), (s.dialect == MySQL || s.db != "") && c.take("DATABASE"):
		s.eachName(c, func(name sqlName, cascade bool) {
			// PostgreSQL drops one that is not empty only by force.
			if cascade || s.dialect == MySQL || s.db != "" {
				if !s.dropSchema(name.plain) {
					s.missDropped(goneSchema, name.plain, c, ifThere, false)
				}
			}
		})
	case !c.peek().in(harmlessThings):
		s.unknown(c.toks)
	}
}

// cascades reports whether a DROP takes along what depends on it. MySQL reads
// the word and does nothing.
func (s *schemaState) cascades(toks []token) bool {
	return s.dialect != MySQL && s.dialect != SQLite && slices.ContainsFunc(toks, func(t token) bool { return t.is("CASCADE") })
}

// eachName goes through the names of a DROP.
func (s *schemaState) eachName(c *cursor, f func(name sqlName, cascade bool)) {
	c.take("IF", "EXISTS")
	cascade := s.cascades(c.toks)
	for !s.tired() {
		name, ok := s.name(c)
		if !ok {
			return
		}
		f(name, cascade)
		if !c.sign(",") {
			return
		}
	}
}

func (s *schemaState) dropTable(name string, cascade bool) {
	if cascade {
		s.dropLinks(func(l Link) bool { return s.same(l.Table, name) })
	}
	// Without it the links to the table stay: one made again under its name
	// takes them over.
	t := s.table(name)
	if t == nil {
		return
	}
	s.touch(name)
	key := s.fold(name)
	rules := s.rules[key]
	for x := range s.steps(len(t.Indexes)) {
		s.freed(t, t.Indexes[x].Name)
	}
	for r := range s.steps(len(rules)) {
		s.freed(t, rules[r].name)
	}
	delete(s.rules, key)
	gone := s.byName[key]
	delete(s.byName, key)
	s.spend(2 * len(s.tables))
	s.tables = slices.Delete(s.tables, gone, gone+1)
	for i := range s.byName {
		if s.byName[i] > gone {
			s.byName[i]--
		}
	}
}

// dropSchema drops the tables of a schema, the links to them and its views, and
// reports whether there were any tables.
func (s *schemaState) dropSchema(schema string) bool {
	gone := map[string]bool{}
	for i := range s.steps(len(s.tables)) {
		if s.isIn(s.tables[i].Name, schema) {
			gone[s.fold(s.tables[i].Name)] = true
			s.touch(s.tables[i].Name)
		}
	}
	if len(gone) > 0 {
		s.dropLinks(func(l Link) bool { return gone[s.fold(l.Table)] })
		for name := range gone {
			delete(s.rules, name)
		}
		s.spend(len(s.tables))
		s.tables = slices.DeleteFunc(s.tables, func(t Table) bool { return gone[s.fold(t.Name)] })
		s.byName = nil
		s.forgetNames()
	}
	var views []string
	for i := range s.steps(len(s.aside)) {
		if a := s.aside[i]; a.kind == "view" && s.isIn(a.name, schema) {
			views = append(views, a.name)
		}
	}
	for i := range s.steps(len(views)) {
		s.forget(views[i], "view")
	}
	return len(gone) > 0
}

// isIn reports whether a name of the model is in a schema. One without a schema
// is in public, or in the database USE named first.
func (s *schemaState) isIn(name, schema string) bool {
	s.spend(1 + len(name)/8)
	in, _ := cutSchema(name)
	if in != "" {
		return s.same(in, schema)
	}
	if home := s.homeOr(s.db); home != "" {
		return s.same(home, schema)
	}
	return s.isPlain(schema)
}

func (s *schemaState) renameSchema(old, to string) {
	if s.same(old, to) {
		return
	}
	if s.isPlain(to) {
		to = ""
	}
	stays := map[string]bool{} // its name is taken in the other schema
	moved := func(name string) (string, bool) {
		if !s.isIn(name, old) || len(stays) > 0 && stays[s.fold(name)] {
			return name, false
		}
		_, last := cutSchema(name)
		return s.inSchema(to, last), true
	}
	for i := range s.steps(len(s.tables)) {
		t := &s.tables[i]
		name, ok := moved(t.Name)
		if !ok {
			continue
		}
		if other := s.table(name); other != nil {
			other.partial(WhyDefinedTwice)
			stays[s.fold(t.Name)] = true
			continue
		}
		s.rekey(t, name)
	}
	s.forgetNames()      // they are kept by schema
	s.follow(moved, nil) // links to tables that are not in the model as well
	for i := range s.steps(len(s.aside)) {
		if name, ok := moved(s.aside[i].name); ok && s.aside[i].kind == "view" {
			s.aside[i].name = name
		}
	}
	s.asides = nil
}

// rekey gives a table another name, one that no other has.
func (s *schemaState) rekey(t *Table, to string) {
	s.touch(t.Name)
	s.touch(to)
	s.keepMade(to)
	was, is := s.fold(t.Name), s.fold(to)
	t.Name = to
	if was == is {
		return
	}
	s.rules[is], s.byName[is] = s.rules[was], s.byName[was]
	delete(s.rules, was)
	delete(s.byName, was)
}

// follow renames tables where links and places in hand name them; only is the
// one table whose links are to be looked at, if not all.
func (s *schemaState) follow(moved func(name string) (string, bool), only *Table) {
	for i := range s.steps(len(s.hand)) {
		if h := &s.hand[i]; h.Table != "" {
			h.Table, _ = moved(h.Table)
		}
	}
	for i := range s.steps(len(s.tables)) {
		t := &s.tables[i]
		if only != nil && t != only {
			continue
		}
		for l := range s.steps(len(t.Links)) {
			if to, ok := moved(t.Links[l].Table); ok {
				s.touch(t.Name)
				t.Links[l].Table = to
			}
		}
	}
}

// dropLinks drops the links that fit, wherever they are, with their names.
func (s *schemaState) dropLinks(fits func(Link) bool) {
	for i := range s.steps(len(s.tables)) {
		t := &s.tables[i]
		s.removeLinks(t, func(l int) bool { return fits(t.Links[l]) })
	}
}

// removeLinks drops the links of a table that fit by their place, and the names
// that stand for them, see addLink.
func (s *schemaState) removeLinks(t *Table, fits func(i int) bool) {
	gone := map[int]bool{}
	for i := range s.steps(len(t.Links)) {
		if fits(i) {
			gone[i] = true
		}
	}
	if len(gone) == 0 {
		return
	}
	s.touch(t.Name)
	key := s.fold(t.Name)
	rules, links := s.rules[key], t.Links
	s.spend(len(rules) + len(links))
	n := 0
	named, left := rules[:0], links[:0]
	for _, rule := range rules {
		if rule.kind == linkRule {
			if n++; gone[n-1] {
				s.freed(t, rule.name)
				continue
			}
		}
		named = append(named, rule)
	}
	for i, l := range links {
		if !gone[i] {
			left = append(left, l)
		}
	}
	clear(rules[len(named):])
	clear(links[len(left):])
	s.rules[key], t.Links = named, left
}

// dropRule drops the first rule of the table that fits, and what it brought.
// With cascade the links that lean on it go too.
func (s *schemaState) dropRule(t *Table, fits func(constraint) bool, cascade bool) bool {
	key := s.fold(t.Name)
	s.spend(len(s.rules[key]))
	i := slices.IndexFunc(s.rules[key], fits)
	if i < 0 {
		return false
	}
	rule := s.rules[key][i]
	if rule.kind == linkRule {
		n := 0
		for _, r := range s.rules[key][:i] {
			if r.kind == linkRule {
				n++
			}
		}
		s.removeLinks(t, func(l int) bool { return l == n })
		return true
	}
	s.rules[key] = slices.Delete(s.rules[key], i, i+1)
	s.freed(t, rule.name)
	switch rule.kind {
	case indexRule:
		if x := s.index(t, rule.name); x >= 0 {
			t.Indexes = slices.Delete(t.Indexes, x, x+1)
		}
	case keyRule, uniqueRule:
		if rule.kind == keyRule {
			t.Key = nil
		}
		shared := slices.ContainsFunc(s.rules[key], func(k constraint) bool {
			return (k.kind == keyRule || k.kind == uniqueRule) && s.equal(k.columns, rule.columns)
		})
		if shared {
			break
		}
		s.spend(len(t.Indexes))
		t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return x.Implicit && s.equal(x.Columns, rule.columns) })
		if cascade {
			s.dropLeaning(t, rule.columns, rule.kind == keyRule)
		}
	}
	return true
}

// dropLeaning drops the links that point at these fields of the table, in
// whatever order, or at its key without naming it.
func (s *schemaState) dropLeaning(t *Table, columns []string, isKey bool) {
	sorted := func(list []string) []string {
		out := make([]string, len(list))
		for i := range list {
			out[i] = s.fold(list[i])
		}
		slices.Sort(out)
		return out
	}
	name, want := t.Name, sorted(columns)
	s.dropLinks(func(l Link) bool {
		return s.same(l.Table, name) && (len(l.To) == 0 && isKey || len(l.To) == len(want) && s.equal(sorted(l.To), want))
	})
}

// indexOwners gives the tables an index of this name may belong to, and the
// name without its schema. In PostgreSQL an index lives in the schema of its
// table; a plain name is looked for along the search path first, and then
// anywhere, because the path is not always in the file.
func (s *schemaState) indexOwners(name string) (tables []*Table, last string) {
	if s.dialect != Postgres {
		for i := range s.tables {
			tables = append(tables, &s.tables[i])
		}
		s.spend(len(s.tables))
		return tables, name
	}
	schema, last := cutSchema(name)
	path := s.path
	if schema != "" || len(path) == 0 {
		path = []string{schema}
	}
	for _, schema := range path {
		tables = tables[:0]
		holds := false
		for i := range s.steps(len(s.tables)) {
			t := &s.tables[i]
			s.spend(len(t.Name) / 8)
			if in, _ := cutSchema(t.Name); s.same(in, schema) {
				tables = append(tables, t)
				holds = holds || s.index(t, last) >= 0
			}
		}
		if holds {
			return tables, last
		}
	}
	if schema == "" {
		tables = tables[:0]
		s.spend(len(s.tables))
		for i := range s.tables {
			tables = append(tables, &s.tables[i])
		}
	}
	return tables, last
}

// dropIndex drops an index by its name. One that is not known changes nothing
// in the model.
func (s *schemaState) dropIndex(t *Table, name string, cascade bool) bool {
	i := s.index(t, name)
	if i < 0 {
		// In MySQL a UNIQUE is dropped as the index it is.
		return s.dialect == MySQL && s.dropRule(t, func(k constraint) bool { return k.kind == uniqueRule && s.same(k.name, name) }, false)
	}
	s.touch(t.Name)
	x := t.Indexes[i]
	t.Indexes = slices.Delete(t.Indexes, i, i+1)
	key := s.fold(t.Name)
	s.spend(len(s.rules[key]))
	s.rules[key] = slices.DeleteFunc(s.rules[key], func(k constraint) bool { return k.kind == indexRule && s.same(k.name, name) })
	s.freed(t, name)
	if cascade && x.Unique {
		s.dropLeaning(t, x.Columns, false)
	}
	return true
}

// dropColumn drops a field with what is made of it. MySQL only takes it out of
// an index of several fields; the others drop the index.
func (s *schemaState) dropColumn(t *Table, i int, cascade bool) {
	name, table, key := t.Columns[i].Name, t.Name, s.fold(t.Name)
	inKey := s.holds(t.Key, name)
	rules := s.rules[key]
	t.Columns = slices.Delete(t.Columns, i, i+1)
	if s.dialect == MySQL {
		t.Key = without(t.Key, name)
		for x := range s.steps(len(t.Indexes)) {
			if s.holds(t.Indexes[x].Columns, name) {
				t.Indexes[x].Options = optionsWithout(t.Indexes[x], name)
				t.Indexes[x].Columns = without(t.Indexes[x].Columns, name)
			}
		}
		for r := range s.steps(len(rules)) {
			if rule := &rules[r]; (rule.kind == keyRule || rule.kind == uniqueRule) && s.holds(rule.columns, name) {
				rule.columns = without(rule.columns, name)
			}
		}
	}
	// What stands on nothing any more goes, all at once: a table may have
	// thousands of rules about one field.
	gone := make([]bool, len(rules))
	links, indexes := map[int]bool{}, map[string]bool{}
	n := 0 // of the link the rule stands for
	for r := range s.steps(len(rules)) {
		rule := rules[r]
		gone[r] = s.holds(rule.columns, name) || len(rule.columns) == 0 && (rule.kind == keyRule || rule.kind == uniqueRule)
		switch {
		case !gone[r]:
		case rule.kind == linkRule:
			links[n] = true
		case rule.kind == indexRule:
			indexes[s.fold(rule.name)] = true
		case rule.kind == keyRule:
			t.Key = nil
		}
		if rule.kind == linkRule {
			n++
		}
	}
	if s.tired() {
		return
	}
	kept := rules[:0]
	for r, rule := range rules {
		if gone[r] {
			s.freed(t, rule.name)
		} else {
			kept = append(kept, rule)
		}
	}
	clear(rules[len(kept):])
	s.rules[key] = kept
	if len(links) > 0 {
		left := t.Links[:0]
		for l := range t.Links {
			if !links[l] {
				left = append(left, t.Links[l])
			}
		}
		clear(t.Links[len(left):])
		t.Links = left
	}
	s.spend(len(t.Indexes))
	t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool {
		if len(x.Columns) > 0 && !s.holds(x.Columns, name) && (x.Name == "" || len(indexes) == 0 || !indexes[s.fold(x.Name)]) {
			return false
		}
		s.freed(t, x.Name)
		return true
	})
	if cascade {
		s.dropLinks(func(l Link) bool {
			if !s.same(l.Table, table) {
				return false
			}
			s.spend(len(l.To))
			return len(l.To) == 0 && inKey || slices.ContainsFunc(l.To, func(c string) bool { return s.same(c, name) })
		})
	}
}

// without is the list less one name, in a list of its own.
func without(list []string, name string) []string {
	var out []string
	for _, v := range list {
		if v != name {
			out = append(out, v)
		}
	}
	return out
}

// optionsWithout is Index.Options when the index loses a field.
func optionsWithout(x Index, name string) []string {
	var out []string
	n := 0
	for i, c := range x.Columns {
		if c != name {
			if n++; i < len(x.Options) {
				out = withOption(out, n, x.Options[i])
			}
		}
	}
	return out
}

func (s *schemaState) renameStatement(c *cursor) {
	old, ok := s.name(c)
	if !ok || !c.take("TO") {
		s.partial(WhyUnknownStatement)
		return
	}
	if t := s.table(old.text); s.loose && t != nil {

		at := s.at(old.start, old.end)
		t.partialAt(WhyUnplaced, &at)
		s.mayBecome(c)
		return
	}
	to, ok := s.name(c)
	t := s.table(old.text)
	switch {
	case !ok:
		s.partial(WhyUnknownStatement)
	case t != nil:
		s.renameTable(t, to.made, s.at(to.start, to.end))
	case s.isAside(old.text):
	case s.keeps:
		s.missDropped(goneTable, old.text, c, false, true)
		s.dropped[len(s.dropped)-1].to = to.text
	default:
		s.partial(WhyUnknownTable)
	}
}

// renameTable renames a table, and the links to it follow.
func (s *schemaState) renameTable(t *Table, to string, at Place) {
	old := t.Name
	if other := s.table(to); other != nil && other != t {
		other.partial(WhyDefinedTwice)
		return
	}
	s.rekey(t, to)
	t.At = at
	was, _ := cutSchema(old)
	if is, _ := cutSchema(to); !s.same(was, is) {
		s.forgetNames() // they are kept by schema
	}
	only := t
	if !s.legacyRename {
		only = nil
	}
	s.follow(func(name string) (string, bool) {
		if !s.same(name, old) {
			return name, false
		}
		s.spend(len(to))
		return to, true
	}, only)
}

// renameColumn renames a field, and all that names it follows.
func (s *schemaState) renameColumn(t *Table, i int, to string, at Place) {
	old := t.Columns[i].Name
	if n := s.columnIndex(t, to); n >= 0 && n != i {
		t.partial(WhyDefinedTwice)
		return
	}
	rename := func(list []string) {
		s.spend(len(list))
		for i := range list {
			if s.same(list[i], old) {
				s.spend(len(to))
				list[i] = to
			}
		}
	}
	t.Columns[i].Name, t.Columns[i].At = to, at
	rename(t.Key)
	for x := range s.steps(len(t.Indexes)) {
		rename(t.Indexes[x].Columns)
		t.Indexes[x].Where = s.renameIn(t.Indexes[x].Where, old, to)
	}
	for l := range s.steps(len(t.Links)) {
		rename(t.Links[l].Columns)
	}
	rules := s.rules[s.fold(t.Name)]
	for r := range s.steps(len(rules)) {
		rename(rules[r].columns)
	}
	for i := range s.steps(len(s.tables)) {
		links := s.tables[i].Links
		for l := range s.steps(len(links)) {
			if s.same(links[l].Table, t.Name) {
				s.touch(s.tables[i].Name)
				rename(links[l].To)
			}
		}
	}
	for h := range s.steps(len(s.hand)) {
		if hand := &s.hand[h]; hand.Column != "" && s.same(hand.Table, t.Name) && s.same(hand.Column, old) {
			s.spend(len(to))
			hand.Column = to
		}
	}
}

// renameIn renames a field in the text of a condition.
func (s *schemaState) renameIn(sql, old, to string) string {
	if sql == "" {
		return sql
	}
	s.spend(16 * len(sql)) // a token is that much larger than its text
	toks, ok := lexFor(s.dialect, sql)
	if !ok {
		return sql
	}
	var b strings.Builder
	last := 0
	for i, t := range toks {
		if !isName(t) || !s.same(nameOf(s.dialect, t), old) || i+1 < len(toks) && toks[i+1].text == "(" {
			continue
		}
		if !s.spend(len(to)) {
			return sql // written out, one name may be the length of the file at every place
		}
		b.WriteString(sql[last:t.start])
		b.WriteString(to)
		last = t.end
	}
	b.WriteString(sql[last:])
	return b.String()
}

func (s *schemaState) renameIndex(t *Table, old, to string) {
	if i := s.index(t, old); i >= 0 {
		s.touch(t.Name)
		t.Indexes[i].Name = to
		s.freed(t, old)
		if s.taken != nil {
			key := s.nameKey(t, to)
			s.taken[key], s.indexed[key] = true, true
		}
	}
	s.renameRule(t, old, to)
}

func (s *schemaState) renameRule(t *Table, old, to string) {
	rules := s.rules[s.fold(t.Name)]
	for i := range s.steps(len(rules)) {
		if rule := &rules[i]; rule.name != "" && s.same(rule.name, old) {
			s.touch(t.Name)
			rule.name = to
			s.freed(t, old)
			if s.taken != nil {
				s.taken[s.nameKey(t, to)] = true
			}
		}
	}
}
