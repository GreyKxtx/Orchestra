package dbschema

import (
	"slices"
	"strconv"
	"strings"
)

// schemaState is a schema while its statements are read, one after another.
// whole is about the schema: false when a table may be missing from it. What
// is not known of one table is said by the table.
type schemaState struct {
	tables  []Table
	dialect string
	whole   bool
	why     string
	hand    []Hand // views and triggers, and statements put together in SQL itself

	names []constraint
	aside []aside
	at    func(start, end int) Place // of the statement being read
	// legacyRename is SQLite's PRAGMA legacy_alter_table: a renamed table
	// leaves the links to it as they were, and rebuilding a table counts on it.
	legacyRename bool
}

// constraint is a name a table's own rule can be dropped by. The model shows
// none: PostgreSQL and MySQL give one also where the author wrote none.
type constraint struct {
	table, name string
	kind        constraintKind
	columns     []string
}

type constraintKind int

const (
	keyRule constraintKind = iota
	uniqueRule
	linkRule
	otherRule // CHECK, EXCLUDE: the model does not have them
)

// aside is what has a name and is no table of the schema.
type aside struct {
	kind   string // temp | view | trigger
	name   string
	places []Place // what it put into hand
}

func newSchemaState(dialect string) *schemaState {
	return &schemaState{dialect: dialect, whole: true}
}

// These statements change no table's fields, whatever they name.
var harmless = wordSet(`INSERT UPDATE DELETE SELECT WITH VALUES REPLACE MERGE TRUNCATE COPY LOAD
	PRAGMA GRANT REVOKE SET RESET SHOW USE BEGIN START COMMIT END ROLLBACK ABORT SAVEPOINT RELEASE LOCK UNLOCK
	ANALYZE VACUUM REINDEX OPTIMIZE CLUSTER REFRESH EXPLAIN COMMENT CALL EXECUTE PREPARE DEALLOCATE DISCARD
	CHECKPOINT NOTIFY LISTEN UNLISTEN ATTACH DETACH SECURITY REASSIGN FLUSH DELIMITER`)

// Nor do these, made, changed or dropped.
var harmlessThings = wordSet(`FUNCTION PROCEDURE ROUTINE AGGREGATE OPERATOR CAST COLLATION CONVERSION TRANSFORM
	TYPE DOMAIN SEQUENCE SCHEMA DATABASE EXTENSION LANGUAGE POLICY ROLE USER GROUP RULE STATISTICS EVENT SERVER DATA
	PUBLICATION SUBSCRIPTION TABLESPACE TEXT ACCESS DEFAULT SYSTEM LARGE OWNED TRUSTED`)

// Nor do these actions of ALTER TABLE.
var harmlessActions = wordSet(`OWNER ENABLE DISABLE FORCE NO VALIDATE SET RESET REPLICA CLUSTER ATTACH DETACH NOT OF
	ENGINE AUTO_INCREMENT DEFAULT CHARACTER CHARSET COLLATE CONVERT COMMENT ROW_FORMAT KEY_BLOCK_SIZE ALGORITHM LOCK
	ORDER TABLESPACE PARTITION REMOVE COALESCE REORGANIZE EXCHANGE TRUNCATE ANALYZE CHECK OPTIMIZE REBUILD REPAIR
	DISCARD IMPORT STATS_PERSISTENT AVG_ROW_LENGTH MAX_ROWS MIN_ROWS CHECKSUM WITHOUT`)

// The type of a field and its default end where one of these begins.
var columnWords = wordSet(`CONSTRAINT PRIMARY UNIQUE KEY NOT NULL DEFAULT CHECK REFERENCES COLLATE GENERATED AS
	AUTO_INCREMENT AUTOINCREMENT IDENTITY COMMENT ON CHARSET STORED VIRTUAL VISIBLE INVISIBLE STORAGE COMPRESSION SRID
	FIRST AFTER USING DEFERRABLE INITIALLY`)

func wordSet(list string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(list) {
		set[w] = true
	}
	return set
}

