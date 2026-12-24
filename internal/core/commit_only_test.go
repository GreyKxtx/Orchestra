package core

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// The client's commit button: tool.call commits the chosen file and leaves
// what somebody staged.
func TestToolCall_CommitsOnlyTheChosenFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "a.txt")

	cfg := config.DefaultConfig(root)
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{ToolsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.ToolCall(context.Background(), ToolCallParams{
		Name:  "git.commit",
		Input: json.RawMessage(`{"message":"mine","add":["b.txt"],"only":true}`),
	}); err != nil {
		t.Fatal(err)
	}
	if got := git("show", "--root", "--format=", "--name-only", "HEAD"); got != "b.txt" {
		t.Errorf("committed %q", got)
	}
	if got := git("diff", "--cached", "--name-only"); got != "a.txt" {
		t.Errorf("staged %q", got)
	}
}
