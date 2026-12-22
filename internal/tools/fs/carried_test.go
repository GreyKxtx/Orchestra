package fs

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
)

func carriedOverlay(t *testing.T, disk map[string]string) (*Overlay, string) {
	t.Helper()
	root := t.TempDir()
	for name, content := range disk {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return NewOverlay(root, OverlayOptions{DryRun: true}), root
}

func pathsOf(in []ops.AnyOp) string {
	var out []string
	for _, op := range in {
		out = append(out, op.Path)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// A new turn's own ops are what it changed; everything staged is pending.
func TestCarried_OwnAndPending(t *testing.T) {
	o, root := carriedOverlay(t, map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	base := fsutil.ComputeSHA256([]byte("one\n"))
	stage(t, o, "a.txt", "ONE\n")
	stage(t, o, "b.txt", "TWO\n")
	o.CarryStaged()
	if got := o.StagedOps(); len(got) != 0 {
		t.Fatalf("a turn that changed nothing owns %s", pathsOf(got))
	}
	if got := pathsOf(o.PendingOps()); got != "a.txt b.txt" {
		t.Fatalf("pending = %q", got)
	}

	// Another edit makes the file the turn's, against the first edit's version
	// even when the file has changed on disk since.
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stage(t, o, "a.txt", "ONE more\n")
	own := o.StagedOps()
	if pathsOf(own) != "a.txt" || own[0].WriteAtomic.Conditions.FileHash != base {
		t.Fatalf("own = %+v, want a.txt against its first base", own)
	}
}

// A task's commit makes a carried file the turn's own as an edit does; what
// the task only read stays carried.
func TestCarried_ATaskLayerTakesTheFileItChanges(t *testing.T) {
	o, _ := carriedOverlay(t, map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	stage(t, o, "a.txt", "ONE\n")
	stage(t, o, "b.txt", "TWO\n")
	o.CarryStaged()
	layer := o.Fork()
	if c, _ := layer.CurrentContent("a.txt"); c != "ONE\n" {
		t.Fatalf("the task reads %q, want the waiting edit", c)
	}
	stage(t, layer, "a.txt", "ONE more\n")
	if _, err := layer.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(o.StagedOps()); got != "a.txt" {
		t.Fatalf("own = %q, want a.txt", got)
	}
}

func TestCarried_SettledFilesLeaveTheOverlay(t *testing.T) {
	o, root := carriedOverlay(t, map[string]string{"a.txt": "one\n"})
	stage(t, o, "a.txt", "ONE\n")
	stage(t, o, "n.txt", "new\n")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("ONE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(o.PendingOps()); got != "n.txt" {
		t.Fatalf("pending = %q: the disk already has a.txt as staged", got)
	}
	o.DropSettled()
	if got := strings.Join(o.ListStagedPaths(), " "); got != "n.txt" {
		t.Fatalf("staged = %q", got)
	}

	// Written while a running turn staged another version: that version is now
	// a change to what was written.
	written := fsutil.ComputeSHA256([]byte("new\n"))
	stage(t, o, "n.txt", "newer\n")
	o.SettleWritten("n.txt", written)
	op := o.PendingOps()[0].WriteAtomic
	if op.Conditions.MustNotExist || op.Conditions.FileHash != written {
		t.Fatalf("conditions = %+v, want the version just written", op.Conditions)
	}
}

func TestCarried_OwnStagedAndSnapshot(t *testing.T) {
	o, _ := carriedOverlay(t, nil)
	stage(t, o, "a.txt", "a\n")
	stage(t, o, "b.txt", "b\n")
	o.CarryStaged()
	o.OwnStaged([]StagedSnapshot{{Path: "a.txt", Carried: true, Waited: true}, {Path: "b.txt"}, {Path: "gone.txt"}})
	if got := pathsOf(o.StagedOps()); got != "b.txt" {
		t.Fatalf("own = %q, want b.txt", got)
	}
	other, _ := carriedOverlay(t, nil)
	other.RestoreStaged(o.SnapshotStaged())
	if got := pathsOf(other.StagedOps()); got != "b.txt" {
		t.Fatalf("own after a snapshot = %q, want b.txt", got)
	}
}

// What a client may accept by itself: the files this turn made alone. One that
// had an edit waiting is the user's to decide, touched by the turn or not —
// until that edit is written and only the turn's change is left.
func TestTurnPaths_LeavesOutWhatWaited(t *testing.T) {
	o, _ := carriedOverlay(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"})
	stage(t, o, "a.txt", "A\n")
	stage(t, o, "b.txt", "B\n")
	if got := strings.Join(o.TurnPaths(), " "); got != "a.txt b.txt" {
		t.Fatalf("the first turn's own = %q", got)
	}
	o.CarryStaged()
	stage(t, o, "b.txt", "B more\n")
	stage(t, o, "c.txt", "C\n")
	if got := strings.Join(o.TurnPaths(), " "); got != "c.txt" {
		t.Fatalf("the second turn's own = %q, want c.txt: b.txt has the first one's edit in it", got)
	}
	// The same after a crash.
	other, _ := carriedOverlay(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"})
	other.RestoreStaged(o.SnapshotStaged())
	other.CarryStaged()
	other.OwnStaged(o.SnapshotStaged())
	if got := strings.Join(other.TurnPaths(), " "); got != "c.txt" {
		t.Fatalf("own after a resume = %q", got)
	}
	o.SettleWritten("b.txt", fsutil.ComputeSHA256([]byte("B\n")))
	if got := strings.Join(o.TurnPaths(), " "); got != "b.txt c.txt" {
		t.Fatalf("own once the waiting edit is written = %q", got)
	}
}

// Deletes and renames that reach the disk take the staged edits along, through
// a task's layer too.
func TestCarried_DeleteAndRename(t *testing.T) {
	o, root := carriedOverlay(t, map[string]string{"a.txt": "one\n", "dir/b.txt": "two\n", "dirty.txt": "x\n"})
	o.SetCommitsToDisk(true)
	c := NewClient(root, nil, o)
	stage(t, o, "a.txt", "ONE\n")
	stage(t, o, "dir/b.txt", "TWO\n")
	stage(t, o, "dirty.txt", "X\n")
	stage(t, o, "n.txt", "new\n")
	o.CarryStaged()
	ctx := context.Background()
	layerCtx := WithOverlay(ctx, o.Fork())

	if _, err := c.Delete(layerCtx, FSDeleteRequest{Path: "a.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "n.txt"}); err != nil {
		t.Fatalf("a file that is only staged: %v", err)
	}
	if _, err := c.Rename(layerCtx, FSRenameRequest{Path: "dir", NewPath: "moved"}); err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(o.PendingOps()); got != "dirty.txt moved/b.txt" {
		t.Fatalf("pending = %q, want dirty.txt and moved/b.txt", got)
	}
}

// A waiting edit is found by any spelling of its path, where the disk takes
// any: accepting, renaming or deleting it otherwise left it waiting for good.
func TestCarried_AnySpellingOfThePath(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("case tells files apart here")
	}
	start := func(t *testing.T) *Overlay {
		o, _ := carriedOverlay(t, map[string]string{"Src/App.tsx": "one\n"})
		stage(t, o, "Src/App.tsx", "ONE\n")
		o.CarryStaged()
		return o
	}

	o := start(t)
	o.OwnStaged([]StagedSnapshot{{Path: "src/app.tsx"}})
	if got := pathsOf(o.StagedOps()); got != "Src/App.tsx" {
		t.Errorf("own = %q", got)
	}
	o.SettleWritten("src/app.tsx", fsutil.ComputeSHA256([]byte("ONE\n")))
	if got := pathsOf(o.PendingOps()); got != "" {
		t.Errorf("still waiting after it was accepted: %q", got)
	}

	o = start(t)
	o.moveRenamed("src", "lib/ui")
	if got := pathsOf(o.PendingOps()); got != "lib/ui/App.tsx" {
		t.Errorf("after a rename of its directory: %q", got)
	}
	if got := content(o, "lib/ui/app.tsx"); got != "ONE\n" {
		t.Errorf("read under the new name = %q", got)
	}

	o = start(t)
	o.dropDeleted("SRC")
	if got := pathsOf(o.PendingOps()); got != "" {
		t.Errorf("still waiting after its directory was deleted: %q", got)
	}
}
