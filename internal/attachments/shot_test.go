package attachments

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// A linked .orchestra leads elsewhere, inside the project or not: nothing is
// removed through it.
func TestRemoveShot_ThroughALinkedRuntimeFolder(t *testing.T) {
	const name = "shot-1-0123abcd.png"
	root := t.TempDir()
	for _, target := range []string{filepath.Join(root, "elsewhere"), t.TempDir()} {
		file := filepath.Join(target, "attachments", name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(root, ".orchestra")
		if runtime.GOOS == "windows" {
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput(); err != nil {
				t.Fatalf("mklink: %v\n%s", err, out)
			}
		} else if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
		if err := RemoveShot(root, name); !errors.Is(err, ErrNotAttachment) {
			t.Errorf("%s: %v", target, err)
		}
		if _, err := os.Stat(file); err != nil {
			t.Errorf("%s: %v", target, err)
		}
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
}
