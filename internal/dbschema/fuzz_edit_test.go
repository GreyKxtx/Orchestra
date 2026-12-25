package dbschema

import (
	"context"
	"database/sql"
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
