package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// AtomicWriteFile writes data to path atomically: temp file in the same
// directory, fsync, then rename over the target. Used for .orchestra/
// artifacts (plan.json, diff.txt, last_run.jsonl, discovery files)
// where a half-written file would corrupt a subsequent --from-plan
// replay or confuse a watching client.
//
// H4 in architecture audit: this helper lived in internal/daemon for
// historical reasons even though every non-daemon caller (apply.go,
// core.go) imported the daemon package just to reach it. Moved here
// so daemon can shrink to its actual scope.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	return AtomicWriteFileIf(path, data, perm, nil)
}

// AtomicWriteFileIf is AtomicWriteFile that asks once more: ready runs when the
// new file lies beside the old one, right before it takes its place, and an
// error of it leaves the old one as it is and comes back as it was given. An
// editor knows no lock of ours, so a file people edit is compared there with
// what the change was made from.
func AtomicWriteFileIf(path string, data []byte, perm os.FileMode, ready func() error) error {
	dir := filepath.Dir(path)
	tmpName, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	// os.Rename replaces an existing target on every platform (MoveFileEx
	// with MOVEFILE_REPLACE_EXISTING on Windows). When it fails there, it is
	// usually a moment's sharing violation — an antivirus scan, a reader
	// holding the file — so it is retried before anything else.
	var renameErr error
	for attempt := 0; attempt < renameAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * renameBackoff)
		}
		if ready != nil {
			if err := ready(); err != nil {
				_ = os.Remove(tmpName)
				return err
			}
		}
		if renameErr = os.Rename(tmpName, path); renameErr == nil {
			_ = os.Chmod(path, perm)
			syncDir(dir)
			return nil
		}
	}
	// The old fallback removed the target and renamed again: when that second
	// rename failed too, the target and the temp file were both gone (DATA-4,
	// the bug H9 fixed in the applier). Overwriting in place is not atomic
	// for readers, but the target never goes missing.
	if err := os.WriteFile(path, data, perm); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to replace %s (rename: %v): %w", path, renameErr, err)
	}
	_ = os.Remove(tmpName)
	return nil
}

// writeTemp writes data, synced, to a new file beside path and gives its name.
func writeTemp(path string, data []byte) (tmpName string, err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create directory: %w", err)
	}
	// Best-effort: keep Orchestra's own artifact directory private on Unix.
	// Only that directory: this helper writes elsewhere too, and it used to
	// chmod 0700 whatever directory the file happened to be in (DATA-4).
	if filepath.Base(dir) == ".orchestra" {
		_ = os.Chmod(dir, 0700)
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName = tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return "", fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return "", fmt.Errorf("failed to sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("failed to close temp file: %w", err)
	}
	return tmpName, nil
}

// AtomicWriteFileIf is AtomicWriteFile for a file somebody else may be writing:
// check is called immediately before every attempt to put the new text in
// place, and its error, returned as it is, ends the write with the file as it
// was. A file that stays busy is an error too: nothing is ever written over it
// in place.
//
// What remains is the moment between check's reading of the file and the
// rename, which takes no condition: a save that falls into it is replaced. A
// program that holds the file open and saves into it after the rename writes
// to the replaced file, not to the new one.
func AtomicWriteFileIf(path string, data []byte, perm os.FileMode, check func() error) error {
	tmpName, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	// Before the rename: after it the file may be somebody else's again.
	_ = os.Chmod(tmpName, perm)
	err = tryIf(check, func() error { return os.Rename(tmpName, path) })
	if err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// RemoveFileIf deletes the file at path, with check called immediately before
// every attempt, as in AtomicWriteFileIf and with the same moment left between
// the two. A file that is not there is deleted.
func RemoveFileIf(path string, check func() error) error {
	err := tryIf(check, func() error {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// tryIf repeats act, each time after a check that passed, while the system
// refuses it.
func tryIf(check, act func() error) error {
	var err error
	for attempt := 0; attempt < renameAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * renameBackoff)
		}
		if err := check(); err != nil {
			return err
		}
		err = act()
		if err == nil {
			return nil
		}
		if f, ok := err.(final); ok {
			return f.error
		}
	}
	return err
}

// final is an error of an attempt that another one would not change.
type final struct{ error }

const (
	renameAttempts = 5
	renameBackoff  = 20 * time.Millisecond
)

// syncDir fsyncs the directory so the rename itself survives a power loss
// (POSIX: directory metadata is not flushed by the file's own fsync).
// Best-effort: on Windows directories cannot be opened for sync this way
// and NTFS journals metadata anyway, so errors are ignored.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
