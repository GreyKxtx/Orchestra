package tools

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	toolfs "github.com/orchestra/orchestra/internal/tools/fs"
)

// The runtime's checks see a file that resolves outside the project as no
// file, with nothing staged and through a turn's overlay alike.
func TestView_DoesNotReadOutsideTheProject(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "decisions.md"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".orchestra")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}
	overlay := toolfs.NewOverlay(root, toolfs.OverlayOptions{DryRun: true})
	for name, read := range map[string]func(string) ([]byte, error){
		"disk":    testMemoryRunner(t, root).View(context.Background()).ReadFile,
		"overlay": overlay.ReadFile,
	} {
		if data, err := read(".orchestra/decisions.md"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: got %q, %v", name, data, err)
		}
	}
}
