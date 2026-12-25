package ckg

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/fsnotify/fsnotify"
)

// ChangeFeed is how a scanner learns what changed since the last pass
// without walking the tree. Snapshot names the paths that changed and says
// whether a walk is owed anyway; Ack, called once the pass that took the
// snapshot has committed, drops what that snapshot covered. A change made
// after the snapshot is kept for the next pass, and a pass that fails acks
// nothing, so a change is never lost to a pass that did not land it. Retry
// names paths a pass that did land could not read: the next one has to look
// at them again, "" being the whole tree.
type ChangeFeed interface {
	Snapshot() (paths []string, full bool, gen uint64)
	Ack(gen uint64)
	Retry(paths []string)
}

// maxWatchedDirs bounds the directories one Watcher follows. A tree past it
// is left to the walk: the kernel's own limit on watches is near, and the
// walk on a tree that size is what the scanner does anyway.
const maxWatchedDirs = 32768

// errTooManyDirs is why Watch gives up on a very large tree.
var errTooManyDirs = fmt.Errorf("more than %d directories", maxWatchedDirs)

// Watcher follows the workspace through the OS's file notifications and
// feeds the scanner the paths that changed, so a refresh on a tree nothing
// touched costs no walk, and one after an edit stats that file alone. Every
// explore and every agent run refreshes the graph; without the watcher each
// one walked the tree (45 ms on Orchestra's own, more on a large one).
//
// It owes the scanner a walk when it cannot know what changed: at the start
// (what moved before it was watching), after the kernel dropped
// notifications (overflow), and once closed. The walk it owes is the one the
// scanner already knows how to do, so the graph is right either way; the
// watcher only makes it cheap. A directory that could not be followed is
// named in every Snapshot until it can: the scanner looks under it, and the
// rest of the tree stays followed.
type Watcher struct {
	fs      notifier
	root    string
	ignores *ignoreRules // the scanner's own, so both see the same tree

	mu sync.Mutex
	// pending maps a changed path (slash-separated, relative to root) to the
	// generation it was noted in; Ack(gen) drops the ones noted at or before
	// gen. A path may be a directory: the scanner then looks under it.
	pending map[string]uint64
	gen     uint64
	// full says a walk is owed; fullGen is the generation it became owed in,
	// so an Ack of an earlier snapshot does not clear it.
	full    bool
	fullGen uint64
	// ended says the notifications stopped by themselves (the root was moved
	// away, its drive was unplugged): from then on every pass walks.
	ended bool
	// followed are the directories the notifier has, lost the ones it could
	// not take and why, by their absolute path.
	followed map[string]bool
	lost     map[string]error

	// notices tells those who asked of what changed (watch_notice.go).
	notices notices

	// addMu keeps Close away from an Add in flight, and closing every Add
	// from a closed notifier. On Windows both are requests to one goroutine,
	// and an Add it had not got to when it stopped is never answered.
	addMu   sync.Mutex
	closing bool

	// queue holds notifications the pump took from the notifier and the
	// worker has not handled yet. The notifier must never wait on us: it
	// answers Add from the same goroutine that hands events over, so an event
	// nobody takes stops every Add after it — a busy tree (a fresh clone, its
	// new .orchestra.yml and ckg.db) hung the open forever. The pump only
	// queues; the worker handles, and may Add.
	qmu    sync.Mutex
	queue  []fsnotify.Event
	wake   chan struct{}
	pumped chan struct{}

	done chan struct{}
}

// notifier is the OS's file notifications. add asks for those of one
// directory, remove ends them; one that tells of the whole tree has nothing to
// do in the first and no second.
type notifier struct {
	events <-chan fsnotify.Event
	errs   <-chan error
	add    func(dir string) error
	remove func(dir string) error
	close  func() error
	fsw    *fsnotify.Watcher // nil but for perDirectory
}

// errNotifierEnded is a notifier that will tell nothing more.
var errNotifierEnded = errors.New("file notifications ended")