// in reports whether the token is one of the keywords.
func (t token) in(set map[string]bool) bool {
	return t.kind == word && set[strings.ToUpper(t.text)]
}

// apply takes one statement in; places are made by at from offsets in sql.
func (s *schemaState) apply(stmt []token, at func(start, end int) Place) {
	c := &cursor{toks: withoutComments(stmt)}
	if c.done() {
		return
	}
	s.at = at
	first := c.peek()
	switch {
	case c.take("CREATE"):
		s.create(c)
	case c.take("ALTER"):
		s.alter(c)
	case c.take("DROP"):
		s.drop(c)
	case c.take("RENAME", "TABLE"), c.take("RENAME", "TABLES"):
		for _, item := range splitCommas(c.rest()) {
			s.renameStatement(&cursor{toks: item})
		}
	case c.take("DO"):
		s.block(c)
	case first.kind == text && len(first.text) > 0 && (first.text[0] == 'D' || first.text[0] == 'd'):
		// What stood between two DELIMITER lines: routines, as a rule.
		line, _, _ := strings.Cut(first.text, "\n")
		s.hidden(inside(first, len(line), 0))
	case c.see("SET"), c.see("PREPARE"):
		s.dynamic(c.toks)
	case c.take("PRAGMA", "legacy_alter_table"):
		if c.sign("=") {
			s.legacyRename = c.see("ON") || c.see("TRUE") || c.see("YES") || c.peek().text == "1"
		}
	case !first.in(harmless):
		s.unknown(c.toks)
	}
}

func (s *schemaState) create(c *cursor) {
	replace := c.take("OR", "REPLACE")
	temp := false
	for {
		switch {
		case c.take("TEMP"), c.take("TEMPORARY"):
			temp = true
			continue
		case c.take("GLOBAL"), c.take("LOCAL"), c.take("UNLOGGED"), c.take("FOREIGN"),
			c.take("RECURSIVE"), c.take("MATERIALIZED"):
			continue
		case c.see("ALGORITHM"), c.see("DEFINER"), c.see("SQL"):
			// CREATE DEFINER = a@b SQL SECURITY INVOKER VIEW …
			for !c.done() && !c.see("VIEW") && !c.see("TRIGGER") && !c.peek().in(harmlessThings) {
				c.next()
			}
			continue
		}
		break
	}
	switch {
	case c.take("TABLE"):
		s.createTable(c, temp, replace)
	case c.take("VIRTUAL", "TABLE"):
		s.createVirtual(c)
	case c.take("VIEW"):
		s.mentions(c, "view", HandView)
	case c.take("TRIGGER"), c.take("CONSTRAINT", "TRIGGER"):
		s.mentions(c, "trigger", HandMention)
	case c.see("UNIQUE"), c.see("INDEX"), c.see("FULLTEXT"), c.see("SPATIAL"):
		s.createIndex(c)
	case c.see("SCHEMA"):
		// It may make its tables in one statement with itself.
		if slices.ContainsFunc(c.toks, func(t token) bool { return t.is("TABLE") }) {
			s.partial(WhyUnknownStatement)
		}
	case !c.peek().in(harmlessThings):
		s.unknown(c.toks)
	}
}

// tableOptions is what stands after the fields and changes how they are read.
type tableOptions struct{ withoutRowid, strict bool }

func (s *schemaState) createTable(c *cursor, temp, replace bool) {
	ifNew := c.take("IF", "NOT", "EXISTS")
	name, ok := s.name(c)
	if !ok {
		s.partial(WhyUnknownStatement)
		return
	}
	if temp || name.temp {
		s.aside = append(s.aside, aside{kind: "temp", name: name.text})
		return
	}
	if replace {
		s.dropTable(name.text, false)
	}
	old := s.table(name.text)
	if old != nil && ifNew {
		return
	}
	// Read on its own first: a table made twice must be compared, not mixed.
	made := &schemaState{dialect: s.dialect, whole: true, at: s.at}
	t := Table{Name: name.text, Columns: []Column{}, Whole: true, At: s.at(name.start, c.toks[len(c.toks)-1].end)}
	list, hasList := c.group()
	tail := c.rest()
	opts := tableOptions{}
	for i := range tail {
		o := cursor{toks: tail, i: i}
		opts.withoutRowid = opts.withoutRowid || o.see("WITHOUT", "ROWID")
		opts.strict = opts.strict || o.see("STRICT")
	}
	made.define(&t, splitCommas(list), opts)
	if copiesFields(tail) {
		t.partial(WhyCopied)
	} else if !hasList {
		t.partial(WhyUnknownStatement)
	}
	if old != nil {
		if !sameColumns(s.dialect, old.Columns, t.Columns) {
			old.partial(WhyDefinedTwice)
		}
		return
	}
	s.tables = append(s.tables, t)
	s.names = append(s.names, made.names...)
}

