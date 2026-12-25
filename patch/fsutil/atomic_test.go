package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func onlyEntry(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("left in the folder: %v", entries)
	}
}

func TestAtomicWriteFileIf(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a")
	if err := AtomicWriteFileIf(path, []byte("one"), 0o640, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("changed since")
	checks := 0
	err := AtomicWriteFileIf(path, []byte("two"), 0o644, func() error { checks++; return refused })
	if !errors.Is(err, refused) || checks != 1 {
		t.Fatalf("err %v after %d checks", err, checks)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "one" {
		t.Fatalf("%q, %v", got, err)
	}
	onlyEntry(t, dir, "a")
}

// A folder that is not empty can be neither replaced nor deleted: every
// attempt fails, and every one is checked first.
func TestIfVariants_CheckBeforeEachAttempt(t *testing.T) {
	refused := errors.New("changed since")
	for name, act := range map[string]func(path string, check func() error) error{
		"write":  func(path string, check func() error) error { return AtomicWriteFileIf(path, []byte("x"), 0o644, check) },
		"remove": RemoveFileIf,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a")
			if err := os.MkdirAll(filepath.Join(path, "inside"), 0o755); err != nil {
				t.Fatal(err)
			}
			checks := 0
			if err := act(path, func() error { checks++; return nil }); err == nil || checks != renameAttempts {
				t.Errorf("err %v after %d checks", err, checks)
			}
			checks = 0
			err := act(path, func() error {
				if checks++; checks == 3 {
					return refused
				}
				return nil
			})
			if !errors.Is(err, refused) || checks != 3 {
				t.Errorf("err %v after %d checks", err, checks)
			}
			if _, err := os.Stat(filepath.Join(path, "inside")); err != nil {
				t.Error(err)
			}
			onlyEntry(t, dir, "a")
		})
	}
}

func TestRemoveFileIf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	for range 2 { // one that is gone is removed
		if err := RemoveFileIf(path, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("changed since")
	if err := RemoveFileIf(path, func() error { return refused }); !errors.Is(err, refused) {
		t.Fatal(err)
	}
	if err := RemoveFileIf(path, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
