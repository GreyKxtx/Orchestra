package excludes

import (
	"path"
	"testing"
)

func TestMayHide(t *testing.T) {
	for _, c := range []struct {
		entry, folder string
		want          bool
	}{
		{"gen", "web", true}, {"*.go", "web", true}, {"g[ab]n", "web", true},
		{"web/x", "web", true}, {"web/x", "web/x/y", true}, {"web/x", "web/y", false}, {"web/x", "webs", false},
		{"w*/x", "web", true}, {"w?/x", "web", false}, {"*/x/y", "web/z", false}, {"x/y", ".", true},
		{"w[^a]b/x", "w/b", true}, {"docs/[ab]", "web", false}, {"web/[", "web", true},
		{"vendor", "web", false}, {"web/vendor/x", "web", false}, {"*/dist", "web", false}, {"/build/", "web", false}, {"!web", "web", false},
		{"[d]ist", "web", true}, {"web/[a/dist/b]", "web", true},
		{"old", "web", false}, {"oldest", "web", false}, {"web/out/x", "web", false}, {"web/out", "web", false}, {"web/*/out", "web", true},
		{"anything", "old/web", false}, {"anything", "web/out", false},
	} {
		was := New([]string{"old*", "web/out"})
		if got := New([]string{"old*", "web/out", c.entry}).MayHide(c.folder, was); got != c.want {
			t.Errorf("%q in %q: %v", c.entry, c.folder, got)
		}
	}
}

// The graph never leaves out the root, whatever an entry says of a dot.
func TestMayHide_TheRootIsNeverHidden(t *testing.T) {
	for _, old := range []string{".*", "?", "."} {
		was := New([]string{old})
		if !New([]string{old, "*.go"}).MayHide(".", was) {
			t.Errorf("beside %q", old)
		}
		if New([]string{old, "vendor"}).MayHide(".", was) {
			t.Errorf("vendor beside %q", old)
		}
	}
}

// Whatever a new entry really takes out of a folder, MayHide says so before.
func TestMayHide_MissesNothingThatHides(t *testing.T) {
	names := []string{"a", "b", "ab", "vendor"}
	var paths []string
	for _, x := range names {
		paths = append(paths, x)
		for _, y := range names {
			paths = append(paths, x+"/"+y)
			for _, z := range names {
				paths = append(paths, x+"/"+y+"/"+z)
			}
		}
	}
	bits := []string{"a", "b", "a*", "?", "[ab]", "[^x]", "vendor", "v*"}
	entries := append([]string{"a[^x]b", "a[^x]b/a", "a[/]b/b", "a/b[^x]a"}, bits...)
	for _, x := range bits {
		for _, y := range bits {
			entries = append(entries, x+"/"+y, x+"/"+y+"/a")
		}
	}
	for _, old := range append([]string{""}, entries...) {
		was := New([]string{old})
		for _, e := range entries {
			now := New([]string{old, e})
			for _, folder := range []string{"a", "b", "a/b", "ab/a"} {
				if now.MayHide(folder, was) {
					continue
				}
				for _, p := range paths {
					in := p == folder || len(p) > len(folder) && p[:len(folder)+1] == folder+"/"
					if in && now.Hides(p) && !was.Hides(p) {
						t.Fatalf("%q beside %q hides %s of %s", e, old, path.Base(p), folder)
					}
				}
			}
		}
	}
}
