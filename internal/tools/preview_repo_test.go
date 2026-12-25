package tools_test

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
)

// The git and gh tools work on the user's repository; exec.shadow gives bash a
// copy to run in and gives them none. Whether a preview refuses them must
// therefore not depend on it.

// repoFixture is a repository with a local bare remote, a commit the remote
// does not have, a second branch, a changed and an untracked file, a worktree
// Orchestra manages and one whose directory is gone.
type repoFixture struct{ root, remote string }

func newRepoFixture(t *testing.T) repoFixture {
	t.Helper()
	requireGit(t)
	f := repoFixture{root: t.TempDir(), remote: filepath.Join(t.TempDir(), "origin.git")}
	if out, err := exec.Command("git", "init", "--bare", "-q", f.remote).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	gitRepoWith(t, f.root, map[string]string{"main.go": "package main\n", ".gitignore": ".orchestra/\n"})
	gitRun(t, f.root, "branch", "-M", "main")
	gitRun(t, f.root, "remote", "add", "origin", f.remote)
	gitRun(t, f.root, "push", "-q", "-u", "origin", "main")
	gitRun(t, f.root, "branch", "other")
	gitRun(t, f.root, "commit", "-q", "--allow-empty", "-m", "unpushed")

	plain, err := tools.NewRunner(f.root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mustCall(t, plain, "git.worktree.add", map[string]any{"name": "kept"})
	mustCall(t, plain, "git.worktree.add", map[string]any{"name": "gone"})
	if err := plain.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(f.root, ".orchestra", "worktrees", "gone")); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"main.go": "package main // changed\n", "new.go": "package main\n"} {
		if err := os.WriteFile(filepath.Join(f.root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// state is everything the tools below could change.
func (f repoFixture) state(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(f.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join([]string{
		"on " + gitOut(t, f.root, "symbolic-ref", "HEAD"),
		gitOut(t, f.root, "for-each-ref"),
		gitOut(t, f.root, "worktree", "list", "--porcelain"),
		gitOut(t, f.root, "status", "--porcelain"),
		"main.go: " + string(text),
		"remote: " + gitOut(t, f.remote, "for-each-ref"),
	}, "\n")
}

// stubGH puts a gh first on PATH that does nothing, so no test reaches GitHub.
func stubGH(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	name, script := "gh", "#!/bin/sh\necho https://example.invalid/pull/1\n"
	if runtime.GOOS == "windows" {
		name, script = "gh.cmd", "@echo https://example.invalid/pull/1\r\n"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

var repoChanges = []struct {
	name, tool, args string
}{
	{"commit", "git.commit", `{"message":"m","add":["."]}`},
	{"create a branch", "git.branch", `{"create":"made"}`},
	{"delete a branch", "git.branch", `{"delete":"other"}`},
	{"switch the branch", "git.checkout", `{"ref":"other"}`},
	{"switch to a new branch", "git.checkout", `{"new_branch":"made"}`},
	{"restore a file", "git.checkout", `{"paths":["main.go"]}`},
	{"push", "git.push", `{"remote":"origin","branch":"main"}`},
	{"add a worktree", "git.worktree.add", `{"name":"made"}`},
	{"remove a worktree", "git.worktree.remove", `{"name":"kept","force":true}`},
	{"prune worktrees", "git.worktree.prune", `{}`},
	{"open a pull request", "gh.pr.create", `{"title":"t","body":"b"}`},
}

// coreRunner is a runner as the core makes it.
func coreRunner(t *testing.T, root string, shadow bool) *tools.Runner {
	t.Helper()
	r, err := tools.NewRunner(root, tools.RunnerOptions{BlockExecInDryRun: true, ShadowExec: shadow})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func TestAPreviewLeavesTheRepositoryAlone(t *testing.T) {
	stubGH(t)
	for name, shadow := range map[string]bool{"commands in a copy": true, "commands refused": false} {
		t.Run(name, func(t *testing.T) {
			f := newRepoFixture(t)
			r := coreRunner(t, f.root, shadow)
			turn := r.NewTurn(tools.TurnOptions{DryRun: true})
			defer turn.Close()
			ctx := tools.WithTurn(context.Background(), turn)
			before := f.state(t)
			for _, c := range repoChanges {
				out, err := r.Call(ctx, c.tool, json.RawMessage(c.args))
				if err == nil {
					t.Errorf("%s: %s ran in a preview: %s", c.name, c.tool, out)
				} else {
					// The model has to learn what is wrong with the call and what
					// to say; that commands cannot run is not true with a copy.
					for _, want := range []string{c.tool, "real repository", "dry-run preview", "ell the user"} {
						if !strings.Contains(err.Error(), want) {
							t.Errorf("%s: the refusal does not say %q: %v", c.name, want, err)
						}
					}
					if strings.Contains(err.Error(), "commands cannot run") {
						t.Errorf("%s: the refusal speaks of commands: %v", c.name, err)
					}
				}
				if after := f.state(t); after != before {
					t.Errorf("%s changed the repository in a preview:\n%s\nbefore:\n%s", c.name, after, before)
					before = after
				}
			}
			for _, tool := range []string{"git.status", "git.log", "git.diff", "git.branch", "git.worktree.list"} {
				if _, err := r.Call(ctx, tool, json.RawMessage(`{}`)); err != nil {
					t.Errorf("%s only reads and must work in a preview: %v", tool, err)
				}
			}
		})
	}
}

// What a turn that applies may do has not changed.
func TestATurnThatAppliesChangesTheRepository(t *testing.T) {
	stubGH(t)
	for _, c := range repoChanges {
		t.Run(c.name, func(t *testing.T) {
			f := newRepoFixture(t)
			r := coreRunner(t, f.root, true)
			turn := r.NewTurn(tools.TurnOptions{DryRun: true, Apply: true})
			defer turn.Close()
			before := f.state(t)
			_, err := r.Call(tools.WithTurn(context.Background(), turn), c.tool, json.RawMessage(c.args))
			if err != nil && (c.tool != "gh.pr.create" || strings.Contains(err.Error(), "preview")) {
				t.Fatalf("%s: %v", c.tool, err)
			}
			if c.tool != "gh.pr.create" && f.state(t) == before {
				t.Errorf("%s changed nothing", c.tool)
			}
		})
	}
}

// Every other way to a commit that is no preview of the core.
func TestWhoElseMayCommit(t *testing.T) {
	blocked := tools.RunnerOptions{BlockExecInDryRun: true}
	shadowed := tools.RunnerOptions{BlockExecInDryRun: true, ShadowExec: true}
	for name, c := range map[string]struct {
		opts tools.RunnerOptions
		turn *tools.TurnOptions
	}{
		"a turn that applies, no copy":      {blocked, &tools.TurnOptions{DryRun: true, Apply: true}},
		"a run that applies at its end":     {shadowed, &tools.TurnOptions{DryRun: true, Apply: true, AtEnd: true}},
		"the client's own call, no turn":    {shadowed, nil},
		"a preview at the terminal":         {tools.RunnerOptions{}, &tools.TurnOptions{DryRun: true}},
		"a preview at the terminal, shadow": {tools.RunnerOptions{ShadowExec: true}, &tools.TurnOptions{DryRun: true}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			gitRepoWith(t, root, map[string]string{"main.go": "package main\n"})
			r, err := tools.NewRunner(root, c.opts)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Close() })
			ctx := context.Background()
			if c.turn != nil {
				turn := r.NewTurn(*c.turn)
				defer turn.Close()
				ctx = tools.WithTurn(ctx, turn)
			}
			if err := os.WriteFile(filepath.Join(root, "new.go"), []byte("package main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Call(ctx, "git.commit", json.RawMessage(`{"message":"landed","add":["new.go"]}`)); err != nil {
				t.Fatal(err)
			}
			if got := gitOut(t, root, "log", "-1", "--pretty=%s"); got != "landed" {
				t.Errorf("the last commit is %q", got)
			}
		})
	}
}

// A project opened from a linked worktree, or a submodule, has a .git that is
// a file naming the repository. The copy leaves it out like the directory:
// with it, git in the copy would work on the real repository.
func TestTheCopyOfALinkedWorktreeHasNoRepository(t *testing.T) {
	main := t.TempDir()
	gitRepoWith(t, main, map[string]string{"main.go": "package main\n"})
	root := filepath.Join(t.TempDir(), "linked")
	gitRun(t, main, "worktree", "add", "-q", "-b", "linked", root)
	r := coreRunner(t, root, true)
	turn := r.NewTurn(tools.TurnOptions{DryRun: true})
	defer turn.Close()
	ctx := tools.WithTurn(context.Background(), turn)
	head := gitOut(t, root, "rev-parse", "HEAD")

	out, err := r.Call(ctx, "bash", json.RawMessage(`{"command":"git","args":["commit","-q","--allow-empty","-m","from the copy"]}`))
	if got := gitOut(t, root, "rev-parse", "HEAD"); got != head {
		t.Errorf("a command in a preview's copy committed to the real repository (%v): %s", err, out)
	}
	copied, inShadow, err := r.VerificationRoot(ctx)
	if err != nil || !inShadow {
		t.Fatalf("no copy: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(copied, "main.go")); err != nil {
		t.Errorf("the copy has no main.go: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(copied, ".git")); err == nil {
		t.Error("the copy holds the worktree's .git file")
	}
}
