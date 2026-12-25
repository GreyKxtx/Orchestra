package dbschema

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// goSource is a Go file with these declarations; a "~" in them is a backquote.
func goSource(body string) string {
	return "package p\n\nimport (\n\t\"fmt\"\n\t\"github.com/georgysavva/scany/v2/pgxscan\"\n\t\"log\"\n\t\"strings\"\n)\n\n" + strings.ReplaceAll(body, "~", "`") + "\n"
}

func readGoText(t *testing.T, src string, consts map[string]string) goFile {
	t.Helper()
	f, err := readGo("a.go", []byte(src), consts)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	return f
}

func onlyText(t *testing.T, src string, consts map[string]string) goText {
	t.Helper()
	f := readGoText(t, src, consts)
	if len(f.Texts) != 1 {
		t.Fatalf("%d texts, want 1: %q\n%s", len(f.Texts), sqlOf(f), src)
	}
	return f.Texts[0]
}

func sqlOf(f goFile) []string {
	var out []string
	for _, t := range f.Texts {
		out = append(out, strings.ReplaceAll(t.SQL, hole, "…"))
	}
	return out
}

func TestGoText_OffsetsPointIntoTheFile(t *testing.T) {
	const other = "SELECT id FROM "
	for _, c := range []struct {
		name, src string
		sql       string
		escaped   []string // pieces of SQL that the file writes in another way
		constant  string   // the piece that comes from a constant, "" for none
	}{
		{name: "raw with CRLF", sql: "SELECT id,\n  почта\nFROM users",
			src: "var q = `SELECT id,\r\n  почта\r\nFROM users`"},
		{name: "raw with LF", sql: "SELECT id,\n  name\nFROM users",
			src: "var q = `SELECT id,\n  name\nFROM users`"},
		{name: "escapes", sql: "SELECT \"id\",\tЖ, \U0001F600x FROM users",
			src: `var q = "SELECT \"id\",\t\u0416, \U0001F600x FROM users"`, escaped: []string{`"`, "\t", "Ж", "\U0001F600"}},
		{name: "bytes", sql: "SELECT 'Ж', id FROM users",
			src: `var q = "SELECT '\xd0\226', id FROM users"`, escaped: []string{"Ж"}},
		{name: "Cyrillic before it", sql: "SELECT id FROM users",
			src: "// Комментарий\nvar имя = \"Привет\"\nvar q = \"SELECT id FROM users\""},
		{name: "joined", sql: "SELECT id, name FROM users",
			src: "var q = \"SELECT id, \" +\r\n\t`name FROM ` + (\"users\")"},
		{name: "a constant of another file", sql: "SELECT id FROM users WHERE id = ?", constant: other,
			src: "var q = selectID + \"users WHERE id = ?\""},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := strings.ReplaceAll(goSource("X"), "X", c.src)
			got := onlyText(t, src, map[string]string{"selectID": other})
			if got.SQL != c.sql || !got.Whole {
				t.Fatalf("SQL %q, whole %v; want %q", got.SQL, got.Whole, c.sql)
			}
			if len(got.at) != len(got.SQL)+1 {
				t.Fatalf("%d offsets for %d bytes", len(got.at), len(got.SQL))
			}
			escaped := make([]bool, len(got.SQL))
			for _, e := range c.escaped {
				for from := 0; ; {
					i := strings.Index(got.SQL[from:], e)
					if i < 0 {
						break
					}
					for j := range e {
						escaped[from+i+j] = true
					}
					for j := range len(e) {
						escaped[from+i+j] = true
					}
					from += i + len(e)
				}
			}
			for i := range len(got.SQL) {
				b := src[got.at[i]]
				switch {
				case i < len(c.constant):
					if !strings.HasPrefix(src[got.at[i]:], "selectID") {
						t.Fatalf("byte %d of a constant points at %q", i, src[got.at[i]:][:8])
					}
				case escaped[i]:
					if b != '\\' {
						t.Errorf("byte %d (%q) of an escape points at %q", i, got.SQL[i], b)
					}
				case b != got.SQL[i]:
					t.Fatalf("byte %d is %q, in the file it is %q", i, got.SQL[i], b)
				}
			}
			if end := src[got.at[len(got.SQL)]]; end != '`' && end != '"' {
				t.Errorf("one past the last points at %q, not at the closing quote", end)
			}
			// A place is the piece itself, and its line is counted in the file.
			for _, piece := range []string{"id", "users", "FROM"} {
				i := strings.LastIndex(got.SQL, piece)
				if i < len(c.constant) {
					continue
				}
				p := got.place("a.go", i, i+len(piece))
				if p.File != "a.go" || src[p.Start:p.End] != piece || p.Line != 1+strings.Count(src[:p.Start], "\n") {
					t.Errorf("%s is at %+v: %q", piece, p, src[p.Start:p.End])
				}
				if !got.editable(i, i+len(piece)) {
					t.Errorf("%s cannot be edited", piece)
				}
			}
		})
	}
}