// copiesFields reports whether a table gets fields from a query or another
// table by what stands beside its list.
func copiesFields(tail []token) bool {
	for c := (&cursor{toks: tail}); !c.done(); {
		if c.see("AS") || c.see("SELECT") || c.see("LIKE") || c.see("INHERITS") || c.see("PARTITION", "OF") || c.i == 0 && c.see("OF") {
			return true
		}
		c.pass()
	}
	return false
}

func sameColumns(dialect string, a, b []Column) bool {
	return slices.EqualFunc(a, b, func(a, b Column) bool { return sameName(dialect, a.Name, b.Name) })
}

// createVirtual reads the fields a virtual table is declared with. Only the
// modules SQLite itself brings declare them so for certain.
func (s *schemaState) createVirtual(c *cursor) {
	ifNew := c.take("IF", "NOT", "EXISTS")
	name, ok := s.name(c)
	if !ok {
		s.partial(WhyUnknownStatement)
		return
	}
	if old := s.table(name.text); old != nil {
		if !ifNew {
			old.partial(WhyDefinedTwice)
		}
		return
	}
	t := Table{Name: name.text, Columns: []Column{}, Virtual: true, Whole: true, At: s.at(name.start, c.toks[len(c.toks)-1].end)}
	c.take("USING")
	module := strings.ToLower(c.next().text)
	if !strings.HasPrefix(module, "fts") && !strings.HasPrefix(module, "rtree") {
		t.partial(WhyUnknownStatement)
	}
	list, _ := c.group()
	for _, item := range splitCommas(list) {
		i := &cursor{toks: item}
		i.sign("+") // a field rtree only keeps
		first := i.next()
		if !isName(first) || i.sign("=") {
			continue
		}
		t.Columns = append(t.Columns, Column{Name: nameOf(s.dialect, first), At: s.at(first.start, item[len(item)-1].end)})
	}
	s.tables = append(s.tables, t)
}

// define reads the list of a table: its fields first, because MySQL lets a
// rule stand before the fields it is about.
func (s *schemaState) define(t *Table, items [][]token, opts tableOptions) {
	var rules []*cursor
	for _, item := range items {
		c := &cursor{toks: item}
		switch {
		case c.done(), c.see("PERIOD", "FOR"):
		case c.see("LIKE"):
			t.partial(WhyCopied)
		case s.atRule(c):
			rules = append(rules, c)
		default:
			s.addColumn(t, s.columnDef(c), opts)
		}
	}
	for _, c := range rules {
		s.addRules(t, c, opts)
	}
}

// columnDef is a field as it is written, before the table takes it.
type columnDef struct {
	column              Column
	read                bool
	key, keyDescends    bool
	unique              bool
	keyName, uniqueName string
	links               []Link
	linkNames, others   []string
	first               bool   // MySQL: put before all
	after               string // MySQL: put after this one
}

