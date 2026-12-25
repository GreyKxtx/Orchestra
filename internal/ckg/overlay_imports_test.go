package ckg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// underOverlay runs read with the staged files in place of the disk's and
// releases the overlay before anything can fail: it holds the one connection.
func underOverlay(t *testing.T, orch *Orchestrator, files []StagedFile, read func(ctx context.Context) error) {
	t.Helper()
	ctx, release, err := orch.OverlayContext(context.Background(), files, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = read(ctx)
	release()
	if err != nil {
		t.Fatal(err)
	}
}

// linksUnder says where the imports lead with files staged, as linksOf does
// for the disk.
func linksUnder(t *testing.T, orch *Orchestrator, files ...StagedFile) map[string]string {
	t.Helper()
	out := map[string]string{}
	underOverlay(t, orch, files, func(ctx context.Context) error {
		links, err := orch.ImportLinks(ctx)
		for _, l := range links {
			out[l.File+" "+l.Raw] = string(l.State)
			if l.State == ImportLinked {
				out[l.File+" "+l.Raw] = l.Target
			}
		}
		return err
	})
	return out
}

func polyglotTree(t *testing.T) (string, *Store, *Orchestrator) {
	return indexTree(t, map[string]string{
		"go.mod":         "module ex.com/m\n",
		"a/a.go":         "package a\n\nimport \"ex.com/m/b\"\n\nfunc A() { b.B() }\n",
		"b/b.go":         "package b\n\nfunc B() {}\n",
		"web/one.ts":     "import { two } from './two'\nexport const one = two\n",
		"web/two.ts":     "export const two = 2\n",
		"py/first.py":    "from .second import f\n",
		"py/second.py":   "def f(): pass\n",
		"py/third.py":    "def g(): pass\n",
		"web/three.ts":   "export const three = 3\n",
		"c/c.go":         "package c\n\nfunc C() {}\n",
		"py/__init__.py": "",
	})
}

func TestOverlay_ImportLinksSeeStagedImport(t *testing.T) {
	_, _, orch := polyglotTree(t)
	got := linksUnder(t, orch,
		StagedFile{Path: "a/a.go", Content: []byte("package a\n\nimport (\n\t\"ex.com/m/b\"\n\t\"ex.com/m/c\"\n)\n\nfunc A() { b.B(); c.C() }\n")},
		StagedFile{Path: "web/one.ts", Content: []byte("import { two } from './two'\nimport { three } from './three'\nexport const one = two + three\n")},
		StagedFile{Path: "py/first.py", Content: []byte("from .second import f\nfrom .third import g\n")})
	checkLinks(t, got, map[string]string{
		"a/a.go ex.com/m/b": "b", "a/a.go ex.com/m/c": "c",
		"web/one.ts ./two": "web/two.ts", "web/one.ts ./three": "web/three.ts",
		"py/first.py .second": "py/second.py", "py/first.py .third": "py/third.py",
	})
}

func TestOverlay_ImportLinksDropRemovedImport(t *testing.T) {
	_, _, orch := polyglotTree(t)
	got := linksUnder(t, orch,
		StagedFile{Path: "a/a.go", Content: []byte("package a\n\nfunc A() {}\n")},
		StagedFile{Path: "web/one.ts", Content: []byte("export const one = 1\n")},
		StagedFile{Path: "py/first.py", Content: []byte("x = 1\n")})
	checkLinks(t, got, map[string]string{})
}

func TestOverlay_ANewPackageIsImportable(t *testing.T) {
	_, _, orch := polyglotTree(t)
	got := linksUnder(t, orch,
		StagedFile{Path: "fresh/inner/x.go", Content: []byte("package inner\n\nfunc X() {}\n")},
		StagedFile{Path: "a/a.go", Content: []byte("package a\n\nimport \"ex.com/m/fresh/inner\"\n\nfunc A() { inner.X() }\n")})
	if got["a/a.go ex.com/m/fresh/inner"] != "fresh/inner" {
		t.Fatalf("the new package is not where its import leads: %v", got)
	}
	if left := linksUnder(t, orch, StagedFile{Path: "b/b.go", Content: []byte("package b\n")}); left["a/a.go ex.com/m/b"] != "b" {
		t.Fatalf("a package whose only file is staged cannot be imported: %v", left)
	}
}

func TestOverlay_GoneFileIsNotInAnyAnswer(t *testing.T) {
	for _, gone := range []string{"p/one.go", "p/two.go"} { // the package's node is held by one of them
		t.Run(gone, func(t *testing.T) {
			_, store, orch := indexTree(t, map[string]string{
				"go.mod":   "module ex.com/m\n",
				"a/a.go":   "package a\n\nfunc A() {}\n",
				"b/b.go":   "package b\n\nfunc B() {}\n",
				"p/one.go": "package p\n\nimport \"ex.com/m/a\"\n\nfunc One() { a.A() }\n",
				"p/two.go": "package p\n\nimport \"ex.com/m/b\"\n\nfunc Two() { b.B() }\n",
				"q/q.go":   "package q\n\nimport \"ex.com/m/p\"\n\nfunc Q() { p.One(); p.Two() }\n",
				"solo.py":  "import q\n",
			})
			left, imported := "p/two.go", "ex.com/m/b"
			if gone == "p/two.go" {
				left, imported = "p/one.go", "ex.com/m/a"
			}
			var files, funcs, pkg, importers []string
			var links []ImportLink
			var langs map[string]int
			underOverlay(t, orch, []StagedFile{{Path: gone, Gone: true}, {Path: "solo.py", Gone: true}}, func(ctx context.Context) error {
				pf, err := orch.ProjectFiles(ctx)
				if err != nil {
					return err
				}
				for _, f := range pf {
					files = append(files, f.Path)
				}
				fn, err := orch.Functions(ctx, 0)
				if err != nil {
					return err
				}
				for _, f := range fn {
					funcs = append(funcs, f.File)
				}
				if links, err = orch.ImportLinks(ctx); err != nil {
					return err
				}
				if langs, err = orch.Languages(ctx); err != nil {
					return err
				}
				pkg = packageImports(t, ctx, store, "ex.com/m/p")
				importers, err = NewProvider(store, "").Importers(ctx, "ex.com/m/p")
				return err
			})
			if slices.Contains(files, gone) || slices.Contains(files, "solo.py") || !slices.Contains(files, left) {
				t.Errorf("files: %v", files)
			}
			if slices.Contains(funcs, gone) || !slices.Contains(funcs, left) {
				t.Errorf("functions are in %v", funcs)
			}
			if !reflect.DeepEqual(langs, map[string]int{"go": 4}) {
				t.Errorf("languages: %v", langs)
			}
			toP := false
			for _, l := range links {
				if l.File == gone || l.File == "solo.py" {
					t.Errorf("an import of a file that is gone: %+v", l)
				}
				toP = toP || l.File == "q/q.go" && l.State == ImportLinked && l.Target == "p"
			}
			if !toP {
				t.Errorf("what is left of the package is not imported: %+v", links)
			}
			if !slices.Equal(pkg, []string{imported}) {
				t.Errorf("the package imports %v, want what %s does", pkg, left)
			}
			if !slices.Equal(importers, []string{"ex.com/m/q"}) {
				t.Errorf("the package is imported by %v", importers)
			}
		})
	}
}

// The last file of a package takes it along.
func TestOverlay_APackageWithoutFilesIsGone(t *testing.T) {
	_, store, orch := polyglotTree(t)
	got := linksUnder(t, orch, StagedFile{Path: "b/b.go", Gone: true})
	if got["a/a.go ex.com/m/b"] != string(ImportUnresolved) {
		t.Errorf("an import of the package that is gone: %v", got)
	}
	underOverlay(t, orch, []StagedFile{{Path: "b/b.go", Gone: true}}, func(ctx context.Context) error {
		n, err := store.getNodeByFQN(ctx, "ex.com/m/b")
		if n != nil {
			t.Errorf("its node is still there: %+v", n)
		}
		return err
	})
}

// A file that moves to another package leaves the one it was in to the others.
func TestOverlay_AFileThatChangesItsPackage(t *testing.T) {
	_, store, orch := indexTree(t, map[string]string{
		"One.java": "package x;\nimport u.A;\nclass One {}\n",
		"Two.java": "package x;\nimport u.B;\nclass Two {}\n",
	})
	for _, moved := range []string{"One", "Two"} {
		var x, y []string
		underOverlay(t, orch, []StagedFile{{Path: moved + ".java", Content: []byte("package y;\nimport u.C;\nclass " + moved + " {}\n")}}, func(ctx context.Context) error {
			x, y = packageImports(t, ctx, store, "x"), packageImports(t, ctx, store, "y")
			return nil
		})
		want := map[string]string{"One": "u.B", "Two": "u.A"}[moved]
		if !slices.Equal(x, []string{want}) || !slices.Equal(y, []string{"u.C"}) {
			t.Errorf("%s moved: x imports %v, want %s; y imports %v", moved, x, want, y)
		}
	}
}

// Only a settings file is staged, and the imports are read by it.
func TestOverlay_StagedAliasInTsconfig(t *testing.T) {
	root, _, orch := indexTree(t, map[string]string{
		"src/main.ts":       "import { x } from '@app/x'\nimport { y } from 'ours'\n",
		"src/lib/x.ts":      "export const x = 1\n",
		"pkg/index.ts":      "export const y = 1\n",
		"tsconfig.json":     "{}",
		"tsconfig.old.json": `{"compilerOptions":{"paths":{"@app/*":["./src/lib/*"]}}}`,
	})
	alias := []byte("\xef\xbb\xbf" + `{"compilerOptions":{"paths":{"@app/*":["./src/lib/*"]}}}`)
	got := linksUnder(t, orch, StagedFile{Path: "tsconfig.json", Content: alias}, StagedFile{Path: "pkg/package.json", Content: []byte(`{"name":"ours"}`)})
	checkLinks(t, got, map[string]string{"src/main.ts @app/x": "src/lib/x.ts", "src/main.ts ours": "pkg/index.ts"})
	got = linksUnder(t, orch, StagedFile{Path: "tsconfig.json", Content: []byte(`{"extends":"./tsconfig.old.json"}`)})
	checkLinks(t, got, map[string]string{"src/main.ts @app/x": "src/lib/x.ts", "src/main.ts ours": "external"})

	// And one that is gone is not read from the disk.
	writeTree(t, root, map[string]string{"tsconfig.json": string(alias), "pkg/package.json": `{"name":"ours"}`})
	got = linksUnder(t, orch, StagedFile{Path: "tsconfig.json", Gone: true}, StagedFile{Path: "pkg/package.json", Gone: true})
	checkLinks(t, got, map[string]string{"src/main.ts @app/x": "external", "src/main.ts ours": "external"})
}

// A staged go.mod names the staged files by its module; one that is gone
// leaves them to the module above.
func TestOverlay_StagedGoMod(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":        "module ex.com/m\n",
		"inner/go.mod":  "module ex.com/inner\n",
		"inner/x/x.go":  "package x\n",
		"inner/x/x2.go": "package x\n",
	})
	module := func(files ...StagedFile) (got string) {
		files = append(files, StagedFile{Path: "inner/x/x.go", Content: []byte("package x\n\nfunc X() {}\n")})
		underOverlay(t, orch, files, func(ctx context.Context) error {
			pf, err := orch.ProjectFiles(ctx)
			for _, f := range pf {
				if f.Path == "inner/x/x.go" {
					got = f.Module
				}
			}
			return err
		})
		return got
	}
	if got := module(StagedFile{Path: "inner/go.mod", Content: []byte("module ex.com/renamed\n")}); got != "ex.com/renamed" {
		t.Errorf("under a renamed module the file is in %q", got)
	}
	if got := module(StagedFile{Path: "inner/go.mod", Gone: true}); got != "ex.com/m" {
		t.Errorf("without its own go.mod the file is in %q", got)
	}
}

