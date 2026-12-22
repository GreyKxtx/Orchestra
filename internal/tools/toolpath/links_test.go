package toolpath

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// linkDir makes link a directory link to target: a junction on Windows, which
// needs no privilege — and which Go stopped resolving in EvalSymlinks.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestResolveWorkspacePath_ADirectoryLinkOutIsAnEscape(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkDir(t, outside, filepath.Join(root, "link"))
	for _, p := range []string{"link", "link/secret.txt", "link/new.txt", "link/new/deeper.txt"} {
		if abs, _, err := ResolveWorkspacePath(root, p); err == nil {
			t.Errorf("%s resolved to %s, which is outside the workspace", p, abs)
		}
	}
}

func TestResolveWorkspacePath_ADirectoryLinkInsideIsFine(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "real", "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(root, "real"), filepath.Join(root, "link"))
	for _, p := range []string{"link", "link/a.txt", "link/new.txt"} {
		if _, rel, err := ResolveWorkspacePath(root, p); err != nil || rel != p {
			t.Errorf("%s: %q, %v", p, rel, err)
		}
	}
	// A project opened through a link is its own root.
	alias := filepath.Join(t.TempDir(), "alias")
	linkDir(t, root, alias)
	if _, rel, err := ResolveWorkspacePath(alias, "real/a.txt"); err != nil || rel != "real/a.txt" {
		t.Errorf("a workspace opened through a link: %q, %v", rel, err)
	}
}
