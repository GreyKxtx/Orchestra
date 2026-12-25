package dbschema

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Finding is one thing that is wrong with a database, or looks so.
type Finding struct {
	Kind string // see the kinds below
	Part string // keys | indexes | queries | rollback
	Fact bool   // it is so; otherwise it is a suspicion
	// DB is the ID of the database. Column holds all the fields the finding is
	// about, "a, b" when there are several. Other is the index or the table it
	// is about; for no_rollback, the migration; for unknown_column without a
	// table, all the tables of the query, for it cannot be told whose it was to be.
	DB, Table, Column, Index, Other string
	N                               int // how many functions or places; 0 where there is nothing to count
	At                              []Place
}

// The kinds of findings.
const (
	KindNoKey         = "no_key"          // rows of the table cannot be told from each other
	KindDeadLink      = "dead_link"       // a link leads to what is not there, or is not unique there
	KindLinkNoIndex   = "link_no_index"   // the fields of a link have no index
	KindFilterNoIndex = "filter_no_index" // several functions look rows up by a field without one
	KindIndexRepeated = "index_repeated"  // another index begins with the same fields
	KindUnknownColumn = "unknown_column"  // a query names a field no table of it has
	KindNoRollback    = "no_rollback"     // a migration cannot be undone
)

// The parts of the judgement.
const (
	PartKeys     = "keys"
	PartIndexes  = "indexes"
	PartQueries  = "queries"
	PartRollback = "rollback"
)

// What a part was not checked for, besides the reasons a schema is partial.
const (
	WhyNoQueries  = "no_queries"  // none was found that can be read
	WhyBuiltQuery = "built_query" // the text of some is put together while the code runs
	WhyUnjudged   = "not_judged"  // some name a field of which it cannot be told whether it is there
)

// enabled is the kinds that are reported. One that is wrong more often than
// right is taken out here, and nowhere else.
var enabled = []string{
	KindNoKey, KindDeadLink, KindLinkNoIndex, KindFilterNoIndex, KindIndexRepeated, KindUnknownColumn, KindNoRollback,
}

// kindsOf says of every kind where it belongs and whether it is a fact, in the
// order they are reported in.
var kindsOf = []struct {
	kind, part string
	fact       bool
}{
	{KindNoKey, PartKeys, true},
	{KindDeadLink, PartKeys, true},
	{KindLinkNoIndex, PartIndexes, false},
	{KindFilterNoIndex, PartIndexes, false},
	{KindIndexRepeated, PartIndexes, false},
	{KindUnknownColumn, PartQueries, true},
	{KindNoRollback, PartRollback, false}, // it is counted as a share, and costs nothing by itself
}

// Part is one of the things a database is judged by.
type Part struct {
	Name     string
	Share    bool // completeness: Have of Of; otherwise quality
	Applies  bool // false: it has no place in this project and is not shown
	Checked  bool
	Why      string // why not, or not all of it
	Have, Of int
}

// The tools a Database.Tool can name.
const (
	ToolMigrate    = "migrate"     // N_x.up.sql and N_x.down.sql
	ToolGoose      = "goose"       // -- +goose Up
	ToolDbmate     = "dbmate"      // -- migrate:up
	ToolSQLMigrate = "sql-migrate" // -- +migrate Up
	ToolFlyway     = "flyway"      // V1__x.sql, and U1__x.sql in its paid edition
	ToolPrisma     = "prisma"      // <time>_x/migration.sql
	ToolDrizzle    = "drizzle"     // meta/_journal.json
	ToolNumbered   = "numbered"    // N_x.sql, by whatever runs them
)

// undoes is the tools whose migrations always have a place for the way back.
// With any other, a project that writes one shows itself that it is used.
var undoes = map[string]bool{ToolMigrate: true, ToolGoose: true, ToolDbmate: true, ToolSQLMigrate: true}

// ownTables is the tables migration tools keep their own records in.
var ownTables = map[string]bool{
	"schema_migrations": true, "schema_migration": true, "goose_db_version": true, "gorp_migrations": true, "flyway_schema_history": true,
	"schema_version": true, "_prisma_migrations": true, "__drizzle_migrations": true, "knex_migrations": true, "knex_migrations_lock": true,
	"alembic_version": true, "ar_internal_metadata": true, "django_migrations": true, "migrations": true, "databasechangelog": true,
	"databasechangeloglock": true, "atlas_schema_revisions": true, "bun_migrations": true, "bun_migration_locks": true, "sequelizemeta": true,
	"__efmigrationshistory": true, "doctrine_migration_versions": true, "phinxlog": true, "refinery_schema_history": true, "_sqlx_migrations": true,
}

