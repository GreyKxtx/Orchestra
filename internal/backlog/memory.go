package backlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Two locks, always taken in this order:
//
//   - lockFile, in the project, guards the folder of tasks. It goes with the
//     folder, so everybody who works on the project meets at it: two windows,
//     two users of one computer, a container with a home of its own. Whoever
//     reads takes this one alone.
//   - Options.Memory + ".lock" guards the memory, beside it. The memory is only
//     written under both.
//
// lockFile holds nothing and vouches for nothing: one that comes with a clone
// is a lock like any other.
const lockFile = ".orchestra/backlog.lock"

// memory is what this computer remembers of the project's tasks, in the file
// Options.Memory. Nothing is lost for good without it (a new clone, a project
// moved elsewhere): numbers go on from the files there are, and every task asks
// to be looked at again.
type memory struct {
	Last     map[string]int    `json:"last"`     // the last number given out, by prefix
	Seen     map[string]string `json:"seen"`     // the hash of the file a person saw, by id
	Imported []string          `json:"imported"` // keys of what was taken from documents (Task.From)
}

// loadMemory gives an empty memory for a file that is missing or spoilt. One
// that is there and cannot be read is an error besides: written over, it would
// be lost.
func (s *Store) loadMemory() (memory, error) {
	var m memory
	data, err := readPatiently(context.Background(), s.memory, func() ([]byte, error) { return os.ReadFile(s.memory) })
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	} else if err == nil && json.Unmarshal(data, &m) != nil {
		m = memory{}
	}
	if m.Last == nil {
		m.Last = map[string]int{}
	}
	if m.Seen == nil {
		m.Seen = map[string]string{}
	}
	return m, err
}

func (m memory) clone() memory {
	return memory{maps.Clone(m.Last), maps.Clone(m.Seen), slices.Clone(m.Imported)}
}

func (s *Store) saveMemory(m memory) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := fsutil.AtomicWriteFile(s.memory, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("the backlog store's memory: %w", err)
	}
	return nil
}

func (s *Store) checkMemory() error {
	if !filepath.IsAbs(s.memory) {
		return fmt.Errorf("%w: %q", ErrNoMemory, s.memory)
	}
	return nil
}

// lock keeps every other writer and reader out, in this process and in others,
// and tells what they have left: the memory and the folder of the tasks.
func (s *Store) lock() (mem memory, dir string, unlock func(), err error) {
	if err := s.checkMemory(); err != nil {
		return mem, "", nil, err
	}
	// Asked here only to make nothing for a folder that is refused anyway.
	if _, err := s.folder(); err != nil {
		return mem, "", nil, err
	}
	if err := fsutil.CheckWriteInWorkspace(s.root, s.path(lockFile)); err != nil {
		return mem, "", nil, err
	}
	unlockFolder, err := fsutil.LockFile(s.path(lockFile))
	if err != nil {
		return mem, "", nil, err
	}
	defer func() {
		if err != nil {
			unlockFolder()
		}
	}()
	if err := os.MkdirAll(filepath.Dir(s.memory), 0o700); err != nil {
		return mem, "", nil, err
	}
	unlockMemory, err := fsutil.LockFile(s.memory + ".lock")
	if err != nil {
		return mem, "", nil, err
	}
	defer func() {
		if err != nil {
			unlockMemory()
		}
	}()
	if mem, err = s.loadMemory(); err != nil {
		return mem, "", nil, err
	}
	if dir, err = s.folder(); err != nil {
		return mem, "", nil, err
	}
	s.sweep(dir)
	return mem, dir, func() { unlockMemory(); unlockFolder() }, nil
}

// reading calls read with the folder of the tasks, no writer at work. Where the
// lock could not be had, the tasks may move under the reader's hands: it asks
// once more where they are, and reads again if that has changed.
func (s *Store) reading(ctx context.Context, read func(dir string) error) error {
	if err := s.checkMemory(); err != nil {
		return err
	}
	release, locked, err := s.settle(ctx)
	if err != nil {
		return err
	}
	defer release()
	dir, err := s.folder()
	if err != nil {
		return err
	}
	for range readAttempts {
		err = read(dir)
		if locked {
			break
		}
		now, folderErr := s.folder()
		if folderErr != nil {
			return folderErr
		}
		if now == dir {
			break
		}
		dir = now
	}
	return err
}

// settle lets an edit that is being made finish and keeps the next one out
// while the tasks are read: the file and what is remembered of it are written
// one after the other, and in between a task looks changed by a stranger. It
// makes no lock file (without one nothing was ever written here), and it does
// not wait forever: late, the tasks are read as they are.
func (s *Store) settle(ctx context.Context) (release func(), locked bool, err error) {
	none := func() {}
	path := s.path(lockFile)
	if fsutil.CheckWriteInWorkspace(s.root, path) != nil {
		return none, false, nil
	}
	for end := time.Now().Add(settleWait); ; time.Sleep(settlePause) {
		if err := ctx.Err(); err != nil {
			return none, false, err
		}
		unlock, err := fsutil.TryLockFile(path)
		if err == nil {
			return unlock, true, nil
		}
		if !errors.Is(err, fsutil.ErrLocked) || time.Now().After(end) {
			return none, false, nil
		}
	}
}

var settleWait = 2 * time.Second

const settlePause = 2 * time.Millisecond

// highest is the largest number the memory knows of: given out here, or that
// of a task a person has seen. The file may be gone since.
func (m memory) highest(prefix string) int {
	top := 0
	if n := m.Last[prefix]; n > 0 && n <= maxNumber {
		top = n
	}
	for id := range m.Seen {
		if p, n := splitID(id); p == prefix {
			top = max(top, n)
		}
	}
	return top
}

func (m memory) used(id string) {
	prefix, n := splitID(id)
	m.Last[prefix] = max(m.highest(prefix), n)
}

// imported records what a task was made of; false when there is nothing new.
func (m *memory) imported(from string) bool {
	key := importKey(from)
	if key == "" || slices.Contains(m.Imported, key) {
		return false
	}
	m.Imported = append(m.Imported, key)
	return true
}

var importKeyRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// importKey is the key in the From of a task taken from a document, or "".
func importKey(from string) string {
	i := strings.LastIndexByte(from, '#')
	if i <= 0 || strings.HasPrefix(from, "check:") || !importKeyRe.MatchString(from[i+1:]) {
		return ""
	}
	return from[i+1:]
}

func (s *Store) path(rel string) string { return filepath.Join(s.root, filepath.FromSlash(rel)) }
