package ckg

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// bareWatcher has no tree and no notifier: a test says what changed, and the
// time is the bubble's.
func bareWatcher() *Watcher {
	return &Watcher{pending: map[string]uint64{}, followed: map[string]bool{}, lost: map[string]error{}}
}

type heard struct {
	FilesChanged
	at time.Duration
}

// listenTo returns what was told so far, whenever it is asked.
func listenTo(t *testing.T, w *Watcher) func() []heard {
	start := time.Now()
	var mu sync.Mutex
	var got []heard
	t.Cleanup(w.OnChange(func(c FilesChanged) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, heard{c, time.Since(start)})
	}))
	return func() []heard {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

func TestWatcher_NoticeAfterQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		got := listenTo(t, w)
		w.mark("b.go")
		time.Sleep(300 * time.Millisecond)
		w.mark("a.go")
		w.mark("b.go")
		// The graph takes its own: the notice does not come of that, nor go.
		_, _, gen := w.Snapshot()
		w.Ack(gen)
		time.Sleep(399 * time.Millisecond)
		synctest.Wait()
		if len(got()) != 0 {
			t.Fatalf("told before it was quiet: %+v", got())
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if len(got()) != 1 || !slices.Equal(got()[0].Paths, []string{"a.go", "b.go"}) || got()[0].Whole || got()[0].More != 0 || got()[0].at != 700*time.Millisecond {
			t.Fatalf("got %+v", got())
		}
		w.mark("c.go")
		time.Sleep(time.Second)
		synctest.Wait()
		if len(got()) != 2 || !slices.Equal(got()[1].Paths, []string{"c.go"}) {
			t.Fatalf("the next one: %+v", got())
		}
	})
}

func TestWatcher_NoticeDuringALongBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		got := listenTo(t, w)
		for i := range 50 { // five seconds without a pause
			w.mark(fmt.Sprintf("f%02d.go", i))
			time.Sleep(100 * time.Millisecond)
		}
		synctest.Wait()
		if len(got()) != 2 || got()[0].at != 2*time.Second {
			t.Fatalf("during the burst: %+v", got())
		}
		time.Sleep(time.Second)
		synctest.Wait()
		seen := map[string]int{}
		for i, h := range got() {
			if i > 0 && h.at-got()[i-1].at > noticeLatest+100*time.Millisecond {
				t.Errorf("silent from %s to %s", got()[i-1].at, h.at)
			}
			for _, p := range h.Paths {
				seen[p]++
			}
		}
		if len(seen) != 50 {
			t.Errorf("told of %d files of 50", len(seen))
		}
		for p, n := range seen {
			if n != 1 {
				t.Errorf("%s was told %d times", p, n)
			}
		}
	})
}

func TestWatcher_ANoticeIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		got := listenTo(t, w)
		for i := range 450 {
			w.mark(fmt.Sprintf("f%03d.go", i%225))
		}
		time.Sleep(time.Second)
		for i := range maxNoticeHeld + 5 {
			w.mark(fmt.Sprintf("g%05d.go", i))
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(got()) != 2 {
			t.Fatalf("%d notices", len(got()))
		}
		if c := got()[0]; len(c.Paths) != 200 || c.More != 25 || c.Whole {
			t.Errorf("%d paths, %d more, whole %v", len(c.Paths), c.More, c.Whole)
		}
		if c := got()[1]; len(c.Paths) != 200 || c.More != maxNoticeHeld-200 || !c.Whole {
			t.Errorf("%d paths, %d more, whole %v", len(c.Paths), c.More, c.Whole)
		}
	})
}

func TestWatcher_OverflowSaysWhole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for what, err := range map[string]error{"an overflow": errOverflowForTest(), "the end of the notifications": errNotifierEnded} {
			w := bareWatcher()
			got := listenTo(t, w)
			w.noteError(err)
			time.Sleep(time.Second)
			synctest.Wait()
			if len(got()) != 1 || !got()[0].Whole || len(got()[0].Paths) != 0 {
				t.Errorf("%s: %+v", what, got())
			}
		}
	})
}

// What the graph is reminded of did not change.
func TestWatcher_ARetryIsNoChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		w.root = "root"
		got := listenTo(t, w)
		w.Retry([]string{"a.go", ""})
		w.lose(filepath.Join("root", "locked"), os.ErrPermission)
		paths, full, _ := w.Snapshot()
		if !full || !slices.Equal(paths, []string{"a.go", "locked"}) {
			t.Errorf("the graph is to look at %v, full %v", paths, full)
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if len(got()) != 0 {
			t.Errorf("told of %+v", got())
		}
	})
}

// followedTree is a real tree followed by a real watcher, with its notices.
func followedTree(t *testing.T, ignores []string, files map[string]string) (string, *Watcher, <-chan FilesChanged) {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	w, err := Watch(root, ignores)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	c := make(chan FilesChanged, 100)
	w.OnChange(func(f FilesChanged) { c <- f })
	return root, w, c
}