func (s *schemaState) columnDef(c *cursor) columnDef {
	var d columnDef
	name := c.next()
	if !isName(name) && (name.kind != text || s.dialect != SQLite) {
		return d
	}
	d.read = true
	d.column.Name = nameOf(s.dialect, name)
	from := c.i
	for !c.done() && !atColumnWord(c) {
		c.pass()
	}
	d.column.Type = textOf(c.toks[from:c.i])
	if isSerial(s.dialect, d.column.Type) {
		d.column.NotNull = true
	}
	end := c.toks[c.i-1].end
	rule := "" // the name a CONSTRAINT gave to what comes next
	for !c.done() {
		start := c.peek().start
		named := rule
		rule = ""
		switch {
		case c.take("CONSTRAINT"):
			rule = nameOf(s.dialect, c.next())
		case c.take("NOT", "NULL"):
			d.column.NotNull = true
		case c.take("PRIMARY", "KEY"), c.take("KEY"):
			d.key, d.keyName = true, named
			d.keyDescends = c.take("DESC")
		case c.take("UNIQUE"):
			d.unique, d.uniqueName = true, named
			c.take("KEY")
		case c.take("DEFAULT"):
			if v := defaultValue(c); v != "" {
				d.column.Default = &v
			}
		case c.take("CHECK"):
			c.group()
			d.others = append(d.others, named)
		case c.take("REFERENCES"):
			d.links = append(d.links, s.link(c, []string{d.column.Name}, start))
			d.linkNames = append(d.linkNames, named)
		case c.take("GENERATED"), c.take("AS"):
			// GENERATED ALWAYS AS (a * 2), GENERATED BY DEFAULT AS IDENTITY, AS (a * 2)
			for c.take("ALWAYS") || c.take("BY", "DEFAULT") || c.take("ON", "NULL") || c.take("AS") {
			}
			if c.take("IDENTITY") {
				d.column.NotNull = true
			} else {
				d.column.Generated = true
			}
			c.group()
		case c.take("ON", "UPDATE"), c.take("ON", "CONFLICT"), c.take("COLLATE"), c.take("COMMENT"):
			c.pass()
		case c.take("FIRST"):
			d.first = true
			continue
		case c.take("AFTER"):
			d.after = nameOf(s.dialect, c.next())
			continue
		default:
			c.pass()
		}
		end = c.toks[c.i-1].end
	}
	d.column.At = s.at(name.start, end)
	return d
}

func atColumnWord(c *cursor) bool {
	return c.peek().in(columnWords) || c.see("CHARACTER", "SET")
}

// defaultValue reads what stands after DEFAULT, as written.
func defaultValue(c *cursor) string {
	from := c.i
	if !c.sign("-") {
		c.sign("+")
	}
	c.pass() // NULL is a value here, and one of the words a value ends at
	for !c.done() && !atColumnWord(c) {
		c.pass()
	}
	return textOf(c.toks[from:c.i])
}

func isSerial(dialect, typ string) bool {
	if dialect != Postgres {
		return false
	}
	switch strings.ToLower(typ) {
	case "serial", "bigserial", "smallserial", "serial4", "serial8", "serial2":
		return true
	}
	return false
}

// addColumn puts a field into its table, with the rules written beside it. A
// field that is there already stays as it is: code that brings old databases
// up to date adds one again and lets the database refuse.
func (s *schemaState) addColumn(t *Table, d columnDef, opts tableOptions) {
	if !d.read {
		t.partial(WhyUnknownStatement)
		return
	}
	if s.column(t, d.column.Name) != nil {
		return
	}
	t.Columns = append(t.Columns, d.column)
	s.move(t, d)
	own := []string{d.column.Name}
	if d.key {
		s.addKey(t, own, d.keyName, d.column.At, d.keyDescends, opts)
	}
	if d.unique {
		s.addUnique(t, own, d.uniqueName, d.column.At)
	}
	for i, l := range d.links {
		s.addLink(t, l, d.linkNames[i])
	}
	for _, name := range d.others {
		s.keepName(t, name, "check", otherRule, own)
	}
}

// move puts a field where MySQL's FIRST or AFTER asks.
func (s *schemaState) move(t *Table, d columnDef) {
	if !d.first && d.after == "" {
		return
	}
	from := s.columnIndex(t, d.column.Name)
	col := t.Columns[from]
	t.Columns = slices.Delete(t.Columns, from, from+1)
	to := 0
	if !d.first {
		if to = s.columnIndex(t, d.after) + 1; to == 0 {
			to = from
		}
	}
	t.Columns = slices.Insert(t.Columns, to, col)
}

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

