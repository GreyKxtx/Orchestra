package projectcheck

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
)

// Describe says in one line what a finding is.
func Describe(f arch.Finding) string {
	switch f.Kind {
	case arch.KindCycle:
		way := f.Circle
		if len(way) > 6 {
			way = append(append([]string{}, way[:5]...), "…", way[len(way)-1])
		}
		return fmt.Sprintf("circle of %d: %s", len(f.Units), strings.Join(way, " → "))
	case arch.KindLayer:
		return "against the order of layers: " + f.Subject
	case arch.KindBoundary:
		if f.Boundary == nil {
			return "across a boundary: " + f.Subject
		}
		said := fmt.Sprintf("%s: %q must not use %q", f.Subject, f.Boundary.From, f.Boundary.To)
		if why := f.Boundary.Reason(); why != "" {
			said += fmt.Sprintf("; the reason a person gave: %q", why)
		}
		return said
	case arch.KindHub:
		return fmt.Sprintf("%s: %d depend on it and it depends on %d, so a change anywhere reaches it and a change in it reaches everything", f.Subject, f.In, f.Out)
	case arch.KindHeavy:
		return fmt.Sprintf("%s: %d lines, complexity %d", f.Subject, f.Lines, f.Complexity)
	}
	return f.Subject
}

// advice says what to do about a cycle: the imports to break, the cheapest
// set found.
func advice(f arch.Finding, most int) []string {
	if f.Kind != arch.KindCycle {
		return nil
	}
	var out []string
	for i, d := range f.Cut {
		if i == most {
			return append(out, fmt.Sprintf("… and %d more", len(f.Cut)-most))
		}
		out = append(out, fmt.Sprintf("break %s → %s at %s", d.From, d.To, place(d.At)))
	}
	return out
}

func place(p arch.Place) string {
	if p.Line == 0 {
		return p.File
	}
	return fmt.Sprintf("%s:%d", p.File, p.Line)
}

var titles = map[string]string{
	CriterionBuild: "Build and types", CriterionTests: "Tests", arch.CriterionArch: "Architecture", arch.CriterionLogic: "Logic",
	CriterionClones: "Duplicates", CriterionSecurity: "Security", CriterionFragile: "Fragile places",
}

// WriteText prints the report for a person at a terminal, most findings of a
// kind, or all of them when most is 0.
func WriteText(w io.Writer, r *Report, most int) error {
	var b strings.Builder
	for _, c := range r.Criteria {
		fmt.Fprintf(&b, "%-16s %s\n", titles[c.Name], stateText(c))
	}
	fmt.Fprintf(&b, "%-16s %s\n", "Coverage", coverageText(r))
	if r.First {
		b.WriteString("\nThe first check: what it found is what later ones are compared with.\n")
	}
	for _, group := range []struct{ status, title string }{{arch.StatusNew, "NEW"}, {arch.StatusKnown, "KNOWN"}, {arch.StatusAccepted, "ACCEPTED"}} {
		shown, rest := 0, 0
		perKind := map[string]int{}
		for _, f := range r.Findings {
			if f.Status != group.status {
				continue
			}
			if perKind[f.Kind]++; most > 0 && perKind[f.Kind] > most {
				rest++
				continue
			}
			if shown++; shown == 1 {
				fmt.Fprintf(&b, "\n%s\n", group.title)
			}
			mark := "○"
			if f.Level == arch.LevelProblem {
				mark = "●"
			}
			fmt.Fprintf(&b, "  %s %s  [%s]\n", mark, Describe(f), f.ID)
			if f.Kind != arch.KindCycle && len(f.Places) > 0 {
				fmt.Fprintf(&b, "      %s\n", place(f.Places[0]))
			}
			for _, line := range advice(f, 5) {
				fmt.Fprintf(&b, "      %s\n", line)
			}
		}
		if rest > 0 {
			fmt.Fprintf(&b, "  … and %d more (--all)\n", rest)
		}
	}
	if len(r.Fixed) > 0 {
		b.WriteString("\nGONE\n")
		for _, k := range r.Fixed {
			fmt.Fprintf(&b, "  ✓ %s %s\n", k.Kind, k.Subject)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func stateText(c Criterion) string {
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	var parts []string
	if c.Problems > 0 {
		parts = append(parts, count(c.Problems, "problem"))
	}
	if c.Hints > 0 {
		parts = append(parts, count(c.Hints, "hint"))
	}
	switch c.State {
	case StateGood:
		parts = append(parts, "good")
	case StateUnchecked:
		parts = append(parts, "not checked")
	default:
		parts = append(parts, fmt.Sprintf("%d new", c.New))
	}
	if c.Accepted > 0 {
		parts = append(parts, fmt.Sprintf("%d accepted", c.Accepted))
	}
	if c.Why != "" {
		parts = append(parts, c.Why)
	}
	return strings.Join(parts, ", ")
}

func coverageText(r *Report) string {
	var parts []string
	for _, lang := range sorted(r.Coverage) {
		parts = append(parts, fmt.Sprintf("%s %.0f%%", lang, 100*r.Coverage[lang].Share()))
	}
	if len(r.Unread) > 0 {
		langs := sorted(r.Unread)
		sort.SliceStable(langs, func(a, b int) bool { return r.Unread[langs[a]] > r.Unread[langs[b]] })
		parts = append(parts, "imports not read: "+strings.Join(langs, ", "))
	}
	if len(parts) == 0 {
		return "no code found"
	}
	return strings.Join(parts, ", ")
}
