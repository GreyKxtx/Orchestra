package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/protocol"
)

func (r *pendingRig) accept(paths ...string) (*SessionApplyPendingResult, error) {
	r.t.Helper()
	return r.c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: r.sid, Paths: paths})
}

func (r *pendingRig) discard(paths ...string) (*SessionDiscardPendingResult, error) {
	r.t.Helper()
	return r.c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: r.sid, Paths: paths})
}

func wantCode(t *testing.T, err error, code protocol.ErrorCode) *protocol.Error {
	t.Helper()
	pe, ok := protocol.AsError(err)
	if !ok || pe.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return pe
}

func threePages(t *testing.T) *pendingRig {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{},
		writeCall("index.html", "root\n"), writeCall("admin/index.html", "admin\n"), writeCall("docs/index.html", "docs\n"))
	return r
}

// The review bar decides about one file. Every file of the same name used to
// go with it: paths were compared by their last element.
func TestPending_OneFileIsSettledNotItsNamesakes(t *testing.T) {
	t.Run("accept", func(t *testing.T) {
		r := threePages(t)
		res, err := r.accept("admin/index.html")
		if err != nil {
			t.Fatal(err)
		}
		if len(res.RemainingOps) != 2 {
			t.Fatalf("remaining = %d ops, want 2", len(res.RemainingOps))
		}
		r.wantDisk("admin/index.html", "admin\n")
		r.wantNoFile("index.html")
		r.wantNoFile("docs/index.html")
		r.wantPending(map[string]string{"index.html": "root\n", "docs/index.html": "docs\n"})
	})
	t.Run("discard", func(t *testing.T) {
		r := threePages(t)
		if _, err := r.discard("index.html"); err != nil {
			t.Fatal(err)
		}
		r.wantPending(map[string]string{"admin/index.html": "admin\n", "docs/index.html": "docs\n"})
	})
	t.Run("the namesake is already settled", func(t *testing.T) {
		r := threePages(t)
		if _, err := r.accept("index.html"); err != nil {
			t.Fatal(err)
		}
		_, err := r.accept("index.html")
		wantCode(t, err, protocol.InvalidParams)
		r.wantNoFile("admin/index.html")
		r.wantPending(map[string]string{"admin/index.html": "admin\n", "docs/index.html": "docs\n"})
	})
}

func TestPending_HowAFileMayBeNamed(t *testing.T) {
	t.Run("an absolute path inside the workspace", func(t *testing.T) {
		r := threePages(t)
		if _, err := r.accept(filepath.Join(r.root, "docs", "index.html")); err != nil {
			t.Fatal(err)
		}
		r.wantDisk("docs/index.html", "docs\n")
		r.wantNoFile("index.html")
	})
	t.Run("an absolute path outside it", func(t *testing.T) {
		r := threePages(t)
		_, err := r.accept(filepath.Join(filepath.Dir(r.root), "index.html"))
		wantCode(t, err, protocol.PathTraversal)
	})
	t.Run("a bare name only one file has", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("src/App.jsx", "app\n"), writeCall("src/main.jsx", "main\n"))
		if _, err := r.accept("App.jsx"); err != nil {
			t.Fatal(err)
		}
		r.wantDisk("src/App.jsx", "app\n")
		r.wantNoFile("src/main.jsx")
	})
	t.Run("a bare name two files have", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("a/x.txt", "a\n"), writeCall("b/x.txt", "b\n"))
		_, err := r.accept("x.txt")
		wantCode(t, err, protocol.InvalidParams)
		_, err = r.discard("x.txt")
		wantCode(t, err, protocol.InvalidParams)
		r.wantPending(map[string]string{"a/x.txt": "a\n", "b/x.txt": "b\n"})
	})
	t.Run("one good path and one unknown settle nothing", func(t *testing.T) {
		r := threePages(t)
		_, err := r.accept("index.html", "nope.html")
		wantCode(t, err, protocol.InvalidParams)
		r.wantNoFile("index.html")
	})
	t.Run("letter case follows the file system", func(t *testing.T) {
		r := threePages(t)
		_, err := r.accept("Docs/Index.html")
		if runtime.GOOS == "windows" {
			if err != nil {
				t.Fatal(err)
			}
			r.wantDisk("docs/index.html", "docs\n")
			return
		}
		wantCode(t, err, protocol.InvalidParams)
	})
}

