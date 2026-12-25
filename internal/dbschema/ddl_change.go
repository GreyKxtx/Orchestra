package dbschema

import (
	"slices"
	"strings"
)

func (s *schemaState) alter(c *cursor) {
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
		for _, t := range tables {
			s.renameIndex(t, last, nameOf(s.dialect, c.peek()))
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
		if !ifThere && !name.temp && !s.isAside(name.text) {
			s.partial(WhyUnknownTable)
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
	switch {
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
		if sameName(s.dialect, schema, "public") {
			s.renameTable(t, last, t.At)
		} else {
			s.renameTable(t, schema+"."+last, t.At)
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
			return s.dropRule(t, func(k constraint) bool { return k.kind == linkRule && sameName(s.dialect, k.name, name) }, false)
		})
	case c.take("CONSTRAINT"), c.see("CHECK") && isName(c.ahead(1)) && c.take("CHECK"):
		named(func(name string) bool {
			return s.dropRule(t, func(k constraint) bool { return k.kind != indexRule && sameName(s.dialect, k.name, name) }, cascade) || s.dropIndex(t, name, cascade)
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
		} else if !ifThere {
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
			to := name.plain
			if schema, _ := cutSchema(t.Name); s.dialect == Postgres {
				to = s.inSchema(schema, to)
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
		} else {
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
	inKey := slices.ContainsFunc(t.Key, func(k string) bool { return sameName(s.dialect, k, d.column.Name) })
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

func (s *schemaState) drop(c *cursor) {
	c.take("TEMPORARY")
	switch {
	case c.take("TABLE"), c.take("FOREIGN", "TABLE"):
		s.eachName(c, func(name sqlName, cascade bool) {
			if !s.forget(name.plain, "temp") && !name.temp {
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
			for _, t := range tables {
				if on == nil || on == t {
					s.dropIndex(t, last, cascade)
				}
			}
		})
	case c.take("VIEW"), c.take("MATERIALIZED", "VIEW"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.text, "view") })
	case c.take("TRIGGER"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.plain, "trigger") })
	case c.take("SCHEMA"), s.dialect == MySQL && c.take("DATABASE"):
		s.eachName(c, func(name sqlName, cascade bool) {
			// PostgreSQL drops one that is not empty only by force.
			if cascade || s.dialect == MySQL {
				s.dropSchema(name.plain)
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
		s.dropLinks(func(l Link) bool { return sameName(s.dialect, l.Table, name) })
	}
	// Without it the links to the table stay: one made again under its name
	// takes them over.
	if t := s.table(name); t != nil {
		for _, x := range t.Indexes {
			s.freed(t, x.Name)
		}
		for _, rule := range s.rules[s.fold(name)] {
			s.freed(t, rule.name)
		}
		delete(s.rules, s.fold(name))
		i := s.byName[s.fold(name)]
		s.spend(len(s.tables))
		s.tables = slices.Delete(s.tables, i, i+1)
		s.byName = nil
	}
}

// dropSchema drops the tables of a schema; those of public are the ones
// without a schema in their names.
func (s *schemaState) dropSchema(schema string) {
	var gone []string
	for _, t := range s.tables {
		if s.isIn(t.Name, schema) {
			gone = append(gone, t.Name)
		}
	}
	for _, name := range gone {
		s.dropTable(name, true)
	}
	for _, a := range slices.Clone(s.aside) {
		if a.kind == "view" && s.isIn(a.name, schema) {
			s.forget(a.name, a.kind)
		}
	}
}

func (s *schemaState) isIn(name, schema string) bool {
	in, _ := cutSchema(name)
	return in == "" && sameName(s.dialect, schema, "public") || in != "" && sameName(s.dialect, in, schema)
}

func (s *schemaState) renameSchema(old, to string) {
	if sameName(s.dialect, to, "public") {
		to = ""
	}
	moved := func(name string) (string, bool) {
		_, last := cutSchema(name)
		return s.inSchema(to, last), s.isIn(name, old)
	}
	for i := range s.tables {
		if name, ok := moved(s.tables[i].Name); ok {
			s.renameTable(&s.tables[i], name, s.tables[i].At)
		}
	}
	for i := range s.tables { // links to tables that are not in the model
		for l := range s.tables[i].Links {
			if name, ok := moved(s.tables[i].Links[l].Table); ok {
				s.tables[i].Links[l].Table = name
			}
		}
	}
	for i := range s.aside {
		if name, ok := moved(s.aside[i].name); ok && s.aside[i].kind == "view" {
			s.aside[i].name = name
		}
	}
}

// dropLinks drops the links that fit, wherever they are, with their names.
func (s *schemaState) dropLinks(fits func(Link) bool) {
	for i := range s.tables {
		t := &s.tables[i]
		s.spend(1 + len(t.Links))
		for l := len(t.Links) - 1; l >= 0; l-- {
			if fits(t.Links[l]) {
				s.dropLink(t, l)
			}
		}
	}
}

// dropLink drops one link and the name that stands for it, see addLink.
func (s *schemaState) dropLink(t *Table, i int) {
	key := s.fold(t.Name)
	s.spend(len(s.rules[key]))
	n := 0
	for r, rule := range s.rules[key] {
		if rule.kind != linkRule {
			continue
		}
		if n == i {
			s.freed(t, rule.name)
			s.rules[key] = slices.Delete(s.rules[key], r, r+1)
			break
		}
		n++
	}
	t.Links = slices.Delete(t.Links, i, i+1)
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
		s.dropLink(t, n)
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
			return (k.kind == keyRule || k.kind == uniqueRule) && slices.Equal(k.columns, rule.columns)
		})
		if shared {
			break
		}
		t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return x.Implicit && slices.Equal(x.Columns, rule.columns) })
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
		return sameName(s.dialect, l.Table, name) && (len(l.To) == 0 && isKey || slices.Equal(sorted(l.To), want))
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
	s.spend(len(s.tables) * (1 + len(path)))
	for _, schema := range path {
		tables = tables[:0]
		holds := false
		for i := range s.tables {
			t := &s.tables[i]
			if in, _ := cutSchema(t.Name); sameName(s.dialect, in, schema) {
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
		return s.dialect == MySQL && s.dropRule(t, func(k constraint) bool { return k.kind == uniqueRule && sameName(s.dialect, k.name, name) }, false)
	}
	x := t.Indexes[i]
	t.Indexes = slices.Delete(t.Indexes, i, i+1)
	key := s.fold(t.Name)
	s.spend(len(s.rules[key]))
	s.rules[key] = slices.DeleteFunc(s.rules[key], func(k constraint) bool { return k.kind == indexRule && sameName(s.dialect, k.name, name) })
	s.freed(t, name)
	if cascade && x.Unique {
		s.dropLeaning(t, x.Columns, false)
	}
	return true
}

// dropColumn drops a field with what is made of it. MySQL only takes it out of
// an index of several fields; the others drop the index.
func (s *schemaState) dropColumn(t *Table, i int, cascade bool) {
	name := t.Columns[i].Name
	is := func(c string) bool { return c == name }
	inKey := slices.ContainsFunc(t.Key, is)
	table, key := t.Name, s.fold(t.Name)
	t.Columns = slices.Delete(t.Columns, i, i+1)
	if s.dialect == MySQL {
		t.Key = without(t.Key, name)
		for x := range t.Indexes {
			t.Indexes[x].Columns = without(t.Indexes[x].Columns, name)
		}
		for r := range s.rules[key] {
			if rule := &s.rules[key][r]; rule.kind == keyRule || rule.kind == uniqueRule {
				rule.columns = without(rule.columns, name)
			}
		}
		t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return len(x.Columns) == 0 })
	}
	for s.dropRule(t, func(k constraint) bool { return slices.ContainsFunc(k.columns, is) }, false) {
	}
	t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool {
		if !slices.ContainsFunc(x.Columns, is) {
			return false
		}
		s.freed(t, x.Name)
		return true
	})
	if cascade {
		s.dropLinks(func(l Link) bool {
			return sameName(s.dialect, l.Table, table) &&
				(len(l.To) == 0 && inKey || slices.ContainsFunc(l.To, func(c string) bool { return sameName(s.dialect, c, name) }))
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

func (s *schemaState) renameStatement(c *cursor) {
	old, ok := s.name(c)
	if !ok || !c.take("TO") {
		s.partial(WhyUnknownStatement)
		return
	}
	to, ok := s.name(c)
	t := s.table(old.text)
	switch {
	case !ok:
		s.partial(WhyUnknownStatement)
	case t != nil:
		s.renameTable(t, to.plain, s.at(to.start, to.end))
	case !s.isAside(old.text):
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
	t.Name, t.At = to, at
	rules := s.rules[s.fold(old)]
	delete(s.rules, s.fold(old))
	s.rules[s.fold(to)] = rules
	s.byName[s.fold(to)] = s.byName[s.fold(old)]
	if s.fold(to) != s.fold(old) {
		delete(s.byName, s.fold(old))
	}
	was, _ := cutSchema(old)
	if is, _ := cutSchema(to); s.fold(was) != s.fold(is) {
		s.forgetNames() // they are kept by schema
	}
	s.spend(len(s.hand))
	for i := range s.hand {
		if s.hand[i].Table != "" && sameName(s.dialect, s.hand[i].Table, old) {
			s.hand[i].Table = to
		}
	}
	for i := range s.tables {
		if s.legacyRename && &s.tables[i] != t {
			continue
		}
		s.spend(1 + len(s.tables[i].Links))
		for l := range s.tables[i].Links {
			if link := &s.tables[i].Links[l]; sameName(s.dialect, link.Table, old) {
				link.Table = to
			}
		}
	}
}

// renameColumn renames a field, and all that names it follows.
func (s *schemaState) renameColumn(t *Table, i int, to string, at Place) {
	old := t.Columns[i].Name
	if n := s.columnIndex(t, to); n >= 0 && n != i {
		t.partial(WhyDefinedTwice)
		return
	}
	rename := func(list []string) {
		for i := range list {
			if sameName(s.dialect, list[i], old) {
				list[i] = to
			}
		}
	}
	t.Columns[i].Name, t.Columns[i].At = to, at
	rename(t.Key)
	for x := range t.Indexes {
		rename(t.Indexes[x].Columns)
		t.Indexes[x].Where = s.renameIn(t.Indexes[x].Where, old, to)
	}
	for l := range t.Links {
		rename(t.Links[l].Columns)
	}
	for _, rule := range s.rules[s.fold(t.Name)] {
		rename(rule.columns)
	}
	s.spend(len(s.hand) + len(s.rules[s.fold(t.Name)]) + len(t.Indexes) + len(t.Links))
	for i := range s.tables {
		s.spend(1 + len(s.tables[i].Links))
		for l := range s.tables[i].Links {
			if link := &s.tables[i].Links[l]; sameName(s.dialect, link.Table, t.Name) {
				rename(link.To)
			}
		}
	}
	for h := range s.hand {
		if hand := &s.hand[h]; hand.Column != "" && sameName(s.dialect, hand.Table, t.Name) && sameName(s.dialect, hand.Column, old) {
			hand.Column = to
		}
	}
}

// renameIn renames a field in the text of a condition.
func (s *schemaState) renameIn(sql, old, to string) string {
	if sql == "" {
		return sql
	}
	s.spend(len(sql))
	toks, ok := lexFor(s.dialect, sql)
	if !ok {
		return sql
	}
	var b strings.Builder
	last := 0
	for i, t := range toks {
		if !isName(t) || !sameName(s.dialect, nameOf(s.dialect, t), old) || i+1 < len(toks) && toks[i+1].text == "(" {
			continue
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
	key := s.fold(t.Name)
	s.spend(len(s.rules[key]))
	for i := range s.rules[key] {
		if rule := &s.rules[key][i]; rule.name != "" && sameName(s.dialect, rule.name, old) {
			rule.name = to
			s.freed(t, old)
			if s.taken != nil {
				s.taken[s.nameKey(t, to)] = true
			}
		}
	}
}
