package tasks

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/orchestrastate"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// slowPerson answers after a while.
type slowPerson struct{ takes time.Duration }

func (p slowPerson) RequestPermission(ctx context.Context, _ permission.Request) (permission.Response, error) {
	select {
	case <-time.After(p.takes):
		return permission.Response{Approved: false}, nil
	case <-ctx.Done():
		return permission.Response{}, ctx.Err()
	}
}

// A task's time limit is for its work: while the person thinks about its
// question it stands still, and so does that of the task that waits for it.
func TestChildTimeout_ThePersonsTimeIsNotTheTasks(t *testing.T) {
	const limitMS = 1200
	asks := func(req llm.CompleteRequest) llm.Message {
		if steps(req) == 0 {
			return callTool("bash", map[string]string{"command": "rm a.txt"})
		}
		return finish("answered")
	}
	for name, reply := range map[string]func(llm.CompleteRequest) llm.Message{
		"its own question": asks,
		"its task's question": func(req llm.CompleteRequest) llm.Message {
			if strings.Contains(conversation(req), "OUTER") {
				if steps(req) == 0 {
					return callTool("task", map[string]any{"description": "d", "prompt": "INNER", "subagent_type": "general", "timeout_ms": limitMS})
				}
				return finish("answered")
			}
			return asks(req)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := atLevel(permission.AccessAuto, slowPerson{takes: 1500 * time.Millisecond})
			cfg.Agency = agencyOn()
			cfg.Agency.MaxDepth = 3
			cfg.Agency.Flows = append(cfg.Agency.Flows, config.AgencyFlow{From: "general", To: "general"})
			r, _ := newAgencyRunner(t, &scriptLLM{reply: reply}, cfg)
			id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "OUTER", SubagentType: "general", MaxSteps: 4, TimeoutMS: limitMS})
			if err != nil {
				t.Fatal(err)
			}
			res, err := r.Wait(context.Background(), id, limitMS)
			if err != nil || res.Status != "done" || !strings.Contains(res.Result, "answered") {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
}

// The turn's end stops a task whose person is still thinking.
func TestChildTimeout_CancelReachesATaskThatAsks(t *testing.T) {
	w := waiting{asked: make(chan struct{}, 1), left: make(chan struct{}, 1)}
	r, _ := newAgencyRunner(t, &scriptLLM{reply: func(llm.CompleteRequest) llm.Message {
		return callTool("bash", map[string]string{"command": "rm a.txt"})
	}}, atLevel(permission.AccessAuto, w))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id, err := r.Spawn(ctx, agent.SubtaskSpawnRequest{Goal: "tidy", SubagentType: "general", MaxSteps: 4, TimeoutMS: 60_000})
	if err != nil {
		t.Fatal(err)
	}
	<-w.asked
	cancel()
	select {
	case <-w.left:
	case <-time.After(20 * time.Second):
		t.Fatal("the question stayed open")
	}
	if res, err := r.Wait(context.Background(), id, 20_000); err != nil || res.Status == "done" {
		t.Fatalf("%+v %v", res, err)
	}
}

// A wait whose rest is cancelled leaves the person's time out; an ordinary one
// comes back in time and says the task goes on.
func TestWaitMany_AWaitThatEndsTheTasksWaitsForThePerson(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx  context.Context
		want string
	}{
		"task_wait":         {context.Background(), "still_running"},
		"before the finish": {permission.WithPatience(context.Background()), "done"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := make(chan struct{}, 1)
			r, _ := newAgencyRunner(t, &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
				if steps(req) == 0 {
					return callTool("bash", map[string]string{"command": "rm a.txt"})
				}
				return finish("answered")
			}}, atLevel(permission.AccessAuto, announced{slowPerson{takes: 1500 * time.Millisecond}, asked}))
			id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "tidy", SubagentType: "general", MaxSteps: 4, TimeoutMS: 60_000})
			if err != nil {
				t.Fatal(err)
			}
			<-asked
			res, err := r.WaitMany(tc.ctx, []string{id}, 1000)
			if err != nil || res.Results[0].Status != tc.want {
				t.Fatalf("%+v %v", res.Results[0], err)
			}
		})
	}
}

