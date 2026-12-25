package dbschema

import (
	"context"
	"database/sql"
	"go/parser"
	gotoken "go/token"
	"maps"
	"slices"
	"strings"
	"testing"
)

// proposeForms is what the text of a proposal may be, once its names, its type
// and its default are taken out: one statement for an edit, whatever was asked.
var proposeForms = map[string][]string{
	EditAddColumn:    {"ALTER TABLE N ADD COLUMN N T;", "ALTER TABLE N DROP COLUMN N;"},
	EditRenameColumn: {"ALTER TABLE N RENAME COLUMN N TO N;"},
}

// formOf puts signs in the place of what an edit brings, by the tokens of the
// server's own dialect: what is not understood stays, and the form is another.
func formOf(dialect, statement string) string {
	toks, ok := lexFor(dialect, statement)
	if !ok {
		return "not closed"
	}
	var out []string
	for i, t := range toks {
		switch {
		case t.kind == comment:
			return "a comment"
		case i == 2, i == 5, i == 7 && toks[3].is("RENAME"):
			out = append(out, "N")
			continue
		case i == 6 && toks[3].is("ADD"):
			out = append(out, "T")
			// Its brackets stand after the first word, or after CHARACTER VARYING.
			for k := i + 1; k < len(toks) && toks[k].kind != text && !toks[k].is("DEFAULT"); k++ {
				if toks[k].text == "(" && k != i+1 && !(k == i+2 && toks[i].is("CHARACTER") && toks[i+1].is("VARYING")) {
					return "brackets inside a type"
				}
			}
			continue
		case i > 6 && toks[3].is("ADD") && t.text != ";":
			continue
		}
		out = append(out, t.text)
	}
	return strings.ReplaceAll(strings.Join(out, " "), " ;", ";")
}

// Whatever is asked for, a proposal is one statement for the edit and one for
// the way back, SQLite runs them, and nothing but the field is another then.
func FuzzPropose(f *testing.F) {
	f.Add("add_column", "a", "d", "text", "'x'", "", true)
	f.Add("add_column", "a", "d", "TEXT); DROP TABLE a; --", "", "", false)
	f.Add("add_column", "a", "d\"; DROP TABLE a; --", "numeric(10,2)", "0.1", "", false)
	f.Add("add_column", "a", "d", "varchar(9)", "'\\'; DROP TABLE a; --'", "", false)
	f.Add("add_column", "a", "d", "int unsigned", "-1", "", false)
	f.Add("add_column", "a", "d", "timestamp(3) with time zone", "'2024-01-02 03:04:05+00'", "", true)
	f.Add("add_column", "a", "d", "timestamp with time zone(3)", "", "", false)
	f.Add("add_column", "a", "d", "int unsigned(11)", "", "", false)
	f.Add("add_column", "A", "D", "text[]", "'{}'", "", true)
	f.Add("add_column", "a", "d", "timestamptz", "now()", "", true)
	f.Add("add_column", "a", "d", "datetime(3)", "CURRENT_TIMESTAMP(3)", "", true)
	f.Add("rename_column", "a", "b", "", "", "d`; DROP TABLE a; -- ", false)
	f.Add("rename_column", "a", "b", "", "", "D", false)
	const table = "CREATE TABLE a (id integer PRIMARY KEY, b varchar(9));"
	projects := map[string]files{
		SQLite:   {"m/1_x.up.sql": "PRAGMA foreign_keys = ON;\n" + table},
		Postgres: {"m/1_x.up.sql": "CREATE EXTENSION x;\n" + table},
		MySQL:    {"m/1_x.up.sql": table + "\nCREATE TABLE z (id int AUTO_INCREMENT PRIMARY KEY);"},
		"":       {"m/1_x.up.sql": table},
	}
	readers := map[string]*Reader{}
	versions := map[string]string{}
	for dialect, p := range projects {
		if db := readOne(f, p); db.Dialect != dialect {
			f.Fatalf("%q is read as %q", dialect, db.Dialect)
		} else {
			readers[dialect], versions[dialect] = NewReader(), db.Version
		}
	}
	f.Fuzz(func(t *testing.T, kind, table, column, typ, def, to string, notNull bool) {
		edit := Edit{Kind: kind, Table: table, Column: column, Type: typ, To: to, NotNull: notNull}
		if def != "" {
			edit.Default = &def
		}
		for _, dialect := range slices.Sorted(maps.Keys(projects)) {
			p, err := readers[dialect].Propose(context.Background(), projects[dialect].input(), "m", versions[dialect], []Edit{edit}, editTime)
			if err != nil {
				if code := codeOf(err); !slices.Contains(RefusalCodes, code) || code == RefuseNotVerified {
					t.Errorf("%s: %+v: %v", dialect, edit, err)
				}
				continue
			}
			for i, file := range p.Files {
				lines := strings.SplitAfter(file.After, "\n")
				if len(lines) != 2 || lines[1] != "" {
					t.Fatalf("%s: %q", dialect, file.After)
				}
				forms := proposeForms[kind]
				want := forms[min(i, len(forms)-1)]
				// By either reading of a backslash, and to every server.
				for _, as := range []string{dialect, SQLite, Postgres, MySQL} {
					if dialect == MySQL && as != MySQL || dialect != MySQL && as == MySQL {
						if strings.ContainsAny(file.After, "\"`") {
							continue // the quotes are of the other
						}
					}
					if got := formOf(as, strings.TrimSpace(file.After)); got != want {
						t.Errorf("%s as %s: %q is %q, want %q", dialect, as, file.After, got, want)
					}
				}
			}
			if dialect != SQLite {
				continue
			}
			runsInSQLite(t, projects[SQLite]["m/1_x.up.sql"], p)
		}
	})
}