// pathsUntil collects what is told until last is.
func pathsUntil(t *testing.T, c <-chan FilesChanged, last string) (all []string) {
	t.Helper()
	for deadline := time.After(20 * time.Second); ; {
		select {
		case f := <-c:
			if f.Whole {
				t.Errorf("whole: %+v", f)
			}
			if all = append(all, f.Paths...); slices.Contains(all, last) {
				return all
			}
		case <-deadline:
			t.Fatalf("%s was not told of, only %v", last, all)
		}
	}
}

func TestWatcher_OwnRecordsAreNoChange(t *testing.T) {
	root, _, c := followedTree(t, []string{"fixtures"}, map[string]string{
		".gitignore": "*.log\n/gen/\n", ".orchestra/state.md": "", ".git/HEAD": "", "fixtures/a.go": "", "gen/a.go": "", "src/a.go": "",
	})
	writeTree(t, root, map[string]string{
		".orchestra/state.md": "x", ".orchestra/sessions/1.json": "{}", ".git/HEAD": "x", ".git/index": "x", "fixtures/a.go": "x", "fixtures/b/c.go": "x",
		"gen/a.go": "x", "src/run.log": "x", "node_modules/m/index.js": "x",
	})
	writeTree(t, root, map[string]string{"src/last.txt": "x"}) // no code, and a file of the project
	for _, p := range pathsUntil(t, c, "src/last.txt") {
		if p != "src/last.txt" {
			t.Errorf("told of %s", p)
		}
	}
}

func TestWatcher_ADirectoryThatCameIsNamed(t *testing.T) {
	root, _, c := followedTree(t, nil, map[string]string{"a.go": ""})
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"docs/read.md": "x"})
	if err := os.Rename(filepath.Join(outside, "docs"), filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	pathsUntil(t, c, "docs")
}

func TestWatcher_ASlowListenerDoesNotStopTheWatcher(t *testing.T) {
	root, w, c := followedTree(t, nil, map[string]string{"a.go": ""})
	entered, leave := make(chan struct{}, 1), make(chan struct{})
	defer close(leave)
	w.OnChange(func(FilesChanged) {
		entered <- struct{}{}
		<-leave
	})
	writeTree(t, root, map[string]string{"one.go": "x"})
	select {
	case <-entered:
	case <-time.After(20 * time.Second):
		t.Fatal("the slow one was not told")
	}
	writeTree(t, root, map[string]string{"two.go": "x"})
	waitNoted(t, w, "one.go", "two.go")
	pathsUntil(t, c, "two.go")
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = w.Close()
	}()
	select {
	case <-closed:
	case <-time.After(20 * time.Second):
		t.Fatal("Close waits for the listener")
	}
}

func TestWatcher_StopAndCloseEndTheGoroutine(t *testing.T) {
	for _, end := range []string{"stop", "close", "stop from the listener"} {
		t.Run(end, func(t *testing.T) {
			w, err := Watch(t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if len(w.notices.listeners) != 0 {
				t.Fatal("somebody listens already")
			}
			calls := make(chan FilesChanged, 10)
			var stop func()
			ready := make(chan struct{})
			stop = w.OnChange(func(c FilesChanged) {
				<-ready
				calls <- c
				if end == "stop from the listener" {
					stop()
				}
			})
			close(ready)
			var l *listener
			for l = range w.notices.listeners {
			}
			w.mark("a.go") // one is waiting when it ends
			switch end {
			case "stop":
				stop()
				stop()
			case "close":
				_ = w.Close()
			}
			select {
			case <-l.ended:
			case <-time.After(20 * time.Second):
				t.Fatal("its goroutine goes on")
			}
			want := 0
			if end == "stop from the listener" {
				want = 1
			}
			if len(calls) != want {
				t.Errorf("%d calls, want %d", len(calls), want)
			}
			w.mark("b.go")
			_ = w.Close()
			stop()
			w.OnChange(func(FilesChanged) {})()
			if len(w.notices.listeners) != 0 {
				t.Error("a closed watcher has a listener")
			}
		})
	}
}

func TestWatcher_AListenerThatPanicsIsCalledAgain(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		var calls []string
		stop := w.OnChange(func(c FilesChanged) {
			calls = append(calls, c.Paths...)
			if len(calls) == 1 {
				panic("no")
			}
		})
		for _, p := range []string{"a.go", "b.go"} {
			w.mark(p)
			time.Sleep(time.Second)
			synctest.Wait()
		}
		stop()
		synctest.Wait()
		if !slices.Equal(calls, []string{"a.go", "b.go"}) {
			t.Errorf("told of %v", calls)
		}
	})
}

// What an applied edit leaves beside the file is not a change of the project.
func TestWatcher_TheToolsOwnFilesAreNoChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := bareWatcher()
		got := listenTo(t, w)
		for _, p := range []string{"d/a.go.orchestra.bak", "d/a.go.tmp-1234567", "a.go.tmp-9"} {
			w.mark(p)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(got()) != 0 {
			t.Fatalf("told of %+v", got())
		}
		for _, p := range []string{"d/a.go", "d/a.go.orchestra.bak", "notes.tmp-x", "bak"} {
			w.mark(p)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(got()) != 1 || !slices.Equal(got()[0].Paths, []string{"bak", "d/a.go", "notes.tmp-x"}) {
			t.Errorf("told of %+v", got())
		}
	})
}
