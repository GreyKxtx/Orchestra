package core

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// committer calls git.commit, listed or not, and then closes.
type committer struct {
	offered bool
	saw     string
}

func (c *committer) Plan(context.Context, string) (string, error) { return "{}", nil }

func (c *committer) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	for _, d := range req.Tools {
		c.offered = c.offered || d.Function.Name == "git.commit"
	}
	for _, m := range slices.Backward(req.Messages) {
		if m.Role == llm.RoleTool {
			c.saw = m.Content
			return finalText("done"), nil
		}
	}
	return toolCall("git.commit", `{"message":"by the model","add":["a.txt"]}`), nil
}

// A session's preview, set up as the core does by default, does not commit; the
// same session does once its turn applies.
func TestSessionMessage_APreviewDoesNotCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	for _, apply := range []bool{false, true} {
		root := t.TempDir()
		git := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		git("init", "-q")
		git("config", "user.email", "test@example.com")
		git("config", "user.name", "Test")
		git("config", "commit.gpgsign", "false")
		git("commit", "-q", "--allow-empty", "-m", "first")
		writeMapFiles(t, root, map[string]string{"a.txt": "x\n"})
		cfg := config.DefaultConfig(root)
		off := false
		cfg.LSP.Enabled, cfg.LSP.AutoInstall, cfg.Exec.Confirm = &off, "false", &off
		if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
			t.Fatal(err)
		}
		client := &committer{}
		c, err := New(root, Options{LLMClient: client})
		if err != nil {
			t.Fatal(err)
		}
		start, err := c.SessionStart(SessionStartParams{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.SessionMessage(context.Background(), SessionMessageParams{
			SessionID: start.SessionID, Content: "commit a.txt", AllowExec: true, Apply: apply,
		})
		_ = c.Close()
		if err != nil {
			t.Fatal(err)
		}
		want := "first"
		if apply {
			want = "by the model"
		}
		if got := git("log", "-1", "--pretty=%s"); got != want || client.offered != apply {
			t.Errorf("apply %v: last commit %q, offered %v; the model saw %s", apply, got, client.offered, client.saw)
		}
		if !apply && !strings.Contains(client.saw, "real repository") {
			t.Errorf("the model is not told why: %s", client.saw)
		}
	}
}
