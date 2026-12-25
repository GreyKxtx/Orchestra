package dbschema

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const renameSchema = "PRAGMA foreign_keys = ON;\nCREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT UNIQUE, age INTEGER);\n" +
	"CREATE TABLE teams (id INTEGER PRIMARY KEY, name TEXT, owner INTEGER REFERENCES users(id));"

// leftOf is the places a proposal leaves to a person, "file:what stands there reason".
func leftOf(f files, p *Proposal) string {
	var out []string
	for _, h := range p.ByHand {
		out = append(out, fmt.Sprintf("%s:%s %s", h.At.File, f[h.At.File][h.At.Start:h.At.End], h.Reason))
	}
	return strings.Join(out, "; ")
}

func changeOf(p *Proposal, file string) (c FileChange, n int) {
	for _, x := range p.Files {
		if x.Path == file {
			c = x
			n++
		}
	}
	return c, n
}

// only is the files of a folder.
func (f files) only(folder string) files {
	out := files{}
	for name, src := range f {
		if strings.HasPrefix(name, folder) {
			out[name] = src
		}
	}
	return out
}

var renameName = Edit{Kind: EditRenameColumn, Table: "users", Column: "name", To: "title"}

// Whole queries take the new name, and SQLite takes them.
func TestRename_QueriesFollow(t *testing.T) {
	queries := []struct{ was, now string }{
		{"SELECT name, age FROM users WHERE name = ?", "SELECT title, age FROM users WHERE title = ?"},
		{"SELECT u.name, t.name FROM users u JOIN teams t ON t.owner = u.id ORDER BY u.name", "SELECT u.title, t.name FROM users u JOIN teams t ON t.owner = u.id ORDER BY u.title"},
		{"INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT(name) DO UPDATE SET name = excluded.name, age = users.age",
			"INSERT INTO users (id, title) VALUES (?, ?) ON CONFLICT(title) DO UPDATE SET title = excluded.title, age = users.age"},
		{"UPDATE users SET \x22name\x22 = upper([name]) WHERE NAME IS NOT NULL", "UPDATE users SET \x22title\x22 = upper([title]) WHERE title IS NOT NULL"},
		{"SELECT name FROM teams", "SELECT name FROM teams"},
		{"SELECT name AS name FROM users -- name of a user", "SELECT title AS name FROM users -- name of a user"},
		{"SELECT 'name', count(name) FROM users WHERE id IN (SELECT owner FROM teams WHERE name = :name)", "SELECT 'name', count(title) FROM users WHERE id IN (SELECT owner FROM teams WHERE name = :name)"},
		{"DELETE FROM users WHERE name LIKE 'имя%'\r\n AND age > 1", "DELETE FROM users WHERE title LIKE 'имя%'\r\n AND age > 1"},
	}
	var was, now, sqlWas, sqlNow strings.Builder
	was.WriteString("package s\r\n\r\n// имя: name\r\nfunc f() {\r\n")
	now.WriteString(was.String())
	for _, q := range queries {
		fmt.Fprintf(&was, "\tdb.Exec(`%s`, name) // name\r\n", q.was)
		fmt.Fprintf(&now, "\tdb.Exec(`%s`, name) // name\r\n", q.now)
		fmt.Fprintf(&sqlWas, "-- name: Get :one\r\n%s;\r\n", strings.ReplaceAll(q.was, " -- name of a user", ""))
		fmt.Fprintf(&sqlNow, "-- name: Get :one\r\n%s;\r\n", strings.ReplaceAll(q.now, " -- name of a user", ""))
	}
	inPieces := "package s\n\nfunc g() { db.Query(\"SELECT \" + \"name \" + \"FROM users\") }\n"
	f := files{"m/1_x.sql": renameSchema, "s/s.go": was.String() + "}\r\n", "q/users.sql": sqlWas.String(), "s/t.go": inPieces}
	p := proposed(t, f, renameName)
	for file, want := range map[string]string{"s/s.go": now.String() + "}\r\n", "q/users.sql": sqlNow.String(), "s/t.go": strings.Replace(inPieces, "name", "title", 1)} {
		c, n := changeOf(p, file)
		if n != 1 || c.New || c.Before != f[file] || c.After != want {
			t.Errorf("%s, %d changes:\n%q, want\n%q", file, n, c.After, want)
		}
	}
	if len(p.Files) != 4 || len(p.ByHand) != 0 {
		t.Errorf("files %s, by hand %s", pathsOf(p), leftOf(f, p))
	}
	db, _ := migrate(t, f.after(p).only("m/"))
	for _, q := range queries {
		s, err := db.Prepare(q.now)
		if err != nil {
			t.Errorf("SQLite refuses %q: %v", q.now, err)
			continue
		}
		_ = s.Close()
	}
}

