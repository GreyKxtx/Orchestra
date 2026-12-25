package dbschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// readDDL reads a text as one source of a schema, the way its callers do.
func readDDL(t testing.TB, file, sql, dialect string) *schemaState {
	t.Helper()
	toks, ok := lexFor(dialect, sql)
	if !ok {
		t.Fatalf("%s is not closed", file)
	}
	s := newSchemaState(dialect)
	for _, stmt := range split(toks) {
		s.apply(stmt, func(start, end int) Place {
			return Place{File: file, Line: 1 + strings.Count(sql[:start], "\n"), Start: start, End: end}
		})
	}
	return s
}

func readFixture(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fixtures(t *testing.T, pattern string, atLeast int) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.FromSlash(pattern))
	if err != nil || len(files) < atLeast {
		t.Fatalf("%s: %d files, %v", pattern, len(files), err)
	}
	return files
}

// SQLite is the judge: what it says of a schema it made is what was read.
func TestDDL_AgreesWithSQLite(t *testing.T) {
	for _, path := range fixtures(t, "testdata/ddl/*.sql", 12) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			sql := readFixture(t, path)
			s := readDDL(t, path, sql, SQLite)
			if !s.whole {
				t.Errorf("the schema is said to be partial: %s", s.why)
			}
			for _, tab := range s.tables {
				if !tab.Whole {
					t.Errorf("table %s is said to be partial: %s", tab.Name, tab.Why)
				}
			}
			if got, want := shapeOf(t, s.tables), shapeOf(t, sqliteTables(t, openSQLite(t, sql))); got != want {
				t.Errorf("read:\n%s\nSQLite says:\n%s", got, want)
			}
		})
	}
}

// There is no PostgreSQL or MySQL to ask here. The judge is the file beside
// the schema, written by hand from the databases' documentation: it holds what
// is read to what was meant, not to what the server would do.
func TestDDL_PostgresAndMySQL(t *testing.T) {
	for _, dialect := range []string{Postgres, MySQL} {
		for _, path := range fixtures(t, "testdata/ddl/"+dialect+"/*.sql", 2) {
			t.Run(dialect+"/"+filepath.Base(path), func(t *testing.T) {
				sql := readFixture(t, path)
				var want []Table
				dec := json.NewDecoder(strings.NewReader(readFixture(t, strings.TrimSuffix(path, ".sql")+".want.json")))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&want); err != nil {
					t.Fatal(err)
				}
				lf := strings.ReplaceAll(sql, "\r\n", "\n")
				for ends, sql := range map[string]string{"LF": lf, "CRLF": strings.ReplaceAll(lf, "\n", "\r\n")} {
					s := readDDL(t, filepath.Base(path), sql, dialect)
					if !s.whole {
						t.Errorf("%s: the schema is said to be partial: %s", ends, s.why)
					}
					// Through JSON, which leaves the offsets out: they have a test of their own.
					if got, wanted := asJSON(t, s.tables), asJSON(t, want); got != wanted {
						t.Errorf("%s: read:\n%s\nwant:\n%s", ends, got, wanted)
					}
				}
			})
		}
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func table(t *testing.T, s *schemaState, name string) Table {
	t.Helper()
	for _, tab := range s.tables {
		if tab.Name == name {
			return tab
		}
	}
	t.Fatalf("there is no table %s in %v", name, tableNames(s))
	return Table{}
}

func tableNames(s *schemaState) []string {
	names := []string{}
	for _, tab := range s.tables {
		names = append(names, tab.Name)
	}
	return names
}

func columnNames(tab Table) string {
	var names []string
	for _, c := range tab.Columns {
		names = append(names, c.Name)
	}
	return strings.Join(names, " ")
}

func TestDDL_AlterSequence(t *testing.T) {
	for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
		s := readDDL(t, "a.sql", `
CREATE TABLE a (id int PRIMARY KEY, b text, c text, a_id int REFERENCES a (id));
CREATE TABLE z (a_id int REFERENCES a (id), a_c text REFERENCES a (c));
CREATE INDEX ac ON a (c) WHERE c <> 'c';
ALTER TABLE a ADD COLUMN d text;
ALTER TABLE a RENAME COLUMN c TO cc;
ALTER TABLE a RENAME COLUMN id TO ident;
ALTER TABLE a DROP COLUMN b;
ALTER TABLE a RENAME TO aa;`, dialect)
		aa, z := table(t, s, "aa"), table(t, s, "z")
		if got := columnNames(aa); got != "ident cc a_id d" {
			t.Errorf("%s: fields of aa: %s", dialect, got)
		}
		if !reflect.DeepEqual(aa.Key, []string{"ident"}) {
			t.Errorf("%s: key %v", dialect, aa.Key)
		}
		if l := aa.Links[0]; l.Table != "aa" || l.To[0] != "ident" {
			t.Errorf("%s: the link to itself was left behind: %+v", dialect, l)
		}
		if z.Links[0].Table != "aa" || z.Links[0].To[0] != "ident" || z.Links[1].To[0] != "cc" {
			t.Errorf("%s: the links of z were left behind: %+v", dialect, z.Links)
		}
		if i := aa.Indexes[len(aa.Indexes)-1]; i.Columns[0] != "cc" || i.Where != "cc <> 'c'" {
			t.Errorf("%s: the index was left behind: %+v", dialect, i)
		}
		if !s.whole || !aa.Whole || !z.Whole {
			t.Errorf("%s: something is said to be partial", dialect)
		}
	}
	// A table made again under another name stays one table, with its links.
	s := readDDL(t, "b.sql", `
CREATE TABLE x (id INTEGER PRIMARY KEY, a TEXT);
CREATE TABLE y (x_id INTEGER REFERENCES x (id));
CREATE TABLE new_x (id INTEGER PRIMARY KEY, a TEXT, b TEXT);
INSERT INTO new_x SELECT *, NULL FROM x;
DROP TABLE x;
ALTER TABLE new_x RENAME TO x;`, SQLite)
	if got := tableNames(s); !reflect.DeepEqual(got, []string{"y", "x"}) {
		t.Errorf("tables %v", got)
	}
	if got := columnNames(table(t, s, "x")); got != "id a b" {
		t.Errorf("x has %s", got)
	}
	if l := table(t, s, "y").Links[0]; l.Table != "x" {
		t.Errorf("the link of y points at %s", l.Table)
	}
	// The other order needs the old way of renaming, which leaves links alone.
	s = readDDL(t, "c.sql", `
PRAGMA legacy_alter_table = ON;
CREATE TABLE x (id INTEGER PRIMARY KEY);
CREATE TABLE y (x_id INTEGER REFERENCES x (id));
ALTER TABLE x RENAME TO old_x;
CREATE TABLE x (id INTEGER PRIMARY KEY, a TEXT);
DROP TABLE old_x;`, SQLite)
	if l := table(t, s, "y").Links[0]; l.Table != "x" {
		t.Errorf("after a rename the old way the link of y points at %s", l.Table)
	}
}

// An index lives in the schema of its table, and is dropped by that name.
func TestDDL_IndexOfASchema(t *testing.T) {
	s := readDDL(t, "a.sql", `
CREATE TABLE audit.a (b int, c int);
CREATE TABLE d (b int);
CREATE INDEX i ON audit.a (b);
CREATE INDEX j ON audit.a (c);
CREATE INDEX i ON d (b);
ALTER INDEX audit.j RENAME TO k;
DROP INDEX audit.i;`, Postgres)
	if x := table(t, s, "audit.a").Indexes; len(x) != 1 || x[0].Name != "k" {
		t.Errorf("audit.a has %+v", x)
	}
	if x := table(t, s, "d").Indexes; len(x) != 1 || x[0].Name != "i" {
		t.Errorf("d has %+v", x)
	}
}

