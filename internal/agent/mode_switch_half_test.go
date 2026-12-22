package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// failingLLM answers as scriptLLM does, and fails once its script is over:
// the provider went away, or the user pressed Stop.
type failingLLM struct {
	scriptLLM
	err error
}

func (f *failingLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if f.calls >= len(f.steps) {
		return nil, f.err
	}
	return f.scriptLLM.Complete(ctx, req)
}

// switchedHalf runs an ask turn whose user approves the switch, and goes on
// in the new mode.
func switchedHalf(t *testing.T, client llm.Client, tr *tools.Runner, opts Options) ([]llm.Message, []llm.Message, *Result, error) {
	t.Helper()
	_, v, _ := planWorkspace(t)
	ag, err := New(client, v, tr, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	first, res, err := ag.Run(context.Background(), nil, "make Greet say good morning")
	if err != nil {
		t.Fatalf("the first half: %v", err)
	}
	if res == nil || res.SwitchToMode == "" {
		t.Fatalf("the first half did not switch: %+v", res)
	}
	hist, merged, err := ContinueInSwitchedMode(context.Background(), client, v, tr, opts, first, res, nil)
	return first, hist, merged, err
}

// An error or a Stop in the half after an approved switch used to hand back
// the first half: the chat's history lost everything done since the switch,
// and the preview its staged edits.
func TestContinueInSwitchedMode_AnErrorKeepsWhatTheSecondHalfDid(t *testing.T) {
	tr, _, _ := planWorkspace(t)
	tr.SetDryRun(true)
	boom := errors.New("the provider went away")
	client := &failingLLM{err: boom, scriptLLM: scriptLLM{steps: []*llm.CompleteResponse{
		toolCallResponse("s1", "mode_switch", `{"mode":"build","reason":"Greet must change"}`),
		toolCallResponse("s2", "todowrite", `{"todos":[{"id":"1","content":"greet","status":"in_progress"}]}`),
		toolCallResponse("s3", "edit", greetEdit),
	}}}
	opts := Options{Mode: ModeAsk, MaxSteps: 8, QuestionAsker: &approvingAsker{answer: "Yes, switch to build"}}

	first, hist, res, err := switchedHalf(t, client, tr, opts)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the provider's", err)
	}
	if len(hist) <= len(first) {
		t.Fatalf("the history ends where the first half did (%d messages): the second half is lost", len(hist))
	}
	var edited bool
	for _, m := range hist {
		edited = edited || m.ToolCallID == "s3"
	}
	if !edited {
		t.Errorf("the second half's edit is not in the history: %+v", hist)
	}
	if res == nil {
		t.Fatal("what is known of the turn's result is lost")
	}
	if len(res.Ops) == 0 {
		t.Error("the staged edit is not in the result: the session clears its pending changes")
	}
	if len(res.Todos) != 1 {
		t.Errorf("todos = %+v, want the second half's", res.Todos)
	}
	if res.SwitchToMode != "" {
		t.Errorf("SwitchToMode = %q after the switch was made", res.SwitchToMode)
	}
	if res.HistoryRewritten {
		t.Error("nothing rewrote the history, but the result says so: fork and rewind stop working")
	}
	if res.Steps < 3 {
		t.Errorf("steps = %d, want both halves'", res.Steps)
	}
}

