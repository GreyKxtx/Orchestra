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

	rules map[string][]constraint // by the folded name of their table
	aside []aside
	path  []string                   // PostgreSQL's search_path, "" for public; empty: only that
	at    func(start, end int) Place // of the statement being read
	open  bool                       // a bracket of the statement being read is not closed
	level int                        // of DO blocks in one another
	work  int                        // see spend

	// What the lists above hold, kept beside them and made again when it is nil.
	byName  map[string]int  // tables by folded name
	taken   map[string]bool // names of rules and indexes
	indexed map[string]bool // names of indexes
	suffix  map[string]int  // the last number PostgreSQL put after a name
	// legacyRename is SQLite's PRAGMA legacy_alter_table: a renamed table
	// leaves the links to it as they were, and rebuilding a table counts on it.
	legacyRename bool
}

// constraint is a name a table's own rule can be dropped by. The model shows
// none: PostgreSQL and MySQL give one also where the author wrote none.
type constraint struct {
	name    string
	kind    constraintKind
	columns []string
}

type constraintKind int

const (
	keyRule constraintKind = iota
	uniqueRule
	linkRule
	otherRule // CHECK, EXCLUDE: the model does not have them
	indexRule // no rule: the fields the expressions and the condition of an index are about
)

// aside is what has a name and is no table of the schema.
type aside struct {
	kind   string // temp | view | trigger
	name   string
	places []Place // what it put into hand
}

func newSchemaState(dialect string) *schemaState {
	return &schemaState{dialect: dialect, whole: true, rules: map[string][]constraint{}}
}

// maxWork bounds what reading one schema may cost. A step is one name compared
// or one place passed; a schema of a thousand tables takes a twentieth of it.
// Several lists here are gone through once per statement, and a file made to
// be slow could otherwise hold the reader, which nothing can cancel.
const maxWork = 50_000_000

func (s *schemaState) spend(steps int) { s.work += steps }

// tired reports whether the bound is reached. What is left is not read, and
// the schema says so.
func (s *schemaState) tired() bool {
	if s.work < maxWork {
		return false
	}
	s.partial(WhyTooLarge)
	return true
}

// These statements change no table's fields, whatever they name.
var harmless = wordSet(`INSERT UPDATE DELETE SELECT WITH VALUES REPLACE MERGE TRUNCATE COPY LOAD
	PRAGMA GRANT REVOKE SET RESET SHOW USE BEGIN START COMMIT END ROLLBACK ABORT SAVEPOINT RELEASE LOCK UNLOCK
	ANALYZE VACUUM REINDEX OPTIMIZE CLUSTER REFRESH EXPLAIN COMMENT CALL EXECUTE PREPARE DEALLOCATE DISCARD
	CHECKPOINT NOTIFY LISTEN UNLISTEN ATTACH DETACH SECURITY REASSIGN FLUSH DELIMITER`)

// Nor do these, made, changed or dropped.
var harmlessThings = wordSet(`FUNCTION PROCEDURE ROUTINE AGGREGATE OPERATOR CAST COLLATION CONVERSION TRANSFORM
	TYPE DOMAIN SEQUENCE SCHEMA DATABASE EXTENSION LANGUAGE POLICY ROLE USER GROUP RULE STATISTICS EVENT SERVER DATA
	PUBLICATION SUBSCRIPTION TABLESPACE TEXT ACCESS DEFAULT SYSTEM LARGE OWNED TRUSTED PROCEDURAL`)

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
//
// The dialect is to be set before the first one. A text lex could not close is
// for the caller to report: the state is not told.
func (s *schemaState) apply(stmt []token, at func(start, end int) Place) {
	if s.tired() {
		return
	}
	s.at = at
	toks := code(s.dialect, stmt)
	if slices.ContainsFunc(stmt, executable) {
		// A comment MySQL runs may hold several.
		for _, part := range split(toks) {
			s.applyAll(part)
		}
		return
	}
	s.applyAll(toks)
}

// applyAll takes in a statement, and the ones a forgotten ";" or ")" joined to
// it. Those are read as if the sign were there; that it is not makes the
// schema partial, because something else may be lost with it.
func (s *schemaState) applyAll(toks []token) {
	anywhere := !closed(toks)
	for len(toks) > 0 {
		n := s.runsOn(toks, anywhere)
		if n == 0 {
			n = len(toks)
		} else {
			s.partial(WhyUnknownStatement)
		}
		s.applyOne(toks[:n])
		toks = toks[n:]
	}
}

