package trialprojects

import (
	"bytes"
	"context"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/githistory"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
}

func write(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	projects, err := Write(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 5 {
		t.Fatalf("%d projects: %q", len(projects), projects)
	}
	return dir, projects
}

// read gives the files of a project by path, without those of git.
func read(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestWrite_ParsesAndBuildsNothing(t *testing.T) {
	needGit(t)
	// What the person's own git is set to run must not run either.
	hooks, ran := t.TempDir(), filepath.Join(t.TempDir(), "ran")
	hook := "#!/bin/sh\necho x >> '" + filepath.ToSlash(ran) + "'\n"
	for _, name := range []string{"reference-transaction", "post-checkout", "post-index-change", "pre-commit"} {
		if err := os.WriteFile(filepath.Join(hooks, name), []byte(hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(config, []byte("[core]\n\thooksPath = "+filepath.ToSlash(hooks)+"\n\tautocrlf = true\n[init]\n\tdefaultBranch = other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)

	dir, projects := write(t)
	languages := map[string]bool{}
	for _, root := range projects {
		if filepath.Dir(root) != dir {
			t.Errorf("%s is not in the folder that was asked for", root)
		}
		name, files := filepath.Base(root), read(t, root)
		if len(files) < 15 || len(files) > 40 {
			t.Errorf("%s: %d files", name, len(files))
		}
		if files["README.md"] == "" {
			t.Errorf("%s has no README.md", name)
		}
		for _, p := range slices.Sorted(maps.Keys(files)) {
			src := []byte(files[p])
			if strings.HasSuffix(p, ".in") || len(src) == 0 && filepath.Base(p) != "__init__.py" || bytes.Contains(src, []byte("\r")) {
				t.Errorf("%s/%s: not a file of a project", name, p)
			}
			if err := ckg.ValidateSyntax(p, src); err != nil {
				t.Errorf("%s/%s: %v", name, p, err)
			}
			if lang := ckg.LanguageFromExt(filepath.Ext(p)); lang != "unknown" {
				languages[lang] = true
			}
			if filepath.Ext(p) == ".go" {
				if nice, err := format.Source(src); err != nil || !bytes.Equal(nice, src) {
					t.Errorf("%s/%s is not formatted: %v", name, p, err)
				}
			}
		}
	}
	for _, lang := range []string{"go", "typescript", "tsx", "python"} {
		if !languages[lang] {
			t.Errorf("no project has %s", lang)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a hook of the person's git ran")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != len(projects) {
		t.Errorf("more than the projects was written: %v", entries)
	}
}

func TestWrite_Twice(t *testing.T) {
	needGit(t)
	dir, first := write(t)
	_, second := write(t)
	for i, root := range first {
		if a, b := read(t, root), read(t, second[i]); !maps.Equal(a, b) {
			t.Errorf("%s: other files", filepath.Base(root))
		}
		if a, b := git(t, root, "rev-parse", "HEAD"), git(t, second[i], "rev-parse", "HEAD"); a != b {
			t.Errorf("%s: another history", filepath.Base(root))
		}
	}
	hasAHistory(t, first)
	// A folder that is there is somebody's: it is left as it is.
	mine := filepath.Join(first[0], "README.md")
	if err := os.WriteFile(mine, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err := Write(dir); err == nil {
		t.Errorf("written over: %q", again)
	}
	if data, _ := os.ReadFile(mine); string(data) != "mine" {
		t.Error("a file of the folder is changed")
	}
}

// A commit holds files that could have been there then.
func TestHistory_EveryCommitParses(t *testing.T) {
	folders, err := stored.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		commits, states, err := grow(folder.Name())
		if err != nil {
			t.Fatalf("%s: %v", folder.Name(), err)
		}
		for i, files := range states {
			for p, src := range files {
				if i > 0 && states[i-1][p] == src {
					continue
				}
				if err := ckg.ValidateSyntax(p, []byte(src)); err != nil {
					t.Errorf("%s, %q, %s: %v", folder.Name(), commits[i].subject, p, err)
				}
				if filepath.Ext(p) == ".go" {
					if nice, err := format.Source([]byte(src)); err != nil || string(nice) != src {
						t.Errorf("%s, %q, %s is not formatted: %v", folder.Name(), commits[i].subject, p, err)
					}
				}
			}
		}
	}
}

// hasAHistory: it is one that a project of this size could have.
func hasAHistory(t *testing.T, projects []string) {
	t.Helper()
	tags := 0
	for _, root := range projects {
		name := filepath.Base(root)
		if s := git(t, root, "status", "--porcelain"); s != "" {
			t.Errorf("%s is not clean: %s", name, s)
		}
		h, err := githistory.Read(context.Background(), root, 0)
		if err != nil || h == nil {
			t.Fatalf("%s: %v", name, err)
		}
		fixes, touched := 0, map[string]int{}
		for i, c := range h.Commits {
			if c.Fix {
				fixes++
			}
			for _, f := range c.Files {
				touched[f]++
			}
			if i > 0 && !c.At.Before(h.Commits[i-1].At) {
				t.Errorf("%s: commits are not in order of time", name)
			}
		}
		again := 0
		for _, n := range touched {
			if n > 1 {
				again++
			}
		}
		if len(h.Commits) < 8 || fixes == 0 || fixes*2 > len(h.Commits) || again < 4 {
			t.Errorf("%s: %d commits, %d fixes, %d files changed again", name, len(h.Commits), fixes, again)
		}
		if git(t, root, "tag") != "" {
			tags++
		}
	}
	if tags == 0 || tags == len(projects) {
		t.Errorf("%d projects have releases: some should, not all", tags)
	}
}