// What is not certain to the last byte is told and stays.
func TestRename_BuiltQueriesAreListedAndUntouched(t *testing.T) {
	for name, c := range map[string]struct{ code, want string }{
		"built":                       {`func f() { db.Query("SELECT name FROM users WHERE " + where) }`, "built_query"},
		"put together over time":      {`func f() { q := "SELECT name FROM users"; if x { q += " LIMIT 1" }; db.Query(q) }`, "built_query"},
		"a constant":                  {"const cols = \"id, name\"\nfunc f() { db.Query(\"SELECT \" + cols + \" FROM users\") }", "query"},
		"an escape":                   {`func f() { db.Query("SELECT name\nFROM users") }`, "query"},
		"escaped quotes":              {`func f() { db.Query("SELECT \"name\" FROM users") }`, "query"},
		"all the fields":              {`func f() { db.Query("SELECT * FROM users WHERE name = ?") }`, "query"},
		"of either":                   {`func f() { db.Query("SELECT name FROM users, teams") }`, "ambiguous"},
		"of both":                     {`func f() { db.Query("SELECT age FROM users JOIN teams USING (name)") }`, "query"},
		"joined by all":               {`func f() { db.Query("SELECT users.name FROM users NATURAL JOIN teams") }`, "query"},
		"through a result":            {`func f() { db.Query("SELECT x.name FROM (SELECT name FROM users) x") }`, "query"},
		"through a named result":      {`func f() { db.Query("WITH x AS (SELECT name FROM users) SELECT name FROM x") }`, "query"},
		"the name is a result":        {`func f() { db.Query("SELECT lower(name) AS title FROM users ORDER BY title") }`, "query"},
		"it would be of either":       {`func f() { db.Query("SELECT name, owner FROM users JOIN teams2 ON owner = users.id") }`, "query"},
		"another one would be both's": {`func f() { db.Query("SELECT age, title FROM users JOIN teams2 ON owner = users.id") }`, "query"},
		"it changes tables too":       {"func f() { db.Exec(\"DROP TABLE IF EXISTS old; UPDATE users SET name = ''\") }", "query"},
	} {
		f := files{"m/1_x.sql": renameSchema + "\nCREATE TABLE teams2 (owner INTEGER, title TEXT);", "s/s.go": "package s\n\n" + c.code + "\n"}
		dbs := readAll(t, f.input())
		n := slices.IndexFunc(dbs, func(db Database) bool { return db.From == "migrations" })
		p, err := NewReader().Propose(context.Background(), f.input(), dbs[n].ID, dbs[n].Version, []Edit{renameName}, editTime)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, n := changeOf(p, "s/s.go"); n != 0 || !strings.Contains(leftOf(f, p), " "+c.want) {
			t.Errorf("%s: files %s, by hand %q", name, pathsOf(p), leftOf(f, p))
		}
	}
}