func TestDDL_UnknownMakesTheTablePartial(t *testing.T) {
	const made = "CREATE TABLE a (id int, b text); CREATE TABLE other (id int);\n"
	for _, c := range []struct{ name, dialect, sql, why string }{
		{"an action that is not known", Postgres, "ALTER TABLE a TRANSMOGRIFY b", WhyUnknownStatement},
		{"a statement that is not known", Postgres, "FROBNICATE TABLE a", WhyUnknownStatement},
		{"a field nothing made", Postgres, "ALTER TABLE a RENAME COLUMN nope TO c", WhyUnknownColumn},
		{"a constraint nothing made", Postgres, "ALTER TABLE a DROP CONSTRAINT nope", WhyUnknownStatement},
		{"made twice in two ways", Postgres, "CREATE TABLE a (id int, c text)", WhyDefinedTwice},
		{"a block with conditions", Postgres, "DO $$ BEGIN IF 1 = 1 THEN ALTER TABLE a ADD c int; END IF; END $$", WhyDynamicDDL},
		{"a block in a block", Postgres, "DO $$ BEGIN BEGIN ALTER TABLE a ADD c int; EXCEPTION WHEN duplicate_column THEN null; END; ALTER TABLE a ADD d int; END $$", WhyDynamicDDL},
		{"an index under a condition", Postgres, "DO $$ BEGIN IF 1 = 1 THEN CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS i ON public.a (b); END IF; END $$", WhyDynamicDDL},
		{"an index dropped under a condition", Postgres, "CREATE INDEX i ON a (b); DO $$ BEGIN IF 1 = 1 THEN DROP INDEX IF EXISTS i; END IF; END $$", WhyDynamicDDL},
		{"a routine of MySQL", MySQL, "DELIMITER //\nCREATE PROCEDURE p() BEGIN ALTER TABLE a ADD c int; END//\nDELIMITER ;", WhyDynamicDDL},
		{"made twice with another type", Postgres, "CREATE TABLE a (id text, b text)", WhyDefinedTwice},
		{"made twice with another key", Postgres, "CREATE TABLE a (id int PRIMARY KEY, b text)", WhyDefinedTwice},
		{"two tables dropped under a condition", Postgres, "CREATE TABLE z (id int); DO $$ BEGIN IF 1 = 1 THEN DROP TABLE z, a; END IF; END $$", WhyDynamicDDL},
		{"two tables renamed under a condition", MySQL, "CREATE TABLE z (id int);\nDELIMITER //\nCREATE PROCEDURE p() BEGIN RENAME TABLE z TO y, a TO x; END//\nDELIMITER ;", WhyDynamicDDL},
		{"an index renamed under a condition", Postgres, "CREATE INDEX i ON a (b); DO $$ BEGIN IF 1 = 1 THEN ALTER INDEX i RENAME TO j; END IF; END $$", WhyDynamicDDL},
		{"a list that is not closed", Postgres, "ALTER TABLE a ADD c varchar(10", WhyUnclosed},
		{"a parent added later", Postgres, "ALTER TABLE a INHERIT other", WhyCopied},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := readDDL(t, "a.sql", made+c.sql, c.dialect)
			if a := table(t, s, "a"); a.Whole || a.Why != c.why {
				t.Errorf("a: whole %v, why %q, want %q", a.Whole, a.Why, c.why)
			}
			if !table(t, s, "other").Whole {
				t.Error("the table beside it is partial too")
			}
		})
	}
	for _, c := range []struct{ name, dialect, sql, why string }{
		{"a table nothing made", SQLite, "ALTER TABLE nope ADD x int", WhyUnknownTable},
		{"an index of a table nothing made", SQLite, "CREATE INDEX i ON nope (x)", WhyUnknownTable},
		{"a statement in a string", Postgres, "DO $$ BEGIN EXECUTE 'ALTER TABLE ' || x || ' ADD y int'; END $$", WhyDynamicDDL},
		{"a statement in dollar quotes", Postgres, "DO $do$ BEGIN EXECUTE format($q$ALTER TABLE %I ADD y int$q$, x); END $do$", WhyDynamicDDL},
		{"a statement in a string with a prefix", Postgres, "DO $$ BEGIN EXECUTE E'ALTER TABLE ' || x; END $$", WhyDynamicDDL},
		{"an index in a string", Postgres, "DO $$ BEGIN EXECUTE 'CREATE UNIQUE INDEX i ON ' || x; END $$", WhyDynamicDDL},
		{"a statement in a variable", MySQL, "SET @s = 'ALTER TABLE a ADD c int'; PREPARE q FROM @s; EXECUTE q", WhyDynamicDDL},
		{"a table that cannot be read", SQLite, "CREATE TABLE", WhyUnknownStatement},
		{"a table renamed under a condition", Postgres, "DO $$ BEGIN IF 1 = 1 THEN ALTER TABLE a RENAME TO z; END IF; END $$", WhyDynamicDDL},
		{"a kind of table that is not known", Postgres, "CREATE EXTERNAL TABLE b (id int)", WhyUnknownStatement},
		{"a search path that is not a name", Postgres, "SET search_path = :schema", WhyUnknownStatement},
		{"a search path that is computed", Postgres, "SELECT set_config('search_path', current_setting('x'), false)", WhyUnknownStatement},
		{"blocks in blocks without end", Postgres, nestedBlocks(50), WhyUnknownStatement},
		{"a schema made with its tables", Postgres, "CREATE SCHEMA x CREATE TABLE y (z int)", WhyUnknownStatement},
	} {
		t.Run(c.name, func(t *testing.T) {
			if s := readDDL(t, "a.sql", made+c.sql, c.dialect); s.whole || s.why != c.why {
				t.Errorf("the schema: whole %v, why %q, want %q", s.whole, s.why, c.why)
			}
		})
	}
	for _, c := range []struct{ dialect, sql string }{
		{SQLite, "INSERT INTO a VALUES (1, 'x')"},
		{SQLite, "PRAGMA table_info(a)"},
		{Postgres, "GRANT SELECT ON a TO b"},
		{Postgres, "SET search_path = public, a"},
		{Postgres, "SET search_path TO \"$user\", public"},
		{Postgres, "SELECT pg_catalog.set_config('search_path', '', false)"},
		{Postgres, "GRANT CREATE TABLE TO b"},
		{MySQL, "ALTER TABLE a DROP INDEX i, DROP INDEX j"},
		{Postgres, "ALTER PUBLICATION p DROP TABLE a"},
		{Postgres, "CREATE FUNCTION f() RETURNS void AS $$ BEGIN ALTER TABLE a ADD c int; END $$ LANGUAGE plpgsql"},
		{Postgres, "CREATE TRIGGER t AFTER INSERT ON a EXECUTE FUNCTION f()"},
		{Postgres, "ALTER TABLE a OWNER TO b, ENABLE ROW LEVEL SECURITY, ALTER COLUMN b SET STATISTICS 5, SET (fillfactor = 70)"},
		{Postgres, "COMMENT ON COLUMN a.b IS 'x'"},
		{Postgres, "ALTER TABLE a DROP COLUMN IF EXISTS nope, DROP CONSTRAINT IF EXISTS nope"},
		{Postgres, "DO $$ BEGIN CREATE TYPE k AS ENUM ('a'); EXCEPTION WHEN duplicate_object THEN null; END $$"},
		{Postgres, "ALTER TABLE a ADD CONSTRAINT c CHECK (id > 0); ALTER TABLE a DROP CONSTRAINT c"},
		{Postgres, "CREATE TABLE IF NOT EXISTS a (z int)"},
		{Postgres, "ALTER TABLE a ADD CHECK (id > 0), ADD CHECK (b <> '' AND id > 0); ALTER TABLE a DROP CONSTRAINT a_id_check, DROP CONSTRAINT a_check"},
		{Postgres, "ALTER TABLE a ADD c text; ALTER TABLE a DROP c"},
		{SQLite, "CREATE TABLE a (id int, b text)"},
		{MySQL, "ALTER TABLE a ENGINE=InnoDB, AUTO_INCREMENT = 5, CONVERT TO CHARACTER SET utf8mb4"},
	} {
		s := readDDL(t, "a.sql", made+c.sql, c.dialect)
		if a := table(t, s, "a"); !s.whole || !a.Whole || columnNames(a) != "id b" {
			t.Errorf("%s: schema whole %v (%s), a whole %v (%s), fields %s", c.sql, s.whole, s.why, a.Whole, a.Why, columnNames(a))
		}
	}
}

func TestDDL_TempAndViewsAreNoTables(t *testing.T) {
	s := readDDL(t, "a.sql", `
CREATE TABLE a (id int, b text);
CREATE TEMP TABLE t1 (x int);
CREATE LOCAL TEMPORARY TABLE t2 AS SELECT 1;
CREATE TABLE temp.t3 (x int);
ALTER TABLE t1 ADD y int;
CREATE INDEX t1_x ON t1 (x);
CREATE OR REPLACE VIEW v AS SELECT b FROM a;
CREATE MATERIALIZED VIEW mv AS SELECT id FROM a;
CREATE INDEX mv_id ON mv (id);
DROP TABLE t1;
DROP VIEW v;`, SQLite)
	if got := tableNames(s); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("tables %v", got)
	}
	if !s.whole || !table(t, s, "a").Whole {
		t.Errorf("a schema with temporary tables is partial: %s", s.why)
	}
	// A view that is there is a place to look at when a field changes its name.
	var got []string
	for _, h := range s.hand {
		got = append(got, h.Reason+" "+h.Table+"."+h.Column)
	}
	if strings.Join(got, ", ") != "view a.id, view a." {
		t.Errorf("by hand: %v", got)
	}
}

func TestDDL_PlacesPointAtTheText(t *testing.T) {
	check := func(path, dialect string) {
		sql := readFixture(t, path)
		s := readDDL(t, path, sql, dialect)
		begins := func(what, name string, at Place) {
			if at.Start < 0 || at.End > len(sql) || at.Start >= at.End {
				t.Errorf("%s: %s %s stands at %d:%d", path, what, name, at.Start, at.End)
				return
			}
			toks, _ := lex(sql[at.Start:at.End])
			// A name with a schema before it begins with the schema.
			for len(toks) > 2 && toks[1].text == "." && !sameName(dialect, nameOf(dialect, toks[0]), name) {
				toks = toks[2:]
			}
			if _, last, ok := strings.Cut(name, "."); ok && what == "table" {
				name = last
			}
			if len(toks) == 0 || nameOf(dialect, toks[0]) != name {
				t.Errorf("%s: at the place of %s %s stands %q", path, what, name, sql[at.Start:at.End])
			}
		}
		for _, tab := range s.tables {
			begins("table", tab.Name, tab.At)
			for _, c := range tab.Columns {
				begins("field", c.Name, c.At)
			}
			for _, x := range tab.Indexes {
				if x.At.End <= x.At.Start || !strings.Contains(strings.ToUpper(sql[x.At.Start:x.At.End]), map[bool]string{true: "UNIQUE", false: ""}[x.Unique && !x.Implicit]) {
					t.Errorf("%s: index %s is said to be %q", path, x.Name, sql[x.At.Start:x.At.End])
				}
			}
			for _, l := range tab.Links {
				if !strings.Contains(strings.ToUpper(sql[l.At.Start:l.At.End]), "REFERENCES") {
					t.Errorf("%s: the link to %s is said to be %q", path, l.Table, sql[l.At.Start:l.At.End])
				}
			}
		}
	}
	for _, path := range fixtures(t, "testdata/ddl/*.sql", 12) {
		check(path, SQLite)
	}
	for _, dialect := range []string{Postgres, MySQL} {
		for _, path := range fixtures(t, "testdata/ddl/"+dialect+"/*.sql", 2) {
			check(path, dialect)
		}
	}
	// The end of a field is the end of its definition: a new one is put after it.
	const sql = "CREATE TABLE a (b text NOT NULL DEFAULT 'x' /* c */ , d int -- e\n)"
	a := table(t, readDDL(t, "a.sql", sql, SQLite), "a")
	for i, want := range []string{"b text NOT NULL DEFAULT 'x'", "d int"} {
		if at := a.Columns[i].At; sql[at.Start:at.End] != want {
			t.Errorf("the field is said to be %q, want %q", sql[at.Start:at.End], want)
		}
	}
}

