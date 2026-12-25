package githistory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/git"
)

// repo is a repository in a home of its own.
type repo struct {
	t   *testing.T
	dir string
	at  int64 // the time of the next commit
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	home(t)
	r := &repo{t: t, dir: t.TempDir(), at: 1_700_000_000}
	r.git("init", "-q", "-b", "main")
	return r
}

func home(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Some One\n\temail = someone@example.com\n[core]\n\tautocrlf = false\n[protocol \"file\"]\n\tallow = always\n[uploadpack]\n\tallowFilter = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"HOME": dir, "USERPROFILE": dir, "XDG_CONFIG_HOME": dir, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": config} {
		t.Setenv(k, v)
	}
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	date := fmt.Sprintf("%d +0000", r.at)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) put(path, body string) {
	r.t.Helper()
	path = filepath.Join(r.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commit(subject string) {
	r.t.Helper()
	r.at += 60
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", subject)
}

func (r *repo) clone(args ...string) *repo {
	r.t.Helper()
	to := &repo{t: r.t, dir: filepath.Join(r.t.TempDir(), "clone"), at: r.at}
	r.git(append(append([]string{"clone", "-q"}, args...), "file://"+filepath.ToSlash(r.dir), to.dir)...)
	return to
}

func (r *repo) read(max int) *History {
	r.t.Helper()
	h, err := Read(r.t.Context(), r.dir, max)
	if err != nil {
		r.t.Fatal(err)
	}
	return h
}

func changed(h *History) (out [][]string) {
	if h == nil {
		return nil
	}
	for _, c := range h.Commits {
		out = append(out, c.Files)
	}
	return out
}

func TestRead_NoGitNoError(t *testing.T) {
	home(t)
	dir := t.TempDir()
	if h, err := Read(t.Context(), dir, 0); h != nil || err != nil {
		t.Errorf("no repository: %v, %v", h, err)
	}
	if r, err := LastRelease(t.Context(), dir, nil); r != nil || err != nil {
		t.Errorf("no repository: release %v, %v", r, err)
	}
	r := newRepo(t)
	if h := r.read(0); h != nil {
		t.Errorf("no commit: %v", h)
	}
	r.put("other/a", "a")
	r.commit("first")
	r.put("project/a", "a")
	if h, err := Read(t.Context(), filepath.Join(r.dir, "project"), 0); h != nil || err != nil {
		t.Errorf("a folder git knows nothing of: %v, %v", h, err)
	}

	t.Setenv("PATH", t.TempDir())
	if h, err := Read(t.Context(), dir, 0); h != nil || err != nil {
		t.Errorf("no git program: %v, %v", h, err)
	}
	if _, err := Read(t.Context(), r.dir, 0); !errors.Is(err, ErrNoGit) {
		t.Errorf("a repository and no git program: %v", err)
	}
}

// What cannot be read is not the same as no history, and the error does not
// say where on the disk it is.
func TestRead_BrokenIsNotNone(t *testing.T) {
	for name, breakIt := range map[string]func(r *repo){
		"no store":         func(r *repo) { _ = os.RemoveAll(filepath.Join(r.dir, ".git", "objects")) },
		"a missing commit": func(r *repo) { r.put(".git/refs/heads/main", strings.Repeat("1", 40)+"\n") },
		"broken settings":  func(r *repo) { r.put(".git/config", "[core\n") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.put("a", "a")
			r.commit("first")
			r.git("tag", "v1.0.0")
			breakIt(r)
			h, err := Read(t.Context(), r.dir, 0)
			if err == nil {
				t.Fatalf("read as %+v", h)
			}
			if s := filepath.ToSlash(err.Error()); strings.Contains(s, filepath.ToSlash(r.dir)) || strings.Contains(s, "fatal") {
				t.Errorf("the error has git's words: %s", s)
			}
			if rel, err := LastRelease(t.Context(), r.dir, nil); err == nil {
				t.Errorf("release: %v without an error", rel)
			}
		})
	}
}

// Each of these has its commits still, or may have: that is not a project
// without a history.
// Where branches are kept in one table, refs/heads is a file, and the branch
// below it is not there in another way.
func TestOpen_EmptyRepositoryWithATableOfBranches(t *testing.T) {
	if !absent(&fs.PathError{Op: "lstat", Path: "x", Err: syscall.ENOTDIR}) || !absent(os.ErrNotExist) || absent(os.ErrPermission) || absent(nil) {
		t.Error("what is not there and what cannot be read are mixed up")
	}
	dir := t.TempDir()
	home(t)
	if out, err := exec.Command("git", "init", "--ref-format=reftable", dir).CombinedOutput(); err != nil {
		t.Skipf("this git has no such tables: %s", out)
	}
	if h, err := Read(t.Context(), dir, 0); h != nil || err != nil {
		t.Errorf("%+v, %v", h, err)
	}
}

func TestOpen_NoneIsSaidOnlyWhenThereIsNone(t *testing.T) {
	ask := func(t *testing.T, dir string) (error, error) {
		t.Helper()
		h, readErr := Read(t.Context(), dir, 0)
		rel, relErr := LastRelease(t.Context(), dir, nil)
		if h != nil || rel != nil {
			t.Errorf("read: %+v, %+v", h, rel)
		}
		for _, err := range []error{readErr, relErr} {
			if err != nil && strings.Contains(filepath.ToSlash(err.Error()), filepath.ToSlash(dir)) {
				t.Errorf("the error says where: %v", err)
			}
		}
		return readErr, relErr
	}
	made := func(t *testing.T) (r *repo, sub string) {
		r = newRepo(t)
		r.put("deep/project/a", "a")
		r.commit("first")
		r.git("tag", "v1.0.0")
		return r, filepath.Join(r.dir, "deep", "project")
	}
	t.Run("no git, the repository is above", func(t *testing.T) {
		_, sub := made(t)
		t.Setenv("PATH", t.TempDir())
		if a, b := ask(t, sub); !errors.Is(a, ErrNoGit) || !errors.Is(b, ErrNoGit) {
			t.Errorf("got %v, %v", a, b)
		}
	})
	for name, breakIt := range map[string]func(r *repo) error{
		"HEAD is gone":    func(r *repo) error { return os.Remove(filepath.Join(r.dir, ".git", "HEAD")) },
		"an empty branch": func(r *repo) error { return os.WriteFile(filepath.Join(r.dir, ".git/refs/heads/main"), nil, 0o600) },
		"a garbage branch": func(r *repo) error {
			return os.WriteFile(filepath.Join(r.dir, ".git/refs/heads/main"), []byte("x\n"), 0o600)
		},
		"the branch is gone": func(r *repo) error { return os.Remove(filepath.Join(r.dir, ".git/refs/heads/main")) },
	} {
		t.Run(name, func(t *testing.T) {
			r, sub := made(t)
			if err := breakIt(r); err != nil {
				t.Fatal(err)
			}
			for _, dir := range []string{r.dir, sub} {
				if a, b := ask(t, dir); a == nil || b == nil {
					t.Errorf("no history, without an error: %v, %v", a, b)
				}
			}
		})
	}
	t.Run("a branch without a commit beside others", func(t *testing.T) {
		r, sub := made(t)
		r.git("checkout", "-q", "--orphan", "new")
		if a, b := ask(t, sub); a == nil || b == nil {
			t.Errorf("got %v, %v", a, b)
		}
	})
	t.Run("no commit at all", func(t *testing.T) {
		if a, b := ask(t, newRepo(t).dir); a != nil || b != nil {
			t.Errorf("got %v, %v", a, b)
		}
	})
}

func TestRead_ProjectIsASubfolder(t *testing.T) {
	r := newRepo(t)
	r.put("[app]/one.go", strings.Repeat("one\n", 20))
	r.put("other/two.go", "two")
	r.commit("first")
	r.put("other/two.go", "2")
	r.commit("not ours")
	r.put("[app]/one.go", strings.Repeat("one\n", 20)+"more\n")
	r.put("other/two.go", "3")
	r.commit("both")
	r.git("mv", "[app]/one.go", "[app]/uno.go")
	r.commit("move")
	h, err := Read(t.Context(), filepath.Join(r.dir, "[app]"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := changed(h), [][]string{{"uno.go"}, {"uno.go"}, {"uno.go"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if h.Head != r.git("rev-parse", "HEAD") || h.Cut {
		t.Errorf("head %s, cut %v %s", h.Head, h.Cut, h.Why)
	}
	r.git("tag", "v1.0.0")
	rel, err := LastRelease(t.Context(), filepath.Join(r.dir, "[app]"), nil)
	if err != nil || rel == nil || !reflect.DeepEqual(rel.Files, []string{"uno.go"}) {
		t.Errorf("release %+v, %v", rel, err)
	}
}

func TestRead_WhatACommitSays(t *testing.T) {
	r := newRepo(t)
	r.put("a", "a")
	r.commit("first")
	r.git("checkout", "-q", "-b", "side")
	r.put("b", "b")
	r.commit("Fix the side")
	r.git("checkout", "-q", "main")
	r.put("c", "c")
	r.commit("main goes on")
	r.git("merge", "-q", "--no-ff", "-m", "Fix by a merge", "side")
	h := r.read(0)
	if got, want := changed(h), [][]string{{"c"}, {"b"}, {"a"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if h.Commits[0].Fix || !h.Commits[1].Fix || !h.Commits[0].At.Equal(time.Unix(r.at, 0)) {
		t.Errorf("got %+v", h.Commits)
	}
}

func TestRead_OnlyTheNewest(t *testing.T) {
	r := newRepo(t)
	for i := range 4 {
		r.put("a", strings.Repeat("a", i+1))
		r.commit("change")
	}
	if h := r.read(4); h.Cut || len(h.Commits) != 4 {
		t.Errorf("all of it: %d commits, cut %v", len(h.Commits), h.Cut)
	}
	if h := r.read(3); !h.Cut || len(h.Commits) != 3 || !strings.Contains(h.Why, "3") {
		t.Errorf("three of four: %d commits, cut %v %q", len(h.Commits), h.Cut, h.Why)
	}
}

// The oldest commit of a shallow clone has no parent there, and git shows
// every file as added by it.
func TestRead_ShallowCloneIsCut(t *testing.T) {
	r := newRepo(t)
	r.put("a", "a")
	r.put("b", "b")
	r.commit("first")
	r.put("a", "aa")
	r.commit("second")
	r.put("a", "aaa")
	r.commit("third")
	if h := r.clone("--depth", "2").read(0); !h.Cut || h.Why == "" || !reflect.DeepEqual(changed(h), [][]string{{"a"}}) {
		t.Errorf("two deep: %q, cut %v %q", changed(h), h.Cut, h.Why)
	}
	one := r.clone("--depth", "1")
	if h := one.read(0); h == nil || !h.Cut || len(h.Commits) != 0 || h.Head == "" {
		t.Errorf("one deep: %+v", h)
	}
	if _, err := LastRelease(t.Context(), one.dir, nil); !errors.Is(err, ErrShallow) {
		t.Errorf("release: %v", err)
	}
}

// What a partial clone lacks is not fetched, and its history is still told.
func TestRead_PartialClone(t *testing.T) {
	r := newRepo(t)
	r.put("a", strings.Repeat("line\n", 50))
	r.commit("first")
	r.git("mv", "a", "b")
	r.commit("move")
	r.git("mv", "b", "c")
	r.put("c", strings.Repeat("line\n", 50)+"more\n")
	r.commit("move and edit")
	r.git("tag", "v1.0.0")
	c := r.clone("--filter=blob:none", "--no-checkout")
	h := c.read(0)
	if !h.Cut || !strings.Contains(h.Why, "renamed") || !reflect.DeepEqual(changed(h), [][]string{{"b", "c"}, {"b"}, {"b"}}) {
		t.Errorf("got %q, cut %v %q", changed(h), h.Cut, h.Why)
	}
	rel, err := LastRelease(t.Context(), c.dir, nil)
	if err != nil || !reflect.DeepEqual(rel.Files, []string{"c"}) {
		t.Fatalf("release %+v, %v", rel, err)
	}
	if data, ok := rel.Read("c"); ok {
		t.Errorf("a file that is not here was read: %q", data)
	}
}

// ranBy is a command that leaves a mark, and whether it did.
func ranBy(t *testing.T) (command string, ran func() bool) {
	t.Helper()
	mark := filepath.Join(t.TempDir(), "ran")
	return `echo ran >> "` + filepath.ToSlash(mark) + `"; cat`, func() bool {
		_, err := os.Stat(mark)
		_ = os.Remove(mark)
		return err == nil
	}
}

func TestRead_StartsNoProgramOfTheRepository(t *testing.T) {
	r := newRepo(t)
	r.put("a.txt", "one\n")
	r.commit("first")
	// A signature of nobody: git asks gpg.program about it at a log.
	r.at += 60
	body := fmt.Sprintf("tree %s\nparent %s\nauthor S <s@example.com> %d +0000\ncommitter S <s@example.com> %d +0000\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n eA==\n -----END PGP SIGNATURE-----\n\nsigned\n",
		r.git("rev-parse", "HEAD^{tree}"), r.git("rev-parse", "HEAD"), r.at, r.at)
	object := filepath.Join(t.TempDir(), "commit")
	if err := os.WriteFile(object, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r.git("reset", "-q", "--soft", r.git("hash-object", "-t", "commit", "-w", object))
	r.put(".gitattributes", "*.txt filter=x diff=x\n")
	r.put("a.txt", "two\n")
	r.commit("second")
	r.git("tag", "v1.0.0")

	command, ran := ranBy(t)
	program := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"+strings.TrimSuffix(command, "; cat")+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, set := range [][2]string{
		{"filter.x.clean", command}, {"filter.x.smudge", command}, {"filter.x.required", "true"},
		{"core.fsmonitor", filepath.ToSlash(program)}, {"gpg.program", filepath.ToSlash(program)},
		{"log.showSignature", "true"}, {"diff.x.textconv", filepath.ToSlash(program)},
		{"diff.external", filepath.ToSlash(program)}, {"core.pager", command},
	} {
		r.git("config", set[0], set[1])
	}
	r.put("a.txt", "three\n")
	for _, args := range [][]string{{"status", "--porcelain"}, {"log", "--oneline"}, {"log", "-p", "--ext-diff"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = r.dir
		_ = cmd.Run()
		if !ran() {
			t.Fatalf("git %q starts no program here: the test shows nothing", args)
		}
	}

	if h := r.read(0); len(h.Commits) != 2 || ran() {
		t.Errorf("the log: %q", changed(h))
	}
	rel, err := LastRelease(t.Context(), r.dir, nil)
	if err != nil || ran() {
		t.Errorf("the release: %v", err)
	}
	if data, ok := rel.Read("a.txt"); string(data) != "two\n" || !ok {
		t.Errorf("a.txt is %q", data)
	}
}

// The repository's config has a say in what git log prints.
func TestRead_SettingsChangeNothing(t *testing.T) {
	r := newRepo(t)
	r.put("a", strings.Repeat("a\n", 20))
	r.commit("first")
	r.git("mv", "a", "b")
	r.commit("второй")
	want := changed(r.read(0))
	order := filepath.Join(t.TempDir(), "no such file")
	for _, set := range [][2]string{
		{"log.showRoot", "false"}, {"log.follow", "true"}, {"diff.renames", "false"}, {"color.ui", "always"},
		{"diff.orderFile", filepath.ToSlash(order)}, {"i18n.logOutputEncoding", "UTF-16"}, {"diff.renameLimit", "1"},
		{"core.quotePath", "true"}, {"notes.displayRef", "refs/notes/*"}, {"format.pretty", "full"},
	} {
		r.git("config", set[0], set[1])
	}
	if got := changed(r.read(0)); !reflect.DeepEqual(got, want) || len(got) != 2 {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A hook that starts us says where its own repository is.
func TestRead_AnotherRepositoryInTheEnvironment(t *testing.T) {
	other, r := newRepo(t), newRepo(t)
	other.put("other", "x")
	other.commit("other")
	r.put("a", "a")
	r.commit("first")
	t.Setenv("GIT_DIR", filepath.Join(other.dir, ".git"))
	if got := changed(r.read(0)); !reflect.DeepEqual(got, [][]string{{"a"}}) {
		t.Errorf("got %q", got)
	}
}

func TestRead_StopsWhenTold(t *testing.T) {
	r := newRepo(t)
	r.put("a", "a")
	r.commit("first")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Read(ctx, r.dir, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	old := readFor
	defer func() { readFor = old }()
	readFor = time.Nanosecond
	if _, err := Read(t.Context(), r.dir, 0); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("out of time: %v", err)
	}
}

func TestRead_LongHistoryIsCut(t *testing.T) {
	r := newRepo(t)
	r.long(mostCommits + 1000)
	h := r.read(1 << 30)
	if len(h.Commits) != mostCommits || !h.Cut {
		t.Errorf("%d commits, cut %v", len(h.Commits), h.Cut)
	}

	// Out of time in the middle, what was read is kept and said to be a part.
	old := readFor
	defer func() { readFor = old }()
	for readFor = 20 * time.Millisecond; ; readFor += readFor / 8 {
		part, err := Read(t.Context(), r.dir, 0)
		if err != nil {
			if err.Error() != "git took too long" {
				t.Fatal(err)
			}
			continue
		}
		if len(part.Commits) == mostCommits {
			t.Log("it was never stopped in the middle")
			return
		}
		if !part.Cut || !strings.Contains(part.Why, "too long") || !reflect.DeepEqual(part.Commits, h.Commits[:len(part.Commits)]) {
			t.Errorf("%d commits, cut %v %q", len(part.Commits), part.Cut, part.Why)
		}
		return
	}
}

// long is a history of n commits, each a change of one of a hundred files.
func (r *repo) long(n int) {
	r.t.Helper()
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir = r.dir
	in, err := cmd.StdinPipe()
	if err != nil {
		r.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	for i := range n {
		body := fmt.Sprint("version ", i)
		_, _ = fmt.Fprintf(in, "commit refs/heads/main\ncommitter S <s@example.com> %d +0000\ndata 6\nchange\nM 100644 inline dir/file%d.go\ndata %d\n%s\n", 1_600_000_000+i, i%100, len(body), body)
	}
	_ = in.Close()
	if err := cmd.Wait(); err != nil {
		r.t.Fatal(err)
	}
}

// Every command goes through the one that starts no program of a repository.
func TestCommandsAreMadeByReadCommand(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(e.Name())
		if err != nil {
			continue // testdata
		}
		if strings.Contains(string(src), "exec.Command") {
			t.Errorf("%s makes a command of its own", e.Name())
		}
	}
	_ = git.ReadCommand
}
