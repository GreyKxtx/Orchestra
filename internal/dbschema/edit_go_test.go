package dbschema

import (
	"database/sql"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// goStore keeps its tables in the ways a program does: some are made again when
// the version is another one, one gets its new fields out of a list, and one is
// only made where there is none.
var goStore = goFileOf(`import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Схема хранилища.
const schemaVersion = 5 // версия

type Store struct{ db *sql.DB }

func Open(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	return (&Store{db: db}).open()
}

func (s *Store) has(table, column string) bool {
	n := 0
	_ = s.db.QueryRow("SELECT count(*) FROM pragma_table_xinfo(?) AS t WHERE t.name = ?", table, column).Scan(&n)
	return n > 0
}

func (s *Store) open() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v != schemaVersion {
		return s.migrate()
	}
	return s.ensureColumns()
}

func (s *Store) migrate() error {
	const drop = ~
    DROP TABLE IF EXISTS nodes;
    DROP TABLE IF EXISTS files;~
	const ddl = ~
    CREATE TABLE files (
        id   INTEGER PRIMARY KEY, -- ключ
        path TEXT NOT NULL UNIQUE,
        size INTEGER NOT NULL DEFAULT -1 -- в байтах
    );
    CREATE TABLE nodes (
        id      INTEGER PRIMARY KEY AUTOINCREMENT,
        file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        name    TEXT NOT NULL CHECK (name <> 'name' AND length(name) < 100), -- name: имя
        kind    TEXT,
        twice   TEXT GENERATED ALWAYS AS (name || name) VIRTUAL,
        CONSTRAINT one_name UNIQUE (file_id, name)
    );
    CREATE INDEX idx_nodes_name ON nodes(name COLLATE NOCASE DESC) WHERE name IS NOT NULL;
    CREATE INDEX idx_nodes_kind ON nodes(kind);
    ~
	if _, err := s.db.Exec(drop); err != nil {
		return err
	}
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	_, err := s.db.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion))
	return err
}

func (s *Store) ensureColumns() error {
	for _, c := range []struct{ table, name, ddl string }{
		// Размер появился позже.
		{"files", "size", "INTEGER NOT NULL DEFAULT -1"},
	} {
		if s.has(c.table, c.name) {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.name + " " + c.ddl); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(~CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT)~)
	return err
}

func (s *Store) names() { s.db.Query("SELECT name, size FROM nodes JOIN files ON files.id = file_id") }`)

var makesTables = regexp.MustCompile(`^\s*(?:CREATE|DROP) `)

// runGo does to a database what a program with this file does to it: every text
// that makes or drops something, and then the fields of its lists that are not there.
func runGo(t *testing.T, db *sql.DB, src string) {
	t.Helper()
	runGoOn(t, db, src, func(string) bool { return true })
}

var goVersion = regexp.MustCompile(`(?:schemaVersion |user_version |v !)= ([0-9]+)`)

// upgradeGo does to the database an old program made what the new one does to
// it: with the version it knows only what is not there is made. The shape is
// without the order of the fields, and without the indexes when one was dropped.
func upgradeGo(t *testing.T, before, after string, dropped bool) string {
	t.Helper()
	db := openSQLite(t)
	defer func() { _ = db.Close() }()
	runGo(t, db, before)
	known := goVersion.FindString(before) == goVersion.FindString(after)
	runGoOn(t, db, after, func(sql string) bool { return !known || strings.Contains(sql, "IF NOT EXISTS") })
	return sortedShape(t, db, dropped)
}

// sortedShape is the shape of a database without the order of the fields: a new
// table has those of a list last, whenever they came.
func sortedShape(t *testing.T, db *sql.DB, noIndexes bool) string {
	t.Helper()
	tables := sqliteTables(t, db)
	for i := range tables {
		slices.SortFunc(tables[i].Columns, func(a, b Column) int { return strings.Compare(a.Name, b.Name) })
		if noIndexes {
			tables[i].Indexes = nil
		}
	}
	return shapeOf(t, tables)
}

func runGoOn(t *testing.T, db *sql.DB, src string, runs func(sql string) bool) {
	t.Helper()
	f, err := parser.ParseFile(gotoken.NewFileSet(), "s.go", src, 0)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	text := func(e ast.Expr) string {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == gotoken.STRING {
			s, _ := strconv.Unquote(lit.Value)
			return s
		}
		return ""
	}
	var lists [][3]string
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CompositeLit); ok && len(c.Elts) == 3 && text(c.Elts[2]) != "" {
			lists = append(lists, [3]string{text(c.Elts[0]), text(c.Elts[1]), text(c.Elts[2])})
		}
		if lit, ok := n.(*ast.BasicLit); ok && makesTables.MatchString(text(lit)) && runs(text(lit)) {
			if _, err := db.Exec(text(lit)); err != nil {
				t.Fatalf("SQLite refuses %s: %v", text(lit), err)
			}
		}
		return true
	})
	for _, l := range lists {
		if len(rows(t, db, "SELECT 1 FROM pragma_table_xinfo(?) WHERE name = ?", l[0], l[1])) == 0 {
			if _, err := db.Exec("ALTER TABLE " + l[0] + " ADD COLUMN " + l[1] + " " + l[2]); err != nil {
				t.Fatalf("SQLite refuses %v: %v", l, err)
			}
		}
	}
}

