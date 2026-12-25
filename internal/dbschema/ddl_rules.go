package dbschema

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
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
		if s.tired() {
			return
		}
		for c.i == from || !c.done() && !s.atRule(c) {
			c.pass() // DEFERRABLE, ON CONFLICT REPLACE, USING BTREE, COMMENT 'x'
		}
		if add != nil {
			had := len(t.Indexes)
			add(s.at(start, c.toks[c.i-1].end))
			if len(t.Indexes) > had {
				t.Indexes[had].Method = methodOf(c.toks[from:c.i])
			}
		}
	}
}

// methodOf is the method an index is written with, before its fields or after:
// USING gin, FULLTEXT KEY.
func methodOf(toks []token) string {
	method := ""
	for c := (&cursor{toks: toks}); !c.done(); {
		switch {
		case c.see("FULLTEXT"), c.see("SPATIAL"):
			return strings.ToLower(c.next().text)
		case c.see("WHERE"):
			return method
		case c.take("USING"):
			if isName(c.peek()) && !c.see("INDEX") {
				method = strings.ToLower(unquote(c.next().text))
			}
		default:
			c.pass()
		}
	}
	return method
}

// rule reads one rule up to its options and gives back what puts it into the
// table once its end is known.
func (s *schemaState) rule(t *Table, c *cursor, start int, name string, opts tableOptions) func(at Place) {
	switch {
	case c.take("PRIMARY", "KEY"):
		if c.take("USING", "INDEX") {
			return s.ruleOfIndex(t, nameOf(s.dialect, c.next()), name, keyRule)
		}
		columns, _ := s.ruleColumns(t, c)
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
		columns, options := s.ruleColumns(t, c)
		if declared {
			return func(at Place) {
				s.addIndex(t, Index{Name: name, Columns: columns, Options: options, Unique: true, At: at})
			}
		}
		return func(at Place) { s.addUnique(t, columns, name, at) }
	case c.take("FOREIGN", "KEY"):
		columns, _ := s.ruleColumns(t, c)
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
			if len(about) > 1 || s.tired() {
				break
			}
			if !isName(tok) {
				continue
			}
			if col := s.column(t, nameOf(s.dialect, tok)); col != nil && !s.holds(about, col.Name) {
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
		columns, options := s.ruleColumns(t, c)
		return func(at Place) { s.addIndex(t, Index{Name: name, Columns: columns, Options: options, At: at}) }
	}
	return nil
}

// ruleColumns reads the fields a rule is about: (a, b(10), c DESC).
func (s *schemaState) ruleColumns(t *Table, c *cursor) (columns, options []string) {
	for !c.done() && c.peek().text != "(" { // MySQL: a name of the index, USING BTREE
		c.next()
	}
	list, _ := c.group()
	return s.indexColumns(t, list)
}

func (s *schemaState) indexColumns(t *Table, list []token) (columns, options []string) {
	columns = []string{}
	for _, item := range splitCommas(list) {
		if s.tired() {
			t.partial(WhyTooLarge)
			break
		}
		name := s.indexColumn(item)
		if col := s.column(t, name); name != "" && col != nil {
			name = col.Name
		}
		columns = append(columns, name)
		if name != "" {
			options = withOption(options, len(columns), optionOf(item))
		}
	}
	return columns, options
}

// withOption puts what is written after the field before the place n into the
// list of an index, which is made only when there is anything to keep.
func withOption(options []string, n int, option string) []string {
	if option == "" && options == nil {
		return nil
	}
	for len(options) < n {
		options = append(options, "")
	}
	options[n-1] = strings.TrimSpace(options[n-1] + " " + option)
	return options
}

// optionOf is what stands after a field of an index. ASC is how it is anyway.
func optionOf(item []token) string {
	c := &cursor{toks: item}
	if inner, ok := c.group(); ok && c.done() {
		return optionOf(inner)
	} else if !ok {
		c.next()
	}
	return textOf(slices.DeleteFunc(slices.Clone(c.rest()), func(t token) bool { return t.is("ASC") }))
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
		for i := range s.steps(len(columns)) {
			if col := s.column(t, columns[i]); col != nil {
				col.NotNull = true
			}
		}
	}
	if !rowid {
		s.addImplicit(t, columns, at)
	}
	s.keepName(t, name, "pkey", keyRule, columns)
}

func (s *schemaState) addUnique(t *Table, columns []string, name string, at Place) {
	s.addImplicit(t, columns, at)
	s.keepName(t, name, "key", uniqueRule, columns)
}

// addImplicit adds the index a rule brings. Two rules about the same fields
// share one.
func (s *schemaState) addImplicit(t *Table, columns []string, at Place) {
	s.spend(len(t.Indexes))
	for _, x := range t.Indexes {
		if x.Implicit && s.equal(x.Columns, columns) {
			return
		}
	}
	t.Indexes = append(t.Indexes, Index{Columns: slices.Clone(columns), Unique: true, Implicit: true, At: at})
}

