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
		tables, last := s.indexOwners(old.text)
		for _, t := range tables {
			s.renameIndex(t, last, nameOf(s.dialect, c.peek()))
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
	c.sign("*")
	for _, item := range splitCommas(c.rest()) {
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
	named := func(drop func(name string) bool) {
		ifThere := c.take("IF", "EXISTS")
		if name := c.next(); (!isName(name) || !drop(nameOf(s.dialect, name))) && !ifThere {
			t.partial(WhyUnknownStatement)
		}
	}
	switch {
	case c.see("PARTITION"):
	case c.take("PRIMARY", "KEY"):
		s.dropRule(t, func(k constraint) bool { return k.kind == keyRule })
	case c.take("FOREIGN", "KEY"):
		named(func(name string) bool {
			return s.dropRule(t, func(k constraint) bool { return k.kind == linkRule && sameName(s.dialect, k.name, name) })
		})
	case c.take("CONSTRAINT"), c.see("CHECK") && isName(c.ahead(1)) && c.take("CHECK"):
		named(func(name string) bool {
			return s.dropRule(t, func(k constraint) bool { return sameName(s.dialect, k.name, name) }) || s.dropIndex(t, name)
		})
	case (c.see("INDEX") || c.see("KEY")) && isName(c.ahead(1)):
		c.next()
		c.take("IF", "EXISTS")
		s.dropIndex(t, nameOf(s.dialect, c.next()))
	default:
		c.take("COLUMN")
		ifThere := c.take("IF", "EXISTS")
		if name := c.next(); !isName(name) {
			t.partial(WhyUnknownStatement)
		} else if i := s.columnIndex(t, nameOf(s.dialect, name)); i >= 0 {
			s.dropColumn(t, i)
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
		for i := range s.names {
			if k := &s.names[i]; sameName(s.dialect, k.table, t.Name) && sameName(s.dialect, k.name, old) {
				k.name = nameOf(s.dialect, c.peek())
			}
		}
	case c.take("TO"), c.take("AS"), len(c.toks) == c.i+1:
		if name, ok := s.name(c); ok {
			if schema, _ := cutSchema(t.Name); schema != "" && s.dialect == Postgres {
				name.text = schema + "." + name.text
			}
			s.renameTable(t, name.text, s.at(name.start, name.end))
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
			if !s.forget(name.text, "temp") && !name.temp {
				s.dropTable(name.text, cascade)
			}
		})
	case c.take("INDEX"):
		c.take("CONCURRENTLY")
		s.eachName(c, func(name sqlName, _ bool) {
			var on *Table
			if c.take("ON") { // MySQL
				if n, ok := s.name(c); ok {
					on = s.table(n.text)
				}
			}
			tables, last := s.indexOwners(name.text)
			for _, t := range tables {
				if on == nil || on == t {
					s.dropIndex(t, last)
				}
			}
		})
	case c.take("VIEW"), c.take("MATERIALIZED", "VIEW"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.text, "view") })
	case c.take("TRIGGER"):
		s.eachName(c, func(name sqlName, _ bool) { s.forget(name.text, "trigger") })
	case !c.peek().in(harmlessThings):
		s.unknown(c.toks)
	}
}

// eachName goes through the names of a DROP.
func (s *schemaState) eachName(c *cursor, f func(name sqlName, cascade bool)) {
	c.take("IF", "EXISTS")
	cascade := slices.ContainsFunc(c.toks, func(t token) bool { return t.is("CASCADE") })
	for {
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
	gone := func(other string) bool { return sameName(s.dialect, other, name) }
	s.tables = slices.DeleteFunc(s.tables, func(t Table) bool { return gone(t.Name) })
	s.names = slices.DeleteFunc(s.names, func(k constraint) bool { return gone(k.table) })
	if s.dialect != Postgres || !cascade {
		// The links to it stay: a table made again under its name takes them over.
		return
	}
	for i := range s.tables {
		t := &s.tables[i]
		for _, l := range slices.Clone(t.Links) {
			if gone(l.Table) {
				s.dropLink(t, l.Columns)
			}
		}
	}
}

// dropLink drops the link of these fields and its name.
func (s *schemaState) dropLink(t *Table, columns []string) {
	s.dropRule(t, func(k constraint) bool { return k.kind == linkRule && slices.Equal(k.columns, columns) })
}

// dropRule drops the first rule of the table that fits, and what it brought.
func (s *schemaState) dropRule(t *Table, fits func(constraint) bool) bool {
	i := slices.IndexFunc(s.names, func(k constraint) bool { return sameName(s.dialect, k.table, t.Name) && fits(k) })
	if i < 0 {
		return false
	}
	rule := s.names[i]
	s.names = slices.Delete(s.names, i, i+1)
	switch rule.kind {
	case linkRule:
		if l := slices.IndexFunc(t.Links, func(l Link) bool { return slices.Equal(l.Columns, rule.columns) }); l >= 0 {
			t.Links = slices.Delete(t.Links, l, l+1)
		}
	case keyRule, uniqueRule:
		if rule.kind == keyRule {
			t.Key = nil
		}
		shared := slices.ContainsFunc(s.names, func(k constraint) bool {
			return (k.kind == keyRule || k.kind == uniqueRule) && sameName(s.dialect, k.table, t.Name) && slices.Equal(k.columns, rule.columns)
		})
		if !shared {
			t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return x.Implicit && slices.Equal(x.Columns, rule.columns) })
		}
	}
	return true
}

