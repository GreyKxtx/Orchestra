package retention

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orchestra/orchestra/patch/applier"
)

func fill(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// The export directory may hold patches of the user's own.
func TestPrunePatches_RemovesOnlyExports(t *testing.T) {
	mine := []string{"a.patch", "orchestra-notes.patch", "orchestra-20260101T000000.patch.patch", "orchestra-2026.patch", "user0.patch"}
	dir := fill(t, append(mine, "orchestra-20260101T000000.patch", "orchestra-20260102T000000.patch", "orchestra-20260103T000000.patch")...)
	if got := PrunePatches(dir, "orchestra-20260103T000000.patch", 1); got != 2 {
		t.Errorf("removed %d, want the 2 older exports", got)
	}
	want := append(slices.Clone(mine), "orchestra-20260103T000000.patch")
	slices.Sort(want)
	if got := names(t, dir); !slices.Equal(got, want) {
		t.Fatalf("left %v, want %v", got, want)
	}
}

// The export that was just written stays, whatever the clock said when the
// others were named and however few are kept.
func TestPrunePatches_NeverRemovesTheOneJustWritten(t *testing.T) {
	for _, keep := range []int{0, 1, 2} {
		dir := fill(t, "orchestra-20260101T000000.patch", "orchestra-20270102T000000.patch", "orchestra-20270103T000000.patch")
		PrunePatches(dir, "orchestra-20260101T000000.patch", keep)
		got := names(t, dir)
		if !slices.Contains(got, "orchestra-20260101T000000.patch") {
			t.Fatalf("keep %d: the export just written is gone: %v", keep, got)
		}
		if want := max(keep, 1); len(got) != want {
			t.Fatalf("keep %d: left %v", keep, got)
		}
	}
}

func TestPrunePatches_KnowsTheNameExportsGet(t *testing.T) {
	name := filepath.Base(applier.DefaultPatchPath("x"))
	dir := fill(t, name, "orchestra-20990101T000000.patch")
	if got := PrunePatches(dir, "orchestra-20990101T000000.patch", 1); got != 1 {
		t.Fatalf("an export named %s is never pruned", name)
	}
}