// runsOn finds where a second statement about a table or an index begins
// inside this one, 0 when it does not. It is looked for outside of brackets,
// or anywhere when they do not match.
func (s *schemaState) runsOn(toks []token, anywhere bool) int {
	c := &cursor{toks: toks}
	if c.see("EXPLAIN") || c.see("SHOW") || c.see("DESCRIBE") || c.see("CREATE", "SCHEMA") {
		return 0
	}
	grants := c.see("GRANT") || c.see("REVOKE")
	alters := c.see("ALTER", "TABLE")
	routine, trigger := isRoutine(toks), false
	action := 0 // where the first action of ALTER stands
	switch {
	case c.see("ALTER", "PUBLICATION"), c.see("ALTER", "EXTENSION"):
		action = 3 // … p DROP TABLE a
	case alters:
		c.i = 2
		c.take("IF", "EXISTS")
		c.take("ONLY")
		s.name(c)
		action = c.i
	}
	var b body
	for i := range toks {
		if routine {
			trigger = trigger || toks[i].is("TRIGGER")
			if b.step(toks, i); b.depth > 0 {
				continue
			}
		} else if toks[i].kind == punct {
			switch toks[i].text {
			case "(":
				b.parens++
			case ")":
				b.parens--
			}
		}
		if i == 0 || toks[i].kind != word || b.parens > 0 && !anywhere {
			continue
		}
		c.i = i
		verb, index, ok := tableStatement(c)
		if !ok || i == action && (index || !alters) || alters && index && verb != "CREATE" && toks[i-1].text == "," {
			continue
		}
		if next := c.peek(); grants && (!isName(next) || next.is("TO") || next.is("ON") || next.is("FROM")) {
			continue // the right to CREATE TABLE
		}
		if routine && !trigger && !b.closed {
			// It may be the one statement the routine consists of.
			s.partial(WhyUnknownStatement)
			return 0
		}
		return i
	}
	return 0
}

var tableKinds = wordSet("OR REPLACE GLOBAL LOCAL UNLOGGED FOREIGN VIRTUAL EXTERNAL UNIQUE FULLTEXT SPATIAL CLUSTERED NONCLUSTERED")

// tableStatement passes the words that begin a statement about a table or an
// index that is not temporary; c stands anywhere after it when there is none.
func tableStatement(c *cursor) (verb string, index, ok bool) {
	verb = strings.ToUpper(c.next().text)
	switch verb {
	case "CREATE":
		for n := 0; n < 6 && c.peek().in(tableKinds); n++ {
			c.next()
		}
	case "ALTER", "DROP":
		c.take("FOREIGN")
	case "RENAME":
		return verb, false, c.take("TABLE") || c.take("TABLES")
	default:
		return "", false, false
	}
	if c.take("INDEX") {
		return verb, true, true
	}
	return verb, false, c.take("TABLE")
}

func (s *schemaState) applyOne(toks []token) {
	c := &cursor{toks: toks}
	s.open = !closed(toks)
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
		s.hidden(code(s.dialect, inside(s.dialect, first, len(line), 0)))
	case c.take("SET"):
		s.setPath(c)
		s.dynamic(c.toks)
	case c.see("PREPARE"):
		s.dynamic(c.toks)
	case c.take("RESET", "search_path"):
		s.path = nil
	case c.see("SELECT"), c.see("WITH"):
		s.selects(c)
	case c.take("PRAGMA", "legacy_alter_table"):
		if c.sign("=") {
			s.legacyRename = c.see("ON") || c.see("TRUE") || c.see("YES") || c.peek().text == "1"
		}
	case !first.in(harmless):
		s.unknown(c.toks)
	}
}

// selects looks at a query for the two things it may do to a schema: SELECT …
// INTO makes a table of PostgreSQL, and set_config sets the search path, which
// is how pg_dump does it.
func (s *schemaState) selects(c *cursor) {
	if s.dialect == MySQL || s.dialect == SQLite {
		return
	}
	for last := (token{}); !c.done(); last = c.next() {
		if c.take("set_config") {
			args, _ := c.group()
			if a := splitCommas(args); len(a) > 1 && textOf(a[0]) == "'search_path'" {
				if len(a[1]) == 1 && a[1][0].kind == text {
					a[1] = inside(s.dialect, a[1][0], 1, 1)
				}
				s.followPath(a[1])
			}
			return
		}
		if c.at(0, "(") {
			c.group()
			c.i-- // the loop passes its last bracket
			continue
		}
		if !c.see("INTO") || last.is("INSERT") || last.is("MERGE") {
			continue
		}
		c.next()
		temp := c.take("TEMP") || c.take("TEMPORARY")
		c.take("UNLOGGED")
		c.take("TABLE")
		name, ok := s.name(c)
		switch {
		case !ok:
		case temp || name.temp:
			s.aside = append(s.aside, aside{kind: "temp", name: name.plain})
		case s.table(name.made) != nil:
			s.table(name.made).partial(WhyDefinedTwice)
		default:
			s.addTable(Table{Name: name.made, Columns: []Column{}, Why: WhyCopied, At: s.at(name.start, name.end)})
		}
		return
	}
}