// A line directive and a mark at the head of the file move no place.
func TestGoText_LinesAreThoseOfTheFile(t *testing.T) {
	src := "\ufeffpackage p\n\n//line other.y:100\nvar q = `\nSELECT id\nFROM users`\n"
	got := onlyText(t, src, nil)
	i := strings.Index(got.SQL, "users")
	if p := got.place("a.go", i, i+5); p.Line != 6 || src[p.Start:p.End] != "users" || got.Line != 4 {
		t.Errorf("users at %+v, the text on line %d", p, got.Line)
	}
}

func TestGoText_EscapesAreNotEditable(t *testing.T) {
	src := goSource(`var q = "SELECT \"id\", name\n, a\u0062c FROM users WHERE x = '" + suffix + "' AND y = 1"`)
	got := onlyText(t, src, map[string]string{"suffix": "abc"})
	for piece, want := range map[string]bool{
		"name": true, "users": true, `"id"`: false, "id": true, "name\n": false, "abc": false, "ab": false, "FROM users": true,
		"'abc'": false, "y = 1": true, "SELECT": true,
	} {
		i := strings.Index(got.SQL, piece)
		if i < 0 {
			t.Fatalf("no %q in %q", piece, got.SQL)
		}
		if e := got.editable(i, i+len(piece)); e != want {
			t.Errorf("editable(%q) = %v, want %v", piece, e, want)
		}
	}
	// Between two literals there is no one piece to write over.
	joined := onlyText(t, goSource(`var q = "SELECT id FROM us" + "ers"`), nil)
	i := strings.Index(joined.SQL, "users")
	if joined.editable(i, i+5) || !joined.editable(i, i+2) {
		t.Error("a name in two literals is said to be editable, or its half is not")
	}
	// Nor over the end of a line that is two bytes in the file.
	crlf := onlyText(t, "package p\nvar q = `SELECT id,\r\nname FROM users`", nil)
	i = strings.Index(crlf.SQL, ",\nname")
	if crlf.editable(i, i+6) || !crlf.editable(i+2, i+6) {
		t.Error("a piece over CRLF is said to be editable, or the one after it is not")
	}
	// Something can be put in at a point, and not into what is not there.
	if !crlf.editable(i, i) || crlf.editable(-1, 2) || crlf.editable(3, 2) || crlf.editable(0, len(crlf.SQL)+5) {
		t.Error("editable of a point or of what is outside")
	}
	if p := crlf.place("a.go", len(crlf.SQL), len(crlf.SQL)); p.Start != p.End || p.Start != crlf.at[len(crlf.SQL)] {
		t.Errorf("the end of the text is at %+v", p)
	}
}

