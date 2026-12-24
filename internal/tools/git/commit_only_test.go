package git

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	noTerminal(t)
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

// index is the index as it stands, conflicts included.
func (r *commitRepo) index() string {
	r.t.Helper()
	return r.git("ls-files", "--stage") + r.git("status", "--porcelain", "--untracked-files=all")
}

// noTerminal is a process like a core, whose stdin is a pipe.
func noTerminal(t *testing.T) {
	t.Helper()
	was := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = was })
}

// stopOnce cancels when the file appears, which says how far git has come.
func stopOnce(t *testing.T, appears string) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go func() {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(appears); err == nil {
				break
			}
		}
		cancel()
	}()
	return ctx
}

// Somebody staged a deletion and kept the file: git calls it untracked, and
// it is not a new one.
func TestGitCommit_OnlyKeepsAStagedDeletion(t *testing.T) {
	for _, chosen := range []string{"src/x.txt", "src"} {
		repo := func(t *testing.T) *commitRepo {
			r := newCommitRepo(t)
			r.write("src/x.txt", "x\n")
			r.git("add", "src")
			r.git("commit", "-q", "-m", "x")
			r.git("rm", "-q", "--cached", "src/x.txt")
			r.write("src/x.txt", "x\nmore\n")
			r.write("src/new.txt", "new\n")
			return r
		}
		t.Run(chosen+" refused", func(t *testing.T) {
			r := repo(t)
			before := r.index()
			r.hook("pre-commit", "exit 1")
			if _, err := r.only(chosen); err == nil {
				t.Fatal("the hook refused")
			}
			if now := r.index(); now != before {
				t.Errorf("the index was\n%s\nand is\n%s", before, now)
			}
		})
		t.Run(chosen+" stopped", func(t *testing.T) {
			r := repo(t)
			before := r.index()
			r.hook("pre-commit", "echo x > .git/began\nsleep 30")
			ctx := stopOnce(t, filepath.Join(r.root, ".git", "began"))
			if _, err := r.c.GitCommit(ctx, GitCommitRequest{Message: "m", Add: []string{chosen}, Only: true}); !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v", err)
			}
			if now := r.index(); now != before {
				t.Errorf("the index was\n%s\nand is\n%s", before, now)
			}
			r.noLocks()
		})
		t.Run(chosen+" made", func(t *testing.T) {
			r := repo(t)
			r.mustOnly(chosen)
			if chosen == "src" {
				r.committed("M src/x.txt", "A src/new.txt")
			} else {
				r.committed("M src/x.txt")
			}
			r.staged()
		})
	}
}

// git holds the index before any hook runs, while it reads the files and has
// the repository's filters clean them.
func TestGitCommit_OnlyStoppedBeforeTheHooks(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a.txt", "a")
	r.git("add", "a.txt")
	r.write(".git/info/attributes", "*.slow filter=slow\n")
	r.git("config", "filter.slow.clean", "sh -c 'echo x > .git/began; sleep 30; cat'")
	r.write("b.slow", "b")
	before := r.index()
	ctx := stopOnce(t, filepath.Join(r.root, ".git", "began"))
	_, err := r.c.GitCommit(ctx, GitCommitRequest{Message: "m", Add: []string{"b.slow"}, Only: true})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	r.noLocks()
	if now := r.index(); now != before {
		t.Errorf("the index was\n%s\nand is\n%s", before, now)
	}
	r.git("config", "filter.slow.clean", "cat")
	r.mustOnly("b.slow")
	r.committed("A b.slow")
	r.staged("A a.txt")
}

// slowFilter has git take half a minute over a *.slow file, and says so in the
// file it returns.
func (r *commitRepo) slowFilter() (began string) {
	r.t.Helper()
	r.write(".git/info/attributes", "*.slow filter=slow\n")
	r.git("config", "filter.slow.clean", "sh -c 'echo x > .git/began; sleep 30; cat'")
	return filepath.Join(r.root, ".git", "began")
}

// twoLots is more names than one git command is given, the last one slow.
func (r *commitRepo) twoLots() []string {
	r.t.Helper()
	var names []string
	for i := range 100 {
		names = append(names, fmt.Sprintf("%03d-%s.txt", i, strings.Repeat("n", 90)))
	}
	names = append(names, "z.slow")
	for _, name := range names {
		r.write(name, "x")
	}
	return names
}

// A long list goes to several gits, and each writes the index: that of the
// first does not make the lock of the second somebody else's.
func TestGitOnPaths_StoppedInTheSecondLot(t *testing.T) {
	r := newCommitRepo(t)
	began := r.slowFilter()
	names := r.twoLots()
	before := r.index()
	locks, err := r.c.indexLocks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.c.gitOnPaths(stopOnce(t, began), locks, []string{"add"}, names); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	r.noLocks()
	if r.index() == before {
		t.Fatal("the first lot was not added, the second was not reached")
	}
	if err := r.c.gitOnPaths(t.Context(), locks, []string{"reset", "-q"}, names); err != nil {
		t.Errorf("the undo: %v", err)
	}
	if now := r.index(); now != before {
		t.Error("the index is not as it was")
	}
}

