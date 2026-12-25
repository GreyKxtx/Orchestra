package tasks

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
)

// waitsToStart is a way for a task to be held before it runs: hold is the
// request that keeps held from starting.
type waitsToStart struct {
	name, where string
	parallel    int
	hold, held  agent.SubtaskSpawnRequest
}

func waysToWait() []waitsToStart {
	general := func(goal string) agent.SubtaskSpawnRequest {
		return agent.SubtaskSpawnRequest{Goal: goal, SubagentType: "general", TimeoutMS: 60_000}
	}
	order := func(id string) agent.SubtaskSpawnRequest {
		return agent.SubtaskSpawnRequest{Goal: `{"task_id":"` + id + `","intent":"edit","target_files":["a.go"]}`, SubagentType: "worker", TimeoutMS: 60_000}
	}
	first, second := general("one"), general("two")
	first.Key, second.DependsOn = "a", []string{"a"}
	return []waitsToStart{
		{"a slot", "free slot", 1, general("one"), general("two")},
		{"a conflict", "conflicting WorkOrder", 4, order("w1"), order("w2")},
		{"a dependency", "depends_on", 4, first, second},
	}
}

// startHeld starts w's two tasks under ctx, and returns once the first one runs.
func (w waitsToStart) startHeld(t *testing.T, ctx context.Context) (r *TaskRunner, held string) {
	t.Helper()
	mock := &gatedWorkerLLM{release: make(chan struct{})}
	settings := agencyOn()
	settings.MaxParallel = w.parallel
	r, _ = newAgencyRunner(t, mock, ChildAgentConfig{Agency: settings})
	if _, err := r.Spawn(ctx, w.hold); err != nil {
		t.Fatal(err)
	}
	waitForCalls(t, mock, 1)
	held, err := r.Spawn(ctx, w.held)
	if err != nil {
		t.Fatal(err)
	}
	return r, held
}

// A task that has not started ends as one that runs: by the turn's stop, by a
// cancellation that names its reason, or out of time.
func TestWaitingTask_EndsByItsCause(t *testing.T) {
	for _, w := range waysToWait() {
		t.Run(w.name, func(t *testing.T) {
			end := func(why string, timeoutMS int, do func(r *TaskRunner, id string, stop func()), status, says string) {
				t.Run(why, func(t *testing.T) {
					ctx, stop := context.WithCancel(context.Background())
					defer stop()
					w := w
					if timeoutMS > 0 {
						w.held.TimeoutMS = timeoutMS
					}
					r, id := w.startHeld(t, ctx)
					do(r, id, stop)
					res, err := r.Wait(context.Background(), id, 30_000)
					if err != nil {
						t.Fatal(err)
					}
					if res.Status != status || !strings.Contains(res.Error, says) {
						t.Errorf("status %q, error %q; want %q, %q", res.Status, res.Error, status, says)
					}
					if why == "the turn was stopped" && res.Error != context.Canceled.Error() {
						t.Errorf("a client does not know the stop by %q", res.Error)
					}
				})
			}
			end("the turn was stopped", 0, func(_ *TaskRunner, _ string, stop func()) { stop() }, "cancelled", "context canceled")
			end("task_cancel", 0, func(r *TaskRunner, id string, _ func()) { _ = r.Cancel(context.Background(), id) }, "cancelled", ErrCauseUserCancel.Error())
			end("out of time", 60, func(*TaskRunner, string, func()) {}, "timeout", w.where)
		})
	}
}

// task_wait for several tasks none of which had started: the answer names
// each as cancelled, which is what the call's own end is read from.
func TestWaitMany_StoppedWhileAllWereQueued(t *testing.T) {
	for _, w := range waysToWait() {
		t.Run(w.name, func(t *testing.T) {
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			r, held := w.startHeld(t, ctx)
			again := w.held
			again.Goal = strings.Replace(strings.Replace(again.Goal, "two", "three", 1), "w2", "w3", 1)
			other, err := r.Spawn(ctx, again)
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(50*time.Millisecond, stop)
			res, err := r.WaitMany(ctx, []string{held, other}, 30_000)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range res.Results {
				if x.Status != "cancelled" || x.Error != context.Canceled.Error() {
					t.Errorf("%+v", x)
				}
			}
		})
	}
}

// A Lead's relayed workers outlive its context, and so the turn's: the stop
// reaches them when the turn closes.
func TestCloseStopped_TellsTheStop(t *testing.T) {
	w := waysToWait()[0]
	r, held := w.startHeld(t, context.Background())
	e := r.graph.lookup(held)
	r.CloseStopped()
	if res := r.graph.resultOf(e); res == nil || res.Status != "cancelled" || res.Error != context.Canceled.Error() {
		t.Fatalf("%+v", res)
	}
}

// The stop may end a dependency before the task behind it hears of it: that one
// did not fail for want of what it waited for.
func TestAwaitDeps_ADependencyTheStopEnded(t *testing.T) {
	w := waysToWait()[2]
	mock := &gatedWorkerLLM{release: make(chan struct{})}
	r, _ := newAgencyRunner(t, mock, ChildAgentConfig{Agency: agencyOn()})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if _, err := r.Spawn(ctx, w.hold); err != nil {
		t.Fatal(err)
	}
	waitForCalls(t, mock, 1)
	held, err := r.Spawn(context.Background(), w.held) // hears of no stop at all
	if err != nil {
		t.Fatal(err)
	}
	stop()
	res, err := r.Wait(context.Background(), held, 30_000)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "cancelled" || res.Error != context.Canceled.Error() {
		t.Fatalf("%+v", res)
	}
}