// A test may hold a schema of its own, and what a program has written is written
// again by it. The queries of a file beside the migrations may have been run.
func TestRename_OtherFilesAreListedAndUntouched(t *testing.T) {
	q := "package x\n\nconst q = \"SELECT name FROM users\"\n"
	f := files{
		"m/1_x.sql": renameSchema, "m/seed.sql": "INSERT INTO users (name) VALUES ('x');",
		"s/s_test.go": "package s\n\nconst q = \"SELECT name FROM users\"\n\nfunc TestX() { db.Exec(`CREATE TABLE users (id INTEGER, name TEXT)`); db.Query(\"SELECT name FROM teams\") }\n",
		"q/q.sql.go":  "// Code generated by sqlc. DO NOT EDIT.\n\npackage q\n\nconst get = `SELECT age FROM users WHERE name = ?`\n",
		"vendor/x.go": q, "vendor/x_test.go": q,
	}
	p := proposed(t, f, renameName)
	want := "m/seed.sql:name query; q/q.sql.go:name query; s/s_test.go:name query; s/s_test.go:name mention"
	if got := leftOf(f, p); got != want || len(p.Files) != 1 {
		t.Errorf("files %s, by hand %q, want %q", pathsOf(p), got, want)
	}
}

func TestRename_OneFileManyPlaces(t *testing.T) {
	f := files{"m/1_x.sql": renameSchema, "s/s.go": goFileOf("func f() {\n\tdb.Query(\"SELECT name FROM users\")\n\tdb.Query(~SELECT id FROM users WHERE name = ?~)\n}\nconst q = \"UPDATE users SET name = ?\"")}
	p := proposed(t, f, renameName)
	c, n := changeOf(p, "s/s.go")
	if n != 1 || c.After != strings.ReplaceAll(f["s/s.go"], "name", "title") {
		t.Errorf("%d changes, the last %q", n, c.After)
	}
	// Whatever is between them, a field ends up with one name.
	p = proposed(t, f, renameName, Edit{Kind: EditRenameColumn, Table: "users", Column: "age", To: "name"},
		Edit{Kind: EditRenameColumn, Table: "users", Column: "title", To: "label"})
	if c, _ := changeOf(p, "s/s.go"); c.After != strings.ReplaceAll(f["s/s.go"], "name", "label") {
		t.Errorf("%q", c.After)
	}
	back := Edit{Kind: EditRenameColumn, Table: "users", Column: "title", To: "name"}
	if p = proposed(t, f, renameName, back); len(p.Files) != 1 || len(p.ByHand) != 0 {
		t.Errorf("there and back: %s, %s", pathsOf(p), leftOf(f, p))
	}
}

// The quotes of a name stay as they were; where a new one needs them and they
// cannot stand, it is for a person.
func TestRename_Quotes(t *testing.T) {
	f := files{"m/1_x.sql": "CREATE EXTENSION x;\nCREATE TABLE u (id bigint PRIMARY KEY, \"theName\" text, age int);",
		"s/s.go": goFileOf("func f() {\n\tdb.Query(~SELECT age, u.AGE FROM u WHERE \"theName\" = $1~)\n\tdb.Query(\"SELECT age FROM u\")\n}")}
	p := proposed(t, f, Edit{Kind: EditRenameColumn, Table: "u", Column: "age", To: "theAge"}, Edit{Kind: EditRenameColumn, Table: "u", Column: `"theName"`, To: "label"})
	c, _ := changeOf(p, "s/s.go")
	if want := strings.Replace(f["s/s.go"], `age, u.AGE FROM u WHERE "theName"`, `"theAge", u."theAge" FROM u WHERE "label"`, 1); c.After != want {
		t.Errorf("%q, want %q", c.After, want)
	}
	if got := leftOf(f, p); got != "s/s.go:age query" {
		t.Errorf("by hand %s", got)
	}
}

// A file that is another one by now is not written over.
func TestRename_FileChangedMeanwhile(t *testing.T) {
	f := files{"m/1_x.sql": renameSchema, "s/s.go": goFileOf("const q = \"SELECT name FROM users\"")}
	db := readOne(t, f)
	in, times := f.input(), 0
	in.Read = func(file string) ([]byte, error) {
		if file == "s/s.go" {
			if times++; times > 1 {
				return []byte(f[file] + "// more\n"), nil
			}
		}
		return []byte(f[file]), nil
	}
	if _, err := NewReader().Propose(context.Background(), in, db.ID, db.Version, []Edit{renameName}, editTime); codeOf(err) != RefuseStale {
		t.Errorf("%v", err)
	}
}
