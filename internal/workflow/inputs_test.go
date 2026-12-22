package workflow

import (
	"context"
	"strings"
	"testing"
)

// inputsOf runs w and returns the query every stage was given, by skill, in
// the order the stage ran.
func inputsOf(t *testing.T, w *Workflow, outputs map[string][]string, opts RunOptions) map[string][]string {
	t.Helper()
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &recordingInvoker{fakeInvoker: fakeInvoker{outputs: outputs, calls: map[string]int{}}, queries: map[string][]string{}}
	if _, err := Run(context.Background(), w, inv, func(string) []string { return nil }, opts); err != nil {
		t.Fatal(err)
	}
	return inv.queries
}

type recordingInvoker struct {
	fakeInvoker
	queries map[string][]string
}

func (r *recordingInvoker) InvokeStage(ctx context.Context, call StageCall) (*StageOutcome, error) {
	r.mu.Lock()
	r.queries[call.Skill] = append(r.queries[call.Skill], call.Query)
	r.mu.Unlock()
	return r.fakeInvoker.InvokeStage(ctx, call)
}

// A stage may refer to one that runs after it: on the first round there is
// nothing to say yet, and the token used to reach the model as it was written.
// An input that has nothing else to say is left out with it.
func TestInputs_AStageThatHasNotRunIsEmpty(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "coder", Skill: "sk", Inputs: []string{
			"Task: $ARGUMENTS",
			"<critique>\n{critic.output}\n</critique>",
			"Round $RETRY: put right what the critic found.",
			"Critic said: {critic.output}; task: $ARGUMENTS",
			"No reference in this one.",
		}},
		{ID: "critic", Skill: "sr", DependsOn: []string{"coder"}, LoopUntilMarker: "## OK",
			OnMarker: map[string]string{"## NO": "redo:coder"}},
	}}
	got := inputsOf(t, w, map[string][]string{"sk": {"code"}, "sr": {"wrong\n## NO", "## OK"}}, RunOptions{Arguments: "fix it"})["sk"]
	want := []string{
		"Task: fix it\n\nCritic said: ; task: fix it\n\nNo reference in this one.",
		"Task: fix it\n\n<critique>\nwrong\n## NO\n</critique>\n\nRound 2: put right what the critic found.\n\nCritic said: wrong\n## NO; task: fix it\n\nNo reference in this one.",
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the coder was given\n%q\nwant\n%q", got, want)
	}
}

// What a stage said is passed on as it said it: an output, or a task, that
// looks like a reference is text. Each token used to be replaced in what the
// one before had put there.
func TestInputs_SubstitutedTextIsNotSubstitutedAgain(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa", Inputs: []string{"$ARGUMENTS"}},
		{ID: "b", Skill: "sb", DependsOn: []string{"a"}, Inputs: []string{"$ARGUMENTS"}},
		{ID: "c", Skill: "sc", DependsOn: []string{"b"}, Inputs: []string{"{a.output} | {b.output} | $ARGUMENTS"}},
	}}
	const task = "explain {a.output} and {b.output}"
	outA, outB := "use {b.output} or $ARGUMENTS", "see {a.output}"
	got := inputsOf(t, w, map[string][]string{"sa": {outA}, "sb": {outB}, "sc": {""}}, RunOptions{Arguments: task})["sc"]
	if want := outA + " | " + outB + " | " + task; len(got) != 1 || got[0] != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A name no stage has is not a reference: braces are common in what people
// write.
func TestInputs_UnknownNamesStayText(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a.b", Skill: "sa", Inputs: []string{"{nobody.output} {x} {a.b.input} $OTHER"}},
		{ID: "z", Skill: "sz", DependsOn: []string{"a.b"}, Inputs: []string{"got {a.b.output}"}},
	}}
	got := inputsOf(t, w, map[string][]string{"sa": {"A"}, "sz": {""}}, RunOptions{Arguments: "x"})
	if got["sa"][0] != "{nobody.output} {x} {a.b.input} $OTHER" {
		t.Errorf("sa was given %q", got["sa"][0])
	}
	if got["sz"][0] != "got A" {
		t.Errorf("sz was given %q", got["sz"][0])
	}
}

// {stage.output:N} is the start of a long output, cut between characters.
func TestInputs_ALengthCutsTheOutput(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa"},
		{ID: "b", Skill: "sb", DependsOn: []string{"a"}, Inputs: []string{"{a.output:5}", "{a.output:4000}"}},
	}}
	got := inputsOf(t, w, map[string][]string{"sa": {"абвгд"}, "sb": {""}}, RunOptions{Arguments: "x"})["sb"][0]
	if want := "аб\n...(truncated)\n\nабвгд"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The evidence a run was given reaches the stages that ask for it, and leaves
// no trace when there is none.
func TestInputs_RuntimeEvidence(t *testing.T) {
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "a", Skill: "sa", Inputs: []string{"$RUNTIME_EVIDENCE\n\nStart with it.", "Task: $ARGUMENTS"}},
	}}
	got := inputsOf(t, w, map[string][]string{"sa": {""}}, RunOptions{Arguments: "x", RuntimeEvidence: "<spans/>"})["sa"][0]
	if got != "<spans/>\n\nStart with it.\n\nTask: x" {
		t.Errorf("with evidence: %q", got)
	}
	if got := inputsOf(t, w, map[string][]string{"sa": {""}}, RunOptions{Arguments: "x"})["sa"][0]; strings.Contains(got, "Start") || got != "Task: x" {
		t.Errorf("without evidence: %q", got)
	}
}
