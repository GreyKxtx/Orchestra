package working

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Turn digests go into the prompt: a sessions folder linked out of the project
// is neither read nor written.
func TestTurnDigests_LinkedOutOfTheProject(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	digest := "\n---\n[turn_digest]\ngoal: SECRET\n"
	if err := os.WriteFile(filepath.Join(outside, "s1.turns.md"), []byte(digest), 0o644); err != nil {
		t.Fatal(err)
	}
	memory := filepath.Join(root, ".orchestra", "memory")
	if err := os.MkdirAll(memory, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(memory, "sessions")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}

	if got := LastTurnDigest(root, "s1"); got != "" {
		t.Errorf("read through the link: %q", got)
	}
	if err := PersistTurnDigest(root, "s2", "[turn_digest]\ngoal: x"); err == nil {
		t.Error("written through the link")
	}
	if _, err := os.Stat(filepath.Join(outside, "s2.turns.md")); err == nil {
		t.Error("a file appeared outside the project")
	}
}
