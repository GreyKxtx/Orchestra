package dbschema

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// files is a project in memory.
type files map[string]string

func (f files) input() Input {
	in := Input{Read: func(path string) ([]byte, error) {
		src, ok := f[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(src), nil
	}}
	for path := range f {
		in.Files = append(in.Files, path)
	}
	return in
}

func readAll(t testing.TB, in Input) []Database {
	t.Helper()
	dbs, err := NewReader().Read(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return dbs
}

func readOne(t testing.TB, f files) Database {
	t.Helper()
	dbs := readAll(t, f.input())
	if len(dbs) != 1 {
		t.Fatalf("%d databases, want 1: %+v", len(dbs), dbs)
	}
	return dbs[0]
}

// namesOf is the tables of a database by their folded names.
func namesOf(db *Database) map[string]*Table {
	names := map[string]*Table{}
	for i := range db.Tables {
		names[foldAs(db.Dialect, db.Tables[i].Name)] = &db.Tables[i]
	}
	return names
}

// tablesIn is the tables of a database, each with its fields: "users(id, name)".
// One that is not whole has "?" and the reason after it.
func tablesIn(db Database) string {
	var out []string
	for _, t := range db.Tables {
		var columns []string
		for _, c := range t.Columns {
			columns = append(columns, c.Name)
		}
		s := t.Name + "(" + strings.Join(columns, ", ") + ")"
		if !t.Whole {
			s += "? " + t.Why
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, "; ")
}

func handsOf(db Database) string {
	var out []string
	for _, h := range db.ByHand {
		s := h.Reason
		if h.Table != "" {
			s += " " + h.Table
		}
		if h.Column != "" {
			s += "." + h.Column
		}
		out = append(out, fmt.Sprintf("%s %s:%d", s, h.At.File, h.At.Line))
	}
	return strings.Join(out, "; ")
}

func goFileOf(body string) string {
	return "package store\n\n" + strings.ReplaceAll(body, "~", "`") + "\n"
}

// folderInput is a folder of the disk with line ends as git keeps them.
func folderInput(t testing.TB, root string) Input {
	t.Helper()
	in := Input{Read: func(path string) ([]byte, error) {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		return []byte(strings.ReplaceAll(string(src), "\r\n", "\n")), err
	}}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		in.Files = append(in.Files, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// The graph this repository keeps of a project is made by strings of Go: tables
// dropped above the place where they are made, fields added from a list,
// temporary views with the names of the tables.
func TestRead_OwnGraphSchema(t *testing.T) {
	dbs := readAll(t, folderInput(t, "../ckg"))
	if len(dbs) != 1 {
		t.Fatalf("%d databases, want 1", len(dbs))
	}
	db := dbs[0]
	t.Logf("%s %s whole=%v %s\n%s\n%s", db.ID, db.Dialect, db.Whole, db.Why, strings.ReplaceAll(tablesIn(db), "; ", "\n"), strings.ReplaceAll(handsOf(db), "; ", "\n"))
	if !db.Whole || db.Dialect != SQLite || db.From != "go" {
		t.Errorf("whole %v (%s), dialect %q, from %q", db.Whole, db.Why, db.Dialect, db.From)
	}
	byName := namesOf(&db)
	for _, name := range []string{"nodes", "edges", "files", "embedding_cache"} {
		if tab := byName[name]; tab == nil || !tab.Whole {
			t.Errorf("table %s: %+v", name, tab)
		}
	}
	for name := range byName {
		if strings.HasPrefix(name, "ov_") || name == "memory_keep" {
			t.Errorf("%s is temporary, and taken for a table", name)
		}
	}
	links := 0
	for _, l := range byName["edges"].Links {
		if l.Table == "nodes" {
			links++
		}
	}
	if links != 2 {
		t.Errorf("%d links from edges to nodes, want 2", links)
	}
	if !slices.ContainsFunc(byName["files"].Columns, func(c Column) bool { return c.Name == "package_fqn" }) {
		t.Error("files has no package_fqn")
	}
	for _, q := range db.Queries {
		for _, u := range q.Missing {
			t.Errorf("%s:%d: %s.%s is said to be missing", u.At.File, u.At.Line, u.Table, u.Column)
		}
	}
}

// projectShape is all that was read of a project, with what the JSON of the
// model leaves out.
type projectShape struct {
	Database
	Queries []queryShape `json:"queries,omitempty"`
	Whole   bool         `json:"whole"`
}

type queryShape struct {
	At      Place
	Func    string `json:",omitempty"`
	Whole   bool
	Uses    []string `json:",omitempty"`
	Missing []string `json:",omitempty"`
}

func shapesOf(dbs []Database) []projectShape {
	out := []projectShape{}
	names := func(uses []Use) (out []string) {
		for _, u := range uses {
			out = append(out, fmt.Sprintf("%s %s.%s :%d", u.How, u.Table, u.Column, u.At.Line))
		}
		return out
	}
	for _, db := range dbs {
		s := projectShape{Database: db, Whole: db.Whole}
		for _, q := range db.Queries {
			s.Queries = append(s.Queries, queryShape{q.At, q.Func, q.Whole, names(q.Uses), names(q.Missing)})
		}
		out = append(out, s)
	}
	return out
}

func TestRead_Projects(t *testing.T) {
	for _, root := range fixtures(t, "testdata/projects/*", 8) {
		t.Run(filepath.Base(root), func(t *testing.T) {
			in := folderInput(t, root)
			in.Files = slices.DeleteFunc(in.Files, func(f string) bool { return f == "want.json" })
			got := asJSON(t, shapesOf(readAll(t, in)))
			want := strings.ReplaceAll(readFixture(t, filepath.Join(root, "want.json")), "\r\n", "\n")
			if got != want {
				t.Errorf("read:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

const usersUp = "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT);\n"

// What undoes a migration is looked at for being there, and never run.
func TestRead_DownNeverFeedsTheSchema(t *testing.T) {
	const down = "DROP TABLE users;\nCREATE TABLE old (id INTEGER PRIMARY KEY);\n"
	section := func(up, back string) string { return up + "\n" + usersUp + "\n" + back + "\n" }
	for _, c := range []struct {
		name string
		f    files
		tool string
		down bool
	}{
		{"pairs", files{"m/1_a.up.sql": usersUp, "m/1_a.down.sql": down}, ToolMigrate, true},
		{"pairs, nothing in it", files{"m/1_a.up.sql": usersUp, "m/1_a.down.sql": "-- no\n"}, ToolMigrate, false},
		{"pairs, a way back alone", files{"m/1_a.up.sql": usersUp, "m/2_b.down.sql": down}, ToolMigrate, false},
		{"goose", files{"m/1_a.sql": section("-- +goose Up", "-- +goose Down\n"+down)}, ToolGoose, true},
		{"goose, nothing in it", files{"m/1_a.sql": section("-- +goose Up", "-- +goose Down")}, ToolGoose, false},
		{"goose, SELECT 1", files{"m/1_a.sql": section("-- +goose Up", "-- +goose Down\nSELECT 1;")}, ToolGoose, false},
		{"goose, the way back first", files{"m/1_a.sql": "-- +goose Down\n" + down + "-- +goose Up\n" + usersUp}, ToolGoose, true},
		{"goose, no way back", files{"m/1_a.sql": section("-- +goose Up", "")}, ToolGoose, false},
		{"dbmate", files{"m/1_a.sql": section("-- migrate:up transaction:false", "-- migrate:down\n"+down)}, ToolDbmate, true},
		{"dbmate, SELECT 1", files{"m/1_a.sql": section("-- migrate:up", "-- migrate:down\nselect 'x';")}, ToolDbmate, false},
		{"sql-migrate", files{"m/1_a.sql": section("-- +migrate Up", "-- +migrate Down notransaction\n"+down)}, ToolSQLMigrate, true},
		{"flyway", files{"m/V1__a.sql": usersUp, "m/U1__a.sql": down}, ToolFlyway, true},
		{"flyway, SELECT 1", files{"m/V1__a.sql": usersUp, "m/U1__a.sql": "SELECT 1;"}, ToolFlyway, false},
		{"numbered", files{"m/1_a.sql": usersUp, "m/1_a_rollback.sql": down}, ToolNumbered, true},
		{"a folder for the way back", files{"m/1_a.sql": usersUp, "m/down/1_a.sql": down}, ToolNumbered, true},
		{"two folders", files{"m/up/1_a.sql": usersUp, "m/down/1_a.sql": down}, ToolNumbered, true},
		{"a folder for each", files{"m/20240101000000_a/up.sql": usersUp, "m/20240101000000_a/down.sql": down}, ToolNumbered, true},
		{"prisma", files{"m/20240101000000_a/migration.sql": usersUp, "m/20240101000000_a/down.sql": down}, "", true},
		{"no number", files{"m/schema.sql": usersUp, "m/schema.down.sql": down, "m/rollback.sql": down}, "", false},
		{"in Go", files{"m/m.go": goFileOf("func Up(q func(string)) { q(~" + usersUp + "~) }\nfunc Down(q func(string)) { q(~" + down + "~) }")}, "", false},
		{"in a field of Go", files{"m/m.go": goFileOf("type step struct{ Up, Down string }\nvar steps = []step{{Up: ~" + usersUp + "~, Down: ~" + down + "~}}")}, "", false},
	} {
		db := readOne(t, c.f)
		if got := tablesIn(db); got != "users(id, name)" || !db.Whole {
			t.Errorf("%s: %s, whole %v (%s)", c.name, got, db.Whole, db.Why)
		}
		if c.tool != "" && db.Tool != c.tool {
			t.Errorf("%s: the tool is %q, want %q", c.name, db.Tool, c.tool)
		}
		if db.From != "migrations" {
			continue
		}
		m := db.Migrations[0]
		if len(db.Migrations) != 1 || (m.Down != nil && m.Down.End > m.Down.Start) != c.down {
			t.Errorf("%s: %d migrations, the first %+v, can be undone %v", c.name, len(db.Migrations), m, m.Down)
		}
		if src := c.f[m.Up.File]; !strings.Contains(src[m.Up.Start:m.Up.End], usersUp) || strings.Contains(src[m.Up.Start:m.Up.End], "old") {
			t.Errorf("%s: the step is at %+v", c.name, m.Up)
		}
	}
}

func TestRead_TenComesAfterNine(t *testing.T) {
	last := func(names ...string) string {
		f := files{}
		for i, name := range names {
			f["m/"+name] = fmt.Sprintf("ALTER TABLE t RENAME COLUMN c%d TO c%d;", i, i+1)
		}
		f["m/"+names[0]] = "CREATE TABLE t (c1 int);"
		db := readOne(t, f)
		if !db.Whole || len(db.Migrations) != len(names) {
			t.Errorf("%v: whole %v (%s), %d migrations", names, db.Whole, db.Why, len(db.Migrations))
		}
		return tablesIn(db)
	}
	for _, c := range [][]string{
		{"1_a.sql", "9_b.sql", "10_c.sql", "100_d.sql"},
		{"001_a.up.sql", "0009_b.up.sql", "10_c.up.sql"},
		{"V1__a.sql", "V1.2__b.sql", "V1.10__c.sql", "V2__d.sql"},
		{"V1_1__a.sql", "V1.1.1__b.sql", "V1.2__c.sql"},
		{"20240101000000_a.sql", "20240101000001_b.sql", "99999999999999999999999999_c.sql"},
		{"2024-01-31_a.sql", "2024-02-01_b.sql", "2025-01-01_c.sql"},
		{"2024-01-31-10-00-00_a.sql", "2024-01-31-11-00-00_b.sql"},
	} {
		if got, want := last(c...), fmt.Sprintf("t(c%d)", len(c)); got != want {
			t.Errorf("%v: %s, want %s", c, got, want)
		}
	}
	db := readOne(t, files{"m/V1__a.sql": "CREATE TABLE t (a int);", "m/R__b.sql": "CREATE INDEX t_b ON t (b);", "m/V2__c.sql": "ALTER TABLE t ADD COLUMN b int;"})
	if !db.Whole || len(db.Tables[0].Indexes) != 1 || len(db.Migrations) != 2 {
		t.Errorf("what is run again comes before the rest: %+v", db)
	}
}

func TestRead_TwoMigrationsWithOneNumberMakeItPartial(t *testing.T) {
	for _, f := range []files{
		{"m/1_a.sql": usersUp, "m/2_b.sql": "ALTER TABLE users ADD a int;", "m/2_c.sql": "ALTER TABLE users ADD b int;"},
		{"m/1_a.sql": usersUp, "m/002_b.sql": "SELECT 1;", "m/2_c.sql": "ALTER TABLE users ADD b int;"},
		{"m/2024-01-02_a.sql": usersUp, "m/2024-01-02_b.sql": "ALTER TABLE users ADD b int;"},
	} {
		if db := readOne(t, f); db.Whole || db.Why != WhySameNumber {
			t.Errorf("%v: whole %v, why %q", slices.Sorted(maps.Keys(f)), db.Whole, db.Why)
		}
	}
}

// What a transaction does is not kept unless it is said to be.
func TestRead_FileEndsInsideATransaction(t *testing.T) {
	db := readOne(t, files{
		"m/1_a.sql": "CREATE TABLE a (id int);",
		"m/2_b.sql": "BEGIN; CREATE TABLE b (id int); COMMIT; BEGIN; CREATE TABLE c (id serial);",
		"m/3_d.sql": "CREATE TABLE d (id int);",
		"m/4_e.sql": "BEGIN; ALTER TABLE d ADD e int;",
	})
	if got, want := tablesIn(db), "a(id); b(id); c(id)? unknown_statement; d(id, e)? unknown_statement"; got != want || db.Whole {
		t.Errorf("%s, want %s; whole %v", got, want, db.Whole)
	}
	// Nor does the search path of one file reach the next.
	db = readOne(t, files{"m/1_a.sql": "SET search_path = auth; CREATE TABLE a (id serial);", "m/2_b.sql": "CREATE TABLE b (id serial);"})
	if got := tablesIn(db); got != "auth.a(id); b(id)" || !db.Whole {
		t.Errorf("%s, whole %v", got, db.Whole)
	}
}

func TestRead_DropInAnotherStringDoesNotDelete(t *testing.T) {
	for name, c := range map[string]struct{ body, want string }{
		"above": {"func reset(q func(string)) { q(~DROP TABLE users~) }\nfunc open(q func(string)) { q(~" + usersUp + "~) }", "users(id, name)"},
		"below": {"func open(q func(string)) { q(~" + usersUp + "~); q(~DROP TABLE IF EXISTS users~) }", "users(id, name)"},
		"in the same string": {
			"const a = ~CREATE TABLE a (id int); CREATE TABLE b (id int); DROP TABLE a;~", "b(id)"},
		"rebuilt in one string": {
			"const a = ~CREATE TABLE new_users (id INTEGER PRIMARY KEY, nick TEXT); DROP TABLE users; ALTER TABLE new_users RENAME TO users;~",
			"users(id, nick)"},
		"renamed in another": {
			"const a = ~" + usersUp + "~\nconst b = ~ALTER TABLE users RENAME COLUMN name TO nick~", "users(id, name)? unknown_statement"},
		"a field dropped in another": {
			"const a = ~" + usersUp + "~\nconst b = ~ALTER TABLE users DROP COLUMN name~", "users(id, name)? unknown_statement"},
		"changed before it is made": {
			"const a = ~ALTER TABLE users ADD COLUMN age INT~\nconst b = ~" + usersUp + "~\nconst c = ~CREATE INDEX x ON users (age)~", "users(id, name, age)"},
		"made twice in one way":  {"const a = ~" + usersUp + "~\nconst b = ~" + usersUp + "~", "users(id, name)"},
		"made twice in two ways": {"const a = ~" + usersUp + "~\nconst b = ~CREATE TABLE users (id TEXT)~", "users(id, name)? defined_twice"},
		"another takes its name": {
			"const a = ~" + usersUp + "~\nconst b = ~CREATE TABLE n (id INTEGER PRIMARY KEY)~\nconst c = ~ALTER TABLE n RENAME TO users~",
			"n(id)? unknown_statement; users(id, name)? unknown_statement"},
	} {
		db := readOne(t, files{"store/a.go": goFileOf(c.body)})
		if got := tablesIn(db); got != c.want || !db.Whole {
			t.Errorf("%s: %s, want %s; whole %v (%s)", name, got, c.want, db.Whole, db.Why)
		}
	}
}

func TestRead_DynamicAlterMakesTheSchemaPartial(t *testing.T) {
	const imports = "import \"fmt\"\n"
	for name, c := range map[string]struct {
		body, want, hand string
		whole            bool
	}{
		"the table": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string), t string) { q(\"ALTER TABLE \" + t + \" ADD COLUMN a INT\") }",
			"users(id, name)", "dynamic_ddl store/a.go:6", false},
		"the field": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string), c string) { q(fmt.Sprintf(\"ALTER TABLE users ADD COLUMN %s INT\", c)) }",
			"users(id, name)? dynamic_ddl", "dynamic_ddl users store/a.go:6", true},
		"a table that is made": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string), c string) { q(\"CREATE TABLE log_\" + c + \" (id INT)\") }",
			"users(id, name)", "dynamic_ddl store/a.go:6", false},
		"a field of one that is made": {imports + "func f(q func(string), c string) { q(\"CREATE TABLE users (id INT, \" + c + \" INT, name TEXT DEFAULT \" + c + \", age INT)\") }",
			"users(id, name, age)? dynamic_ddl", "dynamic_ddl users store/a.go:4", true},
		"an index that is dropped": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string), c string) { q(\"DROP INDEX IF EXISTS \" + c) }",
			"users(id, name)", "dynamic_ddl store/a.go:6", true},
		"a value": {imports + "func f(q func(string), c int) { q(fmt.Sprintf(\"CREATE TABLE users (id INT, name TEXT DEFAULT '%d')\", c)) }",
			"users(id, name)", "", true},
		"a list of another function": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string), t string) { q(\"ALTER TABLE \" + t + \" ADD COLUMN a INT\") }\n" +
			"func g() any { return []struct{ t, c, d string }{{\"users\", \"age\", \"INT\"}} }",
			"users(id, name)", "dynamic_ddl store/a.go:6", false},
		"the list does not say what else": {imports + "const a = ~" + usersUp + "~\nfunc f(q func(string)) { for _, c := range []struct{ t, c, d string }{{\"users\", \"age\", \"INT\"}} { q(\"ALTER TABLE \" + c.t + \" DROP COLUMN \" + c.c) } }",
			"users(id, name)", "dynamic_ddl store/a.go:6", false},
	} {
		db := readOne(t, files{"store/a.go": goFileOf(c.body)})
		if got := tablesIn(db); got != c.want || db.Whole != c.whole || !c.whole && db.Why != WhyDynamicDDL {
			t.Errorf("%s: %s, want %s; whole %v (%s)", name, got, c.want, db.Whole, db.Why)
		}
		if got := handsOf(db); got != c.hand {
			t.Errorf("%s: by hand %s, want %s", name, got, c.hand)
		}
		if strings.Contains(asJSON(t, db), hole) {
			t.Errorf("%s: the mark of what is not known is in the model", name)
		}
	}
	// Beside migrations it is their tables that may be meant.
	db := readOne(t, files{"m/1_a.sql": usersUp, "store/a.go": goFileOf("func f(q func(string), t string) { q(\"ALTER TABLE \" + t + \" ADD COLUMN a INT\") }")})
	if db.Whole || db.Why != WhyDynamicDDL || handsOf(db) != "dynamic_ddl store/a.go:3" {
		t.Errorf("beside migrations: whole %v (%s), by hand %s", db.Whole, db.Why, handsOf(db))
	}
}

func TestRead_ColumnListIsPartOfTheSchema(t *testing.T) {
	const loop = "{ q(\"ALTER TABLE \" + c.t + \" ADD COLUMN \" + c.c + \" \" + c.d) } }"
	const list = "[]struct{ t, c, d string }{{\"users\", \"age\", \"INT NOT NULL DEFAULT 0\"}, {\"users\", \"name\", \"TEXT\"}}"
	for name, body := range map[string]string{
		"in the loop":  "func f(q func(string)) { for _, c := range " + list + loop,
		"in the file":  "var added = " + list + "\nfunc f(q func(string)) { for _, c := range added " + loop,
		"of one table": "func f(q func(string)) { for _, c := range " + list + "{ q(\"ALTER TABLE users ADD COLUMN \" + c.c + \" \" + c.d) } }",
	} {
		db := readOne(t, files{"store/a.go": goFileOf("const a = ~" + usersUp + "~\n" + body)})
		if got := tablesIn(db); got != "users(id, name, age)" || !db.Whole || len(db.ByHand) > 0 {
			t.Errorf("%s: %s, whole %v (%s), by hand %s", name, got, db.Whole, db.Why, handsOf(db))
			continue
		}
		c := db.Tables[0].Columns[2]
		if c.Type != "INT" || !c.NotNull || c.Default == nil || *c.Default != "0" || c.At.File != "store/a.go" {
			t.Errorf("%s: the field is %+v", name, c)
		}
	}
	long := strings.Repeat("n", 1000)
	db := readOne(t, files{"store/a.go": goFileOf("const a = ~" + usersUp + "~\nfunc f(q func(string)) { for _, c := range []struct{ t, c, d string }{{\"users\", \"" + long + "\", \"INT\"}}" + loop)})
	if db.Tables[0].Whole || db.Tables[0].Why != WhyTooLarge {
		t.Errorf("a name of %d bytes: %+v", len(long), db.Tables[0])
	}
}

func TestRead_QueryGoesToTheDatabaseThatHasTheTable(t *testing.T) {
	f := files{
		"a/migrations/1_a.sql": "CREATE TABLE users (id SERIAL PRIMARY KEY); CREATE TABLE both (id INT, a INT);",
		"b/migrations/1_b.sql": "CREATE TABLE posts (id SERIAL PRIMARY KEY, title TEXT); CREATE TABLE both (id INT, b INT);",
		"q/q.go": goFileOf(`const (
	one   = "SELECT id FROM users"
	other = "SELECT id, title, nope FROM posts"
	both  = "SELECT id FROM both"
	joins = "SELECT p.title, x.b FROM posts p JOIN both x ON x.id = p.id"
	none  = "SELECT id FROM nowhere"
)`),
		"q/q.sql": "-- name: Titles :many\nSELECT title FROM posts;\nDELETE FROM both;\n",
	}
	dbs := readAll(t, f.input())
	if len(dbs) != 2 {
		t.Fatalf("%d databases", len(dbs))
	}
	shown := func(db Database) (out []string) {
		for _, q := range db.Queries {
			out = append(out, fmt.Sprintf("%s:%d %d", q.At.File, q.At.Line, len(q.Missing)))
		}
		return out
	}
	if got := shown(dbs[0]); !slices.Equal(got, []string{"q/q.go:4 0"}) {
		t.Errorf("a is asked %q", got)
	}
	if got := shown(dbs[1]); !slices.Equal(got, []string{"q/q.sql:2 0", "q/q.go:5 1", "q/q.go:7 0"}) {
		t.Errorf("b is asked %q", got)
	}
	for _, db := range dbs {
		if got := handsOf(db); got != "ambiguous both q/q.go:6; ambiguous both q/q.sql:3" {
			t.Errorf("%s: by hand %s", db.ID, got)
		}
	}
}

// The statements of a file without tables are queries, each by itself.
func TestRead_QueriesOfFilesOfSQL(t *testing.T) {
	db := readOne(t, files{"m/1_a.sql": usersUp, "q/a.sql": "-- name: One :one\nSELECT nope FROM users;\n\n" +
		"/* the second */ SELECT nope FROM {{ .Table }} JOIN users;\nSELECT id\nFROM users WHERE name = '{{ .Name }}';\n" +
		"/*!40101 SET x = 1 */;\nALTER TABLE users ENABLE ROW LEVEL SECURITY;\nDELETE FROM users"})
	var got []string
	for _, q := range db.Queries {
		got = append(got, fmt.Sprintf("%d %s %v %d", q.At.Line, q.Func, q.Whole, len(q.Missing)))
	}
	if want := []string{"2 One true 1", "4  false 0", "5  true 0", "9  true 0"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestRead_BuiltQueryIsByHand(t *testing.T) {
	db := readOne(t, files{"m/1_a.sql": usersUp, "q/q.go": goFileOf(`import "fmt"

func byWhere(q func(string), where string) { q("SELECT id, nope FROM users WHERE " + where) }
func byTable(q func(string), t string)     { q(fmt.Sprintf("SELECT id FROM %s", t)) }
func whole(db interface{ Query(string) })  { db.Query("SELECT id FROM users") }
`), "q/more.go": goFileOf(`const all = "SELECT id, nope FROM users"
const some = "SELECT id, nope FROM users WHERE id > 1"`), "q/other.go": goFileOf(`func more(q func(string), s string) { q(all + s) }`)})
	want := "built_query users q/more.go:3; built_query q/other.go:3; built_query users q/q.go:5; built_query q/q.go:6"
	if got := handsOf(db); got != want {
		t.Errorf("by hand %s, want %s", got, want)
	}
	for _, q := range db.Queries {
		if missing := len(q.Missing) > 0; missing != (q.At.File == "q/more.go" && q.At.Line == 4) {
			t.Errorf("%s:%d: whole %v, missing %+v", q.At.File, q.At.Line, q.Whole, q.Missing)
		}
	}
}

// A method of the package's own that puts more to a query is known in every
// file of it.
func TestRead_OwnMethodsOfThePackage(t *testing.T) {
	f := files{
		"m/1_a.sql": usersUp,
		"q/a.go":    goFileOf("func (s *Store) load() { s.Query(~SELECT nope FROM users~) }"),
		"q/b.go":    goFileOf("type Store struct{ q func(string) }\nfunc (s *Store) Query(sql string) { s.q(sql + ~ JOIN more ON true~) }"),
	}
	if db := readOne(t, f); len(db.Queries) != 1 || db.Queries[0].Whole || len(db.Queries[0].Missing) > 0 {
		t.Errorf("%+v", db.Queries)
	}
}

func TestRead_OtherLanguagesAreMentions(t *testing.T) {
	db := readOne(t, files{
		"m/1_a.sql": "CREATE TABLE users (id SERIAL PRIMARY KEY, email TEXT, \"lastSeen\" TEXT);",
		"a.py":      "def f():\n    return db.run('SELECT email FROM users')\n\nusers = email\n",
		"b.ts":      "const users = [id];\n\n\n\n\n\nconst email = 1;\n",
		"c.rb":      "User.where(lastseen: 1).from(:USERS)\n",
		"d.txt":     "users email\n",
		"e_test.go": "package e\n\nconst q = \"SELECT nope FROM users\"\n",
	})
	want := "mention users.email a.py:2; mention users a.py:2; mention users.\"lastSeen\" c.rb:1; mention users c.rb:1"
	if got := handsOf(db); got != want {
		t.Errorf("by hand %s, want %s", got, want)
	}
	if len(db.Queries) > 0 {
		t.Errorf("queries: %+v", db.Queries)
	}
	// However many there are of them.
	var many, words strings.Builder
	for i := range 500 {
		fmt.Fprintf(&many, "CREATE TABLE t%d (id INT, c%d INT);\n", i, i)
		fmt.Fprintf(&words, "t%d c%d id\n", i, i)
	}
	db = readOne(t, files{"m/1_a.sql": many.String(), "a.py": strings.Repeat(words.String(), 10)})
	if n := len(db.ByHand); n < maxMentions || n > maxMentions+3 {
		t.Errorf("%d mentions", n)
	}
}

func TestRead_UnreadableAndTruncated(t *testing.T) {
	broken := func(f files, path string) Input {
		in := f.input()
		read := in.Read
		in.Read = func(p string) ([]byte, error) {
			if p == path {
				return nil, os.ErrPermission
			}
			return read(p)
		}
		return in
	}
	large := usersUp + strings.Repeat("-- more\n", maxFile/8)
	truncated := files{"m/1_a.sql": usersUp}.input()
	truncated.Truncated = true
	store := files{"s/a.go": goFileOf("const a = ~" + usersUp + "~"), "s/b.go": "package store\n\nfunc {"}
	for _, c := range []struct {
		name string
		in   Input
		why  string
	}{
		{"a migration", broken(files{"m/1_a.sql": usersUp, "m/2_b.sql": ""}, "m/2_b.sql"), WhyUnreadable},
		{"the only migration", broken(files{"m/1_a.up.sql": ""}, "m/1_a.up.sql"), WhyUnreadable},
		{"a schema", broken(files{"db/schema.sql": ""}, "db/schema.sql"), WhyUnreadable},
		{"beside a schema", broken(files{"db/users.sql": usersUp, "db/z.sql": ""}, "db/z.sql"), WhyUnreadable},
		{"a file of the package", broken(files{"s/a.go": store["s/a.go"], "s/c.go": ""}, "s/c.go"), WhyUnreadable},
		{"Go that is damaged", store.input(), WhyUnreadable},
		{"a migration that is too large", files{"m/1_a.sql": usersUp, "m/2_b.sql": large}.input(), WhyTooLarge},
		{"a schema that is too large", files{"db/schema.sql": large}.input(), WhyTooLarge},
		{"UTF-16", files{"m/1_a.sql": usersUp, "m/2_b.sql": "\xff\xfeA\x00L\x00"}.input(), WhyUnreadable},
		{"a step in Go", files{"m/1_a.sql": usersUp, "m/2_b.go": "package m\n"}.input(), WhyUnknownStatement},
		{"a step in TypeScript", files{"m/1_a.sql": usersUp, "m/2_b.ts": ""}.input(), WhyUnknownStatement},
		{"not all the files", truncated, WhyTruncated},
	} {
		dbs := readAll(t, c.in)
		if len(dbs) != 1 || dbs[0].Whole || dbs[0].Why != c.why {
			t.Errorf("%s: %d databases, want one that is not whole: %s; %+v", c.name, len(dbs), c.why, dbs)
		}
	}
	// What has nothing to do with the schema does not make it doubtful.
	for name, in := range map[string]Input{
		"a query":           broken(files{"m/1_a.sql": usersUp, "q/z.sql": ""}, "q/z.sql"),
		"another package":   files{"s/a.go": store["s/a.go"], "z/b.go": "package z\n\nfunc {"}.input(),
		"rows":              files{"m/1_a.sql": usersUp, "seed/rows.sql": large}.input(),
		"a mark of UTF-8":   files{"m/1_a.sql": "\ufeff" + usersUp}.input(),
		"a generated file":  files{"m/1_a.sql": usersUp, "m/gen.go": "// Code generated by x. DO NOT EDIT.\n\npackage m\n\nconst a = `ALTER TABLE users ADD b INT`\n"}.input(),
		"what is not ours":  files{"m/1_a.sql": usersUp, "vendor/x/schema.sql": "CREATE TABLE x (id INT);", "a/testdata/1_b.sql": "CREATE TABLE b (id INT);", "examples/s.sql": "CREATE TABLE c (id INT);", "node_modules/p/1_d.sql": "CREATE TABLE d (id INT);"}.input(),
		"queries by number": files{"m/1_a.sql": usersUp, "q/1_x.sql": "SELECT id FROM users;", "q/2_y.sql": "SELECT name FROM users;"}.input(),
	} {
		dbs := readAll(t, in)
		if len(dbs) != 1 || !dbs[0].Whole || tablesIn(dbs[0]) != "users(id, name)" {
			t.Errorf("%s: %+v", name, dbs)
		}
	}
}

// A table that is described in one place and changed by the code in another
// has more than the description says.
func TestRead_CodeChangesWhatMigrationsMade(t *testing.T) {
	for body, want := range map[string]string{
		"const a = ~ALTER TABLE users ADD COLUMN age INT~":                            "users(id, name)? unplaced",
		"const a = ~CREATE TABLE IF NOT EXISTS users (id INTEGER, nick TEXT)~":        "users(id, name)? unplaced",
		"const a = ~CREATE TABLE IF NOT EXISTS users (id INTEGER)~":                   "users(id, name)",
		"const a = ~ALTER TABLE users ADD COLUMN name TEXT~":                          "users(id, name)",
		"const a = ~CREATE TABLE IF NOT EXISTS schema_migrations (version bigint)~":   "users(id, name)",
		"const a = ~ALTER TABLE users RENAME COLUMN name TO nick~":                    "users(id, name)? unplaced",
		"func f(q func(string), c string) { q(~ALTER TABLE users ADD COLUMN ~ + c) }": "users(id, name)? dynamic_ddl",
	} {
		db := readOne(t, files{"m/1_a.sql": usersUp, "s/a.go": goFileOf(body)})
		if got := tablesIn(db); got != want {
			t.Errorf("%s: %s, want %s", body, got, want)
		}
	}
}

func TestReader_ReadsAgainOnlyWhatChanged(t *testing.T) {
	f := files{
		"m/1_a.sql": usersUp, "m/2_b.sql": "CREATE TABLE posts (id INTEGER PRIMARY KEY);", "q/q.sql": "SELECT id FROM users;",
		"fix/a.sql": "CREATE INDEX i ON posts (id);",
		"s/a.go":    goFileOf("const byID = ~SELECT name FROM users WHERE ~ + key"), "s/b.go": goFileOf("const key = ~id = 1~"),
		"z/z.go": goFileOf("const z = ~SELECT nope FROM users~"), "x.ts": "users name",
	}
	r := NewReader()
	pass := func(want int) []Database {
		t.Helper()
		before := r.parsed
		dbs, err := r.Read(context.Background(), f.input())
		if err != nil {
			t.Fatal(err)
		}
		if n := r.parsed - before; n != want {
			t.Errorf("%d files were taken apart, want %d", n, want)
		}
		if fresh := readAll(t, f.input()); asJSON(t, shapesOf(dbs)) != asJSON(t, shapesOf(fresh)) {
			t.Errorf("it is not what a new reader reads:\n%s\nbut:\n%s", asJSON(t, shapesOf(dbs)), asJSON(t, shapesOf(fresh)))
		}
		return dbs
	}
	pass(7)
	ran := r.ran
	pass(0)
	if r.ran != ran {
		t.Errorf("%d schemas were put together again", r.ran-ran)
	}
	f["z/z.go"] = goFileOf("const z = ~SELECT name FROM users~")
	if dbs := pass(1); len(dbs[0].Queries) != 3 {
		t.Errorf("%+v", dbs[0].Queries)
	}
	f["s/b.go"] = goFileOf("const key = ~nope = 1~") // a.go says something else now
	if dbs := pass(2); !slices.ContainsFunc(dbs[0].Queries, func(q Query) bool { return q.At.File == "s/a.go" && len(q.Missing) == 1 }) {
		t.Errorf("a.go is read with the constant there was: %+v", dbs[0].Queries)
	}
	f["m/1_a.sql"] = "CREATE TABLE users (id INTEGER PRIMARY KEY);" // and so does every query
	if dbs := pass(1); tablesIn(dbs[0]) != "posts(id); users(id)" {
		t.Error(tablesIn(dbs[0]))
	}
}

func TestReader_ForgetsWhatIsGone(t *testing.T) {
	f := files{"m/1_a.sql": usersUp, "s/a.go": goFileOf("const a = ~SELECT id FROM users~"), "t/a.go": goFileOf("const a = ~SELECT id FROM users~"), "x.ts": "users name"}
	r := NewReader()
	if _, err := r.Read(context.Background(), f.input()); err != nil {
		t.Fatal(err)
	}
	delete(f, "t/a.go")
	delete(f, "x.ts")
	dbs, err := r.Read(context.Background(), f.input())
	if err != nil || len(dbs) != 1 || len(dbs[0].Queries) != 1 || len(dbs[0].ByHand) != 0 {
		t.Fatalf("%+v, %v", dbs, err)
	}
	k := r.kept
	if len(k.gos) != 1 || len(k.packages) != 1 || len(k.answers) != 1 || len(k.sql) != 1 || len(k.schemas) != 1 {
		t.Errorf("%d files, %d packages, %d answers, %d files of SQL and %d schemas are kept", len(k.gos), len(k.packages), len(k.answers), len(k.sql), len(k.schemas))
	}
	delete(f, "m/1_a.sql")
	if dbs, err := r.Read(context.Background(), f.input()); err != nil || len(dbs) != 0 || len(r.kept.schemas) != 0 {
		t.Errorf("%+v, %v; %d schemas are kept", dbs, err, len(r.kept.schemas))
	}
}

func TestReader_Cancel(t *testing.T) {
	f := files{"m/1_a.sql": usersUp}
	for i := range 20 {
		f[fmt.Sprintf("p%02d/a.go", i)] = goFileOf("const a = ~SELECT id FROM users~")
	}
	r := NewReader()
	for stop := 1; stop < 40; stop += 7 {
		ctx, cancel := context.WithCancel(context.Background())
		in := f.input()
		n, read := 0, in.Read
		in.Read = func(path string) ([]byte, error) {
			if n++; n == stop {
				cancel()
			}
			return read(path)
		}
		dbs, err := r.Read(ctx, in)
		if n >= stop && (err != context.Canceled || dbs != nil) {
			t.Errorf("stopped at %d: %d databases, %v", stop, len(dbs), err)
		}
		if n > stop {
			t.Errorf("%d files were read after it was stopped", n-stop)
		}
		cancel()
	}
	// What was read until then is known, and nothing of it is taken for all.
	before := r.parsed
	dbs, err := r.Read(context.Background(), f.input())
	if err != nil || len(dbs) != 1 || len(dbs[0].Queries) != 20 {
		t.Errorf("after it: %+v, %v", dbs, err)
	}
	if n := r.parsed - before; n >= 21 {
		t.Errorf("%d files were taken apart again", n)
	}
}

// largeProject is 5,000 files of Go of 300 lines in 500 packages, with a query
// in every second function, and a hundred tables made by migrations.
func largeProject() files {
	f := files{}
	for i := range 100 {
		f[fmt.Sprintf("db/migrations/%03d_t.up.sql", i)] = fmt.Sprintf("CREATE TABLE t%d (id bigserial PRIMARY KEY, name text NOT NULL, state int, made_at timestamptz);\nCREATE INDEX t%d_name ON t%d (name);\n", i, i, i)
		f[fmt.Sprintf("db/migrations/%03d_t.down.sql", i)] = fmt.Sprintf("DROP TABLE t%d;\n", i)
	}
	for i := range 5000 {
		var b strings.Builder
		fmt.Fprintf(&b, "package p%d\n\nimport (\n\t\"context\"\n\t\"database/sql\"\n\t\"fmt\"\n)\n\nconst limit%d = %d\n", i/10, i, i)
		for n := 0; strings.Count(b.String(), "\n") < 290; n++ {
			fmt.Fprintf(&b, `
// load%[1]d_%[2]d reads the rows that are asked for, and says what went wrong.
func load%[1]d_%[2]d(ctx context.Context, db *sql.DB, name string) (out []string, err error) {
	if name == "" {
		return nil, fmt.Errorf("load %%q: no name", name)
	}
`, i, n)
			if n%2 == 0 {
				fmt.Fprintf(&b, "\trows, err := db.QueryContext(ctx, `SELECT id, name, made_at FROM t%d WHERE name = $1 AND state = 1 ORDER BY made_at`, name)\n", (i+n)%100)
			} else {
				b.WriteString("\trows, err := db.QueryContext(ctx, find(name), name)\n")
			}
			b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n\tdefer rows.Close()\n\tfor rows.Next() {\n\t\tvar s string\n\t\tif err := rows.Scan(&s); err != nil {\n\t\t\treturn nil, err\n\t\t}\n\t\tout = append(out, s)\n\t}\n\treturn out, rows.Err()\n}\n")
		}
		f[fmt.Sprintf("internal/p%d/f%d.go", i/10, i)] = b.String()
	}
	return f
}

func BenchmarkRead(b *testing.B) {
	in := largeProject().input()
	read := func(b *testing.B, r *Reader) {
		dbs, err := r.Read(context.Background(), in)
		if err != nil || len(dbs) != 1 || !dbs[0].Whole || len(dbs[0].Queries) < 5000 {
			b.Fatalf("%d databases, %v", len(dbs), err)
		}
	}
	b.Run("first", func(b *testing.B) {
		for b.Loop() {
			read(b, NewReader())
		}
	})
	b.Run("unchanged", func(b *testing.B) {
		r := NewReader()
		read(b, r)
		for b.Loop() {
			read(b, r)
		}
	})
}

func TestRead_WhatIsADatabase(t *testing.T) {
	alter := "ALTER TABLE users ADD COLUMN age INT;"
	for name, c := range map[string]struct {
		f    files
		want string // of every database: folder, source, tool, tables
	}{
		"drizzle": {files{"d/0000_a.sql": usersUp + "--> statement-breakpoint\n" + alter, "d/meta/_journal.json": "{}", "d/meta/0000_snapshot.json": "{}"},
			"d migrations drizzle users(id, name, age)"},
		"the marks say more than the name": {files{"d/1_a.sql": "-- +goose Up\n" + usersUp, "d/2_b.sql": alter}, "d migrations goose users(id, name, age)"},
		"files that are loaded in turn":    {files{"i/01_schema.sql": usersUp, "i/02_rows.sql": "INSERT INTO users VALUES (1, 'a');"}, "i migrations numbered users(id, name)"},
		"files of one folder":              {files{"s/b.sql": usersUp, "s/a.sql": alter, "s/q.sql": "SELECT 1;"}, "s sql  users(id, name, age)"},
		"a change in another folder":       {files{"s/b.sql": usersUp, "fix/a.sql": alter}, "s sql  users(id, name)? unplaced"},
		"one schema for two servers": {files{"s/mysql.sql": "CREATE TABLE users (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;", "s/pg.sql": "CREATE TABLE users (id bigserial PRIMARY KEY);"},
			"s sql  users(id)"},
		"two in one folder": {files{"s/1_a.sql": usersUp, "s/logs.sql": "CREATE TABLE logs (at INT);"}, "s migrations numbered users(id, name); s:sql sql  logs(at)"},
		"beside migrations, one of its own": {files{"m/1_a.sql": usersUp, "cache/c.go": strings.Replace(goFileOf("const a = ~CREATE TABLE cache (k TEXT, v TEXT)~"), "store", "cache", 1)},
			"cache go  cache(k, v); m migrations numbered users(id, name)"},
		"a field of a table nobody makes": {files{"c/c.go": goFileOf("const a = ~CREATE TABLE a (k TEXT)~\nconst b = ~ALTER TABLE b ADD COLUMN v TEXT~")},
			"c go  a(k)? unknown_table"},
		"the project itself":            {files{"schema.sql": usersUp}, ". sql  users(id, name)"},
		"only a record of what was run": {files{"c/c.go": goFileOf("const a = ~CREATE TABLE schema_migrations (version INT)~")}, ""},
		"nothing":                       {files{"a.go": "package a\n", "b.sql": "SELECT 1;", "c.py": "x = 1"}, ""},
	} {
		var out []string
		for _, db := range readAll(t, c.f.input()) {
			s := db.ID + " " + db.From + " " + db.Tool + " " + tablesIn(db)
			if !db.Whole {
				s += "? " + db.Why
			}
			out = append(out, s)
		}
		if got := strings.Join(out, "; "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Whatever one place says of a table and the schema does not have is lost, and
// the table, or the schema, says so.
func TestRead_WhatIsBesideTheSchemaIsNotLost(t *testing.T) {
	history := "CREATE TABLE users (id INTEGER, name TEXT);\nCREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INT);\n"
	partial := "posts(id, user_id); users(id, name)? unplaced"
	dump := "posts(id, user_id); users(id, name)? dump_has_more"
	for name, c := range map[string]struct {
		f    files
		want string
	}{
		"a neutral file beside two dialects": {files{
			"s/mysql.sql": "CREATE TABLE users (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;",
			"s/pg.sql":    "CREATE TABLE users (id bigserial PRIMARY KEY);",
			"s/a.sql":     "ALTER TABLE users ADD COLUMN age INT;"}, "users(id, age)"},
		"a neutral table beside two dialects": {files{
			"s/mysql.sql": "CREATE TABLE users (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;",
			"s/pg.sql":    "CREATE TABLE users (id bigserial PRIMARY KEY);",
			"s/a.sql":     "CREATE TABLE posts (id INT PRIMARY KEY);"}, "posts(id); users(id)"},
		"an index in another folder":     {files{"s/a.sql": history, "fix/a.sql": "CREATE INDEX i ON users (name);"}, partial},
		"a key in another folder":        {files{"s/a.sql": history, "fix/a.sql": "ALTER TABLE users ADD PRIMARY KEY (id);"}, partial},
		"a link in another folder":       {files{"s/a.sql": history, "fix/a.sql": "ALTER TABLE users ADD FOREIGN KEY (name) REFERENCES posts (id);"}, partial},
		"an index in Go":                 {files{"m/1_a.sql": history, "c/c.go": goFileOf("const a = ~CREATE INDEX i ON users (name)~")}, partial},
		"a key in Go":                    {files{"m/1_a.sql": history, "c/c.go": goFileOf("const a = ~ALTER TABLE users ADD PRIMARY KEY (id)~")}, partial},
		"a link in Go":                   {files{"m/1_a.sql": history, "c/c.go": goFileOf("const a = ~ALTER TABLE users ADD FOREIGN KEY (name) REFERENCES posts (id)~")}, partial},
		"an index the schema has":        {files{"m/1_a.sql": history + "CREATE INDEX i ON users (name, id);", "fix/a.sql": "CREATE INDEX j ON users (NAME);"}, "posts(id, user_id); users(id, name)"},
		"a dump with a field more":       {files{"m/1_a.sql": history, "schema.sql": strings.Replace(history, "name TEXT", "name TEXT, age INT", 1)}, dump},
		"a dump with an index more":      {files{"m/1_a.sql": history, "schema.sql": history + "CREATE INDEX i ON users (name);"}, dump},
		"a dump with a table more":       {files{"m/1_a.sql": history, "schema.sql": history + "CREATE TABLE tags (id INT);"}, "posts(id, user_id); users(id, name)! dump_has_more"},
		"code with a table more":         {files{"m/1_a.sql": history, "c/c.go": goFileOf("const a = ~" + history + "CREATE TABLE tags (id INT)~")}, "posts(id, user_id); users(id, name)! unplaced"},
		"a dump with the tool's records": {files{"m/1_a.sql": history, "schema.sql": history + "CREATE TABLE schema_migrations (version INT);"}, "posts(id, user_id); users(id, name)"},
		"a dump of less":                 {files{"m/1_a.sql": history, "schema.sql": "CREATE TABLE users (id INTEGER);"}, "posts(id, user_id); users(id, name)"},
		"a dump cut short":               {files{"m/1_a.sql": history, "schema.sql": "CREATE TABLE users (id INTEGER, name TEXT); SELECT 'x"}, "posts(id, user_id); users(id, name)"},
		"a dump that belongs to another": {files{"a/m/1_a.sql": history, "b/m/1_a.sql": strings.Replace(history, "name", "title", 1), "b/schema.sql": strings.Replace(history, "name", "title", 1)},
			"posts(id, user_id); users(id, name) | posts(id, user_id); users(id, title)"},
	} {
		var out []string
		for _, db := range readAll(t, c.f.input()) {
			s := tablesIn(db)
			if !db.Whole {
				s += "! " + db.Why
			}
			out = append(out, s)
		}
		if got := strings.Join(out, " | "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