// announced says when the person is asked.
type announced struct {
	slowPerson
	asked chan struct{}
}

func (a announced) RequestPermission(ctx context.Context, req permission.Request) (permission.Response, error) {
	a.asked <- struct{}{}
	return a.slowPerson.RequestPermission(ctx, req)
}

func (p slowPerson) Ask(ctx context.Context, _ []tools.QuestionItem) ([]string, error) {
	_, err := p.RequestPermission(ctx, permission.Request{})
	return []string{"keep waiting"}, err
}

// What the runtime asks on a task's behalf stops its clock as well.
func TestClock_TheRuntimesOwnQuestions(t *testing.T) {
	const takes = 100 * time.Millisecond
	who := slowPerson{takes: takes}
	for name, ask := range map[string]func(t *testing.T, ctx context.Context){
		"a check": func(t *testing.T, ctx context.Context) {
			r, _ := newAgencyRunner(t, &scriptLLM{}, atLevel(permission.AccessAsk, who))
			r.toolRunner.SetDryRun(false)
			r.runAcceptanceChecksAt(ctx, []AcceptanceCheck{{Cmd: "rm x"}})
		},
		"open questions": func(t *testing.T, ctx context.Context) {
			root := t.TempDir()
			writeBarrierState(t, root, 0)
			r := barrierRunner(t, root, ChildAgentConfig{QuestionAsker: who})
			r.relayOpenQuestions(ctx, `{"status":"blocked","open_questions":[{"id":"q1","dept":"backend","text":"retention?"}]}`)
		},
		"a blocked pipeline": func(t *testing.T, ctx context.Context) {
			root := t.TempDir()
			r := barrierRunner(t, root, ChildAgentConfig{QuestionAsker: who, PhaseTimeouts: orchestrastate.PhaseTimeouts{BlockedEscalateS: 300}})
			writeTimedState(t, root, "execution", time.Time{}, time.Now().Add(-10*time.Minute))
			r.trackBlockedEscalation(ctx, `{"status":"blocked","blocked_reason":"dependency_unmet"}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, clock := permission.WithClock(context.Background())
			ask(t, ctx)
			// The system's timer can be a little short.
			if clock.Asked() < takes/2 {
				t.Errorf("stood still for %v, the person took %v", clock.Asked(), takes)
			}
		})
	}
}

// eachSlower takes longer for every next question.
type eachSlower struct {
	n     *atomic.Int32
	asked chan struct{}
}

func (p eachSlower) RequestPermission(ctx context.Context, req permission.Request) (permission.Response, error) {
	takes := 1500*time.Millisecond + time.Duration(p.n.Add(1)-1)*800*time.Millisecond
	return announced{slowPerson{takes: takes}, p.asked}.RequestPermission(ctx, req)
}

// The time each task's question took is left out for that task, also when the
// wait comes to it after its deadline.
func TestWaitMany_ThePersonsTimeForEveryTask(t *testing.T) {
	asked := make(chan struct{}, 2)
	r, _ := newAgencyRunner(t, &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
		if steps(req) == 0 {
			return callTool("bash", map[string]string{"command": "rm a.txt"})
		}
		time.Sleep(100 * time.Millisecond) // the work left after the answer
		return finish("answered")
	}}, atLevel(permission.AccessAuto, eachSlower{&atomic.Int32{}, asked}))
	var ids []string
	for _, goal := range []string{"first", "second"} {
		id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: goal, SubagentType: "general", MaxSteps: 4, TimeoutMS: 60_000})
		if err != nil {
			t.Fatal(err)
		}
		<-asked
		ids = append(ids, id)
	}
	res, err := r.WaitMany(permission.WithPatience(context.Background()), ids, 1000)
	if err != nil || res.Results[0].Status != "done" || res.Results[1].Status != "done" {
		t.Fatalf("%+v %+v %v", res.Results[0], res.Results[1], err)
	}
}
