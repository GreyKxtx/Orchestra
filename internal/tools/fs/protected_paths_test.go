package fs_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
)

const gitConfig = "[core]\n\trepositoryformatversion = 0\n"

// protectedRunner is a workspace with a repository, a nested one, a worktree
// (its .git is a file), a link into .git and the project's credentials.
func protectedRunner(t *testing.T, dryRun bool) (*tools.Runner, string) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		".git/config":            gitConfig,
		".git/hooks/keep":        "",
		"vendor/lib/.git/config": gitConfig,
		"tree/.git":              "gitdir: ../.git/worktrees/tree\n",
		"payload":                "#!/bin/sh\necho hi\n",
		".github/ci.yml":         "on: push\n",
		".gitignore":             "bin/\n",
		".orchestra.env":         "OPENAI_API_KEY=sk-secret\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "docs")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Join(root, ".git")).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(".git", link); err != nil {
		t.Fatal(err)
	}
	r, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: dryRun})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, root
}

// snapshot is every file of the workspace but the runtime's own.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if err != nil || strings.HasPrefix(rel, ".orchestra/") || !d.Type().IsRegular() {
			return nil
		}
		b, _ := os.ReadFile(p)
		out[rel] = string(b)
		return nil
	})
	return out
}

// A file written under .git runs at the next git command: a hook, or
// core.fsmonitor in its config. No tool that writes files gets there, by any
// spelling, applied or staged.
func TestGitDirIsNotWrittenByFileTools(t *testing.T) {
	paths := []string{
		".git/hooks/pre-commit", ".git/config", "./.git/config", "src/../.git/config", ".GIT/config", ".Git/hooks/x",
		"vendor/lib/.git/config", "vendor/lib/.git/hooks/x", "tree/.git", "new/.git", "new/.git/config",
		"docs/config", "docs/hooks/x",
		".git./config", ".git /config", ".git::$INDEX_ALLOCATION/config",
	}
	for _, dryRun := range []bool{false, true} {
		for _, p := range paths {
			r, root := protectedRunner(t, dryRun)
			before := snapshot(t, root)
			in := func(v map[string]any) json.RawMessage { b, _ := json.Marshal(v); return b }
			calls := []struct {
				tool  string
				input json.RawMessage
			}{
				{"write", in(map[string]any{"path": p, "content": "x", "must_not_exist": true})},
				{"edit", in(map[string]any{"path": p, "search": "repositoryformatversion = 0", "replace": "fsmonitor = calc"})},
				{"fs.delete", in(map[string]any{"path": p})},
				{"fs.rename", in(map[string]any{"path": p, "new_path": "taken"})},
				{"fs.rename", in(map[string]any{"path": "payload", "new_path": p})},
			}
			for _, c := range calls {
				if out, err := r.Call(context.Background(), c.tool, c.input); err == nil {
					t.Errorf("dryRun=%v: %s %s went through: %s", dryRun, c.tool, c.input, out)
				} else if existing := p == ".git/config" || p == "docs/config" || p == "tree/.git"; existing && !strings.Contains(err.Error(), "git") {
					t.Errorf("%s %s: the refusal does not say why: %v", c.tool, c.input, err)
				}
			}
			patch := patches.Patch{Type: patches.TypeFileWriteAtomic, Path: p, Content: "x", Conditions: &patches.WriteAtomicConditions{MustNotExist: true}}
			if _, err := r.ApplyPatchesToStaged(context.Background(), []patches.Patch{patch}); err == nil {
				t.Errorf("dryRun=%v: a final patch for %s was staged", dryRun, p)
			}
			for _, op := range []ops.AnyOp{
				{Op: ops.OpFileWriteAtomic, Path: p, WriteAtomic: &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: p, Content: "x", Conditions: ops.WriteAtomicConditions{MustNotExist: true}}},
				{Op: ops.OpFileMkdirAll, Path: p, MkdirAll: &ops.MkdirAllOp{Op: ops.OpFileMkdirAll, Path: p}},
			} {
				if _, err := r.FSApplyOps(context.Background(), tools.FSApplyOpsRequest{Ops: []ops.AnyOp{op}}); err == nil {
					t.Errorf("dryRun=%v: %s %s was applied", dryRun, op.Op, p)
				}
			}
			after := snapshot(t, root)
			for f, body := range after {
				if before[f] != body {
					t.Errorf("dryRun=%v %s: %s changed", dryRun, p, f)
				}
			}
			for f := range before {
				if _, ok := after[f]; !ok {
					t.Errorf("dryRun=%v %s: %s is gone", dryRun, p, f)
				}
			}
			_ = r.Close()
		}
	}
}