// perDirectory is a notifier that has to be given every directory.
func perDirectory() (notifier, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return notifier{}, err
	}
	return notifier{events: fsw.Events, errs: fsw.Errors, add: fsw.Add, remove: fsw.Remove, close: fsw.Close, fsw: fsw}, nil
}

// Watch starts following root, minus what the scanner leaves out
// (ignoreRules). It fails on a tree the OS
// cannot follow — too many directories for the watch limit, a platform with
// no notifications — and the caller then keeps the walk.
func Watch(root string, ignores []string) (*Watcher, error) {
	return watchWith(root, ignores, nil)
}

// watchWith is Watch with a test's own way to follow a directory; nil is the
// notifier's.
func watchWith(root string, ignores []string, add func(fsw *fsnotify.Watcher, path string) error) (*Watcher, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var fsn notifier
	if add == nil {
		fsn, err = newNotifier(abs)
	} else {
		fsn, err = perDirectory()
		whole := fsn.fsw
		fsn.add = func(path string) error { return add(whole, path) }
	}
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fs:       fsn,
		root:     abs,
		ignores:  newIgnoreRules(abs, ignores),
		pending:  map[string]uint64{},
		full:     true,
		followed: map[string]bool{},
		lost:     map[string]error{},
		wake:     make(chan struct{}, 1),
		pumped:   make(chan struct{}),
		done:     make(chan struct{}),
	}
	// Reading starts before the first Add: the tree may already be changing.
	go w.pump()
	go w.work()
	err = w.addTree(abs, false)
	if err == nil {
		err = w.whyLost(abs)
	}
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	return w, nil
}

// Close stops following the tree. A feed that stopped owes a walk to any
// pass that still consults it.
func (w *Watcher) Close() error {
	if w == nil {
		return nil
	}
	w.notices.close()
	w.owe()
	w.addMu.Lock()
	w.closing = true
	err := w.fs.close()
	w.addMu.Unlock()
	<-w.done
	return err
}

// Dirs is how many directories are followed.
func (w *Watcher) Dirs() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.followed)
}

// Snapshot implements ChangeFeed.
func (w *Watcher) Snapshot() ([]string, bool, uint64) {
	w.retryLost()
	w.mu.Lock()
	defer w.mu.Unlock()
	paths := make([]string, 0, len(w.pending))
	for p := range w.pending {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	gen := w.gen
	w.gen++
	return paths, w.full || w.ended, gen
}

// Ack implements ChangeFeed.
func (w *Watcher) Ack(gen uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for p, g := range w.pending {
		if g <= gen {
			delete(w.pending, p)
		}
	}
	if w.full && w.fullGen <= gen {
		w.full = false
	}
}

// Retry implements ChangeFeed.
func (w *Watcher) Retry(paths []string) {
	for _, p := range paths {
		if p == "" {
			w.oweWalk()
			continue
		}
		w.note(p)
	}
}

// owe is a change nobody can name: the next pass has to walk, and those who
// follow the tree are told that anything may have changed.
func (w *Watcher) owe() {
	w.oweWalk()
	w.notices.add("", true)
}

// mark is a change to one path.
func (w *Watcher) mark(rel string) {
	w.note(rel)
	w.notices.add(rel, false)
}

// oweWalk records that the next pass has to walk: a Snapshot taken earlier
// cannot clear it. It and note are the graph's memory of what it has to look
// at; what it was reminded of did not change just now.
func (w *Watcher) oweWalk() {
	w.mu.Lock()
	w.full = true
	w.fullGen = w.gen
	w.mu.Unlock()
}

func (w *Watcher) note(rel string) {
	w.mu.Lock()
	w.pending[rel] = w.gen
	w.mu.Unlock()
}

// addTree follows dir and every directory under it that is not ignored; one
// that cannot be followed is lost, and the walk goes on beside and below it.
// With markFiles, the indexable files it finds are noted as changed: a
// directory that appeared whole (a move, an unpack) carries files no
// notification will name. An error is the end of following anything more:
// the limit on directories, or Close.
func (w *Watcher) addTree(dir string, markFiles bool) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if !errors.Is(walkErr, fs.ErrNotExist) {
				w.lose(path, walkErr)
			}
			return nil
		}
		rel, ok := w.relOf(path)
		if ok && w.ignores.ignored(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return w.follow(path)
		}
		if ok && markFiles && Indexable(filepath.Ext(path)) {
			w.mark(rel)
		}
		return nil
	})
}

