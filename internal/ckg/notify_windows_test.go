//go:build windows

package ckg

import (
	"os"
	"path/filepath"
	"testing"
)

// A root that is gone has nothing more to tell. A watcher that kept quiet
// about it would have every later pass believe that nothing changed.
func TestWatcher_ARootThatIsGoneOwesAWalkForGood(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	_, _, gen := w.Snapshot()
	w.Ack(gen)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { _, full, _ := w.Snapshot(); return full })
	_, _, gen = w.Snapshot()
	w.Ack(gen)
	if _, full, _ := w.Snapshot(); !full {
		t.Error("one walk paid for what nobody follows any more")
	}
}