func TestGoText_ConcatenationAndSprintf(t *testing.T) {
	consts := map[string]string{"table": "users", "where": " WHERE id = ?", "selectAll": "SELECT * FROM users"}
	for _, c := range []struct {
		name, body, sql string
		whole           bool
	}{
		{"literals", `var q = "SELECT id " + "FROM users"`, "SELECT id FROM users", true},
		{"constants", `var q = "SELECT id FROM " + table + where`, "SELECT id FROM users WHERE id = ?", true},
		{"a constant first", `var q = selectAll + where`, "SELECT * FROM users WHERE id = ?", true},
		{"a variable", `func f(x string) { db.Exec("SELECT id FROM " + x + " WHERE id = ?") }`, "SELECT id FROM … WHERE id = ?", false},
		{"a part of a name", `func f(x string) { db.Exec("SELECT id FROM user_" + x) }`, "SELECT id FROM user_…", false},
		{"Sprintf", `func f(x string) { db.Exec(fmt.Sprintf("SELECT id FROM %s WHERE a LIKE 'x%%' LIMIT %[2]d", x, 5)) }`,
			"SELECT id FROM … WHERE a LIKE 'x%' LIMIT …", false},
		{"Sprintf with nothing put in", `func f() { db.Exec(fmt.Sprintf("SELECT id FROM users")) }`, "SELECT id FROM users", true},
		{"Sprintf in a chain", `func f(n int) { db.Exec("SELECT id FROM users " + fmt.Sprintf("LIMIT %d", n)) }`, "SELECT id FROM users LIMIT …", false},
		{"a Builder", `func f() { var b strings.Builder; b.WriteString("SELECT id FROM users") }`, "SELECT id FROM users", false},
		{"put to later", `func f(x bool) { q := "SELECT id FROM users"; if x { q += " JOIN a ON a.id = users.id" }; db.Exec(q) }`, "SELECT id FROM users", false},
		{"put to in another call", `func f(x string) { q := "SELECT id FROM users"; db.Exec(q + x) }`, "SELECT id FROM users", false},
		{"pieces for Join", `func f() { p := []string{"SELECT id FROM users"}; db.Exec(strings.Join(p, " ")) }`, "SELECT id FROM users", false},
		{"only shown", `func f() { q := "SELECT id FROM users"; db.Exec(q); note("query: " + q); note(fmt.Sprintf("ran %s", q)) }`, "SELECT id FROM users", true},
		{"a word of it replaced", `func f(x string) { q := "SELECT id FROM users ORDER BY order_col"; db.Exec(strings.ReplaceAll(q, "order_col", x)) }`, "SELECT id FROM users ORDER BY order_col", false},
		{"put into brackets", `func f() { q := "SELECT 1 FROM posts WHERE user_id = u.email"; w := "EXISTS (" + q + ")"; db.Exec(w) }`, "SELECT 1 FROM posts WHERE user_id = u.email", false},
		{"put into brackets by Sprintf", `func f() { q := "SELECT 1 FROM posts WHERE user_id = u.email"; db.Exec(fmt.Sprintf("EXISTS (%s)", q)) }`, "SELECT 1 FROM posts WHERE user_id = u.email", false},
		{"compared with", `func f() { q := "SELECT 1 FROM posts WHERE user_id = u.email"; db.Exec("u.id = " + q) }`, "SELECT 1 FROM posts WHERE user_id = u.email", false},
		{"run where its error is told", `func f() { log.Fatal(db.Exec("ALTER TABLE users ADD COLUMN x int")) }`, "ALTER TABLE users ADD COLUMN x int", true},
		{"a format kept apart", `const q = "SELECT id FROM %s WHERE d = strftime('%s', a) AND b % size = 0"`,
			"SELECT id FROM … WHERE d = strftime('%s', a) AND b % size = 0", false},
		{"a quoted name filled in", "const q = ~SELECT id FROM \"%s\" WHERE id = 1~", `SELECT id FROM "…" WHERE id = 1`, false},
		{"a template", "const q = ~SELECT id FROM {{.Table}} WHERE id = {id}~", "SELECT id FROM … WHERE id = …", false},
		{"a parameter with the name of a constant", `func f(table string) { db.Exec("SELECT id FROM " + table) }`, "SELECT id FROM …", false},
		{"a constant of the function", `func f() { const table = "posts"; db.Exec("SELECT id FROM " + table) }`, "SELECT id FROM posts", true},
		{"a constant of another package", `func f() { db.Exec("SELECT id FROM " + strings.Table) }`, "SELECT id FROM …", false},
		// Each of these is continued where the text itself does not show it.
		{"an argument of a format", `func f(join string) { db.Exec(fmt.Sprintf("%s %s", "SELECT id FROM users", join)) }`, "SELECT id FROM users", false},
		{"a parameter", `func f() { list("SELECT id FROM users") }
func list(q string) { db.Exec(q + " JOIN a ON 1") }`, "SELECT id FROM users", false},
		{"a parameter of many", `func f() { list("SELECT id FROM users", "JOIN a ON 1") }
func list(q ...string) { db.Exec(strings.Join(q, " ")) }`, "SELECT id FROM users", false},
		{"one of a map", `func f() { qs := map[string]string{"list": "SELECT id FROM users"}; db.Exec(qs["list"] + " JOIN a ON 1") }`, "SELECT id FROM users", false},
		{"one of a map of the package", `var qs = map[string]string{"list": "SELECT id FROM users"}
func f() { db.Exec(qs["list"] + " JOIN a ON 1") }`, "SELECT id FROM users", false},
		{"one of a list", `func f() { qs := []string{"SELECT id FROM users"}; db.Exec(qs[0] + " JOIN a ON 1") }`, "SELECT id FROM users", false},
		{"one of a list in turn", `func f() { for _, q := range []string{"SELECT id FROM users"} { db.Exec(q + " JOIN a ON 1") } }`, "SELECT id FROM users", false},
		{"a field of one of a list", `func f() { cs := []c{{"x", "SELECT id FROM users"}}; for _, c := range cs { db.Exec(c.sql + " JOIN a ON 1") } }`, "SELECT id FROM users", false},
		{"trimmed and put to", `func f() { q := "SELECT id FROM users"; q = strings.TrimSpace(q) + " JOIN a ON 1"; db.Exec(q) }`, "SELECT id FROM users", false},
		{"copied and put to", `func f() { q := "SELECT id FROM users"; full := q; full += " JOIN a ON 1"; db.Exec(full) }`, "SELECT id FROM users", false},
		{"a pointer to it", `func f() { q := "SELECT id FROM users"; add(&q); db.Exec(q) }`, "SELECT id FROM users", false},
		{"a buffer", `func f() { b := bytes.NewBufferString("SELECT id FROM users"); b.WriteString(x); db.Exec(b.String()) }`, "SELECT id FROM users", false},
		{"bytes put to", `func f() { db.Exec(string(append([]byte("SELECT id FROM users"), " JOIN a ON 1"...))) }`, "SELECT id FROM users", false},
		{"a call that goes on", `func f() { db.Raw("SELECT id FROM users").Joins("JOIN a ON 1") }`, "SELECT id FROM users", false},
		{"given back out of sight", `func f() string { q := "SELECT id FROM users"; return q }`, "SELECT id FROM users", false},
		{"given to a field", `func f(s *store) { q := "SELECT id FROM users"; s.q = q }`, "SELECT id FROM users", false},
		{"cut", `func f() { q := "SELECT id FROM users"; db.Exec(q[:9]) }`, "SELECT id FROM users", false},
		{"sent away", `func f(c chan string) { c <- "SELECT id FROM users" }`, "SELECT id FROM users", false},
		// And these are not.
		{"copied and run", `func f() { q := "SELECT id FROM users"; full := strings.TrimSpace(q); db.Exec(full) }`, "SELECT id FROM users", true},
		{"lists run in turn", `func f() { for _, q := range []string{"SELECT id FROM users"} { if len(q) > 0 { db.Exec(q) } } }`, "SELECT id FROM users", true},
		{"run inside of another call", `func f() { check(t, db.Exec("SELECT id FROM users")); do(func() error { return db.Exec("SELECT") }) }`, "SELECT id FROM users", true},
		{"run by a function inside", `func f() { do(func() error { return db.Exec("SELECT id FROM users") }) }`, "SELECT id FROM users", true},
		{"given to a function of another package", `func f() { fmt.Query("SELECT id FROM users") }`, "SELECT id FROM users", false},
		{"run by a package that does so", `func f() { pgxscan.Select(ctx, db, &x, "SELECT id FROM users") }`, "SELECT id FROM users", true},
		{"scanned", `func f() { db.Raw("SELECT id FROM users").Scan(&x) }`, "SELECT id FROM users", true},
		{"a table made elsewhere", `func f() { migrate(db, "CREATE TABLE users (id int)") }`, "CREATE TABLE users (id int)", true},
		// What is put in at the end or in the middle does not hide the rest.
		{"after another name", `func f(tail string) { db.Exec("SELECT u.id FROM users u " + tail) }`, "SELECT u.id FROM users u …", false},
		{"after another name in a format", `func f(tail string) { db.Exec(fmt.Sprintf("SELECT u.id FROM users u %s", tail)) }`, "SELECT u.id FROM users u …", false},
		{"after a join", `func f(tail string) { db.Exec("SELECT u.id FROM users u JOIN posts p " + tail) }`, "SELECT u.id FROM users u JOIN posts p …", false},
		{"after another name in a constant", `const q = "SELECT u.id FROM users u %s"`, "SELECT u.id FROM users u …", false},
		{"after another name in a template", `const q = "SELECT u.id FROM users u {{.Where}}"`, "SELECT u.id FROM users u …", false},
		{"between", `func f(where string) { db.Exec("SELECT count(*) FROM users u " + where + " ORDER BY id") }`, "SELECT count(*) FROM users u … ORDER BY id", false},
		{"before", `func f(hint string) { db.Exec(hint + "SELECT id FROM users") }`, "SELECT id FROM users", false},
		{"before in a format", `func f(hint string) { db.Exec(fmt.Sprintf("%s SELECT id FROM users", hint)) }`, "… SELECT id FROM users", false},
		{"a comment before", `func f() { db.Exec("/* x */" + "SELECT id FROM users") }`, "/* x */SELECT id FROM users", true},
		{"bytes", `func f() { db.Exec([]byte("SELECT id FROM users")) }`, "SELECT id FROM users", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := onlyText(t, goSource(c.body), consts)
			if sql := strings.ReplaceAll(got.SQL, hole, "…"); sql != c.sql || got.Whole != c.whole {
				t.Errorf("%q, whole %v; want %q, %v", sql, got.Whole, c.sql, c.whole)
			}
			if len(got.at) != len(got.SQL)+1 || got.parts[len(got.parts)-1].to != len(got.SQL) {
				t.Errorf("%d offsets and parts %+v for %d bytes", len(got.at), got.parts, len(got.SQL))
			}
		})
	}
}