// addLink adds a link and its name. The links of a table and the names of its
// links stand in one order: that is how a name finds its link.
func (s *schemaState) addLink(t *Table, l Link, name string) {
	t.Links = append(t.Links, l)
	s.keepName(t, name, "fkey", linkRule, l.Columns)
}

// addIndex adds an index under a name that is free, and says whether it did.
func (s *schemaState) addIndex(t *Table, x Index) bool {
	if x.Name == "" {
		if s.dialect == Postgres {
			x.Name = s.freeName(t, x.Columns, "idx")
		} else {
			x.Name = s.freeKey(t, x.Columns)
		}
	}
	if s.index(t, x.Name) >= 0 {
		return false
	}
	s.names()
	// In MySQL two tables may each have an index of one name, and it may be
	// MySQL as long as the dialect is not known. In PostgreSQL two schemas may.
	key := s.nameKey(t, x.Name)
	if s.indexed[key] && (s.dialect == SQLite || s.dialect == Postgres) {
		return false
	}
	s.touch(t.Name)
	t.Indexes = append(t.Indexes, x)
	s.indexed[key], s.taken[key] = true, true
	return true
}

// names makes the sets of names there are, unless they are there already.
func (s *schemaState) names() {
	if s.taken != nil {
		return
	}
	s.taken, s.indexed, s.suffix = map[string]bool{}, map[string]bool{}, map[string]int{}
	for i := range s.steps(len(s.tables)) {
		t := &s.tables[i]
		rules := s.rules[s.fold(t.Name)]
		for x := range s.steps(len(t.Indexes)) {
			if name := t.Indexes[x].Name; name != "" {
				key := s.nameKey(t, name)
				s.indexed[key], s.taken[key] = true, true
			}
		}
		for r := range s.steps(len(rules)) {
			if name := rules[r].name; name != "" {
				s.taken[s.nameKey(t, name)] = true
			}
		}
	}
}

// forgetNames is called when the names have to be gathered again.
func (s *schemaState) forgetNames() { s.taken, s.indexed, s.suffix = nil, nil, nil }

// freed is called when a name of the table is no longer there.
func (s *schemaState) freed(t *Table, name string) {
	if s.taken == nil || name == "" {
		return
	}
	key := s.nameKey(t, name)
	delete(s.taken, key)
	delete(s.indexed, key)
	if len(s.suffix) > 0 {
		s.suffix = map[string]int{} // clear would go over all it ever held
	}
}

// nameKey is a name in the schema of its table.
func (s *schemaState) nameKey(t *Table, name string) string {
	schema := ""
	if s.dialect == Postgres {
		schema, _ = cutSchema(t.Name)
	}
	s.spend(len(schema) + len(name))
	return s.fold(schema) + "\x00\x00" + s.fold(name)
}

// keepName keeps the name a rule can be dropped by: the author's, or the one
// the database makes up. One without a name is kept too: it goes with its fields.
func (s *schemaState) keepName(t *Table, name, suffix string, kind constraintKind, columns []string) {
	key := s.fold(t.Name)
	switch {
	case name != "":
	case s.dialect == Postgres && kind == keyRule:
		name = s.freeName(t, nil, suffix)
	case s.dialect == Postgres:
		name = s.freeName(t, columns, suffix)
	case s.dialect == MySQL && kind == linkRule:
		last := 0 // the highest number there is, not how many there are
		rules := s.rules[key]
		for i := range s.steps(len(rules)) {
			s.spend(len(rules[i].name) / 32)
			if _, number, ok := strings.Cut(rules[i].name, "_ibfk_"); ok {
				if n, err := strconv.Atoi(number); err == nil {
					last = max(last, n)
				}
			}
		}
		s.spend(len(t.Name))
		name = t.Name + "_ibfk_" + strconv.Itoa(last+1)
	case s.dialect == MySQL && kind == uniqueRule:
		name = s.freeKey(t, columns)
	}
	s.rules[key] = append(s.rules[key], constraint{name: name, kind: kind, columns: slices.Clone(columns)})
	if s.taken != nil && name != "" {
		s.taken[s.nameKey(t, name)] = true
	}
}

