package rules

import (
	"maps"
	"math"
	"slices"

	"github.com/orchestra/orchestra/internal/arch"
)

// The numbers of the marks. They are an agreement and not a measurement, and
// all of them are here. The same results give another mark when one changes:
// raise formula then.
const (
	fullMark = 10.0

	costFact       = 1.0
	costSuspicion  = 0.3
	costStructure  = 1.5  // a cycle, a broken layer
	costHub        = 0.25 // a unit too much goes through
	costHeavy      = 0.1  // a heavy function
	costGrave      = 3.0  // whatever the size of the project
	mostSuspicions = 3.0  // that all suspicions of a line take together

	// Findings are as bad as the code around them is small: above so many
	// lines of its own, a project pays for them by the share.
	linesInFull = 10_000

	capNotAll     = 8.0 // of a category that was not looked at in full
	capGrave      = 4.0 // of tests, security and deps with a grave finding that is certain
	capGraveBuild = 0.0 // of build with one: it does not compile
)

// SubMark is what a line of the catalogue came to.
type SubMark struct {
	Sub, State, Kind string
	Slip             bool
	Needs            []string // "run", "net", "model"
	Fill             *float64 // of a KindFill line, in percent
	Quality          *float64 // of a KindQuality line, from 0 to 10
	// Accepted findings and those a person has yet to look at are in none of
	// Problems, Hints and New.
	Problems, Hints, New, Accepted, ByHand int
	Counts                                 map[string]int
	Why, Partial, Note                     string
}

// CategoryMark is a category of the catalogue. Score is nil when no line of it
// was checked.
type CategoryMark struct {
	Name, State string
	Score       *float64 // from 0 to 10, to a tenth
	Partial     bool     // not all that this version can check was checked
	// Capped is the line for whose sake Score is lower than the mean of the
	// lines, "" when it is not. The line itself says what is wrong.
	Capped               string
	Subs                 []SubMark
	Checked, Of          int // lines, without those for information
	Problems, Hints, New int
}

// States of a category.
const (
	MarkUnchecked = "unchecked"
	MarkGood      = "good"
	MarkHints     = "hints"
	MarkProblems  = "problems"
)

// Marks are the marks of a project.
type Marks struct {
	Categories []CategoryMark
	// Total is the mean of the categories that have a mark, Fill (in percent)
	// and Quality those of the lines of their kind. nil: nothing to say.
	Total, Fill, Quality *float64
	Checked              int // categories with a mark
	SubsChecked, SubsOf  int
}

// Score makes marks of the results of a run. lines are those of the project's
// own code. The findings must have their statuses: what a person accepted
// costs nothing.
func Score(results []Result, lines int) Marks {
	share := float64(linesInFull) / float64(max(linesInFull, lines))
	var m Marks
	var fills, qualities, totals []float64
	at := map[string]int{}
	caps := map[string]limit{}
	means := map[string][]float64{}
	for _, r := range results {
		if r.Outcome.State == StateNotApplicable || r.Outcome.State == StateDone && r.Sub.Kind == KindFill && r.Outcome.Of == 0 && r.Outcome.Partial == "" {
			continue // there is nothing in the project for it to be about, and all of it was looked at
		}
		name := r.Sub.Category
		if _, ok := at[name]; !ok {
			at[name] = len(m.Categories)
			m.Categories = append(m.Categories, CategoryMark{Name: name})
			caps[name] = limit{most: fullMark}
		}
		c := &m.Categories[at[name]]
		s, certain := markOf(r, share)
		c.Subs = append(c.Subs, s)
		if r.Sub.Kind == KindNote {
			continue
		}
		c.Of++
		c.Problems, c.Hints, c.New = c.Problems+s.Problems, c.Hints+s.Hints, c.New+s.New
		switch {
		case s.Fill != nil:
			means[name] = append(means[name], *s.Fill/100*fullMark)
			fills = append(fills, *s.Fill)
			c.Checked++
		case s.Quality != nil:
			means[name] = append(means[name], *s.Quality)
			qualities = append(qualities, *s.Quality)
			c.Checked++
		}
		if r.Outcome.State != StateNotBuilt && (r.Outcome.State != StateDone || r.Outcome.Partial != "") {
			c.Partial = true
			caps[name] = caps[name].lower(capNotAll, s.Sub)
		}
		if most, ok := graveCaps[name]; ok && certain {
			caps[name] = caps[name].lower(most, s.Sub)
		}
	}
	for i := range m.Categories {
		c := &m.Categories[i]
		m.SubsChecked, m.SubsOf = m.SubsChecked+c.Checked, m.SubsOf+c.Of
		score := mean(means[c.Name])
		if score == nil {
			c.State = MarkUnchecked
			continue
		}
		if l := caps[c.Name]; *score > l.most {
			*score, c.Capped = l.most, l.by
		}
		c.Score = tenth(*score)
		totals = append(totals, *c.Score)
		m.Checked++
		switch {
		case c.Problems > 0:
			c.State = MarkProblems
		case c.Hints > 0 || slices.ContainsFunc(c.Subs, func(s SubMark) bool { return s.Fill != nil && *s.Fill < 100 }):
			c.State = MarkHints
		default:
			c.State = MarkGood
		}
	}
	for _, of := range []struct {
		to   **float64
		from []float64
	}{{&m.Total, totals}, {&m.Fill, fills}, {&m.Quality, qualities}} {
		if x := mean(of.from); x != nil {
			*of.to = tenth(*x)
		}
	}
	return m
}