// goEdits is edits of goStore, with what they change in it, what does the same
// in SQLite, and a row the new tables have to take.
var goEdits = map[string]struct {
	edits   []Edit
	changes []string // from, to, from, to
	does    []string
	notes   string
	insert  string
}{
	"add by the list": {
		[]Edit{{Kind: EditAddColumn, Table: "files", Column: "lang", Type: "text", Default: ptr(`'a "b"'`)}},
		[]string{"-1 -- в байтах\n", "-1, -- в байтах\n        lang text DEFAULT 'a \"b\"'\n", "\"INTEGER NOT NULL DEFAULT -1\"},\n", "\"INTEGER NOT NULL DEFAULT -1\"},\n\t\t{\"files\", \"lang\", ~text DEFAULT 'a \"b\"'~},\n"},
		[]string{`ALTER TABLE files ADD COLUMN lang text DEFAULT 'a "b"'`}, "", "INSERT INTO files (path) VALUES ('x')",
	},
	"add to one made again": {
		[]Edit{{Kind: EditAddColumn, Table: "nodes", Column: "line", Type: "integer", NotNull: true, Default: ptr("0")}},
		[]string{"|| name) VIRTUAL,\n", "|| name) VIRTUAL,\n        line    integer NOT NULL DEFAULT 0,\n", "schemaVersion = 5", "schemaVersion = 6"},
		[]string{"ALTER TABLE nodes ADD COLUMN line integer NOT NULL DEFAULT 0"}, NoteTableIsRebuilt, "INSERT INTO nodes (file_id, name) VALUES (1, 'x')",
	},
	"rename": {
		[]Edit{{Kind: EditRenameColumn, Table: "nodes", Column: "name", To: "title"}},
		[]string{"name    TEXT NOT NULL CHECK (name <> 'name' AND length(name)", "title    TEXT NOT NULL CHECK (title <> 'name' AND length(title)", "AS (name || name)", "AS (title || title)",
			"UNIQUE (file_id, name)", "UNIQUE (file_id, title)", "nodes(name COLLATE NOCASE DESC) WHERE name IS", "nodes(title COLLATE NOCASE DESC) WHERE title IS", "schemaVersion = 5", "schemaVersion = 6", "SELECT name", "SELECT title"},
		[]string{"ALTER TABLE nodes RENAME COLUMN name TO title"}, NoteTableIsRebuilt, "INSERT INTO nodes (file_id, title) VALUES (1, 'x')",
	},
	"rename one of the list": {
		[]Edit{{Kind: EditRenameColumn, Table: "files", Column: "size", To: "bytes"}},
		[]string{"size INTEGER", "bytes INTEGER", `"files", "size"`, `"files", "bytes"`, "schemaVersion = 5", "schemaVersion = 6", "name, size", "name, bytes"},
		[]string{"ALTER TABLE files RENAME COLUMN size TO bytes"}, NoteTableIsRebuilt, "INSERT INTO files (path, bytes) VALUES ('x', 1)",
	},
	"drop": {
		[]Edit{{Kind: EditDropIndex, Table: "nodes", Index: "idx_nodes_kind"}},
		[]string{"    CREATE INDEX idx_nodes_kind ON nodes(kind);\n", ""},
		[]string{"DROP INDEX idx_nodes_kind"}, NoteOldDatabasesKeepIndex, "INSERT INTO nodes (file_id, name) VALUES (1, 'x')",
	},
	"all of them": {
		[]Edit{
			{Kind: EditRenameColumn, Table: "nodes", Column: "name", To: "title"}, {Kind: EditAddColumn, Table: "nodes", Column: "name", Type: "text"},
			{Kind: EditDropIndex, Table: "nodes", Index: "idx_nodes_name"}, {Kind: EditAddColumn, Table: "nodes", Column: "line", Type: "integer"},
			{Kind: EditRenameColumn, Table: "nodes", Column: "line", To: "row"}, {Kind: EditAddColumn, Table: "files", Column: "lang", Type: "text"},
		},
		[]string{"name    TEXT NOT NULL CHECK (name <> 'name' AND length(name)", "title    TEXT NOT NULL CHECK (title <> 'name' AND length(title)", "AS (name || name) VIRTUAL,\n", "AS (title || title) VIRTUAL,\n        name    text,\n        row     integer,\n",
			"UNIQUE (file_id, name)", "UNIQUE (file_id, title)", "    CREATE INDEX idx_nodes_name ON nodes(name COLLATE NOCASE DESC) WHERE name IS NOT NULL;\n", "", "schemaVersion = 5", "schemaVersion = 6", "SELECT name", "SELECT title",
			"-1 -- в байтах\n", "-1, -- в байтах\n        lang text\n", "\"INTEGER NOT NULL DEFAULT -1\"},\n", "\"INTEGER NOT NULL DEFAULT -1\"},\n\t\t{\"files\", \"lang\", \"text\"},\n"},
		[]string{"ALTER TABLE nodes RENAME COLUMN name TO title", "ALTER TABLE nodes ADD COLUMN name text", "DROP INDEX idx_nodes_name", "ALTER TABLE nodes ADD COLUMN row integer", "ALTER TABLE files ADD COLUMN lang text"},
		NoteTableIsRebuilt + " " + NoteOldDatabasesKeepIndex, "INSERT INTO nodes (file_id, title) VALUES (1, 'x')",
	},
}