func TestOverlay_FolderLinksOfAStagedCycle(t *testing.T) {
	_, _, orch := polyglotTree(t)
	back := FolderLink{Source: "b", Target: "a", Weight: 1}
	there := FolderLink{Source: "a", Target: "b", Weight: 1}
	var links []FolderLink
	underOverlay(t, orch, []StagedFile{{Path: "b/b.go", Content: []byte("package b\n\nimport \"ex.com/m/a\"\n\nfunc B() { a.A() }\n")}}, func(ctx context.Context) (err error) {
		links, err = orch.FolderLinks(ctx)
		return err
	})
	if !slices.Contains(links, back) || !slices.Contains(links, there) {
		t.Errorf("the staged cycle is not in the links: %v", links)
	}
	links, err := orch.FolderLinks(context.Background())
	if err != nil || slices.Contains(links, back) || !slices.Contains(links, there) {
		t.Errorf("the disk's links after the overlay: %v, %v", links, err)
	}
}

// What would not be the graph's on disk is not under an overlay either.
func TestOverlay_IgnoredAndOversizedFilesStayOut(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{".gitignore": "gen/\n", "a.py": "x = 1\n", "big.py": "x = 1\n"})
	store := newTestStore(t)
	orch := NewOrchestratorWithIgnores(store, root, []string{"fixtures"})
	update(t, orch)
	big := append([]byte("x = '"), slices.Repeat([]byte("a"), maxFileBytes)...)
	var paths []string
	underOverlay(t, orch, []StagedFile{
		{Path: "gen/g.py", Content: []byte("y = 1\n")}, {Path: "fixtures/f.py", Content: []byte("y = 1\n")},
		{Path: "big.py", Content: append(big, "'\n"...)}, {Path: "new.py", Content: []byte("y = 1\n")},
	}, func(ctx context.Context) error {
		pf, err := orch.ProjectFiles(ctx)
		for _, f := range pf {
			paths = append(paths, f.Path)
		}
		return err
	})
	if !slices.Equal(paths, []string{"a.py", "new.py"}) {
		t.Errorf("files: %v", paths)
	}
}

