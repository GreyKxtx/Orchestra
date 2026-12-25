package arch

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Boundary says From must not use To. Both are slash paths from the root, of
// folders with all that is below them. Of one inside the other, a file belongs
// to the inner one alone.
type Boundary struct {
	From string `json:"from"`
	To   string `json:"to"`
	Why  string `json:"why,omitempty"` // a person's words: data, see Reason
}

// ID names the boundary by its two folders: other words for the reason make no
// other boundary.
func (b Boundary) ID() string {
	return FindingID("bound", strings.TrimSuffix(b.From, "/"), strings.TrimSuffix(b.To, "/"))
}

// maxReason is the most characters of a reason that are shown.
const maxReason = 200

// Reason is Why fit to stand in a sentence: one line, not long, and nothing in
// it that does not print.
func (b Boundary) Reason() string {
	plain := strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, b.Why)
	said := []rune(strings.Join(strings.Fields(plain), " "))
	if len(said) > maxReason {
		return string(said[:maxReason-1]) + "…"
	}
	return string(said)
}

// Binds reports whether a unit is on the From side.
func (b Boundary) Binds(unit string) bool { return layerOf(unit, []string{b.From, b.To}) == 0 }

// Crossed is the boundary that a use of to by from crosses. Each is judged by
// itself, so one for an inner folder lifts none of its parent's; of several
// crossed the one with the longest paths is named.
func Crossed(from, to string, deny []Boundary) (Boundary, bool) {
	var best Boundary
	found := false
	for _, b := range deny {
		sides := []string{b.From, b.To}
		if layerOf(from, sides) != 0 || layerOf(to, sides) != 1 {
			continue
		}
		if !found || cmp.Or(cmp.Compare(len(b.From), len(best.From)), cmp.Compare(len(b.To), len(best.To))) > 0 {
			best, found = b, true
		}
	}
	return best, found
}

// boundaryBreaks are the dependencies that cross a boundary.
func boundaryBreaks(g Graph, deny []Boundary) []Finding {
	found := pairBreaks(g, KindBoundary, func(from, to string) bool {
		_, crossed := Crossed(from, to, deny)
		return crossed
	})
	for i := range found {
		b, _ := Crossed(found[i].Units[0], found[i].Units[1], deny)
		b.Why = b.Reason()
		found[i].Boundary = &b
	}
	return found
}

// Crossing is an import that crosses a boundary.
type Crossing struct {
	Boundary Boundary
	Dep      Dep
}

// NewCrossings are the crossings in after whose pair of units before lacks, in
// the order of the units and the lines: an import that moved, or that another
// file of the package has too, is not new.
func NewCrossings(before, after []Dep, deny []Boundary) []Crossing {
	had := map[[2]string]bool{}
	for _, d := range before {
		if !d.Test {
			had[[2]string{d.From, d.To}] = true
		}
	}
	var out []Crossing
	after = slices.Clone(after)
	sortDeps(after)
	for _, d := range after {
		if d.Test || had[[2]string{d.From, d.To}] {
			continue
		}
		if b, crossed := Crossed(d.From, d.To, deny); crossed {
			out = append(out, Crossing{b, d})
		}
	}
	return out
}

// MeetBoundaries makes known what crosses only boundaries the baseline has not met:
// it was there before the rule was. The boundaries are then those of deny, so
// one that was taken away is met again when it comes back. now are the
// findings of a check that looked at all of the boundaries. The second result
// tells whether the baseline is another one now.
func (b Baseline) MeetBoundaries(now []Finding, deny []Boundary) (Baseline, bool) {
	var all []string
	for _, d := range deny {
		all = append(all, d.ID())
	}
	slices.Sort(all)
	all = slices.Compact(all)
	if slices.Equal(all, b.Boundaries) {
		return b, false
	}
	// What crosses one that was met too was found then, or came after.
	met := slices.DeleteFunc(slices.Clone(deny), func(d Boundary) bool { return !slices.Contains(b.Boundaries, d.ID()) })
	b.Findings = slices.Clone(b.Findings)
	for _, f := range now {
		if f.Kind != KindBoundary {
			continue
		}
		if _, crossed := Crossed(f.Units[0], f.Units[1], met); crossed ||
			slices.ContainsFunc(b.Findings, func(k Known) bool { return k.ID == f.ID }) {
			continue
		}
		b.Findings = append(b.Findings, knownOf(f))
	}
	b.Boundaries = all
	return b, true
}
