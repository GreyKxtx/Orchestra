package ckg

import (
	"context"
	"path/filepath"
	"testing"
)

// cutLinking makes every pass of the store fail when it links the calls, once
// its files are saved, until the returned func is called. The trigger is in
// the database, so it holds after the store is opened again too.
func cutLinking(t *testing.T, store *Store) (mend func(*Store)) {
	t.Helper()
	if _, err := store.db.Exec(`CREATE TRIGGER cut_linking BEFORE UPDATE OF linked ON files WHEN NEW.linked = 1
		BEGIN SELECT RAISE(ABORT, 'cut'); END`); err != nil {
		t.Fatal(err)
	}
	return func(s *Store) {
		t.Helper()
		if _, err := s.db.Exec(`DROP TRIGGER cut_linking`); err != nil {
			t.Fatal(err)
		}
	}
}

// addMethodCall has Beta call the one method Run, which only linking finds.
func addMethodCall(t *testing.T, root string) {
	t.Helper()
	writeTree(t, root, map[string]string{
		"b.go": "package app\n\nfunc Beta(a *Agent) { a.Run() }\n",
		"c.go": "package app\n\ntype Agent struct{}\n\nfunc (a *Agent) Run() {}\n",
	})
}

func linkedToRun(t *testing.T, store *Store) bool {
	t.Helper()
	var n int
	if err := store.db.QueryRow(`
		SELECT COUNT(*) FROM edges e JOIN nodes src ON src.id = e.source_id JOIN nodes dst ON dst.id = e.target_id
		WHERE src.short_name = 'Beta' AND e.relation = 'calls' AND dst.fqn LIKE '%Agent.Run'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// owedThenDone runs a pass on an unchanged tree that owes the linking, and one
// after it that owes nothing.
func owedThenDone(t *testing.T, store *Store, orch *Orchestrator) {
	t.Helper()
	update(t, orch)
	if st := store.LastRefresh(); st.Parsed != 0 || st.Hashed != 0 || st.Relinked != 1 {
		t.Errorf("the pass after the cut one: %+v, want nothing parsed and one call linked", st)
	}
	if !linkedToRun(t, store) {
		t.Errorf("the call to Run is still not linked\n%s", dumpEdges(t, store))
	}
	update(t, orch)
	if st := store.LastRefresh(); st.Candidates != 0 || st.Locked != 0 {
		t.Errorf("a pass that owes nothing: %+v", st)
	}
}

func TestUpdateGraph_LinksWhatACutPassLeft(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	mend := cutLinking(t, store)
	addMethodCall(t, root)
	if err := orch.UpdateGraph(context.Background()); err == nil {
		t.Fatal("the pass was not cut")
	}
	// Cut again with nothing changed: still owed, and still said.
	if err := orch.UpdateGraph(context.Background()); err == nil {
		t.Error("a pass that could not link what was owed says it is done")
	}
	mend(store)
	told := 0
	store.OnRefresh(func(RefreshStats) { told++ })
	owedThenDone(t, store, orch)
	if told != 1 {
		t.Errorf("those who follow the graph were told %d times: of the files the cut pass saved nobody was", told)
	}
}

func TestUpdateGraph_LinksWhatACutPassLeftBeforeARestart(t *testing.T) {
	root := t.TempDir()
	writeAppModule(t, root)
	addMethodCall(t, root)
	db := filepath.Join(t.TempDir(), "ckg.db")
	store, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	mend := cutLinking(t, store)
	if err := NewOrchestrator(store, root).UpdateGraph(context.Background()); err == nil {
		t.Error("the pass was not cut")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mend(store)
	owedThenDone(t, store, NewOrchestrator(store, root))
}

// With the watcher the pass after a cut one has nothing to walk for.
func TestWatcher_LinksWhatACutPassLeft(t *testing.T) {
	root, store, orch, w := watchedTree(t)
	mend := cutLinking(t, store)
	addMethodCall(t, root)
	waitNoted(t, w, "b.go")
	waitNoted(t, w, "c.go")
	if err := orch.UpdateGraph(context.Background()); err == nil {
		t.Fatal("the pass was not cut")
	}
	mend(store)
	update(t, orch)
	if !linkedToRun(t, store) {
		t.Errorf("the call to Run is still not linked\n%s", dumpEdges(t, store))
	}
	if st := store.LastRefresh(); st.Walked {
		t.Errorf("owing the linking alone, the pass walked: %+v", st)
	}
}
