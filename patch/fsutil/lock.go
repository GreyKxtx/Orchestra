package fsutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// LockFile takes an exclusive lock named by path (a lock file, created if
// missing) and returns its release. It serialises writers both inside the
// process and across processes — two cores on one project (the VS Code
// extension and the TUI), parallel subagents in one — with an OS lock
// (flock / LockFileEx) that the OS drops if the holder dies, so a crash never
// leaves it held. It blocks until the lock is free.
//
// The in-process mutex comes first: OS locks are held by the open file, and
// taking the mutex keeps goroutines from each blocking an OS thread on it.
func LockFile(path string) (release func(), err error) {
	mu := processLock(path)
	mu.Lock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		mu.Unlock()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return lockHeld(path, mu, os.O_RDWR|os.O_CREATE, lockOS)
}

// ProjectLockPath is the lock file of the project in root: whoever changes
// files of the project for Orchestra holds it, the applier of edits first.
func ProjectLockPath(root string) string {
	return filepath.Join(root, ".orchestra", "apply.lock")
}

// LockProject is LockFile on ProjectLockPath. Like any LockFile it is not taken
// twice by one caller. Who needs another lock as well takes that one first and
// this one last.
func LockProject(root string) (release func(), err error) {
	return LockFile(ProjectLockPath(root))
}

// ErrLocked: the lock is held, by this process or another.
var ErrLocked = errors.New("locked")

// TryLockFile is LockFile for a lock file that exists, without the wait: a
// lock somebody holds is ErrLocked. Since the OS drops a dead holder's lock,
// taking it is also how to learn that whoever held it is gone.
func TryLockFile(path string) (release func(), err error) {
	mu := processLock(path)
	if !mu.TryLock() {
		return nil, fmt.Errorf("lock %s: %w", path, ErrLocked)
	}
	return lockHeld(path, mu, os.O_RDWR, tryLockOS)
}

// lockHeld takes the OS lock on path under mu, which the caller holds, and
// gives both back in the release, or at once on an error.
func lockHeld(path string, mu *sync.Mutex, flag int, lock func(*os.File) error) (release func(), err error) {
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		mu.Unlock()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err := lock(f); err != nil {
		_ = f.Close()
		mu.Unlock()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			unlockOS(f)
			_ = f.Close()
			mu.Unlock()
		})
	}, nil
}

var (
	processLocksMu sync.Mutex
	processLocks   = map[string]*sync.Mutex{}
)

func processLock(path string) *sync.Mutex {
	key := filepath.Clean(path)
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	processLocksMu.Lock()
	defer processLocksMu.Unlock()
	mu := processLocks[key]
	if mu == nil {
		mu = &sync.Mutex{}
		processLocks[key] = mu
	}
	return mu
}