// setPath reads SET [LOCAL] search_path = …, and SET SCHEMA 'x'.
func (s *schemaState) setPath(c *cursor) {
	_ = c.take("SESSION") || c.take("LOCAL")
	switch {
	case c.take("search_path"):
		_ = c.sign("=") || c.take("TO")
	case c.take("SCHEMA"):
	default:
		return
	}
	s.followPath(c.rest())
}

// followPath takes in a search path. A table written without a schema is made
// in the first one and looked for in all. A path that begins with "$user" or
// public, or an empty one, leaves such a name as it is written; one that
// cannot be read leaves unknown which tables are meant.
func (s *schemaState) followPath(list []token) {
	s.path = nil
	var path []string
	for i, item := range splitCommas(list) {
		if len(item) != 1 || !isName(item[0]) && item[0].kind != text {
			s.partial(WhyUnknownStatement)
			return
		}
		name := item[0]
		plain := unquote(name.text)
		switch {
		case plain == "" || plain == "$user" || name.is("DEFAULT"):
			if i == 0 {
				return
			}
		case name.kind != quoted && strings.EqualFold(plain, "public"), plain == "public":
			path = append(path, "")
		case strings.EqualFold(plain, "pg_catalog"):
		default:
			if name.kind == text { // 'Auth' is exact, as "Auth" is
				name = token{kind: quoted, text: `"` + plain + `"`}
			}
			path = append(path, nameOf(Postgres, name))
		}
	}
	s.path = path
}

// bodyIsOpen reports whether a trigger or a routine has a BEGIN without its END.
func bodyIsOpen(toks []token) bool { return isRoutine(toks) && routineEnd(toks, 0) < 0 }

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
	case c.see("TRIGGER") && bodyIsOpen(c.toks), c.peek().in(harmlessThings) && bodyIsOpen(c.toks):
		// What it does is read as if it stood in the file, see split.
		s.partial(WhyUnclosed)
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

// addTable puts a table into the schema.
func (s *schemaState) addTable(t Table) *Table {
	s.table(t.Name) // so that byName is there
	s.byName[s.fold(t.Name)] = len(s.tables)
	s.tables = append(s.tables, t)
	return &s.tables[len(s.tables)-1]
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
		s.aside = append(s.aside, aside{kind: "temp", name: name.plain})
		return
	}
	if replace {
		s.dropTable(name.made, false)
	}
	old := s.table(name.made)
	if old != nil && ifNew {
		return
	}
	t := Table{Name: name.made, Columns: []Column{}, Whole: true, At: s.at(name.start, c.toks[len(c.toks)-1].end)}
	list, hasList := c.group()
	tail := c.rest()
	opts := tableOptions{}
	for i := range tail {
		o := cursor{toks: tail, i: i}
		opts.withoutRowid = opts.withoutRowid || o.see("WITHOUT", "ROWID")
		opts.strict = opts.strict || o.see("STRICT")
	}
	// Made a second time it is read all the same, to be compared: its rules
	// must not mix with those of the first.
	key := s.fold(t.Name)
	rules := s.rules[key]
	delete(s.rules, key)
	s.define(&t, splitCommas(list), opts)
	switch {
	case s.open:
		t.partial(WhyUnclosed)
	case copiesFields(tail):
		t.partial(WhyCopied)
	case !hasList:
		t.partial(WhyUnknownStatement)
	}
	if old == nil {
		s.addTable(t)
		return
	}
	s.rules[key] = rules
	s.forgetNames()
	if !s.sameTable(old, &t) {
		old.partial(WhyDefinedTwice)
	}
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

