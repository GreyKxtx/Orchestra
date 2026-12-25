package dbschema

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// goProgram is a program before and after an edit. It is a package "store" with
// a function Open(path string) error, and is run as it is written, so that its
// functions and what they ask of the version count, and not its texts alone.
type goProgram struct{ before, after string }

// buildPrograms makes one program out of all of them. run opens a database with
// the one before the edit, or the one after it.
func buildPrograms(t *testing.T, programs map[string]goProgram) (run func(name string, after bool, file string) error) {
	t.Helper()
	if testing.Short() {
		t.Skip("it builds a program")
	}
	tool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("there is no go")
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// The files are laid over a folder of the module that is not there.
	dir, at := t.TempDir(), filepath.Join(here, "testdata", "programs")
	overlay := map[string]string{}
	put := func(name, src string) {
		file := filepath.Join(dir, fmt.Sprintf("%d.go", len(overlay)))
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		overlay[filepath.Join(at, filepath.FromSlash(name))] = file
	}
	var imports, cases strings.Builder
	folders := map[string]string{}
	for name, p := range programs {
		folder := fmt.Sprintf("p%d", len(folders))
		folders[name] = folder
		for i, src := range []string{p.before, p.after} {
			own := fmt.Sprintf("%s%c", folder, 'a'+i)
			put(own+"/store.go", src)
			fmt.Fprintf(&imports, "\t%s %q\n", own, "github.com/orchestra/orchestra/internal/dbschema/testdata/programs/"+own)
			fmt.Fprintf(&cases, "\tcase %q:\n\t\terr = %s.Open(os.Args[2])\n", own, own)
		}
	}
	put("main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n"+imports.String()+")\n\nfunc main() {\n\terr := fmt.Errorf(\"no such program\")\n\tswitch os.Args[1] {\n"+cases.String()+"\t}\n\tif err != nil {\n\t\tfmt.Println(err)\n\t\tos.Exit(1)\n\t}\n}\n")
	list, err := json.Marshal(map[string]any{"Replace": overlay})
	if err != nil {
		t.Fatal(err)
	}
	where, binary := filepath.Join(dir, "overlay.json"), filepath.Join(dir, "programs")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(where, list, 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command(tool, "build", "-p", "4", "-overlay", where, "-o", binary, "./testdata/programs")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return func(name string, after bool, file string) error {
		own := folders[name] + "a"
		if after {
			own = folders[name] + "b"
		}
		if out, err := exec.Command(binary, own, file).CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}

// goOpen is a program that opens a database with what is in its body; v is the
// version it has.
func goOpen(body string, more ...string) string {
	return strings.ReplaceAll("package store\n\nimport (\n\t\"database/sql\"\n\t\"errors\"\n\n\t_ \"modernc.org/sqlite\"\n)\n\nfunc Open(path string) error {\n"+
		"\tdb, err := sql.Open(\"sqlite\", path)\n\tif err != nil {\n\t\treturn err\n\t}\n\tdefer db.Close()\n\tvar v int\n"+
		"\tif err := db.QueryRow(\"PRAGMA user_version\").Scan(&v); err != nil {\n\t\treturn err\n\t}\n"+body+"\n\treturn nil\n}\n\n"+
		"func has(db *sql.DB, table, name string) bool {\n\tn := 0\n\t_ = db.QueryRow(\"SELECT count(*) FROM pragma_table_info(?) WHERE name = ?\", table, name).Scan(&n)\n\treturn n > 0\n}\n\n"+
		"var errVersion = errors.New(\"unsupported version\")\n"+strings.Join(more, "\n"), "~", "`")
}

// stepsOf is the steps of a program, each of which ends it when it fails.
func stepsOf(sql ...string) string {
	var b strings.Builder
	for _, s := range sql {
		b.WriteString("\t\tif _, err := db.Exec(~" + s + "~); err != nil {\n\t\t\treturn err\n\t\t}\n")
	}
	return b.String()
}

const (
	goDrop = "DROP TABLE IF EXISTS a"
	goMake = "CREATE TABLE a (id INTEGER PRIMARY KEY, name TEXT)"
	goKeep = "CREATE TABLE IF NOT EXISTS a (id INTEGER PRIMARY KEY, name TEXT)"
	goSet  = "PRAGMA user_version = 3"
	goList = "\t\tfor _, c := range []struct{ t, n, d string }{{\"a\", \"b\", \"TEXT\"}} {\n\t\t\tif has(db, c.t, c.n) {\n\t\t\t\tcontinue\n\t\t\t}\n" +
		"\t\t\tif _, err := db.Exec(\"ALTER TABLE \" + c.t + \" ADD COLUMN \" + c.n + \" \" + c.d); err != nil {\n\t\t\t\treturn err\n\t\t\t}\n\t\t}\n"
)

// goWays is the shapes of a program that has a way for the databases there are.
var goWays = map[string]struct {
	src     string
	renames bool // a field can have another name
	raises  bool // for a new field too
	rebuilt string
}{
	"another version":                            {goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake, goSet) + "\t}"), true, true, "a"},
	"an older one":                               {goOpen("\tif v < 3 {\n" + stepsOf(goDrop+"; "+goMake, goSet) + "\t}"), true, true, "a"},
	"not the last one":                           {goOpen("\tif !(v >= 3) {\n" + stepsOf(goDrop, goMake, goSet) + "\t}"), true, true, "a"},
	"a known one ends it":                        {goOpen("\tif v > 3 {\n\t\treturn errVersion\n\t}\n\tif v == 3 {\n\t\treturn nil\n\t}\n" + stepsOf(goDrop, goMake, goSet)), true, true, "a"},
	"the cases of a switch":                      {goOpen("\tswitch v {\n\tcase 3:\n\tdefault:\n" + stepsOf(goDrop, goMake, goSet) + "\t}"), true, true, "a"},
	"a switch without a value":                   {goOpen("\tswitch {\n\tcase v > 3:\n\t\treturn errVersion\n\tcase v < 3:\n" + stepsOf(goDrop, goMake, goSet) + "\t}"), true, true, "a"},
	"a function of its own":                      {goOpen("\tif v != version {\n\t\treturn migrate(db)\n\t}", "\nconst version = 3\n\nconst drop = ~"+goDrop+"~\n\nfunc migrate(db *sql.DB) error {\n"+stepsOf("DROP TABLE IF EXISTS b")+"\t\tif _, err := db.Exec(drop); err != nil {\n\t\t\treturn err\n\t\t}\n"+stepsOf(goMake+"; CREATE TABLE b (id INTEGER); CREATE INDEX bi ON b (id)", goSet)+"\treturn nil\n}\n"), true, true, "a b"},
	"more beside it":                             {goOpen("\tif v < 3 {\n" + stepsOf(goDrop, goMake, "CREATE TABLE IF NOT EXISTS b (id INTEGER)", "INSERT INTO a (id) VALUES (100)", goSet) + "\t}\n" + stepsOf("CREATE TABLE IF NOT EXISTS k (id INTEGER)", "CREATE INDEX IF NOT EXISTS ki ON k (id)")), true, true, "a"},
	"a list that always runs":                    {goOpen(stepsOf(goKeep) + goList), false, false, ""},
	"a list after the version":                   {goOpen("\tif v > 3 {\n\t\treturn errVersion\n\t}\n" + stepsOf(goKeep, goSet) + goList), false, false, ""},
	"a list for an older one":                    {goOpen(stepsOf(goKeep) + "\tif v < 3 {\n" + goList + stepsOf(goSet) + "\t}"), false, true, ""},
	"a list of a known one":                      {goOpen("\tif v == 3 {\n" + goList + "\t\treturn nil\n\t}\n" + stepsOf(goDrop, goMake, goSet)), true, false, "a"},
	"what it cannot do twice, and does not mind": {goOpen(stepsOf(goKeep) + strings.Replace(strings.Replace(goList, "\t\t\tif has(db, c.t, c.n) {\n\t\t\t\tcontinue\n\t\t\t}\n", "", 1), "err != nil {", "err != nil && has(db, \"zz\", \"y\") {", 1)), false, false, ""},
}