// fromFunctions is how many functions have to look rows up by a field before
// it is said to need an index.
const fromFunctions = 3

// Judge says what is wrong with the databases of a project. Without one there
// is nothing to say, and no parts either.
func Judge(dbs []Database) (parts []Part, found []Finding) {
	if len(dbs) == 0 {
		return nil, nil
	}
	keys := Part{Name: PartKeys, Applies: true}
	indexes := Part{Name: PartIndexes, Applies: true}
	queries := Part{Name: PartQueries, Applies: true}
	rollback := Part{Name: PartRollback, Share: true}
	for i := range dbs {
		j := newJudge(&dbs[i])
		j.keys(&keys)
		j.indexes(&indexes)
		j.queries(&queries)
		j.rollback(&rollback)
		found = append(found, j.found...)
	}
	return []Part{keys, indexes, queries, rollback}, inOrder(found)
}

// About is what names the finding: never a line, so the finding outlives an
// edit above it. The parts keep their number, so an index cannot be taken for
// a field.
func (f Finding) About() []string { return []string{f.DB, f.Table, f.Column, f.Index, f.Other} }

// because keeps the first reason why not everything is known.
func (p *Part) because(why string) {
	if p.Why == "" {
		p.Why = why
	}
}

// inOrder leaves the kinds that are on, joins the findings that are about the
// same, and puts them into one order whatever order they were made in.
func inOrder(all []Finding) []Finding {
	rank := map[string]int{}
	for i, k := range kindsOf {
		rank[k.kind] = i
	}
	byName := map[string]int{}
	var out []Finding
	for _, f := range all {
		if !slices.Contains(enabled, f.Kind) {
			continue
		}
		f.Part, f.Fact = kindsOf[rank[f.Kind]].part, kindsOf[rank[f.Kind]].fact
		name := f.Kind + "\x00" + strings.Join(f.About(), "\x00")
		if i, ok := byName[name]; ok {
			out[i].At = append(out[i].At, f.At...)
			out[i].N += f.N
			continue
		}
		byName[name] = len(out)
		out = append(out, f)
	}
	for _, f := range out {
		slices.SortFunc(f.At, func(a, b Place) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Start, b.Start))
		})
	}
	slices.SortFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(rank[a.Kind], rank[b.Kind]), slices.Compare(a.About(), b.About()))
	})
	return out
}

// judge goes through one database.
type judge struct {
	db      *Database
	tables  map[string]*judged // by folded name
	schemas map[string]bool    // the ones the database is seen to have tables in
	found   []Finding
	walked  int // how many uses were gone over for the names of tables, and fields of keys
}

// judged is a table with what is asked of it often.
type judged struct {
	*Table
	columns map[string]*Column
	unique  map[string]bool // sets of fields that are a key or unique, see setOf
	served  map[string]bool // sets of fields some index finds rows by
	first   map[string]bool // the first field of every such index
	lost    bool            // the key has a field the table does not
}

func newJudge(db *Database) *judge {
	j := &judge{db: db, tables: make(map[string]*judged, len(db.Tables)), schemas: map[string]bool{}}
	for i := range db.Tables {
		t := &db.Tables[i]
		if name := j.fold(t.Name); j.tables[name] == nil {
			j.tables[name] = j.look(t)
		}
		schema, _ := cutSchema(t.Name)
		j.schemas[j.fold(schema)] = true
	}
	return j
}

// fold is a name in the form in which equal names are equal, see sameName.
func (j *judge) fold(name string) string {
	if j.db.Dialect == Postgres {
		return foldPostgres(name)
	}
	return strings.ToLower(unquote(name))
}

func (j *judge) folded(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = j.fold(n)
	}
	return out
}

// setOf is fields as one text, in whatever order they come.
func setOf(folded []string) string {
	s := slices.Clone(folded)
	slices.Sort(s)
	return strings.Join(slices.Compact(s), "\x01")
}

// maxIndexed is how many fields of an index are looked at; the databases
// themselves allow fewer, or not many more.
const maxIndexed = 64