// freeName is the name PostgreSQL gives: the table, the fields and what it is.
func (s *schemaState) freeName(t *Table, columns []string, suffix string) string {
	_, name := cutSchema(t.Name)
	s.spend(len(t.Name) / 8)
	table, fields := cut(unquote(name), maxName), ""
	for i, c := range columns {
		if len(fields) > maxName {
			break // no more of it can show
		}
		if c == "" {
			c = "expr"
		}
		if i > 0 {
			fields += "_"
		}
		fields += cut(unquote(c), maxName)
	}
	free := func(label string) string {
		return nameOf(Postgres, token{kind: quoted, text: `"` + strings.ReplaceAll(madeName(table, fields, label), `"`, `""`) + `"`})
	}
	s.names()
	name = free(suffix)
	key := s.nameKey(t, name)
	n := s.suffix[key]
	for ; s.spend(1); n++ {
		if n > 0 {
			name = free(suffix + strconv.Itoa(n))
		}
		if !s.taken[s.nameKey(t, name)] {
			break
		}
	}
	s.suffix[key] = n
	return name
}

// maxName is how long a name of PostgreSQL is, in bytes.
const maxName = 63

// madeName puts a name together as PostgreSQL does. One that is too long loses
// letters of the table or of the fields, whichever has more; the label stays.
func madeName(table, fields, label string) string {
	room := maxName - len(label) - 1
	if fields != "" {
		room--
	}
	t, f := len(table), len(fields)
	for t+f > room {
		if t > f {
			t--
		} else {
			f--
		}
	}
	name := cut(table, t)
	if fields != "" {
		name += "_" + cut(fields, f)
	}
	return name + "_" + label
}

// cut is no more than n bytes of a text, and no part of a letter.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// freeKey is the name MySQL gives a key: its first field's, with a number when
// the table has a key of that name. A UNIQUE is one of them.
func (s *schemaState) freeKey(t *Table, columns []string) string {
	if len(columns) == 0 {
		return ""
	}
	base := columns[0]
	if base == "" {
		base = "functional_index"
	}
	const keyCost = 8 // of a set made anew for every key
	taken := map[string]bool{"primary": true}
	for i := range s.steps(len(t.Indexes)) {
		s.spend(keyCost)
		taken[s.fold(t.Indexes[i].Name)] = true
	}
	rules := s.rules[s.fold(t.Name)]
	for i := range s.steps(len(rules)) {
		if rules[i].kind == uniqueRule {
			s.spend(keyCost)
			taken[s.fold(rules[i].name)] = true
		}
	}
	name := base
	for n := 2; taken[s.fold(name)] && s.spend(1+len(base)); n++ {
		name = base + "_" + strconv.Itoa(n)
	}
	return name
}

func (s *schemaState) createIndex(c *cursor) {
	x := Index{At: s.at(c.toks[0].start, c.toks[len(c.toks)-1].end)}
	x.Method = methodOf(c.toks)
	for !c.done() && !c.take("INDEX") {
		if c.next().is("UNIQUE") {
			x.Unique = true
		}
	}
	c.take("CONCURRENTLY")
	c.take("IF", "NOT", "EXISTS")
	if !c.see("ON") {
		if name, ok := s.name(c); ok {
			x.Name = name.plain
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
			s.missTable(name, c, false)
		}
		return
	}
	if s.open {
		t.partial(WhyUnclosed)
	}
	from := c.i
	x.Columns, x.Options = s.ruleColumns(t, c)
	about := []token{}
	if slices.Contains(x.Columns, "") {
		about = append(about, c.toks[from:c.i]...)
	}
	for !c.done() {
		if c.take("INCLUDE") {
			from := c.i
			c.group()
			x.Options = withOption(x.Options, len(x.Columns), "INCLUDE "+textOf(c.toks[from:c.i]))
			continue
		}
		if c.take("WHERE") {
			about = append(about, c.toks[c.i:]...)
			x.Partial = true
			x.Where = textOf(c.rest())
			break
		}
		c.pass()
	}
	if s.addIndex(t, x) && len(about) > 0 {
		s.keepName(t, t.Indexes[len(t.Indexes)-1].Name, "", indexRule, s.columnsIn(t, about))
	}
}

// columnsIn is the fields of the table an expression names.
func (s *schemaState) columnsIn(t *Table, toks []token) []string {
	var out []string
	for i, tok := range toks {
		if !isName(tok) || i+1 < len(toks) && toks[i+1].text == "(" {
			continue
		}
		if s.tired() {
			t.partial(WhyTooLarge)
			break
		}
		if col := s.column(t, nameOf(s.dialect, tok)); col != nil && !s.holds(out, col.Name) {
			out = append(out, col.Name)
		}
	}
	return out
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
		s.forgetNames()
		x := &t.Indexes[i]
		x.Implicit, x.Unique = true, true
		if name == "" {
			name = x.Name
		}
		x.Name = ""
		if kind == keyRule {
			t.Key = slices.Clone(x.Columns)
			for i := range s.steps(len(t.Key)) {
				if col := s.column(t, t.Key[i]); col != nil {
					col.NotNull = true
				}
			}
		}
		s.keepName(t, name, "", kind, x.Columns)
	}
}
