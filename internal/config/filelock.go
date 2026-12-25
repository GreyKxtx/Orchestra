package config

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Cross-process write lock for .orchestra.yml. Two core processes can serve
// the same project at once (TUI in a terminal + the VS Code extension); both
// mutate the shared config through load→modify→Save. Without a lock the
// slower writer silently reverts the faster one's changes. The lock
// serialises writers across processes; in-process serialisation is handled
// by the callers' mutexes.
//
// Best effort by design: the lock lives next to the config as
// .orchestra.yml.lock, is held only for the duration of one Save, and one
// held longer than lockHoldLimit is reclaimed (crashed writer).

const (
	// noLockTimeout is how long to keep trying where a lock file can be
	// neither created nor seen: a read-only directory.
	noLockTimeout     = 2 * time.Second
	lockRetryInterval = 25 * time.Millisecond
)

// lockHoldLimit is how long one writer may hold the lock. A write takes
// milliseconds, seconds on a busy machine; past this the writer is dead. A
// variable for the tests.
var lockHoldLimit = 5 * time.Second

var lockSerial atomic.Int64

// acquireFileLock claims path.lock via O_CREATE|O_EXCL. Returns an unlock
// func. A lock one writer has held past the limit is taken from it, so a
// leaked one can never brick config saves; a queue that moves is waited for,
// however long: writers on a busy machine used to take the lock from each
// other in turn and lose each other's edits. Where a lock file cannot be
// created at all it gives up and returns without one.
func acquireFileLock(path string) func() {
	lockPath := path + ".lock"
	token := fmt.Sprintf("%d.%d", os.Getpid(), lockSerial.Add(1))
	var holder time.Time // when the lock in the way was taken
	since := time.Now()  // when it was first seen, or was last gone
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = f.WriteString(token)
			_ = f.Close()
			return func() {
				// Not the lock of a writer that took this one for dead.
				if held, err := os.ReadFile(lockPath); err != nil || string(held) == token {
					_ = os.Remove(lockPath)
				}
			}
		}
		if info, serr := os.Stat(lockPath); serr == nil {
			if !info.ModTime().Equal(holder) {
				holder, since = info.ModTime(), time.Now()
			}
			if time.Since(holder) > lockHoldLimit || time.Since(since) > lockHoldLimit {
				// The removal can fail while something else — an antivirus
				// scan on Windows — still holds the file: wait, do not spin.
				if os.Remove(lockPath) == nil {
					continue
				}
			}
			if time.Since(since) > 2*lockHoldLimit {
				return func() {} // it cannot be removed either
			}
		} else {
			if !holder.IsZero() {
				holder, since = time.Time{}, time.Now()
			}
			if time.Since(since) > noLockTimeout {
				return func() {}
			}
		}
		time.Sleep(lockRetryInterval)
	}
}

// UpdateFile rewrites the config file at path under its lock: fn gets the
// bytes on disk and returns the bytes to write, which land atomically. A
// command that edits one key of .orchestra.yml (orchestra model, SetInFile)
// goes through it, so it neither races a Save from another process nor leaves a
// torn file behind (ARCH-11: it used to os.WriteFile the result straight
// over the config).
func UpdateFile(path string, fn func(current []byte) ([]byte, error)) error {
	unlock := acquireFileLock(path)
	defer unlock()
	current, err := readFileRetry(path)
	if err != nil {
		return err
	}
	next, err := fn(current)
	if err != nil {
		return err
	}
	if bytes.Equal(next, current) {
		return nil
	}
	if err := fsutil.AtomicWriteFile(path, next, 0o600); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}
	return nil
}

// SetInFile sets values in the config file at path by their dotted names, as a
// save does: every other byte stays, and a file that does not parse is refused.
func SetInFile(path string, values map[string]any) error {
	return UpdateFile(path, func([]byte) ([]byte, error) {
		current, err := readSavable(path)
		if err != nil {
			return nil, err
		}
		var changes []yamlChange
		for _, name := range sortedKeys(values) {
			var steps []yamlStep
			for _, key := range strings.Split(name, ".") {
				steps = append(steps, yamlStep{key: key})
			}
			changes = append(changes, yamlChange{path: steps, value: values[name]})
		}
		return putChanges(path, current, changes)
	})
}

// readFileRetry reads path, retrying a read that fails right after another
// writer's atomic rename: on Windows the new file can be held for a moment
// by an antivirus scan (a sharing violation), the way fsutil retries the
// rename itself. A file that is missing is not retried.
func readFileRetry(path string) ([]byte, error) {
	var data []byte
	var err error
	for attempt := 0; attempt < readAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * readBackoff)
		}
		data, err = os.ReadFile(path)
		if err == nil || os.IsNotExist(err) {
			return data, err
		}
	}
	return data, err
}

const (
	readAttempts = 5
	readBackoff  = 20 * time.Millisecond
)
