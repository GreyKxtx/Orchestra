package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// gitRepo is a repository of one committed file, in a home of its own.
func gitRepo(t *testing.T) (dir string, run func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	dir = t.TempDir()
	run = func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
		return string(out)
	}
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}, {"core.autocrlf", "false"}, {"protocol.file.allow", "always"}} {
		run("config", "--global", kv[0], kv[1])
	}
	run("init", "-q")
	put(t, filepath.Join(dir, "a.txt"), "one\n")
	run("add", ".")
	run("commit", "-qm", "first")
	return dir, run
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ranBy is a filter command that leaves a mark, and whether it did.
func ranBy(t *testing.T) (command string, ran func() bool) {
	t.Helper()
	mark := filepath.Join(t.TempDir(), "ran")
	return `echo ran >> "` + filepath.ToSlash(mark) + `"; cat`, func() bool {
		_, err := os.Stat(mark)
		_ = os.Remove(mark)
		return err == nil
	}
}

func read(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd, err := ReadCommand(t.Context(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return string(out)
}

// A filter is a command in the repository's config, and git runs it at a mere
// status. Wherever the repository says it and whatever it calls it, a command
// that reads does not run it, and still tells what changed.
func TestReadCommandRunsNoFilterOfTheRepository(t *testing.T) {
	for name, set := range map[string]func(t *testing.T, dir, command string, run func(...string) string) (filter string){
		"clean": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "filter.x.clean", command)
			return "x"
		},
		"clean, required": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "filter.x.clean", command)
			run("config", "filter.x.required", "true")
			return "x"
		},
		"process": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "filter.x.process", command)
			run("config", "filter.x.required", "true")
			return "x"
		},
		"a name with = and dots, in another case": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "FILTER.a=b.Clean.clean", command)
			return "a=b.Clean"
		},
		"an included file": func(t *testing.T, dir, command string, run func(...string) string) string {
			run("config", "--file", ".git/more", "filter.x.clean", command)
			run("config", "include.path", "more")
			return "x"
		},
		"the config of the worktree": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "extensions.worktreeConfig", "true")
			run("config", "--worktree", "filter.x.clean", command)
			return "x"
		},
		"the user's filter, redefined": func(_ *testing.T, _, command string, run func(...string) string) string {
			run("config", "--global", "filter.x.clean", "cat")
			run("config", "filter.x.clean", command)
			return "x"
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, run := gitRepo(t)
			command, ran := ranBy(t)
			filter := set(t, dir, command, run)
			put(t, filepath.Join(dir, ".gitattributes"), "*.txt filter="+filter+"\n")
			put(t, filepath.Join(dir, "a.txt"), "two\n")

			plain := exec.Command("git", "status", "--porcelain")
			plain.Dir = dir
			_ = plain.Run()
			if !ran() {
				t.Fatal("git itself does not run this filter: the test shows nothing")
			}
			if out := read(t, dir, "status", "--porcelain"); ran() || !strings.Contains(out, "M a.txt") {
				t.Errorf("status: %q", out)
			}
			if out := read(t, dir, "diff"); ran() || !strings.Contains(out, "+two") {
				t.Errorf("diff: %q", out)
			}

			env, err := SafeEnv(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			ghs := exec.Command("git", "status", "--porcelain")
			ghs.Dir, ghs.Env = dir, env
			if out, err := ghs.CombinedOutput(); err != nil || ran() {
				t.Errorf("git started by gh ran the filter: %v %s", err, out)
			}
		})
	}
}

// The user's own filters are part of how they work: a Git LFS file looks
// changed without the one that made it.
func TestReadCommandKeepsTheUsersFilters(t *testing.T) {
	dir, run := gitRepo(t)
	command, ran := ranBy(t)
	run("config", "--global", "filter.x.clean", command)
	run("config", "filter.y.clean", "echo repository")
	put(t, filepath.Join(dir, ".gitattributes"), "*.txt filter=x\n")
	put(t, filepath.Join(dir, "a.txt"), "two\n")
	if read(t, dir, "status", "--porcelain"); !ran() {
		t.Error("the user's filter did not run")
	}
}

// git looks into a submodule by running itself there, with the filters of the
// submodule's own config.
func TestReadCommandRunsNoFilterOfASubmodule(t *testing.T) {
	dir, run := gitRepo(t)
	run("clone", "-q", ".", "sub")
	run("-c", "advice.addEmbeddedRepo=false", "add", "sub")
	run("commit", "-qm", "second")
	command, ran := ranBy(t)
	run("-C", "sub", "config", "filter.x.clean", command)
	put(t, filepath.Join(dir, "sub", ".gitattributes"), "*.txt filter=x\n")
	put(t, filepath.Join(dir, "sub", "a.txt"), "two\n")
	if run("status", "--porcelain"); !ran() {
		t.Fatal("git itself does not run this filter: the test shows nothing")
	}
	if read(t, dir, "status", "--porcelain"); ran() {
		t.Error("status ran it")
	}
	if read(t, dir, "diff"); ran() {
		t.Error("diff ran it")
	}
	run("-C", "sub", "commit", "-q", "--allow-empty", "-m", "third")
	if out := read(t, dir, "status", "--porcelain"); !strings.Contains(out, "M sub") {
		t.Errorf("a submodule at another commit is not shown: %q", out)
	}
}

