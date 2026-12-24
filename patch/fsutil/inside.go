package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrOutsideWorkspace marks a path that resolves outside the workspace. It is
// deliberately not fs.ErrNotExist: a gate that rests on a record must tell a
// record it may not read from one that was never written.
var ErrOutsideWorkspace = errors.New("leads outside the project")

// ReadInWorkspace reads a file that has to be the project's own: path, with
// every link on the way resolved, must stay inside root. A file that is there
// and does not is reported as ErrOutsideWorkspace, by its name relative to root: a caller
// that only wants the text treats it as absent, a gate refuses. path is a path
// as os.ReadFile takes it, not one relative to root.
func ReadInWorkspace(root, path string) ([]byte, error) {
	abs, err := resolveOwn(root, path)
	if errors.Is(err, ErrOutsideWorkspace) {
		// Where there is no file at all, a linked folder or not, it is missing.
		if _, statErr := os.Lstat(path); errors.Is(statErr, fs.ErrNotExist) {
			return nil, statErr
		}
		return nil, fmt.Errorf("%s %w", ownName(root, path), ErrOutsideWorkspace)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return os.ReadFile(abs)
}

// CheckWriteInWorkspace refuses a write that would land outside root, through
// a link on the way or through one whose target does not exist yet. The error
// names the file relative to root only.
func CheckWriteInWorkspace(root, path string) error {
	name := ownName(root, path)
	abs, err := resolveOwn(root, path)
	if err != nil {
		return fmt.Errorf("not writing %s: it %w", name, ErrOutsideWorkspace)
	}
	// ResolveInWorkspace cannot follow a link that leads nowhere and lets it
	// pass; creating the file would create its target.
	if _, err := os.Lstat(abs); err == nil {
		if _, err := os.Stat(abs); err != nil {
			return fmt.Errorf("not writing %s: it is a link that cannot be followed", name)
		}
	}
	return nil
}

// ownName is path as an error may name it: relative to root.
func ownName(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.Base(path)
}

func resolveOwn(root, path string) (string, error) {
	// An empty root must not turn into the current directory.
	if root == "" {
		return "", fmt.Errorf("workspace root is empty")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs, _, err := ResolveInWorkspace(rootAbs, pathAbs)
	return abs, err
}
