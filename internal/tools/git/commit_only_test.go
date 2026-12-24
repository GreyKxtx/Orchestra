package git

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/protocol"
)

// commitRepo is a repository with one commit and what the tests ask git.
type commitRepo struct {
	t    *testing.T
	c    *Client
	root string
}

func newCommitRepo(t *testing.T) *commitRepo {
	t.Helper()
	skipIfNoGit(t)
	c, root := newGitClient(t)
	initGitRepo(t, root)
	r := &commitRepo{t: t, c: c, root: root}
	r.git("config", "core.autocrlf", "false")
	return r
}

func (r *commitRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *commitRepo) write(name, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *commitRepo) remove(name string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.root, name)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *commitRepo) hook(name, script string) {
	r.t.Helper()
	dir := filepath.Join(r.root, ".git", "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func (r *commitRepo) only(paths ...string) (*GitCommitResponse, error) {
	return r.c.GitCommit(r.t.Context(), GitCommitRequest{Message: "chosen", Add: paths, Only: true})
}

func (r *commitRepo) mustOnly(paths ...string) *GitCommitResponse {
	r.t.Helper()
	resp, err := r.only(paths...)
	if err != nil {
		r.t.Fatalf("commit of %q: %v", paths, err)
	}
	return resp
}

// committed is what the last commit changed, one "A name" a line.
func (r *commitRepo) committed(want ...string) {
	r.t.Helper()
	r.same("committed", r.git("show", "--root", "--no-renames", "--format=", "--name-status", "HEAD"), want)
}

func (r *commitRepo) staged(want ...string) {
	r.t.Helper()
	r.same("staged", r.git("diff", "--cached", "--no-renames", "--name-status"), want)
}

func (r *commitRepo) same(what, out string, want []string) {
	r.t.Helper()
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l != "" {
			got = append(got, strings.ReplaceAll(l, "\t", " "))
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		r.t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func (r *commitRepo) noLocks() {
	r.t.Helper()
	locks, _ := filepath.Glob(filepath.Join(r.root, ".git", "*.lock"))
	if len(locks) > 0 {
		r.t.Errorf("locks left behind: %q", locks)
	}
}

func says(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one that says %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not say %q", err, want)
	}
}

func TestGitCommit_OnlyThePathsGiven(t *testing.T) {
	t.Run("a new file", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.write("b.txt", "b")
		r.git("add", "a.txt")
		resp := r.mustOnly("b.txt")
		r.committed("A b.txt")
		r.staged("A a.txt")
		if head := r.git("rev-parse", "HEAD"); resp.Hash == "" || !strings.HasPrefix(head, resp.Hash) {
			t.Errorf("hash %q, HEAD %q", resp.Hash, head)
		}
	})
	t.Run("a changed file", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.git("add", "a.txt")
		r.write("readme.txt", "changed\n")
		r.mustOnly("readme.txt")
		r.committed("M readme.txt")
		r.staged("A a.txt")
	})
	t.Run("a deleted file", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.git("add", "a.txt")
		r.remove("readme.txt")
		r.mustOnly("readme.txt")
		r.committed("D readme.txt")
		r.staged("A a.txt")
	})
	t.Run("a deletion already staged", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.git("add", "a.txt")
		r.git("rm", "-q", "readme.txt")
		r.mustOnly("readme.txt")
		r.committed("D readme.txt")
		r.staged("A a.txt")
	})
	t.Run("a renamed file by both names", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.git("add", "a.txt")
		if err := os.Rename(filepath.Join(r.root, "readme.txt"), filepath.Join(r.root, "about.txt")); err != nil {
			t.Fatal(err)
		}
		r.mustOnly("readme.txt", "about.txt")
		r.committed("D readme.txt", "A about.txt")
		r.staged("A a.txt")
	})
	t.Run("a folder", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("a.txt", "a")
		r.write("src/one.txt", "1")
		r.write("src/deep/two.txt", "2")
		r.mustOnly("src")
		r.committed("A src/one.txt", "A src/deep/two.txt")
	})
	t.Run("a workspace inside the repository", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("sub/b.txt", "b")
		r.write("b.txt", "not this one")
		r.git("add", "b.txt")
		c := NewClient(filepath.Join(r.root, "sub"))
		if _, err := c.GitCommit(t.Context(), GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: true}); err != nil {
			t.Fatal(err)
		}
		r.committed("A sub/b.txt")
		r.staged("A b.txt")
	})
}

// A path is the name of one file, whatever characters are in it.
func TestGitCommit_OnlyTakesPathsLiterally(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a[1].txt", "x")
	r.write("a1.txt", "x")
	r.write("--amend", "x")
	r.mustOnly("a[1].txt", "--amend")
	r.committed("A a[1].txt", "A --amend")

	if runtime.GOOS == "windows" {
		return // no such names there
	}
	r.write("*.go", "x")
	r.write("main.go", "x")
	r.write(":(top)x", "x")
	r.write("x", "x")
	r.mustOnly("*.go", ":(top)x")
	r.committed("A *.go", "A :(top)x")
}