// Accepting after a restart used to check the version it had just read, so
// what the user had written in the meantime was overwritten.
func TestPending_AcceptDoesNotOverwriteWhatChangedOnDisk(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart=%v", restart), func(t *testing.T) {
			r := newPendingRig(t, map[string]string{"a.txt": "one\n", "z.txt": "z\n"})
			r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), editCall("z.txt", "z", "Z"), writeCall("n.txt", "new\n"))
			if restart {
				r.restart()
			}
			r.put("z.txt", "written by hand\n")
			r.put("n.txt", "also by hand\n")

			_, err := r.accept()
			pe := wantCode(t, err, protocol.StaleContent)
			data, _ := pe.Data.(map[string]any)
			if got := fmt.Sprint(data["paths"]); got != "[n.txt z.txt]" {
				t.Fatalf("the error names %v, want both changed files: %v", got, err)
			}
			// Not even the file that was fine: the user accepted one change.
			r.wantDisk("a.txt", "one\n")
			r.wantDisk("z.txt", "written by hand\n")
			r.wantDisk("n.txt", "also by hand\n")
			r.wantPending(map[string]string{"a.txt": "ONE\n", "z.txt": "Z\n", "n.txt": "new\n"})

			if _, err := r.accept("a.txt"); err != nil {
				t.Fatalf("the file that did not change: %v", err)
			}
			r.wantDisk("a.txt", "ONE\n")
		})
	}
}

// Accepting while the turn still works: the file is written, and the turn's
// next edit of it is a change to the version just written.
func TestPending_AcceptInTheMiddleOfATurn(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\ntwo\n"})
	accepted := false
	r.script.between = func(n int) {
		if n == 1 {
			if _, err := r.accept(); err != nil {
				t.Errorf("accept in the turn: %v", err)
			}
			accepted = true
		}
	}
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), editCall("a.txt", "two", "TWO"))
	if !accepted {
		t.Fatal("nothing was accepted in the turn, the test proves nothing")
	}
	r.wantDisk("a.txt", "ONE\ntwo\n")
	r.wantPending(map[string]string{"a.txt": "ONE\nTWO\n"})
	if _, err := r.accept(); err != nil {
		t.Fatalf("accept after the turn: %v", err)
	}
	r.wantDisk("a.txt", "ONE\nTWO\n")
}

// The user saves a file of the same name while the model works. The turn ends as
// any other; it is accepting that would overwrite the file, and that is refused.
func TestPending_AFileSavedDuringATurnDoesNotFailIt(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\n"})
	r.script.between = func(n int) {
		if n != 2 {
			return
		}
		for _, name := range []string{"a.txt", "new.txt"} {
			if err := os.WriteFile(filepath.Join(r.root, name), []byte("by hand\n"), 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), writeCall("new.txt", "new\n"))
	r.wantPending(map[string]string{"a.txt": "ONE\n", "new.txt": "new\n"})
	for _, name := range []string{"a.txt", "new.txt"} {
		_, err := r.accept(name)
		wantCode(t, err, protocol.StaleContent)
		r.wantDisk(name, "by hand\n")
	}
}

// Settling edits while a turn stages others: run with -race. The session was
// written to its file without its lock, while the turn changed it.
func TestPending_SettlingRacesWithATurn(t *testing.T) {
	r := newPendingRig(t, nil)
	var steps []scriptStep
	for i := 0; i < 20; i++ {
		steps = append(steps, writeCall(fmt.Sprintf("f%d.txt", i), "x\n"))
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, act := range []func(){
		func() { _, _ = r.accept() },
		func() { _, _ = r.discard("f3.txt") },
		func() { _, _ = r.c.SessionGet(SessionGetParams{SessionID: r.sid}) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					act()
				}
			}
		}()
	}
	r.message(SessionMessageParams{MaxSteps: 40}, steps...)
	close(stop)
	wg.Wait()
	if _, err := r.accept(); err != nil {
		t.Fatal(err)
	}
	r.wantPending(nil)
	for i := 0; i < 20; i++ {
		if _, err := os.Stat(filepath.Join(r.root, fmt.Sprintf("f%d.txt", i))); err != nil && i != 3 {
			t.Errorf("f%d.txt was neither accepted nor left pending", i)
		}
	}
}
