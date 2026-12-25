package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Entry is one remembered note, for a person to look through.
type Entry struct {
	ID     string // of the whole entry: two that read the same have one ID
	Scope  string // "project" | "global"
	Type   string
	Text   string    // without the header line
	At     time.Time // zero for an entry without a date
	Pinned bool
}

// ErrNoEntry: the entry is not in the file, or not any more. No error of this
// file says what an entry reads.
var ErrNoEntry = errors.New("no such memory entry")

// managedFile is the file of a scope a person looks through, and the folder it
// may not lead out of ("" for the user's own).
func (s *Store) managedFile(scope string) (path, inside string, err error) {
	switch scope {
	case "project":
		return filepath.Join(s.workspaceRoot, ".orchestra", "memory", "agent.md"), s.workspaceRoot, nil
	case "global":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(home, ".orchestra", "memory.md"), "", nil
	}
	return "", "", fmt.Errorf("memory scope %q has no list: use project or global", scope)
}

// readManaged gives a missing file as an empty one.
func readManaged(path, inside string) (string, error) {
	var data []byte
	var err error
	if inside == "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = fsutil.ReadInWorkspace(inside, path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read memory: %w", err)
	}
	return string(data), nil
}

// Entries lists what is remembered in a scope, newest first; entries without a
// date come last. A scope that is switched off is listed too: what it keeps is
// still there.
func (s *Store) Entries(scope string) ([]Entry, error) {
	path, inside, err := s.managedFile(scope)
	if err != nil {
		return nil, err
	}
	content, err := readManaged(path, inside)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, text := range reverseEntries(splitEntries(content)) {
		e := Entry{ID: entryID(text), Scope: scope, Type: EntryTypeOf(text), Text: text, Pinned: IsPinnedEntry(text)}
		// Only a line with a date is a header. By hand a note may start with
		// an asterisk as well.
		if at, ok := entryTimestamp(text); ok {
			e.At, e.Text = at, entryBody(text)
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(a, b Entry) int { return b.At.Compare(a.At) })
	return out, nil
}

func entryID(entry string) string {
	sum := sha256.Sum256([]byte(entry))
	return hex.EncodeToString(sum[:6])
}

// Forget removes one entry and leaves every other byte of the file. Of several
// that read the same one goes.
func (s *Store) Forget(scope, id string) error {
	path, inside, err := s.managedFile(scope)
	if err != nil {
		return err
	}
	// Before the lock, which makes a folder and a file: nothing is made where
	// there is nothing to forget, and nothing outside the project.
	if inside != "" {
		for _, p := range []string{path, path + ".lock"} {
			if err := fsutil.CheckWriteInWorkspace(inside, p); err != nil {
				return err
			}
		}
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return ErrNoEntry
	}
	unlock, err := fsutil.LockFile(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	content, err := readManaged(path, inside)
	if err != nil {
		return err
	}
	spans := entrySpans(content)
	for i := len(spans) - 1; i >= 0; i-- {
		if e := spans[i]; entryID(e.text) == id {
			return replaceManaged(path, content[:e.from]+content[e.to:])
		}
	}
	return ErrNoEntry
}

// replaceManaged writes the file as a whole, with the rights it has. A link
// stays a link: the user's own file may lie with their other settings.
func replaceManaged(path, content string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if link, err := os.Lstat(path); err == nil && link.Mode()&os.ModeSymlink != 0 {
		if path, err = fsutil.RealPath(path); err != nil {
			return err
		}
	}
	return fsutil.AtomicWriteFile(path, []byte(content), st.Mode().Perm())
}