// graveCaps are the most a category with a certain grave finding can have.
var graveCaps = map[string]float64{"build": capGraveBuild, "tests": capGrave, "security": capGrave, "deps": capGrave}

// limit is the most a category can have, and the line for whose sake.
type limit struct {
	most float64
	by   string
}

func (l limit) lower(most float64, by string) limit {
	if most < l.most {
		return limit{most, by}
	}
	return l
}

// markOf is the mark of one line. certainlyGrave: it has a grave finding that
// is a fact, and stands.
func markOf(r Result, share float64) (s SubMark, certainlyGrave bool) {
	o := r.Outcome
	s = SubMark{Sub: r.Sub.ID, State: string(o.State), Kind: string(r.Sub.Kind), Slip: r.Sub.Slip, Needs: r.Sub.Needs.words(),
		Counts: maps.Clone(o.Counts), Why: o.Why, Partial: o.Partial, Note: o.Note}
	if o.State != StateDone {
		return s, false
	}
	facts, suspicions := 0.0, 0.0
	for _, f := range o.Findings {
		switch {
		case f.Status == arch.StatusAccepted:
			s.Accepted++
			continue
		case f.ByHand && !f.Confirmed:
			s.ByHand++
			continue
		case f.Level == arch.LevelProblem || f.Confirmed:
			s.Problems++
		default:
			s.Hints++
		}
		if f.Status == arch.StatusNew {
			s.New++
		}
		certain := f.Confirmed || f.Certainty == arch.CertaintyFact || f.Certainty == "" && r.Sub.Fact
		if certain {
			facts += costOf(f, certain, share)
			certainlyGrave = certainlyGrave || f.Grave
		} else {
			suspicions += costOf(f, certain, share)
		}
	}
	switch r.Sub.Kind {
	case KindFill:
		if o.Of == 0 {
			break // what there is was not looked at
		}
		s.Fill = tenth(100 * float64(o.Have) / float64(o.Of))
	case KindQuality:
		if s.ByHand > 0 && s.Problems+s.Hints == 0 {
			break // how good it is only a person can tell
		}
		s.Quality = tenth(max(0, fullMark-facts-min(suspicions, mostSuspicions)))
	}
	return s, certainlyGrave
}

func costOf(f arch.Finding, certain bool, share float64) float64 {
	switch {
	case f.Grave:
		return costGrave
	case f.Kind == arch.KindCycle || f.Kind == arch.KindLayer:
		return costStructure * share
	case f.Kind == arch.KindHub:
		return costHub * share
	case f.Kind == arch.KindHeavy:
		return costHeavy * share
	case certain:
		return costFact * share
	}
	return costSuspicion * share
}

func (n Need) words() (words []string) {
	for _, of := range []struct {
		need Need
		word string
	}{{NeedRun, "run"}, {NeedNet, "net"}, {NeedModel, "model"}} {
		if n&of.need != 0 {
			words = append(words, of.word)
		}
	}
	return words
}

func mean(of []float64) *float64 {
	if len(of) == 0 {
		return nil
	}
	sum := 0.0
	for _, x := range of {
		sum += x
	}
	sum /= float64(len(of))
	return &sum
}

func tenth(x float64) *float64 { x = math.Round(x*10) / 10; return &x }
