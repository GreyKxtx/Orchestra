package workflow

import (
	"context"
	"strings"
	"testing"
)

// redoForever is a plan → check pair whose checker never accepts, stopped
// from the outside when the attempts are not what stops it.
func redoForever(t *testing.T, check Stage) (*fakeInvoker, *RunResult, error) {
	t.Helper()
	check.ID, check.Skill, check.DependsOn = "check", "sc", []string{"plan"}
	check.LoopUntilMarker = "## OK"
	check.OnMarker = map[string]string{"## ISSUES": "redo:plan"}
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "plan", Skill: "sp", Inputs: []string{"$ARGUMENTS"}},
		check,
		{ID: "after", Skill: "sa", DependsOn: []string{"check"}, Inputs: []string{"plan: {plan.output} check: {check.output}"}},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &fakeInvoker{
		outputs: map[string][]string{"sp": {"plan 1", "plan 2", "plan 3", "plan 4"}, "sc": {"## ISSUES"}, "sa": {"saw {Q}"}},
		calls:   map[string]int{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	res, err := Run(ctx, w, inv, func(string) []string { return []string{"## OK", "## ISSUES"} }, RunOptions{
		Arguments: "x",
		OnStageStart: func(_ string, attempt int) {
			if attempt > 20 {
				cancel()
			}
		},
	})
	return inv, res, err
}

// A stage that sends the work back counts its attempts like one that loops on
// itself: a checker that never accepted used to redo the plan for ever,
// max_attempts or not.
func TestRun_RedoStopsAtMaxAttempts(t *testing.T) {
	inv, res, err := redoForever(t, Stage{MaxAttempts: 3})
	if err == nil || !strings.Contains(err.Error(), `stage "check"`) || !strings.Contains(err.Error(), "3 attempt(s)") {
		t.Fatalf("err = %v, want the stage and its attempts", err)
	}
	if inv.calls["sc"] != 3 || inv.calls["sp"] != 3 || inv.calls["sa"] != 0 {
		t.Errorf("calls = %v, want three plans, three checks and nothing after", inv.calls)
	}
	if res.FailureReason == "" || len(res.Exhausted) != 1 || res.Exhausted[0] != "check" {
		t.Errorf("result = %+v", res)
	}

	// The default bound holds for a redo as well.
	if inv, _, err := redoForever(t, Stage{}); err == nil || inv.calls["sc"] != 3 {
		t.Errorf("without max_attempts: err = %v, calls = %v", err, inv.calls)
	}
}

// on_exhausted: accept goes on with what the last attempt gave.
func TestRun_OnExhaustedAccept(t *testing.T) {
	inv, res, err := redoForever(t, Stage{MaxAttempts: 2, OnExhausted: "accept"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.calls["sc"] != 2 || inv.calls["sp"] != 2 || inv.calls["sa"] != 1 {
		t.Errorf("calls = %v", inv.calls)
	}
	if got := res.Outputs["after"]; got != "saw plan: plan 2 check: ## ISSUES" {
		t.Errorf("the next stage was not given the last attempt: %q", got)
	}
	if len(res.Exhausted) != 1 || res.Exhausted[0] != "check" {
		t.Errorf("Exhausted = %v: the caller cannot tell it was not accepted", res.Exhausted)
	}
	last := res.StagesExecuted[len(res.StagesExecuted)-2]
	if last.StageID != "check" || last.Action != "advance" || !last.Exhausted {
		t.Errorf("the check's last execution = %+v", last)
	}

	// A stage that loops on itself has the same way out.
	w := &Workflow{Name: "w", Stages: []Stage{{ID: "v", Skill: "sv", LoopUntilMarker: "## OK", MaxAttempts: 2, OnExhausted: "accept"}}}
	loop := &fakeInvoker{outputs: map[string][]string{"sv": {"no", "still no"}}, calls: map[string]int{}}
	res, err = Run(context.Background(), w, loop, func(string) []string { return []string{"## OK"} }, RunOptions{Arguments: "x"})
	if err != nil || loop.calls["sv"] != 2 || res.Outputs["v"] != "still no" {
		t.Errorf("err = %v, calls = %v, res = %+v", err, loop.calls, res)
	}
}

// on_marker: fail is a decision, not a retry: it ends the workflow at once,
// and on_exhausted has no say in it.
func TestRun_OnMarkerFailIsNotExhaustion(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{{ID: "v", Skill: "sv", LoopUntilMarker: "## OK",
		OnMarker: map[string]string{"## BLOCKED": "fail"}, MaxAttempts: 1, OnExhausted: "accept"}}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &fakeInvoker{outputs: map[string][]string{"sv": {"## BLOCKED"}}, calls: map[string]int{}}
	res, err := Run(context.Background(), w, inv, func(string) []string { return []string{"## OK"} }, RunOptions{Arguments: "x"})
	if err == nil || !strings.Contains(err.Error(), "## BLOCKED") || len(res.Exhausted) != 0 {
		t.Fatalf("err = %v, res = %+v", err, res)
	}
}

func TestValidate_OnExhausted(t *testing.T) {
	stage := func(loop, on string) *Workflow {
		return &Workflow{Name: "w", Stages: []Stage{{ID: "a", Skill: "x", LoopUntilMarker: loop, OnExhausted: on}}}
	}
	for _, ok := range []string{"", "fail", "accept"} {
		if err := Validate(stage("## OK", ok)); err != nil {
			t.Errorf("on_exhausted: %q: %v", ok, err)
		}
	}
	if err := Validate(stage("## OK", "ignore")); err == nil || !strings.Contains(err.Error(), "on_exhausted") {
		t.Errorf("an unknown policy: err = %v", err)
	}
	// Without a loop there are no attempts to run out of: the field is a
	// misunderstanding, not a setting.
	if err := Validate(stage("", "accept")); err == nil || !strings.Contains(err.Error(), "loop_until_marker") {
		t.Errorf("on_exhausted without a loop: err = %v", err)
	}
}
