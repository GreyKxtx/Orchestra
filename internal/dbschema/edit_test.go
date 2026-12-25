package dbschema

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

var editTime = time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)

// propose asks for the edits to the one database of a project.
func propose(t testing.TB, f files, edits ...Edit) (*Proposal, error) {
	t.Helper()
	db := readOne(t, f)
	return NewReader().Propose(context.Background(), f.input(), db.ID, db.Version, edits, editTime)
}

func proposed(t testing.TB, f files, edits ...Edit) *Proposal {
	t.Helper()
	out, err := propose(t, f, edits...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// after is the project with the files of a proposal written.
func (f files) after(p *Proposal) files {
	out := maps.Clone(f)
	for _, c := range p.Files {
		out[c.Path] = c.After
	}
	return out
}

func pathsOf(p *Proposal) string {
	var out []string
	for _, f := range p.Files {
		out = append(out, f.Path)
	}
	return strings.Join(out, " ")
}

func ptr(s string) *string { return &s }

const (
	editOne = `PRAGMA foreign_keys = ON;
CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT);
CREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id) ON DELETE CASCADE, title TEXT, body TEXT);
CREATE INDEX posts_title ON posts (title DESC, body COLLATE NOCASE) WHERE title IS NOT NULL;`
	editTwo     = "CREATE INDEX posts_user ON posts (user_id);"
	editTwoBack = "DROP INDEX posts_user;"
	editOneBack = "DROP TABLE posts;\nDROP TABLE users;"
)

// editFolders is a project for each way to lay migrations out, with what a new
// one is to be called; x is its name.
var editFolders = map[string]struct {
	files files
	want  string
	back  bool
}{
	"numbered":      {files{"m/0001_a.sql": editOne, "m/0002_b.sql": editTwo}, "m/0003_@.sql", false},
	"numbers alone": {files{"m/1.sql": editOne, "m/2.sql": editTwo}, "m/3.sql", false},
	"a word at the end": {files{"m/001_a.sql": editOne, "m/001_a_down.sql": editOneBack, "m/002_b.sql": editTwo, "m/002_b_down.sql": editTwoBack},
		"m/003_@.sql m/003_@_down.sql", true},
	"down beside": {files{"m/001_a.sql": editOne, "m/002_b.sql": editTwo, "m/down/001_a.sql": editOneBack, "m/down/002_b.sql": editTwoBack},
		"m/003_@.sql m/down/003_@.sql", true},
	"up and down": {files{"m/up/001_a.sql": editOne, "m/up/002_b.sql": editTwo, "m/down/001_a.sql": editOneBack, "m/down/002_b.sql": editTwoBack},
		"m/up/003_@.sql m/down/003_@.sql", true},
	"a folder each": {files{"m/01_a/up.sql": editOne, "m/01_a/down.sql": editOneBack, "m/02_b/up.sql": editTwo, "m/02_b/down.sql": editTwoBack},
		"m/03_@/up.sql m/03_@/down.sql", true},
	"a folder each, no way back": {files{"m/01_a/up.sql": editOne, "m/02_b/up.sql": editTwo}, "m/03_@/up.sql", false},
	"migrate": {files{"m/000001_a.up.sql": editOne, "m/000001_a.down.sql": editOneBack, "m/000002_b.up.sql": editTwo, "m/000002_b.down.sql": editTwoBack},
		"m/000003_@.up.sql m/000003_@.down.sql", true},
	"migrate without a pair": {files{"m/1_a.up.sql": editOne, "m/2_b.up.sql": editTwo}, "m/3_@.up.sql m/3_@.down.sql", true},
	"goose": {files{"m/00001_a.sql": "-- +goose Up\n" + editOne + "\n-- +goose Down\n" + editOneBack, "m/00002_b.sql": "-- +goose Up\n" + editTwo + "\n-- +goose Down\n" + editTwoBack},
		"m/00003_@.sql", true},
	"goose by time": {files{"m/20240102030405_a.sql": "-- +goose Up\n" + editOne, "m/20240102030406_b.sql": "-- +goose Up\n" + editTwo}, "m/20250304050607_@.sql", true},
	"sql-migrate":   {files{"m/1-a.sql": "-- +migrate Up\n" + editOne, "m/2-b-c.sql": "-- +migrate Up\n" + editTwo}, "m/3-@.sql", true},
	"dbmate": {files{"m/20240102030405_a.sql": "-- migrate:up\n" + editOne + "\n-- migrate:down\n" + editOneBack, "m/20240102030406_b.sql": "-- migrate:up\n" + editTwo + "\n-- migrate:down\n"},
		"m/20250304050607_@.sql", true},
	"flyway": {files{"m/V1__a.sql": editOne, "m/V2__b.sql": editTwo}, "m/V3__@.sql", false},
	"flyway with a way back": {files{"m/V1__a.sql": editOne, "m/U1__a.sql": editOneBack, "m/V1.1__b.sql": editTwo, "m/U1.1__b.sql": editTwoBack},
		"m/V1.2__@.sql m/U1.2__@.sql", true},
	"in a transaction": {files{"m/01.sql": "BEGIN;\n" + editOne + "\nCOMMIT;\n", "m/02_b.sql": "BEGIN;\r\n" + editTwo + "\r\nCOMMIT;\r\n"}, "m/03_@.sql", false},
}

var editKinds = map[string]struct {
	edits []Edit
	slug  string
	does  []string // what SQLite is told by hand
}{
	"add": {[]Edit{{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer", NotNull: true, Default: ptr("0")}}, "add_users_age",
		[]string{"ALTER TABLE users ADD COLUMN age integer NOT NULL DEFAULT 0"}},
	"add a text": {[]Edit{{Kind: EditAddColumn, Table: "POSTS", Column: "note", Type: "varchar( 20 )", Default: ptr("'it''s'")}}, "add_posts_note",
		[]string{"ALTER TABLE posts ADD COLUMN note varchar(20) DEFAULT 'it''s'"}},
	"rename": {[]Edit{{Kind: EditRenameColumn, Table: "posts", Column: "title", To: "headline"}}, "rename_posts_title_to_headline",
		[]string{"ALTER TABLE posts RENAME COLUMN title TO headline"}},
	"drop": {[]Edit{{Kind: EditDropIndex, Table: "posts", Index: "posts_title"}}, "drop_posts_title", []string{"DROP INDEX posts_title"}},
	"all of them": {[]Edit{
		{Kind: EditRenameColumn, Table: "posts", Column: "title", To: "headline"}, {Kind: EditAddColumn, Table: "posts", Column: "title", Type: "text"},
		{Kind: EditDropIndex, Table: "posts", Index: "posts_title"}, {Kind: EditRenameColumn, Table: "posts", Column: "body", To: "words"},
		{Kind: EditDropIndex, Table: "posts", Index: "posts_user"},
	}, "change_posts", []string{"ALTER TABLE posts RENAME COLUMN title TO headline", "ALTER TABLE posts ADD COLUMN title text", "DROP INDEX posts_title",
		"ALTER TABLE posts RENAME COLUMN body TO words", "DROP INDEX posts_user"}},
}

// migrate runs the steps of a project in an empty SQLite, and gives a way to
// run the way back of the last one.
func migrate(t *testing.T, f files) (db *sql.DB, back func()) {
	t.Helper()
	var all []*sqlFile
	for _, name := range slices.Sorted(maps.Keys(f)) {
		if path.Ext(name) == ".sql" {
			all = append(all, &sqlFile{path: name, sql: f[name], sqlFacts: factsOf(f[name])})
		}
	}
	folders, _, _ := migrationFolders(all, nil)
	if len(folders) != 1 {
		t.Fatalf("%d folders", len(folders))
	}
	steps := folders[0].files
	slices.SortStableFunc(steps, func(a, b migrationFile) int { return compareNumbers(a.number, b.number) })
	db = openSQLite(t)
	run := func(m *migrationFile, parts [][2]int) {
		for _, part := range parts {
			if _, err := db.Exec(m.sql[part[0]:part[1]]); err != nil {
				t.Fatalf("SQLite refuses %s: %v\n%s", m.path, err, m.sql)
			}
		}
	}
	last := ""
	for i := range steps {
		if steps[i].way == wayUp {
			run(&steps[i], steps[i].up)
			last = steps[i].key()
		}
	}
	return db, func() {
		for i := range steps {
			if steps[i].key() == last {
				run(&steps[i], steps[i].down)
			}
		}
	}
}

func TestPropose_MigrationMatchesSQLite(t *testing.T) {
	for folder, c := range editFolders {
		for kind, k := range editKinds {
			t.Run(folder+"/"+kind, func(t *testing.T) {
				was, _ := migrate(t, c.files)
				before := shapeOf(t, sqliteTables(t, was))
				for _, s := range k.does {
					if _, err := was.Exec(s); err != nil {
						t.Fatal(err)
					}
				}
				want := shapeOf(t, sqliteTables(t, was))

				p := proposed(t, c.files, k.edits...)
				slug := k.slug
				if folder == "sql-migrate" {
					slug = strings.ReplaceAll(slug, "_", "-")
				}
				if got, paths := pathsOf(p), strings.ReplaceAll(c.want, "@", slug); got != paths {
					t.Errorf("the files are %s, want %s", got, paths)
				}
				if slices.Contains(p.Notes, NoteNoRollback) == c.back {
					t.Errorf("notes %q", p.Notes)
				}
				all := c.files.after(p)
				db, back := migrate(t, all)
				if got := shapeOf(t, sqliteTables(t, db)); got != want {
					t.Errorf("SQLite has\n%s\nwant\n%s\nafter %+v", got, want, p.Files)
				}
				read := readOne(t, all)
				if got := shapeOf(t, read.Tables); got != want {
					t.Errorf("it is read as\n%s\nwant\n%s", got, want)
				}
				if !c.back {
					return
				}
				if back(); shapeOf(t, sqliteTables(t, db)) != before {
					t.Errorf("after the way back SQLite has\n%s\nwant\n%s\nafter %+v", shapeOf(t, sqliteTables(t, db)), before, p.Files)
				}
			})
		}
	}
}

func TestPropose_KeepsTheFormOfItsNeighbours(t *testing.T) {
	add := Edit{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer"}
	p := proposed(t, editFolders["in a transaction"].files, add)
	if want := "BEGIN;\r\nALTER TABLE \"users\" ADD COLUMN \"age\" integer;\r\nCOMMIT;\r\n"; p.Files[0].After != want || !p.Files[0].New || p.Files[0].Before != "" {
		t.Errorf("%+v", p.Files)
	}
	p = proposed(t, editFolders["goose"].files, add)
	if want := "-- +goose Up\nALTER TABLE \"users\" ADD COLUMN \"age\" integer;\n\n-- +goose Down\nALTER TABLE \"users\" DROP COLUMN \"age\";\n"; p.Files[0].After != want {
		t.Errorf("%q", p.Files[0].After)
	}
}

func TestPropose_OldMigrationsKeepTheirHashes(t *testing.T) {
	for name, c := range editFolders {
		p := proposed(t, c.files, Edit{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer"}, Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_user"})
		for _, f := range p.Files {
			if _, old := c.files[f.Path]; old || !f.New {
				t.Errorf("%s: %s was there", name, f.Path)
			}
		}
		for file, src := range c.files {
			if hashOf(c.files.after(p)[file]) != hashOf(src) {
				t.Errorf("%s: %s is not what it was", name, file)
			}
		}
	}
}

func TestPropose_NameFollowsTheNeighbours(t *testing.T) {
	const table = "CREATE TABLE a (id integer);"
	for last, want := range map[string]string{
		"0009_x.sql": "0010_add_a_b.sql", "9_x.sql": "10_add_a_b.sql", "V9__x.sql": "V10__add_a_b.sql", "99.sql": "100.sql", "0999_x.sql": "1000_add_a_b.sql", "9999-x.sql": "10000-add_a_b.sql",
		"20240102030405_x.sql": "20250304050607_add_a_b.sql", "20300102030459_x.sql": "20300102030500_add_a_b.sql", "202401020304_x.sql": "202503040506_add_a_b.sql",
		"20240102_x.sql": "20250304_add_a_b.sql", "20250304_x.sql": "20250305_add_a_b.sql", "2024-01-02_x.sql": "2025-03-04_add_a_b.sql",
		"2024_01_02_030405_x.sql": "2025_03_04_050607_add_a_b.sql", "1700000000_x.up.sql": "1741064767_add_a_b.up.sql", "1700000000000_x.sql": "1741064767000_add_a_b.sql",
		"2000000000_x.sql": "2000000001_add_a_b.sql", "V1.9__x.sql": "V1.10__add_a_b.sql", "V2024_01_02__x.sql": "V2025_03_04__add_a_b.sql", "00000009_x.sql": "00000010_add_a_b.sql",
		"1.2_x.sql": "1.3_add_a_b.sql", "003_a-b-c.sql": "004_add-a-b.sql", "003 x.sql": "004 add_a_b.sql", "92233720368547758079_x.sql": "92233720368547758080_add_a_b.sql",
	} {
		p, err := propose(t, files{"m/" + last: table}, Edit{Kind: EditAddColumn, Table: "a", Column: "b", Type: "integer"})
		if err != nil {
			t.Errorf("%s: %v", last, err)
		} else if got := path.Base(p.Files[0].Path); got != want {
			t.Errorf("after %s comes %s, want %s", last, got, want)
		}
	}
	// A pair that says its way with a word keeps it, and so do steps that all do.
	add := Edit{Kind: EditAddColumn, Table: "a", Column: "b", Type: "integer"}
	for there, want := range map[string]string{
		"001_x_up.sql 001_x_down.sql": "002_add_a_b_up.sql 002_add_a_b_down.sql", "1_up.sql 1_down.sql": "2_up.sql 2_down.sql", "001-x-up.sql 001-x-down.sql": "002-add_a_b-up.sql 002-add_a_b-down.sql",
		"001_x_UP.sql 001_x_DOWN.sql": "002_add_a_b_UP.sql 002_add_a_b_DOWN.sql", "001.x.up.sql 001.x.down.sql": "002.add_a_b.up.sql 002.add_a_b.down.sql",
		"001_x_up.sql 001_x_rollback.sql": "002_add_a_b_up.sql 002_add_a_b_rollback.sql", "001_x.sql 001_x_down.sql": "002_add_a_b.sql 002_add_a_b_down.sql",
		"001_x_up.sql 002_y_up.sql": "003_add_a_b_up.sql", "001_x.sql 002_wake_up.sql": "003_add_a_b.sql", "001_wake_up.sql": "002_add_a_b.sql",
		"001_x.sql 001_x_down.sql 002_wake_up.sql 002_wake_up_down.sql": "003_add_a_b.sql 003_add_a_b_down.sql",
	} {
		f := files{}
		for i, name := range strings.Fields(there) {
			f["m/"+name] = "SELECT 1;"
			if i == 0 {
				f["m/"+name] = table
			} else if wayBack.MatchString(stemOf(name)) {
				f["m/"+name] = "DROP TABLE a;"
			}
		}
		if there == "001_x.sql 001_x_down.sql 002_wake_up.sql 002_wake_up_down.sql" {
			f["m/002_wake_up_down.sql"] = "SELECT 1;"
		}
		p, err := propose(t, f, add)
		if err != nil {
			t.Errorf("%s: %v", there, err)
		} else if got := strings.ReplaceAll(pathsOf(p), "m/", ""); got != want {
			t.Errorf("beside %s come %s, want %s", there, got, want)
		}
	}
	// Flyway counts the steps of all the folders below its own as one row.
	for there, want := range map[string]string{
		"db/2023/V1__a.sql db/2024/V2__b.sql": "db/2023/V3__add_a_b.sql", "db/common/V1__a.sql db/pg/V1.1__b.sql": "db/common/V1.2__add_a_b.sql",
		"db/migration/V1__a.sql db/migration/v2/V2__b.sql": "db/migration/V3__add_a_b.sql", "db/migration/v1/V1__a.sql db/migration/V7__b.sql": "db/migration/v1/V8__add_a_b.sql",
		"db/2023/V3__a.sql db/2024/V2__b.sql": "db/2023/V4__add_a_b.sql", "db/migration/2023/q1/V1__a.sql db/migration/2024/q2/V2__b.sql": "db/migration/2023/q1/V3__add_a_b.sql",
		"x/db/V1__a.sql y/db/V5__b.sql": "x/db/V2__add_a_b.sql", "db/a/1_a.sql db/b/7_b.sql": "db/a/2_add_a_b.sql",
		// They need not make a schema, nor be of SQL.
		"db/migration/V1__a.sql db/data/V2__rows.sql": "db/migration/V3__add_a_b.sql", "db/migration/V1__a.sql db/migration/data/V2__rows.sql": "db/migration/V3__add_a_b.sql",
		"db/migration/V1__a.sql db/migration/b/V2__c.java": "db/migration/V3__add_a_b.sql", "src/main/resources/db/migration/V1__a.sql src/main/java/db/migration/b/V2_1__C.kt": "src/main/resources/db/migration/V2_2__add_a_b.sql",
		"db/migration/V1__a.sql db/data/R__rows.sql": "db/migration/V2__add_a_b.sql", "db/migration/V1__a.sql db/data/V9__rows.md": "db/migration/V2__add_a_b.sql",
		"x/db/V1__a.sql y/db/V5__rows.sql": "x/db/V2__add_a_b.sql", "db/migration/V1__a.sql db/data/7_rows.sql": "db/migration/V2__add_a_b.sql",
	} {
		first, second, _ := strings.Cut(there, " ")
		f := files{first: table, second: "CREATE TABLE z (id integer);"}
		if strings.Contains(second, "rows") {
			f[second] = "INSERT INTO a VALUES (1);"
		} else if !strings.HasSuffix(second, ".sql") {
			f[second] = "class C {}"
		}
		dbs := readAll(t, f.input())
		n := slices.IndexFunc(dbs, func(db Database) bool { return db.Sources[0].File == first })
		p, err := NewReader().Propose(context.Background(), f.input(), dbs[n].ID, dbs[n].Version, []Edit{add}, editTime)
		if err != nil || pathsOf(p) != want {
			t.Errorf("beside %s: %+v, %v, want %s", there, p, err, want)
		}
	}
	// A name that would say something else.
	for column, want := range map[string]string{"rollback": "2_add_a_rollback_column.sql", "revert": "2_add_a_revert_column.sql", "down": "2_add_a_down_column.sql", "up": "2_add_a_up.sql"} {
		if p := proposed(t, files{"m/1_x.sql": table}, Edit{Kind: EditAddColumn, Table: "a", Column: column, Type: "integer"}); p.Files[0].Path != "m/"+want {
			t.Errorf("%s: %s", column, p.Files[0].Path)
		}
	}
	// 9 and 10 are in order for who reads numbers, and not for who reads names.
	p := proposed(t, files{"m/9_x.sql": table}, Edit{Kind: EditAddColumn, Table: "a", Column: "b", Type: "integer"})
	if !slices.Contains(p.Notes, NoteOrderByNumber) {
		t.Errorf("notes %q", p.Notes)
	}
}

func TestPropose_SecondProposalTakesTheNextNumber(t *testing.T) {
	for name, c := range editFolders {
		first := proposed(t, c.files, Edit{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer"})
		all := c.files.after(first)
		second := proposed(t, all, Edit{Kind: EditRenameColumn, Table: "users", Column: "age", To: "years"})
		number := func(p *Proposal) []string { s, _ := readStepName(p.Files[0].Path); return s.number }
		if compareNumbers(number(second), number(first)) <= 0 {
			t.Errorf("%s: %s comes after %s", name, second.Files[0].Path, first.Files[0].Path)
		}
		if got := columnsOf(readOne(t, all.after(second)), "users"); got != "id name email years" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// The way back makes the index again, and is no sign that there may be one.
func TestPropose_EditAfterADroppedIndex(t *testing.T) {
	for name, c := range editFolders {
		all := c.files.after(proposed(t, c.files, Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_user"}))
		if got := tablesIn(readOne(t, all)); strings.Contains(got, "?") {
			t.Errorf("%s: after the first %s", name, got)
		}
		if _, err := propose(t, all, Edit{Kind: EditRenameColumn, Table: "posts", Column: "user_id", To: "author_id"}); err != nil {
			t.Errorf("%s: the second one: %v", name, err)
		}
	}
}

func columnsOf(db Database, table string) string {
	var out []string
	for _, c := range namesOf(&db)[table].Columns {
		out = append(out, c.Name)
	}
	return strings.Join(out, " ")
}

func codeOf(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	if err != nil {
		return "error " + err.Error()
	}
	return ""
}

func TestPropose_Refusals(t *testing.T) {
	const (
		lite  = "PRAGMA foreign_keys = ON;\n"
		pg    = "CREATE EXTENSION x;\n"
		mysql = "CREATE TABLE z (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;\n"
		table = "CREATE TABLE a (id integer PRIMARY KEY, b integer, c text);\nCREATE INDEX a_b ON a (b);"
	)
	add := Edit{Kind: EditAddColumn, Table: "a", Column: "d", Type: "integer"}
	rename := Edit{Kind: EditRenameColumn, Table: "a", Column: "b", To: "d"}
	drop := Edit{Kind: EditDropIndex, Table: "a", Index: "a_b"}
	one := func(sql string) files { return files{"m/1_x.sql": sql} }
	of := func(e Edit, change func(e *Edit)) Edit { change(&e); return e }
	seen := map[string]bool{}
	for _, c := range []struct {
		name string
		f    files
		edit Edit
		want string
	}{
		{"nothing is wrong", one(lite + table), add, ""},
		{"a dump", files{"db/schema.sql": lite + table}, add, RefuseNoUpgradePath},
		{"strings of Go", files{"s/s.go": "package s\n\nconst schema = `" + table + "`\n"}, add, RefuseNoUpgradePath},
		{"prisma", files{"m/20240102030405_x/migration.sql": lite + table}, add, RefuseGenerated},
		{"drizzle", files{"m/0001_x.sql": lite + table, "m/meta/_journal.json": "{}"}, add, RefuseGenerated},
		{"atlas", files{"m/20240102030405_x.sql": lite + table, "m/atlas.sum": "h1:x"}, add, RefuseGenerated},
		{"an index of no dialect", one(table), drop, RefuseDialect},
		{"a name of no dialect", one("CREATE TABLE \"a\" (id integer, \"b c\" text);"), of(rename, func(e *Edit) { e.Column = "b c" }), RefuseDialect},
		{"another maker", files{"m/1_x.sql": lite + table, "package.json": `{"dependencies": {"knex": "^3"}}`}, add, RefuseOpen},
		{"a step of Go", files{"m/1_x.sql": lite + table, "m/2_y.go": "package m\n"}, add, RefuseOpen},
		{"a table that is missing", one(lite + table + "\nALTER TABLE q ADD x int;"), add, RefuseOpen},
		{"a table that is half read", one(lite + table + "\nALTER TABLE a FROB;"), add, RefusePartialTable},
		{"changed in a script", files{"m/1_x.sql": lite + table, "s/fix.sql": "ALTER TABLE a ADD COLUMN z int;"}, add, RefusePartialTable},
		{"named by a procedure", one(pg + table + "\nCALL fix_table('a');"), add, RefuseElsewhere},
		{"the tool's own", one(lite + table + "\nCREATE TABLE schema_migrations (version text);"), of(add, func(e *Edit) { e.Table = "schema_migrations" }), RefuseOtherMaker},
		{"made by a dump before", files{"schema.sql": lite + table, "m/1_x.sql": "ALTER TABLE a ADD COLUMN x integer;"}, add, RefuseOtherMaker},
		{"virtual", one("CREATE VIRTUAL TABLE a USING fts5(b);"), add, RefuseVirtual},
		{"USE", one("USE shop;\n" + mysql + table), add, RefuseSettings},
		{"a search path for all", one(pg + table + "\nALTER ROLE x SET search_path TO app;"), add, RefuseSettings},
		{"another file of SQLite", one(lite + "CREATE TABLE other.a (id integer);"), of(add, func(e *Edit) { e.Table = "other.a" }), RefuseSettings},

		{"no such kind", one(lite + table), Edit{Kind: "drop_table", Table: "a"}, RefuseBadEdit},
		{"no table", one(lite + table), of(add, func(e *Edit) { e.Table = "" }), RefuseBadEdit},
		{"what it has no use for", one(lite + table), of(rename, func(e *Edit) { e.Type = "text" }), RefuseBadEdit},
		{"an unknown table", one(lite + table), of(add, func(e *Edit) { e.Table = "q" }), RefuseUnknownName},
		{"an unknown field", one(lite + table), of(rename, func(e *Edit) { e.Column = "q" }), RefuseUnknownName},
		{"an unknown index", one(lite + table), of(drop, func(e *Edit) { e.Index = "q" }), RefuseUnknownName},
		{"a bad name", one(lite + table), of(add, func(e *Edit) { e.Column = "d; DROP TABLE a" }), RefuseBadName},
		{"quotes in a name", one(lite + table), of(rename, func(e *Edit) { e.To = `d"` }), RefuseBadName},
		{"a word of SQL", one(lite + table), of(add, func(e *Edit) { e.Column = "order" }), RefuseBadName},
		{"a word of MySQL", one(mysql + table), of(add, func(e *Edit) { e.Column = "rank" }), RefuseBadName},
		{"a field there is always", one(pg + table), of(add, func(e *Edit) { e.Column = "ctid" }), RefuseBadName},
		{"capitals", one(pg + table), of(add, func(e *Edit) { e.Column = "userName" }), RefuseCapitals},
		{"a capital that may be made small", one(pg + "CREATE TABLE Ж (id integer);"), of(add, func(e *Edit) { e.Table = "Ж" }), RefuseBadName},
		{"a long name", one(pg + table), of(add, func(e *Edit) { e.Column = strings.Repeat("d", 64) }), RefuseBadName},
		{"taken", one(lite + table), of(add, func(e *Edit) { e.Column = "B" }), RefuseNameTaken},
		{"taken by a rename", one(lite + table), of(rename, func(e *Edit) { e.To = "c" }), RefuseNameTaken},
		{"itself", one(lite + table), of(rename, func(e *Edit) { e.To = "B" }), RefuseNameTaken},
		{"NOT NULL", one(lite + table), of(add, func(e *Edit) { e.NotNull = true }), RefuseNeedsDefault},
		{"NOT NULL DEFAULT NULL", one(lite + table), of(add, func(e *Edit) { e.NotNull, e.Default = true, ptr("NULL") }), RefuseNeedsDefault},
		{"a call", one(pg + table), of(add, func(e *Edit) { e.Default = ptr("random()") }), RefuseDefault},
		{"now for a number", one(pg + table), of(add, func(e *Edit) { e.Default = ptr("now()") }), RefuseDefaultType},
		{"now for a date", one(pg + table), of(add, func(e *Edit) { e.Type, e.Default = "date", ptr("now()") }), RefuseDefaultType},
		{"now in SQLite", one(lite + table), of(add, func(e *Edit) { e.Type, e.Default = "datetime", ptr("CURRENT_TIMESTAMP") }), RefuseDefaultMoves},
		{"now of a server that is not known", one(table), of(add, func(e *Edit) { e.Type, e.Default = "timestamp", ptr("CURRENT_TIMESTAMP") }), RefuseDialect},
		{"now() of MySQL", one(mysql + table), of(add, func(e *Edit) { e.Type, e.Default = "datetime", ptr("now()") }), RefuseDefaultType},
		{"now with other digits", one(mysql + table), of(add, func(e *Edit) { e.Type, e.Default = "datetime(6)", ptr("CURRENT_TIMESTAMP(3)") }), RefuseDefaultType},
		{"an enum with a default", one(pg + "CREATE TYPE mood AS ENUM ('a');\n" + table), of(add, func(e *Edit) { e.Type, e.Default = "mood", ptr("'a'") }), RefuseNoDefault},
		{"an enum that must have one", one(pg + "CREATE TYPE mood AS ENUM ('a');\n" + table), of(add, func(e *Edit) { e.Type, e.NotNull = "mood", true }), RefuseNoDefault},
		{"an enum that went", one(pg + "CREATE TYPE mood AS ENUM ('a');\nDROP TYPE mood;\n" + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"an enum with another name", one(pg + "CREATE TYPE mood AS ENUM ('a');\nALTER TYPE mood RENAME TO moods;\n" + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"an enum of a schema", one(pg + "CREATE TYPE app.mood AS ENUM ('a');\n" + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"an enum of a path", one(pg + "SET search_path TO app;\nCREATE TYPE mood AS ENUM ('a');\nSET search_path TO public;\n" + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"an enum the server has by itself", one(pg + "CREATE TYPE point AS ENUM ('a');\n" + table), of(add, func(e *Edit) { e.Type = "point" }), RefuseBadType},
		{"a type that is no enum", one(pg + "CREATE TYPE mood AS (a int);\n" + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"an enum of MySQL", one(mysql + table), of(add, func(e *Edit) { e.Type = "mood" }), RefuseBadType},
		{"a text one server has no default for", one(table), of(add, func(e *Edit) { e.Type, e.Default = "text", ptr("'a'") }), RefuseDialect},
		{"the same with NOT NULL", one(table), of(add, func(e *Edit) { e.Type, e.NotNull = "text", true }), RefuseDialect},
		{"a type of some servers", one(table), of(add, func(e *Edit) { e.Type = "jsonb" }), RefuseDialect},
		{"two statements", one(pg + table), of(add, func(e *Edit) { e.Default = ptr("0; DROP TABLE a") }), RefuseDefault},
		{"a text that goes on", one(pg + table), of(add, func(e *Edit) { e.Type, e.Default = "text", ptr("'a' || 'b'") }), RefuseDefault},
		{"a backslash", one(mysql + table), of(add, func(e *Edit) { e.Type, e.Default = "varchar(9)", ptr(`'a\'`) }), RefuseDefault},
		{"a placeholder", one(pg + table), of(add, func(e *Edit) { e.Type, e.Default = "text", ptr("'${x}'") }), RefuseDefault},
		{"a text for a number", one(pg + table), of(add, func(e *Edit) { e.Default = ptr("'a'") }), RefuseDefaultType},
		{"a number for a truth", one(pg + table), of(add, func(e *Edit) { e.Type, e.Default = "boolean", ptr("0") }), RefuseDefaultType},
		{"a number that is too large", one(pg + table), of(add, func(e *Edit) { e.Type, e.Default = "smallint", ptr("32768") }), RefuseDefaultType},
		{"a text of MySQL", one(mysql + table), of(add, func(e *Edit) { e.Type, e.Default = "text", ptr("'a'") }), RefuseNoDefault},
		{"a text of MySQL that must have one", one(mysql + table), of(add, func(e *Edit) { e.Type, e.NotNull = "text", true }), RefuseNoDefault},
		{"a serial", one(pg + table), of(add, func(e *Edit) { e.Type = "serial" }), RefuseBadType},
		{"a varchar of no length", one(mysql + table), of(add, func(e *Edit) { e.Type = "varchar" }), RefuseBadType},
		{"beside a STRICT table", one("CREATE TABLE a (id integer, b text) STRICT;"), of(add, func(e *Edit) { e.Type = "varchar(9)" }), RefuseBadType},
		{"no type", one(lite + table), of(add, func(e *Edit) { e.Type = "" }), RefuseBadType},

		{"unique", one(lite + table + "\nCREATE UNIQUE INDEX u ON a (c);"), of(drop, func(e *Edit) { e.Index = "u" }), RefuseUniqueIndex},
		{"of a rule", one(lite + "CREATE TABLE a (b text UNIQUE);"), of(drop, func(e *Edit) { e.Index = "sqlite_autoindex_a_1" }), RefuseImplicitIndex},
		{"of a rule of PostgreSQL", one(pg + "CREATE TABLE a (b text UNIQUE);"), of(drop, func(e *Edit) { e.Index = "a_b_key" }), RefuseImplicitIndex},
		{"of a rule with a name", one(pg + "CREATE TABLE a (b text, CONSTRAINT one_b UNIQUE (b));"), of(drop, func(e *Edit) { e.Index = "one_b" }), RefuseImplicitIndex},
		{"of the key", one(pg + table), of(drop, func(e *Edit) { e.Index = "a_pkey" }), RefuseImplicitIndex},
		{"a link leads to it", one(lite + table + "\nCREATE TABLE q (a_id integer REFERENCES a (id));"), of(rename, func(e *Edit) { e.Column = "id" }), RefuseKeyColumn},
		{"a link leads to the key", one(lite + table + "\nCREATE TABLE q (a_id integer REFERENCES a);"), of(rename, func(e *Edit) { e.Column = "id" }), RefuseKeyColumn},
		{"a CHECK of MySQL", one(mysql + "CREATE TABLE a (b integer, CHECK (b > 0));"), rename, RefuseInUse},
		{"a CHECK of another table", one(mysql + "CREATE TABLE a (b integer);\nCREATE TABLE q (b integer, CHECK (b > 0));"), rename, ""},
		{"a field MySQL makes out of it", one(mysql + "CREATE TABLE a (b integer, c integer GENERATED ALWAYS AS (b * 2) STORED);"), rename, RefuseInUse},
		{"a field with another name then", one(mysql + "CREATE TABLE a (e integer, CHECK (e > 0));\nALTER TABLE a RENAME COLUMN e TO b;"), rename, RefuseMayBeInUse},
		{"another field that has a new name", one(mysql + "CREATE TABLE a (b integer, e integer, CHECK (e > 0));\nALTER TABLE a CHANGE COLUMN e c integer;"), rename, RefuseMayBeInUse},
		{"a field with another type", one(mysql + "CREATE TABLE a (b integer, c integer, CHECK (c > 0));\nALTER TABLE a CHANGE b B bigint, CHANGE COLUMN `c` c bigint;"), rename, ""},
		{"an index with another name", one(mysql + "CREATE TABLE a (b integer, c integer, INDEX i (c), CHECK (c > 0));\nALTER TABLE a RENAME INDEX i TO j;"), rename, ""},
		{"a table with another name then", one(mysql + "CREATE TABLE e (b integer, CHECK (b > 0));\nRENAME TABLE e TO a;"), rename, RefuseMayBeInUse},
		{"a CHECK of another table, and a name of a third", one(mysql + "CREATE TABLE a (b integer);\nCREATE TABLE q (b integer, CHECK (b > 0));\nCREATE TABLE w (x integer);\nALTER TABLE w RENAME COLUMN x TO y;"), rename, ""},
		{"a condition with a name that needs quotes", files{"m/1_x.up.sql": lite + "CREATE TABLE a (b integer);\nCREATE INDEX a_b ON a (b) WHERE b > 1;\nALTER TABLE a RENAME COLUMN b TO \"order\";"}, drop, RefuseNoWayBack},
		{"a condition with a name of two words", files{"m/1_x.up.sql": lite + "CREATE TABLE a (b integer);\nCREATE INDEX a_b ON a (b) WHERE b > 1;\nALTER TABLE a RENAME COLUMN b TO \"two words\";\nALTER TABLE a RENAME COLUMN \"two words\" TO d;"}, drop, RefuseNoWayBack},
		{"a condition with another name", files{"m/1_x.up.sql": lite + "CREATE TABLE a (b integer);\nCREATE INDEX a_b ON a (b) WHERE b > 1 AND b IS NOT NULL;\nALTER TABLE a RENAME COLUMN b TO d;"}, drop, ""},
		{"a part of MySQL's", one(mysql + "CREATE TABLE a (b integer) PARTITION BY HASH (b);"), rename, RefuseInUse},
		{"an index of an expression", one(mysql + "CREATE TABLE a (b integer, INDEX x ((b + 1)));"), rename, RefuseInUse},
		{"a CHECK of PostgreSQL", one(pg + "CREATE TABLE a (b integer, CHECK (b > 0));"), rename, ""},
		{"another index of MySQL does for the link", one(mysql + "CREATE TABLE a (b integer, c integer, INDEX a_b (b), INDEX a_c (b, c), FOREIGN KEY (b) REFERENCES z (id));"), drop, ""},
		{"a path of one function", one(pg + table + "\nALTER FUNCTION f() SET search_path = app;"), add, ""},
		{"a link of MySQL needs it", one(mysql + "CREATE TABLE a (b integer, INDEX a_b (b), FOREIGN KEY (b) REFERENCES z (id));"), drop, RefuseInUse},
		{"it runs again", files{"m/V1__x.sql": lite + table, "m/R__v.sql": "DROP VIEW IF EXISTS v; CREATE VIEW v AS SELECT b FROM a;"}, rename, RefuseInUse},
		{"an expression with another name", files{"m/1_x.up.sql": lite + table + "\nCREATE INDEX low ON a (lower(c));\nALTER TABLE a RENAME COLUMN c TO e;"}, of(drop, func(e *Edit) { e.Index = "low" }), RefuseNoWayBack},
	} {
		_, err := propose(t, c.f, c.edit)
		if got := codeOf(err); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		seen[c.want] = true
	}

	f := one(lite + table)
	db := readOne(t, f)
	ask := func(id, version string, edits ...Edit) error {
		_, err := NewReader().Propose(context.Background(), f.input(), id, version, edits, editTime)
		return err
	}
	for name, err := range map[string]error{"another database": ask("q", db.Version, add), "another version": ask(db.ID, "q", add)} {
		if codeOf(err) != RefuseStale {
			t.Errorf("%s: %v", name, err)
		}
	}
	seen[RefuseStale] = true
	if err := ask(db.ID, db.Version); codeOf(err) != RefuseBadEdit {
		t.Errorf("no edits: %v", err)
	}
	if err := ask(db.ID, db.Version, slices.Repeat([]Edit{add}, maxEdits+1)...); codeOf(err) != RefuseBadEdit {
		t.Errorf("too many: %v", err)
	}
	// One edit that cannot be done is the end of all, and is named.
	var r *Refusal
	if err := ask(db.ID, db.Version, add, rename); !errors.As(err, &r) || r.Code != RefuseNameTaken || r.Edit != 1 {
		t.Errorf("the second one: %v", err)
	}
	for _, code := range RefusalCodes {
		if !seen[code] && code != RefuseNotVerified { // see TestPropose_LooksAtWhatItMade
			t.Errorf("no example of %s", code)
		}
	}
}

func TestPropose_TypeIsOneType(t *testing.T) {
	for dialect, first := range map[string]string{
		SQLite: "PRAGMA x;", Postgres: "CREATE EXTENSION x;", MySQL: "CREATE TABLE z (id int AUTO_INCREMENT PRIMARY KEY);", "": "",
	} {
		f := files{"m/1_x.sql": first + "\nCREATE TABLE users (id integer);"}
		for _, typ := range []string{"TEXT); DROP TABLE users; --", "TEXT DEFAULT 1", "TEXT, x TEXT", "integer PRIMARY KEY", "integer REFERENCES users", "text NOT NULL", "text -- x",
			"text /* x */", "text\n", "text\x00", "\"text\"", "text;", "integer GENERATED ALWAYS AS (1)", "varchar(1)(2)", "varchar(-1)", "varchar(0)", "varchar(99999999999999999999)",
			"numeric(2,3)", "int[][]", "text COLLATE x", "ｔext", "enum('a')", "public.t", "(text)", "int unsigned unsigned", "timestamp with time zone(3)", "time without time zone(3)", "timestamp with(3) time zone", "int unsigned(11)", "decimal unsigned(10,2)", "character(9) varying", "double(3) precision", "with time zone"} {
			if _, err := propose(t, f, Edit{Kind: EditAddColumn, Table: "users", Column: "a", Type: typ}); codeOf(err) != RefuseBadType {
				t.Errorf("%s: %q: %v", dialect, typ, err)
			}
		}
	}
}

// A text that a server takes as one may still be cut by a tool that knows less
// of SQL, or be given another meaning.
func TestPropose_DefaultIsOneValue(t *testing.T) {
	for dialect, first := range map[string]string{SQLite: "PRAGMA x;", Postgres: "CREATE EXTENSION x;", MySQL: "CREATE TABLE z (id int AUTO_INCREMENT PRIMARY KEY);"} {
		f := files{"m/1_x.sql": first + "\nCREATE TABLE users (id integer);"}
		for _, v := range []string{"", "'", "'''", "'a", "'a' 'b'", "'a', b text DEFAULT 'c'", "'a;b'", "'a--b'", "'/* a'", "'a */'", "'a\nb'", "'a\tb'", "'a\x00b'", "'\xff'", "'${a}'", "'{{a}}'",
			`'\'`, `'a\''`, "\"a\"", "E'a'", "x'00'", "$$a$$", "(1)", "1e5", "0x10", "1.", ".5", "--1", "1 + 1", "CURRENT_TIMESTAMP()", "CURRENT_TIMESTAMP(9)", "now(1)", "now() + 1", "CURRENT_DATE", "NULL)", "TRUE,", "users.id", "'" + strings.Repeat("a", maxText) + "'"} {
			if _, err := propose(t, f, Edit{Kind: EditAddColumn, Table: "users", Column: "a", Type: "varchar(2000)", Default: &v}); codeOf(err) != RefuseDefault {
				t.Errorf("%s: %q: %v", dialect, v, err)
			}
		}
		for _, v := range []string{"''", "'a: b, c? 50% [d] {e} #1 <f@g.h>'", "'don''t'", "'- a -'", " 'a' "} {
			if _, err := propose(t, f, Edit{Kind: EditAddColumn, Table: "users", Column: "a", Type: "varchar(2000)", Default: &v}); err != nil {
				t.Errorf("%s: %q: %v", dialect, v, err)
			}
		}
	}
	for _, c := range [][2]string{{MySQL, "varchar(16384)"}, {MySQL, "decimal(66,2)"}, {MySQL, "datetime(7)"}, {Postgres, "timestamp(7)"}, {Postgres, "numeric(1001)"}, {Postgres, "int unsigned"}, {MySQL, "text[]"}, {MySQL, "text(3)"}} {
		if typ, ok := readType(c[0], false, c[1]); ok {
			t.Errorf("%s: %s is read as %+v", c[0], c[1], typ)
		}
	}
}

func TestPropose_DialectWords(t *testing.T) {
	const (
		pg = `CREATE EXTENSION x;
CREATE TABLE app.users (id bigserial PRIMARY KEY, "userName" text, bio text, tags jsonb);
CREATE TABLE public.posts (id bigserial PRIMARY KEY, title text, body text);
CREATE TABLE Notes (id bigserial PRIMARY KEY, Text text);
CREATE INDEX CONCURRENTLY users_tags ON app.users USING gin (tags jsonb_path_ops);
CREATE INDEX users_name ON app.users ("userName" DESC NULLS LAST) INCLUDE (bio) WHERE bio IS NOT NULL;
CREATE INDEX posts_low ON public.posts (lower(title));
CREATE INDEX posts_fill ON public.posts (title) WITH (fillfactor = 70);`
		mysql = "CREATE TABLE users (id int AUTO_INCREMENT PRIMARY KEY, name varchar(200), bio text, `group` int, KEY by_group (`group`)) ENGINE=InnoDB;\n" +
			"CREATE INDEX by_name ON users (name(10) DESC);\nCREATE FULLTEXT INDEX by_bio ON users (bio);\nCREATE INDEX by_hash USING HASH ON users (name);"
	)
	for _, c := range []struct {
		sql      string
		edit     Edit
		up, down string
		notes    string
	}{
		{pg, Edit{Kind: EditAddColumn, Table: "app.users", Column: "seen", Type: "timestamp(3) with time zone", NotNull: true, Default: ptr("'2024-01-02 03:04:05+00'")},
			`ALTER TABLE "app"."users" ADD COLUMN "seen" timestamp(3) with time zone NOT NULL DEFAULT '2024-01-02 03:04:05+00';`, `ALTER TABLE "app"."users" DROP COLUMN "seen";`, ""},
		{pg, Edit{Kind: EditAddColumn, Table: "app.users", Column: "nickName", Type: "text[]", Default: ptr("'{}'")},
			`ALTER TABLE "app"."users" ADD COLUMN "nickName" text[] DEFAULT '{}';`, `ALTER TABLE "app"."users" DROP COLUMN "nickName";`, ""},
		{pg, Edit{Kind: EditAddColumn, Table: "posts", Column: "price", Type: "numeric( 10 , 2 )", Default: ptr("-1.50")},
			`ALTER TABLE "public"."posts" ADD COLUMN "price" numeric(10,2) DEFAULT -1.50;`, `ALTER TABLE "public"."posts" DROP COLUMN "price";`, ""},
		{pg, Edit{Kind: EditRenameColumn, Table: "app.users", Column: `"userName"`, To: "name"},
			`ALTER TABLE "app"."users" RENAME COLUMN "userName" TO "name";`, `ALTER TABLE "app"."users" RENAME COLUMN "name" TO "userName";`, ""},
		{pg, Edit{Kind: EditRenameColumn, Table: "notes", Column: "text", To: "words"},
			`ALTER TABLE "notes" RENAME COLUMN "text" TO "words";`, `ALTER TABLE "notes" RENAME COLUMN "words" TO "text";`, ""},
		{pg, Edit{Kind: EditDropIndex, Table: "app.users", Index: "users_tags"},
			`DROP INDEX "app"."users_tags";`, `CREATE INDEX "users_tags" ON "app"."users" USING gin ("tags" jsonb_path_ops);`, ""},
		{pg, Edit{Kind: EditDropIndex, Table: "app.users", Index: "users_name"},
			`DROP INDEX "app"."users_name";`, `CREATE INDEX "users_name" ON "app"."users" ("userName" DESC NULLS LAST) INCLUDE (bio) WHERE bio IS NOT NULL;`, ""},
		{pg, Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_low"}, `DROP INDEX "public"."posts_low";`, `CREATE INDEX posts_low ON public.posts (lower(title));`, ""},
		{pg, Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_fill"}, `DROP INDEX "public"."posts_fill";`, `CREATE INDEX posts_fill ON public.posts (title) WITH (fillfactor = 70);`, ""},
		{mysql, Edit{Kind: EditAddColumn, Table: "users", Column: "n", Type: "BIGINT(20) UNSIGNED", NotNull: true, Default: ptr("18446744073709551615")},
			"ALTER TABLE `users` ADD COLUMN `n` BIGINT(20) UNSIGNED NOT NULL DEFAULT 18446744073709551615;", "ALTER TABLE `users` DROP COLUMN `n`;", ""},
		{mysql, Edit{Kind: EditAddColumn, Table: "users", Column: "at", Type: "timestamp", Default: ptr("NULL")},
			"ALTER TABLE `users` ADD COLUMN `at` timestamp NULL DEFAULT NULL;", "ALTER TABLE `users` DROP COLUMN `at`;", ""},
		{mysql, Edit{Kind: EditRenameColumn, Table: "users", Column: "group", To: "team"},
			"ALTER TABLE `users` RENAME COLUMN `group` TO `team`;", "ALTER TABLE `users` RENAME COLUMN `team` TO `group`;", NoteRenameNeedsMySQL},
		{mysql, Edit{Kind: EditDropIndex, Table: "users", Index: "by_name"}, "DROP INDEX `by_name` ON `users`;", "CREATE INDEX `by_name` ON `users` (`name`(10) DESC);", ""},
		{mysql, Edit{Kind: EditDropIndex, Table: "users", Index: "by_bio"}, "DROP INDEX `by_bio` ON `users`;", "CREATE FULLTEXT INDEX `by_bio` ON `users` (`bio`);", ""},
		{mysql, Edit{Kind: EditDropIndex, Table: "users", Index: "by_hash"}, "DROP INDEX `by_hash` ON `users`;", "CREATE INDEX `by_hash` USING hash ON `users` (`name`);", ""},
		{mysql, Edit{Kind: EditDropIndex, Table: "users", Index: "by_group"}, "DROP INDEX `by_group` ON `users`;", "CREATE INDEX `by_group` ON `users` (`group`);", ""},
		{"CREATE TABLE users (id integer, name text);", Edit{Kind: EditRenameColumn, Table: "users", Column: "name", To: "called"},
			"ALTER TABLE users RENAME COLUMN name TO called;", "ALTER TABLE users RENAME COLUMN called TO name;", NoteRenameNeedsSQLite + " " + NoteRenameNeedsMySQL},
		{pg, Edit{Kind: EditAddColumn, Table: "posts", Column: "at", Type: "timestamptz", NotNull: true, Default: ptr("now()")},
			`ALTER TABLE "public"."posts" ADD COLUMN "at" timestamptz NOT NULL DEFAULT now();`, `ALTER TABLE "public"."posts" DROP COLUMN "at";`, ""},
		{pg, Edit{Kind: EditAddColumn, Table: "posts", Column: "at", Type: "timestamp(3)", Default: ptr("current_timestamp")},
			`ALTER TABLE "public"."posts" ADD COLUMN "at" timestamp(3) DEFAULT current_timestamp;`, `ALTER TABLE "public"."posts" DROP COLUMN "at";`, ""},
		{pg + "\nDO $$ BEGIN CREATE TYPE mood AS ENUM ('a', 'b'); EXCEPTION WHEN duplicate_object THEN NULL; END $$;", Edit{Kind: EditAddColumn, Table: "posts", Column: "mood", Type: "Mood"},
			`ALTER TABLE "public"."posts" ADD COLUMN "mood" mood;`, `ALTER TABLE "public"."posts" DROP COLUMN "mood";`, ""},
		{pg + "\nCREATE TYPE public.mood AS ENUM ('a', 'b');\nALTER TYPE mood ADD VALUE 'c';", Edit{Kind: EditAddColumn, Table: "posts", Column: "mood", Type: "public.mood"},
			`ALTER TABLE "public"."posts" ADD COLUMN "mood" public.mood;`, `ALTER TABLE "public"."posts" DROP COLUMN "mood";`, ""},
		{mysql, Edit{Kind: EditAddColumn, Table: "users", Column: "at", Type: "datetime(6)", NotNull: true, Default: ptr("CURRENT_TIMESTAMP(6)")},
			"ALTER TABLE `users` ADD COLUMN `at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6);", "ALTER TABLE `users` DROP COLUMN `at`;", ""},
		{mysql, Edit{Kind: EditAddColumn, Table: "users", Column: "at", Type: "timestamp", Default: ptr("CURRENT_TIMESTAMP")},
			"ALTER TABLE `users` ADD COLUMN `at` timestamp NULL DEFAULT CURRENT_TIMESTAMP;", "ALTER TABLE `users` DROP COLUMN `at`;", ""},
		{pg + "\nCOMMENT ON INDEX public.posts_low IS 'x';", Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_low"}, `DROP INDEX "public"."posts_low";`, `CREATE INDEX posts_low ON public.posts (lower(title));`, NoteIndexComesBackPlain},
		{pg + "\nCOMMENT ON INDEX posts_low IS 'x';\nALTER TABLE notes RENAME COLUMN text TO words;", Edit{Kind: EditDropIndex, Table: "app.users", Index: "users_tags"},
			`DROP INDEX "app"."users_tags";`, `CREATE INDEX "users_tags" ON "app"."users" USING gin ("tags" jsonb_path_ops);`, ""},
		{pg + "\nCOMMENT ON INDEX app.users_tags IS 'x';\nALTER INDEX app.users_tags RENAME TO by_tags;", Edit{Kind: EditDropIndex, Table: "app.users", Index: "by_tags"},
			`DROP INDEX "app"."by_tags";`, `CREATE INDEX "by_tags" ON "app"."users" USING gin ("tags" jsonb_path_ops);`, NoteIndexComesBackPlain},
		{pg + "\nCLUSTER posts USING posts_low;", Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_low"}, `DROP INDEX "public"."posts_low";`, `CREATE INDEX posts_low ON public.posts (lower(title));`, NoteIndexComesBackPlain},
		{pg + "\nALTER TABLE posts CLUSTER ON posts_low;", Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_low"}, `DROP INDEX "public"."posts_low";`, `CREATE INDEX posts_low ON public.posts (lower(title));`, NoteIndexComesBackPlain},
		{pg + "\nALTER INDEX posts_low ALTER COLUMN 1 SET STATISTICS 100;", Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_low"}, `DROP INDEX "public"."posts_low";`, `CREATE INDEX posts_low ON public.posts (lower(title));`, NoteIndexComesBackPlain},
		{pg + "\nALTER INDEX posts_low SET TABLESPACE t;", Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_fill"}, `DROP INDEX "public"."posts_fill";`, `CREATE INDEX posts_fill ON public.posts (title) WITH (fillfactor = 70);`, ""},
		{mysql + "\nALTER TABLE users ALTER INDEX by_name INVISIBLE;", Edit{Kind: EditDropIndex, Table: "users", Index: "by_name"}, "DROP INDEX `by_name` ON `users`;", "CREATE INDEX `by_name` ON `users` (`name`(10) DESC);", NoteIndexComesBackPlain},
	} {
		p, err := propose(t, files{"m/1_x.up.sql": c.sql, "m/1_x.down.sql": "DROP TABLE users;"}, c.edit)
		if err != nil {
			t.Errorf("%+v: %v", c.edit, err)
			continue
		}
		if p.Files[0].After != c.up+"\n" || p.Files[1].After != c.down+"\n" {
			t.Errorf("%+v gives\n%s%swant\n%s\n%s", c.edit, p.Files[0].After, p.Files[1].After, c.up, c.down)
		}
		if got := strings.Join(p.Notes, " "); got != c.notes {
			t.Errorf("%+v: notes %q, want %q", c.edit, got, c.notes)
		}
	}
	p := proposed(t, files{"m/1_x.up.sql": mysql}, Edit{Kind: EditAddColumn, Table: "users", Column: "x", Type: "int"}, Edit{Kind: EditDropIndex, Table: "users", Index: "by_name"})
	if !slices.Contains(p.Notes, NoteSeveralStatements) {
		t.Errorf("notes %q", p.Notes)
	}
}

func TestPropose_ByHand(t *testing.T) {
	f := files{
		"m/1_x.sql":     "PRAGMA x;\nCREATE TABLE a (id integer PRIMARY KEY, b text, c text);\nCREATE INDEX a_b ON a (b);\nCREATE TABLE q (b text);\nCREATE VIEW v AS SELECT b FROM a;",
		"db/schema.sql": "CREATE TABLE a (id integer PRIMARY KEY, b text, c text);\nCREATE INDEX a_b ON a (b);\nCREATE TABLE q (b text);",
		"s/s.go":        "package s\n\nfunc f() {\n\tdb.Query(\"SELECT b FROM a WHERE c = ?\")\n\tdb.Query(\"SELECT b FROM q\")\n\tdb.Exec(\"INSERT INTO a VALUES (?, ?, ?)\")\n\tdb.Query(\"SELECT c FROM a INDEXED BY a_b\")\n\tdb.Query(\"SELECT * FROM a\")\n\tdb.Query(\"SELECT count(*) FROM a\")\n}\n",
	}
	hands := func(p *Proposal) string {
		var out []string
		for _, h := range p.ByHand {
			out = append(out, h.Reason+" "+h.At.File+" "+f[h.At.File][h.At.Start:min(h.At.End, h.At.Start+6)])
		}
		return strings.Join(out, "; ")
	}
	for _, c := range []struct {
		edit Edit
		want string
	}{
		{Edit{Kind: EditRenameColumn, Table: "a", Column: "b", To: "d"}, "copy db/schema.sql a (id ; view m/1_x.sql b; view m/1_x.sql a; query s/s.go *"},
		{Edit{Kind: EditAddColumn, Table: "a", Column: "d", Type: "text"}, "copy db/schema.sql a (id ; query s/s.go a; query s/s.go *"},
		{Edit{Kind: EditDropIndex, Table: "a", Index: "a_b"}, "copy db/schema.sql a (id ; mention db/schema.sql a_b; mention s/s.go a_b"},
	} {
		if got := hands(proposed(t, f, c.edit)); got != c.want {
			t.Errorf("%s: %s, want %s", c.edit.Kind, got, c.want)
		}
	}
}

// A view or a trigger that takes all the fields of a table has one more, or one
// with another name.
func TestPropose_StarsByHand(t *testing.T) {
	const (
		lite = "PRAGMA x;\nCREATE TABLE a (id integer PRIMARY KEY, b text);\nCREATE TABLE log (id integer, b text);\n"
		pg   = "CREATE EXTENSION x;\nCREATE TABLE a (id integer PRIMARY KEY, b text);\nCREATE TABLE log (id integer, b text);\n"
	)
	const my = "SET NAMES utf8mb4;\nCREATE TABLE a (id integer AUTO_INCREMENT PRIMARY KEY, b text);\nCREATE TABLE log (id integer, b text);\n"
	add, rename := Edit{Kind: EditAddColumn, Table: "a", Column: "d", Type: "integer"}, Edit{Kind: EditRenameColumn, Table: "a", Column: "b", To: "d"}
	for sql, want := range map[string]string{
		pg + "CREATE VIEW v AS SELECT DISTINCT ON (id) * FROM a;":                                                                    HandView,
		pg + "CREATE VIEW v AS SELECT DISTINCT ON (id) *, 1 AS x FROM a;":                                                            HandView,
		my + "CREATE VIEW v AS SELECT STRAIGHT_JOIN * FROM a;":                                                                       HandView,
		pg + "CREATE VIEW v AS TABLE a;":                                                                                             HandView,
		pg + "CREATE VIEW v AS SELECT (id) * 2 AS x FROM a;":                                                                         "",
		pg + "CREATE VIEW v AS SELECT * FROM log;\nALTER TABLE log RENAME TO log2;":                                                  "",
		"PRAGMA x;\nCREATE TABLE q (id integer PRIMARY KEY, b text);\nCREATE VIEW v AS SELECT * FROM q;\nALTER TABLE q RENAME TO a;": HandView,
		"SET NAMES utf8mb4;\nCREATE TABLE q (id integer AUTO_INCREMENT PRIMARY KEY, b text);\nCREATE VIEW v AS SELECT * FROM q;\nCREATE TABLE z (id integer);\nRENAME TABLE z TO y, q TO a;": HandView,
		lite + "CREATE VIEW v AS SELECT * FROM a;":                                                                                HandView,
		lite + "CREATE VIEW v AS SELECT x.*, 1 FROM a x;":                                                                         HandView,
		lite + "CREATE VIEW v AS SELECT id, count(*) FROM a;":                                                                     "",
		lite + "CREATE VIEW v AS SELECT id * 2 FROM a;":                                                                           "",
		lite + "CREATE VIEW v AS SELECT * FROM a;\nDROP VIEW v;":                                                                  "",
		lite + "CREATE VIEW v AS SELECT * FROM a;\nDROP VIEW v;\nCREATE VIEW v AS SELECT id FROM a;":                              "",
		lite + "CREATE TRIGGER t AFTER INSERT ON a BEGIN INSERT INTO log SELECT * FROM a; END;\nDROP TRIGGER t;":                  "",
		pg + "CREATE VIEW v AS SELECT * FROM a;\nCREATE OR REPLACE VIEW v AS SELECT id FROM a;":                                   "",
		pg + "CREATE FUNCTION f() RETURNS a AS $$ INSERT INTO a (b) VALUES ('x') RETURNING * $$ LANGUAGE sql;":                    HandMention,
		lite + "CREATE VIEW v AS SELECT * FROM log;":                                                                              "",
		lite + "CREATE TRIGGER t AFTER INSERT ON a BEGIN INSERT INTO log SELECT * FROM a; END;":                                   HandMention,
		lite + "CREATE TRIGGER t AFTER INSERT ON a BEGIN INSERT INTO log SELECT NEW.id, NEW.id; END;":                             "",
		pg + "CREATE MATERIALIZED VIEW v AS SELECT * FROM a;":                                                                     HandView,
		pg + "CREATE FUNCTION f() RETURNS trigger AS $$ BEGIN INSERT INTO log SELECT NEW.*; RETURN NEW; END $$ LANGUAGE plpgsql;": HandMention,
		pg + "CREATE FUNCTION f() RETURNS bigint AS $$ SELECT count(*) FROM a $$ LANGUAGE sql;":                                   "",
	} {
		for _, edit := range []Edit{add, rename} {
			p, err := propose(t, files{"m/1_x.sql": sql}, edit)
			if err != nil {
				t.Errorf("%s: %v", sql, err)
				continue
			}
			got := ""
			for _, h := range p.ByHand {
				if h.Column == "*" {
					got = h.Reason
				}
			}
			if got != want {
				t.Errorf("%s of %s: %q, want %q, of %+v", edit.Kind, sql, got, want, p.ByHand)
			}
		}
	}
}

// What opens and closes a transaction is written as the step before has it.
func TestPropose_TransactionOfTheNeighbour(t *testing.T) {
	for around, want := range map[string]string{
		"START TRANSACTION; COMMIT;": "START TRANSACTION; COMMIT;", "BEGIN; END;": "BEGIN; END;", "BEGIN TRANSACTION; END TRANSACTION;": "BEGIN TRANSACTION; END TRANSACTION;",
		"begin; commit;": "begin; commit;", "BEGIN IMMEDIATE; COMMIT;": "BEGIN IMMEDIATE; COMMIT;", "START TRANSACTION ISOLATION LEVEL SERIALIZABLE; COMMIT WORK;": "START TRANSACTION; COMMIT WORK;",
	} {
		begin, end, _ := strings.Cut(around, "; ")
		p, err := propose(t, files{"m/1_x.sql": "CREATE TABLE a (id integer);", "m/2_x.sql": begin + ";\nCREATE TABLE z (id integer);\n" + end + "\n"},
			Edit{Kind: EditAddColumn, Table: "a", Column: "b", Type: "integer"})
		if err != nil {
			t.Errorf("%s: %v", around, err)
			continue
		}
		lines := strings.Split(strings.TrimSpace(p.Files[0].After), "\n")
		got := ""
		if len(lines) == 3 {
			got = lines[0] + " " + lines[2]
		}
		if got != want {
			t.Errorf("%s: %q, want %q", around, got, want)
		}
	}
}

// What the files give when they are read again is looked at: here the proposal
// is made to be another than was asked for.
func TestPropose_LooksAtWhatItMade(t *testing.T) {
	for name, spoil := range map[string]func(e *editor, step *newStep){
		"nothing": func(e *editor, step *newStep) {},
		"another type": func(e *editor, step *newStep) {
			step.files[0].After = strings.Replace(step.files[0].After, "integer", "text", 1)
		},
		"one table more":     func(e *editor, step *newStep) { step.files[0].After += "CREATE TABLE q (id int);" },
		"another table":      func(e *editor, step *newStep) { step.files[0].After += "ALTER TABLE posts ADD COLUMN z int;" },
		"no way back":        func(e *editor, step *newStep) { step.files[1].After = "" },
		"another way back":   func(e *editor, step *newStep) { e.down[0] = `ALTER TABLE users DROP COLUMN name;` },
		"another number":     func(e *editor, step *newStep) { step.files[0].Path = "m/000001_x.up.sql" },
		"another folder":     func(e *editor, step *newStep) { step.files[0].Path = "n/000003_x.up.sql" },
		"what is not read":   func(e *editor, step *newStep) { step.files[0].After += "ALTER TABLE users FROB;" },
		"a name that is not": func(e *editor, step *newStep) { step.files[0].Path = "m/x.sql" },
		"no step":            func(e *editor, step *newStep) { step.files[0].Path = "m/R__x.sql" }, // Flyway counts none
	} {
		f := editFolders["migrate"].files
		if name == "no step" {
			f = editFolders["flyway with a way back"].files
		}
		p, dbs, err := NewReader().pass(context.Background(), f.input())
		if err != nil {
			t.Fatal(err)
		}
		e, refused := p.editor(&dbs[0], 0)
		if refused != nil {
			t.Fatal(refused)
		}
		if refused := e.edit(&Edit{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer"}); refused != nil {
			t.Fatal(refused)
		}
		step, _ := e.folder.next("x", editTime, e.up, e.down)
		spoil(e, step)
		if ok, err := e.verify(step, nil, editTime); err != nil || ok != (name == "nothing") {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
}

// A proposal leaves what the reader keeps as it was.
func TestPropose_ChangesNothingThatIsKept(t *testing.T) {
	f := editFolders["goose"].files
	r := NewReader()
	first, err := r.Read(context.Background(), f.input())
	if err != nil {
		t.Fatal(err)
	}
	was := asJSON(t, shapesOf(first))
	ran := r.ran
	for _, k := range editKinds {
		if _, err := r.Propose(context.Background(), f.input(), first[0].ID, first[0].Version, k.edits, editTime); err != nil {
			t.Fatal(err)
		}
	}
	if asJSON(t, shapesOf(first)) != was {
		t.Error("what was given before is another now")
	}
	ran, before := r.ran, ran
	again, err := r.Read(context.Background(), f.input())
	if err != nil || asJSON(t, shapesOf(again)) != was {
		t.Errorf("read again it is another: %v", err)
	}
	if r.ran != ran {
		t.Errorf("the schema was read again; %d before", before)
	}
}

func TestPropose_Cancel(t *testing.T) {
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "CREATE TABLE t%d (id integer);\n", i)
	}
	t.Run("migrations", func(t *testing.T) {
		stopsAnywhere(t, files{"m/1_x.up.sql": editOne + "\n" + b.String(), "a.go": "package a\n"},
			Edit{Kind: EditAddColumn, Table: "users", Column: "age", Type: "integer"}, Edit{Kind: EditDropIndex, Table: "posts", Index: "posts_title"})
	})
	t.Run("Go", func(t *testing.T) {
		stopsAnywhere(t, files{"s/s.go": goStore + goFileOf("func more() { db.Exec(~" + b.String() + "~) }")[len("package store\n"):]}, goEdits["all of them"].edits...)
	})
}

// stopsAnywhere stops a proposal at every look at the context there is.
func stopsAnywhere(t *testing.T, f files, edits ...Edit) {
	db := readOne(t, f)
	r := NewReader()
	ask := func(ctx context.Context) (*Proposal, error) {
		return r.Propose(ctx, f.input(), db.ID, db.Version, edits, editTime)
	}
	want, err := ask(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	looks := &stops{Context: context.Background(), left: 1 << 30}
	if _, err := ask(looks); err != nil {
		t.Fatal(err)
	}
	total := 1<<30 - looks.left
	if total < 20 {
		t.Errorf("the context is looked at %d times", total)
	}
	for left := range total {
		if p, err := ask(&stops{Context: context.Background(), left: left}); !errors.Is(err, context.Canceled) || p != nil {
			t.Fatalf("stopped after %d of %d looks: %+v, %v", left, total, p, err)
		}
	}
	if again, err := ask(context.Background()); err != nil || asJSON(t, again) != asJSON(t, want) {
		t.Errorf("after them it is %+v, %v", again, err)
	}
}

func TestPropose_CostGrowsEvenly(t *testing.T) {
	var edits []Edit
	for i := range maxEdits / 4 {
		edits = append(edits, Edit{Kind: EditAddColumn, Table: "a", Column: fmt.Sprintf("n%d", i), Type: "text"},
			Edit{Kind: EditRenameColumn, Table: "a", Column: fmt.Sprintf("n%d", i), To: fmt.Sprintf("m%d", i)},
			Edit{Kind: EditRenameColumn, Table: "a", Column: fmt.Sprintf("c%d", i), To: fmt.Sprintf("d%d", i)},
			Edit{Kind: EditDropIndex, Table: "a", Index: fmt.Sprintf("x%d", i)})
	}
	type asked struct {
		f  files
		db Database
	}
	known := map[string]*asked{}
	for name, make := range map[string]func(n int) files{
		"tables": func(n int) files {
			var b, q strings.Builder
			b.WriteString("PRAGMA x;\nCREATE TABLE a (id integer")
			for i := range 100 {
				fmt.Fprintf(&b, ", c%d text", i)
			}
			b.WriteString(");\n")
			for i := range 100 {
				fmt.Fprintf(&b, "CREATE INDEX x%d ON a (c%d) WHERE c%d > 1;\n", i, i, i)
			}
			for i := range n {
				fmt.Fprintf(&b, "CREATE TABLE t%d (id integer REFERENCES q (id), b text);\n", i)
				fmt.Fprintf(&q, "SELECT c1 FROM a WHERE id = %d;\n", i)
			}
			return files{"m/1_x.up.sql": b.String() + "CREATE TABLE q (id integer);", "q.sql": q.String()}
		},
		"fields and indexes": func(n int) files {
			var b strings.Builder
			n /= 5 // the reader goes through the fields for every index
			b.WriteString("PRAGMA x;\nCREATE TABLE a (id integer")
			for i := range n {
				fmt.Fprintf(&b, ", c%d text", i)
			}
			b.WriteString(");\n")
			for i := range n {
				fmt.Fprintf(&b, "CREATE INDEX x%d ON a (c%d) WHERE c%d > 1;\n", i, i, i)
			}
			return files{"m/1_x.up.sql": b.String()}
		},
		"migrations": func(n int) files {
			f := files{"m/1_x.up.sql": "PRAGMA x;\nCREATE TABLE a (id integer);"}
			for i := range 100 {
				f["m/1_x.up.sql"] += fmt.Sprintf("ALTER TABLE a ADD COLUMN c%d text; CREATE INDEX x%d ON a (c%d);\n", i, i, i)
			}
			for i := range n {
				f[fmt.Sprintf("m/%d_x.up.sql", i+2)] = fmt.Sprintf("CREATE TABLE t%d (id integer);", i)
			}
			return f
		},
		"statements of Go": func(n int) files {
			var b, q strings.Builder
			b.WriteString("CREATE TABLE a (id integer")
			for i := range 100 {
				fmt.Fprintf(&b, ", c%d text", i)
			}
			b.WriteString(");\n")
			for i := range 100 {
				fmt.Fprintf(&b, "CREATE INDEX x%d ON a (c%d) WHERE c%d > 1;\n", i, i, i)
			}
			for i := range n {
				fmt.Fprintf(&b, "CREATE TABLE t%d (id integer);\n", i)
				fmt.Fprintf(&q, "func q%d() { db.Query(\"SELECT c1 FROM a WHERE id = %d\"); db.Exec(\"PRAGMA user_version = 3\") }\n", i, i)
			}
			return files{"s/s.go": goTable("~"+b.String()+"~") + q.String()}
		},
	} {
		growsEvenly(t, name, func(n int) {
			key := fmt.Sprint(name, n)
			if known[key] == nil {
				f := make(n)
				known[key] = &asked{f, readOne(t, f)}
			}
			a := known[key]
			if _, err := NewReader().Propose(context.Background(), a.f.input(), a.db.ID, a.db.Version, edits, editTime); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}, 500)
	}
}

// What a migration does here SQLite does too, whatever the type and the default
// are; and what it would not keep as it is written is refused.
func TestPropose_TypesAndDefaults(t *testing.T) {
	values := []string{"NULL", "true", "FALSE", "0", "-1", "+7", "3.14", "255", "2147483648", "9223372036854775808", "''", "'a'", "'it''s'", "'{\"a\": [1]}'",
		"'2024-02-30'", "'2024-02-29'", "'12:30'", "'2024-02-29 12:30:00'", "'ж'"}
	for name := range typesOf[SQLite] {
		f := files{"m/1_x.up.sql": "PRAGMA x;\nCREATE TABLE a (id integer);"}
		took := 0
		for _, v := range values {
			p, err := propose(t, f, Edit{Kind: EditAddColumn, Table: "a", Column: "b", Type: name, NotNull: v != "NULL", Default: &v})
			if err != nil {
				if want := map[bool]string{true: RefuseNoDefault, false: RefuseDefaultType}[name == "blob"]; codeOf(err) != want {
					t.Errorf("%s %s: %v", name, v, err)
				}
				continue
			}
			took++
			db := openSQLite(t, f["m/1_x.up.sql"], "INSERT INTO a VALUES (1)", p.Files[0].After)
			got := rows(t, db, "SELECT b IS "+v+" FROM a")
			if got[0][0].(int64) != 1 {
				t.Errorf("%s: %s is not what the row has", name, v)
			}
		}
		if took < 1 || took == len(values) {
			t.Errorf("%s takes %d of %d", name, took, len(values))
		}
	}
	for dialect, list := range typesOf {
		for name, known := range list {
			sql := name
			if known.least > 0 {
				sql += "(9)"
			}
			if typ, ok := readType(dialect, false, sql); !ok || typ.sql != sql {
				t.Errorf("%s: %s is read as %+v", dialect, sql, typ)
			}
		}
	}
}