func TestGitCommit_OnlyFirstCommit(t *testing.T) {
	skipIfNoGit(t)
	c, root := newGitClient(t)
	r := &commitRepo{t: t, c: c, root: root}
	r.git("init", "-b", "main")
	r.git("config", "user.email", "test@example.com")
	r.git("config", "user.name", "Test")
	r.write("a.txt", "a")
	r.write("b.txt", "b")
	r.git("add", "a.txt")

	r.hook("pre-commit", "exit 1")
	if _, err := r.only("b.txt"); err == nil {
		t.Fatal("the hook refused and the commit says it is made")
	}
	if got := r.git("ls-files"); got != "a.txt\n" {
		t.Errorf("index after a refused first commit: %q", got)
	}
	r.hook("pre-commit", "exit 0")

	resp := r.mustOnly("b.txt")
	r.committed("A b.txt")
	r.staged("A a.txt")
	if head := r.git("rev-parse", "HEAD"); resp.Hash == "" || !strings.HasPrefix(head, resp.Hash) {
		t.Errorf("hash %q, HEAD %q", resp.Hash, head)
	}
}

func TestGitCommit_OnlyRefuses(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a.txt", "a")
	r.git("add", "a.txt")
	r.write("b.txt", "b")
	r.write(".gitignore", ".orchestra/\nignored.txt\n")
	r.write("ignored.txt", "x")
	r.write(".orchestra.local.yml", "k: v")
	head := r.git("rev-parse", "HEAD")
	outside, err := filepath.Abs(filepath.Join(r.root, "..", "x.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"nothing", nil, "no files"},
		{"blank names", []string{" ", ""}, "no files"},
		{"everything", []string{"."}, "whole workspace"},
		{"everything by another name", []string{"b.txt", "sub/.."}, "whole workspace"},
		{"everything by its full name", []string{r.root}, "whole workspace"},
		{"a path out of the workspace", []string{"b.txt", "../x.txt"}, "escapes workspace"},
		{"a full path out of the workspace", []string{outside}, "escapes workspace"},
		{"a credential file", []string{".orchestra.local.yml"}, "credential"},
		{"a file that is not there", []string{"b.txt", "missing.txt"}, "missing.txt"},
		{"an ignored file", []string{"ignored.txt"}, "ignored.txt"},
		{"an unchanged file", []string{"readme.txt"}, "no changes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := r.only(tc.paths...)
			says(t, err, tc.want)
			if now := r.git("rev-parse", "HEAD"); now != head {
				t.Fatal("a commit was made")
			}
			r.staged("A a.txt")
			if got := r.git("status", "--short", "b.txt"); got != "?? b.txt\n" {
				t.Errorf("b.txt was untouched, now %q", got)
			}
		})
	}
}

// A folder is committed without the files Orchestra keeps out of history,
// whether or not the project ignores them.
func TestGitCommit_OnlyAFolderLeavesOrchestrasOwnFiles(t *testing.T) {
	r := newCommitRepo(t)
	r.write(".gitignore", "")
	r.git("commit", "-qam", "nothing ignored")
	r.write("sub/b.txt", "b")
	r.write("sub/.orchestra.local.yml", "k: v")
	r.mustOnly("sub")
	r.committed("A sub/b.txt")
}