// The program is run as its owner runs it: on a database that the one before the
// edit made, with rows in it, and then once more.
func TestGoEdit_ProgramsRun(t *testing.T) {
	add := Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"}
	rename := Edit{Kind: EditRenameColumn, Table: "a", Column: "name", To: "title"}
	programs := map[string]goProgram{}
	type asked struct {
		edit Edit
		p    *Proposal
	}
	all := map[string]asked{}
	for name, c := range goWays {
		for _, edit := range []Edit{add, rename} {
			p, err := propose(t, files{"s/s.go": c.src}, edit)
			if edit.Kind == EditRenameColumn && !c.renames {
				if codeOf(err) != RefuseNoUpgradePath {
					t.Errorf("%s, %s: %v", name, edit.Kind, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s, %s: %v", name, edit.Kind, err)
				continue
			}
			after := p.Files[0].After
			raised := strings.Contains(after, "user_version = 4") || strings.Contains(after, "version = 4")
			if raises := c.raises || edit.Kind == EditRenameColumn; raised != raises {
				t.Errorf("%s, %s: the version is raised: %v\n%s", name, edit.Kind, raised, after)
			}
			rebuilt := ""
			if raised {
				rebuilt = c.rebuilt
			}
			if got := strings.Join(p.Rebuilt, " "); got != rebuilt || strings.Contains(strings.Join(p.Notes, " "), NoteTableIsRebuilt) != (rebuilt != "") {
				t.Errorf("%s, %s: rebuilt %q, notes %q, want %q", name, edit.Kind, got, p.Notes, rebuilt)
			}
			programs[name+"/"+edit.Kind], all[name+"/"+edit.Kind] = goProgram{c.src, after}, asked{edit, p}
		}
	}
	for name, c := range goEdits {
		p := proposed(t, files{"s/s.go": goStore}, c.edits...)
		programs["the store/"+name], all["the store/"+name] = goProgram{goStore, p.Files[0].After}, asked{Edit{}, p}
	}
	run := buildPrograms(t, programs)
	for name, a := range all {
		t.Run(name, func(t *testing.T) {
			file, fresh := filepath.Join(t.TempDir(), "x.db"), filepath.Join(t.TempDir(), "y.db")
			for range 2 {
				if err := run(name, false, file); err != nil {
					t.Fatalf("the old one: %v", err)
				}
			}
			row := "INSERT INTO a (name) VALUES ('x')"
			if a.edit.Kind == "" {
				row = "INSERT INTO files (path) VALUES ('x')"
			}
			execFile(t, file, row)
			for i := range 2 {
				if err := run(name, true, file); err != nil {
					t.Fatalf("the new one on an old database, time %d: %v\n%s", i, err, programs[name].after)
				}
				if err := run(name, true, fresh); err != nil {
					t.Fatalf("the new one, time %d: %v\n%s", i, err, programs[name].after)
				}
			}
			dropped := strings.Contains(strings.Join(a.p.Notes, " "), NoteOldDatabasesKeepIndex)
			if got, want := shapeOfFile(t, file, dropped), shapeOfFile(t, fresh, dropped); got != want {
				t.Errorf("an old database has\n%s\nand a new one\n%s", got, want)
			}
			switch a.edit.Kind {
			case EditAddColumn:
				execFile(t, file, "INSERT INTO a (name, n) VALUES ('y', 1)")
			case EditRenameColumn:
				execFile(t, file, "INSERT INTO a (title) VALUES ('y')")
			}
			if a.edit.Kind != "" && len(a.p.Rebuilt) == 0 {
				execFile(t, file, "INSERT INTO a (id) SELECT -1 FROM a WHERE name = 'x'", "DELETE FROM a WHERE id = -1")
				if n := countFile(t, file, "SELECT count(*) FROM a WHERE name = 'x'"); n != 1 {
					t.Errorf("%d rows of the old ones are left, and no note says so", n)
				}
			}
		})
	}
}

// A new number that does not make the table again, or that the program refuses,
// is no way; nor is a list that a known version never goes through.
func TestGoEdit_WaysThatAreNone(t *testing.T) {
	add := Edit{Kind: EditAddColumn, Table: "a", Column: "n", Type: "int"}
	rename := Edit{Kind: EditRenameColumn, Table: "a", Column: "name", To: "title"}
	step := stepsOf(goDrop, goMake, goSet)
	for name, src := range map[string]string{
		"dropped by another function":  goOpen("\tif v < 3 {\n"+stepsOf(goMake, goSet)+"\t}", "\nfunc Reset(db *sql.DB) error {\n"+stepsOf(goDrop)+"\treturn nil\n}\n"),
		"another table is not dropped": goOpen("\tif v != 3 {\n" + stepsOf(goDrop, "CREATE TABLE b (id INTEGER)", goMake, goSet) + "\t}"),
		"an index of one that is kept": goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake, "CREATE TABLE IF NOT EXISTS b (id INTEGER); CREATE INDEX bi ON b (id)", goSet) + "\t}"),
		"a view that is kept":          goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake, "CREATE VIEW w AS SELECT id FROM a", goSet) + "\t}"),
		"a field of one that is kept":  goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake, "CREATE TABLE IF NOT EXISTS b (id INTEGER); ALTER TABLE b ADD COLUMN z INTEGER", goSet) + "\t}"),
		"a row of one that is kept":    goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake, "CREATE TABLE IF NOT EXISTS b (id INTEGER PRIMARY KEY); INSERT INTO b VALUES (1)", goSet) + "\t}"),
		"an older one is refused":      goOpen("\tif v == 0 {\n" + step + "\t} else if v != 3 {\n\t\treturn errVersion\n\t}"),
		"refused by a switch":          goOpen("\tswitch v {\n\tcase 3:\n\tcase 0:\n" + step + "\tdefault:\n\t\treturn errVersion\n\t}"),
		"refused before":               goOpen("\tif v != 0 && v != 3 {\n\t\treturn errVersion\n\t}\n\tif v < 3 {\n" + step + "\t}"),
		"refused by the end of it":     goOpen("\tif v != 0 && v < 3 {\n\t\tpanic(\"old\")\n\t}\n\tif v < 3 {\n" + step + "\t}"),
		"something else is asked":      goOpen("\tif v != 3 && !has(db, \"a\", \"id\") {\n" + step + "\t}"),
		"something else ends it":       goOpen("\tif has(db, \"a\", \"id\") {\n\t\treturn nil\n\t}\n\tif v != 3 {\n" + step + "\t}"),
		"made before it is dropped":    goOpen("\tif v != 3 {\n" + stepsOf(goMake, goDrop, goSet) + "\t}"),
		"dropped if something is":      goOpen("\tif v != 3 {\n\t\tif has(db, \"a\", \"id\") {\n" + stepsOf(goDrop) + "\t\t}\n" + stepsOf(goMake, goSet) + "\t}"),
		"a statement nobody knows":     goOpen("\tif v != 3 {\n"+step+"\t\tif _, err := db.Exec(more()); err != nil {\n\t\t\treturn err\n\t\t}\n\t}", "\nfunc more() string { return \"SELECT 1\" }\n"),
		"the version is another then":  goOpen("\tv++\n\tif v != 3 {\n" + step + "\t}"),
		"the version is not kept":      goOpen("\tif v != 3 {\n" + stepsOf(goDrop, goMake) + "\t}"),
		"two databases":                goOpen("\tif v != 3 {\n"+step+"\t}", "\nfunc OpenOther(db *sql.DB) error {\n\tvar v int\n\tif err := db.QueryRow(\"PRAGMA user_version\").Scan(&v); err != nil {\n\t\treturn err\n\t}\n\tif v != 3 {\n"+stepsOf("DROP TABLE IF EXISTS o; CREATE TABLE o (id INTEGER)", goSet)+"\t}\n\treturn nil\n}\n"),
		"a list for an empty one":      goOpen(stepsOf(goKeep) + "\tif v == 0 {\n" + goList + stepsOf(goSet) + "\t}"),
		"a list if something is":       goOpen(stepsOf(goKeep) + "\tif has(db, \"a\", \"id\") {\n" + goList + "\t}"),
		"a list that cannot run twice": goOpen(stepsOf(goKeep) + strings.Replace(goList, "\t\t\tif has(db, c.t, c.n) {\n\t\t\t\tcontinue\n\t\t\t}\n", "", 1)),
		"a list nobody runs":           goOpen(stepsOf(goKeep), "\nfunc add(db *sql.DB) error {\n"+goList+"\treturn nil\n}\n\nfunc maybe(db *sql.DB) error {\n\tif has(db, \"a\", \"id\") {\n\t\treturn add(db)\n\t}\n\treturn nil\n}\n"),
	} {
		for _, edit := range []Edit{add, rename} {
			_, err := propose(t, files{"s/s.go": src}, edit)
			var at *Place
			if r := (*Refusal)(nil); errors.As(err, &r) {
				at = r.At
			}
			if codeOf(err) != RefuseNoUpgradePath || at == nil {
				t.Errorf("%s, %s: %v", name, edit.Kind, err)
			}
		}
	}
}

func openFile(t *testing.T, file string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func execFile(t *testing.T, file string, statements ...string) {
	t.Helper()
	db := openFile(t, file)
	defer func() { _ = db.Close() }()
	for _, s := range statements {
		if _, err := db.Exec(s); err != nil {
			t.Errorf("SQLite refuses %q: %v", s, err)
		}
	}
}

func shapeOfFile(t *testing.T, file string, noIndexes bool) string {
	t.Helper()
	db := openFile(t, file)
	defer func() { _ = db.Close() }()
	return sortedShape(t, db, noIndexes)
}

func countFile(t *testing.T, file, query string) int64 {
	t.Helper()
	db := openFile(t, file)
	defer func() { _ = db.Close() }()
	return rows(t, db, query)[0][0].(int64)
}