// follow gives one directory to the notifier. Its error is addTree's.
func (w *Watcher) follow(dir string) error {
	w.mu.Lock()
	tooMany := !w.followed[dir] && len(w.followed) >= maxWatchedDirs
	w.mu.Unlock()
	if tooMany {
		return errTooManyDirs
	}
	w.addMu.Lock()
	err := fsnotify.ErrClosed
	if !w.closing {
		err = w.fs.add(dir)
	}
	w.addMu.Unlock()
	switch {
	case err == nil:
		w.mu.Lock()
		w.followed[dir] = true
		delete(w.lost, dir)
		w.mu.Unlock()
		return nil
	case errors.Is(err, fsnotify.ErrClosed), errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EMFILE):
		// ENOSPC is inotify's own limit on watches.
		return fmt.Errorf("watch %s: %w", dir, err)
	}
	if _, statErr := os.Lstat(dir); !errors.Is(statErr, fs.ErrNotExist) {
		w.lose(dir, fmt.Errorf("watch %s: %w", dir, err))
	}
	return nil
}

func (w *Watcher) follows(dir string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.followed[dir]
}

// lose notes a directory whose changes no notification will name.
func (w *Watcher) lose(dir string, why error) {
	w.mu.Lock()
	w.lost[dir] = why
	w.mu.Unlock()
}

// whyLost is nil for a directory that is not lost.
func (w *Watcher) whyLost(dir string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lost[dir]
}

// retryLost tries the lost directories again, and names each for the pass
// that is about to start: what changed there since is known to nobody.
func (w *Watcher) retryLost() {
	w.mu.Lock()
	dirs := make([]string, 0, len(w.lost))
	for d := range w.lost {
		dirs = append(dirs, d)
	}
	w.lost = map[string]error{}
	w.mu.Unlock()
	for _, d := range dirs {
		if err := w.addTree(d, false); err != nil {
			w.lose(d, err)
		}
		if rel, ok := w.relOf(d); ok {
			w.note(rel)
		} else {
			w.oweWalk()
		}
	}
}

// forget drops a directory that is gone, and those under it. One that was moved
// is still there under another name, and inotify follows the directory, not the
// name: it would go on telling of the directories in it by their old paths, and
// keep them when it is given the new ones.
func (w *Watcher) forget(dir string) {
	gone := w.unfollow(dir)
	if w.fs.remove == nil || len(gone) == 0 {
		return
	}
	w.addMu.Lock()
	defer w.addMu.Unlock()
	if w.closing {
		return
	}
	for _, d := range gone {
		_ = w.fs.remove(d) // a deleted one is not followed any more: no news
	}
}

// unfollow takes dir and those under it off the lists and returns the ones that
// were followed.
func (w *Watcher) unfollow(dir string) (dirs []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.followed[dir] && w.lost[dir] == nil {
		return nil
	}
	gone := func(d string) bool { return d == dir || strings.HasPrefix(d, dir+string(filepath.Separator)) }
	for d := range w.followed {
		if gone(d) {
			dirs = append(dirs, d)
			delete(w.followed, d)
		}
	}
	maps.DeleteFunc(w.lost, func(d string, _ error) bool { return gone(d) })
	return dirs
}

