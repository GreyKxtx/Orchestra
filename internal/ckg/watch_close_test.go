package ckg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Close while the watcher is about to follow a new directory. On Windows the
// notifier takes both on one goroutine and answers only what it took before
// it stopped: an Add it did not get to was never answered, and Close waits
// for the worker that made it.
func TestWatcher_CloseWhileDirectoriesAppear(t *testing.T) {
	for i := 0; i < 100; i++ {
		root := t.TempDir()
		w, err := Watch(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		made := make(chan struct{})
		go func() {
			defer close(made)
			for j := 0; j < 8; j++ {
				_ = os.Mkdir(filepath.Join(root, fmt.Sprintf("d%d", j)), 0o755)
			}
		}()
		time.Sleep(time.Duration(i%20) * 100 * time.Microsecond)
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			_ = w.Close()
		}()
		select {
		case <-closed:
		case <-time.After(30 * time.Second): // a busy disk alone has taken over five
			t.Fatalf("round %d: Close hangs", i)
		}
		<-made
	}
}

// One directory that cannot be followed used to end the walk that follows the
// others. Now it alone is looked at by every pass, until it can be followed.
func TestWatcher_ADirectoryItCannotFollow(t *testing.T) {
	for name, refusal := range map[string]error{
		"refused":              errors.New("access is denied"),
		"no more watches left": syscall.ENOSPC,
	} {
		t.Run(name, func(t *testing.T) {
			root, store, orch := indexTree(t, map[string]string{"a.py": "def f(): pass\n"})
			refuse := make(chan bool, 1)
			refuse <- true
			w, err := watchWith(root, nil, func(fsw *fsnotify.Watcher, path string) error {
				no := <-refuse
				refuse <- no
				if no && filepath.Base(path) == "locked" {
					return refusal
				}
				return fsw.Add(path)
			})
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			store.SetChangeFeed(w)
			update(t, orch)

			pass := func(what string, want ...string) {
				t.Helper()
				update(t, orch)
				if st := store.LastRefresh(); st.Walked {
					t.Errorf("%s: the pass walked the tree", what)
				}
				for _, sym := range want {
					if !hasSymbol(t, store, sym) {
						t.Errorf("%s: %s is not in the graph", what, sym)
					}
				}
			}
			// A directory that comes with everything in it, as a move brings it.
			staged := t.TempDir()
			writeTree(t, staged, map[string]string{"new/early/a.py": "def early(): pass\n", "new/locked/b.py": "def held(): pass\n", "new/open/c.py": "def open_(): pass\n"})
			if err := os.Rename(filepath.Join(staged, "new"), filepath.Join(root, "new")); err != nil {
				t.Fatal(err)
			}
			// Another process may hold "new" or one that is not locked at first: that is
			// lost too, and taken in by the first pass that finds it let go.
			came := func(dir, file string) bool {
				if w.whyLost(filepath.Join(root, "new")) != nil {
					return true
				}
				return slices.Contains(w.pendingPaths(), "new/"+dir+"/"+file) || w.whyLost(filepath.Join(root, "new", dir)) != nil
			}
			waitFor(t, func() bool {
				// Past the limit nothing is followed any more, nor named.
				last := refusal == syscall.ENOSPC || came("open", "c.py")
				return came("early", "a.py") && lostAny(w) && last
			})
			waitFor(t, func() bool {
				pass("the directory came")
				return hasSymbol(t, store, "early") && hasSymbol(t, store, "held") && hasSymbol(t, store, "open_")
			})

			writeTree(t, root, map[string]string{"new/locked/b.py": "def held2(): pass\n"})
			pass("a file nobody is told of changed", "held2")

			<-refuse
			refuse <- false
			pass("the directory is followed again")
			if lostAny(w) {
				t.Error("it is still not followed")
			}
			writeTree(t, root, map[string]string{"new/locked/b.py": "def held_3(): pass\n"})
			waitNoted(t, w, "new/locked/b.py")
			pass("a file in it changed", "held_3") // of another length: two writes can bear one time
		})
	}
}

// inotify tells a directory that was moved here of its own move, after its
// parent was told that it came. It was taken for one that had left, and nothing
// that changed in it afterwards reached the graph.
func TestWatcher_ADirectoryToldOfItsOwnMoveStaysFollowed(t *testing.T) {
	root, store, orch := indexTree(t, map[string]string{"a.py": "def f(): pass\n"})
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	store.SetChangeFeed(w)
	update(t, orch)
	writeTree(t, root, map[string]string{"new/in/a.py": "def one(): pass\n"})
	waitNoted(t, w, "new/in/a.py")
	update(t, orch)

	w.handle(fsnotify.Event{Name: filepath.Join(root, "new"), Op: fsnotify.Rename})
	update(t, orch)
	if !w.follows(filepath.Join(root, "new", "in")) {
		t.Error("what is in it is not followed")
	}
	writeTree(t, root, map[string]string{"new/in/a.py": "def second(): pass\n"})
	waitNoted(t, w, "new/in/a.py")
	update(t, orch)
	if !hasSymbol(t, store, "second") {
		t.Error("a change in it is not in the graph")
	}
}

// A root that cannot be followed is no watcher at all.
func TestWatch_FailsOnARootItCannotFollow(t *testing.T) {
	refusal := errors.New("access is denied")
	w, err := watchWith(t.TempDir(), nil, func(*fsnotify.Watcher, string) error { return refusal })
	if !errors.Is(err, refusal) {
		if err == nil {
			_ = w.Close()
		}
		t.Fatalf("err = %v", err)
	}
}

func lostAny(w *Watcher) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.lost) > 0
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it did not happen")
		}
	}
}
