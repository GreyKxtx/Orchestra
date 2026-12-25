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

// A relative link counts from the folder it really lies in, and so do the names
// in its target. The system is the judge: once the target is made, the path
// leads where it was said to.
func TestPlaces_RelativeLinksToNothingYet(t *testing.T) {
	symlink := func(t *testing.T, target, link string) {
		t.Helper()
		if err := os.Symlink(filepath.FromSlash(target), link); err != nil {
			t.Skipf("symlinks need a privilege here: %v", err)
		}
	}
	for _, c := range []struct {
		name  string
		links [][2]string // where, and to what
		ask   string
		want  string
	}{
		{"behind another link", [][2]string{{".st", "a/b/state"}, {"a/b/state/tasks", "../tasks"}}, ".st/tasks", "a/b/tasks"},
		{"beside", [][2]string{{"a/one", "two"}}, "a/one", "a/two"},
		{"through a link in the target", [][2]string{{"lnk", "a/b/state"}, {"up", "lnk/tasks"}}, "up", "a/b/state/tasks"},
		{"a chain", [][2]string{{"one", "a/two"}, {"a/two", "b/three"}}, "one", "a/b/three"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "a/b/state"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, l := range c.links {
				symlink(t, l[1], filepath.Join(root, filepath.FromSlash(l[0])))
			}
			ask := c.ask + "/ORC-9.md"
			before := func() (string, string) {
				placeOf, err := Places(root)
				if err != nil {
					t.Fatal(err)
				}
				place, inside, err := placeOf(ask)
				if err != nil || !inside {
					t.Fatalf("inside=%v err=%v", inside, err)
				}
				real, err := RealRel(root, ask)
				if err != nil {
					t.Fatal(err)
				}
				return place, real
			}
			want := c.want + "/ORC-9.md"
			if place, real := before(); place != want || real != want {
				t.Errorf("before: the place is %q and the path written %q, want %q", place, real, want)
			}
			made := filepath.Join(root, filepath.FromSlash(want))
			if err := os.MkdirAll(filepath.Dir(made), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(made, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ask))); err != nil {
				t.Fatalf("the system does not find it there: %v", err)
			}
			if place, real := before(); place != want || real != want {
				t.Errorf("after: %q and %q", place, real)
			}
		})
	}
}

// A path is followed through a link to what is not there yet, and one that
// leads out of the project is refused before anything is there.
func TestRealRel_FollowsALinkToNothingYet(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	gone := func(dir, link string) {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		linkDir(t, dir, filepath.Join(root, link))
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
	gone(filepath.Join(root, "work"), "foo")
	gone(filepath.Join(outside, "work"), "out")
	if real, err := RealRel(root, "foo/sub/ORC-9.md"); err != nil || real != "work/sub/ORC-9.md" {
		t.Errorf("foo leads to %q, %v", real, err)
	}
	if _, rel, err := ResolveWorkspacePath(root, "foo/a.md"); err != nil || rel != "foo/a.md" {
		t.Errorf("the path keeps its name: %q, %v", rel, err)
	}
	if _, _, err := ResolveWorkspacePath(root, "out/a.md"); err == nil {
		t.Error("out leads outside")
	}
}