// indexOwners gives the tables an index of this name may belong to, and the
// name without its schema. In PostgreSQL an index lives in the schema of its
// table; a plain name is looked for among the plain tables first.
func (s *schemaState) indexOwners(name string) (tables []*Table, last string) {
	last = name
	if s.dialect == Postgres {
		_, last = cutSchema(name)
	}
	var others []*Table
	for i := range s.tables {
		t := &s.tables[i]
		if s.dialect != Postgres || s.sameSchema(t.Name, name) {
			tables = append(tables, t)
		} else {
			others = append(others, t)
		}
	}
	if last == name && !slices.ContainsFunc(tables, func(t *Table) bool { return s.index(t, last) >= 0 }) {
		tables = append(tables, others...) // the search path is not known
	}
	return tables, last
}

func (s *schemaState) sameSchema(a, b string) bool {
	a, _ = cutSchema(a)
	b, _ = cutSchema(b)
	return sameName(s.dialect, a, b)
}

// dropIndex drops an index by its name. One that is not known changes nothing
// in the model.
func (s *schemaState) dropIndex(t *Table, name string) bool {
	if i := s.index(t, name); i >= 0 {
		t.Indexes = slices.Delete(t.Indexes, i, i+1)
		return true
	}
	// In MySQL a UNIQUE is dropped as the index it is.
	return s.dialect == MySQL && s.dropRule(t, func(k constraint) bool { return k.kind == uniqueRule && sameName(s.dialect, k.name, name) })
}

// dropColumn drops a field with what is made of it. MySQL only takes it out of
// an index of several fields; the others drop the index.
func (s *schemaState) dropColumn(t *Table, i int) {
	name := t.Columns[i].Name
	is := func(c string) bool { return c == name }
	t.Columns = slices.Delete(t.Columns, i, i+1)
	if s.dialect == MySQL {
		t.Key = without(t.Key, name)
		for x := range t.Indexes {
			t.Indexes[x].Columns = without(t.Indexes[x].Columns, name)
		}
		for k := range s.names {
			if r := &s.names[k]; r.kind != linkRule && sameName(s.dialect, r.table, t.Name) {
				r.columns = without(r.columns, name)
			}
		}
		t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return len(x.Columns) == 0 })
	}
	for s.dropRule(t, func(k constraint) bool { return slices.ContainsFunc(k.columns, is) }) {
	}
	if slices.ContainsFunc(t.Key, is) {
		t.Key = nil
	}
	t.Indexes = slices.DeleteFunc(t.Indexes, func(x Index) bool { return slices.ContainsFunc(x.Columns, is) })
	t.Links = slices.DeleteFunc(t.Links, func(l Link) bool { return slices.ContainsFunc(l.Columns, is) })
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
		s.renameTable(t, to.text, s.at(to.start, to.end))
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
	for i := range s.names {
		if sameName(s.dialect, s.names[i].table, old) {
			s.names[i].table = to
		}
	}
	for i := range s.hand {
		if s.hand[i].Table != "" && sameName(s.dialect, s.hand[i].Table, old) {
			s.hand[i].Table = to
		}
	}
	for i := range s.tables {
		if s.legacyRename && &s.tables[i] != t {
			continue
		}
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
	for k := range s.names {
		if sameName(s.dialect, s.names[k].table, t.Name) {
			rename(s.names[k].columns)
		}
	}
	for i := range s.tables {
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
	toks, ok := lex(sql)
	if !ok || sql == "" {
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
		return
	}
	for i := range s.names {
		k := &s.names[i]
		if (k.kind == keyRule || k.kind == uniqueRule) && sameName(s.dialect, k.table, t.Name) && sameName(s.dialect, k.name, old) {
			k.name = to
		}
	}
}