// A stop while the files are staged leaves a repository the next commit works
// in, without only too.
func TestGitCommit_StoppedWhileStaging(t *testing.T) {
	for _, tc := range []struct {
		name string
		add  string
		file string
	}{
		{"a named file", "b.slow", "b.slow"},
		{"a new file of all", ".", "b.slow"},
		{"a changed file of all", ".", "readme.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newCommitRepo(t)
			r.write("a.txt", "a")
			r.git("add", "a.txt")
			began := r.slowFilter()
			r.write(".git/info/attributes", tc.file+" filter=slow\n")
			r.write(tc.file, "changed")
			_, err := r.c.GitCommit(stopOnce(t, began), GitCommitRequest{Message: "m", Add: []string{tc.add}})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v", err)
			}
			r.noLocks()
			r.staged("A a.txt")
			r.git("config", "filter.slow.clean", "cat")
			if _, err := r.c.GitCommit(t.Context(), GitCommitRequest{Message: "m", Add: []string{tc.add}}); err != nil {
				t.Errorf("the next commit: %v", err)
			}
		})
	}
	t.Run("another's lock stays", func(t *testing.T) {
		r := newCommitRepo(t)
		r.write("b.txt", "b")
		lock := filepath.Join(r.root, ".git", "index.lock")
		r.write(".git/index.lock", "")
		for _, add := range []string{"b.txt", "."} {
			_, err := r.c.GitCommit(t.Context(), GitCommitRequest{Message: "m", Add: []string{add}})
			says(t, err, "git add: Unable to create")
			if _, err := os.Stat(lock); err != nil {
				t.Errorf("add %s: %v", add, err)
			}
		}
	})
}

// A client reads the code of the commit's failure also when the new files
// could not be taken back, and the text says both.
func TestGitCommit_OnlyAFailedUndoKeepsTheCode(t *testing.T) {
	r := newCommitRepo(t)
	r.write("b.txt", "b")
	r.hook("pre-commit", "echo 'the check says no' >&2\nrm -f .git/index\necho junk > .git/index\nexit 1")
	_, err := r.only("b.txt")
	says(t, err, "the check says no")
	says(t, err, "git reset")
	pe, ok := protocol.AsError(err)
	if !ok || pe.Code != protocol.ExecFailed {
		t.Fatalf("got %#v", err)
	}
	if data, _ := pe.Data.(map[string]any); data["exit"] != 1 {
		t.Errorf("the commit's own data: %v", pe.Data)
	}

	// A stop has no code; it still says it is one.
	stopped := withUndoError(fmt.Errorf("git commit was stopped: %w", context.Canceled), errors.New("undo"))
	if !errors.Is(stopped, context.Canceled) || !strings.Contains(stopped.Error(), "undo") {
		t.Errorf("got %v", stopped)
	}
}

// The index of a merge with a conflict holds three versions of a file.
func TestGitCommit_OnlyDuringAConflict(t *testing.T) {
	r := newCommitRepo(t)
	r.git("switch", "-q", "-c", "side")
	r.write("readme.txt", "theirs\n")
	r.git("commit", "-qam", "theirs")
	r.git("switch", "-q", "main")
	r.write("readme.txt", "ours\n")
	r.git("commit", "-qam", "ours")
	merge := exec.Command("git", "merge", "-q", "side")
	merge.Dir = r.root
	if out, err := merge.CombinedOutput(); err == nil {
		t.Fatalf("no conflict: %s", out)
	}
	r.write("b.txt", "b")
	before := r.index()
	for _, chosen := range [][]string{{"b.txt"}, {"readme.txt", "b.txt"}} {
		if _, err := r.only(chosen...); err == nil {
			t.Fatalf("%q was committed in the middle of a merge", chosen)
		}
		if now := r.index(); now != before {
			t.Errorf("%q: the index was\n%s\nand is\n%s", chosen, before, now)
		}
	}
	r.noLocks()
}

// A credential file somebody forced into the index does not leave with its
// folder. Taking it out of the repository, or leaving it as it is, is fine.
func TestGitCommit_OnlyAFolderWithACredentialFile(t *testing.T) {
	const secret = "sub/.orchestra.local.yml"
	r := newCommitRepo(t)
	r.write("sub/b.txt", "b")
	r.write(secret, "k: v")
	r.git("add", "-f", secret)
	before := r.index()
	_, err := r.only("sub")
	says(t, err, secret)
	if now := r.index(); now != before {
		t.Errorf("the index was\n%s\nand is\n%s", before, now)
	}

	r.git("commit", "-q", "-m", "the secret is in")
	r.mustOnly("sub")
	r.committed("A sub/b.txt")

	r.write(secret, "k: other")
	_, err = r.only("sub")
	says(t, err, secret)

	// Taken out of the index and still on disk: git would put it back.
	r.git("rm", "-q", "--cached", secret)
	_, err = r.only("sub")
	says(t, err, secret)

	r.remove(secret)
	r.mustOnly("sub")
	r.committed("D " + secret)
}

