package fs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"

	toolsfs "github.com/orchestra/orchestra/internal/tools/fs"
)

// The hook sees the whole text a file had and the whole text it is about to
// have, on every way a file is written; its error leaves the disk and the
// staged edits as they were.
func TestCheckResult_EveryWritePath(t *testing.T) {
	ctx := context.Background()
	// Past what a diff preview keeps, with the change at the end.
	before := strings.Repeat("line\n", 40000) + "tail one\n"
	after := strings.Repeat("line\n", 40000) + "tail two\n"
	hash := fsutil.ComputeSHA256([]byte(before))
	for _, c := range []struct {
		name   string
		dryRun bool
		run    func(r *tools.Runner) error
	}{
		{"write staged", true, func(r *tools.Runner) error {
			_, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "a.txt", Content: after, FileHash: hash})
			return err
		}},
		{"write", false, func(r *tools.Runner) error {
			_, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "a.txt", Content: after, FileHash: hash, Backup: true})
			return err
		}},
		{"edit staged", true, func(r *tools.Runner) error {
			_, err := r.FSEdit(ctx, tools.FSEditRequest{Path: "a.txt", Search: "tail one", Replace: "tail two"})
			return err
		}},
		{"edit", false, func(r *tools.Runner) error {
			_, err := r.FSEdit(ctx, tools.FSEditRequest{Path: "a.txt", Search: "tail one", Replace: "tail two", Backup: true})
			return err
		}},
		{"final patches", true, func(r *tools.Runner) error {
			return r.ApplyPatchesToStaged(ctx, []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "a.txt", Search: "tail one", Replace: "tail two"}})
		}},
		{"a command", true, func(r *tools.Runner) error {
			o := r.ForkLayer(ctx)
			c := toolsfs.NewClient(r.WorkspaceRoot(), nil, o)
			c.Hooks.CheckResult = hookOf(r)
			err := o.StageFromCommand(ctx, c, "a.txt", after, hash)
			var refused *toolsfs.RefusedResult
			if err != nil && !errors.As(err, &refused) {
				t.Errorf("a refusal is not told from other errors: %v", err)
			}
			if err != nil && o.HasStagedChanges() {
				t.Error("the refused text is staged")
			}
			return err
		}},
		{"ops", false, func(r *tools.Runner) error {
			_, err := r.FSApplyOps(ctx, tools.FSApplyOpsRequest{Backup: true, Ops: []ops.AnyOp{{Op: ops.OpFileWriteAtomic, Path: "a.txt",
				WriteAtomic: &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: "a.txt", Content: after, Conditions: ops.WriteAtomicConditions{FileHash: hash}}}}})
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "a.txt")
			if err := os.WriteFile(file, []byte(before), 0o644); err != nil {
				t.Fatal(err)
			}
			r, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: c.dryRun})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Close() })
			calls, refusal := 0, errors.New("refused by the test")
			checks[r] = func(_ context.Context, rel, was, is string) error {
				calls++
				if rel != "a.txt" || was != before || is != after {
					t.Errorf("the check was given %s, %d and %d bytes", rel, len(was), len(is))
				}
				return refusal
			}
			t.Cleanup(func() { delete(checks, r) })
			r.AddResultCheck("test", hookOf(r))

			if err := c.run(r); err == nil || !strings.Contains(err.Error(), "refused by the test") {
				t.Errorf("the refusal did not come back: %v", err)
			}
			if calls != 1 {
				t.Errorf("the check ran %d times", calls)
			}
			if b, _ := os.ReadFile(file); string(b) != before {
				t.Error("the file on disk changed")
			}
			if _, err := os.Stat(file + ".orchestra.bak"); err == nil {
				t.Error("a refused write left a backup")
			}
			if r.HasStagedChanges() {
				t.Error("the refused text is staged")
			}
			refusal = nil
			if err := c.run(r); err != nil {
				t.Errorf("the write the check lets through: %v", err)
			}
		})
	}
}

