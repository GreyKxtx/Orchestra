package retention

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var (
	usersOwn = []string{"a.patch", "orchestra-notes.patch", "zz.jsonl"}
	exports  = []string{"orchestra-20260101T000000.patch", "orchestra-20260102T000000.patch", "orchestra-20260103T000000.patch"}
)

func TestStored_CountsOnlyExports(t *testing.T) {
	dir := fill(t, slices.Concat(usersOwn, exports)...)
	if err := os.WriteFile(filepath.Join(dir, exports[0]), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "orchestra-20260104T000000.patch"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Patches(dir); got != (Stored{Files: 3, Bytes: 7}) {
		t.Errorf("Patches: %+v", got)
	}
	if got := Matching(dir, ".patch"); got != (Stored{Files: 5, Bytes: 9}) {
		t.Errorf("Matching .patch: %+v", got)
	}
	if got := Matching(dir, ".jsonl"); got != (Stored{Files: 1, Bytes: 1}) {
		t.Errorf("Matching .jsonl: %+v", got)
	}
}

func TestRemovePatches_LeavesTheUsersOwnFiles(t *testing.T) {
	for _, tc := range []struct{ keep, removed int }{{-1, 0}, {0, 3}, {1, 2}, {3, 0}, {9, 0}} {
		dir := fill(t, slices.Concat(usersOwn, exports)...)
		if got := RemovePatches(dir, tc.keep); got != tc.removed {
			t.Errorf("keep %d: removed %d, want %d", tc.keep, got, tc.removed)
		}
		want := slices.Concat(usersOwn, exports[tc.removed:])
		slices.Sort(want)
		if got := names(t, dir); !slices.Equal(got, want) {
			t.Errorf("keep %d: left %v, want %v", tc.keep, got, want)
		}
	}
}

func TestStored_MissingFolderIsZero(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "none")
	if Patches(dir) != (Stored{}) || Matching(dir, "") != (Stored{}) || RemovePatches(dir, 0) != 0 {
		t.Error("a missing folder holds something")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("the folder was made")
	}
}
