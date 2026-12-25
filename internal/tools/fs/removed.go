package fs

import (
	"context"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
)

// Deletions that wait.
//
// A delete used to have two answers in a run that stages: at once on disk, or
// not at all. The first broke the promise of a run that writes once, at its
// end — a workflow that failed after its coder's stage left the files gone —
// and the second dropped the change without the run saying so. And a task that
// deleted a file its owner had staged took it out of the owner's overlay there
// and then, whether or not the task succeeded.
//
// An overlay therefore records what its agent deleted, as it records what the
// agent wrote. The agent no longer sees the file; a task's deletion reaches
// its owner when the task commits; and one of a file on disk is carried out by
// ApplyStaged. Only a run that applies at its end may delete a file on disk so:
// one that applies as it goes deletes at once, and a preview says it did not.

// removal is one deleted file: how it is spelled, and, when it is on disk, the
// size and time it had — one that changed since is not the file that was
// deleted.
type removal struct {
	path    string
	onDisk  bool
	size    int64
	modTime time.Time
}

// moveMaxBytes bounds what a rename in a run that applies at its end holds in
// memory. A variable so a test can lower it.
var moveMaxBytes int64 = 32 << 20

// SetAppliesAtEnd marks a run that writes everything it staged once, when it
// is over, with ApplyStaged: its deletes and renames wait until then too.
func (o *Overlay) SetAppliesAtEnd(v bool) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.appliesAtEnd = v
}