// What stands behind a hole is still where it is.
func TestGoText_PlacesAfterAHole(t *testing.T) {
	src := goSource("const q = ~SELECT a FROM %s\r\nWHERE b = %d AND c = 1~\n" +
		`func f(x string) { db.Exec(fmt.Sprintf("SELECT 100%%, b FROM %s WHERE c = " + x + " AND d = 1", x)) }`)
	f := readGoText(t, src, nil)
	if len(f.Texts) != 2 {
		t.Fatalf("texts: %q", sqlOf(f))
	}
	for n, pieces := range [][]string{{"WHERE", "b", "c = 1"}, {"SELECT", "b FROM", "WHERE c", "d = 1"}} {
		got := f.Texts[n]
		for _, piece := range pieces {
			i := strings.Index(got.SQL, piece)
			p := got.place("a.go", i, i+len(piece))
			if src[p.Start:p.End] != piece || p.Line != 1+strings.Count(src[:p.Start], "\n") || !got.editable(i, i+len(piece)) {
				t.Errorf("%q is at %+v: %q", piece, p, src[p.Start:p.End])
			}
		}
		i := strings.Index(got.SQL, hole)
		if p := got.place("a.go", i, i+len(hole)); src[p.Start:p.End] != "%s" || got.editable(i, i+len(hole)) {
			t.Errorf("the hole is at %q", src[p.Start:p.End])
		}
	}
	if i := strings.Index(f.Texts[1].SQL, "%"); f.Texts[1].editable(i, i+1) {
		t.Error("%% is one byte of SQL and two of the file, and is said to be editable")
	}
}

