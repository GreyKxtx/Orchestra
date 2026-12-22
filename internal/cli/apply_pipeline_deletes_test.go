package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// The coder's deletes and renames are carried out with its other changes, and
// the critic is told of them. They were dropped without a word, and the run
// reported success.
func TestPipelineApply_DeletesAndRenames(t *testing.T) {
	dir := pipelineProject(t)
	for name, text := range map[string]string{"old.txt": "old\n", "from.txt": "moved\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mock := &pipelineLLM{coder: func(c pipelineCall) *llm.CompleteResponse {
		switch c.step {
		case 1:
			return callTool("fs.delete", map[string]any{"path": "old.txt"})
		case 2:
			return callTool("fs.rename", map[string]any{"path": "from.txt", "new_path": "to.txt"})
		}
		return finalAnswer("done")
	}}
	res := runPipelineApply(t, mock, true)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if text, ok := onDisk(t, dir, "to.txt"); !ok || text != "moved\n" {
		t.Errorf("to.txt = %q %v", text, ok)
	}
	for _, name := range []string{"old.txt", "from.txt"} {
		if _, ok := onDisk(t, dir, name); ok {
			t.Errorf("%s is still there", name)
		}
		if !strings.Contains(res.stderr, name) {
			t.Errorf("the run does not say it deleted %s: %q", name, res.stderr)
		}
	}
	if last := readLastResult(t, dir); strings.Join(last.ChangedFiles, " ") != "from.txt old.txt to.txt" {
		t.Errorf("last_result.json: %v", last.ChangedFiles)
	}
}
