package rules

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
)

// maxNote is the most characters of a finding's note.
const maxNote = 200

// FindingOf makes a hit a finding of a line of the catalogue. n says which
// one of its like in the file it is, from 1: FindingsOf counts them. Its id
// holds no line number and no note, so it stays when the code moves.
//
// The kinds of package arch keep the ids and the level they have there, or
// what people accepted would come back: Subject is the name of a heavy
// function, and of the others the units, " → " between them (the two of a
// layer break or a boundary, all the members of a cycle in order).
func FindingOf(sub, path string, n int, h Hit) arch.Finding {
	s := subs[sub]
	about := aboutOf(path, h)
	if n > 1 {
		about = append(about, strconv.Itoa(n))
	}
	f := arch.Finding{
		ID: arch.FindingID(h.Kind, about...), Criterion: criterionOf(sub), Kind: h.Kind,
		Level: arch.LevelHint, Subject: h.Subject, Places: []arch.Place{{File: path, Line: h.Line}},
		Sub: sub, Certainty: arch.CertaintySuspicion, Grave: h.Grave, ByHand: h.ByHand, Note: clip(h.Note, maxNote),
	}
	fact := s.Fact
	if h.Fact != nil {
		fact = *h.Fact
	}
	if fact {
		f.Certainty = arch.CertaintyFact
		if !h.ByHand && h.Kind != arch.KindHeavy {
			f.Level = arch.LevelProblem
		}
	}
	return f
}

// aboutOf is what makes a hit the one it is.
func aboutOf(path string, h Hit) []string {
	switch h.Kind {
	case arch.KindHeavy:
		return []string{path, h.Subject}
	case arch.KindCycle, arch.KindLayer, arch.KindBoundary, arch.KindHub:
		return strings.Split(h.Subject, " → ")
	}
	return []string{path, h.Symbol, h.Subject}
}

// FindingsOf makes the hits of one file findings, in the order of its lines,
// and tells those apart that are alike in all but the line.
func FindingsOf(sub, path string, hits []Hit) []arch.Finding {
	hits = slices.Clone(hits)
	slices.SortStableFunc(hits, func(a, b Hit) int { return cmp.Compare(a.Line, b.Line) })
	out := make([]arch.Finding, 0, len(hits))
	alike := map[string]int{}
	for _, h := range hits {
		k := h.Kind + "\x00" + strings.Join(aboutOf(path, h), "\x00")
		alike[k]++
		out = append(out, FindingOf(sub, path, alike[k], h))
	}
	return out
}

// criterionOf is the name findings are grouped by. Heavy functions had theirs
// before there were categories, and what reads the reports knows it.
func criterionOf(sub string) string {
	if sub == "clean.heavy" {
		return arch.CriterionLogic
	}
	return categoryOf(sub)
}

func categoryOf(sub string) string {
	category, _, _ := strings.Cut(sub, ".")
	return category
}

// clip cuts s to most characters.
func clip(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}