// AppliesAtEnd reports whether deletes and renames wait for ApplyStaged.
func (o *Overlay) AppliesAtEnd() bool {
	if o == nil {
		return false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.appliesAtEnd
}

// gone reports a file that was deleted in this overlay's view, though its
// owner or the disk still has it.
func (o *Overlay) gone(relSlash string) bool {
	for ; o != nil; o = o.parent {
		o.mu.RLock()
		key := o.key(relSlash)
		_, staged := o.staged[key]
		_, removed := o.removed[key]
		o.mu.RUnlock()
		if staged || removed {
			return removed && !staged
		}
	}
	return false
}

// readDisk is the file on disk, for a caller that found nothing staged: a file
// deleted in this view is not there.
func (o *Overlay) readDisk(relSlash string) ([]byte, error) {
	if o.gone(relSlash) {
		return nil, &os.PathError{Op: "open", Path: relSlash, Err: os.ErrNotExist}
	}
	return os.ReadFile(filepath.Join(o.root, filepath.FromSlash(relSlash)))
}

// RemovedPaths are the files deleted in this overlay's view that an owner or
// the disk still has, sorted.
func (o *Overlay) RemovedPaths() []string {
	view := o.removedInView()
	out := make([]string, 0, len(view))
	for _, r := range view {
		out = append(out, r.path)
	}
	sort.Strings(out)
	return out
}

func (o *Overlay) removedInView() map[string]removal {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	out := o.parent.removedInView()
	if out == nil {
		out = make(map[string]removal, len(o.removed))
	}
	for key := range o.staged {
		delete(out, key)
	}
	for key, r := range o.removed {
		out[key] = r
	}
	return out
}

// hideRemoved leaves out of a listing of the disk what was deleted in this
// view.
func (o *Overlay) hideRemoved(files []FSFileMeta) []FSFileMeta {
	removed := o.removedInView()
	if len(removed) == 0 {
		return files
	}
	kept := files[:0:0]
	for _, f := range files {
		if _, gone := removed[o.key(f.Path)]; !gone {
			kept = append(kept, f)
		}
	}
	return kept
}

// remove deletes a file in this overlay's view. hashRoom is as in lookRoom.
func (o *Overlay) remove(relSlash string, hashRoom *int64) {
	relSlash = o.Spelling(relSlash)
	r := removal{path: relSlash}
	if info, err := os.Lstat(filepath.Join(o.root, filepath.FromSlash(relSlash))); err == nil {
		r.onDisk, r.size, r.modTime = true, info.Size(), info.ModTime()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	key := o.key(relSlash)
	_, owned := o.base[key]
	if o.parent != nil && !owned {
		o.base[key] = o.parent.currentHash(relSlash)
	}
	o.removeLocked(key, r, hashRoom)
}

// removeLocked takes the file out of this overlay, and records the deletion
// when something below still has the file. The caller has set the layer's base.
func (o *Overlay) removeLocked(key string, r removal, hashRoom *int64) {
	o.noteLocked(key, r.path, noFile, nil, hashRoom)
	delete(o.staged, key)
	delete(o.origins, key)
	below := r.onDisk
	if !below && o.parent != nil {
		_, _, below = o.parent.stagedContent(r.path)
	}
	if !below || o.parent.gone(r.path) {
		// The agent's own file, come and gone: a later one of the name is a
		// new change.
		delete(o.removed, key)
		delete(o.base, key)
		return
	}
	if o.removed == nil {
		o.removed = make(map[string]removal)
	}
	o.removed[key] = r
}

// stagedUnder are the files staged in this view at relSlash or below it.
func (o *Overlay) stagedUnder(relSlash string) []string {
	if o == nil {
		return nil
	}
	dir := o.key(relSlash)
	var out []string
	for key, sf := range o.effectiveStaged() {
		if underPath(key, dir) {
			out = append(out, sf.path)
		}
	}
	sort.Strings(out)
	return out
}

// tree is what the agent sees at a path: its files, staged and on disk, and
// the directories on disk, each before what is in it. links are the files that
// are not regular ones.
type tree struct {
	files []string
	dirs  []string
	links []string
	bytes int64
}

func (c *Client) treeAt(abs, relSlash string) (tree, error) {
	var t tree
	seen := map[string]bool{}
	add := func(rel string) {
		if key := c.Overlay.key(rel); !seen[key] {
			seen[key] = true
			t.files = append(t.files, rel)
		}
	}
	err := filepath.WalkDir(abs, func(p string, d iofs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(c.Root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			t.dirs = append(t.dirs, rel)
			return nil
		}
		if c.Overlay.gone(rel) {
			return nil
		}
		if !d.Type().IsRegular() {
			t.links = append(t.links, rel)
		} else if info, err := d.Info(); err == nil {
			t.bytes += info.Size()
		}
		add(rel)
		return nil
	})
	if err != nil && !errors.Is(err, iofs.ErrNotExist) {
		return t, err
	}
	for _, rel := range c.Overlay.stagedUnder(relSlash) {
		add(rel)
	}
	return t, nil
}

func (t tree) isFile(relSlash string) bool {
	return len(t.dirs) == 0 && len(t.files) == 1 && strings.EqualFold(t.files[0], relSlash)
}

// deleteStaged deletes what the agent sees at relSlash in the overlay alone.
func (c *Client) deleteStaged(ctx context.Context, abs, relSlash string, recursive bool) error {
	t, err := c.treeAt(abs, relSlash)
	if err != nil {
		return protocol.NewError(protocol.ExecFailed, fmt.Sprintf("delete failed: %s", err), map[string]any{"path": relSlash})
	}
	if !recursive && !t.isFile(relSlash) && len(t.files)+len(t.dirs) > 1 {
		return protocol.NewError(protocol.ExecFailed, "delete failed: "+relSlash+" is a directory that is not empty — pass recursive to delete what is in it",
			map[string]any{"path": relSlash, "recursive": recursive})
	}
	c.gateRemoval(t.files)
	hashRoom := turnHashMaxBytes
	for _, rel := range t.files {
		c.Overlay.remove(rel, &hashRoom)
		if c.Hooks.OnDidClose != nil {
			c.Hooks.OnDidClose(ctx, rel)
		}
	}
	c.Overlay.removeDirs(t.dirs)
	return nil
}

func (o *Overlay) removeDirs(dirs []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.removedDirs = append(o.removedDirs, dirs...)
}

// moveStaged renames in the overlay alone: every file is staged under its new
// name and deleted under the old one, once CheckResult let all of them through.
func (c *Client) moveStaged(ctx context.Context, absSrc, relSrc, relDst string) error {
	t, err := c.treeAt(absSrc, relSrc)
	if err != nil {
		return protocol.NewError(protocol.ExecFailed, fmt.Sprintf("rename failed: %s", err), map[string]any{"path": relSrc})
	}
	if len(t.links) > 0 || t.bytes > moveMaxBytes {
		why := "it holds a link (" + strings.Join(t.links, ", ") + ")"
		if len(t.links) == 0 {
			why = fmt.Sprintf("it is over %d MiB", moveMaxBytes>>20)
		}
		return protocol.NewError(protocol.ExecFailed, "rename failed: "+relSrc+" cannot be moved in a run that writes at its end: "+why,
			map[string]any{"path": relSrc})
	}
	type move struct{ from, to, content string }
	moves := make([]move, 0, len(t.files))
	for _, rel := range t.files {
		content, ok := c.Overlay.currentContent(c, rel)
		if !ok {
			return protocol.NewError(protocol.ExecFailed, "rename failed: "+rel+" cannot be read", map[string]any{"path": rel})
		}
		to := movedTo(rel, relSrc, relDst)
		if err := c.Overlay.checkResult(ctx, c, to, content); err != nil {
			return err
		}
		moves = append(moves, move{rel, to, content})
	}
	if err := c.gateMove(c.Overlay, t.files, relSrc, relDst); err != nil {
		return err
	}
	hashRoom := turnHashMaxBytes
	for _, m := range moves {
		c.Overlay.stageMoved(m.from, m.to, m.content)
		c.Overlay.remove(m.from, &hashRoom)
		if c.Hooks.OnDidClose != nil {
			c.Hooks.OnDidClose(ctx, m.from)
		}
		if c.Hooks.OnStageSync != nil {
			c.Hooks.OnStageSync(m.to, m.content)
		}
	}
	c.Overlay.removeDirs(t.dirs)
	c.moveDone(false)
	return nil
}

// movedTo is where a file at or under relSrc is once that is relDst.
func movedTo(rel, relSrc, relDst string) string {
	depth := strings.Count(relSrc, "/") + 1
	return path.Join(append([]string{relDst}, strings.Split(rel, "/")[depth:]...)...)
}

// stageMoved stages content, what from holds, as the file to. A file the agent
// did not write is no draft of its own under another name either.
func (o *Overlay) stageMoved(from, to, content string) {
	_, _, staged := o.stagedContent(from)
	foreign := !staged || o.foreignStaged(from)
	mode := 0
	if info, err := os.Stat(filepath.Join(o.root, filepath.FromSlash(from))); err == nil {
		mode = int(info.Mode().Perm())
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stageFileLocked(to, content, fsutil.ComputeSHA256([]byte(content)), foreign, nil)
	moved := o.staged[o.key(to)]
	moved.mode = mode
	if sf, ok := o.staged[o.key(from)]; ok {
		moved.owes = sf.owes
	}
}

// ApplyStaged writes what the agent behind ctx staged, once, and then deletes
// what it deleted; with dryRun it only says what writing would change. removed
// are the files deleted, resp is nil when nothing was staged. A file changed on
// disk since the run deleted it stops the whole of it before anything is
// written.
func (c *Client) ApplyStaged(ctx context.Context, dryRun, backup bool) (resp *FSApplyOpsResponse, removed []string, err error) {
	c = c.at(ctx)
	if c == nil {
		return nil, nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}
	gone, dirs := c.Overlay.ownRemovals()
	if !dryRun {
		checkPlace := c.checkPlaces(true)
		for _, r := range gone {
			if err := checkPlace(r.path); err != nil {
				return nil, nil, err
			}
			info, err := os.Lstat(filepath.Join(c.Root, filepath.FromSlash(r.path)))
			if err == nil && (info.Size() != r.size || !info.ModTime().Equal(r.modTime)) {
				return nil, nil, protocol.NewError(protocol.StaleContent, r.path+" changed on disk since this run deleted it; nothing was written",
					map[string]any{"path": r.path})
			}
		}
	}
	if staged := c.Overlay.StagedOps(); len(staged) > 0 {
		if resp, err = c.ApplyStagedOps(ctx, FSApplyOpsRequest{Ops: staged, DryRun: dryRun, Backup: backup}); err != nil {
			return nil, nil, err
		}
	}
	if dryRun {
		for _, r := range gone {
			removed = append(removed, r.path)
		}
		return resp, removed, nil
	}
	for _, r := range gone {
		abs, _, err := resolveForWrite(c.Root, r.path)
		if err == nil {
			err = os.Remove(abs)
		}
		if err != nil && !errors.Is(err, iofs.ErrNotExist) {
			return resp, removed, protocol.NewError(protocol.ExecFailed, fmt.Sprintf("delete failed: %s", err), map[string]any{"path": r.path})
		}
		removed = append(removed, r.path)
	}
	// What is in a directory goes first; one that got a new file stays.
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, d := range dirs {
		if abs, _, err := resolveForWrite(c.Root, d); err == nil {
			_ = os.Remove(abs)
		}
	}
	c.Overlay.clearRemovals()
	return resp, removed, nil
}

// ownRemovals are the files on disk this overlay deletes, by path, and the
// directories.
func (o *Overlay) ownRemovals() (files []removal, dirs []string) {
	if o == nil {
		return nil, nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	for _, r := range o.removed {
		if r.onDisk {
			files = append(files, r)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, append([]string(nil), o.removedDirs...)
}

func (o *Overlay) clearRemovals() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.removed, o.removedDirs = nil, nil
}
