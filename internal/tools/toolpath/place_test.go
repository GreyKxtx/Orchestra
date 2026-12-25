package toolpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlaces(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	for _, d := range []string{"real/sub", "gone"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkDir(t, filepath.Join(root, "real"), filepath.Join(root, "tasks"))
	linkDir(t, filepath.Join(root, "gone"), filepath.Join(root, "later"))
	linkDir(t, filepath.Join(root, "later"), filepath.Join(root, "chain"))
	linkDir(t, outside, filepath.Join(root, "out"))
	linkDir(t, root, filepath.Join(root, "self"))
	if err := os.Remove(filepath.Join(root, "gone")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	linkDir(t, root, alias)
	for _, from := range []string{root, alias} {
		placeOf, err := Places(from)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			rel, want string
			inside    bool
		}{
			{"plain/new.md", "plain/new.md", true},
			{"tasks", "real", true},
			{"tasks/sub/new.md", "real/sub/new.md", true},
			{"later/a.md", "gone/a.md", true},
			{"chain/a.md", "gone/a.md", true},
			{"self", ".", true},
			{"out/a.md", "", false},
		} {
			got, inside, err := placeOf(c.rel)
			if err != nil || got != c.want || inside != c.inside {
				t.Errorf("%s from %s: %q inside=%v err=%v", c.rel, filepath.Base(from), got, inside, err)
			}
		}
	}
	// Two links that lead to each other lead nowhere: that is no answer.
	if err := os.Mkdir(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(root, "b"), filepath.Join(root, "a"))
	if err := os.Remove(filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	linkDir(t, filepath.Join(root, "a"), filepath.Join(root, "b"))
	placeOf, err := Places(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := placeOf("a/x.md"); err == nil {
		t.Errorf("a loop of links leads to %q", got)
	}
}
