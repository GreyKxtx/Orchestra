package fs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/protocol"
)

func writeNew(t *testing.T, o *Overlay, root, path, text string) error {
	t.Helper()
	c := &Client{Root: root, Overlay: o}
	_, err := c.Write(context.Background(), FSWriteRequest{Path: path, Content: text})
	return err
}

func wantCode(t *testing.T, err error, code protocol.ErrorCode) {
	t.Helper()
	var pe *protocol.Error
	if !errors.As(err, &pe) || pe.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// In a preview two workers of one turn were each told to create util.go. The
// second one's write took the file for its own draft — nothing was on disk —
// and replaced the first one's without a word. A file another agent staged is
// refused as one on disk is.
func TestWrite_AnotherAgentsStagedFileIsNotADraft(t *testing.T) {
	turn, root := layerRoot(t)
	first := turn.Fork()
	if err := writeNew(t, first, root, "util.go", "package a\n\nfunc One() {}\n"); err != nil {
		t.Fatal(err)
	}
	// Its own draft it may rewrite, as ever.
	if err := writeNew(t, first, root, "util.go", "package a\n\nfunc One() { return }\n"); err != nil {
		t.Fatalf("an agent rewriting the file it created: %v", err)
	}
	if _, err := first.Commit(); err != nil {
		t.Fatal(err)
	}

	second := turn.Fork()
	err := writeNew(t, second, root, "util.go", "package a\n\nfunc Two() {}\n")
	wantCode(t, err, protocol.InvalidLLMOutput)
	if !strings.Contains(err.Error(), "already exists") || !strings.Contains(err.Error(), "read it first") {
		t.Fatalf("err = %v, want it to say what to do", err)
	}
	c := &Client{Root: root, Overlay: second}
	_, err = c.Write(context.Background(), FSWriteRequest{Path: "util.go", Content: "package a\n", MustNotExist: true})
	wantCode(t, err, protocol.AlreadyExists)
	// The same for a whole file in final.patches.
	_, err = second.ApplyPatchesToStaged(context.Background(), c, []patches.Patch{{
		Type: patches.TypeFileWriteAtomic, Path: "util.go", Content: "package a\n\nfunc Two() {}\n",
		Conditions: &patches.WriteAtomicConditions{MustNotExist: true},
	}})
	wantCode(t, err, protocol.AlreadyExists)
	if got := content(second, "util.go"); !strings.Contains(got, "One") {
		t.Fatalf("util.go = %q, the first worker's file must stand", got)
	}

	// Having read it, the second may replace it, and then it is its own.
	read, err := c.Read(context.Background(), FSReadRequest{Path: "util.go"})
	if err != nil {
		t.Fatal(err)
	}
	both := "package a\n\nfunc One() {}\n\nfunc Two() {}\n"
	if _, err := c.Write(context.Background(), FSWriteRequest{Path: "util.go", Content: both, FileHash: read.FileHash}); err != nil {
		t.Fatalf("a write with the hash read gave: %v", err)
	}
	if err := writeNew(t, second, root, "util.go", both+"\nfunc Three() {}\n"); err != nil {
		t.Fatalf("rewriting its own version: %v", err)
	}
}

// The parent has not seen what its child wrote either, even over a draft of
// the parent's own.
func TestWrite_AChildsCommitIsNotTheParentsDraft(t *testing.T) {
	turn, root := layerRoot(t)
	if err := writeNew(t, turn, root, "util.go", "package a\n\nfunc Stub() {}\n"); err != nil {
		t.Fatal(err)
	}
	child := turn.Fork()
	stage(t, child, "util.go", "package a\n\nfunc Done() {}\n")
	stage(t, child, "extra.go", "package a\n")
	if _, err := child.Commit(); err != nil {
		t.Fatal(err)
	}
	wantCode(t, writeNew(t, turn, root, "util.go", "package a\n\nfunc Stub() {}\n"), protocol.InvalidLLMOutput)
	wantCode(t, writeNew(t, turn, root, "extra.go", "package a\n\nfunc X() {}\n"), protocol.InvalidLLMOutput)
}
