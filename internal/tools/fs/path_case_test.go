package fs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/protocol"
)

// caseInsensitive asks the file system the test runs on.
func caseInsensitive(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(filepath.Join(dir, "PROBE"))
	return err == nil
}

// On Windows src/App.tsx and src/app.tsx are one file. The overlay kept two
// entries for it: a read by one spelling missed an edit made by the other, and
// the final apply wrote both versions, the last one winning or failing stale.
func TestOverlay_OneEntryPerFileWhateverTheCase(t *testing.T) {
	turn, root := layerRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "App.tsx"), []byte("disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !caseInsensitive(t) {
		stage(t, turn, "src/App.tsx", "one\n")
		stage(t, turn, "src/app.tsx", "two\n")
		if got := turn.ListStagedPaths(); len(got) != 2 {
			t.Fatalf("staged = %v: two files here", got)
		}
		return
	}

	stage(t, turn, "SRC/app.tsx", "one\n")
	stage(t, turn, "src/App.tsx", "two\n")
	if got := turn.ListStagedPaths(); len(got) != 1 || got[0] != "src/App.tsx" {
		t.Fatalf("staged = %v, want one entry under the disk's spelling", got)
	}
	if got := content(turn, "src/app.TSX"); got != "two\n" {
		t.Fatalf("read by another spelling = %q", got)
	}
	ops := turn.StagedOps()
	if len(ops) != 1 || ops[0].WriteAtomic.Path != "src/App.tsx" || ops[0].WriteAtomic.Conditions.FileHash == "" {
		t.Fatalf("ops = %+v", ops)
	}

	// A new file keeps the spelling it was created under, and a new file in an
	// existing directory the directory's own.
	stage(t, turn, "SRC/New.ts", "v1\n")
	stage(t, turn, "src/new.ts", "v2\n")
	if got := turn.ListStagedPaths(); len(got) != 2 || got[1] != "src/New.ts" {
		t.Fatalf("staged = %v", got)
	}

	// A task's layer and its owner agree on it.
	task := turn.Fork()
	stage(t, task, "src/NEW.ts", "v3\n")
	if got := task.StagedFileContent(); len(got) != 2 || got["src/New.ts"] != "v3\n" {
		t.Fatalf("the layer sees %v", got)
	}
	if _, err := task.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := content(turn, "src/New.ts"); got != "v3\n" {
		t.Fatalf("after the commit: %q", got)
	}
	// Two tasks that made one file under two spellings are a conflict.
	a, b := turn.Fork(), turn.Fork()
	stage(t, a, "Util.ts", "a\n")
	stage(t, b, "util.ts", "b\n")
	if _, err := a.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Commit(); err == nil {
		t.Fatal("the second spelling committed over the first")
	}

	// A checkpoint brings the entries back as they were.
	back := NewOverlay(root, OverlayOptions{DryRun: true})
	back.RestoreStaged(turn.SnapshotStaged())
	if got := content(back, "SRC/new.ts"); got != "v3\n" {
		t.Fatalf("restored: %q", got)
	}
	turn.UnstagePath("src/NEW.ts")
	if _, ok := turn.EffectiveContent("src/New.ts"); ok {
		t.Fatal("still staged after UnstagePath by another spelling")
	}
}

// The tool names the file as the project does, so that the turn's record of
// its changes holds one path too.
func TestWrite_AnswersWithTheProjectsSpelling(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("case-sensitive file system")
	}
	turn, root := layerRoot(t)
	c := &Client{Root: root, Overlay: turn}
	_, err := c.Write(context.Background(), FSWriteRequest{Path: "A.GO", Content: "package a\n"})
	wantCode(t, err, protocol.InvalidLLMOutput)
	read, err := c.Read(context.Background(), FSReadRequest{Path: "A.go"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Write(context.Background(), FSWriteRequest{Path: "A.GO", Content: "package a\n", FileHash: read.FileHash})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Path != "a.go" {
		t.Fatalf("Path = %q, want a.go", resp.Path)
	}
	edit, err := c.Edit(context.Background(), FSEditRequest{Path: "A.go", Search: "package a", Replace: "package b"})
	if err != nil {
		t.Fatal(err)
	}
	if edit.Path != "a.go" {
		t.Fatalf("Path = %q, want a.go", edit.Path)
	}
}