// What another file does to a text, this one cannot know; it says by what
// name the text goes, and what it does itself to the names of others.
func TestGoText_JoinedNamesReachTheOtherFiles(t *testing.T) {
	a := readGoText(t, goSource("const base = \"SELECT id FROM users\"\nfunc list() string { return \"SELECT name FROM users\" }\nvar set = queries{one: \"SELECT a FROM users\"}"), nil)
	names := []string{}
	for _, text := range a.Texts {
		names = append(names, text.Name)
		if !text.Whole {
			t.Errorf("%q is not whole", text.SQL)
		}
	}
	if strings.Join(names, " ") != "base list one" {
		t.Errorf("names %q", names)
	}
	b := readGoText(t, goSource("func f(s store, x string) { base := 1; db.Exec(base + 1); db.Exec(list() + x); s.one += x }"), nil)
	if !slices.Equal(b.Joined, b.Passed) {
		t.Errorf("passed %q", b.Passed)
	}
	c := readGoText(t, goSource("func f() { one := 1; show(one, base); other(s.list); db.Exec(q) }"), nil)
	if len(c.Joined) > 0 || strings.Join(c.Passed, " ") != "base list" {
		t.Errorf("joined %q, passed %q", c.Joined, c.Passed)
	}
	if strings.Join(b.Joined, " ") != "list one" {
		t.Errorf("joined %q", b.Joined)
	}
	same := onlyText(t, goSource("const base = \"SELECT id FROM users\"\nfunc f(x string) { db.Exec(base + x) }"), map[string]string{})
	if same.Whole {
		t.Error("a constant that is put together with something further down is said to be whole")
	}
}

func TestGoText_FunctionNames(t *testing.T) {
	f := readGoText(t, goSource(`
var text = "SELECT 1 FROM a"
var command = func() { db.Exec("SELECT 2 FROM a") }
func plain() { db.Exec("SELECT 3 FROM a") }
func (s *Store) method() { db.Exec("SELECT 4 FROM a") }
func (s Store) inside() { go func() { db.Exec("SELECT 5 FROM a") }() }
func (s *List[K, V]) generic() { db.Exec("SELECT 6 FROM a") }
`), nil)
	var got []string
	for _, text := range f.Texts {
		got = append(got, text.Func)
	}
	if want := []string{"", "command", "plain", "Store.method", "Store.inside", "List.generic"}; !slices.Equal(got, want) {
		t.Errorf("functions %q, want %q", got, want)
	}
}

func TestGoText_ColumnListAndVersion(t *testing.T) {
	src := goSource(`
const schemaVersion = 5
func migrate(db *DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil { return err }
	if version == 0 { return create(db) }
	if version >= schemaVersion { return nil }
	for _, c := range []struct{ table, name, ddl string }{
		{"files", "size", "INTEGER NOT NULL DEFAULT -1"},
		// a comment
		{"edges", "called_as", ~TEXT~},
	} {
		db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.name + " " + c.ddl)
	}
	_ = []pair{{"files", "size"}, {"a", "b"}}
	db.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion))
	return nil
}`)
	f := readGoText(t, src, nil)
	if len(f.Lists) != 1 || len(f.Lists[0].Rows) != 2 {
		t.Fatalf("lists: %+v", f.Lists)
	}
	list := f.Lists[0]
	if r := list.Rows[1]; r.Table != "edges" || r.Column != "called_as" || r.Def != "TEXT" {
		t.Errorf("row %+v", r)
	}
	for _, r := range list.Rows {
		for i, want := range []string{r.Table, r.Column, r.Def} {
			if p := r.At[i]; src[p.Start:p.End] != want || p.Line != 1+strings.Count(src[:p.Start], "\n") {
				t.Errorf("%q is at %+v: %q", want, p, src[p.Start:p.End])
			}
		}
	}
	if !strings.HasPrefix(src[list.End.Start:], "} {\n\t\tdb.Exec") || list.End.Start != list.End.End {
		t.Errorf("another row goes before %q", src[list.End.Start:][:10])
	}
	if len(f.Versions) != 1 || f.Versions[0].Value != 5 || src[f.Versions[0].At.Start:f.Versions[0].At.End] != "5" || f.Versions[0].At.Line != 11 {
		t.Errorf("versions: %+v", f.Versions)
	}
}

func TestGoText_ListsThatAreNone(t *testing.T) {
	for name, list := range map[string]string{
		"pairs":                       `[][]string{{"files", "TEXT"}, {"a", "INTEGER"}}`,
		"three words":                 `[][]string{{"start", "clean", "util"}, {"show", "pretty", "text"}}`,
		"a row that is not known":     `[][]string{{"files", "size", "INTEGER"}, {"files", name, "INTEGER"}}`,
		"a row of another kind":       `[][]string{{"files", "size", "INTEGER"}, other}`,
		"a sentence beside the names": `[][]string{{"files", "size", "integer"}, {"no table here", "size", "INTEGER"}}`,
		"fields with names":           `[]c{{column: "files", table: "size", def: "INTEGER"}}`,
	} {
		if f := readGoText(t, goSource("var x = "+list), nil); len(f.Lists) != 0 {
			t.Errorf("%s: %+v", name, f.Lists)
		}
	}
}