// An object a partial clone lacks is fetched by a program its config names.
func TestReadCommandFetchesNothing(t *testing.T) {
	origin, run := gitRepo(t)
	run("config", "uploadpack.allowFilter", "true")
	put(t, filepath.Join(origin, "a.txt"), "two\n")
	run("commit", "-qam", "second")
	dir := filepath.Join(t.TempDir(), "partial")
	run("clone", "-q", "--filter=blob:none", "file://"+filepath.ToSlash(origin), dir)
	mark := filepath.Join(t.TempDir(), "ran")
	run("-C", dir, "config", "remote.origin.uploadpack", `echo ran > "`+filepath.ToSlash(mark)+`"; git-upload-pack`)

	cmd, err := ReadCommand(t.Context(), dir, "diff", "HEAD~1", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if _, statErr := os.Stat(mark); statErr == nil {
		t.Errorf("the diff ran the upload-pack the config names: %s", out)
	}
	if err == nil {
		t.Errorf("the diff of a file that is not there: %s", out)
	}
}

func TestUndoFilters(t *testing.T) {
	config := func(entries ...string) string { return strings.Join(entries, "\x00") + "\x00" }
	for name, tc := range map[string]struct {
		config string
		want   []setting
	}{
		"nothing":          {"", nil},
		"the user's alone": {config("global", "filter.lfs.clean\ngit-lfs clean -- %f", "system", "filter.lfs.required\ntrue"), nil},
		"the repository's": {config("local", "filter.x.clean\nevil\nmore", "local", "filter.x.required\ntrue"),
			[]setting{{"filter.x.clean", ""}, {"filter.x.required", "false"}}},
		"said twice": {config("local", "filter.x.clean\na", "worktree", "filter.x.clean\nb"),
			[]setting{{"filter.x.clean", ""}, {"filter.x.required", "false"}}},
		"a key with no value": {config("local", "filter.x.clean"),
			[]setting{{"filter.x.clean", ""}, {"filter.x.required", "false"}}},
		"over the user's": {config("global", "filter.lfs.process\ngit-lfs filter-process", "global", "filter.lfs.required\ntrue", "local", "filter.lfs.process\nevil"),
			[]setting{{"filter.lfs.process", "git-lfs filter-process"}}},
		"a scope of a later git": {config("elsewhere", "filter.x.smudge\nevil"),
			[]setting{{"filter.x.smudge", ""}, {"filter.x.required", "false"}}},
	} {
		if got := undoFilters(tc.config); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// fakeGit puts a git that only runs the given line first on PATH.
func fakeGit(t *testing.T, sh, cmd string) {
	t.Helper()
	stub := t.TempDir()
	name, script := "git", "#!/bin/sh\n"+sh+"\n"
	if runtime.GOOS == "windows" {
		name, script = "git.cmd", "@echo off\r\n"+cmd+"\r\n"
	}
	if err := os.WriteFile(filepath.Join(stub, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// No answer is not the answer that there are no filters: nothing that relies on
// it goes on.
func TestFiltersGitDoesNotTellAreUnknown(t *testing.T) {
	old := filtersTimeout
	t.Cleanup(func() { filtersTimeout = old })
	check := func(t *testing.T, ctx context.Context) {
		t.Helper()
		if _, err := SafeEnv(ctx, t.TempDir()); !errors.Is(err, ErrFiltersUnknown) {
			t.Errorf("SafeEnv: %v", err)
		}
		if cmd, err := ReadCommand(ctx, t.TempDir(), "status"); !errors.Is(err, ErrFiltersUnknown) || cmd != nil {
			t.Errorf("ReadCommand: %v, %v", cmd, err)
		}
	}
	t.Run("too slow", func(t *testing.T) {
		fakeGit(t, "sleep 30", "ping -n 30 127.0.0.1 >nul")
		filtersTimeout = 300 * time.Millisecond
		check(t, t.Context())
	})
	t.Run("the caller stopped it", func(t *testing.T) {
		fakeGit(t, "sleep 30", "ping -n 30 127.0.0.1 >nul")
		filtersTimeout = old
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		check(t, ctx)
	})
	// The version is named only when it is the cause.
	t.Run("a new git that was told of another file", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("no git")
		}
		filtersTimeout = old
		t.Setenv("GIT_CONFIG", filepath.Join(t.TempDir(), "none"))
		check(t, t.Context())
		if _, err := SafeEnv(t.Context(), t.TempDir()); err == nil || strings.Contains(err.Error(), "2.31") || !strings.Contains(err.Error(), "GIT_CONFIG") {
			t.Errorf("%v", err)
		}
	})
	// Before 2.31 git answers, and takes no settings from the environment.
	t.Run("it does not take our settings", func(t *testing.T) {
		filtersTimeout = old
		fakeGit(t, "exit 1", "exit /b 1")
		check(t, t.Context())
		fakeGit(t, "exit 0", "exit /b 0")
		check(t, t.Context())
	})
}
