package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/ops"
)

// An edit is staged under a name that says nothing, and by the time it is
// written the name leads to the records. Every way from the staged edits to the
// disk asks again, and nothing is written.
func TestStagedEdits_ThePlaceIsAskedAgainAtTheWrite(t *testing.T) {
	ctx := context.Background()
	for name, write := range map[string]func(*Runner) error{
		"the turn's edits": func(r *Runner) error {
			_, err := r.FSApplyStagedOps(ctx, FSApplyOpsRequest{Ops: r.StagedOps(ctx)})
			return err
		},
		"one file": func(r *Runner) error {
			_, err := r.CommitStagedPath(ctx, "foo/ORC-9.md", false)
			return err
		},
		"at the end of a run": func(r *Runner) error {
			_, _, err := r.ApplyStaged(ctx, false, false)
			return err
		},
		"sent by a client": func(r *Runner) error {
			_, err := r.FSApplyOps(ctx, FSApplyOpsRequest{Ops: r.StagedOps(ctx)})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r, err := NewRunner(root, RunnerOptions{DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Close() })
			protectTasks(r)
			for _, rel := range []string{"foo/ORC-9.md", "plain.txt"} {
				if _, err := r.FSWrite(ctx, FSWriteRequest{Path: rel, Content: "x\n"}); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(root, "tasks"), 0o755); err != nil {
				t.Fatal(err)
			}
			linkTo(t, filepath.Join(root, "tasks"), filepath.Join(root, "foo"))
			if err := write(r); err == nil || !strings.Contains(err.Error(), "foo/ORC-9.md") {
				t.Errorf("want a refusal that names the file, got %v", err)
			}
			for _, rel := range []string{"tasks/ORC-9.md", "plain.txt"} {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
					t.Errorf("%s was written", rel)
				}
			}
			if len(r.StagedOps(ctx)) != 2 {
				t.Error("the edits are gone")
			}
		})
	}
}

// The records may have come to where an edit already waits. A client's own
// change to a record, by its name, stays the client's.
func TestStagedEdits_ARecordByItsOwnName(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	r, err := NewRunner(root, RunnerOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if _, err := r.FSWrite(ctx, FSWriteRequest{Path: "tasks/ORC-9.md", Content: "x\n"}); err != nil {
		t.Fatal(err)
	}
	protectTasks(r)
	staged := r.StagedOps(ctx)
	if _, err := r.FSApplyStagedOps(ctx, FSApplyOpsRequest{Ops: staged}); err == nil {
		t.Error("an edit that waited became a record")
	}
	mine := ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: "tasks/ORC-1.md", Content: "mine\n", Conditions: ops.WriteAtomicConditions{MustNotExist: true}}
	if _, err := r.FSApplyOps(ctx, FSApplyOpsRequest{Ops: []ops.AnyOp{{Op: mine.Op, Path: mine.Path, WriteAtomic: &mine}}}); err != nil {
		t.Errorf("a client's own change: %v", err)
	}
}
