package tasks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// neverDone reads shared.go, replaces its constant with value, and then reads
// on until its steps run out: a child that never gets to task_result.
type neverDone struct{ value string }

func (neverDone) Plan(context.Context, string) (string, error) { return "{}", nil }

func (n neverDone) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	steps := 0
	for _, m := range req.Messages {
		if m.Role == llm.RoleAssistant {
			steps++
		}
	}
	switch steps {
	case 1:
		return &llm.CompleteResponse{Message: callTool("edit", map[string]string{
			"path": "shared.go", "search": `const V = "disk"`, "replace": `const V = ` + n.value,
		})}, nil
	default:
		return &llm.CompleteResponse{Message: callTool("read", map[string]string{"path": "shared.go"})}, nil
	}
}

// A task that ran out of steps was "done": the spawner read its half-written
// change as finished work, and tasks that depended on it started on top.
func TestTask_StoppedAtTheStepLimitIsIncomplete(t *testing.T) {
	var mu sync.Mutex
	var done []wire.AgentEvent
	r, root := newAgencyRunner(t, neverDone{value: `"half"`}, ChildAgentConfig{NotifyAgentEvent: func(ev wire.AgentEvent) {
		mu.Lock()
		defer mu.Unlock()
		if ev.Type == wire.EventChildDone {
			done = append(done, ev)
		}
	}})
	sharedFile(t, root)
	res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "change V everywhere", SubagentType: "general", MaxSteps: 3, Key: "first"})
	if res.Status != "incomplete" {
		t.Fatalf("status = %q, want incomplete: %+v", res.Status, res)
	}
	for _, want := range []string{"step limit after 3 steps", "may be unfinished"} {
		if !strings.Contains(res.Error, want) {
			t.Errorf("error = %q, want %q", res.Error, want)
		}
	}
	// The work it did is kept, and the spawner is told that it is there.
	if !strings.Contains(stagedShared(t, r), `"half"`) {
		t.Errorf("the partial work was dropped: %q", stagedShared(t, r))
	}
	if !strings.Contains(res.Result, "shared.go") || !strings.Contains(res.Result, "were kept") {
		t.Errorf("result = %q, want it to say what was kept", res.Result)
	}
	// Nothing builds on it as if it were finished.
	dep := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "use V", SubagentType: "general", DependsOn: []string{"first"}})
	if dep.Status != "error" || !strings.Contains(dep.Error, "dependency_unmet") || !strings.Contains(dep.Error, "incomplete") {
		t.Errorf("dependent = %+v, want it not started", dep)
	}
	if b := r.board(); len(b) != 2 || b[0].Status != "incomplete" {
		t.Errorf("board = %+v", b)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(done) != 2 || done[0].Status != "incomplete" || !strings.Contains(done[0].Error, "step limit") {
		t.Errorf("child_done = %+v", done)
	}
}

func workerResult(t *testing.T, res *agent.SubtaskResult) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(res.Result), &m); err != nil {
		t.Fatalf("result is not JSON: %q", res.Result)
	}
	return m
}

// A stopped worker is verified like any other: what builds is kept for the
// Lead to finish, what does not goes. Neither is a success.
func TestWorker_StoppedAtTheStepLimitIsVerified(t *testing.T) {
	goal := `{"task_id":"wo-1","intent":"change V","target_files":["shared.go"]}`
	module := func(root string) {
		sharedFile(t, root)
		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module shared\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("green", func(t *testing.T) {
		r, root := newAgencyRunner(t, neverDone{value: `"half"`}, ChildAgentConfig{})
		module(root)
		res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: goal, SubagentType: "worker", MaxSteps: 3})
		m := workerResult(t, res)
		if res.Status != "incomplete" || m["status"] != "incomplete" || m["edits"] != "kept" {
			t.Fatalf("result = %+v", res)
		}
		if !strings.Contains(stagedShared(t, r), `"half"`) {
			t.Error("work that passed its checks was dropped")
		}
		if workerOutcomeSucceeded(res.Result) {
			t.Error("an incomplete worker reads as a success")
		}
		if workers, files := r.graph.verifiedEdits(r.graph.all); workers != 1 || len(files) != 1 {
			t.Errorf("the integration check misses the kept edits: %d %v", workers, files)
		}
	})
	t.Run("red", func(t *testing.T) {
		r, root := newAgencyRunner(t, neverDone{value: `undefinedName`}, ChildAgentConfig{})
		module(root)
		res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: goal, SubagentType: "worker", MaxSteps: 3})
		m := workerResult(t, res)
		if res.Status != "incomplete" || m["edits"] != "discarded" {
			t.Fatalf("result = %+v", res)
		}
		if got := stagedShared(t, r); got != "" {
			t.Errorf("work that does not build reached the turn: %q", got)
		}
		if line := agent.CompactWorkerResultForLead(res.Result, 2000); !strings.Contains(line, "incomplete") || !strings.Contains(line, "go_build") || !strings.Contains(line, "discarded") {
			t.Errorf("the Lead's line = %q", line)
		}
	})
}

// blockedChild waits in its model call until its context ends.
type blockedChild struct {
	started chan string
}

func (blockedChild) Plan(context.Context, string) (string, error) { return "{}", nil }

func (b blockedChild) Complete(ctx context.Context, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
	b.started <- llm.TraceFrom(ctx).TaskID
	<-ctx.Done()
	return nil, ctx.Err()
}

// StopRunning ends the tasks its agent answers for and names them; a child's
// reaches its own tasks and theirs, not its siblings'.
func TestStopRunning(t *testing.T) {
	client := blockedChild{started: make(chan string, 8)}
	r, _ := newAgencyRunner(t, client, ChildAgentConfig{})
	ctx := context.Background()
	spawn := func(owner, goal string) string {
		t.Helper()
		// Relayed on behalf of owner, as a Lead's WorkOrders are.
		id, err := r.spawnFrom(ctx, rootScope(), agent.SubtaskSpawnRequest{Goal: goal, SubagentType: "explore", TimeoutMS: 60_000},
			spawnExtra{owner: &agentScope{taskID: owner}})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-client.started:
		case <-time.After(20 * time.Second):
			t.Fatal("the task did not start")
		}
		return id
	}
	lead := spawn("", "lead")
	other := spawn("", "other")
	mine := spawn(lead, "mine")

	var s agent.SubtaskStopper = &scopedRunner{r: r, s: agentScope{taskID: lead, depth: 1}}
	got := s.StopRunning(ctx)
	if len(got) != 1 || got[0].TaskID != mine || got[0].Status != "running" {
		t.Fatalf("the lead stopped %+v, want its own %s", got, mine)
	}
	s = r
	got = s.StopRunning(ctx)
	if len(got) != 2 || got[0].TaskID != lead || got[1].TaskID != other {
		t.Fatalf("the root stopped %+v, want %s and %s", got, lead, other)
	}
	for _, e := range r.board() {
		if e.Status != "cancelled" {
			t.Errorf("%s ended %s", e.TaskID, e.Status)
		}
	}
	if got := s.StopRunning(ctx); len(got) != 0 {
		t.Errorf("nothing is running, stopped %+v", got)
	}
}