// replaced is a text with each of the pairs changed, which stands there once.
func replaced(t *testing.T, src string, pairs []string) string {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		from, to := strings.ReplaceAll(pairs[i], "~", "`"), strings.ReplaceAll(pairs[i+1], "~", "`")
		if strings.Count(src, from) != 1 {
			t.Fatalf("%q stands there %d times", from, strings.Count(src, from))
		}
		src = strings.Replace(src, from, to, 1)
	}
	return src
}

// What a program makes out of the new file, SQLite makes out of the old one and
// the edit.
func TestGoEdit_MatchesSQLite(t *testing.T) {
	for name, c := range goEdits {
		t.Run(name, func(t *testing.T) {
			f := files{"s/s.go": goStore}
			was := openSQLite(t)
			runGo(t, was, goStore)
			for _, s := range c.does {
				if _, err := was.Exec(s); err != nil {
					t.Fatal(err)
				}
			}
			want := shapeOf(t, sqliteTables(t, was))

			p := proposed(t, f, c.edits...)
			if pathsOf(p) != "s/s.go" || p.Files[0].New || p.Files[0].Before != goStore {
				t.Fatalf("files %s", pathsOf(p))
			}
			if after := replaced(t, goStore, c.changes); p.Files[0].After != after {
				t.Fatalf("the file is\n%s\nwant\n%s", p.Files[0].After, after)
			}
			if got := strings.Join(p.Notes, " "); got != c.notes {
				t.Errorf("notes %q, want %q", got, c.notes)
			}
			if len(p.ByHand) != 0 {
				t.Errorf("by hand %s", leftOf(f, p))
			}
			db := openSQLite(t)
			runGo(t, db, p.Files[0].After)
			if got := shapeOf(t, sqliteTables(t, db)); got != want {
				t.Errorf("SQLite has\n%s\nwant\n%s", got, want)
			}
			dropped := strings.Contains(c.notes, NoteOldDatabasesKeepIndex)
			if got, want := upgradeGo(t, goStore, p.Files[0].After, dropped), sortedShape(t, was, dropped); got != want {
				t.Errorf("a database that was there has\n%s\nwant\n%s", got, want)
			}
			if read := readOne(t, f.after(p)); shapeOf(t, read.Tables) != want {
				t.Errorf("it is read as\n%s\nwant\n%s", shapeOf(t, read.Tables), want)
			}
			if _, err := db.Exec("INSERT INTO files (id, path) VALUES (1, 'p')"); err != nil {
				t.Error(err)
			}
			if _, err := db.Exec(c.insert); err != nil {
				t.Errorf("%s: %v", c.insert, err)
			}
			if _, err := db.Exec("INSERT INTO nodes DEFAULT VALUES"); err == nil {
				t.Error("the rules of the table are gone")
			}
		})
	}
}

