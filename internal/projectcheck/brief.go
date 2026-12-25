package projectcheck

import (
	"fmt"

	"github.com/orchestra/orchestra/internal/arch"
)

// BriefMost is the most findings a brief carries.
const BriefMost = 20

// Brief is a report as the model reads it: the state by criterion and the
// findings worth its attention, in the order a person sees them.
type Brief struct {
	State    []string       `json:"state"`
	Coverage string         `json:"coverage"`
	Findings []BriefFinding `json:"findings"`
	// More is how many findings that were asked for are not listed.
	More int `json:"more,omitempty"`
}

// BriefFinding is one finding of a Brief.
type BriefFinding struct {
	ID        string   `json:"id"`
	Criterion string   `json:"criterion"`
	Level     string   `json:"level"`
	Status    string   `json:"status"`
	What      string   `json:"what"`
	Where     string   `json:"where,omitempty"`
	Advice    []string `json:"advice,omitempty"`
}

// Criteria are the names a brief can be narrowed to.
func Criteria() []string {
	return []string{CriterionBuild, CriterionTests, arch.CriterionArch, arch.CriterionLogic, CriterionClones, CriterionSecurity, CriterionFragile}
}

// BriefOf cuts the report down: the findings of one criterion, or of all when
// it is empty, new ones before known ones. What a person accepted is not the
// model's to mend and is left out.
func BriefOf(r *Report, criterion string, most int) *Brief {
	if most <= 0 || most > BriefMost {
		most = BriefMost
	}
	b := &Brief{Coverage: coverageText(r), State: []string{}, Findings: []BriefFinding{}}
	for _, c := range r.Criteria {
		if criterion == "" || criterion == c.Name {
			if c.brief != "" {
				c.Why = c.brief
			}
			b.State = append(b.State, fmt.Sprintf("%s: %s", c.Name, stateText(c)))
		}
	}
	for _, status := range []string{arch.StatusNew, arch.StatusKnown} {
		for _, f := range r.Findings {
			if f.Status != status || criterion != "" && criterion != f.Criterion {
				continue
			}
			if len(b.Findings) == most {
				b.More++
				continue
			}
			x := BriefFinding{ID: f.ID, Criterion: f.Criterion, Level: f.Level, Status: f.Status, What: Describe(f), Advice: advice(f, 5)}
			if len(f.Places) > 0 {
				x.Where = place(f.Places[0])
			}
			b.Findings = append(b.Findings, x)
		}
	}
	return b
}