// checks holds what a runner's test check does now.
var checks = map[*tools.Runner]tools.ResultCheck{}

func hookOf(r *tools.Runner) tools.ResultCheck {
	return func(ctx context.Context, rel, before, after string) error { return checks[r](ctx, rel, before, after) }
}

func TestResultChecks_Order(t *testing.T) {
	ctx := context.Background()
	r := newDryRunRunner(t)
	write := func(name string) error {
		_, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: name, Content: "x\n"})
		return err
	}
	if err := write("plain.txt"); err != nil {
		t.Fatalf("without added checks: %v", err)
	}
	var ran []string
	first := errors.New("the first says no")
	r.AddResultCheck("one", func(context.Context, string, string, string) error { ran = append(ran, "one"); return first })
	r.AddResultCheck("two", func(context.Context, string, string, string) error { ran = append(ran, "two"); return nil })
	if err := write("a.txt"); !errors.Is(err, first) || strings.Join(ran, " ") != "one" {
		t.Errorf("ran %v: %v", ran, err)
	}
	first, ran = nil, nil
	if err := write("a.txt"); err != nil || strings.Join(ran, " ") != "one two" {
		t.Errorf("ran %v: %v", ran, err)
	}
	for _, name := range []string{"one", "records"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was added twice", name)
				}
			}()
			r.AddResultCheck(name, func(context.Context, string, string, string) error { return nil })
		}()
	}
}

// A rename in the overlay asks about every file under its new name before the
// first is moved, whoever calls it.
func TestCheckResult_AStagedRenameIsAskedFirst(t *testing.T) {
	ctx := context.Background()
	r := newDryRunRunner(t)
	for _, name := range []string{"prep/a.txt", "prep/b.txt"} {
		if _, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: name, Content: name}); err != nil {
			t.Fatal(err)
		}
	}
	no := errors.New("not there")
	r.AddResultCheck("test", func(_ context.Context, rel, before, after string) error {
		if rel == "to/b.txt" {
			if before != "" || after != "prep/b.txt" {
				t.Errorf("%q to %q", before, after)
			}
			return no
		}
		return nil
	})
	if _, err := r.FSRename(ctx, tools.FSRenameRequest{Path: "prep", NewPath: "to"}); !errors.Is(err, no) {
		t.Errorf("the rename: %v", err)
	}
	if got := r.StagedFileContent(ctx); len(got) != 2 || got["prep/a.txt"] == "" || got["prep/b.txt"] == "" {
		t.Errorf("a refused rename left %v", got)
	}
}

// The patches of one answer are staged together or not at all, and one may
// build on what another before it left.
func TestApplyPatchesToStaged_AllOrNone(t *testing.T) {
	ctx := context.Background()
	r := newDryRunRunner(t)
	if err := os.WriteFile(filepath.Join(r.WorkspaceRoot(), "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	no := errors.New("no")
	r.AddResultCheck("test", func(_ context.Context, rel, _, _ string) error {
		if rel == "b.txt" {
			return no
		}
		return nil
	})
	change := func(from, to string) patches.Patch {
		return patches.Patch{Type: patches.TypeFileSearchReplace, Path: "a.txt", Search: from, Replace: to}
	}
	create := patches.Patch{Type: patches.TypeFileWriteAtomic, Path: "b.txt", Content: "x\n", Conditions: &patches.WriteAtomicConditions{MustNotExist: true}}
	if err := r.ApplyPatchesToStaged(ctx, []patches.Patch{change("one", "two"), create}); !errors.Is(err, no) {
		t.Errorf("the refusal: %v", err)
	}
	if r.HasStagedChanges() {
		t.Errorf("staged %v", r.StagedFileContent(ctx))
		r.ClearStaged()
	}
	if err := r.ApplyPatchesToStaged(ctx, []patches.Patch{change("one", "two"), change("two", "three")}); err != nil {
		t.Fatal(err)
	}
	if got := r.StagedFileContent(ctx)["a.txt"]; got != "three\n" {
		t.Errorf("a.txt is %q", got)
	}
}