// Deleting a directory deletes the repositories in it, history and all.
func TestADirectoryWithARepositoryIsNotDeleted(t *testing.T) {
	for _, p := range []string{".", "vendor", "vendor/lib", "tree"} {
		r, root := protectedRunner(t, false)
		in, _ := json.Marshal(map[string]any{"path": p, "recursive": true})
		if _, err := r.Call(context.Background(), "fs.delete", in); err == nil || !strings.Contains(err.Error(), "git") {
			t.Errorf("fs.delete %s: %v", p, err)
		}
		if _, err := os.Stat(filepath.Join(root, "vendor", "lib", ".git", "config")); err != nil {
			t.Errorf("fs.delete %s took the repository: %v", p, err)
		}
	}
}

// What only looks like it stays writable.
func TestFilesNamedLikeGitAreOrdinary(t *testing.T) {
	r, root := protectedRunner(t, false)
	for _, p := range []string{".gitattributes", ".github/workflows/x.yml", "git/config", "my.git/config", "vendor/lib/a.txt", ".gitkeep"} {
		in, _ := json.Marshal(map[string]any{"path": p, "content": "x\n", "must_not_exist": true})
		if _, err := r.Call(context.Background(), "write", in); err != nil {
			t.Errorf("write %s: %v", p, err)
		}
	}
	in, _ := json.Marshal(map[string]any{"path": ".github", "recursive": true})
	if _, err := r.Call(context.Background(), "fs.delete", in); err != nil {
		t.Errorf("fs.delete .github: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".github")); err == nil {
		t.Error(".github is still there")
	}
}

// The final answer's patches meet the path rules of the tools: they staged
// the project's credentials and read files outside the workspace.
func TestFinalPatchesMeetThePathRules(t *testing.T) {
	r, root := protectedRunner(t, true)
	outside := filepath.Join(filepath.Dir(root), "outside.txt")
	if err := os.WriteFile(outside, []byte("private\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	for _, p := range []patches.Patch{
		{Type: patches.TypeFileSearchReplace, Path: ".orchestra.env", Search: "sk-secret", Replace: "sk-other"},
		{Type: patches.TypeFileWriteAtomic, Path: ".orchestra.local.yml", Content: "x", Conditions: &patches.WriteAtomicConditions{MustNotExist: true}},
		{Type: patches.TypeFileSearchReplace, Path: "../outside.txt", Search: "private", Replace: "public"},
	} {
		if _, err := r.ApplyPatchesToStaged(context.Background(), []patches.Patch{p}); err == nil {
			t.Errorf("%s was staged", p.Path)
		}
	}
	for _, name := range []string{".orchestra.env", ".orchestra.local.yml"} {
		op := ops.AnyOp{Op: ops.OpFileWriteAtomic, Path: name, WriteAtomic: &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: name, Content: "x"}}
		if _, err := r.FSApplyOps(context.Background(), tools.FSApplyOpsRequest{Ops: []ops.AnyOp{op}}); err == nil {
			t.Errorf("an op wrote %s", name)
		}
	}
	if got := snapshot(t, root)[".orchestra.env"]; got != "OPENAI_API_KEY=sk-secret\n" {
		t.Errorf(".orchestra.env = %q", got)
	}
	// One file has one staged version, however its path is spelled.
	if _, err := r.ApplyPatchesToStaged(context.Background(), []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "./payload", Search: "echo hi", Replace: "echo ho"}}); err != nil {
		t.Fatal(err)
	}
	if got, ok := r.EffectiveContent("payload"); !ok || !strings.Contains(got, "echo ho") {
		t.Errorf("staged under another name: %q %v", got, ok)
	}
}