// block reads DO $$ … $$ of PostgreSQL. One that only runs its statements, or
// runs them and passes over "it is there already", is read as they are; one
// that decides whether to run them leaves what they change unknown.
func (s *schemaState) block(c *cursor) {
	for !c.done() && c.peek().kind != text {
		c.next()
	}
	if c.done() {
		return
	}
	t := c.next()
	before, after := quotesOf(t)
	toks := inside(t, before, after)
	decides := wordSet("DECLARE IF CASE LOOP FOR FOREACH WHILE EXECUTE RETURN")
	// A block inside may fail alone, and its END is not the end of this one.
	if len(toks) == 0 || !toks[0].is("BEGIN") || slices.ContainsFunc(toks[1:], func(t token) bool { return t.in(decides) || t.is("BEGIN") }) {
		s.hidden(toks)
		return
	}
	toks = toks[1:]
	for i, t := range toks {
		if t.is("EXCEPTION") || t.is("END") {
			toks = toks[:i]
			break
		}
	}
	at := s.at
	for _, stmt := range split(toks) {
		s.apply(stmt, at)
	}
}

// quotesOf is how long the quotes of a text are, before it and after it.
func quotesOf(t token) (before, after int) {
	switch q := strings.IndexAny(t.text, "'$"); {
	case t.kind == quoted, q < 0:
		return 1, 1
	case t.text[q] == '\'':
		return q + 1, 1 // E'x'
	default:
		tag := strings.IndexByte(t.text[1:], '$') + 2
		return tag, tag
	}
}

// inside is the tokens of a text, with their places in the SQL around it. A
// text that is not closed has none.
func inside(t token, before, after int) []token {
	if len(t.text) < before+after {
		return nil
	}
	toks, _ := lex(t.text[before : len(t.text)-after])
	for i := range toks {
		toks[i].start += t.start + before
		toks[i].end += t.start + before
	}
	return withoutComments(toks)
}

// hidden looks at statements that may run or may not, and says of the tables
// they change that they are not known.
func (s *schemaState) hidden(toks []token) {
	for i := range toks {
		c := &cursor{toks: toks, i: i}
		if atIndexStatement(c) {
			s.hiddenIndex(c)
			continue
		}
		if !c.take("ALTER", "TABLE") && !c.take("CREATE", "TABLE") && !c.take("DROP", "TABLE") && !c.take("RENAME", "TABLE") {
			continue
		}
		_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
		c.take("ONLY")
		name, ok := s.name(c)
		if !ok || name.temp || s.isAside(name.text) {
			continue
		}
		if t := s.table(name.text); t != nil {
			t.partial(WhyDynamicDDL)
		} else {
			s.partial(WhyDynamicDDL)
		}
	}
	s.dynamic(toks)
}

func atIndexStatement(c *cursor) bool {
	return c.see("CREATE", "INDEX") || c.see("CREATE", "UNIQUE", "INDEX") || c.see("DROP", "INDEX")
}

// hiddenIndex says of the table that it may have an index more, or one less.
func (s *schemaState) hiddenIndex(c *cursor) {
	if c.take("DROP", "INDEX") {
		c.take("CONCURRENTLY")
		s.eachName(c, func(name sqlName, _ bool) {
			tables, last := s.indexOwners(name.text)
			for _, t := range tables {
				if s.index(t, last) >= 0 {
					t.partial(WhyDynamicDDL)
				}
			}
		})
		return
	}
	for !c.done() && !c.take("ON") {
		if t := c.next(); t.kind == punct && t.text == ";" {
			return
		}
	}
	c.take("ONLY")
	if name, ok := s.name(c); !ok || name.temp || s.isAside(name.text) {
		return
	} else if t := s.table(name.text); t != nil {
		t.partial(WhyDynamicDDL)
	} else {
		s.partial(WhyDynamicDDL)
	}
}

