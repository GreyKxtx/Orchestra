package tools_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// Started from a git hook, the core has variables that name a repository, and
// git obeys them wherever it runs. In a preview's copy they would lead it to
// the real one; a command on the real tree keeps them.
func TestACommandInTheCopyIsNotPointedAtTheRepository(t *testing.T) {
	root := t.TempDir()
	gitRepoWith(t, root, map[string]string{"main.go": "package main\n"})
	head := gitOut(t, root, "rev-parse", "HEAD")
	r := coreRunner(t, root, true)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_WORK_TREE", root)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(root, ".git", "index"))

	commit := func(apply bool) (string, error) {
		turn := r.NewTurn(tools.TurnOptions{DryRun: true, Apply: apply})
		defer turn.Close()
		out, err := r.Call(tools.WithTurn(context.Background(), turn), "bash",
			json.RawMessage(`{"command":"git","args":["commit","-q","--allow-empty","-m","from bash"]}`))
		return string(out), err
	}
	out, err := commit(false)
	if got := gitOut(t, root, "rev-parse", "HEAD"); got != head {
		t.Errorf("a command in the copy committed to the real repository (%v): %s", err, out)
	}
	if out, err = commit(true); err != nil || gitOut(t, root, "log", "-1", "--pretty=%s") != "from bash" {
		t.Errorf("a command on the real tree lost the variables (%v): %s", err, out)
	}

	has := func(env []string) bool {
		return strings.Contains(strings.Join(env, "\n"), "GIT_DIR=")
	}
	if has(r.ShadowCommandEnv(context.Background())) || !has(r.CommandEnv()) {
		t.Error("GIT_DIR belongs to the commands on the real tree alone")
	}
}
