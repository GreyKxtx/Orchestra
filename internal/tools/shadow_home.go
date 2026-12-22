package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// A shadow's directory in the system's temp directory:
//
//	orchestra-shadow-*/owner  a lock its process holds for as long as it lives
//	orchestra-shadow-*/ws     the copy commands run in
//
// A core that is killed cannot remove its shadows, and each may be half a
// gigabyte. The lock is what says so: the OS drops it with the process, so an
// owner file nobody holds belongs to a dead one, whatever its pid is now.
const (
	shadowDirPrefix = "orchestra-shadow-"
	shadowOwner     = "owner"
	shadowCopy      = "ws"
)

// shadowOwnerGrace is how old an owner file must be before its lock is asked
// about: a process makes the file a moment before it takes the lock.
const shadowOwnerGrace = time.Minute

var sweepShadowsOnce sync.Once

// shadowHome is one shadow's directory, held by this process.
type shadowHome struct {
	dir     string
	release func()
}

func newShadowHome() (*shadowHome, error) {
	sweepShadowsOnce.Do(func() { removeDeadShadows(os.TempDir()) })
	dir, err := os.MkdirTemp("", shadowDirPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("shadow dir: %w", err)
	}
	release, err := fsutil.LockFile(filepath.Join(dir, shadowOwner))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("shadow dir: %w", err), os.RemoveAll(dir))
	}
	h := &shadowHome{dir: dir, release: release}
	if err := os.Mkdir(h.root(), 0o755); err != nil {
		h.remove()
		return nil, fmt.Errorf("shadow dir: %w", err)
	}
	return h, nil
}

func (h *shadowHome) root() string { return filepath.Join(h.dir, shadowCopy) }

// remove deletes the shadow. Links in it lead into the user's directories;
// os.RemoveAll removes a link, never what is behind it. The copy goes first: if
// a program still holds a file in it, the owner file stays, with nobody holding
// it, and the next process finishes the job.
func (h *shadowHome) remove() {
	err := os.RemoveAll(h.root())
	h.release()
	if err == nil {
		_ = os.RemoveAll(h.dir)
	}
}

// removeDeadShadows removes from temp the shadows whose process is gone. Only
// a directory with an owner file is one: anything else, a link by that name
// included, is not this program's to delete.
func removeDeadShadows(temp string) {
	entries, err := os.ReadDir(temp)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), shadowDirPrefix) {
			continue
		}
		dir := filepath.Join(temp, e.Name())
		owner := filepath.Join(dir, shadowOwner)
		info, err := os.Lstat(owner)
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < shadowOwnerGrace {
			continue
		}
		release, err := fsutil.TryLockFile(owner)
		if err != nil {
			continue // alive, or another user's
		}
		(&shadowHome{dir: dir, release: release}).remove()
	}
}
