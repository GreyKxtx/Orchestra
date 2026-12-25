package dbschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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
		{"GO", "", "SET ANSI_NULLS ON\nGO\nCREATE TABLE [dbo].[A] (id int)\nGO\nCREATE TABLE [dbo].[B] (id int)\nGO\n", []string{"dbo.A", "dbo.B"}},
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
		{"a path of two", "CREATE TABLE p (id int); SET LOCAL search_path TO auth, public; CREATE TABLE users (i int REFERENCES p); ALTER TABLE p ADD x int; RESET search_path; CREATE TABLE q (id int)", "auth.users->p()", []string{"p", "auth.users", "q"}},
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

// Whatever a file holds, reading it ends soon: nothing in it can be cancelled.
// Each takes a second or less; the bound is for a busy machine and the race
// detector. With a cost that grew with the square or the cube most of these
// took minutes, or hours.
func TestDDL_CostIsBounded(t *testing.T) {
	many := func(n int, format string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strings.ReplaceAll(format, "#", strconv.Itoa(i)))
		}
		return b.String()
	}
	const bound = time.Minute
	for _, c := range []struct{ name, dialect, sql string }{
		{"unnamed checks", Postgres, "CREATE TABLE a (id int" + many(20000, ",CHECK(1>0)") + ")"},
		{"unnamed links", Postgres, "CREATE TABLE a (id int" + many(7500, ",FOREIGN KEY (id) REFERENCES b") + ")"},
		{"unnamed links of MySQL", MySQL, "CREATE TABLE a (id int" + many(7500, ",FOREIGN KEY (id) REFERENCES b (id)") + ")"},
		{"unnamed indexes", Postgres, "CREATE TABLE a (id int);" + many(10000, "CREATE INDEX ON a (id);")},
		{"open brackets", SQLite, many(250000, "[")},
		{"brackets with a number", SQLite, many(75000, "a[1") + "]"},
		{"comments that do not nest", SQLite, many(27500, "/* /* */ ")},
		{"indexes in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "CREATE INDEX ") + " $$"},
		{"dropped indexes in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "DROP INDEX a;") + " $$"},
		{"dropped indexes without signs in a block", Postgres, "DO $$ BEGIN IF 1 THEN " + many(20000, "DROP INDEX a ") + " $$"},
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
			done := make(chan time.Duration, 1)
			go func() {
				start := time.Now()
				toks, _ := lexFor(c.dialect, c.sql)
				s := newSchemaState(c.dialect)
				for _, stmt := range split(toks) {
					s.apply(stmt, func(start, end int) Place { return Place{Start: start, End: end} })
				}
				dialectOf(c.sql)
				done <- time.Since(start)
			}()
			select {
			case took := <-done:
				t.Logf("%d bytes in %v", len(c.sql), took)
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
