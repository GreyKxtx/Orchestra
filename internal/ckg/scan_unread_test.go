package ckg

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The graph holds what a pass read, and a file a pass could not read keeps
// what the graph had. A file locked for the moment of the pass (an editor
// saving, an antivirus, a sync client) used to leave the graph with every
// edge into it, and one saved while it was being parsed was stamped with its
// new content over its old symbols, so the edit was never seen again.

var errLocked = errors.New("the process cannot access the file because it is being used by another process")

// hasSymbol says whether the graph has a non-package node of that name.
func hasSymbol(t *testing.T, store *Store, short string) bool {
	t.Helper()
	var n int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE short_name = ? AND kind != 'package'`, short).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func update(t *testing.T, orch *Orchestrator) {
	t.Helper()
	if err := orch.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateGraph_AFileSavedWhileItIsParsedIsParsedAgain(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "c.go", "package app\n\nfunc Before() {}\n")
	path := filepath.Join(root, "c.go")
	reads := 0
	orch.scanner.readFile = func(p string) ([]byte, error) {
		b, err := os.ReadFile(p)
		if p == path {
			// The save lands after the pass read what it parses (the first
			// read is the scan's hash).
			if reads++; reads == 2 {
				writeGoFile(t, root, "c.go", "package app\n\nfunc AfterTheSave() {}\n")
			}
		}
		return b, err
	}
	update(t, orch)
	update(t, orch)
	if !hasSymbol(t, store, "AfterTheSave") {
		t.Fatal("the save made during the pass never reached the graph")
	}
	if hasSymbol(t, store, "Before") {
		t.Fatal("the graph still has the symbol the save removed")
	}
}

func TestUpdateGraph_AnUnreadableFileKeepsItsSymbols(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "a.go", "package app\n\nfunc Alpha() {}\n\nfunc Alpha2() {}\n")
	orch.scanner.readFile = func(p string) ([]byte, error) {
		if filepath.Base(p) == "a.go" {
			return nil, &fs.PathError{Op: "open", Path: p, Err: errLocked}
		}
		return os.ReadFile(p)
	}
	update(t, orch)
	if !hasSymbol(t, store, "Alpha") || countCallEdges(t, store, "Beta", "Alpha") != 1 {
		t.Fatal("a changed file that could not be read left the graph")
	}
	orch.scanner.readFile = os.ReadFile
	update(t, orch)
	if !hasSymbol(t, store, "Alpha2") {
		t.Fatal("the change was not taken in once the file could be read")
	}
}

// listFeed is a change feed whose changes a test names: no notification
// arrives late to hide a path the pass forgot.
type listFeed struct {
	pending []string
	full    bool
}

func (f *listFeed) Snapshot() ([]string, bool, uint64) {
	return slices.Clone(f.pending), f.full, 0
}
func (f *listFeed) Ack(uint64)           { f.pending, f.full = nil, false }
func (f *listFeed) Retry(paths []string) { f.pending = append(f.pending, paths...) }

// A change feed hears of a file once. One the pass could not read — locked at
// the scan, or only by the time it was parsed — has to be named again.
func TestUpdateGraph_AFileThatCannotBeReadIsAskedForAgain(t *testing.T) {
	for name, readable := range map[string]int{"locked at the scan": 0, "locked at the parse": 1} {
		t.Run(name, func(t *testing.T) {
			root, store, orch := newIndexedTree(t)
			feed := &listFeed{pending: []string{"a.go"}}
			store.SetChangeFeed(feed)
			writeGoFile(t, root, "a.go", "package app\n\nfunc Alpha() {}\n\nfunc Alpha2() {}\n")
			reads := 0
			orch.scanner.readFile = func(p string) ([]byte, error) {
				if reads++; reads > readable {
					return nil, &fs.PathError{Op: "open", Path: p, Err: errLocked}
				}
				return os.ReadFile(p)
			}
			update(t, orch)
			if !hasSymbol(t, store, "Alpha") {
				t.Fatal("the file left the graph")
			}
			if !slices.Equal(feed.pending, []string{"a.go"}) {
				t.Fatalf("the feed owes %v, want the file the pass could not read", feed.pending)
			}
			orch.scanner.readFile = os.ReadFile
			update(t, orch)
			if !hasSymbol(t, store, "Alpha2") {
				t.Fatal("the change was not taken in once the file could be read")
			}
			if len(feed.pending) != 0 {
				t.Fatalf("the file was read, the feed still owes %v", feed.pending)
			}
		})
	}
}

// A pass cut short by its caller landed nothing: the feed keeps its changes.
func TestUpdateGraph_ACancelledPassAcksNothing(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	feed := &listFeed{pending: []string{"a.go"}}
	store.SetChangeFeed(feed)
	writeGoFile(t, root, "a.go", "package app\n\nfunc Alpha2() {}\n")
	ctx, cancel := context.WithCancel(context.Background())
	orch.afterScan = cancel
	if err := orch.UpdateGraph(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled pass returned %v", err)
	}
	if !slices.Equal(feed.pending, []string{"a.go"}) {
		t.Fatalf("the cancelled pass took the change with it: %v", feed.pending)
	}
}

// A directory that cannot be listed stands for the files under it.
func TestScan_AnUnreadableDirectoryKeepsItsFiles(t *testing.T) {
	known := map[string]FileStamp{"sub/a.go": {}, "sub/deep/b.go": {}, "subway.go": {}, "gone.go": {}}
	res := &ScanResult{Unread: []string{"sub"}}
	res.finish(known, []string{""})
	if want := []string{"gone.go", "subway.go"}; !slices.Equal(res.ToDelete, want) {
		t.Fatalf("ToDelete = %v, want %v", res.ToDelete, want)
	}
}

// A drive that is not mounted is not a project whose every file was deleted.
func TestUpdateGraph_AMissingWorkspaceKeepsTheGraph(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	away := filepath.Join(t.TempDir(), "away")
	if err := os.Rename(root, away); err != nil {
		t.Skipf("cannot move the workspace: %v", err)
	}
	update(t, orch)
	if !hasSymbol(t, store, "Alpha") {
		t.Fatal("the graph was emptied while the workspace was away")
	}
}

// A removed file is gone, however its absence shows: before the read or in it.
func TestUpdateGraph_AFileRemovedUnderTheScanLeavesTheGraph(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "a.go", "package app\n\nfunc Alpha() {}\n\nfunc Alpha2() {}\n")
	orch.scanner.readFile = func(p string) ([]byte, error) {
		if filepath.Base(p) == "a.go" {
			_ = os.Remove(p)
		}
		return os.ReadFile(p)
	}
	update(t, orch)
	if hasSymbol(t, store, "Alpha") {
		t.Fatal("a removed file stayed in the graph")
	}
}

// A link is not a second copy of the file it names, and one that leads out of
// the workspace is never read.
func TestScan_SymlinkedFilesAreNotFollowed(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	outside := filepath.Join(t.TempDir(), "secret.go")
	if err := os.WriteFile(outside, []byte("package secret\n\nfunc Secret() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlinks unavailable here: %v", err)
	}
	update(t, orch)
	if hasSymbol(t, store, "Secret") {
		t.Fatal("a file outside the workspace is in the graph")
	}
}