// More names than a Windows command line takes.
func TestGitCommit_OnlyManyFiles(t *testing.T) {
	r := newCommitRepo(t)
	r.write("a.txt", "a")
	r.git("add", "a.txt")
	var names []string
	for i := range 400 {
		name := fmt.Sprintf("many/%03d-%s.txt", i, strings.Repeat("n", 90))
		r.write(name, "x")
		names = append(names, name)
	}
	r.mustOnly(names...)
	if got := strings.Count(r.git("show", "--format=", "--name-only", "HEAD"), "\n"); got != len(names) {
		t.Errorf("%d files committed, want %d", got, len(names))
	}
	r.staged("A a.txt")
}

// A server a hook starts on purpose goes on once the commit is made.
func TestGitCommit_WhatAHookLeftRunningGoesOn(t *testing.T) {
	noTerminal(t)
	for _, only := range []bool{false, true} {
		t.Run(fmt.Sprintf("only=%v", only), func(t *testing.T) {
			r := newCommitRepo(t)
			r.write("b.txt", "b")
			beat := filepath.Join(r.root, ".git", "beat")
			// It writes to the output it was given too, and ends by itself.
			r.hook("post-commit", `sh -c 'i=0; while [ $i -lt 100 ] && [ ! -e .git/enough ]; do echo x; echo x >> .git/beat; sleep 0.1; i=$((i+1)); done' &`)
			t.Cleanup(func() {
				r.write(".git/enough", "")
				time.Sleep(time.Second)
			})
			if _, err := r.c.GitCommit(t.Context(), GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: only}); err != nil {
				t.Fatal(err)
			}
			size := func() int64 {
				st, err := os.Stat(beat)
				if err != nil {
					t.Fatal(err)
				}
				return st.Size()
			}
			before := size()
			time.Sleep(time.Second)
			if size() == before {
				t.Error("what the hook left running was ended")
			}
		})
	}
}

// Ctrl+C in a terminal reaches git and its hooks, and they may ask there. Only
// a commit that has to end with its hooks gives that up.
func TestGitCommit_KeepsTheTerminalOfAPlainCommit(t *testing.T) {
	was := stdinIsTerminal
	t.Cleanup(func() { stdinIsTerminal = was })
	for _, tc := range []struct{ terminal, only, want bool }{
		{true, false, true}, {true, true, false}, {false, false, false}, {false, true, false},
	} {
		stdinIsTerminal = func() bool { return tc.terminal }
		if got := commitOnTerminal(tc.only); got != tc.want {
			t.Errorf("terminal=%v only=%v: %v", tc.terminal, tc.only, got)
		}
	}
}

