package toolpath

import (
	"path/filepath"
	"testing"
)

// A target may begin at the root of a drive it does not name: the one the link
// is on.
func TestFollow_ATargetWithoutItsDrive(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "tasks")
	for _, to := range []string{want, want[len(filepath.VolumeName(want)):], "tasks"} {
		links := maxLinks
		got, err := follow(map[string]string{}, root, to, &links)
		if err != nil || got != want {
			t.Errorf("%s leads to %q, %v; want %q", to, got, err, want)
		}
	}
}
