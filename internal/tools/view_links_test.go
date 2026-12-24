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
	"github.com/orchestra/orchestra/patch/fsutil"
)

// The runtime's checks are told that a file leads out of the project, and are
// not told it is missing, with nothing staged and through a turn's overlay.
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
		if data, err := read(".orchestra/decisions.md"); !errors.Is(err, fsutil.ErrOutsideWorkspace) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: got %q, %v", name, data, err)
		}
	}
}
