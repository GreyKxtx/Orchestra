package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// newDefaultPreview is a preview over files, with the exclude_dirs a new
// project gets.
func newDefaultPreview(t *testing.T, files map[string]string) (*Runner, string) {
	t.Helper()
	root := t.TempDir()
	writeUnder(t, root, files)
	r, err := NewRunner(root, RunnerOptions{DryRun: true, BlockExecInDryRun: true, ShadowExec: true, ExcludeDirs: config.DefaultConfig(root).ExcludeDirs})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, root
}

func readUnder(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "missing: " + err.Error()
	}
	return string(b)
}

func editIn(t *testing.T, r *Runner, path, search, replace string) {
	t.Helper()
	if _, err := r.FSEdit(context.Background(), FSEditRequest{Path: path, Search: search, Replace: replace}); err != nil {
		t.Fatal(err)
	}
}

func execIn(t *testing.T, r *Runner, mode, file string) *ExecRunResponse {
	t.Helper()
	resp, err := r.ExecRun(context.Background(), helperCommand(t, mode, file))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// A staged edit is the user's to accept wherever the file lies: a directory
// the project excludes was a link to the user's own, and bringing the shadow
// up to date wrote the edit through it, then deleted the file.
func TestShadow_AStagedEditUnderAnExcludedDirStaysStaged(t *testing.T) {
	for _, path := range []string{"internal/build/build.go", "node_modules/dep/data.txt", "vendor/dep/dep.go"} {
		t.Run(path, func(t *testing.T) {
			const mine = "package build // users\n"
			r, root := newDefaultPreview(t, map[string]string{"a.txt": "a\n", path: mine})
			if strings.HasPrefix(path, "vendor/") {
				r.excludeDirs = append(r.excludeDirs, "vendor")
			}
			editIn(t, r, path, "users", "models")
			for i := 0; i < 2; i++ {
				execIn(t, r, "cat-file", "a.txt")
				if got := readUnder(t, root, path); got != mine {
					t.Fatalf("a preview command wrote the staged edit to the workspace: %q", got)
				}
			}
			if got := len(r.overlayAt(context.Background()).PendingOps()); got != 1 {
				t.Fatalf("pending = %d, want the edit", got)
			}
			// Dropped, and the shadow brought up to date again and again.
			for i := 0; i < 3; i++ {
				r.ClearStaged()
				if _, _, err := r.VerificationRoot(context.Background()); err != nil {
					t.Fatal(err)
				}
				if got := readUnder(t, root, path); got != mine {
					t.Fatalf("after the edit was dropped the workspace holds %q", got)
				}
			}
		})
	}
}

// What a command writes where a build puts its output stays in the preview.
func TestShadow_ABuildLeavesTheWorkspacesOutputAlone(t *testing.T) {
	r, root := newDefaultPreview(t, map[string]string{"a.txt": "a\n", "dist/app.js": "the user's build\n"})
	if resp := execIn(t, r, "cat-file", "dist/app.js"); !strings.HasPrefix(resp.Stdout, "the user's build\n") {
		t.Fatalf("the command does not see dist: %q", resp.Stdout)
	}
	resp := execIn(t, r, "write-file", "dist/app.js")
	if got := readUnder(t, root, "dist/app.js"); got != "the user's build\n" {
		t.Fatalf("a preview command overwrote the workspace's dist/app.js: %q", got)
	}
	if n := len(r.overlayAt(context.Background()).PendingOps()); n != 0 {
		t.Fatalf("a build's output is staged as an edit: %d", n)
	}
	if !strings.Contains(resp.Stderr, "dist/app.js") || strings.Contains(resp.Stderr, "deleted") {
		t.Errorf("the note = %q, want dist/app.js left in the preview", resp.Stderr)
	}
	// The next command reads what this one built, and the note is not repeated.
	resp = execIn(t, r, "cat-file", "dist/app.js")
	if !strings.HasPrefix(resp.Stdout, "from command\n") || strings.Contains(resp.Stderr, "dist/app.js") {
		t.Errorf("stdout %q, stderr %q", resp.Stdout, resp.Stderr)
	}
}

// A command that changes a file the turn itself staged changes the turn's
// edit, in an excluded directory as anywhere.
func TestShadow_ACommandGoesOnWithTheTurnsEditInAnExcludedDir(t *testing.T) {
	r, root := newDefaultPreview(t, map[string]string{"build/gen.txt": "one\n"})
	editIn(t, r, "build/gen.txt", "one", "two")
	resp := execIn(t, r, "write-file", "build/gen.txt")
	if got := r.StagedFileContent(context.Background())["build/gen.txt"]; got != "from command\n" {
		t.Fatalf("staged = %q (%s)", got, resp.Stderr)
	}
	if got := readUnder(t, root, "build/gen.txt"); got != "one\n" {
		t.Fatalf("on disk = %q", got)
	}
}

// Directories too large to copy, and edits under a linked one, are out of a
// command's sight; it is told, once.
func TestShadow_SaysWhatACommandCannotSee(t *testing.T) {
	prev := shadowMaxExcludedFiles
	shadowMaxExcludedFiles = 2
	t.Cleanup(func() { shadowMaxExcludedFiles = prev })
	r, _ := newDefaultPreview(t, map[string]string{
		"a.txt": "a\n", "dist/1": "1", "dist/2": "2", "dist/3": "3", "node_modules/dep/index.js": "x\n",
	})
	editIn(t, r, "node_modules/dep/index.js", "x", "y")
	resp := execIn(t, r, "cat-file", "a.txt")
	for _, want := range []string{"dist", "node_modules/dep/index.js"} {
		if !strings.Contains(resp.Stderr, want) {
			t.Errorf("the note does not name %s: %q", want, resp.Stderr)
		}
	}
	if resp = execIn(t, r, "cat-file", "a.txt"); strings.Contains(resp.Stderr, "dist") || strings.Contains(resp.Stderr, "node_modules") {
		t.Errorf("told again: %q", resp.Stderr)
	}
}

// A plan the turn staged under .orchestra is there after a command.
func TestShadow_AStagedPlanIsNotReportedDeleted(t *testing.T) {
	r, _ := newDefaultPreview(t, map[string]string{"a.txt": "a\n"})
	if _, err := r.FSWrite(context.Background(), FSWriteRequest{Path: ".orchestra/plans/p.md", Content: "# plan\n", MustNotExist: true}); err != nil {
		t.Fatal(err)
	}
	if resp := execIn(t, r, "cat-file", "a.txt"); strings.Contains(resp.Stderr, "deleted") {
		t.Errorf("note = %q", resp.Stderr)
	}
}

// The edit a command made is a change to the version the command read: what
// the user saved while it ran is not overwritten when it is accepted.
func TestShadow_ACommandsEditGuardsTheVersionItRead(t *testing.T) {
	r, root := newShadowRunner(t)
	overlay := r.overlayAt(context.Background())
	sh, err := r.shadowFor(context.Background(), overlay)
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.sync(context.Background(), overlay); err != nil {
		t.Fatal(err)
	}
	writeUnder(t, sh.Root(), map[string]string{"a.txt": "disk formatted\n"})
	writeUnder(t, root, map[string]string{"a.txt": "disk\nthe user's new line\n"})
	sh.collect(context.Background(), overlay, r.fsTools)
	pending := overlay.PendingOps()
	if len(pending) != 1 {
		t.Fatalf("pending = %v", pending)
	}
	if got, want := pending[0].WriteAtomic.Conditions.FileHash, fsutil.ComputeSHA256([]byte("disk\n")); got != want {
		t.Fatal("the edit is guarded by a version the command never saw")
	}
}
