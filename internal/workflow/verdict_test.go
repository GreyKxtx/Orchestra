package workflow

import (
	"context"
	"strings"
	"testing"
)

// checkedOnce is a write → check pair whose checker gives a verdict, run with
// one attempt; answered says the checker used task_result.
func checkedOnce(t *testing.T, answer string, answered bool) (*RunResult, []StageCall) {
	t.Helper()
	w := &Workflow{Name: "w", Stages: []Stage{
		{ID: "code", Skill: "sk", Inputs: []string{"$ARGUMENTS", "<critique>{check.output}</critique>"}},
		{ID: "check", Skill: "sr", DependsOn: []string{"code"}, Verdict: true, LoopUntilMarker: VerdictAccepted,
			OnMarker: map[string]string{VerdictRejected: "redo:code"}, MaxAttempts: 2, OnExhausted: OnExhaustedAccept},
	}}
	if err := Validate(w); err != nil {
		t.Fatal(err)
	}
	inv := &outcomeInvoker{next: func(c StageCall) (*StageOutcome, error) {
		if c.StageID == "check" {
			return &StageOutcome{Output: answer, Answered: answered}, nil
		}
		return &StageOutcome{Output: "code"}, nil
	}}
	res, err := Run(context.Background(), w, inv, noMarkers, RunOptions{Arguments: "x"})
	if err != nil {
		t.Fatal(err)
	}
	return res, inv.calls
}

// A verdict stage answers in its own words — a JSON object, or prose that says
// accept or reject — and the workflow reads them as one of two markers. What
// is left of the answer is what it had to say.
// Models write the status their own way; the four words mean one thing. Any
// other status is no acceptance.
func TestReadVerdict_WordsOfAcceptance(t *testing.T) {
	for _, status := range []string{"accept", "accepted", "approve", "approved", "Approved", " ACCEPTED "} {
		out := &StageOutcome{Answered: true, Output: `{"status":"` + status + `","reason":"fine"}`}
		if marker, text := readVerdict(out); marker != VerdictAccepted || text != "fine" {
			t.Errorf("status %q: %s, %q", status, marker, text)
		}
	}
	for _, status := range []string{"reject", "rejected", "not accepted", "unapproved", "ok", "done", "partial"} {
		out := &StageOutcome{Answered: true, Output: `{"status":"` + status + `","reason":"no"}`}
		if marker, _ := readVerdict(out); marker != VerdictRejected {
			t.Errorf("status %q: %s", status, marker)
		}
	}
	for answer, want := range map[string]string{
		"Approved.": VerdictAccepted, "approve": VerdictAccepted,
		"I cannot approve this": VerdictRejected, "not approved": VerdictRejected,
	} {
		if marker, _ := readVerdict(&StageOutcome{Answered: true, Output: answer}); marker != want {
			t.Errorf("%q: %s, want %s", answer, marker, want)
		}
	}
}

func TestVerdict_IsReadFromTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, answer string
		answered     bool
		accept       bool
		output       string
	}{
		{"accept", `{"status":"accept","reason":"looks good"}`, true, true, "looks good"},
		{"accept in capitals", `{"status":"Accept","reason":"fine"}`, true, true, "fine"},
		{"accept without a word", `{"status":"accept"}`, true, true, ""},
		{"reject", `{"status":"reject","reason":"missing tests","issues":["no coverage","no docs"]}`, true, false, "missing tests\nno coverage\nno docs"},
		{"reject without issues", `{"status":"reject","reason":"bad code"}`, true, false, "bad code"},
		{"the word accept", "Looks good. ACCEPT.", true, true, "Looks good. ACCEPT."},
		{"the word reject", "REJECT: no error handling", true, false, "REJECT: no error handling"},
		{"reject outweighs accept", "partially accept but REJECT overall", true, false, "partially accept but REJECT overall"},
		{"neither", "the implementation is fine overall", true, false, "the implementation is fine overall"},
		{"nothing", "", true, true, ""},
		// Closing words are not an answer, whatever is in them.
		{"closing words", "I have read both files.", false, true, "I have read both files."},
		{"closing words with a verdict's word", "Fine: the parser now rejects empty input.", false, true, "Fine: the parser now rejects empty input."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, calls := checkedOnce(t, tc.answer, tc.answered)
			last := res.StagesExecuted[len(res.StagesExecuted)-1]
			marker, runs := VerdictAccepted, 2
			if !tc.accept {
				marker, runs = VerdictRejected, 4
			}
			if last.Marker != marker || len(calls) != runs || (len(res.Exhausted) == 0) != tc.accept {
				t.Errorf("marker %q after %d calls, exhausted %v; want %q after %d", last.Marker, len(calls), res.Exhausted, marker, runs)
			}
			if res.Outputs["check"] != tc.output || last.Outcome.Output != tc.output {
				t.Errorf("output = %q, want %q", res.Outputs["check"], tc.output)
			}
			if !tc.accept {
				if want := "x\n\n<critique>" + tc.output + "</critique>"; calls[2].Query != want {
					t.Errorf("the redo was asked %q, want %q", calls[2].Query, want)
				}
			}
		})
	}
}

// The markers of a verdict stage are the verdict's, not the skill's.
func TestVerdict_Validation(t *testing.T) {
	stage := func(set func(*Stage)) *Workflow {
		s := Stage{ID: "a", Skill: "s", Verdict: true, LoopUntilMarker: VerdictAccepted, OnMarker: map[string]string{VerdictRejected: "redo:a"}}
		if set != nil {
			set(&s)
		}
		return &Workflow{Name: "w", Stages: []Stage{s}}
	}
	ok := stage(nil)
	if err := Validate(ok); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAgainstSkills(ok, noMarkers); err != nil {
		t.Errorf("a verdict stage needs no completion_markers: %v", err)
	}
	for name, set := range map[string]func(*Stage){
		"loop_until_marker": func(s *Stage) { s.LoopUntilMarker = "## DONE" },
		"on_marker":         func(s *Stage) { s.OnMarker = map[string]string{"## NO": "fail"} },
		"parallel":          func(s *Stage) { s.Parallel = 2 },
	} {
		if err := Validate(stage(set)); err == nil || !strings.Contains(err.Error(), "verdict") {
			t.Errorf("%s: err = %v, want it refused beside verdict", name, err)
		}
	}
}
