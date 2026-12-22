package workflow

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/patch/patches"
)

// outcomeInvoker answers with whole outcomes and keeps the calls.
type outcomeInvoker struct {
	mu    sync.Mutex
	calls []StageCall
	next  func(StageCall) (*StageOutcome, error)
}

func (o *outcomeInvoker) InvokeStage(_ context.Context, call StageCall) (*StageOutcome, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls = append(o.calls, call)
	return o.next(call)
}

func noMarkers(string) []string { return nil }

// max_steps is the stage's own limit, and reaches whoever runs its child.
func TestRun_AStagesMaxStepsReachItsChild(t *testing.T) {
	dir := t.TempDir()
	w, err := Load(writeWF(t, dir, "w.yaml", "name: w\nstages:\n  - id: a\n    skill: sa\n    max_steps: 7\n  - id: b\n    skill: sb\n    depends_on: [a]\n"))
	if err != nil {
		t.Fatal(err)
	}
	inv := &outcomeInvoker{next: func(StageCall) (*StageOutcome, error) { return &StageOutcome{Output: "ok"}, nil }}
	if _, err := Run(context.Background(), w, inv, noMarkers, RunOptions{Arguments: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(inv.calls) != 2 || inv.calls[0].MaxSteps != 7 || inv.calls[1].MaxSteps != 0 || inv.calls[0].StageID != "a" || inv.calls[0].Attempt != 1 {
		t.Errorf("calls = %+v", inv.calls)
	}

	if _, err := Load(writeWF(t, dir, "bad.yaml", "name: w\nstages:\n  - id: a\n    skill: sa\n    max_steps: -1\n")); err == nil || !strings.Contains(err.Error(), "max_steps") {
		t.Errorf("err = %v, want max_steps refused", err)
	}
}

// Every execution keeps what it came to; the workers of a parallel stage are
// one outcome. A worker that closed without a word says what it changed.
func TestRun_AnExecutionKeepsItsOutcome(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{{ID: "a", Skill: "sa", Parallel: 2, Inputs: []string{"$ARGUMENTS"}}}}
	inv := &outcomeInvoker{}
	inv.next = func(StageCall) (*StageOutcome, error) {
		out := &StageOutcome{Steps: 3, Patches: []patches.Patch{{Type: patches.TypeFileWriteAtomic, Path: "a.txt"}}}
		if len(inv.calls) == 1 {
			out.Output = "spoke"
		}
		return out, nil
	}
	res, err := Run(context.Background(), w, inv, noMarkers, RunOptions{Arguments: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.StagesExecuted) != 1 || res.StagesExecuted[0].Outcome == nil {
		t.Fatalf("executions = %+v", res.StagesExecuted)
	}
	out := res.StagesExecuted[0].Outcome
	if out.Steps != 6 || len(out.Patches) != 2 {
		t.Errorf("outcome = %+v", out)
	}
	if !strings.Contains(res.Outputs["a"], "spoke") || !strings.Contains(res.Outputs["a"], "finished without a text answer. It changed:\n[write_atomic] a.txt (0 bytes)") {
		t.Errorf("output = %q", res.Outputs["a"])
	}
}