// Only the bytes that have to be others are, whatever the lines end with.
func TestGoEdit_CRLFAndCyrillic(t *testing.T) {
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for name, c := range goEdits {
		pairs := slices.Clone(c.changes)
		for i := range pairs {
			pairs[i] = crlf(pairs[i])
		}
		p := proposed(t, files{"s/s.go": crlf(goStore)}, c.edits...)
		if want := replaced(t, crlf(goStore), pairs); p.Files[0].After != want {
			t.Errorf("%s:\n%q\nwant\n%q", name, p.Files[0].After, want)
		}
	}
}

// goTable is a program that makes a table again by its version, and so may
// change it in any way.
func goTable(table string) string {
	return goFileOf("import _ \"modernc.org/sqlite\"\n\nfunc f() {\n\tvar v int\n\tdb.QueryRow(\"PRAGMA user_version\").Scan(&v)\n\tif v != 3 {\n\t\tdb.Exec(\"DROP TABLE IF EXISTS a\")\n\t\tdb.Exec(" + table + ")\n\t\tdb.Exec(\"PRAGMA user_version = 3\")\n\t}\n}")
}

// A field stands where the author would have put it.
func TestGoEdit_Layouts(t *testing.T) {
	for was, now := range map[string]string{
		"\"CREATE TABLE a (id INTEGER, b TEXT)\"":                                           "\"CREATE TABLE a (id INTEGER, b TEXT, n int)\"",
		"\"CREATE TABLE a (id INTEGER, b TEXT, PRIMARY KEY (id))\"":                         "\"CREATE TABLE a (id INTEGER, b TEXT, n int, PRIMARY KEY (id))\"",
		"~CREATE TABLE a (id INTEGER, b TEXT -- the last\n)~":                               "~CREATE TABLE a (id INTEGER, b TEXT, n int -- the last\n)~",
		"~CREATE TABLE a (\n\tid INTEGER,\n\tb  TEXT)~":                                     "~CREATE TABLE a (\n\tid INTEGER,\n\tb  TEXT, n int)~",
		"~CREATE TABLE a (\n\tid INTEGER,\n\tb  TEXT\n)~":                                   "~CREATE TABLE a (\n\tid INTEGER,\n\tb  TEXT,\n\tn  int\n)~",
		"~CREATE TABLE a (\n\tid INTEGER,\n\tb TEXT /* x */ -- y\n\n)~":                     "~CREATE TABLE a (\n\tid INTEGER,\n\tb TEXT, /* x */ -- y\n\tn int\n\n)~",
		"~CREATE TABLE a (\n\tid INTEGER\n\t, b TEXT\n\t, PRIMARY KEY (id))~":               "~CREATE TABLE a (\n\tid INTEGER\n\t, b TEXT\n\t, n int, PRIMARY KEY (id))~",
		"~CREATE TABLE a (\n\tid INTEGER, -- one\n\tb TEXT, -- two\n\tPRIMARY KEY (id)\n)~": "~CREATE TABLE a (\n\tid INTEGER, -- one\n\tb TEXT, -- two\n\tn int,\n\tPRIMARY KEY (id)\n)~",
		"~CREATE TABLE a (\n\tid INTEGER,\n\tb TEXT DEFAULT ','\n) STRICT~":                 "~CREATE TABLE a (\n\tid INTEGER,\n\tb TEXT DEFAULT ',',\n\tn int\n) STRICT~",
	} {
		p, err := propose(t, files{"s/s.go": goTable(was)}, Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"})
		if err != nil {
			t.Errorf("%s: %v", was, err)
			continue
		}
		if want := strings.ReplaceAll(strings.ReplaceAll(goTable(now), "!= 3", "!= 4"), "= 3", "= 4"); p.Files[0].After != want {
			t.Errorf("%s\ngives\n%s", now, p.Files[0].After)
		}
	}
	list := func(list string) string {
		return goFileOf("import _ \"modernc.org/sqlite\"\n\ntype column struct{ table, name, ddl string }\n\nfunc f() {\n\tdb.Exec(\"CREATE TABLE IF NOT EXISTS a (id INTEGER)\")\n\tfor _, c := range " + list + " {\n\t\tdb.Exec(\"ALTER TABLE \" + c.table + \" ADD COLUMN \" + c.name + \" \" + c.ddl)\n\t}\n}")
	}
	for was, now := range map[string]string{
		`[]column{{"a", "b", "TEXT"}}`:                         `[]column{{"a", "b", "TEXT"}, {"a", "n", "int"}}`,
		`[]column{column{"a", "b", "TEXT"}}`:                   `[]column{column{"a", "b", "TEXT"}, column{"a", "n", "int"}}`,
		`[]*column{&column{"a", "b", "TEXT"}}`:                 `[]*column{&column{"a", "b", "TEXT"}, &column{"a", "n", "int"}}`,
		"[]column{\n\t\t{\"a\", \"b\", \"TEXT\"}}":             "[]column{\n\t\t{\"a\", \"b\", \"TEXT\"}, {\"a\", \"n\", \"int\"}}",
		"[]column{\n\t\t{\"a\", ~b~, \"TEXT\"}, // b\n\t}":     "[]column{\n\t\t{\"a\", ~b~, \"TEXT\"}, // b\n\t\t{\"a\", \"n\", \"int\"},\n\t}",
		`[][]string{{"a", "b", "TEXT"}, {"z", "b", "TEXT"}, }`: `[][]string{{"a", "b", "TEXT"}, {"z", "b", "TEXT"}, {"a", "n", "int"}, }`,
	} {
		p, err := propose(t, files{"s/s.go": strings.ReplaceAll(list(was), "\"z\"", "\"A\"")}, Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"})
		if err != nil {
			t.Errorf("%s: %v", was, err)
			continue
		}
		want := strings.Replace(strings.ReplaceAll(list(now), "\"z\"", "\"A\""), "(id INTEGER)", "(id INTEGER, n int)", 1)
		if p.Files[0].After != want {
			t.Errorf("%s\ngives\n%s", now, p.Files[0].After)
		}
	}
}

// The text of CREATE TABLE changes no database that is there. Without a way for
// those there is no proposal.
func TestGoEdit_RefusesWithoutAWayForExistingDatabases(t *testing.T) {
	const table = "\"CREATE TABLE a (id INTEGER PRIMARY KEY, b TEXT, b2 TEXT CHECK (b <> ''))\""
	good := goTable(table)
	add, rename := Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"}, Edit{Kind: EditRenameColumn, Table: "a", Column: "b", To: "n"}
	if _, err := propose(t, files{"s/s.go": good}, add); err != nil {
		t.Fatal(err)
	}
	with := func(from, to string) string { return replaced(t, good, []string{from, to}) }
	for name, src := range map[string]string{
		"IF NOT EXISTS":                with("CREATE TABLE a", "CREATE TABLE IF NOT EXISTS a"),
		"two versions":                 with("user_version = 3", "user_version = 4"),
		"no DROP":                      with("\t\tdb.Exec(\"DROP TABLE IF EXISTS a\")\n", ""),
		"another is dropped":           with("EXISTS a\")", "EXISTS z\")"),
		"dropped on the way back":      with("\t\tdb.Exec(\"DROP TABLE IF EXISTS a\")\n", "") + "\nfunc Down() { db.Exec(\"DROP TABLE a\") }\n",
		"no version":                   goFileOf("func f() {\n\tdb.Exec(\"DROP TABLE IF EXISTS a\")\n\tdb.Exec(" + table + ")\n}"),
		"a version that is not known":  with("v != 3", "v != latest()"),
		"only an empty one is filled":  with("v != 3", "v == 0"),
		"only a newer one is refused":  with("v != 3", "v > 3"),
		"put together":                 with("(id INTEGER", "(\" + \"id INTEGER"),
		"with an escape":               with("(id INTEGER", "(\\nid INTEGER"),
		"made in two ways":             with("db.Exec(\"PRAGMA user_version = 3\")", "db.Exec(\"PRAGMA user_version = 3\")\n\t\tdb.Exec(\"CREATE TABLE IF NOT EXISTS a (id INTEGER PRIMARY KEY, b TEXT, b2 TEXT CHECK (b <> ''))\")"),
		"a version written as another": with("user_version = 3", "user_version = 003"),
	} {
		for _, edit := range []Edit{add, rename} {
			if _, err := propose(t, files{"s/s.go": src}, edit); codeOf(err) != RefuseNoUpgradePath {
				t.Errorf("%s, %s: %v", name, edit.Kind, err)
			}
		}
	}
	list := "\nfunc more() { for _, c := range [][]string{{\"a\", \"b\", \"TEXT\"}} { db.Exec(\"ALTER TABLE \" + c[0] + \" ADD COLUMN \" + c[1] + \" \" + c[2]) } }\n"
	once := with("CREATE TABLE a", "CREATE TABLE IF NOT EXISTS a")
	if _, err := propose(t, files{"s/s.go": once + list}, add); err != nil {
		t.Errorf("by the list: %v", err)
	}
	if _, err := propose(t, files{"s/s.go": once + list}, rename); codeOf(err) != RefuseNoUpgradePath {
		t.Errorf("a list gives no field another name: %v", err)
	}
	for name, more := range map[string]string{
		"a list of nothing":    "\nvar l = [][]string{{\"a\", \"b\", \"TEXT\"}}\n",
		"a list with a fourth": strings.Replace(list, "\"TEXT\"}", "\"TEXT\", \"\"}", 1),
		"a list of others":     strings.Replace(list, "{\"a\", ", "{\"z\", ", 1),
		"two lists":            list + strings.Replace(list, "more", "more2", 1),
	} {
		if _, err := propose(t, files{"s/s.go": once + more}, add); err == nil {
			t.Errorf("%s: a proposal", name)
		}
	}
}

// The number may be written in several places, and in another file.
func TestGoEdit_Version(t *testing.T) {
	src := strings.ReplaceAll(goTable("\"CREATE TABLE a (id INTEGER)\""), "user_version = 3\"", "user_version = \" + strconv.Itoa(version)")
	src = strings.Replace(src, "v != 3", "v < version", 1)
	f := files{"s/s.go": src, "s/v.go": "package store\n\n// number 3\nconst (\n\tother   = 3\n\tversion = 3 // now 3\n)\n"}
	p := proposed(t, f, Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"})
	c, n := changeOf(p, "s/v.go")
	if want := strings.Replace(f["s/v.go"], "version = 3", "version = 4", 1); n != 1 || c.After != want || len(p.Files) != 2 {
		t.Errorf("files %s, %q, want %q", pathsOf(p), c.After, want)
	}
	for _, v := range []string{"0x3", "1 + 2", "other"} {
		f["s/v.go"] = "package store\n\nconst (\n\tother   = 3\n\tversion = " + v + "\n)\n"
		if _, err := propose(t, f, Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"}); codeOf(err) != RefuseNoUpgradePath {
			t.Errorf("%s: %v", v, err)
		}
	}
}

// What a test has of the database is no part of the program.
func TestGoEdit_TestsAreLeft(t *testing.T) {
	for _, pkg := range []string{"store", "store_test"} {
		for _, n := range []string{"2", "3"} {
			f := files{"s/s.go": goTable("\"CREATE TABLE a (id INTEGER)\""), "s/s_test.go": "package " + pkg + "\n\nfunc g() {\n\tdb.Exec(\"DROP TABLE a\")\n\tdb.Exec(\"PRAGMA user_version = " + n + "\")\n}\n"}
			if p := proposed(t, f, Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"}); pathsOf(p) != "s/s.go" {
				t.Errorf("%s, %s: files %s", pkg, n, pathsOf(p))
			}
		}
	}
}

// The program puts the names of its list together with the rest, without quotes;
// and a text in double quotes has no room for a name in them.
func TestGoEdit_NameThatNeedsQuotes(t *testing.T) {
	for _, src := range goLayouts {
		for _, edit := range []Edit{{Kind: EditAddColumn, Table: "a", Column: "order", Type: "int"}, {Kind: EditRenameColumn, Table: "a", Column: "b", To: "order"}} {
			if _, err := propose(t, files{"s/s.go": src}, edit); codeOf(err) != RefuseBadName {
				t.Errorf("%s: %v\n%s", edit.Kind, err, src)
			}
		}
	}
}

// The name of a field may be another thing in the same text.
func TestGoEdit_RenamesOnlyTheField(t *testing.T) {
	rename := Edit{Kind: EditRenameColumn, Table: "a", Column: "date", To: "day"}
	const refs = "db.Exec(~DROP TABLE IF EXISTS q~)\n\t\tdb.Exec(~CREATE TABLE q (date text PRIMARY KEY)~)\n\t\tdb.Exec(~"
	for was, now := range map[string]string{
		"CREATE TABLE a (date date, x date)":                                                                            "CREATE TABLE a (day date, x date)",
		"CREATE TABLE a (x text, date text REFERENCES q(date))":                                                         "CREATE TABLE a (x text, day text REFERENCES q(date))",
		"CREATE TABLE a (date text CONSTRAINT date CHECK (date(date) = date))":                                          "CREATE TABLE a (day text CONSTRAINT date CHECK (date(day) = day))",
		"CREATE TABLE a (date text, x text, FOREIGN KEY (date) REFERENCES q (date))":                                    "CREATE TABLE a (day text, x text, FOREIGN KEY (day) REFERENCES q (date))",
		"CREATE TABLE a (\"date\" text, x text DEFAULT 'date', CHECK ([date] > 'date'))":                                "CREATE TABLE a (\"day\" text, x text DEFAULT 'date', CHECK ([day] > 'date'))",
		"CREATE TABLE a (date text, x text CHECK (CAST(date AS date) > 1))":                                             "CREATE TABLE a (day text, x text CHECK (CAST(day AS date) > 1))",
		"CREATE TABLE a (date text, PRIMARY KEY (date)); CREATE INDEX date_i ON a (date, lower(date)) WHERE a.date > 1": "CREATE TABLE a (day text, PRIMARY KEY (day)); CREATE INDEX date_i ON a (day, lower(day)) WHERE a.day > 1",
	} {
		src := strings.Replace(goTable("~"+was+"~"), "db.Exec(`CREATE", strings.ReplaceAll(refs, "~", "`")+"CREATE", 1)
		p, err := propose(t, files{"s/s.go": src}, rename)
		if err != nil {
			t.Errorf("%s: %v", was, err)
			continue
		}
		if !strings.Contains(p.Files[0].After, "`"+now+"`") || strings.Contains(p.Files[0].After, "= 3") {
			t.Errorf("%s\ngives\n%s", now, p.Files[0].After)
		}
		openSQLite(t, "CREATE TABLE q (date text PRIMARY KEY)", now)
	}
	// What puts rows into the new table would stop it from being made.
	for _, more := range []string{"INSERT INTO a (date) VALUES ('x')", "INSERT INTO a (date) SELECT date FROM q", "ALTER TABLE a ADD COLUMN x text CHECK (date > 1)"} {
		src := goTable("~CREATE TABLE a (id integer, date text); DROP TABLE IF EXISTS q; CREATE TABLE q (date text); " + more + "~")
		if _, err := propose(t, files{"s/s.go": src}, rename); codeOf(err) != RefuseInUse {
			t.Errorf("%s: %v", more, err)
		}
	}
	// Views and triggers are told.
	for _, more := range []string{"DROP VIEW IF EXISTS v; CREATE VIEW v AS SELECT date FROM a", "CREATE TRIGGER t AFTER INSERT ON a BEGIN DELETE FROM a WHERE date = ''; END"} {
		f := files{"s/s.go": goTable("~CREATE TABLE a (id integer, date text); " + more + "~")}
		if p := proposed(t, f, rename); !strings.Contains(p.Files[0].After, more) || len(p.ByHand) == 0 {
			t.Errorf("%s: by hand %s\n%s", more, leftOf(f, p), p.Files[0].After)
		}
	}
}

func TestGoEdit_DropsAnIndex(t *testing.T) {
	drop := Edit{Kind: EditDropIndex, Table: "a", Index: "i"}
	store := func(more string) string {
		return goFileOf("import _ \"modernc.org/sqlite\"\n\nfunc f() {\n\tdb.Exec(~CREATE TABLE IF NOT EXISTS a (id INTEGER, b TEXT);~)\n" + more + "}")
	}
	for was, now := range map[string]string{
		"\tdb.Exec(\"CREATE INDEX IF NOT EXISTS i ON a (b)\")\n":                                                     "\tdb.Exec(\"\")\n",
		"\tdb.Exec(\"CREATE INDEX i ON a (b); SELECT 1\")\n":                                                         "\tdb.Exec(\"SELECT 1\")\n",
		"\tdb.Exec(\"SELECT 1; CREATE INDEX i ON a (b)\")\n":                                                         "\tdb.Exec(\"SELECT 1;\")\n",
		"\tdb.Exec(~\n\t\tSELECT 1;\n\t\tCREATE INDEX i ON a (b); -- for b\n\t\tSELECT 2;~)\n":                       "\tdb.Exec(~\n\t\tSELECT 1;\n\t\t-- for b\n\t\tSELECT 2;~)\n",
		"\tdb.Exec(~\n\t\tSELECT 1;\n\t\tCREATE INDEX i\n\t\t\tON a (b)~)\n":                                         "\tdb.Exec(~\n\t\tSELECT 1;~)\n",
		"\tdb.Exec(~CREATE INDEX i ON a (b)~)\n\tdb.Exec(~DROP INDEX IF EXISTS i;\n\tCREATE INDEX i ON a (b);\n~)\n": "\tdb.Exec(~~)\n\tdb.Exec(~DROP INDEX IF EXISTS i;\n~)\n",
	} {
		f := files{"s/s.go": store(was)}
		p, err := propose(t, f, drop)
		if err != nil {
			t.Errorf("%s: %v", was, err)
			continue
		}
		if p.Files[0].After != store(now) || strings.Join(p.Notes, " ") != NoteOldDatabasesKeepIndex {
			t.Errorf("notes %s,\n%s\nwant\n%s", p.Notes, p.Files[0].After, store(now))
		}
		runGo(t, openSQLite(t, ""), p.Files[0].After) // a text of nothing is one SQLite takes
	}
	f := files{"s/s.go": store("\tdb.Exec(\"CREATE INDEX i ON a (b);\")\n\tdb.Query(\"SELECT b FROM a INDEXED BY i\")\n"), "s/s_test.go": "package store\n\nvar want = \"i\"\n"}
	if got := leftOf(f, proposed(t, f, drop)); got != "s/s.go:i mention; s/s_test.go:i mention" {
		t.Errorf("by hand %s", got)
	}
	for name, more := range map[string]string{
		"put together": "\tdb.Exec(\"CREATE INDEX i \" + \"ON a (b)\")\n", "an escape": "\tdb.Exec(\"CREATE INDEX i\\nON a (b)\")\n",
	} {
		if _, err := propose(t, files{"s/s.go": store(more)}, drop); codeOf(err) != RefuseNoUpgradePath {
			t.Errorf("%s: %v", name, err)
		}
	}
	// It is not known that another server takes a text of nothing.
	pg := strings.Replace(store("\tdb.Exec(\"CREATE INDEX i ON a (b)\")\n"), "modernc.org/sqlite", "github.com/lib/pq", 1)
	if _, err := propose(t, files{"s/s.go": pg}, drop); codeOf(err) != RefuseNoUpgradePath {
		t.Errorf("a whole text of PostgreSQL: %v", err)
	}
	pg = strings.Replace(pg, "ON a (b)", "ON a (b); SELECT 1", 1)
	if _, err := propose(t, files{"s/s.go": pg}, drop); err != nil {
		t.Errorf("one of two of PostgreSQL: %v", err)
	}
}

func TestGoEdit_EscapedStringIsByHand(t *testing.T) {
	more := "\nfunc q() {\n\tdb.Query(\"SELECT name\\nFROM nodes\")\n\tdb.Query(\"SELECT \\\"name\\\" FROM nodes\")\n\tdb.Query(\"SELECT name FROM nodes WHERE \" + x)\n}\n"
	f := files{"s/s.go": goStore + more, "s/s_test.go": "package store\n\nvar q = \"SELECT name FROM nodes\"\n"}
	p := proposed(t, f, goEdits["rename"].edits...)
	if len(p.Files) != 1 || !strings.HasSuffix(p.Files[0].After, more) {
		t.Errorf("files %s\n%s", pathsOf(p), p.Files[0].After)
	}
	if got := leftOf(f, p); !strings.Contains(got, `s/s.go:name query; s/s.go:\"name\" query`) || !strings.Contains(got, "built_query") || !strings.HasSuffix(got, "s/s_test.go:name query") {
		t.Errorf("by hand %s", got)
	}
}

// A new field stands after those of CREATE TABLE, and so before one that only a
// list has.
func TestGoEdit_ResultStillParses(t *testing.T) {
	src := replaced(t, goStore, []string{"        size INTEGER NOT NULL DEFAULT -1 -- в байтах\n", "", "NOT NULL UNIQUE,", "NOT NULL UNIQUE"})
	for _, c := range []struct {
		src   string
		edits []Edit
	}{{src, goEdits["add by the list"].edits}, {goStore, goEdits["all of them"].edits}, {src, goEdits["rename one of the list"].edits}} {
		f := files{"s/s.go": c.src}
		p, err := propose(t, f, c.edits...)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		for _, x := range p.Files {
			if _, err := parser.ParseFile(gotoken.NewFileSet(), x.Path, x.After, parser.AllErrors); err != nil {
				t.Errorf("%v\n%s", err, x.After)
			}
		}
		runGo(t, openSQLite(t), p.Files[0].After)
		// And it can be edited once more.
		if _, err := propose(t, f.after(p), Edit{Kind: EditAddColumn, Table: "nodes", Column: "again", Type: "text"}); err != nil {
			t.Error(err)
		}
	}
}
