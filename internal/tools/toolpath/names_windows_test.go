package toolpath

import "testing"

// Windows takes "a.txt." and "a.txt" for one file. Kept under both names it
// was two staged edits of it, and one of them was lost.
func TestResolve_OneNameForTheFile(t *testing.T) {
	root := t.TempDir()
	want, _, err := ResolveForWrite(root, "docs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"docs/a.txt.", "docs/a.txt ", "docs./a.txt", `docs\a.txt..`} {
		abs, rel, err := ResolveForWrite(root, p)
		if err != nil {
			t.Fatal(err)
		}
		if rel != "docs/a.txt" || abs != want {
			t.Errorf("%q: %q at %q", p, rel, abs)
		}
	}
}