// The staged file's row says what the graph will say of it once it is written.
func TestOverlay_AStagedFilesRowIsTheOneItWillHave(t *testing.T) {
	root, store, orch := polyglotTree(t)
	src := "package a\n\nimport \"ex.com/m/c\"\n\nfunc A() { c.C() }\n"
	row := func(ctx context.Context) (out string) {
		var hash, pkg string
		var linked, size int
		if err := store.q(ctx).QueryRowContext(ctx, `SELECT hash, package_fqn, linked, size FROM files WHERE path = 'a/a.go'`).Scan(&hash, &pkg, &linked, &size); err != nil {
			t.Error(err)
		}
		return fmt.Sprint(hash, pkg, linked, size)
	}
	var staged string
	underOverlay(t, orch, []StagedFile{{Path: "a/a.go", Content: []byte(src)}}, func(ctx context.Context) error {
		staged = row(ctx)
		return nil
	})
	writeTree(t, root, map[string]string{"a/a.go": src})
	update(t, orch)
	if written := row(context.Background()); staged != written {
		t.Errorf("staged %s\nwritten %s", staged, written)
	}
}

// A column a table gains has to be in the view that stands for it.
func TestOverlay_ViewsHaveEveryColumnOfTheirTables(t *testing.T) {
	store, orch, _ := stagedTree(t)
	columns := func(ctx context.Context, schema, name string) (out []string) {
		rows, err := store.q(ctx).QueryContext(ctx, "PRAGMA "+schema+".table_info("+name+")")
		if err != nil {
			t.Error(err)
			return nil
		}
		defer rows.Close()
		for rows.Next() {
			var cid, notNull, pk int
			var column, typ string
			var dflt any
			if err := rows.Scan(&cid, &column, &typ, &notNull, &dflt, &pk); err != nil {
				t.Error(err)
			}
			out = append(out, column)
		}
		return out
	}
	underOverlay(t, orch, []StagedFile{{Path: "a.go", Content: []byte("package app\n")}}, func(ctx context.Context) error {
		for _, table := range []string{"files", "nodes", "edges", "imports", "file_imports"} {
			want, got := columns(ctx, "main", table), columns(ctx, "temp", table)
			if len(want) == 0 || !slices.Equal(got, want) {
				t.Errorf("%s: the table has %v, the view %v", table, want, got)
			}
		}
		return nil
	})
}

