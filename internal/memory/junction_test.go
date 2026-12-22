package memory

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// A link inside the memory directory is no way to the rest of the project:
// memory_read has no credential-file check of its own. On Windows the link is
// a junction, which needs no right to make and which filepath.EvalSymlinks
// does not resolve.
func TestMemoryRead_ALinkDoesNotLeadOutOfTheMemoryDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(memoryRelDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".orchestra.env"), []byte("KEY=secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "up")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, root).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(root, link); err != nil {
		t.Skip(err)
	}
	s := &Store{workspaceRoot: root}
	if got, err := s.memoryFilePath(memoryRelDir + "/up/.orchestra.env"); err == nil {
		t.Fatalf("a link led out of the memory directory: %s", got)
	}
}
