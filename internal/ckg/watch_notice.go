package ckg

import (
	"log"
	"maps"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

// FilesChanged says which files of the project changed since the last one a
// listener got: up to 200 paths, sorted, and how many more there were. A path
// may be a directory that came, went or moved. Whole says that changes were
// missed, or that which files are the project's has changed: anything may be
// different, whatever Paths has.
type FilesChanged struct {
	Paths []string
	More  int
	Whole bool
}

const (
	// A notice waits for the changes to end, so that a save, a checkout or a
	// build is one, but not for longer than noticeLatest.
	noticeQuiet  = 400 * time.Millisecond
	noticeLatest = 2 * time.Second

	maxNoticePaths = 200
	// maxNoticeHeld bounds what is kept for a listener that is slow to take
	// it. Past it the tree is as good as changed whole.
	maxNoticeHeld = 10000
)

// OnChange calls fn when files of the project change, one call at a time and
// each on what changed since the one before. It is told of what the graph
// follows and of the project's other files, and of nothing in the directories
// both leave out, the tool's own records among them, nor of the copies and the
// half-written files the tool puts beside a file it edits.
//
// fn runs on a goroutine of its own: one that takes long delays nobody but
// itself, and one that panics loses that call and gets the next. stop and Close end the calls and do not wait for one that is running
// or just starting, so both may be called from fn.
func (w *Watcher) OnChange(fn func(FilesChanged)) (stop func()) {
	if w == nil || fn == nil {
		return func() {}
	}
	return w.notices.listen(fn)
}

// notices are a watcher's listeners. Without one there is no goroutine and no
// timer.
type notices struct {
	mu        sync.Mutex
	listeners map[*listener]bool
	closed    bool
}

func (n *notices) listen(fn func(FilesChanged)) (stop func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return func() {}
	}
	l := &listener{fn: fn, paths: map[string]bool{}, wake: make(chan struct{}, 1), stopped: make(chan struct{}), ended: make(chan struct{})}
	if n.listeners == nil {
		n.listeners = map[*listener]bool{}
	}
	n.listeners[l] = true
	go l.run()
	return func() {
		n.mu.Lock()
		delete(n.listeners, l)
		n.mu.Unlock()
		l.stop()
	}
}

// halfWritten is a file on its way to another's place (fsutil.AtomicWriteFile).
var halfWritten = regexp.MustCompile(`\.tmp-\d+$`)

// ownFile reports what the tool writes beside an edited file: its backup and
// its new version before it takes the name.
func ownFile(rel string) bool {
	return strings.HasSuffix(rel, ".orchestra.bak") || halfWritten.MatchString(rel)
}

// add tells every listener of a path, or, with whole, of a change that has
// none. It only notes: the watcher's own goroutines call it.
func (n *notices) add(rel string, whole bool) {
	if !whole && ownFile(rel) {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for l := range n.listeners {
		l.add(rel, whole)
	}
}

func (n *notices) close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.closed = true
	for l := range n.listeners {
		l.stop()
	}
	n.listeners = nil
}

// listener collects changes for one fn and hands them over. What it holds is
// its own: the graph's Snapshot and Ack do not empty it.
type listener struct {
	fn func(FilesChanged)

	mu          sync.Mutex
	paths       map[string]bool
	whole       bool
	first, last time.Time // of the changes held; zero when there are none
	over        bool

	wake    chan struct{}
	stopped chan struct{}
	ended   chan struct{} // the goroutine is gone
}

func (l *listener) add(rel string, whole bool) {
	l.mu.Lock()
	if !whole && !l.paths[rel] {
		if whole = len(l.paths) >= maxNoticeHeld; !whole {
			l.paths[rel] = true
		}
	}
	l.whole = l.whole || whole
	l.last = time.Now()
	if l.first.IsZero() {
		l.first = l.last
	}
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *listener) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.over {
		l.over = true
		close(l.stopped)
	}
}

func (l *listener) run() {
	defer close(l.ended)
	for {
		select {
		case <-l.stopped:
			return
		case <-l.wake:
		}
		for {
			wait, held := l.due()
			if !held {
				break
			}
			if wait <= 0 {
				if !l.deliver() {
					return
				}
				continue
			}
			t := time.NewTimer(wait)
			select {
			case <-l.stopped:
				t.Stop()
				return
			case <-t.C:
			}
		}
	}
}

// due is how long what is held has still to wait, if anything is.
func (l *listener) due() (wait time.Duration, held bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.first.IsZero() {
		return 0, false
	}
	at := l.last.Add(noticeQuiet)
	if latest := l.first.Add(noticeLatest); latest.Before(at) {
		at = latest
	}
	return time.Until(at), true
}

// deliver hands over what is held. False: the listener was stopped.
func (l *listener) deliver() bool {
	l.mu.Lock()
	if l.over {
		l.mu.Unlock()
		return false
	}
	paths := slices.Sorted(maps.Keys(l.paths))
	c := FilesChanged{Paths: paths, Whole: l.whole}
	if len(paths) > maxNoticePaths {
		c.Paths, c.More = paths[:maxNoticePaths:maxNoticePaths], len(paths)-maxNoticePaths
	}
	l.paths, l.whole, l.first, l.last = map[string]bool{}, false, time.Time{}, time.Time{}
	l.mu.Unlock()
	l.call(c)
	return true
}

// call keeps a panic of fn from ending the process, which nobody else on this
// goroutine would.
func (l *listener) call(c FilesChanged) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[ckg] a listener to changed files panicked: %v\n%s", rec, debug.Stack())
		}
	}()
	l.fn(c)
}
