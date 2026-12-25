package backlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	memoryFile = ".orchestra/backlog.json"
	lockFile   = ".orchestra/backlog.lock"
)

// memory is what this computer remembers of the project's tasks. It is not for
// Git, and nothing is lost for good without it: numbers go on from the files
// there are, and every task asks to be looked at again.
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
	data, err := s.readFile(s.path(memoryFile))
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
	if err := fsutil.AtomicWriteFile(s.path(memoryFile), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("%s: %w", memoryFile, err)
	}
	return nil
}

// lock keeps every other writer out, in this process and in others. A release
// is given back with the memory as it is under the lock.
func (s *Store) lock() (memory, func(), error) {
	for _, rel := range []string{lockFile, memoryFile} {
		if err := fsutil.CheckWriteInWorkspace(s.root, s.path(rel)); err != nil {
			return memory{}, nil, err
		}
	}
	unlock, err := fsutil.LockFile(s.path(lockFile))
	if err != nil {
		return memory{}, nil, err
	}
	mem, err := s.loadMemory()
	if err != nil {
		unlock()
		return memory{}, nil, err
	}
	return mem, unlock, nil
}

// settle lets an edit that is being made finish and keeps the next one out
// while the tasks are read: the file and what is remembered of it are written
// one after the other, and in between a task looks changed by a stranger. It
// makes no lock file (without one nothing was ever written here), and it does
// not wait forever: late, the tasks are read as they are.
func (s *Store) settle() (release func()) {
	path := s.path(lockFile)
	if fsutil.CheckWriteInWorkspace(s.root, path) != nil {
		return func() {}
	}
	for end := time.Now().Add(settleWait); ; time.Sleep(settlePause) {
		unlock, err := fsutil.TryLockFile(path)
		if err == nil {
			return unlock
		}
		if !errors.Is(err, fsutil.ErrLocked) || time.Now().After(end) {
			return func() {}
		}
	}
}

const (
	settleWait  = 2 * time.Second
	settlePause = 2 * time.Millisecond
)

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