func TestGoText_Versions(t *testing.T) {
	for _, c := range []struct {
		name, body string
		consts     map[string]string
		want       string
	}{
		{"written as it is", `func f() { db.Exec("PRAGMA user_version = 7") }`, nil, `7 at "7"`},
		{"among others", `func f() { db.Exec("PRAGMA foreign_keys = ON; PRAGMA user_version = 7; PRAGMA x") }`, nil, `7 at "7"`},
		{"joined", `const v = 3
func f() { db.Exec("PRAGMA user_version = " + strconv.Itoa(v)) }`, nil, `3 at "3"`},
		{"in another file", `func f() { db.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)) }`, map[string]string{"v": "4"}, `4 at "v" of v`},
		{"not known", `func f(i int) { db.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)) }`, nil, `-1 at "i+1"`},
		{"two", `func f() { var v int; q("PRAGMA user_version").Scan(&v); if v < 2 { }; if 3 > v { } }`, nil, `2 at "2", 3 at "3"`},
		{"a switch", `func f() { var v int; q("PRAGMA user_version").Scan(&v); switch v { case 0: case 1: case 2: } }`, nil, `1 at "1", 2 at "2"`},
		{"by a row", `func f() { row := q("PRAGMA user_version"); var v int; row.Scan(&v); if v != 6 { } }`, nil, `6 at "6"`},
		{"by a function", `func f() { v, err := number("PRAGMA user_version"); if err != nil || v != 6 { } }`, nil, `6 at "6"`},
		{"compared somewhere else", `func f() (v int) { q("PRAGMA user_version").Scan(&v); return v }`, nil, `-1 at "PRAGMA user_version"`},
		{"another number", `func f(v int) { db.Exec("PRAGMA cache_size = 7"); if v < 3 { } }`, nil, ""},
	} {
		src := goSource(c.body)
		var got []string
		for _, v := range readGoText(t, src, c.consts).Versions {
			s := fmt.Sprintf("%d at %q", v.Value, src[v.At.Start:v.At.End])
			if v.Const != "" {
				s += " of " + v.Const
			}
			got = append(got, s)
		}
		if s := strings.Join(got, ", "); s != c.want {
			t.Errorf("%s: %s, want %s", c.name, s, c.want)
		}
	}
}

func TestGoText_ProseIsNotSQL(t *testing.T) {
	for _, s := range []string{
		"select one of them", "Select the item from the list", "SELECT needs a table", "select, then press enter",
		"update the settings and set a name", "UPDATE requires a WHERE clause", "delete from the list what is old",
		"DELETE FROM is not allowed here", "insert into the slot", "INSERT INTO failed: %w", "create table for the guests",
		"CREATE TABLE failed", "drop table by table until done", "with love from us", "WITH", "alter table manners",
		"replace all of it", "SELECT the", "select what you want from this", "delete from this", "SELECT must be written in the menu", "update your settings", "begin", "do it now", "set name to x", "PRAGMA of the day", "values matter (a lot)", "grant me access on this",
	} {
		if f := readGoText(t, goSource(fmt.Sprintf("var x = %q", s)), nil); len(f.Texts) != 0 {
			t.Errorf("%q is read as SQL", s)
		}
	}
	// What is told to a person is no query, whatever it looks like.
	if f := readGoText(t, goSource(`func f() error { log("x"); log.Print(string("SELECT id FROM users")); return fmt.Errorf("SELECT id FROM users") }`), nil); len(f.Texts) != 0 {
		t.Errorf("an error is read as SQL: %q", sqlOf(f))
	}
}

func TestGoText_SQLIsRecognised(t *testing.T) {
	for _, s := range []string{
		"SELECT 1", "select id from users", "Select * From users", "SELECT count(*) FROM a", "SELECT last_insert_rowid()", "SELECT EXISTS (SELECT 1 FROM a)",
		"SELECT a AS b, CASE WHEN x THEN 1 ELSE 2 END c FROM a WHERE NOT x", "SELECT u.the FROM u", "SELECT a::double precision x FROM t",
		"SELECT id AS your FROM users", "SELECT are, the FROM users WHERE this = 1 AND a = will", "SELECT a.the, u.you FROM a, u",
		"-- name: GetUser :one\nSELECT * FROM users WHERE id = $1", "/* a */ select id from b",
		"WITH a AS (SELECT 1) SELECT * FROM a", "with recursive a(n) as materialized (select 1) select * from a",
		"INSERT INTO a VALUES (?)", "insert or ignore into a(b) select c from d", "INSERT INTO a DEFAULT VALUES", "REPLACE INTO a (b) VALUES (1)",
		"UPDATE a SET b = 1", "update main.a as x set b = 1", "UPDATE a, b SET a.x = b.x", "UPDATE a SET (x, y) = (1, 2)",
		"DELETE FROM a", "delete from a where b = 1", "DELETE FROM a x WHERE x.b = 1", "DELETE a FROM a JOIN b ON a.x = b.x",
		"CREATE TABLE a (b int)", "create table if not exists a(b int)", "CREATE TABLE a AS SELECT 1", "CREATE TEMP TABLE a (b int)",
		"CREATE UNIQUE INDEX i ON a (b)", "CREATE INDEX CONCURRENTLY ON a USING gin (b)", "CREATE VIEW v AS SELECT 1", "CREATE VIRTUAL TABLE v USING fts5(a)",
		"CREATE TRIGGER t AFTER INSERT ON a BEGIN DELETE FROM b; END", "ALTER TABLE a ADD b int", "DROP TABLE IF EXISTS a, b;", "DROP INDEX i",
		"BEGIN; CREATE TABLE a (b int); COMMIT", "PRAGMA foreign_keys = ON", "TRUNCATE a", "DO $$ BEGIN END $$", "EXPLAIN QUERY PLAN SELECT * FROM a",
	} {
		if f := readGoText(t, goSource(fmt.Sprintf("var x = %q", s)), nil); len(f.Texts) != 1 || !f.Texts[0].Whole {
			t.Errorf("%q is not read as SQL", s)
		}
	}
}