func (w *Watcher) relOf(abs string) (string, bool) {
	rel, err := filepath.Rel(w.root, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// pump takes the notifier's events as fast as it gives them and queues them
// for work; it does nothing that could wait on the notifier. Errors are only
// noted, so they are handled here.
func (w *Watcher) pump() {
	defer close(w.pumped)
	events, errs := w.fs.events, w.fs.errs
	for events != nil || errs != nil {
		select {
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			w.qmu.Lock()
			w.queue = append(w.queue, ev)
			w.qmu.Unlock()
			select {
			case w.wake <- struct{}{}:
			default:
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			w.noteError(err)
		}
	}
}

// work handles what the pump queued, until the pump has stopped and the
// queue is empty.
func (w *Watcher) work() {
	defer close(w.done)
	for {
		w.qmu.Lock()
		batch := w.queue
		w.queue = nil
		w.qmu.Unlock()
		for _, ev := range batch {
			w.handle(ev)
		}
		if len(batch) > 0 {
			continue
		}
		select {
		case <-w.wake:
		case <-w.pumped:
			w.qmu.Lock()
			empty := len(w.queue) == 0
			w.qmu.Unlock()
			if empty {
				return
			}
		}
	}
}

// noteError is the Errors channel: an overflow means notifications were
// dropped, so a walk is owed, and an end that there will be no more; anything
// else is the OS's business.
func (w *Watcher) noteError(err error) {
	switch {
	case errors.Is(err, errNotifierEnded):
		w.mu.Lock()
		w.ended = true
		w.mu.Unlock()
		w.notices.add("", true)
	case errors.Is(err, fsnotify.ErrEventOverflow):
		w.owe()
	}
}

// handle notes one notification. A directory that appeared is followed and
// its files noted; anything else is noted by path — a path that turns out
// to be gone makes the scanner drop what the graph had under it, so a
// directory removed or renamed away needs no special case here.
//
// An ignore file that changed changes which files are the graph's: the rules
// are read anew, the directories they let back in are followed, and the next
// pass walks.
func (w *Watcher) handle(ev fsnotify.Event) {
	rel, ok := w.relOf(ev.Name)
	if !ok {
		return
	}
	// A notifier of the whole tree tells of ignored directories too, and an
	// install writes tens of thousands of files into one.
	if w.ignores.ignored(parentDir(rel), true) {
		return
	}
	// A directory is written to when an entry of it comes or goes, and the
	// entry has a notification of its own.
	if ev.Op == fsnotify.Write && w.follows(ev.Name) {
		return
	}
	left := ev.Has(fsnotify.Remove | fsnotify.Rename)
	if left {
		w.forget(ev.Name)
	}
	isDir := false
	if left || ev.Has(fsnotify.Create) || w.ignores.ignored(rel, true) {
		info, err := os.Lstat(ev.Name)
		isDir = err == nil && info.IsDir()
	}
	if w.ignores.ignored(rel, isDir) {
		return
	}
	if isIgnoreFile(rel) {
		w.ignores.reset()
		dir := filepath.Dir(ev.Name)
		if err := w.addTree(dir, false); err != nil {
			w.lose(dir, err)
		}
		w.mark(rel)
		w.owe()
		return
	}
	if isDir && (left || ev.Has(fsnotify.Create)) {
		if left {
			// It left and is there: another took its name, or it has just come.
			// inotify tells a directory moved here of its own move, after its
			// parent, and by then it can be followed already.
			w.mark(rel)
		}
		// addTree names the code in it; what else it brought is known by its name.
		w.notices.add(rel, false)
		if err := w.addTree(ev.Name, true); err != nil {
			w.lose(ev.Name, err)
		}
		return
	}
	if ev.Has(fsnotify.Create | fsnotify.Write | fsnotify.Remove | fsnotify.Rename | fsnotify.Chmod) {
		w.mark(rel)
	}
}

// pendingPaths is what the next Snapshot would name, without taking one.
func (w *Watcher) pendingPaths() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.pending))
	for p := range w.pending {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
