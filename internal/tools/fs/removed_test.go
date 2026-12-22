package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

func onDisk(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "missing"
	}
	return string(b)
}

// A task that failed leaves its owner's files as they were, a deleted one too.
func TestRemoved_ADiscardedTaskDeletesNothing(t *testing.T) {
	turn, root := layerRoot(t)
	stage(t, turn, "new.go", "package a\n")
	turn.CarryStaged() // it waits for the user
	c := NewClient(root, nil, turn)
	task := turn.Fork()
	ctx := WithOverlay(context.Background(), task)
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "new.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(ctx, FSReadRequest{Path: "new.go"}); err == nil {
		t.Error("the task still reads the file it deleted")
	}
	if got := strings.Join(task.OwnPaths(), " "); got != "new.go" {
		t.Errorf("the task's own changes = %q", got)
	}
	task.Discard()
	if got := pathsOf(turn.PendingOps()); got != "new.go" {
		t.Fatalf("pending = %q, want the file that waited", got)
	}
}

// One that succeeded takes the file out of its owner's view, through every
// layer between.
func TestRemoved_ACommittedTaskDeletes(t *testing.T) {
	turn, root := layerRoot(t)
	stage(t, turn, "new.go", "package a\n")
	c := NewClient(root, nil, turn)
	lead := turn.Fork()
	worker := lead.Fork()
	if _, err := c.Delete(WithOverlay(context.Background(), worker), FSDeleteRequest{Path: "new.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, ok := lead.CurrentContent("new.go"); ok {
		t.Error("the lead still sees the file")
	}
	if _, ok := turn.CurrentContent("new.go"); !ok {
		t.Fatal("the turn lost the file before the lead committed")
	}
	if _, err := lead.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(turn.PendingOps()); got != "" {
		t.Fatalf("pending = %q, want nothing", got)
	}
}

// Deleting a file its owner went on with since is a conflict, as writing it is.
func TestRemoved_AFileChangedSinceIsAConflict(t *testing.T) {
	turn, root := layerRoot(t)
	stage(t, turn, "new.go", "package a\n")
	c := NewClient(root, nil, turn)
	task := turn.Fork()
	if _, err := c.Delete(WithOverlay(context.Background(), task), FSDeleteRequest{Path: "new.go"}); err != nil {
		t.Fatal(err)
	}
	stage(t, turn, "new.go", "package a // more\n")
	if _, err := task.Commit(); err == nil {
		t.Fatal("the task deleted a version it never saw")
	}
	if got := content(turn, "new.go"); got != "package a // more\n" {
		t.Fatalf("turn has %q", got)
	}
}

// A file deleted and written again is one change to the version it had.
func TestRemoved_DeletedAndWrittenAgain(t *testing.T) {
	turn, root := layerRoot(t)
	stage(t, turn, "new.go", "package a\n")
	c := NewClient(root, nil, turn)
	task := turn.Fork()
	ctx := WithOverlay(context.Background(), task)
	stage(t, task, "new.go", "package b\n")
	stage(t, task, "other.go", "package b\n")
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "new.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(ctx, FSWriteRequest{Path: "new.go", Content: "package c\n"}); err != nil {
		t.Fatalf("a file that is gone is written like a new one: %v", err)
	}
	if _, err := task.Commit(); err != nil {
		t.Fatalf("nobody else touched the file: %v", err)
	}
	if got := content(turn, "new.go") + content(turn, "other.go"); got != "package c\npackage b\n" {
		t.Fatalf("turn has %q", got)
	}
}

// The same when the delete reached the disk: the run applies as it goes.
func TestRemoved_DeletedOnDiskAndWrittenAgain(t *testing.T) {
	turn, root := layerRoot(t)
	turn.SetCommitsToDisk(true)
	c := NewClient(root, nil, turn)
	task := turn.Fork()
	ctx := WithOverlay(context.Background(), task)
	stage(t, task, "a.go", "package b\n")
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "a.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(ctx, FSWriteRequest{Path: "a.go", Content: "package c\n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := task.Commit(); err != nil {
		t.Fatalf("nobody else touched the file: %v", err)
	}
}

