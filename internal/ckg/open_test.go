package ckg

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The database is a cache of what is in the tree. One that cannot be read
// used to keep the whole core from starting.

func openIndexed(t *testing.T, db, root string) (*Store, string) {
	t.Helper()
	store, note, err := OpenOrRebuild(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	update(t, NewOrchestrator(store, root))
	if !hasSymbol(t, store, "f") {
		t.Fatal("the graph was not rebuilt")
	}
	return store, note
}

func databaseOfVersion(t *testing.T, path string, version int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf("CREATE TABLE t (x); PRAGMA user_version = %d", version)); err != nil {
		t.Fatal(err)
	}
}

// Two versions of Orchestra on one project: the older one set the newer one's
// graph aside at every start, with the embeddings in it that were paid for,
// and on Linux from under the newer one while it ran.
func TestOpenOrRebuild_LeavesTheGraphOfANewerVersionWhereItIs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.py": "def f(): pass\n"})
	for name, more := range map[string]func(t *testing.T, path string){
		"whole": func(*testing.T, string) {},
		"found damaged": func(t *testing.T, path string) {
			if err := os.WriteFile(damageMark(path), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"cut short": func(t *testing.T, path string) {
			if err := os.Truncate(path, 5000); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "ckg.db")
			databaseOfVersion(t, db, 99)
			more(t, db)
			was, err := os.ReadFile(db)
			if err != nil {
				t.Fatal(err)
			}
			beside := func() (names []string) {
				entries, _ := os.ReadDir(filepath.Dir(db))
				for _, e := range entries {
					names = append(names, e.Name())
				}
				return names
			}
			before := beside()

			store, note := openIndexed(t, db, root)
			if !strings.Contains(note, "newer version") || !strings.Contains(note, besideNewer) {
				t.Errorf("the note does not say which graph is used: %q", note)
			}
			_ = store.Close()
			if now, err := os.ReadFile(db); err != nil || !bytes.Equal(now, was) {
				t.Errorf("the newer graph was touched: %v", err)
			}
			if got, want := beside(), append(before, besideNewer); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
				t.Errorf("beside the graph: %q, want %q", got, want)
			}

			// The next start goes on with the graph it made.
			store, note, err = OpenOrRebuild(db)
			if err != nil || !strings.Contains(note, besideNewer) {
				t.Fatalf("second start: note %q, %v", note, err)
			}
			defer store.Close()
			if !hasSymbol(t, store, "f") {
				t.Error("the graph is made anew at every start")
			}
			if store.Path() != filepath.Join(filepath.Dir(db), besideNewer) {
				t.Errorf("Path = %s", store.Path())
			}
		})
	}
}

func TestOpenOrRebuild_SetsAsideWhatItCannotUse(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.py": "def f(): pass\n"})
	for name, spoil := range map[string]func(t *testing.T, path string){
		"not a database": func(t *testing.T, path string) {
			if err := os.WriteFile(path, bytes.Repeat([]byte("not a database "), 1000), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"cut short": func(t *testing.T, path string) {
			databaseOfVersion(t, path, schemaVersion)
			if err := os.Truncate(path, 3000); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "ckg.db")
			spoil(t, db)
			was, err := os.ReadFile(db)
			if err != nil {
				t.Fatal(err)
			}
			_, note := openIndexed(t, db, root)
			if !strings.Contains(note, "ckg.db.bad") {
				t.Errorf("the note does not say where the old file went: %q", note)
			}
			// The header may differ: opening a database sets its journal mode.
			if kept, err := os.ReadFile(db + ".bad"); err != nil || len(kept) != len(was) || !bytes.Equal(kept[100:], was[100:]) {
				t.Errorf("the old file is not kept as it was: %v", err)
			}
		})
	}
}

func TestOpenOrRebuild_KeepsOneAndLeavesAGoodOneAlone(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.py": "def f(): pass\n"})
	db := filepath.Join(t.TempDir(), "ckg.db")
	for _, content := range []string{"first", "second"} {
		content = strings.Repeat(content+" ", 1000)
		// A write-ahead log left beside the bad file must not be taken for the
		// new one's.
		for _, p := range []string{db, db + "-wal"} {
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		store, _ := openIndexed(t, db, root)
		_ = store.Close()
		if kept, _ := os.ReadFile(db + ".bad"); string(kept) != content {
			t.Fatalf("set aside: %.20q, want %.20q", kept, content)
		}
	}
	names := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Dir(db))
	for _, e := range entries {
		names[e.Name()] = true
	}
	if len(names) != 2 || !names["ckg.db"] || !names["ckg.db.bad"] {
		t.Errorf("beside the graph: %v", names)
	}

	store, note, err := OpenOrRebuild(db)
	if err != nil || note != "" {
		t.Fatalf("a good graph: note %q, %v", note, err)
	}
	defer store.Close()
	if !hasSymbol(t, store, "f") {
		t.Fatal("a good graph is made anew")
	}
}

