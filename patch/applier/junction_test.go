package applier

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/orchestra/orchestra/patch/ops"
)

// A directory link that leads out of the workspace — a junction on Windows,
// which filepath.EvalSymlinks does not resolve — takes no writes with it.
func TestApplyAnyOps_ADirectoryLinkOutIsAnEscape(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "link")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"link/new.txt", "link/deep/new.txt"} {
		_, err := ApplyAnyOps(root, []ops.AnyOp{{
			Op: ops.OpFileWriteAtomic, Path: p,
			WriteAtomic: &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: p, Content: "x"},
		}}, ApplyOptions{})
		if err == nil {
			t.Errorf("%s was written through the link", p)
		}
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Fatalf("written outside the workspace: %v", left)
	}
}
