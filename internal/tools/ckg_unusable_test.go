package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workspaceWithGraphFile(t *testing.T, folder string) (root, db string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), folder)
	if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.py"), []byte("def greet():\n    pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(root, ".orchestra", "ckg.db")
}

// The code graph is a cache: a damaged one is made anew, and the runner —
// the core — starts.
func TestNewRunner_ADamagedGraphIsMadeAnew(t *testing.T) {
	root, db := workspaceWithGraphFile(t, "project")
	if err := os.WriteFile(db, []byte(strings.Repeat("not a database ", 1000)), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRunner(root, RunnerOptions{WatchCKG: true})
	if err != nil {
		t.Fatalf("a damaged graph stops the runner: %v", err)
	}
	defer r.Close()
	got, err := r.ExploreCodebase(context.Background(), ExploreCodebaseRequest{SymbolName: "greet"})
	if err != nil || !strings.Contains(got.Content, "greet") {
		t.Fatalf("explore: %v, %v", got, err)
	}
}

// When there can be no graph, everything else works, and what needs it says
// why it has none.
func TestNewRunner_WithoutAGraph(t *testing.T) {
	root, db := workspaceWithGraphFile(t, "project")
	if err := os.Mkdir(db, 0o755); err != nil { // cannot be opened, cannot be replaced
		t.Fatal(err)
	}
	r, err := NewRunner(root, RunnerOptions{WatchCKG: true})
	if err != nil {
		t.Fatalf("no graph stops the runner: %v", err)
	}
	defer r.Close()
	ctx := context.Background()
	if done := r.WarmupCKG(ctx); done != nil {
		t.Error("a warmup of no graph")
	}
	<-r.WarmupEmbeddings(ctx, nil)
	_, err = r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "greet"})
	if err == nil || !strings.Contains(err.Error(), "code graph is not available") || !strings.Contains(err.Error(), "unable to open") {
		t.Errorf("explore does not say why: %v", err)
	}
	if got, err := r.FSRead(ctx, FSReadRequest{Path: "a.py"}); err != nil || !strings.Contains(got.Content, "greet") {
		t.Errorf("read: %+v, %v", got, err)
	}
	if got, err := r.CodeSymbols(ctx, CodeSymbolsRequest{Path: "a.py"}); err != nil {
		t.Errorf("symbols: %+v, %v", got, err)
	}
	if view, err := r.CKGIndexStatus(ctx); err != nil || view.Available {
		t.Errorf("index status: %+v, %v", view, err)
	}
	if _, ok, err := r.CKGGraph(ctx, ""); err != nil || ok {
		t.Errorf("graph: %v, %v", ok, err)
	}
	if _, ok, err := r.CKGFileOutline(ctx, "a.py"); err != nil || ok {
		t.Errorf("outline: %v, %v", ok, err)
	}
	if err := r.RebuildCKG(ctx); err == nil {
		t.Error("rebuilt no graph")
	}
	if _, err := r.RuntimeQuery(ctx, RuntimeQueryRequest{TraceID: "x"}); err == nil {
		t.Error("a trace out of no graph")
	}
	if _, err := r.MemorySearch(ctx, MemorySearchRequest{Query: "greet"}); err != nil {
		t.Errorf("memory search: %v", err)
	}
	if got := r.FetchCKGContext(ctx, "greet"); got != "" {
		t.Errorf("context: %q", got)
	}
}

// "file:…/C#/…" is a URI with a fragment: the graph of a project in such a
// folder went to a file named by what came before the "#".
func TestNewRunner_InAFolderWithAHashInItsName(t *testing.T) {
	root, db := workspaceWithGraphFile(t, "C# tools")
	r, err := NewRunner(root, RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := os.Stat(db); err != nil {
		entries, _ := os.ReadDir(filepath.Dir(root))
		t.Fatalf("the graph is not in the project's .orchestra: %v; beside the project: %v", err, entries)
	}
}
