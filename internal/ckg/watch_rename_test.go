package ckg

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// On Windows a directory cannot be renamed while anybody holds a directory
// below it open, and a notification per directory is an open handle on each:
// with a project open in Orchestra, "Access is denied" was the answer to
// renaming almost any of its folders.
func TestWatcher_ADirectoryWithDirectoriesCanBeRenamed(t *testing.T) {
	root, store, orch := indexTree(t, map[string]string{"pkg/inner/deep/a.py": "def f(): pass\n"})
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	store.SetChangeFeed(w)
	update(t, orch)

	if err := os.Rename(filepath.Join(root, "pkg"), filepath.Join(root, "moved")); err != nil {
		t.Fatalf("the user cannot rename their own folder: %v", err)
	}
	// Another process may hold a directory of it at first, a virus scanner say:
	// it is lost to the watch then, and a later pass takes it in.
	waitNoted(t, w, "pkg")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		update(t, orch)
		if store.LastRefresh().Walked {
			t.Fatal("the pass walked the tree")
		}
		if hasSymbolIn(t, store, "f", "moved/inner/deep/a.py") && !lostAny(w) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the moved file is not in the graph, or a directory is lost for good; noted %v, lost %v", w.pendingPaths(), lostAny(w))
		}
	}
	if hasSymbolIn(t, store, "f", "pkg/inner/deep/a.py") {
		t.Error("the file is still in the graph under its old name")
	}

	// What is in it is followed under its new name, each file by its own: a
	// directory named for a change in it would have the scanner walk it.
	writeTree(t, root, map[string]string{"moved/inner/deep/b.py": "def g(): pass\n"})
	waitNoted(t, w, "moved/inner/deep/b.py")
	if got := w.pendingPaths(); slices.Contains(got, "moved/inner/deep") {
		t.Errorf("noted %v, want the file alone", got)
	}
	update(t, orch)
	if !hasSymbol(t, store, "g") {
		t.Error("g is not in the graph")
	}
}

// A directory moved out of the workspace is not the workspace's any more: what
// is written in it there is no change here.
func TestWatcher_ADirectoryMovedOutIsLetGo(t *testing.T) {
	root, store, orch := indexTree(t, map[string]string{"pkg/inner/a.py": "def f(): pass\n", "b.py": "def g(): pass\n"})
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	store.SetChangeFeed(w)
	update(t, orch)

	out := filepath.Join(t.TempDir(), "out")
	if err := os.Rename(filepath.Join(root, "pkg"), out); err != nil {
		t.Fatal(err)
	}
	waitNoted(t, w, "pkg")
	update(t, orch)
	writeTree(t, out, map[string]string{"inner/c.py": "def h(): pass\n"})
	writeTree(t, root, map[string]string{"b.py": "def g2(): pass\n"})
	waitNoted(t, w, "b.py")
	// "pkg" itself may be noted again: its leaving is told twice.
	for _, p := range w.pendingPaths() {
		if p != "b.py" && p != "pkg" {
			t.Errorf("noted %s, a file outside", p)
		}
	}
}

func hasSymbolIn(t *testing.T, store *Store, short, file string) bool {
	t.Helper()
	var n int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM nodes n JOIN files f ON f.id = n.file_id WHERE n.short_name = ? AND f.path = ?`, short, file).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}
