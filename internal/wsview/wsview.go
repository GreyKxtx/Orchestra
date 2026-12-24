// Package wsview reads the project the way an agent sees it.
//
// Agents stage their edits: the turn keeps them in its overlay, and a task in
// its own layer over its spawner's (internal/tools/fs). The disk holds only
// what was applied. A runtime check that reads the disk judges a different
// project from the one the agents built: a Lead writes the brief its workers
// need, and the spawn gate, reading the disk, finds none (ORC-6).
//
// So the checks take a View, and the runtime hands them the view of the agent
// the check is about: its own staged changes over its owners', over the disk.
package wsview

import (
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// View reads project files by slash path relative to the project root.
type View interface {
	// ReadFile returns the file's content, or an error that satisfies
	// errors.Is(err, fs.ErrNotExist) when there is no such file, and
	// errors.Is(err, fsutil.ErrOutsideWorkspace) when it is not the project's.
	ReadFile(rel string) ([]byte, error)
}

// Disk is the view of a project root with nothing staged.
type Disk string

// ReadFile reads rel from under the root. A file that resolves outside it is
// not the project's: the error is fsutil.ErrOutsideWorkspace.
func (d Disk) ReadFile(rel string) ([]byte, error) {
	return fsutil.ReadInWorkspace(string(d), filepath.Join(string(d), filepath.FromSlash(Clean(rel))))
}

// Exists reports whether v has a file at rel.
func Exists(v View, rel string) bool {
	_, err := v.ReadFile(rel)
	return err == nil
}

// Outside is the error of a rel that leads out of the project, or nil. A gate
// asks it before taking a file it could not read for one that is not there.
func Outside(v View, rel string) error {
	if _, err := v.ReadFile(rel); errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return err
	}
	return nil
}

// Clean normalizes a project-relative path to the slash form staged files are
// keyed by.
func Clean(rel string) string {
	p := path.Clean(strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/"))
	return strings.TrimPrefix(p, "./")
}
