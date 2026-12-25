package dbschema

import (
	"slices"
	"strconv"
	"strings"
)

// atRule tells a rule of the table from a field. KEY and INDEX begin a rule
// only in MySQL, and are also usual names: a rule has names in its brackets,
// where the type of a field called key has a number.
func (s *schemaState) atRule(c *cursor) bool {
	return c.see("CONSTRAINT") || c.see("PRIMARY", "KEY") || c.see("FOREIGN", "KEY") || c.see("UNIQUE") ||
		c.see("CHECK") && c.at(1, "(") || c.see("EXCLUDE") && (c.at(1, "(") || c.at(1, "USING")) || s.atIndexRule(c)
}

func (s *schemaState) atIndexRule(c *cursor) bool {
	if s.dialect == Postgres || s.dialect == SQLite {
		return false
	}
	look := *c
	special := look.take("FULLTEXT") || look.take("SPATIAL")
	if !look.take("KEY") && !look.take("INDEX") && !special {
		return false
	}
	if isName(look.peek()) && !look.see("USING") {
		look.next()
	}
	if look.take("USING") {
		look.next()
	}
	list, ok := look.group()
	return ok && len(list) > 0 && (isName(list[0]) && !list[0].is("MAX") || list[0].text == "(")
}

// addRules reads the rules of a table. SQLite lets several follow one another
// without a comma.
func (s *schemaState) addRules(t *Table, c *cursor, opts tableOptions) {
	for !c.done() {
		from, start := c.i, c.peek().start
		name := ""
		if c.take("CONSTRAINT") && isName(c.peek()) && !c.see("PRIMARY", "KEY") && !c.see("FOREIGN", "KEY") &&
			!c.see("UNIQUE") && !(c.see("CHECK") && c.at(1, "(")) {
			name = nameOf(s.dialect, c.next())
		}
		add := s.rule(t, c, start, name, opts)
		for c.i == from || !c.done() && !s.atRule(c) {
			c.pass() // DEFERRABLE, ON CONFLICT REPLACE, USING BTREE, COMMENT 'x'
		}
		if add != nil {
			add(s.at(start, c.toks[c.i-1].end))
		}
	}
}

// rule reads one rule up to its options and gives back what puts it into the
// table once its end is known.
func (s *schemaState) rule(t *Table, c *cursor, start int, name string, opts tableOptions) func(at Place) {
	switch {
	case c.take("PRIMARY", "KEY"):
		if c.take("USING", "INDEX") {
			return s.ruleOfIndex(t, nameOf(s.dialect, c.next()), name, keyRule)
		}
		columns := s.ruleColumns(t, c)
		return func(at Place) { s.addKey(t, columns, name, at, false, opts) }
	case c.take("UNIQUE"):
		if c.take("USING", "INDEX") {
			return s.ruleOfIndex(t, nameOf(s.dialect, c.next()), name, uniqueRule)
		}
		declared := c.take("KEY") || c.take("INDEX")
		if c.take("NULLS") {
			c.take("NOT")
			c.take("DISTINCT")
		}
		if isName(c.peek()) && !c.see("USING") {
			declared = true
			name = nameOf(s.dialect, c.next())
		}
		columns := s.ruleColumns(t, c)
		if declared {
			return func(at Place) { s.addIndex(t, Index{Name: name, Columns: columns, Unique: true, At: at}) }
		}
		return func(at Place) { s.addUnique(t, columns, name, at) }
	case c.take("FOREIGN", "KEY"):
		columns := s.ruleColumns(t, c)
		if !c.take("REFERENCES") {
			t.partial(WhyUnknownStatement)
			return nil
		}
		l := s.link(c, columns, start)
		return func(at Place) {
			l.At = at
			s.addLink(t, l, name)
		}
	case c.take("CHECK"), c.take("EXCLUDE"):
		// PostgreSQL names a CHECK after its field when it is about one.
		var about []string
		list, _ := c.group()
		for _, tok := range list {
			if col := s.column(t, nameOf(s.dialect, tok)); isName(tok) && col != nil && !slices.Contains(about, col.Name) {
				about = append(about, col.Name)
			}
		}
		if len(about) > 1 {
			about = nil
		}
		return func(Place) { s.keepName(t, name, "check", otherRule, about) }
	case c.take("NOT", "NULL"):
		if col := s.column(t, nameOf(s.dialect, c.next())); col != nil {
			return func(Place) {
				col.NotNull = true
				s.keepName(t, name, "not_null", otherRule, []string{col.Name})
			}
		}
	case s.atIndexRule(c):
		if c.take("FULLTEXT") || c.take("SPATIAL") {
			_ = c.take("KEY") || c.take("INDEX")
		} else {
			c.next()
		}
		if isName(c.peek()) && !c.see("USING") {
			name = nameOf(s.dialect, c.next())
		}
		columns := s.ruleColumns(t, c)
		return func(at Place) { s.addIndex(t, Index{Name: name, Columns: columns, At: at}) }
	}
	return nil
}

