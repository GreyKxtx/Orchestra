package projectcheck

import (
	"math"

	"github.com/orchestra/orchestra/internal/arch"
)

// Categories of the state, three questions of them: does it work, is it easy
// to change, is it in order.
const (
	CategoryBuild    = "build"
	CategoryTests    = "tests"
	CategorySecurity = "security"
	CategoryArch     = "arch"
	CategoryClean    = "clean"
	CategoryFragile  = "fragile"
	CategoryDeps     = "deps"
	CategoryDocs     = "docs"
)

// Category is one mark of the state. Score is nil, and State unchecked, when
// there is nothing to judge it by.
type Category struct {
	Name    string   `json:"name"`
	State   string   `json:"state"`
	Score   *float64 `json:"score,omitempty"`   // from 0 to 10, to a tenth
	Partial bool     `json:"partial,omitempty"` // not all of it was looked at, and Score is capped
	// Problems, Hints and New count the findings; accepted ones are left out.
	Problems int            `json:"problems,omitempty"`
	Hints    int            `json:"hints,omitempty"`
	New      int            `json:"new,omitempty"`
	Counts   map[string]int `json:"counts,omitempty"`
}

// The coefficients of the marks. They are an agreement, not a measurement, and
// are to be tuned on more projects.
const (
	fullScore    = 10.0
	partialScore = 8.0 // the most of what was looked at in part
	costProblem  = 1.5
	costHint     = 0.25
	costHeavy    = 0.1
	costClone    = 0.05
)

// seen is what the marks are worked out from besides the findings.
type seen struct {
	blind      bool // the graph does not see all of the project's structure
	unseen     bool // code under a boundary is not read
	unread     bool // some of its languages have imports that are not read
	complexity bool // there is code whose functions are measured
	// Of the Go packages; none in a project without Go or mostly of another
	// language. described are those of which something was read: only they can
	// be said to have a description or not.
	packages, withoutTests, described, withoutDocs int
	unreadable                                     bool // some of their code could not be read
}

// score marks every category, and gives the mean of the marked ones (nil when
// there are none) with their number.
func score(findings []arch.Finding, s seen) (list []Category, total *float64, checked int) {
	list = []Category{
		{Name: CategoryBuild}, testsMark(s), {Name: CategorySecurity},
		archMark(findings, s), cleanMark(findings, s), {Name: CategoryFragile},
		{Name: CategoryDeps}, docsMark(s),
	}
	sum := 0.0
	for i := range list {
		if list[i].Score == nil {
			list[i].State = StateUnchecked
			continue
		}
		sum += *list[i].Score
		checked++
	}
	if checked > 0 {
		mean := tenth(sum / float64(checked))
		total = &mean
	}
	return list, total, checked
}

func archMark(findings []arch.Finding, s seen) Category {
	c := Category{Name: CategoryArch}
	kinds := c.tally(findings, arch.CriterionArch)
	// Nothing found by a graph that sees in part is no proof of anything.
	if (s.blind || s.unseen) && c.Problems+c.Hints == 0 {
		return c
	}
	c.Counts = map[string]int{"cycles": kinds[arch.KindCycle], "layer_breaks": kinds[arch.KindLayer], "hubs": kinds[arch.KindHub]}
	if n := kinds[arch.KindBoundary]; n > 0 { // most projects have no boundaries to count
		c.Counts["boundaries"] = n
	}
	c.mark(fullScore-costProblem*float64(c.Problems-toldTwice(findings))-costHint*float64(c.Hints), s.blind || s.unseen || s.unread)
	return c
}

// toldTwice is how many links are against the order of layers and cross a
// boundary as well: two findings, and one thing to mend.
func toldTwice(findings []arch.Finding) int {
	pairs := map[string]map[string]bool{arch.KindLayer: {}, arch.KindBoundary: {}}
	for _, f := range findings {
		if of := pairs[f.Kind]; of != nil && f.Status != arch.StatusAccepted {
			of[f.Subject] = true
		}
	}
	n := 0
	for pair := range pairs[arch.KindBoundary] {
		if pairs[arch.KindLayer][pair] {
			n++
		}
	}
	return n
}

func cleanMark(findings []arch.Finding, s seen) Category {
	c := Category{Name: CategoryClean}
	if !s.complexity {
		return c
	}
	heavy := c.tally(findings, arch.CriterionLogic)[arch.KindHeavy]
	before := c.Problems + c.Hints
	c.tally(findings, CriterionClones)
	clones := c.Problems + c.Hints - before
	c.Counts = map[string]int{"heavy": heavy}
	// Partial for as long as clones are not searched for.
	c.mark(fullScore-costHeavy*float64(heavy)-costClone*float64(clones), true)
	return c
}

func testsMark(s seen) Category {
	c := Category{Name: CategoryTests}
	if s.packages == 0 {
		return c
	}
	c.Counts = map[string]int{"packages": s.packages, "without_tests": s.withoutTests}
	// Partial for as long as the tests are not run.
	c.mark(fullScore-fullScore*float64(s.withoutTests)/float64(s.packages), true)
	if s.withoutTests > 0 {
		c.State = StateHints
	}
	return c
}

func docsMark(s seen) Category {
	c := Category{Name: CategoryDocs}
	if s.described == 0 {
		return c
	}
	c.Counts = map[string]int{"packages": s.described, "without_docs": s.withoutDocs}
	c.mark(fullScore*float64(s.described-s.withoutDocs)/float64(s.described), s.unreadable)
	if s.withoutDocs > 0 {
		c.State = StateHints
	}
	return c
}

// tally counts the findings of a criterion into the category and returns them
// by kind. What a person accepted counts for nothing.
func (c *Category) tally(findings []arch.Finding, criterion string) map[string]int {
	kinds := map[string]int{}
	for _, f := range findings {
		if f.Criterion != criterion || f.Status == arch.StatusAccepted {
			continue
		}
		kinds[f.Kind]++
		if f.Level == arch.LevelProblem {
			c.Problems++
		} else {
			c.Hints++
		}
		if f.Status == arch.StatusNew {
			c.New++
		}
	}
	return kinds
}

// mark gives the category its score, and the state by its findings.
func (c *Category) mark(score float64, partial bool) {
	most := fullScore
	if partial {
		most = partialScore
	}
	score = tenth(max(0, min(score, most)))
	c.Score, c.Partial = &score, partial
	switch {
	case c.Problems > 0:
		c.State = StateProblems
	case c.Hints > 0:
		c.State = StateHints
	default:
		c.State = StateGood
	}
}

func tenth(x float64) float64 { return math.Round(x*10) / 10 }