func (j *judge) look(t *Table) *judged {
	d := &judged{
		Table: t, columns: make(map[string]*Column, len(t.Columns)),
		unique: map[string]bool{}, served: map[string]bool{}, first: map[string]bool{},
	}
	for i := range t.Columns {
		d.columns[j.fold(t.Columns[i].Name)] = &t.Columns[i]
	}
	serve := func(columns []string, method string, notNull []string, partial bool) {
		if len(columns) == 0 || columns[0] == "" {
			return
		}
		names := j.folded(columns)
		d.first[names[0]] = true
		for n := 1; n <= min(len(names), maxIndexed) && names[n-1] != ""; n++ {
			if method == "hash" && n < len(names) {
				continue // it finds nothing by a part of its fields
			}
			// One that leaves out the rows without a value finds all the others,
			// and a link without a value links nothing.
			if partial && slices.ContainsFunc(notNull, func(c string) bool { return !slices.Contains(names[:n], c) }) {
				continue
			}
			d.served[setOf(names[:n])] = true
		}
	}
	if len(t.Key) > 0 {
		key := j.folded(t.Key)
		j.walked += len(key)
		d.lost = slices.ContainsFunc(key, func(name string) bool { return d.columns[name] == nil })
		d.unique[setOf(key)] = true
		serve(t.Key, "", nil, false)
	}
	for _, x := range t.Indexes {
		if x.Unique && !x.Partial && !slices.Contains(x.Columns, "") {
			d.unique[setOf(j.folded(x.Columns))] = true
		}
		if !finds(x.Method) {
			continue
		}
		notNull, only := []string(nil), true
		if x.Partial {
			notNull, only = j.notNull(x.Where)
		}
		if only {
			serve(x.Columns, x.Method, notNull, x.Partial)
		} else if len(x.Columns) > 0 {
			d.first[j.fold(x.Columns[0])] = true
		}
	}
	return d
}

// finds reports whether an index made in this way finds rows by the value of a
// field. A GIN, FULLTEXT or SPATIAL one looks inside of values.
func finds(method string) bool { return method == "" || method == "btree" || method == "hash" }

// notNull reads the condition of an index: only is true when it says of some
// fields that they are not empty, and nothing else.
func (j *judge) notNull(where string) (fields []string, only bool) {
	toks, ok := lexFor(j.db.Dialect, where)
	if !ok {
		return nil, false
	}
	toks = slices.DeleteFunc(slices.Clone(code(j.db.Dialect, toks)), func(t token) bool {
		return t.kind == punct && (t.text == "(" || t.text == ")")
	})
	for c := (&cursor{toks: toks}); ; {
		if !isName(c.peek()) {
			return nil, false
		}
		name := c.next()
		for c.sign(".") {
			name = c.next()
		}
		if !c.take("IS", "NOT", "NULL") && !c.take("NOTNULL") {
			return nil, false
		}
		fields = append(fields, j.fold(nameOf(j.db.Dialect, name)))
		if c.done() {
			return fields, true
		}
		if !c.take("AND") {
			return nil, false
		}
	}
}

func (j *judge) report(f Finding) {
	f.DB = j.db.ID
	j.found = append(j.found, f)
}

// known goes over the tables that are read whole, and says of the part how
// much of the database that is.
func (j *judge) known(p *Part, visit func(t *judged)) {
	if !j.db.Whole {
		p.because(j.db.Why)
	}
	for i := range j.db.Tables {
		t := j.tables[j.fold(j.db.Tables[i].Name)]
		if t.Table != &j.db.Tables[i] {
			continue
		}
		if !t.Whole {
			p.because(t.Why)
			continue
		}
		p.Checked = true
		visit(t)
	}
}

// keys: in a schema that is not whole a key may be given, or a table made,
// where it was not read, so nothing is said to be missing.
func (j *judge) keys(p *Part) {
	if !j.db.Whole {
		p.because(j.db.Why)
		return
	}
	j.known(p, func(t *judged) {
		if t.Virtual {
			return
		}
		_, name := cutSchema(t.Name)
		if !j.hasKey(t) && !ownTables[strings.ToLower(unquote(name))] {
			j.report(Finding{Kind: KindNoKey, Table: t.Name, At: []Place{t.At}})
		}
		for _, l := range t.Links {
			if j.isDead(l) {
				j.report(Finding{Kind: KindDeadLink, Table: t.Name, Column: strings.Join(l.Columns, ", "), Other: l.Table, At: []Place{l.At}})
			}
		}
	})
}

// hasKey reports whether something tells the rows of a table from each other:
// a key, or unique fields that are never empty.
func (j *judge) hasKey(t *judged) bool {
	return len(t.Key) > 0 || slices.ContainsFunc(t.Indexes, func(x Index) bool {
		return x.Unique && !x.Partial && len(x.Columns) > 0 && !slices.ContainsFunc(x.Columns, func(name string) bool {
			c := t.columns[j.fold(name)]
			return c == nil || !c.NotNull
		})
	})
}