func TestGoText_BrokenFileIsAnError(t *testing.T) {
	for _, src := range []string{"", "package p\nvar q = \"SELECT id FROM users", "package p\nfunc f() { db.Exec(`SELECT id FROM a`) ", "SELECT 1"} {
		f, err := readGo("a.go", []byte(src), nil)
		if err == nil {
			t.Errorf("%q: no error", src)
		}
		if len(f.Texts) != 0 {
			t.Errorf("%q: texts of a broken file: %q", src, sqlOf(f))
		}
	}
}

func TestGoText_PackageImportsEmbeds(t *testing.T) {
	f := readGoText(t, "package shop\n\nimport (\n\t\"database/sql\"\n\t_ \"embed\"\n)\n\n//go:embed migrations/*.sql \"with space.sql\"\n//go:embed\tone.sql\nvar fs embed.FS\n\n// go:embed no\nvar x sql.DB\n", nil)
	if f.Package != "shop" || !slices.Equal(f.Imports, []string{"database/sql", "embed"}) ||
		!slices.Equal(f.Embeds, []string{"migrations/*.sql", "with space.sql", "one.sql"}) {
		t.Errorf("%+v", f)
	}
}

func TestGoConsts(t *testing.T) {
	got := goConsts(map[string][]byte{
		"a.go":      []byte("package p\nconst (\n\ttable = \"users\"\n\tquery = \"SELECT * FROM \" + table + tail\n\tversion = 0x10\n\trepeated\n\tn = len(table)\n)\nvar v = \"x\""),
		"b.go":      []byte("package p\nconst tail = (` WHERE id = ` + \"?\")\nconst loop = pool\nconst pool = loop + \"x\""),
		"unix.go":   []byte("package p\nconst path = \"/\"\nconst same = \"s\""),
		"win.go":    []byte("package p\nconst path = \"\\\\\"\nconst same = \"s\""),
		"broken.go": []byte("package p\nconst broken = "),
	})
	want := map[string]string{"table": "users", "query": "SELECT * FROM users WHERE id = ?", "tail": " WHERE id = ?", "version": "16", "same": "s"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("constants %v, want %v", got, want)
	}
}

// Files made to be slow, or to grow out of little.
func TestGoText_CostIsBounded(t *testing.T) {
	var doubling strings.Builder
	doubling.WriteString("package p\nconst a0 = \"SELECT x FROM t \"\n")
	for i := 1; i < 60; i++ {
		fmt.Fprintf(&doubling, "const a%d = a%d + a%d\n", i, i-1, i-1)
	}
	for i := range 2000 {
		fmt.Fprintf(&doubling, "var v%d = a10 + a%d\n", i, i%60)
	}
	for name, src := range map[string]string{
		"constants that double": doubling.String(),
		"a long chain":          "package p\nvar q = \"SELECT x FROM t\"" + strings.Repeat(" + \"a\"", 90000),
		"a chain of holes":      "package p\nvar q = \"SELECT x FROM t\"" + strings.Repeat(" + a", 90000),
		"many verbs":            "package p\nconst q = `SELECT x FROM t WHERE " + strings.Repeat("%s ", 200000) + "`",
		"many braces":           "package p\nconst q = `SELECT x FROM t WHERE " + strings.Repeat("{", 500000) + "`",
		"a format":              "package p\nimport \"fmt\"\nvar q = fmt.Sprintf(`SELECT x FROM t " + strings.Repeat("%%%s", 200000) + "`)",
		"calls in calls":        "package p\nvar q = " + strings.Repeat("f(", 20000) + "\"PRAGMA user_version\"" + strings.Repeat(")", 20000),
		"brackets":              "package p\nvar q = " + strings.Repeat("(", 20000) + "\"SELECT 1\"" + strings.Repeat(")", 20000),
		"EXPLAIN":               "package p\nvar q = `" + strings.Repeat("EXPLAIN ANALYZE ", 50000) + "`",
		"functions in one another": "package p\nvar q = " + strings.Repeat("func() string { return ", 5000) + "\"SELECT x FROM t\"" +
			strings.Repeat("}()", 5000),
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			f, err := readGo("a.go", []byte(src), nil)
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("%d bytes took %v", len(src), took)
			} else {
				t.Logf("%d bytes in %v, %v", len(src), took, err)
			}
			total := 0
			for _, text := range f.Texts {
				total += len(text.SQL)
			}
			if total > len(src)*4+maxConstUse {
				t.Errorf("%d bytes became %d", len(src), total)
			}
		})
	}
}