// ruleColumns reads the fields a rule is about: (a, b(10), c DESC).
func (s *schemaState) ruleColumns(t *Table, c *cursor) []string {
	for !c.done() && c.peek().text != "(" { // MySQL: a name of the index, USING BTREE
		c.next()
	}
	list, _ := c.group()
	return s.indexColumns(t, list)
}

func (s *schemaState) indexColumns(t *Table, list []token) []string {
	columns := []string{}
	for _, item := range splitCommas(list) {
		name := s.indexColumn(item)
		if col := s.column(t, name); name != "" && col != nil {
			name = col.Name
		}
		columns = append(columns, name)
	}
	return columns
}

var expressionWords = wordSet("IS IN LIKE ILIKE GLOB NOT AND OR BETWEEN WHEN DIV MOD ISNULL NOTNULL REGEXP AT")

// indexColumn is the field an index has at this place, or "" for an expression.
func (s *schemaState) indexColumn(item []token) string {
	c := &cursor{toks: item}
	if inner, ok := c.group(); ok {
		if !c.done() && c.peek().kind != word {
			return ""
		}
		if len(inner) == 1 {
			return s.indexColumn(inner)
		}
		return ""
	}
	first := c.next()
	if !isName(first) && (first.kind != text || s.dialect != SQLite) || first.is("CASE") || first.is("NOT") {
		return ""
	}
	if s.dialect == MySQL || s.dialect == "" {
		if length, ok := c.group(); ok && (len(length) != 1 || length[0].kind != number) { // b(10)
			return ""
		}
	}
	// What may follow a field is a word: DESC, COLLATE x, a class of operators.
	if !c.done() && c.peek().kind != word || c.peek().in(expressionWords) {
		return ""
	}
	return nameOf(s.dialect, first)
}

// link reads what follows REFERENCES.
func (s *schemaState) link(c *cursor, columns []string, start int) Link {
	l := Link{Columns: columns, To: []string{}}
	if name, ok := s.name(c); ok {
		l.Table = name.text
	}
	if list, ok := c.group(); ok {
		for _, item := range splitCommas(list) {
			if len(item) > 0 {
				l.To = append(l.To, nameOf(s.dialect, item[0]))
			}
		}
	}
	for {
		switch {
		case c.take("ON", "DELETE"):
			l.OnDelete = linkAction(c)
			continue
		case c.take("ON", "UPDATE"):
			l.OnUpdate = linkAction(c)
			continue
		case c.take("MATCH"), c.take("INITIALLY"):
			c.next()
			continue
		case c.take("DEFERRABLE"), c.take("NOT", "DEFERRABLE"), c.take("NOT", "VALID"):
			continue
		}
		break
	}
	l.At = s.at(start, c.toks[c.i-1].end)
	return l
}

func linkAction(c *cursor) string {
	for _, action := range [][]string{{"CASCADE"}, {"RESTRICT"}, {"NO", "ACTION"}, {"SET", "NULL"}, {"SET", "DEFAULT"}} {
		if c.take(action...) {
			if action[0] == "SET" {
				c.group() // PostgreSQL: which of the fields
			}
			return strings.Join(action, " ")
		}
	}
	return ""
}

func (s *schemaState) addKey(t *Table, columns []string, name string, at Place, descends bool, opts tableOptions) {
	t.Key = columns
	// In SQLite a key of one INTEGER field is the row's own number: the table
	// is its index. Written "INTEGER PRIMARY KEY DESC" it is not, by an old
	// mistake SQLite keeps.
	rowid := false
	if s.dialect == SQLite && !opts.withoutRowid && !descends && len(columns) == 1 {
		col := s.column(t, columns[0])
		rowid = col != nil && strings.EqualFold(col.Type, "INTEGER")
	}
	// SQLite lets a key be empty, except in these tables.
	if s.dialect != SQLite || opts.withoutRowid || opts.strict && !rowid {
		for _, c := range columns {
			if col := s.column(t, c); col != nil {
				col.NotNull = true
			}
		}
	}
	if !rowid {
		addImplicit(t, columns, at)
	}
	s.keepName(t, name, "pkey", keyRule, columns)
}

func (s *schemaState) addUnique(t *Table, columns []string, name string, at Place) {
	addImplicit(t, columns, at)
	s.keepName(t, name, "key", uniqueRule, columns)
}

// addImplicit adds the index a rule brings. Two rules about the same fields
// share one.
func addImplicit(t *Table, columns []string, at Place) {
	for _, x := range t.Indexes {
		if x.Implicit && slices.Equal(x.Columns, columns) {
			return
		}
	}
	t.Indexes = append(t.Indexes, Index{Columns: slices.Clone(columns), Unique: true, Implicit: true, At: at})
}

