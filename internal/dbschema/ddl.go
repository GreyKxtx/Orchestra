package dbschema

import (
	"slices"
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
