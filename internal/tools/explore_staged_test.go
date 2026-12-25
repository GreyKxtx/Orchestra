package tools

import (
	"context"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/fsutil"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// explore in a turn answers from the model's staged edits, not the disk:
// a function the model just wrote is in the graph it explores, and the disk
// file is as it was (LLM-11).
func TestExplore_SeesTheStagedEdit(t *testing.T) {
	root := t.TempDir()
	const disk = "package app\n\nfunc Alpha() {}\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(disk), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRunner(root, RunnerOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	ctx := context.Background()
	hash := r.overlayAt(ctx).CurrentHash("a.go")
	if _, err := r.FSWrite(ctx, FSWriteRequest{Path: "a.go", Content: "package app\n\nfunc Alpha() { Delta() }\n\nfunc Delta() {}\n", FileHash: hash}); err != nil {
		t.Fatal(err)
	}
	resp, err := r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Delta"})
	if err != nil {
		t.Fatalf("explore in a turn with a staged Delta: %v", err)
	}
	if !strings.Contains(resp.Content, "Delta") || !strings.Contains(resp.Content, "a.go") {
		t.Fatalf("explore answers from the staged file:\n%s", resp.Content)
	}
	outline, ok, err := r.CKGFileOutline(ctx, "a.go")
	if err != nil || !ok || outline == nil {
		t.Fatalf("outline: %v %v", ok, err)
	}
	names := []string{}
	for _, s := range outline.Symbols {
		names = append(names, s.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "Delta") {
		t.Fatalf("the outline lists the staged symbols: %v", names)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a.go")); string(b) != disk {
		t.Fatalf("the disk changed under a preview: %q", b)
	}
	// Once the edit is dropped the graph is the disk's again.
	r.TurnAt(ctx).ClearStaged()
	resp, err = r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Delta"})
	if err == nil && strings.Contains(resp.Content, "func Delta") {
		t.Fatalf("a dropped edit is not in the graph:\n%s", resp.Content)
	}
}

// A file the turn deleted is not in the graph it explores while the deletion
// waits; the disk still has it.
func TestExplore_DoesNotSeeADeletedFile(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"go.mod": "module example.com/app\n", "a.go": "package app\n\nfunc Alpha() {}\n", "b.go": "package app\n\nfunc Beta() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := NewRunner(root, RunnerOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	r.SetAppliesAtEnd(true)
	ctx := context.Background()
	if resp, err := r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Alpha"}); err != nil || !strings.Contains(resp.Content, "func Alpha") {
		t.Fatalf("before the deletion: %v %v", resp, err)
	}
	if _, err := r.FSDelete(ctx, FSDeleteRequest{Path: "a.go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.go")); err != nil {
		t.Fatalf("the deletion did not wait: %v", err)
	}
	if resp, err := r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Alpha"}); err == nil && strings.Contains(resp.Content, "func Alpha") {
		t.Errorf("explore quotes a deleted file:\n%s", resp.Content)
	}
	if resp, err := r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Beta"}); err != nil || !strings.Contains(resp.Content, "func Beta") {
		t.Errorf("what is left of the package: %v %v", resp, err)
	}
}

// A module renamed in a go.mod that waits is not followed in the files the turn
// left alone, and the answer says so.
func TestExplore_SaysWhatAStagedModuleLeavesOut(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{"go.mod": "module example.com/app\n", "a.go": "package app\n\nfunc Alpha() {}\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := NewRunner(root, RunnerOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	r.SetAppliesAtEnd(true)
	ctx := context.Background()
	hash := fsutil.ComputeSHA256([]byte("module example.com/app\n"))
	for _, c := range []struct {
		mod string
		say bool
	}{{"module example.com/app\n\ngo 1.22\n", false}, {"module example.com/other\n", true}} {
		w, err := r.FSWrite(ctx, FSWriteRequest{Path: "go.mod", Content: c.mod, FileHash: hash})
		if err != nil {
			t.Fatal(err)
		}
		hash = w.FileHash
		resp, err := r.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "Alpha"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(resp.Content, "go.mod is edited") != c.say {
			t.Errorf("with %q:\n%s", c.mod, resp.Content)
		}
		for _, file := range []string{"a.go", "none.go"} {
			outline, ok, err := r.CKGFileOutline(ctx, file)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			if slices.Contains(outline.Gaps, ckg.GapStagedModule) != c.say {
				t.Errorf("with %q the outline of %s leaves out %q", c.mod, file, outline.Gaps)
			}
		}
	}
}