func (s *schemaState) addLink(t *Table, l Link, name string) {
	t.Links = append(t.Links, l)
	s.keepName(t, name, "fkey", linkRule, l.Columns)
}

func (s *schemaState) addIndex(t *Table, x Index) {
	if x.Name == "" && s.dialect == Postgres {
		x.Name = s.freeName(t, x.Columns, "idx")
	}
	if x.Name == "" && len(x.Columns) > 0 {
		x.Name = x.Columns[0] // MySQL's way
	}
	for i := range s.tables {
		other := &s.tables[i]
		// In MySQL two tables may each have an index of one name, in
		// PostgreSQL two schemas.
		if s.dialect == MySQL && other.Name != t.Name || s.dialect == Postgres && !s.sameSchema(other.Name, t.Name) {
			continue
		}
		if s.index(other, x.Name) >= 0 {
			return
		}
	}
	t.Indexes = append(t.Indexes, x)
}

// keepName keeps the name a rule can be dropped by: the author's, or the one
// the database makes up. One without a name is kept too: it goes with its fields.
func (s *schemaState) keepName(t *Table, name, suffix string, kind constraintKind, columns []string) {
	switch {
	case name != "":
	case s.dialect == Postgres && kind == keyRule:
		name = s.freeName(t, nil, suffix)
	case s.dialect == Postgres:
		name = s.freeName(t, columns, suffix)
	case s.dialect == MySQL && kind == linkRule:
		n := 1
		for _, k := range s.names {
			if k.kind == linkRule && sameName(s.dialect, k.table, t.Name) {
				n++
			}
		}
		name = t.Name + "_ibfk_" + strconv.Itoa(n)
	case s.dialect == MySQL && kind == uniqueRule && len(columns) > 0:
		name = columns[0]
	}
	s.names = append(s.names, constraint{table: t.Name, name: name, kind: kind, columns: slices.Clone(columns)})
}

// freeName is the name PostgreSQL gives: the table, the fields and what it is.
func (s *schemaState) freeName(t *Table, columns []string, suffix string) string {
	name := t.Name
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	parts := []string{unquote(name)}
	for _, c := range columns {
		if c == "" {
			c = "expr"
		}
		parts = append(parts, unquote(c))
	}
	base := strings.Join(append(parts, suffix), "_")
	name = base
	for n := 1; s.nameTaken(name); n++ {
		name = base + strconv.Itoa(n)
	}
	return nameOf(Postgres, token{kind: quoted, text: `"` + strings.ReplaceAll(name, `"`, `""`) + `"`})
}

func (s *schemaState) nameTaken(name string) bool {
	quotedName := `"` + name + `"`
	for _, k := range s.names {
		if sameName(s.dialect, k.name, quotedName) {
			return true
		}
	}
	for i := range s.tables {
		if s.index(&s.tables[i], quotedName) >= 0 {
			return true
		}
	}
	return false
}

func (s *schemaState) createIndex(c *cursor) {
	x := Index{At: s.at(c.toks[0].start, c.toks[len(c.toks)-1].end)}
	for !c.done() && !c.take("INDEX") {
		if c.next().is("UNIQUE") {
			x.Unique = true
		}
	}
	c.take("CONCURRENTLY")
	c.take("IF", "NOT", "EXISTS")
	if !c.see("ON") {
		if name, ok := s.name(c); ok {
			x.Name = name.text
		}
	}
	for !c.done() && !c.take("ON") { // MySQL: USING BTREE
		c.next()
	}
	c.take("ONLY")
	name, ok := s.name(c)
	if !ok {
		s.partial(WhyUnknownStatement)
		return
	}
	t := s.table(name.text)
	if t == nil {
		if !name.temp && !s.isAside(name.text) {
			s.partial(WhyUnknownTable)
		}
		return
	}
	x.Columns = s.ruleColumns(t, c)
	for !c.done() {
		if c.take("WHERE") {
			x.Partial = true
			x.Where = textOf(c.rest())
			break
		}
		c.pass()
	}
	s.addIndex(t, x)
}

// ruleOfIndex makes an index that is there the one of a rule: ADD CONSTRAINT x
// UNIQUE USING INDEX y.
func (s *schemaState) ruleOfIndex(t *Table, index, name string, kind constraintKind) func(Place) {
	i := s.index(t, index)
	if i < 0 {
		t.partial(WhyUnknownStatement)
		return nil
	}
	return func(Place) {
		x := &t.Indexes[i]
		x.Implicit, x.Unique = true, true
		if name == "" {
			name = x.Name
		}
		x.Name = ""
		if kind == keyRule {
			t.Key = slices.Clone(x.Columns)
			for _, c := range t.Key {
				if col := s.column(t, c); col != nil {
					col.NotNull = true
				}
			}
		}
		s.keepName(t, name, "", kind, x.Columns)
	}
}