// dynamic looks for a statement about a table that is itself a text: a
// variable or EXECUTE will run it.
func (s *schemaState) dynamic(toks []token) {
	for _, t := range toks {
		if t.kind != text && t.kind != quoted {
			continue
		}
		before, after := quotesOf(t)
		inner := inside(t, before, after)
		for i := range inner {
			c := &cursor{toks: inner, i: i}
			if c.see("ALTER", "TABLE") || c.see("CREATE", "TABLE") || c.see("DROP", "TABLE") || c.see("RENAME", "TABLE") || atIndexStatement(c) {
				s.partial(WhyDynamicDDL)
				s.hand = append(s.hand, Hand{Reason: HandDynamicDDL, At: s.at(t.start, t.end)})
				break
			}
		}
	}
}

// unknown is a statement that is not read: what it names is not known any more.
func (s *schemaState) unknown(toks []token) {
	for i := range toks {
		c := &cursor{toks: toks, i: i}
		if name, ok := s.name(c); ok {
			if t := s.table(name.text); t != nil {
				t.partial(WhyUnknownStatement)
			}
		}
	}
}

// mentions keeps the places where a view or a trigger names a table and its
// fields: a rename does not reach them.
func (s *schemaState) mentions(c *cursor, kind, reason string) {
	c.take("IF", "NOT", "EXISTS")
	name, ok := s.name(c)
	if !ok {
		return
	}
	s.forget(name.text, kind)
	own := aside{kind: kind, name: name.text}
	type mention struct {
		name       string
		start, end int
	}
	var said []mention
	var tables []*Table
	for !c.done() {
		if !isName(c.peek()) {
			c.next()
			continue
		}
		from := c.i
		if n, ok := s.name(c); ok && s.table(n.text) != nil {
			said = append(said, mention{n.text, n.start, n.end})
		} else {
			// a.b: a may be a table, and b is then its field.
			c.i = from + 1
			said = append(said, mention{nameOf(s.dialect, c.toks[from]), c.toks[from].start, c.toks[from].end})
		}
		if t := s.table(said[len(said)-1].name); t != nil && !slices.Contains(tables, t) {
			tables = append(tables, t)
		}
	}
	for _, m := range said {
		at := s.at(m.start, m.end)
		found := false
		if t := s.table(m.name); t != nil {
			s.hand = append(s.hand, Hand{Table: t.Name, Reason: reason, At: at})
			found = true
		}
		for _, t := range tables {
			if col := s.column(t, m.name); col != nil {
				s.hand = append(s.hand, Hand{Table: t.Name, Column: col.Name, Reason: reason, At: at})
				found = true
			}
		}
		if found {
			own.places = append(own.places, at)
		}
	}
	s.aside = append(s.aside, own)
}

// forget drops a view, a trigger or a temporary table, with its places.
func (s *schemaState) forget(name, kind string) bool {
	i := slices.IndexFunc(s.aside, func(a aside) bool { return a.kind == kind && sameName(s.dialect, a.name, name) })
	if i < 0 {
		return false
	}
	places := s.aside[i].places
	s.aside = slices.Delete(s.aside, i, i+1)
	if len(places) > 0 {
		s.hand = slices.DeleteFunc(s.hand, func(h Hand) bool { return slices.Contains(places, h.At) })
	}
	return true
}

func (s *schemaState) isAside(name string) bool {
	return slices.ContainsFunc(s.aside, func(a aside) bool { return a.kind != "trigger" && sameName(s.dialect, a.name, name) })
}

// partial says that tables may be missing from the schema. The first reason stays.
func (s *schemaState) partial(why string) {
	if s.whole {
		s.whole, s.why = false, why
	}
}

func (t *Table) partial(why string) {
	if t.Whole {
		t.Whole, t.Why = false, why
	}
}

func (s *schemaState) table(name string) *Table {
	for i := range s.tables {
		if sameName(s.dialect, s.tables[i].Name, name) {
			return &s.tables[i]
		}
	}
	return nil
}

func (s *schemaState) columnIndex(t *Table, name string) int {
	return slices.IndexFunc(t.Columns, func(c Column) bool { return sameName(s.dialect, c.Name, name) })
}

