package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Test" on a server that does not start said "MCP OK" and "0 tool(s)".
func TestMCPTest_AServerThatDoesNotStartIsNotOK(t *testing.T) {
	a := newTestAppForPaste(t)
	path := filepath.Join(t.TempDir(), ".orchestra.yml")
	yml := "project_root: .\nllm:\n  provider: openai\nmcp:\n  servers:\n    - name: gone\n      command: [\"no-such-program-orchestra\"]\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	a.cfg.ConfigPath = path
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")

	msg, ok := a.testMCPCmd("gone")().(mcpTestMsg)
	if !ok {
		t.Fatal("no mcpTestMsg")
	}
	if msg.err == nil || !strings.Contains(msg.err.Error(), "gone") {
		t.Fatalf("out = %q, err = %v; want an error that names the server", msg.out, msg.err)
	}
}
