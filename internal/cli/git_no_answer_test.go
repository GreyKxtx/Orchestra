package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// oldGit is a project in a real repository, with a git on PATH that is too old
// to answer.
func oldGit(t *testing.T) (root string) {
	t.Helper()
	root = t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("no git: %v: %s", err, out)
	}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), config.DefaultConfig(root)); err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	name, script := "git", "#!/bin/sh\n[ \"$1\" = version ] && echo git version 2.30.2 && exit 0\nexit 1\n"
	if runtime.GOOS == "windows" {
		name, script = "git.cmd", "@if \"%1\"==\"version\" (echo git version 2.30.2.windows.1& exit /b 0)\r\n@exit /b 1\r\n"
	}
	if err := os.WriteFile(filepath.Join(stub, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root
}

func wantTooOld(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "git 2.30 is too old") {
		t.Errorf("%s: %v", what, err)
	}
}

// A check the user asked for is not skipped because git gave no answer, and a
// command that needs the repository does not say there is none.
func TestGitThatGivesNoAnswerIsSaid(t *testing.T) {
	root := oldGit(t)
	strict, commit := gitStrict, gitCommit
	t.Cleanup(func() { gitStrict, gitCommit = strict, commit })
	r := &applyRun{cfg: config.DefaultConfig(root)}

	gitStrict, gitCommit = true, false
	wantTooOld(t, "--git-strict", r.checkGitStatus())
	gitStrict = false
	_, said := captureBoth(t, func() {
		if err := r.checkGitStatus(); err != nil {
			t.Errorf("without --git-strict: %v", err)
		}
	})
	if !strings.Contains(said, "git 2.30 is too old") {
		t.Errorf("no warning: %q", said)
	}
	gitCommit = true
	wantTooOld(t, "--git-commit", r.report(&applyOutcome{}))

	t.Chdir(root)
	wantTooOld(t, "worktree list", runWorktreeList(worktreeListCmd, nil))
	wantTooOld(t, "worktree add", runWorktreeAdd(worktreeAddCmd, []string{"x"}))

	// With no git at all only who asked for it hears of that.
	t.Setenv("PATH", t.TempDir())
	if _, said := captureBoth(t, func() {
		if err := r.checkGitStatus(); err != nil {
			t.Errorf("no git: %v", err)
		}
	}); said != "" {
		t.Errorf("no git: %q", said)
	}
	gitStrict = true
	if err := r.checkGitStatus(); err == nil {
		t.Error("--git-strict without git checks nothing")
	}
}