func TestGoText_CostGrowsEvenly(t *testing.T) {
	nested := func(n int, open, in, end string) string {
		n /= 4 // the parser goes no deeper
		return "package p\nfunc f() {\nx := " + strings.Repeat(open, n) + in + strings.Repeat(end, n) + "\n}"
	}
	for name, source := range map[string]func(n int) string{
		"versions": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "PRAGMA user_version = %d;\n", i+1)
			}
			return "package p\nvar q = `" + b.String() + "`"
		},
		"cases": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "case %d:\n", i+1)
			}
			return "package p\nfunc f() { var v int; db.QueryRow(\"PRAGMA user_version\").Scan(&v); switch v {\n" + b.String() + "} }"
		},
		"holes": func(n int) string {
			return "package p\nimport \"fmt\"\nvar q = fmt.Sprintf(`" + strings.Repeat("PRAGMA user_version = %d;\n", n) + "`" + strings.Repeat(", v+1", n) + ")"
		},
		"copies": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "q%d := q%d\n", i+1, i)
			}
			return "package p\nfunc f() { q0 := \"SELECT 1 FROM a\"\n" + b.String() + fmt.Sprintf("db.Exec(q%d + x) }", n)
		},
		"lists in lists":     func(n int) string { return nested(n, "T{a: b, c: ", "\"SELECT 1 FROM a\"", "}") },
		"what is given back": func(n int) string { return nested(n, "g(a, ", "b", ")") },
		"appended":           func(n int) string { return nested(n, "append(a, ", "b", ")") },
	} {
		growsEvenly(t, name, func(n int) {
			if _, err := readGo("a.go", []byte(source(n)), nil); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}, 10000)
	}
}

func FuzzReadGo(f *testing.F) {
	for _, s := range []string{
		goSource("const q = ~SELECT \"%s\" {{x}} %d~ + \"\\u0416\\xd0\" + x"),
		goSource("func f() { fmt.Sprintf(\"UPDATE t%%%s SET\\r\\n%[1]d\" + a, a); b.WriteString(~DELETE FROM a\r\n~) }"),
		goSource("var l = [][]string{{\"a\", \"b\", \"TEXT\"}}\nfunc g() { f(\"PRAGMA user_version=\" + v).Scan(&v) ; if v < 3 {} }"),
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		file, err := readGo("a.go", src, nil)
		if err != nil {
			return
		}
		for _, text := range file.Texts {
			if len(text.at) != len(text.SQL)+1 {
				t.Fatalf("%d offsets for %d bytes", len(text.at), len(text.SQL))
			}
			for i := range text.SQL {
				p := text.place("a.go", i, i+1)
				if p.Start < 0 || p.End < p.Start || p.End > len(src) || p.Line < 1 {
					t.Fatalf("byte %d is at %+v", i, p)
				}
				if text.editable(i, i+1) && src[p.Start] != text.SQL[i] {
					t.Fatalf("byte %d is %q, in the file %q", i, text.SQL[i], src[p.Start])
				}
			}
		}
	})
}

// A method of the package that is called as those that run a query and puts
// more to it: calls of that name do not show the whole query.
func TestGoText_OwnMethodsThatPutMoreToAQuery(t *testing.T) {
	const call = "\nfunc f(r repo) { r.Query(\"SELECT title FROM users\") }"
	for _, c := range []struct {
		name, src, want string
	}{
		{"joined", "func (r repo) Query(ctx context.Context, q string) { r.db.Exec(q + \" JOIN posts p\") }", "Query"},
		{"joined through a variable", "func (r *repo) Query(q, more string) { s := q; s += more; r.db.Exec(s) }", "Query"},
		{"joined by Sprintf", "func (r repo) Query(q string) { r.db.Exec(fmt.Sprintf(\"%s JOIN posts p\", q)) }", "Query"},
		{"passed on as it is", "func (r repo) Query(q string, args ...any) { log(q); args = append([]any{1}, args...); r.db.Exec(q, args...) }", ""},
		{"a number", "func (r repo) Get(id int) { r.db.Exec(\"SELECT 1\", id+1) }", ""},
		{"no method", "func Query(q string) { db.Exec(q + \" JOIN posts p\") }", ""},
		{"another name", "func (r repo) Find(q string) { r.db.Exec(q + \" JOIN posts p\") }", ""},
		{"something else is joined", "func (r repo) Query(q string) { r.db.Exec(q); log(\"a\" + r.name) }", ""},
	} {
		f := readGoText(t, goSource(c.src+call), nil)
		if got := strings.Join(f.Continues, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		at := slices.IndexFunc(f.Texts, func(x goText) bool { return strings.Contains(x.SQL, "title") })
		if at < 0 || f.Texts[at].Whole != (c.want == "") {
			t.Errorf("%s: the query given to it is said to be whole, or not, wrongly: %+v", c.name, f.Texts)
		}
	}
	// The method may stand in another file of the package.
	src := []byte(goSource("func f(r repo) { q := \"SELECT title FROM users\"; r.Query(q) }"))
	for _, own := range []map[string]bool{nil, {"Query": true}} {
		f, err := readGoOf("a.go", src, nil, own)
		if err != nil || len(f.Texts) != 1 || f.Texts[0].Whole != (own == nil) {
			t.Errorf("own %v: %+v, %v", own, f.Texts, err)
		}
	}
}