func (s *schemaState) column(t *Table, name string) *Column {
	if i := s.columnIndex(t, name); i >= 0 {
		return &t.Columns[i]
	}
	return nil
}

func (s *schemaState) index(t *Table, name string) int {
	return slices.IndexFunc(t.Indexes, func(x Index) bool { return x.Name != "" && sameName(s.dialect, x.Name, name) })
}

// sqlName is a name in SQL, with the schema before it where that means something.
type sqlName struct {
	text       string
	start, end int
	temp       bool // it is in SQLite's or PostgreSQL's schema of temporary things
}

// name reads a name; ok is false, and nothing is passed, where none stands.
func (s *schemaState) name(c *cursor) (sqlName, bool) {
	first := c.peek()
	if !isName(first) && (first.kind != text || s.dialect != SQLite) {
		return sqlName{}, false
	}
	c.next()
	n := sqlName{start: first.start, end: first.end}
	parts := []string{nameOf(s.dialect, first)}
	for c.at(0, ".") && isName(c.ahead(1)) {
		c.next()
		last := c.next()
		parts = append(parts, nameOf(s.dialect, last))
		n.end = last.end
	}
	if len(parts) > 1 {
		switch strings.ToLower(parts[0]) {
		case "public", "main":
			parts = parts[1:]
		case "temp", "pg_temp":
			n.temp = true
			parts = parts[1:]
		}
	}
	n.text = strings.Join(parts, ".")
	return n, true
}

// cutSchema parts a name of the model into its schema and the name itself.
func cutSchema(name string) (schema, last string) {
	in := false
	for i := len(name) - 1; i >= 0; i-- {
		switch {
		case name[i] == '"':
			in = !in
		case name[i] == '.' && !in:
			return name[:i], name[i+1:]
		}
	}
	return "", name
}

func isName(t token) bool { return t.kind == word || t.kind == quoted }

