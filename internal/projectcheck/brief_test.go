package projectcheck

import (
	"encoding/json"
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

// The model is given the problems, not the marks: whatever the report has
// besides them, the text of project_check is the same to the byte.
func TestBriefOf_NoScoresForTheModel(t *testing.T) {
	r := &Report{
		Criteria: []Criterion{{Name: arch.CriterionArch, State: StateProblems, Problems: 1, New: 1}, {Name: arch.CriterionLogic, State: StateHints, Hints: 1}, {Name: CriterionTests, State: StateUnchecked, Why: "this version does not check it"}},
		Coverage: arch.Coverage{"go": {Linked: 3}},
		Findings: []arch.Finding{
			{ID: "layer_break:1", Criterion: arch.CriterionArch, Kind: arch.KindLayer, Level: arch.LevelProblem, Status: arch.StatusNew, Subject: "a → b", Places: []arch.Place{{File: "a/a.go", Line: 3}}},
			{ID: "heavy_func:2", Criterion: arch.CriterionLogic, Kind: arch.KindHeavy, Level: arch.LevelHint, Status: arch.StatusKnown, Subject: "F", Places: []arch.Place{{File: "b/b.go", Line: 7}}, Lines: 200, Complexity: 40},
		},
	}
	const want = `{"state":["arch: 1 problem, 1 new","logic: 1 hint, 0 new","tests: not checked, this version does not check it"],"coverage":"go 100%","findings":[{"id":"layer_break:1","criterion":"arch","level":"problem","status":"new","what":"against the order of layers: a → b","where":"a/a.go:3"},{"id":"heavy_func:2","criterion":"logic","level":"hint","status":"known","what":"F: 200 lines, complexity 40","where":"b/b.go:7"}]}`
	text := func() string {
		data, err := json.Marshal(BriefOf(r, "", 0))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := text(); got != want {
		t.Fatalf("%s", got)
	}
	ten := 10.0
	r.Categories = []Category{{Name: CategoryArch, State: StateGood, Score: &ten}}
	r.Total, r.Checked = &ten, 1
	r.Size = Size{Files: 3, Lines: 100}
	r.Shape = &Shape{Kind: ShapeLibrary, Layered: true}
	if got := text(); got != want {
		t.Fatalf("%s", got)
	}
}
