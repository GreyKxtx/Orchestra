package dbschema

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// readDDL reads a text as one source of a schema, the way its callers do.
func readDDL(t testing.TB, file, sql, dialect string) *schemaState {
	t.Helper()
	toks, ok := lex(sql)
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
		{Postgres, "SET search_path = a"},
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
			for i := range 3 {
				f.Add(string(b), i)
			}
		}
	}
	f.Fuzz(func(t *testing.T, sql string, n int) {
		toks, _ := lex(sql)
		s := newSchemaState([]string{SQLite, Postgres, MySQL, ""}[(n%4+4)%4])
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