func TestGitCommit_OnlyWithoutARepository(t *testing.T) {
	skipIfNoGit(t)
	c, root := newGitClient(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	if err := os.WriteFile(filepath.Join(root, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := c.GitCommit(t.Context(), GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: true})
	says(t, err, "not a git repository")
}

func TestGitCommit_OnlyDuringAMerge(t *testing.T) {
	r := newCommitRepo(t)
	r.git("switch", "-q", "-c", "side")
	r.write("side.txt", "s")
	r.git("add", "side.txt")
	r.git("commit", "-q", "-m", "side")
	r.git("switch", "-q", "main")
	r.git("merge", "-q", "--no-ff", "--no-commit", "side")
	r.write("b.txt", "b")
	_, err := r.only("b.txt")
	says(t, err, "merge")
	r.staged("A side.txt")
}

// What a refusing hook leaves is what was there: others' staged files, the
// half of a chosen file somebody staged, and a new file still unknown to git.
func TestGitCommit_OnlyAHookThatRefusesChangesNothing(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a.txt", "a")
	r.write("readme.txt", "staged half\n")
	r.git("add", "a.txt", "readme.txt")
	r.write("readme.txt", "staged half\nand more\n")
	r.write("b.txt", "b")
	r.hook("pre-commit", "echo 'the check says no' >&2\nexit 1")
	head := r.git("rev-parse", "HEAD")

	_, err := r.only("readme.txt", "b.txt")
	says(t, err, "the check says no")
	if now := r.git("rev-parse", "HEAD"); now != head {
		t.Fatal("the hook was skipped")
	}
	r.staged("A a.txt", "M readme.txt")
	if got := r.git("show", ":readme.txt"); got != "staged half\n" {
		t.Errorf("the staged half is now %q", got)
	}
	if got := r.git("status", "--short", "b.txt"); got != "?? b.txt\n" {
		t.Errorf("b.txt was untracked, now %q", got)
	}
	r.noLocks()
}

// Stop during a hook that has minutes to go ends git and the hook, and leaves
// a repository that works.
func TestGitCommit_StopEndsTheHook(t *testing.T) {
	for _, only := range []bool{false, true} {
		name := "whole index"
		if only {
			name = "only"
		}
		t.Run(name, func(t *testing.T) {
			r := newCommitRepo(t)
			r.write("a.txt", "a")
			r.git("add", "a.txt")
			r.write("b.txt", "b")
			beat := filepath.Join(r.root, ".git", "beat")
			// The beat comes from a program the hook starts, not the hook
			// itself, and is bounded: a failure leaves nothing for long.
			r.hook("pre-commit", `sh -c 'i=0; while [ $i -lt 600 ]; do echo x >> .git/beat; sleep 0.1; i=$((i+1)); done'`)
			size := func() int64 {
				st, err := os.Stat(beat)
				if err != nil {
					return 0
				}
				return st.Size()
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			go func() {
				for end := time.Now().Add(20 * time.Second); size() == 0 && time.Now().Before(end); {
					time.Sleep(20 * time.Millisecond)
				}
				cancel()
			}()
			start := time.Now()
			_, err := r.c.GitCommit(ctx, GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: only})
			if took := time.Since(start); took > 35*time.Second {
				t.Errorf("the stop took %s", took)
			}
			if size() == 0 {
				t.Fatalf("the hook never ran: %v", err)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("a stopped commit answers %v", err)
			}
			// Off Windows a program is asked to end and has a moment to.
			time.Sleep(500 * time.Millisecond)
			before := size()
			time.Sleep(800 * time.Millisecond)
			if size() != before {
				t.Error("the hook goes on after the stop")
			}
			r.noLocks()
			if only {
				r.staged("A a.txt")
				if got := r.git("status", "--short", "b.txt"); got != "?? b.txt\n" {
					t.Errorf("b.txt was untracked, now %q", got)
				}
			}

			r.hook("pre-commit", "exit 0")
			r.mustOnly("b.txt")
			r.committed("A b.txt")
			r.staged("A a.txt")
		})
	}
}

// A stop in the hook that runs after the commit does not undo it, and is not
// told as a commit that failed.
func TestGitCommit_OnlyStoppedAfterTheCommit(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a.txt", "a")
	r.git("add", "a.txt")
	r.write("b.txt", "b")
	began := filepath.Join(r.root, ".git", "began")
	r.hook("post-commit", "echo x > .git/began\nsleep 40")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(began); err == nil {
				break
			}
		}
		cancel()
	}()
	resp, err := r.c.GitCommit(ctx, GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: true})
	if err != nil {
		t.Fatalf("the commit is made: %v", err)
	}
	if head := r.git("rev-parse", "HEAD"); resp.Hash == "" || !strings.HasPrefix(head, resp.Hash) {
		t.Errorf("hash %q, HEAD %q", resp.Hash, head)
	}
	r.committed("A b.txt")
	r.staged("A a.txt")
	r.noLocks()
}

// A lock that was there belongs to somebody else's git.
func TestGitCommit_OnlyLeavesAnothersLock(t *testing.T) {
	r := newCommitRepo(t)
	r.write("readme.txt", "changed\n")
	lock := filepath.Join(r.root, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := r.only("readme.txt")
	says(t, err, "index.lock")
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("another git's lock was removed: %v", err)
	}
}

// Only the commit waits for a project's checks.
func TestGitCommit_HasTimeForAProjectsChecks(t *testing.T) {
	if commitTimeout != 5*time.Minute {
		t.Errorf("a commit has %s", commitTimeout)
	}
}

// The model is not told of only: it is for the client's own button, and the
// tools' version stays with the schema.
func TestGitCommit_OnlyIsNotInTheModelsSchema(t *testing.T) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	raw, err := json.Marshal(ToolGitCommit().Function.Parameters)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if _, there := schema.Properties["only"]; there || len(schema.Properties) != 3 {
		t.Errorf("the schema offers %s", raw)
	}
	if strings.Contains(ToolGitCommit().Function.Description, "only") {
		t.Error("the description speaks of only")
	}
	if protocol.ToolsVersion != 19 {
		t.Errorf("ToolsVersion is %d", protocol.ToolsVersion)
	}
}
