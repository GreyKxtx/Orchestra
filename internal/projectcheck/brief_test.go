package projectcheck

import (
	"fmt"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

func TestBriefOf_NewFirstNothingAcceptedAndNoMoreThanAsked(t *testing.T) {
	r := &Report{
		Criteria: []Criterion{{Name: arch.CriterionArch, State: StateProblems, Problems: 2}, {Name: arch.CriterionLogic, State: StateHints, Hints: 1}},
		Findings: []arch.Finding{
			{ID: "known", Criterion: arch.CriterionArch, Kind: arch.KindLayer, Level: arch.LevelProblem, Status: arch.StatusKnown, Subject: "a → b", Places: []arch.Place{{File: "a.go", Line: 3}}},
			{ID: "meant", Criterion: arch.CriterionArch, Kind: arch.KindLayer, Level: arch.LevelProblem, Status: arch.StatusAccepted, Subject: "c → d"},
			{ID: "new", Criterion: arch.CriterionArch, Kind: arch.KindLayer, Level: arch.LevelProblem, Status: arch.StatusNew, Subject: "e → f"},
			{ID: "heavy", Criterion: arch.CriterionLogic, Kind: arch.KindHeavy, Status: arch.StatusNew, Subject: "F", Lines: 200, Complexity: 40},
		},
	}
	ids := func(b *Brief) (out []string) {
		for _, f := range b.Findings {
			out = append(out, f.ID)
		}
		return out
	}
	if got := fmt.Sprint(ids(BriefOf(r, "", 0))); got != "[new heavy known]" {
		t.Errorf("all: %s", got)
	}
	b := BriefOf(r, arch.CriterionArch, 1)
	if got := fmt.Sprint(ids(b)); got != "[new]" || b.More != 1 || len(b.State) != 1 {
		t.Errorf("one of the architecture: %s, more %d, state %v", got, b.More, b.State)
	}
	if got := BriefOf(r, arch.CriterionArch, 0).Findings[1].Where; got != "a.go:3" {
		t.Errorf("where = %q", got)
	}
}