// A lock is removed only when the git it belongs to is ours and has ended.
func TestIndexLocks_AnothersStay(t *testing.T) {
	stopped := func(ctx context.Context, at time.Time) error {
		*ctx.Value(endedKey{}).(*time.Time) = at
		return context.Canceled
	}
	const settled = 100 * time.Millisecond // well over what a file's time is off by
	for _, tc := range []struct {
		name string
		stay bool
		run  func(ctx context.Context, put func(name string)) error
	}{
		{"ours, ended", false, func(ctx context.Context, put func(string)) error {
			put("index.lock")
			time.Sleep(settled)
			return stopped(ctx, time.Now())
		}},
		{"ours failed on it", true, func(ctx context.Context, put func(string)) error {
			put("index.lock")
			time.Sleep(settled)
			return errors.New("index.lock: File exists")
		}},
		{"of another git at its hooks", true, func(ctx context.Context, put func(string)) error {
			// Its process runs, as this one does.
			put("index.lock")
			put(fmt.Sprintf("next-index-%d.lock", os.Getpid()))
			time.Sleep(settled)
			return stopped(ctx, time.Now())
		}},
		{"made after the stop", true, func(ctx context.Context, put func(string)) error {
			at := time.Now()
			time.Sleep(settled)
			put("index.lock")
			return stopped(ctx, at)
		}},
		{"made as the stop came", true, func(ctx context.Context, put func(string)) error {
			put("index.lock")
			return stopped(ctx, time.Now())
		}},
		{"made after ours wrote the index", true, func(ctx context.Context, put func(string)) error {
			put("new")
			put("rename new index")
			put("index.lock")
			time.Sleep(settled)
			return stopped(ctx, time.Now())
		}},
		{"of a git that comes and goes", true, func(ctx context.Context, put func(string)) error {
			put("index.lock")
			time.Sleep(settled)
			go func() {
				time.Sleep(200 * time.Millisecond)
				put("other")
				put("rename other index.lock")
			}()
			return stopped(ctx, time.Now())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			put := func(name string) {
				var from, to string
				var err error
				if n, _ := fmt.Sscanf(name, "rename %s %s", &from, &to); n == 2 {
					err = os.Rename(filepath.Join(dir, from), filepath.Join(dir, to))
				} else {
					err = os.WriteFile(filepath.Join(dir, name), nil, 0o644)
				}
				if err != nil {
					t.Error(err)
				}
			}
			put("index")
			l := &indexLocks{index: filepath.Join(dir, "index.lock")}
			if err := l.during(t.Context(), func(ctx context.Context) error { return tc.run(ctx, put) }); err == nil {
				t.Fatal("the error is lost")
			}
			_, err := os.Stat(l.index)
			if stays := err == nil; stays != tc.stay {
				t.Errorf("the lock stays: %v, want %v", stays, tc.stay)
			}
		})
	}

	t.Run("from before", func(t *testing.T) {
		l := &indexLocks{index: filepath.Join(t.TempDir(), "index.lock")}
		if err := os.WriteFile(l.index, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(settled)
		_ = l.during(t.Context(), func(ctx context.Context) error { return stopped(ctx, time.Now()) })
		if _, err := os.Stat(l.index); err != nil {
			t.Error("it was removed")
		}
	})

	// FAT keeps a time to two seconds: a lock made after the stop can seem
	// older than it.
	t.Run("on a file system with coarse times", func(t *testing.T) {
		l := &indexLocks{index: filepath.Join(t.TempDir(), "index.lock")}
		at := time.Now()
		_ = l.during(t.Context(), func(ctx context.Context) error {
			if err := os.WriteFile(l.index, nil, 0o644); err != nil {
				return err
			}
			coarse := at.Truncate(time.Second).Add(-time.Second)
			if err := os.Chtimes(l.index, coarse, coarse); err != nil {
				return err
			}
			return stopped(ctx, at)
		})
		if _, err := os.Stat(l.index); err != nil {
			t.Error("it was removed")
		}
	})
}

// Clients and the agent tell a timeout by its code, which protocol.AsError
// reads from the error itself and not from one inside it.
func TestGit_ATimeoutKeepsItsCode(t *testing.T) {
	r := newCommitRepo(t)
	_, _, _, err := r.c.runGit(t.Context(), time.Nanosecond, "add", "readme.txt")
	if pe, ok := protocol.AsError(err); !ok || pe.Code != protocol.ExecTimeout {
		t.Errorf("got %#v", err)
	}
}

// git gives the index up when the commit is made, before the post-commit hook:
// the lock somebody's own git takes then is theirs, and a stop of ours leaves
// it.
func TestGitCommit_OnlyStoppedWhileAnotherGitWorks(t *testing.T) {
	r := newCommitRepo(t)
	r.write("b.txt", "b")
	r.write("readme.txt", "changed by hand\n")
	r.hook("post-commit", "[ -e .git/theirs ] && exit 0\necho x > .git/theirs\necho x > .git/began\nsleep 40")

	// A person's commit with the editor open. It holds the index until the
	// editor is closed.
	r.write(".git/editor", "#!/bin/sh\necho x > .git/editing\nwhile [ ! -e .git/close ]; do sleep 0.1; done\necho theirs > \"$1\"\n")
	theirs := make(chan string, 1)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	appeared := func(name string) bool {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(r.root, ".git", name)); err == nil {
				return true
			}
		}
		return false
	}
	go func() {
		defer stop()
		if !appeared("began") {
			theirs <- "our commit never came to its hook"
			return
		}
		cmd := exec.Command("git", "commit", "-a")
		cmd.Dir = r.root
		cmd.Env = append(os.Environ(), "GIT_EDITOR=sh .git/editor")
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			theirs <- err.Error()
			return
		}
		go func() {
			if err := cmd.Wait(); err != nil {
				theirs <- fmt.Sprintf("%v: %s", err, out.String())
				return
			}
			theirs <- ""
		}()
		appeared("editing")
		time.Sleep(100 * time.Millisecond)
	}()

	_, err := r.c.GitCommit(ctx, GitCommitRequest{Message: "m", Add: []string{"b.txt"}, Only: true})
	if err != nil {
		t.Errorf("our commit is made: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.root, ".git", "index.lock")); err != nil {
		t.Errorf("their lock: %v", err)
	}
	r.write(".git/close", "")
	if said := <-theirs; said != "" {
		t.Errorf("their commit: %s", said)
	}
	r.committed("M readme.txt")
	r.staged()
	r.noLocks()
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