func TestDialectOf(t *testing.T) {
	for _, dialect := range []string{Postgres, MySQL} {
		for _, path := range fixtures(t, "testdata/ddl/"+dialect+"/dump.sql", 1) {
			if got := dialectOf(readFixture(t, path)); got != dialect {
				t.Errorf("%s is said to be %q", path, got)
			}
		}
	}
	for _, c := range []struct{ sql, want string }{
		{"CREATE TABLE a (id INTEGER PRIMARY KEY AUTOINCREMENT)", SQLite},
		{"PRAGMA foreign_keys = ON", SQLite},
		{"CREATE TABLE a (b TEXT) WITHOUT ROWID", SQLite},
		{"CREATE TABLE a (id BIGSERIAL PRIMARY KEY)", Postgres},
		{"CREATE TABLE a (b JSONB)", Postgres},
		{"CREATE TABLE `a` (`id` int AUTO_INCREMENT)", MySQL},
		{"CREATE TABLE a (id int) ENGINE=InnoDB", MySQL},
		{"CREATE TABLE a (id int PRIMARY KEY, b text)", ""},
		{"-- AUTOINCREMENT\nCREATE TABLE a (b text DEFAULT 'BIGSERIAL')", ""},
		{"CREATE TABLE a (serial text, engine text, pragma text)", ""},
	} {
		if got := dialectOf(c.sql); got != c.want {
			t.Errorf("%s is said to be %q, want %q", c.sql, got, c.want)
		}
	}
}

func FuzzDDL(f *testing.F) {
	for _, pattern := range []string{"testdata/ddl/*.sql", "testdata/ddl/*/*.sql"} {
		files, _ := filepath.Glob(filepath.FromSlash(pattern))
		for _, path := range files {
			b, err := os.ReadFile(path)
			if err != nil {
				f.Fatal(err)
			}
			for i := range 4 {
				f.Add(string(b), i)
			}
		}
	}
	for i := range 4 {
		f.Add("BEGIN; SET LOCAL search_path = a, b; CREATE TABLE t (id int, p int REFERENCES t); SAVEPOINT s; ROLLBACK TO s; COMMIT AND CHAIN; DROP SCHEMA a CASCADE", i)
		f.Add("USE a; CREATE TABLE t (x int, KEY (x), KEY (x), UNIQUE (x)); USE b; CREATE TABLE t (x int REFERENCES a.t (x)); ALTER TABLE t DROP x; DROP DATABASE a", i)
	}
	f.Fuzz(func(t *testing.T, sql string, n int) {
		dialect := []string{SQLite, Postgres, MySQL, ""}[(n%4+4)%4]
		toks, _ := lexFor(dialect, sql)
		s := newSchemaState(dialect)
		for _, stmt := range split(toks) {
			s.apply(stmt, func(start, end int) Place {
				if start < 0 || end < start || end > len(sql) {
					t.Fatalf("a place at %d:%d in a text of %d", start, end, len(sql))
				}
				return Place{Start: start, End: end}
			})
		}
		dialectOf(sql)
	})
}

// nestedBlocks is a table made inside n DO blocks.
func nestedBlocks(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "DO $a%d$ BEGIN ", i)
	}
	b.WriteString("CREATE TABLE deep (id int)")
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "; END $a%d$", i)
	}
	return b.String()
}