// How the second half ended is how the turn ended.
func TestContinueInSwitchedMode_TheTurnEndsAsItsLastHalfDid(t *testing.T) {
	tr, _, _ := planWorkspace(t)
	client := &scriptLLM{steps: []*llm.CompleteResponse{
		toolCallResponse("s1", "mode_switch", `{"mode":"build","reason":"Greet must change"}`),
		toolCallResponse("s2", "ls", `{"path":"."}`),
		toolCallResponse("s3", "ls", `{"path":"."}`),
	}}
	opts := Options{Mode: ModeAsk, MaxSteps: 2, QuestionAsker: &approvingAsker{answer: "yes"}}

	_, _, res, err := switchedHalf(t, client, tr, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.StopReason != "max_steps" || !res.MaxStepsExceeded {
		t.Errorf("stop reason = %q (max steps exceeded: %v), want max_steps", res.StopReason, res.MaxStepsExceeded)
	}
}

func TestIsYesAnswer_ANoInsideTheAnswerIsANo(t *testing.T) {
	const yes = "Да, переключить в Build"
	for answer, want := range map[string]bool{
		"":                        false,
		"1":                       true,
		"1.":                      true,
		"2":                       false,
		"да":                      true,
		"Да, переключить в Build": true,
		"да, давай":               true,
		"да!":                     true,
		"Да.":                     true,
		"yes":                     true,
		"y":                       true,
		"Yes, go on":              true,
		"да нет, не надо":         false,
		"да нет":                  false,
		"да ну, лучше не трогай": false,
		"нет":                   false,
		"no":                    false,
		"yes... actually no":    false,
		"yes but don't switch":  false,
		"Yes, but don’t switch": false,
		"да, хотя отмена":       false,
		"дальше":                false,
		"yesterday":             false,
		"Нет, остаться в Ask":   false,
		"сначала расскажи про план": false,
	} {
		if got := isYesAnswer(answer, yes); got != want {
			t.Errorf("isYesAnswer(%q) = %v, want %v", answer, got, want)
		}
	}
	// The option itself is a yes whatever its words are.
	if !isYesAnswer("Yes, switch to no-op", "Yes, switch to no-op") {
		t.Error("the yes option is not a yes")
	}
}

// Each switch is approved by the user, and the turn has only so many. The one
// past the limit used to be asked, approved, and end the turn without a word.
func TestContinueInSwitchedMode_NothingIsOfferedPastTheLastSwitch(t *testing.T) {
	for _, last := range []struct{ name, tool, args string }{
		{"mode_switch", "mode_switch", `{"mode":"ask","reason":"again"}`},
		{"plan_exit", "plan_exit", `{}`},
		{"a refused edit", "edit", greetEdit},
	} {
		t.Run(last.name, func(t *testing.T) {
			tr, _, _ := planWorkspace(t)
			client := &scriptLLM{steps: []*llm.CompleteResponse{
				toolCallResponse("s1", "mode_switch", `{"mode":"build","reason":"1"}`),
				toolCallResponse("s2", "mode_switch", `{"mode":"ask","reason":"2"}`),
				toolCallResponse("s3", "mode_switch", `{"mode":"plan","reason":"3"}`),
				toolCallResponse("s4", last.tool, last.args),
				{Message: llm.Message{Role: llm.RoleAssistant, Content: "Here is the plan."}},
			}}
			asker := &approvingAsker{answer: "yes"}
			opts := Options{Mode: ModeAsk, MaxSteps: 8, QuestionAsker: asker}

			_, hist, res, err := switchedHalf(t, client, tr, opts)
			if err != nil {
				t.Fatal(err)
			}
			if asker.asked != maxModeSwitches {
				t.Errorf("the user was asked %d times, want %d: past the limit a yes cannot be honoured", asker.asked, maxModeSwitches)
			}
			if tail := hist[len(hist)-1]; !strings.Contains(tail.Content, "Here is the plan.") {
				t.Fatalf("the turn ended without an answer, on: %s", fmt.Sprintf("%.300s", tail.Content))
			}
			var told string
			for _, m := range hist {
				if m.Role == llm.RoleTool && m.ToolCallID == "s4" {
					told = m.Content
				}
			}
			if last.tool != "edit" && !strings.Contains(told, "switched modes") {
				t.Errorf("the model must hear why it cannot switch, got: %s", told)
			}
			if res.StopReason == "" {
				t.Error("no stop reason")
			}
		})
	}
}

// A response can hold more calls after the one that switches the mode. The
// next half cannot start on calls without a reply: the provider refuses it.
func TestModeSwitch_TheCallsAfterItAreAnswered(t *testing.T) {
	tr, v, _ := planWorkspace(t)
	resp := toolCallResponse("s1", "mode_switch", `{"mode":"build","reason":"Greet must change"}`)
	resp.Message.ToolCalls = append(resp.Message.ToolCalls, toolCallResponse("s2", "edit", greetEdit).Message.ToolCalls...)
	client := &scriptLLM{steps: []*llm.CompleteResponse{resp}}
	ag, err := New(client, v, tr, Options{Mode: ModeAsk, MaxSteps: 8, QuestionAsker: &approvingAsker{answer: "yes"}})
	if err != nil {
		t.Fatal(err)
	}
	hist, res, err := ag.Run(context.Background(), nil, "make Greet say good morning")
	if err != nil || res == nil || res.SwitchToMode != ModeBuild {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	replies := map[string]string{}
	for _, m := range hist {
		if m.Role == llm.RoleTool {
			replies[m.ToolCallID] = m.Content
		}
	}
	if replies["s1"] == "" || !strings.Contains(replies["s2"], "not_run") {
		t.Errorf("replies = %v, want both calls answered and the second as not run", replies)
	}
}

// What the ask half read is still in the history of the build half, which may
// act on it with the user's authority.
func TestContinueInSwitchedMode_TheTaintGoesWithTheTurn(t *testing.T) {
	opts := switchedOptions(Options{Mode: ModeAsk}, &Result{tainted: "webfetch"}, ModeAsk, ModeBuild)
	if opts.Tainted != "webfetch" {
		t.Errorf("Tainted = %q: a page read before the switch steers bash after it", opts.Tainted)
	}
}

// The turn's owner readies each half: the options it changes are the ones the
// half runs with, and the client it returns runs it.
func TestContinueInSwitchedMode_TheOwnerPreparesTheHalf(t *testing.T) {
	tr, v, _ := planWorkspace(t)
	client := &scriptLLM{steps: []*llm.CompleteResponse{
		toolCallResponse("s1", "mode_switch", `{"mode":"plan","reason":"think first"}`),
	}}
	planner := &scriptLLM{}
	var steps []string
	opts := Options{Mode: ModeAsk, MaxSteps: 8, QuestionAsker: &approvingAsker{answer: "yes"},
		OnStepHistory: func(step int, h []llm.Message, _ bool) { steps = append(steps, h[len(h)-1].ToolCallID) }}
	ag, err := New(client, v, tr, opts)
	if err != nil {
		t.Fatal(err)
	}
	hist, res, err := ag.Run(context.Background(), nil, "plan it")
	if err != nil {
		t.Fatal(err)
	}
	var heard []Mode
	_, _, err = ContinueInSwitchedMode(context.Background(), client, v, tr, opts, hist, res,
		func(from, to Mode, next *Options) (llm.Client, error) {
			heard = append(heard, from, to, next.Mode)
			next.PlanPath = ".orchestra/plans/s.md"
			return planner, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if len(heard) != 3 || heard[0] != ModeAsk || heard[1] != ModePlan || heard[2] != ModePlan {
		t.Errorf("heard %v, want ask → plan with the options already in plan", heard)
	}
	if planner.calls == 0 {
		t.Error("the client the owner returned did not run the half")
	}
	if len(steps) == 0 || steps[0] != "s1" {
		t.Errorf("the switch must reach OnStepHistory before the half runs (a resume starts there), got %v", steps)
	}

	boom := errors.New("no such planner")
	_, res, err = ContinueInSwitchedMode(context.Background(), client, v, tr, opts, hist, &Result{Steps: 1, SwitchToMode: ModePlan},
		func(Mode, Mode, *Options) (llm.Client, error) { return nil, boom })
	if !errors.Is(err, boom) || res == nil || res.Steps != 1 {
		t.Errorf("a half that cannot be prepared: res = %+v, err = %v", res, err)
	}
}
