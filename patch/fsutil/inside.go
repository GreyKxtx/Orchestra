package fsutil

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ReadInWorkspace reads a file that has to be the project's own: path, with
// every link on the way resolved, must stay inside root. A file that does not
// is reported as fs.ErrNotExist, so that the caller treats it as absent. path
// is a path as os.ReadFile takes it, not one relative to root.
func ReadInWorkspace(root, path string) ([]byte, error) {
	abs, err := resolveOwn(root, path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return os.ReadFile(abs)
}

// CheckWriteInWorkspace refuses a write that would land outside root, through
// a link on the way or through one whose target does not exist yet. The error
// names the file relative to root only.
func CheckWriteInWorkspace(root, path string) error {
	name := filepath.Base(path)
	if rel, err := filepath.Rel(root, path); err == nil {
		name = filepath.ToSlash(rel)
	}
	abs, err := resolveOwn(root, path)
	if err != nil {
		return fmt.Errorf("not writing %s: it leads outside the project", name)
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
