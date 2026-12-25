package dbschema

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// A name no database takes is cut, and the table that has one is not whole:
// whatever goes over its names would otherwise pay for their length every time.
func TestDDL_VeryLongNamesAreCut(t *testing.T) {
	long := strings.Repeat("n", 100000)
	for _, c := range []struct{ name, dialect, sql, table string }{
		{"a table", SQLite, "CREATE TABLE " + long + " (id int PRIMARY KEY)", ""},
		{"a table in quotes", Postgres, `CREATE TABLE "` + strings.ToUpper(long) + `" (id int PRIMARY KEY)`, ""},
		{"a virtual table", SQLite, "CREATE VIRTUAL TABLE a USING fts5(" + long + ")", "a"},
		{"a field", SQLite, "CREATE TABLE a (id int, " + long + " int)", "a"},
		{"a field added", Postgres, "CREATE TABLE a (id int); ALTER TABLE a ADD " + long + " int", "a"},
		{"a field renamed", Postgres, "CREATE TABLE a (id int); ALTER TABLE a RENAME id TO " + long, "a"},
		{"a table renamed", Postgres, "CREATE TABLE a (id int); ALTER TABLE a RENAME TO " + long, ""},
		{"an index", Postgres, "CREATE TABLE a (id int); CREATE INDEX " + long + " ON a (id)", "a"},
		{"an index renamed", Postgres, "CREATE TABLE a (id int); CREATE INDEX i ON a (id); ALTER INDEX i RENAME TO " + long, "a"},
		{"a key of MySQL", MySQL, "CREATE TABLE a (id int, KEY " + long + " (id))", "a"},
		{"a constraint", Postgres, "CREATE TABLE a (id int, CONSTRAINT " + long + " CHECK (id > 0))", "a"},
		{"a constraint renamed", Postgres, "CREATE TABLE a (id int, CONSTRAINT c CHECK (id > 0)); ALTER TABLE a RENAME CONSTRAINT c TO " + long, "a"},
		{"a schema", Postgres, "CREATE TABLE " + long + ".a (id int)", ""},
		{"a schema on the path", Postgres, "SET search_path = " + long + "; CREATE TABLE a (id int)", ""},
		{"a schema renamed", Postgres, "CREATE TABLE x.a (id int); ALTER SCHEMA x RENAME TO " + long, ""},
		{"another database", MySQL, "USE a; CREATE TABLE b.t (id int); USE " + long + "; CREATE TABLE a (id int)", ""},
		{"the table of a link", SQLite, "CREATE TABLE a (id int REFERENCES " + long + " (id))", "a"},
		{"the field of a link", SQLite, "CREATE TABLE a (id int REFERENCES b (" + long + "))", "a"},
	} {
		s := readDDL(t, "a.sql", c.sql, c.dialect)
		tab := &s.tables[len(s.tables)-1]
		if tab.Whole || tab.Why != WhyTooLarge || c.table != "" && tab.Name != c.table {
			t.Errorf("%s: %.40s is whole %v, why %q", c.name, tab.Name, tab.Whole, tab.Why)
		}
		eachNameOf(s.tables, func(name string) {
			if len(name) > 2*(maxNameLen+len(cutMark))+1 {
				t.Errorf("%s: a name of %d bytes is kept", c.name, len(name))
			}
		})
		for _, rules := range s.rules {
			for _, r := range rules {
				if len(r.name) > 2*maxNameLen {
					t.Errorf("%s: a rule has a name of %d bytes", c.name, len(r.name))
				}
			}
		}
	}
	// As long as a name may be, and in letters of several bytes.
	for _, name := range []string{strings.Repeat("n", maxNameLen), strings.Repeat("ж", maxNameLen/2)} {
		s := readDDL(t, "a.sql", "CREATE TABLE "+name+" ("+name+" int, CONSTRAINT "+name+" UNIQUE ("+name+"))", SQLite)
		if tab := s.tables[0]; !tab.Whole || tab.Name != name || tab.Columns[0].Name != name {
			t.Errorf("a name of %d bytes: whole %v, %.20s", len(name), tab.Whole, tab.Name)
		}
	}
}