// An overlay taken under another would wait for ever for the connection.
func TestOverlay_InsideAnotherIsRefused(t *testing.T) {
	_, orch, _ := stagedTree(t)
	files := []StagedFile{{Path: "a.go", Content: []byte("package app\n")}}
	underOverlay(t, orch, files, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, release, err := orch.OverlayContext(ctx, files, nil)
		release()
		if err == nil || ctx.Err() != nil {
			t.Errorf("err = %v after waiting: %v", err, ctx.Err())
		}
		return nil
	})
}

// Facts under an overlay, refreshes with something to write and explores, all
// at once: the overlay holds the store's one connection, and each of the
// others wants it or the lock before it.
func TestOverlay_FactsBesideRefreshAndExplore(t *testing.T) {
	root, store, orch := polyglotTree(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	store.SetChangeFeed(w)

	const rounds = 50
	jobs := map[string]func(i int) error{
		"facts": func(i int) error {
			octx, release, err := orch.OverlayContext(ctx, []StagedFile{
				{Path: "b/b.go", Content: []byte("package b\n\nimport \"ex.com/m/a\"\n\nfunc B() { a.A() }\n")}, {Path: "web/three.ts", Gone: true},
			}, nil)
			if err != nil {
				return err
			}
			defer release()
			links, err := orch.FolderLinks(octx)
			if err != nil {
				return err
			}
			if !slices.Contains(links, FolderLink{Source: "b", Target: "a", Weight: 1}) {
				return fmt.Errorf("round %d: no staged import in %v", i, links)
			}
			for _, read := range []func(context.Context) error{
				func(c context.Context) error { _, err := orch.ImportLinks(c); return err },
				func(c context.Context) error { _, err := orch.ProjectFiles(c); return err },
				func(c context.Context) error { _, err := orch.Functions(c, 0); return err },
				func(c context.Context) error { _, err := orch.Languages(c); return err },
				func(c context.Context) error { _, err := orch.FilesPrint(c); return err },
			} {
				if err := read(octx); err != nil {
					return err
				}
			}
			return nil
		},
		"refresh": func(i int) error {
			src := fmt.Sprintf("package c\n\nfunc C() {}\n\nfunc Round%d() { C() }\n", i)
			if err := os.WriteFile(filepath.Join(root, "c", "c.go"), []byte(src), 0o644); err != nil {
				return err
			}
			if err := orch.RefreshFile(ctx, "c/c.go"); err != nil { // writes, whatever the watcher has heard
				return err
			}
			return orch.UpdateGraph(ctx)
		},
		"explore": func(int) error {
			_, err := NewProvider(store, root).ExploreSymbol(ctx, "C")
			return err
		},
	}
	done := make(chan error, len(jobs))
	for name, job := range jobs {
		go func() {
			for i := range rounds {
				if err := job(i); err != nil {
					done <- fmt.Errorf("%s: %w", name, err)
					return
				}
			}
			done <- nil
		}()
	}
	for range jobs {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(35 * time.Second):
			t.Fatal("they wait for each other")
		}
	}
	if !hasSymbol(t, store, fmt.Sprintf("Round%d", rounds-1)) {
		t.Error("the last refresh did not land")
	}
}

