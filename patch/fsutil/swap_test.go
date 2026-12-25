package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pass() error { return nil }

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wantText(t *testing.T, path, text string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != text {
		t.Errorf("%s: %q, %v; want %q", filepath.Base(path), got, err, text)
	}
}

func wantAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is there (%v)", filepath.Base(path), err)
	}
}

func TestSwapFileIf_KeepsWhatWasThere(t *testing.T) {
	for name, deep := range map[string]string{"short": "p", "long": strings.Repeat("folder-with-a-long-name/", 14)} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path, prepared, aside := filepath.Join(dir, deep, "a"), filepath.Join(dir, "store", "new"), filepath.Join(dir, "store", "old")
			put(t, path, "old")
			put(t, prepared, "new")
			// Saved after the last look.
			at, err := SwapFileIf(prepared, path, aside, func() error { put(t, path, "saved late"); return nil })
			if errors.Is(err, ErrNoSwap) {
				t.Skip("this file system does not swap")
			}
			if err != nil || at != prepared && at != aside {
				t.Fatalf("%q, %v", at, err)
			}
			wantText(t, path, "new")
			wantText(t, at, "saved late")
			for _, other := range []string{prepared, aside} {
				if other != at {
					wantAbsent(t, other)
				}
			}
		})
	}
}

func TestSwapFileIf_FailsWhole(t *testing.T) {
	dir := t.TempDir()
	path, prepared, aside := filepath.Join(dir, "a"), filepath.Join(dir, "new"), filepath.Join(dir, "old")
	put(t, prepared, "new")
	// Nothing to swap with.
	if at, err := SwapFileIf(prepared, path, aside, pass); err == nil || at != "" {
		t.Fatalf("%q, %v", at, err)
	}
	put(t, path, "old")
	refused := errors.New("changed since")
	if at, err := SwapFileIf(prepared, path, aside, func() error { return refused }); !errors.Is(err, refused) || at != "" {
		t.Fatalf("%q, %v", at, err)
	}
	wantText(t, path, "old")
	wantText(t, prepared, "new")
	wantAbsent(t, aside)
}

func TestMoveFileIf_NeverReplaces(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "sub", "to")
	put(t, from, "mine")
	put(t, to, "theirs")
	if err := MoveFileIf(from, to, pass); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v", err)
	}
	wantText(t, from, "mine")
	wantText(t, to, "theirs")
	if err := os.Remove(to); err != nil {
		t.Fatal(err)
	}
	if err := MoveFileIf(from, to, pass); err != nil {
		t.Fatal(err)
	}
	wantAbsent(t, from)
	wantText(t, to, "mine")
}

func TestNewFile_IsWrittenOnceAndWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "a")
	if err := NewFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := NewFile(path, []byte("two"), 0o644); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v", err)
	}
	wantText(t, path, "one")
}

// What stands at aside is somebody's: it is not written over.
func TestSwapFileIf_RefusesATakenName(t *testing.T) {
	dir := t.TempDir()
	path, prepared, aside := filepath.Join(dir, "a"), filepath.Join(dir, "new"), filepath.Join(dir, "old")
	put(t, path, "old")
	put(t, prepared, "new")
	put(t, aside, "kept")
	if at, err := SwapFileIf(prepared, path, aside, pass); !errors.Is(err, fs.ErrExist) || at != "" {
		t.Errorf("%q, %v", at, err)
	}
	wantText(t, path, "old")
	wantText(t, prepared, "new")
	wantText(t, aside, "kept")
}

// Where the system cannot refuse to replace, a file is still taken in one step.
func TestTake_WithoutRefusing(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "taken")
	cannot := func(string, string) error {
		put(t, from, "saved late")
		return ErrNoSwap
	}
	if err := take(from, to, cannot); err != nil {
		t.Fatal(err)
	}
	wantAbsent(t, from)
	wantText(t, to, "saved late")
	if err := take(from, to, cannot); !errors.Is(err, fs.ErrExist) {
		t.Errorf("err = %v", err)
	}
	wantText(t, to, "saved late")
	wantText(t, from, "saved late")
	if err := TakeFileIf(from, to, pass); !errors.Is(err, fs.ErrExist) {
		t.Errorf("err = %v", err)
	}
}