// runsInSQLite does the steps in an empty SQLite; the schema there is after the way
// back is the one before.
func runsInSQLite(t *testing.T, first string, p *Proposal) {
	db := openSQLite(t, first)
	defer func(db *sql.DB) { _ = db.Close() }(db)
	was := shapeOf(t, sqliteTables(t, db))
	for i, f := range p.Files {
		if _, err := db.Exec(f.After); err != nil {
			t.Fatalf("SQLite refuses %q: %v", f.After, err)
		}
		if now := shapeOf(t, sqliteTables(t, db)); (now == was) != (i == 1) {
			t.Errorf("after %q SQLite has %s", f.After, now)
		}
	}
	if len(rows(t, db, "SELECT name FROM sqlite_master WHERE type = 'table'")) != 1 {
		t.Errorf("%+v: a table more, or one less", p.Files)
	}
}

// goLayouts is one table, in the ways its text may stand in a program. SQLite
// makes the same of all of them.
var goLayouts = []string{
	goTable("\"CREATE TABLE a (id integer PRIMARY KEY, b varchar(9), c text CHECK (b <> 'b'))\""),
	goTable("~CREATE TABLE a (id integer PRIMARY KEY, b varchar(9), c text CHECK (b <> 'b'));\nCREATE INDEX i ON a (b);\n~"),
	goTable("~\n\tCREATE TABLE a (\n\t\tid integer PRIMARY KEY, -- ключ\n\t\tb  varchar(9), /* b */\n\t\tc  text CHECK (b <> 'b') -- c\n\t);\n\tCREATE INDEX i ON a (b) WHERE b > 'b'~"),
	goTable("~CREATE TABLE a (\n\tid integer\n\t, b varchar(9)\n\t, c text\n\t, CONSTRAINT b PRIMARY KEY (id), CHECK (b <> 'b'))~"),
	goFileOf("import _ \"modernc.org/sqlite\"\n\nfunc f() {\n\tdb.Exec(~CREATE TABLE IF NOT EXISTS a (id integer PRIMARY KEY, b varchar(9))~)\n" +
		"\tfor _, c := range [][3]string{\n\t\t{\"a\", \"c\", \"text\"}, // c\n\t} {\n\t\tdb.Exec(\"ALTER TABLE \" + c[0] + \" ADD COLUMN \" + c[1] + \" \" + c[2])\n\t}\n" +
		"\tdb.Exec(~CREATE INDEX IF NOT EXISTS i ON a (b)~)\n\tdb.Query(~SELECT b FROM a~)\n}"),
}

