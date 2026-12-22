package ckg

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// packageImports is what the graph says a package imports.
func packageImports(t *testing.T, ctx context.Context, s *Store, pkg string) []string {
	t.Helper()
	rows, err := s.q(ctx).QueryContext(ctx, `
		SELECT e.target_fqn FROM edges e JOIN nodes n ON n.id = e.source_id
		WHERE n.fqn = ? AND n.kind = 'package' AND e.relation = 'imports' ORDER BY e.target_fqn`, pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			t.Fatal(err)
		}
		out = append(out, target)
	}
	return out
}

func wantImports(t *testing.T, ctx context.Context, s *Store, when string, want ...string) {
	t.Helper()
	if got := packageImports(t, ctx, s, "ex.com/m/p"); !slices.Equal(got, want) {
		t.Fatalf("%s: package p imports %v, want %v", when, got, want)
	}
}

func twoFilePackage(t *testing.T) (string, *Store, *Orchestrator) {
	return indexTree(t, map[string]string{
		"go.mod":   "module ex.com/m\n",
		"a/a.go":   "package a\n\nfunc A() {}\n",
		"b/b.go":   "package b\n\nfunc B() {}\n",
		"p/one.go": "package p\n\nimport \"ex.com/m/a\"\n\nfunc One() { a.A() }\n",
		"p/two.go": "package p\n\nimport \"ex.com/m/b\"\n\nfunc Two() { b.B() }\n",
		"q/q.go":   "package q\n\nimport \"ex.com/m/p\"\n\nfunc Q() { p.One() }\n",
	})
}

// A package is one node, whichever of its files was saved last holds it, and
// its imports hang on it. Saving that file again deleted the node, and with it
// what the package's other files import.
func TestPackageImports_AreThoseOfAllItsFiles(t *testing.T) {
	bg := context.Background()
	root, store, orch := twoFilePackage(t)
	a, b := "ex.com/m/a", "ex.com/m/b"
	wantImports(t, bg, store, "a fresh index", a, b)

	writeTree(t, root, map[string]string{"p/two.go": "package p\n\nimport \"ex.com/m/b\"\n\nfunc Two() { b.B(); b.B() }\n"})
	update(t, orch)
	wantImports(t, bg, store, "two.go saved again", a, b)

	writeTree(t, root, map[string]string{"p/one.go": "package p\n\nimport \"ex.com/m/a\"\n\nfunc One() { a.A(); a.A() }\n"})
	update(t, orch)
	wantImports(t, bg, store, "one.go saved again", a, b)

	// An import goes with the last file that has it, not before.
	writeTree(t, root, map[string]string{"p/two.go": "package p\n\nimport \"ex.com/m/a\"\n\nfunc Two() { a.A() }\n"})
	update(t, orch)
	wantImports(t, bg, store, "two.go imports a instead of b", a)
	writeTree(t, root, map[string]string{"p/one.go": "package p\n\nfunc One() {}\n"})
	update(t, orch)
	wantImports(t, bg, store, "one.go no longer imports a", a)
	writeTree(t, root, map[string]string{"p/two.go": "package p\n\nfunc Two() {}\n"})
	update(t, orch)
	wantImports(t, bg, store, "nobody imports a")
}

func TestPackageImports_OutliveTheFileThatHeldTheNode(t *testing.T) {
	bg := context.Background()
	for _, gone := range []string{"p/one.go", "p/two.go"} {
		t.Run(gone, func(t *testing.T) {
			root, store, orch := twoFilePackage(t)
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(gone))); err != nil {
				t.Fatal(err)
			}
			update(t, orch)
			left := map[string]string{"p/one.go": "ex.com/m/b", "p/two.go": "ex.com/m/a"}[gone]
			wantImports(t, bg, store, gone+" removed", left)
			importers, err := NewProvider(store, root).Importers(bg, "ex.com/m/p")
			if err != nil || len(importers) != 1 {
				t.Fatalf("the package is imported by %v (%v), want q alone", importers, err)
			}
			var linked int
			if err := store.db.QueryRow(`SELECT COUNT(*) FROM edges WHERE target_fqn = 'ex.com/m/p' AND target_id IS NOT NULL`).Scan(&linked); err != nil || linked != 1 {
				t.Fatalf("q's import of the package points at nothing (%d, %v)", linked, err)
			}
		})
	}
}

// The same for a turn's staged version of either file.
func TestPackageImports_UnderAStagedFile(t *testing.T) {
	_, store, orch := twoFilePackage(t)
	a, b, c := "ex.com/m/a", "ex.com/m/b", "ex.com/m/c"
	for path, want := range map[string][]string{"p/one.go": {b, c}, "p/two.go": {a, c}, "p/new.go": {a, b, c}} {
		t.Run(path, func(t *testing.T) {
			ctx, release, err := orch.OverlayContext(context.Background(),
				[]StagedFile{{Path: path, Content: []byte("package p\n\nimport \"ex.com/m/c\"\n\nfunc Staged() { c.C() }\n")}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			// Released before anything can fail: the overlay holds the store's
			// one connection.
			got := packageImports(t, ctx, store, "ex.com/m/p")
			release()
			if !slices.Equal(got, want) {
				t.Errorf("%s staged: package p imports %v, want %v", path, got, want)
			}
			wantImports(t, context.Background(), store, "the overlay gone", a, b)
		})
	}
}
