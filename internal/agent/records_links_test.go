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
	log, err := readDecisionLogRaw(root)
	if err == nil {
		t.Error("decision log: no error")
	}
	for name, got := range map[string]string{
		"scratchpad":   readOrchestraScratchpad(root),
		"decision log": log,
		"overlay":      readProjectFile(root, ".orchestra/playbooks/local/backend.md"),
	} {
		if strings.Contains(got, "SECRET") {
			t.Errorf("%s: read through the link: %q", name, got)
		}
	}
}

func TestOrchestraScratchpad_IsNotRewrittenThroughALink(t *testing.T) {
	const state = "---\norchestra:\n  phase: execution\n---\nSECRET\n"
	for _, whole := range []bool{false, true} {
		root, outside := t.TempDir(), t.TempDir()
		target := filepath.Join(outside, "state.md")
		if err := os.WriteFile(target, []byte(state), 0o644); err != nil {
			t.Fatal(err)
		}
		if whole {
			linkDir(t, outside, filepath.Join(root, ".orchestra"))
		} else {
			if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(root, ".orchestra", "state.md")); err != nil {
				t.Skipf("cannot make a file symlink here: %v", err)
			}
		}
		if err := appendWorkerSummaryToScratchpad(root, "worker done"); err == nil {
			t.Errorf("whole=%v: no refusal", whole)
		}
		if got, _ := os.ReadFile(target); string(got) != state {
			t.Errorf("whole=%v: changed outside: %q", whole, got)
		}
		if got := readOrchestraScratchpad(root); strings.Contains(got, "SECRET") {
			t.Errorf("whole=%v: the outside text reaches the prompt: %q", whole, got)
		}
	}
}

// An approval gate whose log leads out stays shut and says why.
func TestPlaybookGates_NameALinkedDecisionLog(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "decisions.md"), []byte("skip a11y yes-do-it"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newArchAgent(t, root)
	if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "decisions.md"), filepath.Join(root, ".orchestra", "decisions.md")); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	narrow := `{"path":".orchestra/playbooks/frontend.md","content":"---\naccepted_risks: [skip a11y]\n---\n"}`
	overlay := `{"path":".orchestra/playbooks/local/frontend.md","content":"---\ndecision_ref: yes-do-it\n---\n"}`
	for name, err := range map[string]error{
		"narrowing": a.checkDeptPlaybookNarrowing([]byte(narrow)),
		"overlay":   a.checkLocalPlaybookOverlayGate("write", []byte(overlay)),
	} {
		if err == nil || !strings.Contains(err.Error(), ".orchestra/decisions.md leads outside the project") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
