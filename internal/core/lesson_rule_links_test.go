package core

import (
	"os"
	"path/filepath"
	"testing"
)

// A rule must not be appended through a link that leads out of the project,
// whether or not its target exists.
func TestAppendProjectInstructionsLine_LinkedOutOfTheProject(t *testing.T) {
	for name, existing := range map[string]bool{"live": true, "dangling": false} {
		t.Run(name, func(t *testing.T) {
			root, target := t.TempDir(), filepath.Join(t.TempDir(), "profile")
			if existing {
				if err := os.WriteFile(target, []byte("mine\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, filepath.Join(root, "ORCHESTRA.md")); err != nil {
				t.Skipf("cannot make a file symlink here: %v", err)
			}
			if err := appendProjectInstructionsLine(root, "rule"); err == nil {
				t.Error("appended through the link")
			}
			data, err := os.ReadFile(target)
			if existing && string(data) != "mine\n" || !existing && err == nil {
				t.Errorf("the file outside changed: %q", data)
			}
		})
	}
}