// A sign left out joins two statements. What stands in both is read, and that
// something may be lost is said.
func TestDDL_MissingSignsAreSaid(t *testing.T) {
	for _, c := range []struct {
		name, dialect, sql string
		tables             []string
	}{
		{"between two tables", Postgres, "CREATE TABLE a (id int)\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"GO", "", "SET ANSI_NULLS ON\nGO\nCREATE TABLE [dbo].[A] (id int)\nGO\nCREATE TABLE [dbo].[B] (id int)\nGO\n", []string{"A", "B"}},
		{"after ALTER", Postgres, "CREATE TABLE a (id int); ALTER TABLE a ADD c int\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"after PRAGMA", SQLite, "PRAGMA foreign_keys = ON\nCREATE TABLE b (id int);", []string{"b"}},
		{"after an index", Postgres, "CREATE TABLE a (id int); CREATE INDEX i ON a (id)\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"after a trigger", SQLite, "CREATE TABLE a (id int); CREATE TRIGGER t AFTER INSERT ON a BEGIN SELECT 1; END\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"after a trigger without a body", Postgres, "CREATE TABLE a (id int); CREATE TRIGGER t AFTER INSERT ON a EXECUTE FUNCTION f()\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"after a list that is not closed", Postgres, "CREATE TABLE a (id int\nCREATE TABLE b (id int);", []string{"a", "b"}},
		{"END of a trigger", SQLite, "CREATE TABLE a (id int); CREATE TRIGGER t AFTER INSERT ON a BEGIN SELECT 1; CREATE TABLE b (id int); ALTER TABLE a ADD z int;", []string{"a", "b"}},
		{"END of two triggers", SQLite, strings.Repeat("CREATE TRIGGER t AFTER INSERT ON a BEGIN SELECT 1; ", 20) + "CREATE TABLE b (id int);", []string{"b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := readDDL(t, "a.sql", c.sql, c.dialect)
			if s.whole {
				t.Error("the schema is said to be whole")
			}
			if got := tableNames(s); !reflect.DeepEqual(got, c.tables) {
				t.Errorf("tables %v, want %v", got, c.tables)
			}
			for _, tab := range s.tables {
				for _, col := range tab.Columns {
					if !strings.EqualFold(col.Type, "int") {
						t.Errorf("%s.%s has the type %q", tab.Name, col.Name, col.Type)
					}
				}
			}
		})
	}
	s := readDDL(t, "a.sql", "CREATE TABLE a (id int)\nCREATE INDEX i ON a (id);", Postgres)
	if a := table(t, s, "a"); len(a.Indexes) != 1 || s.whole {
		t.Errorf("the index is lost: %+v, schema whole %v", a.Indexes, s.whole)
	}
	for sql, whole := range map[string]string{
		"CREATE TABLE a (id int, b text; CREATE TABLE b (id int);":  "b",
		"CREATE TABLE a (id int), c text); CREATE TABLE b (id int)": "b",
	} {
		s := readDDL(t, "a.sql", sql, SQLite)
		if a := table(t, s, "a"); a.Whole || a.Why != WhyUnclosed || !table(t, s, whole).Whole {
			t.Errorf("%s: a whole %v, why %q", sql, a.Whole, a.Why)
		}
	}
	s = readDDL(t, "a.sql", "CREATE TABLE a (id int, b int, ID text)", SQLite)
	if a := table(t, s, "a"); a.Whole || a.Why != WhyDefinedTwice {
		t.Errorf("a field is written twice: whole %v, why %q", a.Whole, a.Why)
	}
}

// A field called begin does not open the body of a trigger or a function.
func TestDDL_BeginIsAlsoAName(t *testing.T) {
	for _, c := range []struct{ dialect, sql string }{
		{SQLite, "CREATE TABLE a (id int, begin int); CREATE TRIGGER t AFTER UPDATE OF begin ON a BEGIN SELECT 1; END;"},
		{SQLite, "CREATE TABLE a (id int, begin int); CREATE TRIGGER t AFTER UPDATE OF id, begin ON a WHEN new.begin > 1 BEGIN UPDATE a SET begin = new.begin, id = (SELECT begin FROM a); END;"},
		{Postgres, "CREATE TABLE a (id int); CREATE FUNCTION f(begin date) RETURNS int LANGUAGE sql AS $$ select 1 $$;"},
		{MySQL, "CREATE TABLE a (id int); CREATE PROCEDURE p() BEGIN BEGIN SELECT 1; END; IF 1 THEN BEGIN SELECT 2; END; END IF; END;"},
	} {
		s := readDDL(t, "a.sql", c.sql+" CREATE TABLE b (id int);", c.dialect)
		if got := tableNames(s); !s.whole || !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Errorf("%s: tables %v, whole %v (%s)", c.sql, got, s.whole, s.why)
		}
	}
}

// links writes every link of the schema as table->target(fields).
func links(s *schemaState) string {
	var out []string
	for _, tab := range s.tables {
		for _, l := range tab.Links {
			out = append(out, tab.Name+"->"+l.Table+"("+strings.Join(l.To, " ")+")")
		}
	}
	return strings.Join(out, ", ")
}

func TestDDL_CascadeTakesTheLinksToo(t *testing.T) {
	const made = `
CREATE TABLE a (id int PRIMARY KEY, c int UNIQUE, d int);
CREATE UNIQUE INDEX a_d ON a (d);
CREATE TABLE b (x int REFERENCES a (c), x2 int REFERENCES a (id), x3 int REFERENCES a, x4 int REFERENCES a (d), x5 int REFERENCES other (c));
`
	for sql, want := range map[string]string{
		"ALTER TABLE a DROP COLUMN c CASCADE":           "b->a(id), b->a(), b->a(d), b->other(c)",
		"ALTER TABLE a DROP COLUMN id CASCADE":          "b->a(c), b->a(d), b->other(c)",
		"ALTER TABLE a DROP CONSTRAINT a_pkey CASCADE":  "b->a(c), b->a(d), b->other(c)",
		"ALTER TABLE a DROP CONSTRAINT a_c_key CASCADE": "b->a(id), b->a(), b->a(d), b->other(c)",
		"DROP INDEX a_d CASCADE":                        "b->a(c), b->a(id), b->a(), b->other(c)",
		"DROP TABLE a CASCADE":                          "b->other(c)",
		"ALTER TABLE a DROP CONSTRAINT a_pkey":          "b->a(c), b->a(id), b->a(), b->a(d), b->other(c)",
	} {
		s := readDDL(t, "a.sql", made+sql, Postgres)
		if got := links(s); got != want || !s.whole {
			t.Errorf("%s leaves %s, want %s", sql, got, want)
		}
	}
	// Two links of one field: the one that is dropped is the one that goes.
	s := readDDL(t, "a.sql", made+"ALTER TABLE b ADD CONSTRAINT second FOREIGN KEY (x) REFERENCES z (id); ALTER TABLE b DROP CONSTRAINT second", Postgres)
	if got := links(s); strings.Contains(got, "->z") || !strings.HasPrefix(got, "b->a(c)") {
		t.Errorf("the wrong link was dropped: %s", got)
	}
}

func TestDDL_Schemas(t *testing.T) {
	for _, c := range []struct {
		name, sql, links string
		tables           []string
	}{
		{"a schema dropped", "CREATE TABLE x.a (id int); CREATE TABLE b (i int REFERENCES x.a); DROP SCHEMA IF EXISTS x CASCADE", "", []string{"b"}},
		{"public dropped", "CREATE TABLE x.a (id int); CREATE TABLE b (i int); DROP SCHEMA public CASCADE", "", []string{"x.a"}},
		{"a schema that is not empty stays", "CREATE TABLE x.a (id int); DROP SCHEMA x", "", []string{"x.a"}},
		{"a schema renamed", "CREATE TABLE x.a (id int); CREATE TABLE b (i int REFERENCES x.a (id), j int REFERENCES x.c (id)); ALTER SCHEMA x RENAME TO y", "b->y.a(id), b->y.c(id)", []string{"y.a", "b"}},
		{"the search path", "SET search_path = auth, pg_catalog; CREATE TABLE users (id int PRIMARY KEY, boss int REFERENCES users); ALTER TABLE users ADD x int; CREATE INDEX i ON users (x); ALTER TABLE users RENAME TO people; ALTER TABLE people RENAME TO users; DROP INDEX i; SET search_path = public; CREATE TABLE p (u int REFERENCES auth.users (id))", "auth.users->auth.users(), p->auth.users(id)", []string{"auth.users", "p"}},
		{"a path of two", "CREATE TABLE p (id int); BEGIN; SET LOCAL search_path TO auth, public; CREATE TABLE users (i int REFERENCES p); ALTER TABLE p ADD x int; RESET search_path; CREATE TABLE q (id int)", "auth.users->p()", []string{"p", "auth.users", "q"}},
		{"the path of a dump", "SELECT pg_catalog.set_config('search_path', 'auth', false); CREATE TABLE users (id int); SELECT set_config('search_path', '', false); CREATE TABLE p (id int)", "", []string{"auth.users", "p"}},
	} {
		s := readDDL(t, "a.sql", c.sql, Postgres)
		if got := tableNames(s); !reflect.DeepEqual(got, c.tables) || links(s) != c.links || !s.whole {
			t.Errorf("%s: tables %v, links %q, whole %v (%s)", c.name, got, links(s), s.whole, s.why)
		}
		for _, tab := range s.tables {
			if !tab.Whole || len(tab.Indexes) > 0 && !tab.Indexes[0].Implicit {
				t.Errorf("%s: %+v", c.name, tab)
			}
		}
	}
}

func TestDDL_IndexesOfOneName(t *testing.T) {
	for dialect, want := range map[string]int{"": 1, MySQL: 1, SQLite: 0} {
		s := readDDL(t, "a.sql", "CREATE TABLE a (u int); CREATE TABLE b (u int); CREATE INDEX i ON a (u); CREATE INDEX i ON b (u);", dialect)
		if got := len(table(t, s, "b").Indexes); got != want {
			t.Errorf("%q: b has %d indexes, want %d", dialect, got, want)
		}
	}
}

// MySQL runs what stands in /*! … */, so it is read.
func TestDDL_ExecutableComments(t *testing.T) {
	const sql = "/*!40101 SET NAMES utf8 */;\nCREATE TABLE a (id int /*!80023 INVISIBLE */) /*!50100 PARTITION BY HASH (id) */;\n" +
		"/*!50001 CREATE TABLE b (id int) */;\n/*!50001 ALTER TABLE a ADD c int */; /*M!100100 ALTER TABLE a ADD d int */;\n" +
		"/*! CREATE TABLE e (x int); CREATE TABLE f (x int) */;\n/* CREATE TABLE no (id int) */;"
	for _, dialect := range []string{MySQL, ""} {
		s := readDDL(t, "a.sql", sql, dialect)
		if got := tableNames(s); !s.whole || !reflect.DeepEqual(got, []string{"a", "b", "e", "f"}) || columnNames(s.tables[0]) != "id c d" {
			t.Errorf("%q: tables %v, a has %s, whole %v (%s)", dialect, got, columnNames(s.tables[0]), s.whole, s.why)
		}
		if len(s.tables) < 2 {
			continue
		}
		if at := s.tables[1].At; sql[at.Start:at.Start+4] != "b (i" || at.Line != 3 {
			t.Errorf("b is said to stand at %q in line %d", sql[at.Start:at.End], at.Line)
		}
	}
	if s := readDDL(t, "a.sql", sql, Postgres); !reflect.DeepEqual(tableNames(s), []string{"a"}) || columnNames(s.tables[0]) != "id" {
		t.Errorf("PostgreSQL runs no comment: %v", tableNames(s))
	}
	if got := dialectOf("/*!40101 SET NAMES utf8 */; CREATE TABLE a (id int);"); got != MySQL {
		t.Errorf("the comment of a MySQL dump is said to be %q", got)
	}
}

func TestDDL_EscapedQuoteBeforeACommentSign(t *testing.T) {
	const sql = "CREATE TABLE a (n text COMMENT 'user\\'s -- login',\n e text);"
	if a := table(t, readDDL(t, "a.sql", sql, MySQL), "a"); columnNames(a) != "n e" || !a.Whole {
		t.Errorf("a has %s, whole %v", columnNames(a), a.Whole)
	}
}

func TestDDL_SelectIntoMakesATable(t *testing.T) {
	s := readDDL(t, "a.sql", "CREATE TABLE a (id int); SELECT * INTO b FROM a; SELECT id INTO TEMP c FROM a; WITH x AS (SELECT 1) INSERT INTO a SELECT * FROM x", Postgres)
	if got := tableNames(s); !reflect.DeepEqual(got, []string{"a", "b"}) || table(t, s, "b").Why != WhyCopied || !s.whole {
		t.Errorf("tables %v, b %+v", got, s.tables[len(s.tables)-1])
	}
}

// An index goes with a field its expression or its condition is about, and no
// other does.
func TestDDL_ExpressionIndexGoesWithItsField(t *testing.T) {
	s := readDDL(t, "a.sql", `
CREATE TABLE a (id int, e text, f text, g text);
CREATE INDEX by_e ON a (lower(e));
CREATE INDEX by_f ON a (id) WHERE f <> 'e';
CREATE INDEX by_g ON a (lower(g));
ALTER INDEX by_e RENAME TO by_ee;
ALTER TABLE a RENAME COLUMN e TO ee;
ALTER TABLE a DROP COLUMN ee;
ALTER TABLE a DROP COLUMN f;`, Postgres)
	if a := table(t, s, "a"); len(a.Indexes) != 1 || a.Indexes[0].Name != "by_g" || !a.Whole {
		t.Errorf("a has %+v, whole %v", a.Indexes, a.Whole)
	}
}

func TestDDL_IndexMethod(t *testing.T) {
	for _, c := range []struct{ dialect, sql, want string }{
		{Postgres, "CREATE TABLE a (b text); CREATE INDEX i ON a USING GIN (b); CREATE INDEX j ON a (b); CREATE INDEX k ON a USING hash (b)", "gin,,hash"},
		{MySQL, "CREATE TABLE a (b text, KEY i (b) USING BTREE, KEY i2 USING HASH (b), FULLTEXT KEY j (b), SPATIAL INDEX k (b)); CREATE FULLTEXT INDEX l ON a (b); CREATE INDEX m USING BTREE ON a (b); CREATE INDEX n ON a (b) USING HASH; ALTER TABLE a ADD FULLTEXT (b)", "btree,hash,fulltext,spatial,fulltext,btree,hash,fulltext"},
		{MySQL, "CREATE TABLE a (b int, PRIMARY KEY (b) USING BTREE, UNIQUE KEY i (b) USING HASH)", "btree,hash"},
	} {
		var got []string
		for _, x := range table(t, readDDL(t, "a.sql", c.sql, c.dialect), "a").Indexes {
			got = append(got, x.Method)
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%s: %q, want %q", c.sql, got, c.want)
		}
	}
}

// Whatever a file holds, reading it ends soon and keeps little: nothing in it
// can be cancelled. The counted work must stop at its bound, which a loop that
// counts and never looks does not; the clock and the memory are for what is not
// counted at all. Each shape takes about a second or less, and the clock's
// bound leaves the rest to a busy machine and the race detector.
func TestDDL_CostIsBounded(t *testing.T) {
	many := func(n int, format string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strings.ReplaceAll(format, "#", strconv.Itoa(i)))
		}
		return b.String()
	}
	long := func(n int) string { return strings.Repeat("n", n) }
	const (
		bound  = 15 * time.Second
		excess = maxWork / 20 // what one step taken whole may go over
		kept   = 64 << 20
		made   = 768 << 20 // most of it let go again at once
	)
	for _, c := range []struct{ name, dialect, sql string }{
		{"unnamed checks", Postgres, "CREATE TABLE a (id int" + many(20000, ",CHECK(1>0)") + ")"},
		{"unnamed links", Postgres, "CREATE TABLE a (id int" + many(7500, ",FOREIGN KEY (id) REFERENCES b") + ")"},
		{"unnamed links of MySQL", MySQL, "CREATE TABLE a (id int" + many(7500, ",FOREIGN KEY (id) REFERENCES b (id)") + ")"},
		{"unnamed indexes", Postgres, "CREATE TABLE a (id int);" + many(10000, "CREATE INDEX ON a (id);")},
		{"unnamed indexes dropped and made again", Postgres, "CREATE TABLE a (id int);" + many(3000, "CREATE INDEX ON a (id);") + many(3000, "DROP INDEX a_id_idx#;CREATE INDEX ON a (id);")},
		{"unnamed keys of MySQL", MySQL, "CREATE TABLE a (id int" + many(20000, ",KEY (id)") + ")"},
		{"unnamed uniques of MySQL", MySQL, "CREATE TABLE a (id int" + many(20000, ",UNIQUE (id)") + ")"},
		{"a long name and unnamed checks", Postgres, "CREATE TABLE " + long(80000) + " (id int" + many(8000, ",CHECK(1>0)") + ")"},
		{"a long name and unnamed links of MySQL", MySQL, "CREATE TABLE " + long(80000) + " (id int" + many(3000, ",FOREIGN KEY (id) REFERENCES b (id)") + ")"},
		{"a long name and unnamed keys of MySQL", MySQL, "CREATE TABLE a (" + long(80000) + " int, KEY (" + long(80000) + ")" + many(8000, ",UNIQUE ((a+#))") + ")"},
		{"a long schema on the path", Postgres, "SET search_path = " + long(80000) + ";" + many(5000, "CREATE TABLE t#(a int);")},
		{"a long database", MySQL, "USE a;USE " + long(80000) + ";" + many(5000, "CREATE TABLE t#(a int);")},
		{"a table renamed to a long name", SQLite, "CREATE TABLE a(b int" + many(8000, ",c# int REFERENCES a") + ");ALTER TABLE a RENAME TO " + long(80000)},
		{"a field of a condition renamed to a long name", Postgres, "CREATE TABLE a(b int);CREATE INDEX i ON a(b) WHERE " + many(20000, "b+") + "b;ALTER TABLE a RENAME b TO " + long(80000)},
		{"a path of one schema many times", Postgres, "SET search_path = " + many(10000, "a,") + "a;CREATE VIEW v AS SELECT " + many(20000, "b,") + "b"},
		{"a path of many schemas", Postgres, "SET search_path = " + many(10000, "s#,") + "a;CREATE VIEW v AS SELECT " + many(20000, "b,") + "b"},
		{"dropped indexes and a long path", Postgres, "SET search_path = " + many(5000, "s#,") + "a;" + many(5000, "CREATE TABLE t#(a int);") + many(2000, "DROP INDEX i#;")},
		{"a schema dropped", Postgres, many(8000, "CREATE TABLE t#(a int PRIMARY KEY REFERENCES t1);") + "DROP SCHEMA public CASCADE"},
		{"a schema dropped again and again", Postgres, many(5000, "CREATE TABLE t#(a int);") + many(8000, "DROP SCHEMA x CASCADE;")},
		{"a schema with views dropped", Postgres, "CREATE TABLE a(b int);" + many(5000, "CREATE VIEW v# AS SELECT b,b FROM a;") + "DROP SCHEMA public CASCADE"},
		{"a schema renamed", Postgres, many(8000, "CREATE TABLE x.t#(a int REFERENCES x.t1);") + "ALTER SCHEMA x RENAME TO y"},
		{"a schema renamed again and again", Postgres, many(4000, "CREATE TABLE x.t#(a int REFERENCES x.t1);") + many(3000, "ALTER SCHEMA x RENAME TO y;ALTER SCHEMA y RENAME TO x;")},
		{"a field of many checks dropped", Postgres, "CREATE TABLE a (id int, b int" + many(30000, ",CHECK(b>0)") + ");ALTER TABLE a DROP b"},
		{"a field of many links dropped", Postgres, "CREATE TABLE a (id int, b int" + many(10000, ",FOREIGN KEY (b) REFERENCES c") + ");ALTER TABLE a DROP b CASCADE"},
		{"links that lean on a table dropped", Postgres, "CREATE TABLE c (id int); CREATE TABLE a (b int" + many(10000, ",FOREIGN KEY (b) REFERENCES c") + ");DROP TABLE c CASCADE"},
		{"tables dropped", Postgres, many(8000, "CREATE TABLE t#(a int);") + many(8000, "DROP TABLE t#;")},
		{"a view of many tables with one field", SQLite, many(3000, "CREATE TABLE t#(a int);") + "CREATE VIEW v AS SELECT " + many(20000, "a,") + many(3000, "t#,") + "a"},
		{"views made again and again", SQLite, "CREATE TABLE a(b int);" + many(5000, "CREATE VIEW v# AS SELECT b,b,b FROM a;") + many(5000, "DROP VIEW v#;")},
		{"wide rules", Postgres, "CREATE TABLE a (id int" + many(400, ",UNIQUE("+many(400, "c#,")+"id)") + ")"},
		{"a wide key and a field dropped", MySQL, "CREATE TABLE a (" + many(300, "c# int,") + "PRIMARY KEY (" + many(300, "c#,") + "id)" + many(200, ",KEY k# ("+strings.ReplaceAll(many(200, "c@,"), "@", "")+"id)") + ");" + many(300, "ALTER TABLE a DROP c#;")},
		{"a table made again and again", Postgres, "CREATE TABLE a (b int, c int" + many(10000, ",CHECK(1>0)") + ");" + many(8000, "CREATE TABLE a(b int, c int);CREATE INDEX ON a(b);")},
		{"quoted fields", Postgres, "CREATE TABLE a (x int" + many(20000, ",\"C#\" int") + ")"},
		{"long names that begin alike", SQLite, "CREATE TABLE a (x int" + many(200, ","+long(1000)+"# int") + many(200, ",UNIQUE("+long(1000)+"#)") + ")"},
		{"a long condition renamed there and back", Postgres, "CREATE TABLE a(b int, c int);CREATE INDEX i ON a(b) WHERE b" + many(8000, "+b") + ";" + many(1500, "ALTER TABLE a RENAME b TO q;ALTER TABLE a RENAME q TO b;")},
		{"many uniques and a field dropped", Postgres, "CREATE TABLE a(b int, c int" + many(80, ",c# int") + many(6000, ",UNIQUE(c#,b)") + ");" + many(1500, "ALTER TABLE a ADD d int UNIQUE;ALTER TABLE a DROP d CASCADE;")},
		{"links dropped one by one", Postgres, "CREATE TABLE a(b int" + many(2500, ",FOREIGN KEY(b) REFERENCES a(b)") + ");" + many(1500, "ALTER TABLE a DROP CONSTRAINT a_b_fkey#;")},
		{"different uniques of MySQL", MySQL, "CREATE TABLE a(b int, c int" + many(80, ",c# int") + many(6000, ",UNIQUE(c1,x#)") + ");"},
		{"open brackets", SQLite, many(250000, "[")},
		{"brackets in brackets", Postgres, "CREATE TABLE a (b int); CREATE INDEX i ON a " + many(100000, "(") + "b" + many(100000, ")")},
		{"brackets with a number", SQLite, many(75000, "a[1") + "]"},
		{"comments that do not nest", SQLite, many(27500, "/* /* */ ")},
		{"indexes in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "CREATE INDEX ") + " $$"},
		{"dropped indexes in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "DROP INDEX a;") + " $$"},
		{"dropped indexes without signs in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "DROP INDEX a ") + " $$"},
		{"dropped indexes of many tables in a block", Postgres, many(5000, "CREATE TABLE t#(a int);") + "DO $$ BEGIN IF 1 THEN " + many(10000, "DROP INDEX a;") + " $$"},
		{"blocks in blocks", Postgres, nestedBlocks(8000)},
		{"fields", SQLite, "CREATE TABLE a (x int" + many(20000, ",c# int") + ")"},
		{"tables", Postgres, many(7500, "CREATE TABLE t#(a int PRIMARY KEY);")},
		{"tables and views", SQLite, many(3000, "CREATE TABLE t#(a int);CREATE VIEW v# AS SELECT a,b,c,d,e FROM t#;")},
		{"renames", Postgres, "CREATE TABLE t0(a int);" + many(2500, "CREATE TABLE u#(a int REFERENCES t0);") + many(5000, "ALTER TABLE t0 RENAME a TO b;ALTER TABLE t0 RENAME b TO a;")},
		{"routines without an end", SQLite, many(10000, "CREATE TRIGGER t BEGIN;")},
		{"statements without a sign between", SQLite, many(10000, "CREATE TABLE t#(a int) ")},
		{"dots", Postgres, "CREATE TABLE a (id int); FROBNICATE " + many(100000, "a.")},
	} {
		t.Run(c.name, func(t *testing.T) {
			type result struct {
				s          *schemaState
				took       time.Duration
				kept, made uint64
			}
			done := make(chan result, 1)
			go func() {
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				start := time.Now()
				toks, _ := lexFor(c.dialect, c.sql)
				s := newSchemaState(c.dialect)
				s.work = maxWork - maxWork/part
				for _, stmt := range split(toks) {
					s.apply(stmt, func(start, end int) Place { return Place{Start: start, End: end} })
				}
				dialectOf(c.sql)
				r := result{s: s, took: time.Since(start)}
				runtime.ReadMemStats(&after)
				r.made = after.TotalAlloc - before.TotalAlloc
				runtime.GC()
				runtime.ReadMemStats(&after)
				if after.HeapAlloc > before.HeapAlloc {
					r.kept = after.HeapAlloc - before.HeapAlloc
				}
				done <- r
			}()
			select {
			case r := <-done:
				t.Logf("%d KB in %v, %d steps, %d MB kept, %d MB made", len(c.sql)>>10, r.took, r.s.work, r.kept>>20, r.made>>20)
				if r.s.work > maxWork+excess {
					t.Errorf("%d steps, the bound is %d", r.s.work, maxWork)
				}
				if r.kept > kept || r.made > made {
					t.Errorf("%d MB are kept, %d MB made", r.kept>>20, r.made>>20)
				}
				if r.s.work >= maxWork && r.s.whole {
					t.Error("the bound is reached and the schema is said to be whole")
				}
				runtime.KeepAlive(r.s)
			case <-time.After(bound):
				t.Fatalf("%d bytes are not read in %v", len(c.sql), bound)
			}
		})
	}
}

// The work one schema may take is bounded, and one that reaches the bound says so.
func TestDDL_TooLargeIsSaid(t *testing.T) {
	s := newSchemaState(SQLite)
	s.work = maxWork
	toks, _ := lex("CREATE TABLE a (id int, b int); CREATE TABLE b (id int)")
	for _, stmt := range split(toks) {
		s.apply(stmt, func(start, end int) Place { return Place{} })
	}
	if s.whole || s.why != WhyTooLarge {
		t.Errorf("whole %v, why %q", s.whole, s.why)
	}
}

// The bound is for files made to be slow: a schema larger than any that people
// keep is read whole, far below it.
func TestDDL_ALargeSchemaIsWhole(t *testing.T) {
	var b strings.Builder
	for i := range 1000 {
		n := strconv.Itoa(i)
		b.WriteString("CREATE TABLE t" + n + " (id bigserial PRIMARY KEY, a text UNIQUE, b text, c int, d int, e int, f int, up bigint REFERENCES t" + n + ");\n" +
			"CREATE INDEX ON t" + n + " (b);\nALTER TABLE t" + n + " ADD FOREIGN KEY (c) REFERENCES t0 (id);\n")
		if i%3 == 0 {
			b.WriteString("ALTER TABLE t" + n + " RENAME COLUMN d TO dd;\nALTER TABLE t" + n + " DROP COLUMN b CASCADE;\nDROP INDEX IF EXISTS t" + n + "_b_idx;\n")
		}
	}
	for _, dialect := range []string{Postgres, MySQL, SQLite, ""} {
		toks, _ := lexFor(dialect, b.String())
		s := newSchemaState(dialect)
		for _, stmt := range split(toks) {
			s.apply(stmt, func(start, end int) Place { return Place{Start: start, End: end} })
		}

		if !s.whole || len(s.tables) != 1000 || s.work > maxWork/10 {
			t.Errorf("%q: whole %v (%s), %d tables, %d steps", dialect, s.whole, s.why, len(s.tables), s.work)
		}
	}
}

// What is read when the bound is reached may be half done, so no table is said
// to be whole.
func TestDDL_TooLargeLeavesNoTableWhole(t *testing.T) {
	s := readDDL(t, "a.sql", "CREATE TABLE a (id int); CREATE TABLE b (id int)", Postgres)
	s.work = maxWork - 1
	toks, _ := lex("ALTER TABLE a RENAME id TO x")
	s.apply(toks, func(start, end int) Place { return Place{} })
	for _, tab := range s.tables {
		if tab.Whole || tab.Why != WhyTooLarge {
			t.Errorf("%s: whole %v, why %q", tab.Name, tab.Whole, tab.Why)
		}
	}
}

// PostgreSQL cuts the names it makes up to 63 bytes: the longer of the table
// and the fields gives way, the end of the name never does.
func TestDDL_MadeUpNamesAreCut(t *testing.T) {
	table63, field40 := strings.Repeat("t", 63), strings.Repeat("f", 40)
	for _, c := range []struct{ table, field, rule, name string }{
		{table63, "a", "UNIQUE", strings.Repeat("t", 57) + "_a_key"},
		{table63, field40, "UNIQUE", strings.Repeat("t", 29) + "_" + strings.Repeat("f", 29) + "_key"},
		{table63, field40, "REFERENCES x", strings.Repeat("t", 29) + "_" + strings.Repeat("f", 28) + "_fkey"},
		{table63, "a", "PRIMARY KEY", strings.Repeat("t", 58) + "_pkey"},
		{strings.Repeat("ж", 31), "a", "UNIQUE", strings.Repeat("ж", 28) + "_a_key"},
	} {
		s := readDDL(t, "a.sql", "CREATE TABLE "+c.table+" ("+c.field+" int "+c.rule+"); ALTER TABLE "+c.table+" DROP CONSTRAINT "+c.name, Postgres)
		if tab := s.tables[0]; !tab.Whole || len(tab.Indexes)+len(tab.Links) > 0 {
			t.Errorf("%s of %s: %s is not found, there is %v", c.rule, c.table, c.name, s.rules)
		}
	}
	// The number is of the end of the name.
	s := readDDL(t, "a.sql", "CREATE TABLE "+table63+" (a int); CREATE INDEX ON "+table63+" (a); CREATE INDEX ON "+table63+" (a);", Postgres)
	if x := s.tables[0].Indexes; len(x) != 2 || x[0].Name != strings.Repeat("t", 57)+"_a_idx" || x[1].Name != strings.Repeat("t", 56)+"_a_idx1" {
		t.Errorf("indexes %+v", x)
	}
}

// The head of what mariadb-dump writes. The first comment has the version
// 999999, which no server reaches, and no ";" after it.
func TestDDL_MariaDBDumpIsWhole(t *testing.T) {
	for _, first := range []string{"/*!999999\\- enable the sandbox mode */ ", "/*M!999999\\- enable the sandbox mode */ "} {
		sql := first + `
-- MariaDB dump 10.19-11.4.2-MariaDB, for debian-linux-gnu (x86_64)
--
-- Host: localhost    Database: shop
-- ------------------------------------------------------

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET NAMES utf8mb4 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*M!100616 SET @OLD_NOTE_VERBOSITY=@@NOTE_VERBOSITY, NOTE_VERBOSITY=0 */;

DROP TABLE IF EXISTS ~users~;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE ~users~ (
  ~id~ int(11) NOT NULL AUTO_INCREMENT,
  ~boss~ int(11) DEFAULT NULL,
  PRIMARY KEY (~id~),
  KEY ~boss~ (~boss~),
  CONSTRAINT ~users_ibfk_1~ FOREIGN KEY (~boss~) REFERENCES ~users~ (~id~)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_uca1400_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

LOCK TABLES ~users~ WRITE;
/*!40000 ALTER TABLE ~users~ DISABLE KEYS */;
INSERT INTO ~users~ VALUES (1,NULL);
/*!40000 ALTER TABLE ~users~ ENABLE KEYS */;
UNLOCK TABLES;
`
		sql = strings.ReplaceAll(sql, "~", "`")
		if got := dialectOf(sql); got != MySQL {
			t.Errorf("%s: the dialect is said to be %q", first, got)
		}
		for _, dialect := range []string{MySQL, ""} {
			s := readDDL(t, "a.sql", sql, dialect)
			if users := table(t, s, "users"); !s.whole || !users.Whole || columnNames(users) != "id boss" || links(s) != "users->users(id)" {
				t.Errorf("%s %q: whole %v (%s), %+v", first, dialect, s.whole, s.why, users)
			}
		}
	}
	const short = "/*M!999999\\- enable the sandbox mode */ CREATE TABLE a (id int);"
	if got := dialectOf(short); got != MySQL {
		t.Errorf("the first comment alone is said to be %q", got)
	}
	if s := readDDL(t, "a.sql", short, MySQL); !s.whole || !reflect.DeepEqual(tableNames(s), []string{"a"}) {
		t.Errorf("after the first comment: tables %v, whole %v (%s)", tableNames(s), s.whole, s.why)
	}
}

func TestDDL_PathOfATransaction(t *testing.T) {
	const after = "CREATE TABLE b (id int); CREATE TABLE c (x int REFERENCES public.b (id));"
	for _, c := range []struct {
		name, sql string
		tables    []string
		whole     bool
	}{
		{"COMMIT", "BEGIN; SET LOCAL search_path = app; CREATE TABLE a (id int); COMMIT;", []string{"app.a", "b", "c"}, true},
		{"END", "START TRANSACTION; SET LOCAL search_path = app; CREATE TABLE a (id int); END;", []string{"app.a", "b", "c"}, true},
		{"set_config", "BEGIN; SELECT set_config('search_path', 'app', true); CREATE TABLE a (id int); COMMIT;", []string{"app.a", "b", "c"}, true},
		{"set_config of the session", "BEGIN; SELECT set_config('search_path', 'app', false); COMMIT; CREATE TABLE a (id int); SET search_path = public;", []string{"app.a", "b", "c"}, true},
		{"ROLLBACK", "BEGIN; SET LOCAL search_path = app; ROLLBACK;", []string{"b", "c"}, true},
		{"ROLLBACK of a SET", "BEGIN; SET search_path = app; ROLLBACK;", []string{"b", "c"}, true},
		{"SET stays after COMMIT", "BEGIN; SET search_path = app; COMMIT; CREATE TABLE a (id int); RESET search_path;", []string{"app.a", "b", "c"}, true},
		{"SET, then LOCAL", "BEGIN; SET search_path = app; SET LOCAL search_path = other; CREATE TABLE a (id int); COMMIT; CREATE TABLE a (id int); RESET ALL;", []string{"other.a", "app.a", "b", "c"}, true},
		{"the earlier path comes back", "SET search_path = one; BEGIN; SET LOCAL search_path = two; COMMIT; CREATE TABLE a (id int); SET search_path TO DEFAULT;", []string{"one.a", "b", "c"}, true},
		{"AND CHAIN", "BEGIN; SET LOCAL search_path = app; COMMIT AND CHAIN; SET LOCAL search_path = two; CREATE TABLE a (id int); COMMIT;", []string{"two.a", "b", "c"}, true},
		{"a block is a transaction", "DO $$ BEGIN SET LOCAL search_path = app; CREATE TABLE a (id int); END $$;", []string{"app.a", "b", "c"}, true},
		{"ROLLBACK TO", "BEGIN; SAVEPOINT s; SET LOCAL search_path = app; ROLLBACK TO s; COMMIT;", []string{"b", "c"}, false},
		{"ROLLBACK TO, the path is as it was", "BEGIN; SAVEPOINT s; ROLLBACK TO SAVEPOINT s; COMMIT;", []string{"b", "c"}, true},
		// It has no effect, unless who runs the file does so in a transaction.
		{"outside of one", "SET LOCAL search_path = app;", []string{"b", "c"}, false},
		{"outside of one, to the same path", "SET LOCAL search_path = public;", []string{"b", "c"}, true},
		{"a block that decides", "DO $$ BEGIN IF x THEN PERFORM set_config('search_path', 'app', false); END IF; END $$;", []string{"b", "c"}, false},
	} {
		s := readDDL(t, "a.sql", c.sql+after, Postgres)
		if got := tableNames(s); !reflect.DeepEqual(got, c.tables) || links(s) != "c->b(id)" || s.whole != c.whole {
			t.Errorf("%s: tables %v, links %s, whole %v (%s)", c.name, got, links(s), s.whole, s.why)
		}
	}
}

// A path no one writes is not followed to its end, and a schema named twice
// counts once.
func TestDDL_LongPath(t *testing.T) {
	twice := strings.Repeat("a, b, ", 50)
	s := readDDL(t, "a.sql", "CREATE TABLE c.x (id int); SET search_path = "+twice+"c; CREATE TABLE t (id int REFERENCES x)", Postgres)
	if !s.whole || links(s) != "a.t->c.x()" {
		t.Errorf("whole %v, links %s", s.whole, links(s))
	}
	var many strings.Builder
	for i := range 100 {
		many.WriteString("s" + strconv.Itoa(i) + ", ")
	}
	s = readDDL(t, "a.sql", "SET search_path = "+many.String()+"c; CREATE TABLE t (id int)", Postgres)
	if s.whole || !reflect.DeepEqual(tableNames(s), []string{"s0.t"}) {
		t.Errorf("whole %v, tables %v", s.whole, tableNames(s))
	}
}

// The table a link stands in is there already for the server.
func TestDDL_LinkToTheTableBeingMade(t *testing.T) {
	const a = "CREATE TABLE a (id int PRIMARY KEY); "
	for sql, want := range map[string]string{
		a + "SET search_path = auth, public; CREATE TABLE a (id int PRIMARY KEY, p int REFERENCES a (id))":                                 "auth.a->auth.a(id)",
		a + "SET search_path = auth, public; CREATE TABLE a (id int, p int, FOREIGN KEY (p) REFERENCES a (id))":                            "auth.a->auth.a(id)",
		a + "SET search_path = public, auth; CREATE TABLE auth.a (id int PRIMARY KEY, p int REFERENCES a (id))":                            "auth.a->a(id)",
		a + "SET search_path = other, auth, public; CREATE TABLE auth.a (id int PRIMARY KEY, p int REFERENCES a (id))":                     "auth.a->auth.a(id)",
		a + "SET search_path = auth, public; CREATE TABLE a (id int, p int REFERENCES public.a (id)); CREATE TABLE b (i int REFERENCES a)": "auth.a->a(id), auth.b->auth.a()",
	} {
		s := readDDL(t, "a.sql", sql, Postgres)
		if got := links(s); got != want || !s.whole {
			t.Errorf("%s: links %s, want %s, whole %v", sql, got, want, s.whole)
		}
	}
}

// USE says which database a plain name belongs to. The first one is the home:
// its tables are written without it.
func TestDDL_UseDatabase(t *testing.T) {
	const users = "CREATE TABLE users (id int PRIMARY KEY); "
	for _, c := range []struct {
		name, sql, links string
		tables           []string
		whole            bool
	}{
		{"one", "CREATE DATABASE shop; USE shop; " + users + "CREATE TABLE o (u int REFERENCES shop.users (id), v int REFERENCES users (id));", "o->users(id), o->users(id)", []string{"users", "o"}, true},
		{"quoted, in another case", "USE `Shop`; " + users + "ALTER TABLE `shop`.`users` ADD x int;", "", []string{"users"}, true},
		{"the same twice", "USE shop; " + users + "USE SHOP; CREATE TABLE o (u int REFERENCES users (id));", "o->users(id)", []string{"users", "o"}, true},
		{"two", "USE a; " + users + "USE b; " + users + "CREATE TABLE o (u int REFERENCES users (id), v int REFERENCES a.users (id)); ALTER TABLE users ADD x int; ALTER TABLE users RENAME TO people; RENAME TABLE people TO men; USE a; CREATE TABLE p (u int REFERENCES users (id), v int REFERENCES b.men (id));",
			"b.o->b.men(id), b.o->users(id), p->users(id), p->b.men(id)", []string{"users", "b.men", "b.o", "p"}, true},
		{"a database dropped", "USE a; " + users + "USE b; " + users + "DROP DATABASE a;", "", []string{"b.users"}, true},
		{"a transaction rolled back", "USE a; " + users + "START TRANSACTION; USE b; ROLLBACK; " + users, "", []string{"users", "b.users"}, true},
		{"the first is only passed through", "USE mysql; CREATE USER x; USE shop; " + users + "CREATE TABLE o (u int REFERENCES shop.users (id)); USE mysql; CREATE TABLE m (id int);", "o->users(id)", []string{"users", "o", "mysql.m"}, true},
		{"the first table is of another", "USE a; CREATE TABLE b.t (id int); " + users + "USE b; CREATE TABLE o (u int REFERENCES t (id), v int REFERENCES a.users (id));", "b.o->b.t(id), b.o->users(id)", []string{"b.t", "users", "b.o"}, true},
		{"after tables of who knows where", users + "USE shop; CREATE TABLE o (u int REFERENCES users (id));", "o->users(id)", []string{"users", "o"}, false},
	} {
		for _, dialect := range []string{MySQL, ""} {
			s := readDDL(t, "a.sql", c.sql, dialect)
			if got := tableNames(s); !reflect.DeepEqual(got, c.tables) || links(s) != c.links || s.whole != c.whole {
				t.Errorf("%s, %q: tables %v, links %s, whole %v (%s)", c.name, dialect, got, links(s), s.whole, s.why)
			}
			for _, tab := range s.tables {
				if !tab.Whole {
					t.Errorf("%s, %q: %s is not whole: %s", c.name, dialect, tab.Name, tab.Why)
				}
			}
		}
	}
}

// MySQL names a key after its first field, and puts a number after a name that
// is taken.
func TestDDL_UnnamedKeysOfMySQL(t *testing.T) {
	names := func(s *schemaState) string {
		var out []string
		for _, x := range s.tables[0].Indexes {
			if !x.Implicit {
				out = append(out, x.Name+"("+strings.Join(x.Columns, " ")+")")
			}
		}
		return strings.Join(out, ", ")
	}
	for sql, want := range map[string]string{
		"CREATE TABLE t (a int, b int, KEY (a, b), KEY (a), INDEX (A), KEY (b))":                           "a(a b), a_2(a), a_3(a), b(b)",
		"CREATE TABLE t (a int, b int, KEY (a, b)); ALTER TABLE t ADD KEY (a); ALTER TABLE t DROP KEY a_2": "a(a b)",
		"CREATE TABLE t (a int, KEY a_2 (a), KEY (a), KEY (a))":                                            "a_2(a), a(a), a_3(a)",
		"CREATE TABLE t (a int, KEY ((a + 1)), KEY ((a + 2)))":                                             "functional_index(), functional_index_2()",
		"CREATE TABLE t (a int, UNIQUE KEY (a), KEY (a))":                                                  "a(a), a_2(a)",
	} {
		s := readDDL(t, "a.sql", sql, MySQL)
		if got := names(s); got != want || !s.whole || !s.tables[0].Whole {
			t.Errorf("%s: %s, want %s, whole %v", sql, got, want, s.tables[0].Whole)
		}
	}
	// A UNIQUE takes a name from the same ones.
	s := readDDL(t, "a.sql", "CREATE TABLE t (a int UNIQUE, b int, KEY (a), UNIQUE (a, b)); ALTER TABLE t DROP INDEX a_3", MySQL)
	if tab := s.tables[0]; names(s) != "a_2(a)" || len(tab.Indexes) != 2 || !tab.Whole {
		t.Errorf("indexes %+v, whole %v", tab.Indexes, tab.Whole)
	}
}

// What a ROLLBACK takes back is in the model as if it had stayed, so neither
// the tables it is about nor the schema are said to be whole.
func TestDDL_RollbackOfDDL(t *testing.T) {
	const made = "CREATE TABLE a (id int PRIMARY KEY, x int); CREATE TABLE b (i int REFERENCES a (id)); CREATE INDEX i ON a (x); "
	for _, c := range []struct {
		sql    string
		doubts string // the tables that are not whole
		whole  bool
	}{
		{"BEGIN; CREATE TABLE c (id int); ROLLBACK;", "c", false},
		{"BEGIN; SELECT * INTO c FROM a; ROLLBACK;", "c", false},
		{"BEGIN; DROP TABLE a; ROLLBACK;", "", false},
		{"BEGIN; DROP TABLE a CASCADE; ROLLBACK;", "b", false},
		{"BEGIN; DROP SCHEMA public CASCADE; ROLLBACK;", "", false},
		{"BEGIN; ALTER TABLE a ADD y int; ROLLBACK;", "a", false},
		{"BEGIN; ALTER TABLE a RENAME TO c; ROLLBACK;", "c b", false},
		{"BEGIN; ALTER TABLE a RENAME id TO y; ROLLBACK;", "a b", false},
		{"BEGIN; ALTER SCHEMA public RENAME TO z; ROLLBACK;", "z.a z.b", false},
		{"BEGIN; CREATE INDEX j ON b (i); ROLLBACK;", "b", false},
		{"BEGIN; DROP INDEX i; ABORT;", "a", false},
		{"BEGIN; ALTER INDEX i RENAME TO j; ROLLBACK;", "a", false},
		{"BEGIN; DO $$ BEGIN ALTER TABLE a ADD y int; END $$; ROLLBACK;", "a", false},
		{"BEGIN; SAVEPOINT s; ALTER TABLE b ADD y int; ROLLBACK TO SAVEPOINT s; COMMIT;", "b", false},
		{"BEGIN; ALTER TABLE a ADD y int; COMMIT; BEGIN; INSERT INTO a VALUES (1); ROLLBACK;", "", true},
		{"BEGIN; ALTER TABLE a ADD y int; COMMIT AND CHAIN; ALTER TABLE b ADD y int; ROLLBACK;", "b", false},
		{"BEGIN; DROP INDEX IF EXISTS no; DROP TABLE IF EXISTS no; CREATE VIEW v AS SELECT id FROM a; ROLLBACK;", "", true},
	} {
		s := readDDL(t, "a.sql", made+c.sql, Postgres)
		var doubts []string
		for _, tab := range s.tables {
			if !tab.Whole && tab.Why != WhyCopied && tab.Why != WhyUnknownStatement {
				t.Errorf("%s: %s: %s", c.sql, tab.Name, tab.Why)
			}
			if !tab.Whole {
				doubts = append(doubts, tab.Name)
			}
		}
		if got := strings.Join(doubts, " "); got != c.doubts || s.whole != c.whole {
			t.Errorf("%s: %q are not whole, want %q, the schema whole %v", c.sql, got, c.doubts, s.whole)
		}
	}
	// SQLite takes it back as well. MySQL does not: every such statement commits.
	for dialect, whole := range map[string]bool{SQLite: false, "": false, MySQL: true} {
		s := readDDL(t, "a.sql", "BEGIN; CREATE TABLE a (id int); ROLLBACK;", dialect)
		if a := table(t, s, "a"); a.Whole != whole || s.whole != whole {
			t.Errorf("%q: a whole %v, the schema %v, want %v", dialect, a.Whole, s.whole, whole)
		}
	}
}

// dbo of SQL Server is the schema of a plain name.
func TestDDL_Dbo(t *testing.T) {
	s := readDDL(t, "a.sql", "USE [Shop]; CREATE TABLE [dbo].[A] (id int); CREATE TABLE B (x int REFERENCES A (id), y int REFERENCES Shop.dbo.A (id)); ALTER TABLE dbo.B ADD z int", "")
	if !s.whole || !reflect.DeepEqual(tableNames(s), []string{"A", "B"}) || links(s) != "B->A(id), B->A(id)" {
		t.Errorf("tables %v, links %s, whole %v (%s)", tableNames(s), links(s), s.whole, s.why)
	}
	s = readDDL(t, "a.sql", "CREATE TABLE a (id int); CREATE TABLE dbo.a (x int)", Postgres)
	if !s.whole || !reflect.DeepEqual(tableNames(s), []string{"a", "dbo.a"}) || !s.tables[0].Whole {
		t.Errorf("in PostgreSQL it is a schema as any other: tables %v", tableNames(s))
	}
}

// PostgreSQL keeps 63 bytes of a name. The model shows it as it is written.
func TestDDL_LongNamesOfPostgres(t *testing.T) {
	long := strings.Repeat("t", 70)
	s := readDDL(t, "a.sql", "CREATE TABLE "+long+" ("+long+" int UNIQUE); CREATE TABLE b (x int REFERENCES "+long[:63]+" ("+long[:65]+")); ALTER TABLE "+long[:64]+" ADD y int;", Postgres)
	if !s.whole || !reflect.DeepEqual(tableNames(s), []string{long, "b"}) || columnNames(s.tables[0]) != long+" y" {
		t.Errorf("tables %v, whole %v (%s)", tableNames(s), s.whole, s.why)
	}
	for _, c := range []struct {
		dialect, a, b string
		same          bool
	}{
		{Postgres, long, long[:63], true},
		{Postgres, long, long[:62], false},
		{Postgres, long, strings.ToUpper(long[:63]) + "x", true},
		{Postgres, `"` + long + `"`, long[:63], true},
		{Postgres, "auth." + long, "auth." + long[:63], true},
		{Postgres, "auth." + long, "auth2." + long, false},
		{Postgres, long + ".a", long[:63] + ".a", true},
		{Postgres, long + ".a", long + ".b", false},
		{Postgres, `"A` + long + `".b`, `"A` + long[:62] + `"."b"`, true},
		{Postgres, strings.Repeat("ж", 32), strings.Repeat("ж", 31), true},
		{SQLite, long, long[:63], false},
	} {
		if got := sameName(c.dialect, c.a, c.b); got != c.same {
			t.Errorf("%s and %s in %s: same %v", c.a, c.b, c.dialect, got)
		}
		if c.dialect == Postgres && (foldPostgres(c.a) == foldPostgres(c.b)) != c.same {
			t.Errorf("%s and %s do not fold as they compare", c.a, c.b)
		}
	}
}

// Every file is read by a session of its own; the home database stays.
func TestDDL_NewFile(t *testing.T) {
	read := func(dialect string, files ...string) *schemaState {
		s := newSchemaState(dialect)
		for _, sql := range files {
			s.newFile()
			toks, _ := lexFor(dialect, sql)
			for _, stmt := range split(toks) {
				s.apply(stmt, func(start, end int) Place { return Place{Start: start, End: end} })
			}
		}
		return s
	}
	for _, c := range []struct {
		name, dialect string
		files         []string
		tables        []string
	}{
		{"the path", Postgres, []string{"SET search_path = app; CREATE TABLE a (id int)", "CREATE TABLE b (id int)"}, []string{"app.a", "b"}},
		{"a transaction", Postgres, []string{"CREATE TABLE a (id int); BEGIN", "ROLLBACK; CREATE TABLE b (id int)"}, []string{"a", "b"}},
		{"a temporary table", Postgres, []string{"CREATE TABLE a (id int); CREATE TEMP TABLE a (id int)", "DROP TABLE a; CREATE TABLE b (id int)"}, []string{"b"}},
		{"the home database", MySQL, []string{"USE shop; CREATE TABLE a (id int); USE other; CREATE TABLE a (id int)", "CREATE TABLE b (id int)", "USE shop; CREATE TABLE c (id int); CREATE TABLE shop.d (id int)"}, []string{"a", "other.a", "b", "c", "d"}},
		{"a database without tables", MySQL, []string{"USE mysql; CREATE USER x", "USE shop; CREATE TABLE a (id int)"}, []string{"a"}},
	} {
		if s := read(c.dialect, c.files...); !s.whole || !reflect.DeepEqual(tableNames(s), c.tables) {
			t.Errorf("%s: tables %v, want %v, whole %v (%s)", c.name, tableNames(s), c.tables, s.whole, s.why)
		}
	}
	if s := read(SQLite, "PRAGMA legacy_alter_table = ON", ""); s.legacyRename {
		t.Error("a PRAGMA is of its session")
	}
}

// What stands after a field of an index stays with the field.
func TestDDL_OptionsOfAnIndex(t *testing.T) {
	const table = "CREATE TABLE t (a text, b text, c text);"
	for _, c := range []struct{ dialect, sql, want string }{
		{Postgres, "CREATE INDEX i ON t (a ASC, b)", `["a" "b"] []`},
		{Postgres, "CREATE INDEX i ON t (a text_pattern_ops, lower(b), c DESC)", `["a" "" "c"] ["text_pattern_ops" "" "DESC"]`},
		{Postgres, `CREATE INDEX i ON t (a COLLATE "C") INCLUDE (b) WHERE c > 1`, `["a"] ["COLLATE \"C\" INCLUDE (b)"]`},
		{SQLite, "CREATE INDEX i ON t ((a) DESC)", `["a"] ["DESC"]`},
		{MySQL, "CREATE INDEX i ON t (a, b(10), c DESC); ALTER TABLE t DROP COLUMN a", `["b" "c"] ["(10)" "DESC"]`},
		{MySQL, "CREATE INDEX i ON t (a, b(10), c); ALTER TABLE t DROP COLUMN b", `["a" "c"] []`},
		{MySQL, "ALTER TABLE t ADD UNIQUE KEY i (a(5), b)", `["a" "b"] ["(5)" ""]`},
	} {
		x := readDDL(t, "a.sql", table+c.sql, c.dialect).tables[0].Indexes[0]
		if got := fmt.Sprintf("%q %q", x.Columns, x.Options); got != c.want {
			t.Errorf("%s: %s, want %s", c.sql, got, c.want)
		}
	}
}