func (j *judge) isDead(l Link) bool {
	if l.Table == "" || len(l.Columns) == 0 {
		return false // it was not read
	}
	to := j.tables[j.fold(l.Table)]
	if to == nil {
		// A table of a schema that is made elsewhere, as auth.users of a service.
		schema, _ := cutSchema(l.Table)
		return j.schemas[j.fold(schema)]
	}
	if !to.Whole || to.Virtual {
		return false
	}
	mayBeAny := j.db.Dialect == MySQL || j.db.Dialect == "" // it lets a link lead to fields that are not unique
	if len(l.To) == 0 {
		// To the key: it may be wide, and there may be many links to it.
		return to.lost || !mayBeAny && len(to.Key) != len(l.Columns)
	}
	names := j.folded(l.To)
	for _, name := range names {
		if to.columns[name] == nil {
			return true
		}
	}
	return !mayBeAny && (len(names) != len(l.Columns) || !to.unique[setOf(names)])
}

func (j *judge) indexes(p *Part) {
	named := map[string]bool{} // fields link_no_index is about
	field := func(table, column string) string { return j.fold(table) + "\x00" + j.fold(column) }
	j.known(p, func(t *judged) {
		if t.Virtual {
			return
		}
		j.repeated(t)
		if j.db.Dialect == MySQL {
			return // it makes the index of a link itself
		}
		for _, l := range t.Links {
			names := j.folded(l.Columns)
			if len(names) == 0 || len(names) > maxIndexed || t.served[setOf(names)] ||
				slices.ContainsFunc(names, func(name string) bool { return t.columns[name] == nil }) {
				continue
			}
			if j.db.Whole && j.isDead(l) {
				continue // it is said already, and an index does not mend it
			}
			j.report(Finding{Kind: KindLinkNoIndex, Table: t.Name, Column: strings.Join(l.Columns, ", "), Other: l.Table, At: []Place{l.At}})
			for _, name := range l.Columns {
				named[field(t.Name, name)] = slices.Contains(enabled, KindLinkNoIndex)
			}
		}
	})

	type filter struct {
		table, column string
		functions     map[string]bool
		at            []Place
	}
	filters := map[string]*filter{}
	for _, q := range j.db.Queries {
		// The tables whose rows this query finds by an index as it is. What else
		// it asks of the rows found, as deleted_at IS NULL, needs none.
		found, joined := map[string]bool{}, map[string]bool{}
		for _, u := range q.Uses {
			if u.How != HowLookup && u.How != "join" {
				continue
			}
			if name := j.fold(u.Table); j.tables[name] != nil && j.tables[name].first[j.fold(u.Column)] {
				if u.How == HowLookup {
					found[name] = true
				} else {
					joined[name] = true
				}
			}
		}
		// From the rows that are found, those joined to them are found the same way.
		if len(found) > 0 {
			maps.Copy(found, joined)
		}
		for _, u := range q.Uses {
			if u.How != "filter" && u.How != HowLookup || u.Column == "" || u.Column == "*" || found[j.fold(u.Table)] {
				continue
			}
			key := field(u.Table, u.Column)
			f := filters[key]
			if f == nil {
				t := j.tables[j.fold(u.Table)]
				if t == nil || !t.Whole || t.Virtual || named[key] || t.first[j.fold(u.Column)] || t.columns[j.fold(u.Column)] == nil {
					continue
				}
				f = &filter{table: t.Name, column: t.columns[j.fold(u.Column)].Name, functions: map[string]bool{}}
				filters[key] = f
			}
			// A query kept outside of any function may be one that is counted.
			fn, file := cmp.Or(u.Func, q.Func), cmp.Or(u.At.File, q.At.File)
			if fn == "" {
				continue
			}
			fn = file[:strings.LastIndexByte(file, '/')+1] + "\x00" + fn
			if !f.functions[fn] {
				f.functions[fn] = true
				f.at = append(f.at, u.At)
			}
		}
	}
	for _, f := range filters {
		if len(f.functions) >= fromFunctions {
			j.report(Finding{Kind: KindFilterNoIndex, Table: f.table, Column: f.column, N: len(f.functions), At: f.at})
		}
	}
}

