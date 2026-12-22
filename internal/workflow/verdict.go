package workflow

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The markers of a stage with `verdict: true`. Its skill never writes them: a
// reviewer answers {"status":"accept"|"reject","reason":…,"issues":[…]}, or in
// words, and the workflow turns that into one of the two, so the answer of a
// model that does not keep to a marker line still routes the work.
const (
	VerdictAccepted = "## ACCEPTED"
	VerdictRejected = "## REJECTED"
)

// readVerdict reads a stage's answer as a verdict: its marker, and what the
// answer had to say — the reason and the issues of a JSON one, one per line,
// or the words themselves.
//
// No answer is acceptance: the reviewer looked and had nothing to object. An
// answer with neither word in it is a rejection, since another round costs
// less than bad code. Only what was given as the answer (task_result) is read
// so: closing words are no verdict — "it now rejects empty input" praises the
// work — and are passed on as they are.
func readVerdict(out *StageOutcome) (marker, text string) {
	answer := strings.TrimSpace(out.Output)
	if answer == "" || !out.Answered {
		return VerdictAccepted, answer
	}
	var v struct {
		Status string   `json:"status"`
		Reason string   `json:"reason"`
		Issues []string `json:"issues"`
	}
	if json.Unmarshal([]byte(answer), &v) == nil && v.Status != "" {
		if strings.EqualFold(v.Status, "accept") {
			return VerdictAccepted, v.Reason
		}
		return VerdictRejected, strings.TrimSpace(strings.Join(append([]string{v.Reason}, v.Issues...), "\n"))
	}
	switch lower := strings.ToLower(answer); {
	case strings.Contains(lower, "reject"):
		return VerdictRejected, answer
	case strings.Contains(lower, "accept"):
		return VerdictAccepted, answer
	}
	return VerdictRejected, answer
}

// validateVerdict refuses what a verdict stage cannot mean: markers other than
// its two, which would never appear, and several reviewers at once, whose
// answers would have to be weighed against each other.
func validateVerdict(s Stage) error {
	if !s.Verdict {
		return nil
	}
	isVerdict := func(marker string) bool { return marker == VerdictAccepted || marker == VerdictRejected }
	if s.LoopUntilMarker != "" && !isVerdict(s.LoopUntilMarker) {
		return fmt.Errorf("loop_until_marker %q cannot appear: a verdict stage ends with %q or %q", s.LoopUntilMarker, VerdictAccepted, VerdictRejected)
	}
	for marker := range s.OnMarker {
		if !isVerdict(marker) {
			return fmt.Errorf("on_marker %q cannot appear: a verdict stage ends with %q or %q", marker, VerdictAccepted, VerdictRejected)
		}
	}
	if s.Parallel > 1 {
		return fmt.Errorf("verdict and parallel cannot be combined")
	}
	return nil
}