func eachNameOf(tables []Table, visit func(name string)) {
	for _, tab := range tables {
		visit(tab.Name)
		for _, c := range tab.Columns {
			visit(c.Name)
		}
		for _, x := range tab.Indexes {
			visit(x.Name)
			for _, c := range x.Columns {
				visit(c)
			}
		}
		for _, l := range tab.Links {
			visit(l.Table)
			for _, c := range append(l.To, l.Columns...) {
				visit(c)
			}
		}
	}
}

// The steps of reading a table with many links do not grow with its name, and
// neither does what is allocated for judging many uses of it.
func TestLongNames_CostNothingPerUse(t *testing.T) {
	read := func(name string) *schemaState {
		return readDDL(t, "a.sql", "CREATE TABLE "+name+" (id int PRIMARY KEY, f int"+strings.Repeat(", FOREIGN KEY (id) REFERENCES "+"b (id)", 2000)+")", SQLite)
	}
	short, long := read(strings.Repeat("n", 200)), read(strings.Repeat("n", 400000))
	if long.work > short.work*2 {
		t.Errorf("%d steps with a long name, %d with a short one", long.work, short.work)
	}

	const uses = 5000
	filters, missing := "", ""
	for i := range uses {
		filters += " AND f > 1"
		missing += fmt.Sprintf(", no%d", i)
	}
	made := func(name string) (bytes uint64, found int) {
		s := readDDL(t, "a.sql", "CREATE TABLE "+name+" (id int PRIMARY KEY, f int)", SQLite)
		db := Database{ID: "db", Dialect: SQLite, Tables: s.tables, Whole: true}
		sql := "SELECT id" + missing + " FROM " + name + " WHERE 1" + filters
		toks, _ := lexFor(SQLite, sql)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		q := Query{Whole: true, Func: "f"}
		q.Uses, q.Missing, db.ByHand = readQuery(toks, db.Tables, SQLite)
		db.Queries = []Query{q}
		_, findings := Judge([]Database{db})
		runtime.ReadMemStats(&after)
		for _, u := range append(q.Uses, q.Missing...) {
			if len(u.Table) > 2*maxNameLen || len(u.Column) > 2*maxNameLen {
				t.Fatalf("a use keeps a name of %d bytes", len(u.Table)+len(u.Column))
			}
		}
		return after.TotalAlloc - before.TotalAlloc, len(findings)
	}
	shortBytes, found := made(strings.Repeat("n", 200))
	if found < uses {
		t.Fatalf("%d findings, want one for each of %d fields that are not there", found, uses)
	}
	if longBytes, _ := made(strings.Repeat("n", 400000)); longBytes > shortBytes*2 {
		t.Errorf("%d KB are allocated with a long name, %d KB with a short one", longBytes>>10, shortBytes>>10)
	}
}

// Names in Go code are cut as well: a function, the rows of a list of fields.
func TestGoText_VeryLongNamesAreCut(t *testing.T) {
	long := strings.Repeat("n", 100000)
	f := readGoText(t, goSource(`func (s *`+long+`) `+long+`() { db.Exec("SELECT id FROM users") }
var added = []struct{ table, column, def string }{{"`+long+`", "`+long+`", "int"}}`), nil)
	if len(f.Texts) != 1 || len(f.Lists) != 1 {
		t.Fatalf("%d texts, %d lists", len(f.Texts), len(f.Lists))
	}
	row := f.Lists[0].Rows[0]
	for what, name := range map[string]string{"function": f.Texts[0].Func, "table": row.Table, "field": row.Column} {
		if len(name) > 2*(maxNameLen+len(cutMark))+1 || !wasCut(name) {
			t.Errorf("the %s has a name of %d bytes, cut %v", what, len(name), wasCut(name))
		}
	}
}
