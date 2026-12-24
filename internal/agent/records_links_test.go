package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A record that resolves outside the project is not the project's: the prompt
// and the approval gates do not see it.
func TestRecordsOutsideTheProjectAreAbsent(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	for _, name := range []string{"state.md", "decisions.md", "playbooks/local/backend.md"} {
		p := filepath.Join(outside, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("SECRET"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linkDir(t, outside, filepath.Join(root, ".orchestra"))
	for name, got := range map[string]string{
		"scratchpad":   readOrchestraScratchpad(root),
		"decision log": readDecisionLogRaw(root),
		"overlay":      readProjectFile(root, ".orchestra/playbooks/local/backend.md"),
	} {
		if strings.Contains(got, "SECRET") {
			t.Errorf("%s: read through the link: %q", name, got)
		}
	}
}
