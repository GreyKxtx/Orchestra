package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeWF(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadAndTopoSort(t *testing.T) {
	dir := t.TempDir()
	p := writeWF(t, dir, "w.yaml", `name: w
stages:
  - id: c
    skill: x
    depends_on: [a, b]
  - id: a
    skill: x
  - id: b
    skill: x
    depends_on: [a]
`)
	w, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	order, err := TopoSort(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 || order[0] != "a" || order[1] != "b" || order[2] != "c" {
		t.Fatalf("topo order wrong: %v", order)
	}
}

func TestValidate_CycleRejected(t *testing.T) {
	dir := t.TempDir()
	p := writeWF(t, dir, "w.yaml", `name: w
stages:
  - id: a
    skill: x
    depends_on: [b]
  - id: b
    skill: x
    depends_on: [a]
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

func TestValidate_UnknownDependency(t *testing.T) {
	dir := t.TempDir()
	p := writeWF(t, dir, "w.yaml", `name: w
stages:
  - id: a
    skill: x
    depends_on: [missing]
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "unknown stage") {
		t.Fatalf("expected unknown stage err, got %v", err)
	}
}

func TestValidate_DuplicateID(t *testing.T) {
	dir := t.TempDir()
	p := writeWF(t, dir, "w.yaml", `name: w
stages:
  - id: a
    skill: x
  - id: a
    skill: y
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate err, got %v", err)
	}
}

func TestValidate_BadOnMarkerRedo(t *testing.T) {
	dir := t.TempDir()
	p := writeWF(t, dir, "w.yaml", `name: w
stages:
  - id: a
    skill: x
    on_marker:
      "## X": "redo:nowhere"
`)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "unknown stage") {
		t.Fatalf("expected unknown redo target err, got %v", err)
	}
}

// fakeInvoker scripts per-skill outputs and counts invocations.
// Safe under concurrent access from the Parallel runner.
type fakeInvoker struct {
	mu      sync.Mutex
	outputs map[string][]string
	calls   map[string]int
}

func (f *fakeInvoker) InvokeStage(_ context.Context, call StageCall) (*StageOutcome, error) {
	skill := call.Skill
	f.mu.Lock()
	f.calls[skill]++
	seq := f.outputs[skill]
	idx := f.calls[skill] - 1
	f.mu.Unlock()
	if idx >= len(seq) {
		return &StageOutcome{Output: seq[len(seq)-1]}, nil
	}
	return &StageOutcome{Output: strings.ReplaceAll(seq[idx], "{Q}", call.Query)}, nil
}

func TestRun_LinearChain_ForwardsOutputs(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa", Inputs: []string{"$ARGUMENTS"}},
		{ID: "b", Skill: "sb", DependsOn: []string{"a"}, Inputs: []string{"task=$ARGUMENTS prev={a.output}"}},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}

	inv := &fakeInvoker{
		outputs: map[string][]string{
			"sa": {"<findings>{Q}</findings>"},
			"sb": {"saw: {Q}"},
		},
		calls: map[string]int{},
	}
	res, err := Run(context.Background(), w, inv, func(string) []string { return nil }, RunOptions{Arguments: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs["a"] != "<findings>hello</findings>" {
		t.Fatalf("a output wrong: %q", res.Outputs["a"])
	}
	bWant := "saw: task=hello prev=<findings>hello</findings>"
	if res.Outputs["b"] != bWant {
		t.Fatalf("b interpolation wrong:\n got: %q\nwant: %q", res.Outputs["b"], bWant)
	}
}

func TestRun_LoopUntilMarker_AdvancesOnSuccess(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "v", Skill: "sv", LoopUntilMarker: "## OK", MaxAttempts: 3},
	}}
	inv := &fakeInvoker{
		outputs: map[string][]string{"sv": {"## OK"}},
		calls:   map[string]int{},
	}
	res, err := Run(context.Background(), w, inv, func(string) []string { return []string{"## OK"} }, RunOptions{Arguments: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.calls["sv"] != 1 {
		t.Fatalf("expected 1 invocation, got %d", inv.calls["sv"])
	}
	if got := res.StagesExecuted[0].Action; got != "advance" {
		t.Fatalf("action = %q want advance", got)
	}
}

func TestRun_LoopUntilMarker_RedoRoutesBack(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "plan", Skill: "sp", Inputs: []string{"$ARGUMENTS"}},
		{ID: "check", Skill: "sc",
			DependsOn:       []string{"plan"},
			Inputs:          []string{"plan: {plan.output}"},
			LoopUntilMarker: "## VERIFICATION PASSED",
			OnMarker:        map[string]string{"## ISSUES FOUND": "redo:plan"},
			MaxAttempts:     3,
		},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &fakeInvoker{
		outputs: map[string][]string{
			"sp": {"plan v1", "plan v2"},
			"sc": {"## ISSUES FOUND", "## VERIFICATION PASSED"},
		},
		calls: map[string]int{},
	}
	res, err := Run(context.Background(), w, inv, func(s string) []string {
		switch s {
		case "sc":
			return []string{"## VERIFICATION PASSED", "## ISSUES FOUND"}
		}
		return nil
	}, RunOptions{Arguments: "task"})
	if err != nil {
		t.Fatalf("run err: %v", err)
	}
	if inv.calls["sp"] != 2 {
		t.Fatalf("plan should have been re-run once (total 2), got %d", inv.calls["sp"])
	}
	if inv.calls["sc"] != 2 {
		t.Fatalf("checker should have run twice, got %d", inv.calls["sc"])
	}
	if res.FinalStage != "check" || res.Outputs["check"] != "## VERIFICATION PASSED" {
		t.Fatalf("unexpected final state: %+v", res)
	}
}

func TestRun_LoopExhausted_Fails(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "v", Skill: "sv", LoopUntilMarker: "## OK", MaxAttempts: 2},
	}}
	inv := &fakeInvoker{
		outputs: map[string][]string{"sv": {"## NOT YET", "## STILL NO"}},
		calls:   map[string]int{},
	}
	_, err := Run(context.Background(), w, inv, func(string) []string { return []string{"## OK"} }, RunOptions{Arguments: "x"})
	if err == nil {
		t.Fatal("expected failure when max_attempts exhausted")
	}
}

func TestRun_Parallel_JoinsOutputs(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "r", Skill: "sr", Parallel: 3, Inputs: []string{"$ARGUMENTS"}},
	}}
	inv := &fakeInvoker{
		outputs: map[string][]string{"sr": {"out-{Q}"}},
		calls:   map[string]int{},
	}
	res, err := Run(context.Background(), w, inv, func(string) []string { return nil }, RunOptions{Arguments: "X"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.calls["sr"] != 3 {
		t.Fatalf("expected 3 parallel calls, got %d", inv.calls["sr"])
	}
	if !strings.Contains(res.Outputs["r"], "---") {
		t.Fatalf("parallel output should have separator: %q", res.Outputs["r"])
	}
}

func TestRun_CohortParallel_IndependentStagesRunConcurrently(t *testing.T) {
	// DAG: a → b, a → c (b and c are siblings, both depend on a). After a
	// completes, b and c form a single cohort and must execute concurrently.
	// We verify concurrency by having both block on a shared channel until
	// the second goroutine arrives.
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa"},
		{ID: "b", Skill: "sb", DependsOn: []string{"a"}},
		{ID: "c", Skill: "sc", DependsOn: []string{"a"}},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}

	startedB := make(chan struct{}, 1)
	startedC := make(chan struct{}, 1)
	inv := &cohortProbeInvoker{
		startedB: startedB,
		startedC: startedC,
	}
	res, err := Run(context.Background(), w, inv, func(string) []string { return nil },
		RunOptions{Arguments: "x"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Outputs["b"] != "B" || res.Outputs["c"] != "C" {
		t.Fatalf("outputs: %+v", res.Outputs)
	}
	if !inv.bAndCConcurrent {
		t.Fatal("b and c did not overlap — cohort parallelism broken")
	}
}

type cohortProbeInvoker struct {
	mu              sync.Mutex
	bStarted        bool
	cStarted        bool
	bAndCConcurrent bool
	startedB        chan struct{}
	startedC        chan struct{}
}

func (c *cohortProbeInvoker) InvokeStage(_ context.Context, call StageCall) (*StageOutcome, error) {
	switch call.Skill {
	case "sa":
		return &StageOutcome{Output: "A"}, nil
	case "sb":
		c.mu.Lock()
		c.bStarted = true
		bothStarted := c.cStarted
		c.mu.Unlock()
		c.startedB <- struct{}{}
		select {
		case <-c.startedC:
			c.mu.Lock()
			c.bAndCConcurrent = true
			c.mu.Unlock()
		case <-time.After(2 * time.Second):
			// timeout — concurrency failed
		}
		_ = bothStarted
		return &StageOutcome{Output: "B"}, nil
	case "sc":
		c.mu.Lock()
		c.cStarted = true
		c.mu.Unlock()
		c.startedC <- struct{}{}
		select {
		case <-c.startedB:
			c.mu.Lock()
			c.bAndCConcurrent = true
			c.mu.Unlock()
		case <-time.After(2 * time.Second):
		}
		return &StageOutcome{Output: "C"}, nil
	}
	return nil, nil
}

func TestRun_RedoResetsDescendants(t *testing.T) {
	// a → b → c. b emits redo:a on attempt 1, advance on attempt 2.
	// Expectation: a runs twice (initial + after redo), c runs once (only
	// after b finally advances). b runs twice (initial + after a's redo).
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa"},
		{ID: "b", Skill: "sb", DependsOn: []string{"a"},
			LoopUntilMarker: "## OK",
			OnMarker:        map[string]string{"## REDO": "redo:a"},
			MaxAttempts:     3,
		},
		{ID: "c", Skill: "sc", DependsOn: []string{"b"}},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &fakeInvoker{
		outputs: map[string][]string{
			"sa": {"a-v1", "a-v2"},
			"sb": {"## REDO", "## OK"},
			"sc": {"c-out"},
		},
		calls: map[string]int{},
	}
	_, err := Run(context.Background(), w, inv,
		func(s string) []string {
			if s == "sb" {
				return []string{"## OK", "## REDO"}
			}
			return nil
		},
		RunOptions{Arguments: "x"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inv.calls["sa"] != 2 {
		t.Errorf("sa should have re-run after redo: got %d, want 2", inv.calls["sa"])
	}
	if inv.calls["sb"] != 2 {
		t.Errorf("sb should have run twice (initial + after a's redo): got %d, want 2", inv.calls["sb"])
	}
	if inv.calls["sc"] != 1 {
		t.Errorf("sc should have run exactly once after b advanced: got %d, want 1", inv.calls["sc"])
	}
}

func TestDiscover_ProjectAndUser(t *testing.T) {
	// Isolate user-global discovery — developer machines often have a
	// populated ~/.orchestra/workflows/ that bleeds into this test.
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	root := t.TempDir()
	writeWF(t, filepath.Join(root, ".orchestra", "workflows"), "p.yaml",
		"name: p\nstages:\n  - id: a\n    skill: x\n")
	ws, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws[0].Name != "p" {
		t.Fatalf("got %d workflows, names=%v", len(ws), wfNames(ws))
	}
}

func wfNames(ws []*Workflow) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.Name
	}
	return out
}

// apply: at_end is the only value there is; anything else is a typo that
// would otherwise write to disk when its author thought it did not.
func TestLoad_ChecksApply(t *testing.T) {
	dir := t.TempDir()
	const stages = "\nstages:\n  - id: a\n    skill: x\n"
	w, err := Load(writeWF(t, dir, "ok.yaml", "name: w\napply: at_end"+stages))
	if err != nil || w.Apply != ApplyAtEnd {
		t.Fatalf("workflow = %+v, %v", w, err)
	}
	if _, err := Load(writeWF(t, dir, "bad.yaml", "name: w\napply: at-end"+stages)); err == nil || !strings.Contains(err.Error(), "at_end") {
		t.Fatalf("err = %v, want the value it takes", err)
	}
}
