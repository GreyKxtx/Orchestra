package tasks

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// The waiter's end is what ends the task it waited for. Here the task hears of
// it from the waiter alone.
func TestWait_TheTaskEndsByTheWaitersCause(t *testing.T) {
	past, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	ended := func(cause error) context.Context {
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(cause)
		return ctx
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"the turn was stopped", ended(nil), context.Canceled.Error()},
		{"a signal stopped it", ended(errors.New("interrupt signal received")), context.Canceled.Error()},
		{"task_cancel", ended(ErrCauseUserCancel), ErrCauseUserCancel.Error()},
		{"a stale contract", ended(ErrCauseStaleContract), ErrCauseStaleContract.Error()},
		{"the budget", ended(ErrCauseTurnBudget), ErrCauseTurnBudget.Error()},
		{"out of time", past, ErrCauseWaitAbandoned.Error()},
	} {
		for how, wait := range map[string]func(*TaskRunner, context.Context, string, int) (*agent.SubtaskResult, error){"Wait": (*TaskRunner).Wait, "Poll": (*TaskRunner).Poll} {
			t.Run(tc.name+"/"+how, func(t *testing.T) {
				mock := &gatedWorkerLLM{release: make(chan struct{})}
				r, _ := newAgencyRunner(t, mock, ChildAgentConfig{Agency: agencyOn()})
				id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "one", SubagentType: "general", TimeoutMS: 60_000})
				if err != nil {
					t.Fatal(err)
				}
				waitForCalls(t, mock, 1)
				res, err := wait(r, tc.ctx, id, 30_000)
				if err != nil {
					t.Fatal(err)
				}
				if res.Status != "cancelled" || res.Error != tc.want {
					t.Errorf("status %q, error %q, want %q", res.Status, res.Error, tc.want)
				}
			})
		}
	}
}

// A Lead cancelled for a reason of its own takes the scout it waits for with
// it, and for the same reason: nobody stopped the turn.
func TestCancelledLead_ItsScoutTellsTheSameCause(t *testing.T) {
	var mu sync.Mutex
	ended := map[string]string{}
	scouting := make(chan struct{})
	r, _ := newAgencyRunner(t, &leadAndScout{scouting: scouting}, ChildAgentConfig{
		Agency: agencyOn(),
		NotifyAgentEvent: func(ev wire.AgentEvent) {
			if ev.Type == wire.EventChildDone {
				mu.Lock()
				ended[ev.SubagentType] = ev.Error
				mu.Unlock()
			}
		},
	})
	lead, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "LEAD-GOAL", SubagentType: "architecture", Dept: "backend", MaxSteps: 4, TimeoutMS: 60_000})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-scouting:
	case <-time.After(20 * time.Second):
		t.Fatal("the scout did not start")
	}
	if err := r.Cancel(context.Background(), lead); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Wait(context.Background(), lead, 30_000); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if ended["explore"] != ErrCauseUserCancel.Error() || !strings.HasPrefix(ended["architecture"], ErrCauseUserCancel.Error()) {
		t.Fatalf("%q", ended)
	}
}

// What a stopped task had done by then stands under the reason, and a task
// behind it did not fail for want of it.
func TestAwaitDeps_ADependencyStoppedAtWork(t *testing.T) {
	scouting := make(chan struct{})
	r, _ := newAgencyRunner(t, &leadAndScout{scouting: scouting}, ChildAgentConfig{Agency: agencyOn()})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	lead, err := r.Spawn(ctx, agent.SubtaskSpawnRequest{Goal: "LEAD-GOAL", SubagentType: "architecture", Dept: "backend", Key: "a", MaxSteps: 4, TimeoutMS: 60_000})
	if err != nil {
		t.Fatal(err)
	}
	<-scouting
	held, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "two", SubagentType: "general", DependsOn: []string{"a"}, TimeoutMS: 60_000})
	if err != nil {
		t.Fatal(err)
	}
	e := r.graph.lookup(lead)
	stop()
	res, err := r.Wait(context.Background(), held, 30_000)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.graph.resultOf(e).Error; !strings.HasPrefix(got, "context canceled\n") {
		t.Fatalf("the test needs a dependency with something done: %q", got)
	}
	if res.Status != "cancelled" || res.Error != context.Canceled.Error() {
		t.Fatalf("%+v", res)
	}
}

// leadAndScout is a Lead that starts one scout, which works until it is ended.
type leadAndScout struct{ scouting chan struct{} }

func (m *leadAndScout) Plan(context.Context, string) (string, error) { return "", nil }

func (m *leadAndScout) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if strings.Contains(conversation(req), "LEAD-GOAL") {
		return &llm.CompleteResponse{Message: callTool("task", map[string]any{"subagent_type": "explore", "prompt": "SCOUT-GOAL"})}, nil
	}
	close(m.scouting)
	<-ctx.Done()
	return nil, ctx.Err()
}

// A task held by a dependency says so, and says of whom: the ones that are not
// through yet. It is placed in the tree as one that runs.
func TestChildQueued_ADependencyIsNamed(t *testing.T) {
	var mu sync.Mutex
	var queued []wire.AgentEvent
	mock := &gatedWorkerLLM{release: make(chan struct{})}
	r, _ := newAgencyRunner(t, mock, ChildAgentConfig{
		Agency: agencyOn(),
		NotifyAgentEvent: func(ev wire.AgentEvent) {
			if ev.Type == wire.EventChildQueued {
				mu.Lock()
				queued = append(queued, ev)
				mu.Unlock()
			}
		},
	})
	spawn := func(req agent.SubtaskSpawnRequest) string {
		t.Helper()
		req.SubagentType, req.MaxSteps, req.TimeoutMS = "general", 2, 30_000
		id, err := r.spawnFrom(context.Background(), from("lead-1"), req, spawnExtra{})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := spawn(agent.SubtaskSpawnRequest{Goal: "one", Key: "a"})
	waitForCalls(t, mock, 1)
	b := spawn(agent.SubtaskSpawnRequest{Goal: "two", DependsOn: []string{"a"}, ParentToolCallID: "call_2"})
	waitStatus(t, r, b, "waiting_deps")
	close(mock.release)
	for _, id := range []string{a, b} {
		if res, err := r.Wait(context.Background(), id, 30_000); err != nil || res.Status != "done" {
			t.Fatalf("%+v, %v", res, err)
		}
	}
	// Its dependency is through: nothing holds this one.
	c := spawn(agent.SubtaskSpawnRequest{Goal: "three", DependsOn: []string{"a"}})
	if res, err := r.Wait(context.Background(), c, 30_000); err != nil || res.Status != "done" {
		t.Fatalf("%+v, %v", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queued) != 1 {
		t.Fatalf("child_queued: %+v", queued)
	}
	ev := queued[0]
	if ev.TaskID != b || len(ev.WaitingFor) != 1 || ev.WaitingFor[0] != a || !strings.Contains(ev.Reason, "depends_on") {
		t.Errorf("%+v", ev)
	}
	if ev.ParentToolCallID != "call_2" || ev.ParentTaskID != "lead-1" || ev.Depth != 1 || ev.SubagentType != "general" || ev.Content != "two" {
		t.Errorf("not placed: %+v", ev)
	}
}