// One given up while it is being filled leaves neither its views nor its
// transaction on the connection the next one gets.
func TestOverlay_CancelledWhileItIsFilledLeavesNothing(t *testing.T) {
	root, store, orch := polyglotTree(t)
	var src strings.Builder
	src.WriteString("package a\n\n")
	for i := range 300 {
		fmt.Fprintf(&src, "func F%d() { F%d() }\n", i, i/2)
	}
	files := []StagedFile{{Path: "a/a.go", Content: []byte(src.String())}}
	cut := 0
	for i := range 30 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(i)*time.Millisecond)
		_, release, err := orch.OverlayContext(ctx, files, nil)
		cancel()
		release()
		if err != nil {
			cut++
		}
		var temp int
		if err := store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_temp_master`).Scan(&temp); err != nil || temp != 0 {
			t.Fatalf("after %d ms: %d temp objects, %v", i, temp, err)
		}
		writeTree(t, root, map[string]string{"c/c.go": fmt.Sprintf("package c\n\nfunc C%d() {}\n", i)})
		update(t, orch) // begins a transaction of its own
	}
	if cut == 0 {
		t.Error("none was cut short")
	}
}

func TestFilesPrint_IgnoresTheOverlay(t *testing.T) {
	root, _, orch := polyglotTree(t)
	bg := context.Background()
	first, err := orch.FilesPrint(bg)
	if err != nil || first == "" {
		t.Fatalf("%q, %v", first, err)
	}
	underOverlay(t, orch, []StagedFile{{Path: "a/a.go", Content: []byte("package a\n")}, {Path: "b/b.go", Gone: true}}, func(ctx context.Context) error {
		under, err := orch.FilesPrint(ctx)
		if under != first {
			t.Errorf("the staged files changed the print: %s, was %s", under, first)
		}
		return err
	})
	seen := map[string]string{first: "at first"}
	for _, step := range []struct {
		what string
		do   func() error
	}{
		{"a file edited", func() error { return os.WriteFile(filepath.Join(root, "a/a.go"), []byte("package a\n"), 0o644) }},
		{"a file moved", func() error { return os.Rename(filepath.Join(root, "a/a.go"), filepath.Join(root, "a/z.go")) }},
		{"a file removed", func() error { return os.Remove(filepath.Join(root, "a/z.go")) }},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		update(t, orch)
		got, err := orch.FilesPrint(bg)
		if err != nil {
			t.Fatal(err)
		}
		if when, ok := seen[got]; ok {
			t.Errorf("%s: the print is the one %s", step.what, when)
		}
		seen[got] = step.what
	}
}