// textOf is the SQL of the tokens, with one space where there was any.
func textOf(toks []token) string {
	var b strings.Builder
	for i, t := range toks {
		if i > 0 && toks[i-1].end < t.start {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

func withoutComments(toks []token) []token {
	if !slices.ContainsFunc(toks, func(t token) bool { return t.kind == comment }) {
		return toks
	}
	out := make([]token, 0, len(toks))
	for _, t := range toks {
		if t.kind != comment {
			out = append(out, t)
		}
	}
	return out
}

// splitCommas parts a list at the commas that stand in no brackets of their own.
func splitCommas(toks []token) [][]token {
	var out [][]token
	depth, start := 0, 0
	for i, t := range toks {
		if t.kind != punct {
			continue
		}
		switch t.text {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
		case ",":
			if depth == 0 {
				out = append(out, toks[start:i])
				start = i + 1
			}
		}
	}
	if start < len(toks) {
		out = append(out, toks[start:])
	}
	return out
}

// cursor goes through the tokens of a statement; comments are taken out before.
type cursor struct {
	toks []token
	i    int
}

func (c *cursor) done() bool { return c.i >= len(c.toks) }

// ahead is the token n further on; past the end it is one that is nothing.
func (c *cursor) ahead(n int) token {
	if c.i+n >= len(c.toks) {
		return token{kind: punct}
	}
	return c.toks[c.i+n]
}

func (c *cursor) peek() token { return c.ahead(0) }

func (c *cursor) next() token {
	t := c.peek()
	if !c.done() {
		c.i++
	}
	return t
}

// at reports whether the token n further on is this sign or keyword.
func (c *cursor) at(n int, s string) bool {
	t := c.ahead(n)
	return t.kind == punct && t.text == s || t.is(s)
}

// see reports whether these keywords come next.
func (c *cursor) see(keywords ...string) bool {
	for n, k := range keywords {
		if !c.ahead(n).is(k) {
			return false
		}
	}
	return true
}

// take passes the keywords if they come next, all or none.
func (c *cursor) take(keywords ...string) bool {
	if !c.see(keywords...) {
		return false
	}
	c.i += len(keywords)
	return true
}

func (c *cursor) sign(s string) bool {
	if t := c.peek(); t.kind != punct || t.text != s || c.done() {
		return false
	}
	c.i++
	return true
}

// group passes ( … ) and gives what is in it; one that is not closed goes to
// the end.
func (c *cursor) group() (in []token, ok bool) {
	if !c.sign("(") {
		return nil, false
	}
	start, depth := c.i, 1
	for !c.done() {
		t := c.next()
		if t.kind != punct {
			continue
		}
		switch t.text {
		case "(":
			depth++
		case ")":
			if depth--; depth == 0 {
				return c.toks[start : c.i-1], true
			}
		}
	}
	return c.toks[start:], true
}

// pass passes one token, or ( … ) whole.
func (c *cursor) pass() {
	if _, ok := c.group(); !ok {
		c.next()
	}
}

func (c *cursor) rest() []token {
	rest := c.toks[c.i:]
	c.i = len(c.toks)
	return rest
}

// dialectOf tells the dialect by what only one of them has, and is "" when
// nothing in the text decides. Words in comments and texts do not count.
func dialectOf(sql string) string {
	toks, _ := lex(sql)
	toks = withoutComments(toks)
	said := map[string]map[string]int{SQLite: {}, Postgres: {}, MySQL: {}}
	// sure is a word no other dialect has; the rest only lean to one side.
	const sure, leans = 3, 1
	begins := true
	for i, t := range toks {
		c := &cursor{toks: toks, i: i}
		say := func(dialect string, weight int) { said[dialect][strings.ToUpper(t.text)] = weight }
		// A type follows the name of its field; in "serial text" serial is the name.
		isType := i > 0 && isName(toks[i-1]) && !toks[i-1].is("COLUMN") && !toks[i-1].is("ADD") && !toks[i-1].is("EXISTS")
		switch {
		case begins && c.see("PRAGMA"), c.see("AUTOINCREMENT"), c.see("WITHOUT", "ROWID"), c.see("VIRTUAL", "TABLE"),
			c.see("INSERT", "OR"), c.see("sqlite_master"), c.see("sqlite_schema"), i > 0 && toks[i-1].text == ")" && c.see("STRICT"):
			say(SQLite, sure)
		case c.see("AUTO_INCREMENT"), c.see("ENGINE") && c.at(1, "="), c.see("ON", "DUPLICATE"), c.see("INSERT", "IGNORE"),
			isType && (c.see("UNSIGNED") || c.see("TINYINT") || c.see("MEDIUMTEXT") || c.see("LONGTEXT") || c.see("MEDIUMINT")),
			t.kind == text && len(t.text) > 9 && strings.EqualFold(t.text[:9], "DELIMITER"):
			say(MySQL, sure)
		case t.text == "::" && t.kind == punct, t.text == "[" && t.kind == punct && c.at(1, "]"), t.kind == text && t.text[0] == '$',
			c.see("CREATE", "EXTENSION"), c.see("CONCURRENTLY"), c.see("ILIKE"), c.see("plpgsql"), c.see("AS", "IDENTITY"),
			c.see("WITH", "TIME", "ZONE"), c.see("ALTER", "TABLE", "ONLY"),
			isType && (c.see("SERIAL") || c.see("BIGSERIAL") || c.see("SMALLSERIAL") || c.see("JSONB") || c.see("TIMESTAMPTZ") || c.see("BYTEA")):
			say(Postgres, sure)
		case t.kind == quoted && t.text[0] == '`':
			said[MySQL]["`"] = leans
		case t.kind == quoted && t.text[0] == '[':
			said[SQLite]["["] = leans
		}
		begins = t.kind == punct && t.text == ";"
	}
	best, most, tied := "", leans, false
	for _, dialect := range []string{SQLite, Postgres, MySQL} {
		sum := 0
		for _, weight := range said[dialect] {
			sum += weight
		}
		if sum > most {
			best, most, tied = dialect, sum, false
		} else if sum == most && best != "" {
			tied = true
		}
	}
	if tied {
		return ""
	}
	return best
}