// repeated finds the indexes whose fields another one of the table begins with.
func (j *judge) repeated(t *judged) {
	ordinary := func(x Index) bool {
		return !x.Partial && (x.Method == "" || x.Method == "btree") && len(x.Columns) > 0
	}
	idle := func(x Index) bool {
		return ordinary(x) && !x.Unique && !x.Implicit && len(x.Columns) <= maxIndexed && !slices.Contains(x.Columns, "")
	}
	if !slices.ContainsFunc(t.Indexes, idle) {
		return
	}
	// Of those that begin with these fields and go on, the first; of those that
	// have them exactly, one that has to stay, or else the first.
	type owner struct {
		name  string
		index int // -1 for the key
		stays bool
	}
	longer, same := map[string]owner{}, map[string]owner{}
	// An index in another order, or by other operators, is another one.
	keyOf := func(name string, options []string, i int) string {
		if i < len(options) && options[i] != "" {
			name += "\x02" + strings.ToLower(options[i])
		}
		return "\x01" + name
	}
	add := func(o owner, columns, options []string) {
		if o.name == "" {
			shown := columns
			if len(shown) > maxIndexed { // every finding about it carries the name
				shown = append(slices.Clone(shown[:maxIndexed]), "…")
			}
			o.name = "(" + strings.Join(shown, ", ") + ")"
		}
		names, key := j.folded(columns), ""
		for n := 1; n <= min(len(names), maxIndexed) && names[n-1] != ""; n++ {
			key += keyOf(names[n-1], options, n-1)
			into := longer
			if n == len(names) {
				into = same
			}
			if old, ok := into[key]; !ok || o.stays && !old.stays {
				into[key] = o
			}
		}
	}
	if len(t.Key) > 0 {
		add(owner{index: -1, stays: true}, t.Key, nil)
	}
	for i, x := range t.Indexes {
		if ordinary(x) {
			add(owner{x.Name, i, !idle(x)}, x.Columns, x.Options)
		}
	}
	for i, x := range t.Indexes {
		if !idle(x) {
			continue
		}
		key := ""
		for i, name := range j.folded(x.Columns) {
			key += keyOf(name, x.Options, i)
		}
		by, ok := longer[key]
		if !ok {
			if by, ok = same[key]; !ok || by.index == i {
				continue
			}
		}
		j.report(Finding{
			Kind: KindIndexRepeated, Table: t.Name, Column: strings.Join(x.Columns, ", "), Index: x.Name, Other: by.name, At: []Place{x.At},
		})
	}
}

// queries: in a schema that is not whole a field may have been added where it
// was not read.
func (j *judge) queries(p *Part) {
	if !j.db.Whole {
		p.because(j.db.Why)
		return
	}
	for i := range j.db.Tables {
		if t := &j.db.Tables[i]; !t.Whole {
			p.because(t.Why) // queries to it were read and not judged
		}
	}
	if len(j.db.Queries) == 0 {
		p.because(WhyNoQueries)
	}
	if slices.ContainsFunc(j.db.ByHand, func(h Hand) bool { return h.Reason == HandUnjudged || h.Reason == HandUnsure }) {
		p.because(WhyUnjudged)
	}
	for _, q := range j.db.Queries {
		if !q.Whole {
			p.because(WhyBuiltQuery)
			continue
		}
		p.Checked = true
		tables, known := "", false // the same for all of them, and worked out once
		for _, u := range q.Missing {
			table, others := u.Table, ""
			if table == "" {
				if !known {
					tables, known = j.tablesOf(q), true
				}
				others = tables
			}
			if t := j.tables[j.fold(table)]; t != nil {
				if table = t.Name; !t.Whole {
					continue
				}
			}
			j.report(Finding{Kind: KindUnknownColumn, Table: table, Column: u.Column, Other: others, N: 1, At: []Place{u.At}})
		}
	}
}

// tablesOf is the names of the tables a query uses, the first of them when
// there are many.
func (j *judge) tablesOf(q Query) string {
	const shown = 8
	seen := map[string]bool{}
	var names []string
	j.walked += len(q.Uses)
	for _, u := range q.Uses {
		if !seen[u.Table] {
			seen[u.Table] = true
			names = append(names, u.Table)
		}
	}
	slices.Sort(names)
	if len(names) > shown {
		names = append(names[:shown], "…")
	}
	return strings.Join(names, ", ")
}

func (j *judge) rollback(p *Part) {
	undone := func(m Migration) bool { return m.Down != nil && m.Down.End > m.Down.Start }
	if j.db.From != "migrations" || len(j.db.Migrations) == 0 ||
		!undoes[j.db.Tool] && !slices.ContainsFunc(j.db.Migrations, undone) {
		return
	}
	p.Applies, p.Checked = true, true
	for _, m := range j.db.Migrations {
		if p.Of++; undone(m) {
			p.Have++
			continue
		}
		name := m.Version
		if m.Name != "" {
			name = strings.TrimPrefix(name+"_"+m.Name, "_")
		}
		j.report(Finding{Kind: KindNoRollback, Other: name, At: []Place{m.Up}})
	}
}