// Whatever is asked for, the file that is given back is one of Go, and what it
// makes in SQLite is what the old one and the edit do; and so is what it makes
// of a database the old one made.
func FuzzGoEdit(f *testing.F) {
	for i := range uint8(len(goLayouts)) {
		f.Add(i, "add_column", "a", "d", "text", "'x'", "", true)
		f.Add(i, "rename_column", "A", "B", "", "", "d", false)
		f.Add(i, "drop_index", "a", "i", "", "", "", false)
	}
	f.Add(uint8(0), "add_column", "a", "d", "text", "'\"'", "", false)
	f.Add(uint8(1), "add_column", "a", "d", "varchar(9)", "'`'", "", false)
	f.Add(uint8(4), "add_column", "a", "d", "text", "'\"'", "", false)
	f.Add(uint8(4), "add_column", "a", "d", "text", "'\"`'", "", false)
	f.Add(uint8(4), "add_column", "a", "d", "text", "'\\n'", "", false)
	f.Add(uint8(2), "add_column", "a", "d", "text)`); drop(); //", "", "", false)
	f.Add(uint8(2), "add_column", "a", "order", "numeric(10,2)", "0.1", "", false)
	f.Add(uint8(4), "add_column", "a", "order", "text", "", "", false)
	f.Add(uint8(0), "add_column", "a", "order", "text", "", "", false)
	f.Add(uint8(0), "rename_column", "a", "b", "", "", "group", false)
	f.Add(uint8(3), "rename_column", "a", "b", "", "", "group", false)
	f.Add(uint8(0), "rename_column", "a", "b", "", "", "d\" text)\"); drop(); //", false)
	f.Add(uint8(0x84), "add_column", "a", "D", "timestamp", "CURRENT_TIMESTAMP", "", true)
	r := NewReader()
	f.Fuzz(func(t *testing.T, layout uint8, kind, table, column, typ, def, to string, notNull bool) {
		src := goLayouts[int(layout&0x7f)%len(goLayouts)]
		if layout&0x80 != 0 {
			src = strings.ReplaceAll(src, "\n", "\r\n")
		}
		edit := Edit{Kind: kind, Table: table, Column: column, Type: typ, To: to, NotNull: notNull}
		if kind == EditDropIndex {
			edit = Edit{Kind: kind, Table: table, Index: column}
		}
		if def != "" {
			edit.Default = &def
		}
		in := files{"s/s.go": src}
		dbs, err := r.Read(context.Background(), in.input())
		if err != nil || len(dbs) != 1 {
			t.Fatalf("%d databases, %v", len(dbs), err)
		}
		p, err := r.Propose(context.Background(), in.input(), dbs[0].ID, dbs[0].Version, []Edit{edit}, editTime)
		if err != nil {
			if code := codeOf(err); !slices.Contains(RefusalCodes, code) || code == RefuseNotVerified {
				t.Errorf("%+v: %v", edit, err)
			}
			return
		}
		if pathsOf(p) != "s/s.go" || p.Files[0].Before != src {
			t.Fatalf("files %s", pathsOf(p))
		}
		after := p.Files[0].After
		if _, err := parser.ParseFile(gotoken.NewFileSet(), "s.go", after, parser.AllErrors); err != nil {
			t.Fatalf("%+v: %v\n%s", edit, err, after)
		}
		was, now := openSQLite(t), openSQLite(t)
		defer func() { _, _ = was.Close(), now.Close() }()
		runGo(t, was, src)
		quoted := func(name string) string { return `"` + strings.Trim(name, "\"`[]") + `"` }
		does := "ALTER TABLE a ADD COLUMN " + quoted(column) + " " + typ
		switch {
		case kind == EditRenameColumn:
			does = "ALTER TABLE a RENAME COLUMN " + quoted(column) + " TO " + quoted(to)
		case kind == EditDropIndex:
			does = "DROP INDEX " + quoted(column)
		default:
			if notNull {
				does += " NOT NULL"
			}
			if def != "" {
				does += " DEFAULT " + def
			}
		}
		if _, err := was.Exec(does); err != nil {
			t.Fatalf("SQLite refuses %q: %v", does, err)
		}
		runGo(t, now, after)
		if got, want := sortedShape(t, now, false), sortedShape(t, was, false); got != want {
			t.Errorf("%s: SQLite has\n%s\nwant\n%s\n%s", does, got, want, after)
		}
		dropped := kind == EditDropIndex
		if got, want := upgradeGo(t, src, after, dropped), sortedShape(t, was, dropped); got != want {
			t.Errorf("%s: a database that was there has\n%s\nwant\n%s\n%s", does, got, want, after)
		}
	})
}
