package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// askedContext calls asked, with the number of the question, each time somebody
// asks whether it ended.
type askedContext struct {
	context.Context
	times atomic.Int64
	asked func(n int64) error
}

func (c *askedContext) Err() error { return c.asked(c.times.Add(1)) }

// stopsAt is a context that ends when it is asked for the nth time.
func stopsAt(ctx context.Context, n int64) context.Context {
	return &askedContext{Context: ctx, asked: func(i int64) error {
		if i >= n {
			return context.Canceled
		}
		return nil
	}}
}

// waitsAt is a context that holds up whoever asks it for the nth time.
func waitsAt(ctx context.Context, n int64) (_ context.Context, reached <-chan struct{}, goOn func()) {
	there, on := make(chan struct{}), make(chan struct{})
	return &askedContext{Context: ctx, asked: func(i int64) error {
		if i == n {
			close(there)
			<-on
		}
		return nil
	}}, there, func() { close(on) }
}

// stoppable is a preview of a small project whose copies go to temp.
func stoppable(t *testing.T, files map[string]string) (r *Runner, layer func() context.Context, temp string) {
	t.Helper()
	root, temp := t.TempDir(), t.TempDir()
	writeUnder(t, root, files)
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, temp)
	}
	r, err := NewRunner(root, RunnerOptions{DryRun: true, BlockExecInDryRun: true, ShadowExec: true, ExcludeDirs: []string{"node_modules", "dist"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, func() context.Context {
		return WithLayer(context.Background(), r.ForkLayer(context.Background()))
	}, temp
}

func copiesIn(t *testing.T, temp string) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(temp, shadowDirPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

// A stopped call stops the copy it waits for, wherever it is by then, and the
// next one finds a whole copy.
func TestAStoppedCallStopsItsCopy(t *testing.T) {
	files := map[string]string{
		"a.txt": "a", "src/b.txt": "b", "dist/out.txt": "out",
		"node_modules/dep/i.js": "dep", "node_modules/gitdep/.git/HEAD": "ref", "node_modules/gitdep/j.js": "j", "node_modules/gitdep/lib/k.js": "k",
	}
	r, layer, temp := stoppable(t, files)
	n := int64(1)
	for ; ; n++ {
		ctx := layer()
		if _, err := r.FSWrite(ctx, FSWriteRequest{Path: "src/b.txt", Content: "staged", FileHash: r.overlayAt(ctx).CurrentHash("src/b.txt")}); err != nil {
			t.Fatal(err)
		}
		_, _, err := r.VerificationRoot(stopsAt(ctx, n))
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("stopped at %d: %v", n, err)
		}
		done := err == nil
		root, _, err := r.VerificationRoot(ctx)
		if err != nil {
			t.Fatalf("after a stop at %d: %v", n, err)
		}
		for rel, want := range files {
			got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			switch {
			case strings.Contains(rel, ".git/"):
				if err == nil {
					t.Errorf("after a stop at %d: %s is in the copy", n, rel)
				}
				continue
			case rel == "src/b.txt":
				want = "staged"
			}
			if err != nil || string(got) != want {
				t.Errorf("after a stop at %d: %s holds %q, %v", n, rel, got, err)
			}
		}
		if out, err := r.ExecRun(ctx, helperCommand(t, "cat-file", "a.txt")); err != nil || strings.Contains(out.Stderr, "cannot see") {
			t.Errorf("after a stop at %d: %+v, %v", n, out, err)
		}
		r.DropLayer(context.Background(), r.overlayAt(ctx))
		if done {
			break
		}
	}
	if n < 20 {
		t.Errorf("the call was asked %d times whether to go on", n-1)
	}
	if left := copiesIn(t, temp); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

// One agent's copy, however far it is, holds up no other agent's command.
func TestACopyBeingMadeHoldsUpNoOtherAgent(t *testing.T) {
	r, layer, _ := stoppable(t, map[string]string{"a.txt": "a", "src/b.txt": "b", "dist/out.txt": "out"})
	n := int64(1)
	for ; ; n++ {
		first, second := layer(), layer()
		slow, reached, goOn := waitsAt(first, n)
		made := make(chan error, 1)
		go func() { _, _, err := r.VerificationRoot(slow); made <- err }()
		select {
		case err := <-made:
			if err != nil {
				t.Fatal(err)
			}
			if n < 10 {
				t.Fatalf("the copy asked %d times whether to go on", n-1)
			}
			return
		case <-reached:
		}
		ran := make(chan error, 1)
		go func() { _, err := r.ExecRun(second, helperCommand(t, "cat-file", "a.txt")); ran <- err }()
		var err error
		select {
		case err = <-ran:
		case <-time.After(30 * time.Second):
			err = errors.New("still waits")
		}
		goOn()
		if firstErr := <-made; err != nil || firstErr != nil {
			t.Fatalf("while the other's copy was at %d: %v, %v", n, err, firstErr)
		}
		r.DropLayer(context.Background(), r.overlayAt(first))
		r.DropLayer(context.Background(), r.overlayAt(second))
	}
}

// Two calls of one agent get one copy, and the one that waits for the other to
// make it can be stopped meanwhile.
func TestOneAgentsCallsShareTheCopy(t *testing.T) {
	r, layer, temp := stoppable(t, map[string]string{"a.txt": "a", "src/b.txt": "b"})
	ctx := layer()
	slow, reached, goOn := waitsAt(ctx, 3)
	type result struct {
		root string
		err  error
	}
	ask := func(ctx context.Context) <-chan result {
		out := make(chan result, 1)
		go func() { root, _, err := r.VerificationRoot(ctx); out <- result{root, err} }()
		return out
	}
	first := ask(slow)
	select {
	case <-reached:
	case <-first:
		t.Fatal("the copy was made without a look at the call")
	}
	second := ask(ctx)
	third, stop := context.WithCancel(ctx)
	stopped := ask(third)
	stop()
	if got := <-stopped; !errors.Is(got.err, context.Canceled) {
		t.Errorf("the stopped one: %v", got.err)
	}
	goOn()
	a, b := <-first, <-second
	if a.err != nil || b.err != nil || a.root != b.root || len(copiesIn(t, temp)) != 1 {
		t.Errorf("%+v, %+v, %q", a, b, copiesIn(t, temp))
	}
}

// What still comes when the agent is done gets no copy: nobody would remove it.
func TestNoCopyForAnAgentThatEnded(t *testing.T) {
	r, layer, temp := stoppable(t, map[string]string{"a.txt": "a"})
	ctx := layer()
	turn := r.NewTurn(TurnOptions{DryRun: true})
	r.DropLayer(context.Background(), r.overlayAt(ctx))
	turn.Close()
	for name, late := range map[string]context.Context{"a task": ctx, "a turn": WithTurn(context.Background(), turn)} {
		if _, err := r.ExecRun(late, helperCommand(t, "cat-file", "a.txt")); err == nil {
			t.Errorf("%s: the command ran", name)
		}
	}
	if left := copiesIn(t, temp); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

// A runner that ends while a copy is brought up to date removes it whole,
// wherever that is by then.
func TestACopyBroughtUpToDateAtTheEndIsRemoved(t *testing.T) {
	for n := int64(1); ; n++ {
		r, layer, temp := stoppable(t, map[string]string{"a.txt": "a", "src/b.txt": "b"})
		ctx := layer()
		if _, _, err := r.VerificationRoot(ctx); err != nil {
			t.Fatal(err)
		}
		writeUnder(t, r.workspaceRoot, map[string]string{"new/c.txt": "c", "z.txt": "z"})
		slow, reached, goOn := waitsAt(ctx, n)
		made, ended := make(chan struct{}), make(chan struct{})
		go func() { _, _, _ = r.VerificationRoot(slow); close(made) }()
		select {
		case <-reached:
		case <-made:
			if n < 5 {
				t.Fatalf("asked %d times whether to go on", n-1)
			}
			return
		}
		go func() { _ = r.Close(); close(ended) }()
		time.Sleep(50 * time.Millisecond) // most often it is at it by now; right either way
		goOn()
		<-made
		<-ended
		if left := copiesIn(t, temp); len(left) > 0 {
			t.Fatalf("closed at %d: left behind: %q", n, left)
		}
	}
}

// An agent or a runner that ends while its copy is being made leaves none.
func TestACopyOfOneThatEndedIsRemoved(t *testing.T) {
	for name, end := range map[string]func(r *Runner, ctx context.Context){
		"the agent":  func(r *Runner, ctx context.Context) { r.DropLayer(context.Background(), r.overlayAt(ctx)) },
		"the runner": func(r *Runner, _ context.Context) { _ = r.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			r, layer, temp := stoppable(t, map[string]string{"a.txt": "a", "src/b.txt": "b"})
			ctx := layer()
			slow, reached, goOn := waitsAt(ctx, 5)
			made, ended := make(chan struct{}), make(chan struct{})
			go func() { _, _, _ = r.VerificationRoot(slow); close(made) }()
			select {
			case <-reached:
			case <-made:
				t.Fatal("the copy was made without a look at the call")
			}
			go func() { end(r, ctx); close(ended) }()
			time.Sleep(50 * time.Millisecond) // most often it is at it by now; right either way
			goOn()
			<-made
			<-ended
			if left := copiesIn(t, temp); len(left) > 0 {
				t.Errorf("left behind: %q", left)
			}
		})
	}
}

// Once the runner closes, a copy that is still there is not brought up to date
// again: the end would wait for each one who asks.
func TestAClosingRunnerRefreshesNoCopy(t *testing.T) {
	r, layer, _ := stoppable(t, map[string]string{"a.txt": "a"})
	ctx := layer()
	if _, _, err := r.VerificationRoot(ctx); err != nil {
		t.Fatal(err)
	}
	r.shadowMu.Lock()
	r.shadowsClosed = true
	r.shadowMu.Unlock()
	if _, _, err := r.VerificationRoot(ctx); err == nil {
		t.Error("a copy was brought up to date")
	}
}