// What is wrong with the disk or with another process is not wrong with the
// database: nothing is moved.
func TestOpenOrRebuild_MovesNothingItOnlyCannotReach(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "ckg.db")
	if err := os.Mkdir(db, 0o755); err != nil {
		t.Fatal(err)
	}
	if store, _, err := OpenOrRebuild(db); err == nil {
		_ = store.Close()
		t.Fatal("a directory opened as a database")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("moved: %v", entries)
	}

	held := filepath.Join(t.TempDir(), "ckg.db")
	other, err := sql.Open("sqlite", held)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.SetMaxOpenConns(1)
	if _, err := other.Exec("CREATE TABLE x (y); BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	second, err := sql.Open("sqlite", held)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := second.Exec("INSERT INTO x VALUES (1)"); err == nil || unusable(err) {
		t.Fatalf("a database in use counts as unusable: %v", err)
	}
}

// Damage further in is found by the pass that runs into it. The database is
// open then; the next start makes it anew.
func TestOpenOrRebuild_AfterAPassFoundDamage(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.py": "def f(): pass\n"})
	db := filepath.Join(t.TempDir(), "ckg.db")
	store, _ := openIndexed(t, db, root)
	var page, size int64
	if err := store.db.QueryRow(`SELECT rootpage, (SELECT page_size FROM pragma_page_size) FROM sqlite_master WHERE name = 'nodes'`).Scan(&page, &size); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	f, err := os.OpenFile(db, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(bytes.Repeat([]byte{0xAA}, int(size)), (page-1)*size)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}

	store, note, err := OpenOrRebuild(db)
	if err != nil || note != "" {
		t.Fatalf("the damage is not where a start looks: note %q, %v", note, err)
	}
	writeTree(t, root, map[string]string{"a.py": "def f(): pass\ndef g(): f()\n"})
	err = NewOrchestrator(store, root).UpdateGraph(context.Background())
	_ = store.Close()
	if err == nil {
		t.Fatal("the pass went through a damaged database")
	}

	if _, note := openIndexed(t, db, root); !strings.Contains(note, "damaged") {
		t.Errorf("nothing says the graph was made anew: %q", note)
	}
	if store, note, err := OpenOrRebuild(db); err != nil || note != "" {
		t.Errorf("made anew twice: note %q, %v", note, err)
	} else {
		_ = store.Close()
	}
}

// A project's folder may be called anything the file system allows.
func TestOpenOrRebuild_InAFolderWithAnyName(t *testing.T) {
	for _, name := range []string{"C# tools", "100%25 done", "a b&c=d"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		db := filepath.Join(dir, "ckg.db")
		store, _, err := OpenOrRebuild(db)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_ = store.Close()
		if _, err := os.Stat(db); err != nil {
			t.Errorf("the graph of %q is somewhere else: %v", name, err)
		}
	}
}

// The newer version is at work: what it did to the database is in its log, and
// the header still names the schema that was there before.
func TestOpenOrRebuild_LeavesTheGraphANewerVersionIsUpgrading(t *testing.T) {
	for _, marked := range []bool{false, true} {
		db := filepath.Join(t.TempDir(), "ckg.db")
		databaseOfVersion(t, db, schemaVersion)
		newer, err := sql.Open("sqlite", db)
		if err != nil {
			t.Fatal(err)
		}
		defer newer.Close()
		newer.SetMaxOpenConns(1)
		if _, err := newer.Exec("PRAGMA journal_mode = WAL; PRAGMA wal_autocheckpoint = 0; PRAGMA user_version = 99"); err != nil {
			t.Fatal(err)
		}
		if newerHeader(db) {
			t.Fatal("the version is in the header already: this tests nothing")
		}
		if marked {
			if err := os.WriteFile(damageMark(db), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		store, note, err := OpenOrRebuild(db)
		if err != nil || !strings.Contains(note, besideNewer) {
			t.Fatalf("marked %v: note %q, %v", marked, note, err)
		}
		_ = store.Close()
		if _, err := os.Stat(db + ".bad"); err == nil {
			t.Errorf("marked %v: set aside from under the version that uses it", marked)
		}
	}
}

// besideNewer is where the graph is made when there is a newer version's.
var besideNewer = fmt.Sprintf("ckg.v%d.db", schemaVersion)