// sameTable reports whether two definitions of a table say the same.
func (s *schemaState) sameTable(a, b *Table) bool {
	same := func(a, b string) bool { return sameName(s.dialect, a, b) }
	tight := func(sql string) string { return strings.ToLower(strings.Join(strings.Fields(sql), "")) }
	implied := func(t *Table) (out [][]string) {
		for _, x := range t.Indexes {
			if x.Implicit {
				out = append(out, x.Columns)
			}
		}
		return out
	}
	return a.Virtual == b.Virtual && slices.EqualFunc(a.Key, b.Key, same) &&
		slices.EqualFunc(a.Columns, b.Columns, func(a, b Column) bool {
			return same(a.Name, b.Name) && tight(a.Type) == tight(b.Type) && a.NotNull == b.NotNull && a.Generated == b.Generated &&
				(a.Default == nil) == (b.Default == nil) && (a.Default == nil || *a.Default == *b.Default)
		}) &&
		slices.EqualFunc(a.Links, b.Links, func(a, b Link) bool {
			return same(a.Table, b.Table) && slices.EqualFunc(a.Columns, b.Columns, same) && slices.EqualFunc(a.To, b.To, same) &&
				a.OnDelete == b.OnDelete && a.OnUpdate == b.OnUpdate
		}) &&
		slices.EqualFunc(implied(a), implied(b), func(a, b []string) bool { return slices.EqualFunc(a, b, same) })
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
	if name.temp {
		s.aside = append(s.aside, aside{kind: "temp", name: name.plain})
		return
	}
	if old := s.table(name.made); old != nil {
		if !ifNew {
			old.partial(WhyDefinedTwice)
		}
		return
	}
	t := Table{Name: name.made, Columns: []Column{}, Virtual: true, Whole: true, At: s.at(name.start, c.toks[len(c.toks)-1].end)}
	c.take("USING")
	module := strings.ToLower(c.next().text)
	if !strings.HasPrefix(module, "fts") && !strings.HasPrefix(module, "rtree") {
		t.partial(WhyUnknownStatement)
	}
	if s.open {
		t.partial(WhyUnclosed)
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
	s.addTable(t)
}

// define reads the list of a table: its fields first, because MySQL lets a
// rule stand before the fields it is about.
func (s *schemaState) define(t *Table, items [][]token, opts tableOptions) {
	var rules []*cursor
	written := map[string]bool{}
	for _, item := range items {
		if s.tired() {
			t.partial(WhyTooLarge)
			return
		}
		c := &cursor{toks: item}
		switch {
		case c.done(), c.see("PERIOD", "FOR"):
		case c.see("LIKE"):
			t.partial(WhyCopied)
		case s.atRule(c):
			rules = append(rules, c)
		default:
			d := s.columnDef(c)
			if key := s.fold(d.column.Name); d.read && written[key] {
				t.partial(WhyDefinedTwice)
			} else {
				written[key] = true
			}
			s.addColumn(t, d, opts)
		}
	}
	for _, c := range rules {
		if s.tired() {
			t.partial(WhyTooLarge)
			return
		}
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

// table finds a table by its whole name.
func (s *schemaState) table(name string) *Table {
	if s.byName == nil {
		s.byName = make(map[string]int, len(s.tables))
		s.spend(len(s.tables))
		for i := len(s.tables) - 1; i >= 0; i-- {
			s.byName[s.fold(s.tables[i].Name)] = i
		}
	}
	if i, ok := s.byName[s.fold(name)]; ok {
		return &s.tables[i]
	}
	return nil
}

// fold is the name in the form in which equal names are equal.
func (s *schemaState) fold(name string) string {
	if s.dialect == Postgres {
		return foldPostgres(name)
	}
	return strings.ToLower(unquote(name))
}

func (s *schemaState) columnIndex(t *Table, name string) int {
	s.spend(len(t.Columns))
	return slices.IndexFunc(t.Columns, func(c Column) bool { return sameName(s.dialect, c.Name, name) })
}

func (s *schemaState) column(t *Table, name string) *Column {
	if i := s.columnIndex(t, name); i >= 0 {
		return &t.Columns[i]
	}
	return nil
}

func (s *schemaState) index(t *Table, name string) int {
	s.spend(1 + len(t.Indexes))
	return slices.IndexFunc(t.Indexes, func(x Index) bool { return x.Name != "" && sameName(s.dialect, x.Name, name) })
}

// sqlName is a name in SQL, with the schema before it where that means something.
//
// Written without a schema it may mean several, by the search path: text is
// the one that is there, or else the first of them; made is the one a CREATE
// makes; plain is as written.
type sqlName struct {
	text       string
	made       string
	plain      string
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
	last := first
	parts := []string{nameOf(s.dialect, first)}
	for len(parts) < 4 && c.at(0, ".") && isName(c.ahead(1)) {
		c.next()
		last = c.next()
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
	n.plain = strings.Join(parts, ".")
	n.text, n.made = n.plain, n.plain
	if len(s.path) == 0 || n.start != last.start || n.temp {
		return n, true
	}
	n.made = s.inSchema(s.path[0], n.plain)
	n.text = n.made
	if s.isAside(n.plain) {
		n.text = n.plain
		return n, true
	}
	for _, schema := range s.path {
		if in := s.inSchema(schema, n.plain); s.table(in) != nil || s.isAside(in) {
			n.text = in
			break
		}
	}
	return n, true
}

// inSchema is the name of a thing in a schema; "" is public.
func (s *schemaState) inSchema(schema, name string) string {
	if schema == "" {
		return name
	}
	return schema + "." + name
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