// The user accepts the turn's edit while a task works on top of it: the task's
// change is then one to what the disk holds, and can be accepted in its turn.
func TestLayer_AnEditOverAnAcceptedOneCanBeAccepted(t *testing.T) {
	for _, path := range []string{"a.go", "n.go"} {
		t.Run(path, func(t *testing.T) {
			turn, root := layerRoot(t)
			stage(t, turn, path, "turn\n")
			task := turn.Fork()
			stage(t, task, path, "task\n")
			if err := os.WriteFile(filepath.Join(root, path), []byte("turn\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			accepted := fsutil.ComputeSHA256([]byte("turn\n"))
			turn.SettleWritten(path, accepted)
			if _, err := task.Commit(); err != nil {
				t.Fatal(err)
			}
			pending := turn.PendingOps()
			if len(pending) != 1 {
				t.Fatalf("pending = %v", pending)
			}
			if cond := pending[0].WriteAtomic.Conditions; cond.MustNotExist || cond.FileHash != accepted {
				t.Fatalf("the edit wants %+v, the disk has %s: it can never be accepted", cond, accepted)
			}
		})
	}
}

func atEnd(t *testing.T, disk map[string]string) (*Client, *Overlay, string) {
	t.Helper()
	o, root := carriedOverlay(t, disk)
	o.SetAppliesAtEnd(true)
	return NewClient(root, nil, o), o, root
}

// A run that applies at its end deletes and moves then, and until then sees the
// project as it will be.
func TestAtEnd_DeletesAndRenamesWait(t *testing.T) {
	c, o, root := atEnd(t, map[string]string{
		"old.txt": "old\n", "keep.txt": "needle\n", "dir/one.txt": "needle 1\n", "dir/sub/two.txt": "needle 2\n", "lib/x.txt": "needle x\n",
	})
	task := o.Fork()
	ctx := WithOverlay(context.Background(), task)
	del, err := c.Delete(ctx, FSDeleteRequest{Path: "old.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if del.Pending == "" || strings.Contains(del.Pending, "NOT") {
		t.Errorf("pending = %q, want when it is deleted", del.Pending)
	}
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "old.txt"}); err == nil {
		t.Error("deleted twice")
	}
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "dir"}); err == nil {
		t.Error("a directory with files needs recursive")
	}
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "dir", Recursive: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Rename(ctx, FSRenameRequest{Path: "lib", NewPath: "pkg/lib"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Edit(ctx, FSEditRequest{Path: "pkg/lib/x.txt", Search: "needle x", Replace: "needle y"}); err != nil {
		t.Fatalf("the moved file is edited under its new name: %v", err)
	}

	list, err := c.List(ctx, FSListRequest{Path: "."})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range list.Files {
		names = append(names, f.Path)
	}
	if got := strings.Join(names, " "); got != "keep.txt pkg/lib/x.txt" {
		t.Errorf("ls = %q", got)
	}
	glob, err := c.Glob(ctx, FSGlobRequest{Pattern: "**/*.txt"})
	if err != nil || len(glob.Files) != 2 {
		t.Errorf("glob = %+v %v", glob, err)
	}
	found, err := c.SearchText(ctx, SearchTextRequest{Query: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range found.Matches {
		if m.Path != "keep.txt" && m.Path != "pkg/lib/x.txt" {
			t.Errorf("grep finds the deleted %s", m.Path)
		}
	}
	if onDisk(t, root, "old.txt") != "old\n" || onDisk(t, root, "dir/one.txt") == "missing" || onDisk(t, root, "lib/x.txt") != "needle x\n" {
		t.Fatal("the disk changed before the run was over")
	}

	if _, err := task.Commit(); err != nil {
		t.Fatal(err)
	}
	resp, removed, err := c.ApplyStaged(context.Background(), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(removed, " "); got != "dir/one.txt dir/sub/two.txt lib/x.txt old.txt" {
		t.Errorf("removed = %q", got)
	}
	if got := strings.Join(resp.ChangedFiles, " "); got != "pkg/lib/x.txt" {
		t.Errorf("changed = %q", got)
	}
	if got := onDisk(t, root, "pkg/lib/x.txt"); got != "needle y\n" {
		t.Errorf("pkg/lib/x.txt = %q", got)
	}
	for _, gone := range []string{"old.txt", "dir", "lib"} {
		if _, err := os.Lstat(filepath.Join(root, gone)); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
}

// A run that is thrown away leaves everything where it was.
func TestAtEnd_AFailedStageDeletesNothing(t *testing.T) {
	c, o, root := atEnd(t, map[string]string{"old.txt": "old\n"})
	task := o.Fork()
	if _, err := c.Delete(WithOverlay(context.Background(), task), FSDeleteRequest{Path: "old.txt"}); err != nil {
		t.Fatal(err)
	}
	task.Discard()
	if _, removed, err := c.ApplyStaged(context.Background(), false, false); err != nil || len(removed) != 0 {
		t.Fatalf("removed %v, %v", removed, err)
	}
	if onDisk(t, root, "old.txt") != "old\n" {
		t.Fatal("deleted")
	}
}

// What the user changed since is theirs: nothing is written, nothing deleted.
func TestAtEnd_AFileChangedSinceStopsTheApply(t *testing.T) {
	c, o, root := atEnd(t, map[string]string{"old.txt": "old\n"})
	if _, err := c.Delete(context.Background(), FSDeleteRequest{Path: "old.txt"}); err != nil {
		t.Fatal(err)
	}
	stage(t, o, "new.txt", "new\n")
	if err := os.WriteFile(filepath.Join(root, "old.txt"), []byte("the user went on\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.ApplyStaged(context.Background(), false, false); err == nil {
		t.Fatal("applied over the user's change")
	}
	if onDisk(t, root, "old.txt") != "the user went on\n" || onDisk(t, root, "new.txt") != "missing" {
		t.Fatal("part of it was written")
	}
}

// A file deleted and written again is replaced, not deleted.
func TestAtEnd_DeletedAndWrittenAgain(t *testing.T) {
	c, _, root := atEnd(t, map[string]string{"d/a.txt": "old\n", "d/b.txt": "b\n"})
	ctx := context.Background()
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "d", Recursive: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(ctx, FSWriteRequest{Path: "d/a.txt", Content: "new\n"}); err != nil {
		t.Fatal(err)
	}
	if _, removed, err := c.ApplyStaged(ctx, false, false); err != nil || strings.Join(removed, " ") != "d/b.txt" {
		t.Fatalf("removed %v, %v", removed, err)
	}
	if got := onDisk(t, root, "d/a.txt"); got != "new\n" {
		t.Fatalf("d/a.txt = %q", got)
	}
}

// A file that is only staged is moved in the overlay, whatever the run does at
// its end.
func TestRemoved_RenameOfAStagedFile(t *testing.T) {
	turn, root := layerRoot(t)
	stage(t, turn, "new.go", "package a\n")
	c := NewClient(root, nil, turn)
	if _, err := c.Rename(context.Background(), FSRenameRequest{Path: "new.go", NewPath: "sub/newer.go"}); err != nil {
		t.Fatal(err)
	}
	if got := pathsOf(turn.PendingOps()); got != "sub/newer.go" {
		t.Fatalf("pending = %q", got)
	}
}
