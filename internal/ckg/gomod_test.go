package ckg

import (
	"context"
	"path/filepath"
	"testing"
)

// callTarget is where the graph has src's call to a symbol of that name go:
// the callee's FQN, "" when the edge points at no node.
func callTarget(t *testing.T, s *Store, src, name string) (fqn string, external bool) {
	t.Helper()
	rows, err := s.db.Query(`
		SELECT COALESCE(tgt.fqn, ''), e.is_external FROM edges e
		JOIN nodes src ON src.id = e.source_id
		LEFT JOIN nodes tgt ON tgt.id = e.target_id
		WHERE e.relation = 'calls' AND src.short_name = ?
		  AND (e.target_fqn = ? OR e.target_fqn LIKE '%.' || ? OR e.target_fqn LIKE '%:' || ?)`, src, name, name, name)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
		if err := rows.Scan(&fqn, &external); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d call edges from %s to %s, want 1\n%s", n, src, name, dumpEdges(t, s))
	}
	return fqn, external
}

func indexTree(t *testing.T, files map[string]string) (string, *Store, *Orchestrator) {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	orch := NewOrchestrator(store, root)
	update(t, orch)
	return root, store, orch
}

// Seen live: a repository whose Go module is a subdirectory had 5 of its 537
// calls between packages linked. The file's own symbols were named by their
// directory, the calls to them by their import path.
func TestUpdateGraph_AModuleBelowTheRootLinksItsPackages(t *testing.T) {
	root, store, orch := indexTree(t, map[string]string{
		"web/package.json":        "{}",
		"svc/go.mod":              "module example.com/svc // the backend\n\ngo 1.22\n",
		"svc/cmd/main.go":         "package main\n\nimport \"example.com/svc/internal/api\"\n\nfunc main() { api.Serve() }\n",
		"svc/internal/api/api.go": "package api\n\nfunc Serve() {}\n",
	})
	if got, _ := callTarget(t, store, "main", "Serve"); got != "example.com/svc/internal/api.Serve" {
		t.Fatalf("main calls %q\n%s", got, dumpEdges(t, store))
	}
	importers, err := NewProvider(store, root).Importers(context.Background(), "example.com/svc/internal/api")
	if err != nil || len(importers) != 1 {
		t.Fatalf("importers = %v, %v", importers, err)
	}

	// A staged file belongs to the same module as the one on disk.
	staged := []StagedFile{{Path: "svc/internal/api/more.go", Content: []byte("package api\n\nfunc Added() { Serve() }\n")}}
	ctx, release, err := orch.OverlayContext(context.Background(), staged, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var target int64
	if err := store.q(ctx).QueryRowContext(ctx, `
		SELECT COALESCE(e.target_id, 0) FROM edges e JOIN nodes n ON n.id = e.source_id
		WHERE n.fqn = 'example.com/svc/internal/api.Added' AND e.relation = 'calls'`).Scan(&target); err != nil || target == 0 {
		t.Fatalf("the staged file's call to its own package: target %d, %v", target, err)
	}
}

// go.work holds modules side by side. Their names need no dot, and a name
// without one looked like the standard library's.
func TestUpdateGraph_ModulesOfAWorkspaceLinkToEachOther(t *testing.T) {
	for _, dirs := range [][2]string{{"a", "b"}, {"b", "a"}} { // indexed in path order
		caller, callee := dirs[0], dirs[1]
		t.Run("the caller in "+caller, func(t *testing.T) {
			_, store, _ := indexTree(t, map[string]string{
				"go.work":                "go 1.22\n\nuse (\n\t./a\n\t./b\n)\n",
				caller + "/go.mod":       "module app\n",
				caller + "/main.go":      "package main\n\nimport \"shared/text\"\n\nfunc main() { text.Trim() }\n",
				callee + "/go.mod":       "module shared\n",
				callee + "/text/text.go": "package text\n\nfunc Trim() {}\n",
			})
			got, external := callTarget(t, store, "main", "Trim")
			if got != "shared/text.Trim" || external {
				t.Fatalf("main calls %q (external %v), want shared/text.Trim\n%s", got, external, dumpEdges(t, store))
			}
		})
	}
}

// A project made from scratch gets its go.mod after its first files as often
// as before them, and the files do not change when it comes.
func TestUpdateGraph_AGoModThatAppearsRenamesTheSymbols(t *testing.T) {
	for _, watched := range []bool{false, true} {
		t.Run(map[bool]string{false: "by a walk", true: "by the feed"}[watched], func(t *testing.T) {
			root, store, orch := indexTree(t, map[string]string{
				"main.go":    "package main\n\nimport \"example.com/new/api\"\n\nfunc main() { api.Serve() }\n",
				"api/api.go": "package api\n\nfunc Serve() {}\n",
			})
			writeTree(t, root, map[string]string{"go.mod": "module example.com/new\n"})
			if watched {
				store.SetChangeFeed(&listFeed{pending: []string{"go.mod"}})
			}
			update(t, orch)
			if got, _ := callTarget(t, store, "main", "Serve"); got != "example.com/new/api.Serve" {
				t.Fatalf("main calls %q\n%s", got, dumpEdges(t, store))
			}
			update(t, orch)
			if st := store.LastRefresh(); st.Parsed != 0 {
				t.Fatalf("a pass on the unchanged tree parsed %d files", st.Parsed)
			}
		})
	}
}
