package rules

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/arch"
)

func TestFindingOf_StaysWhenLinesMove(t *testing.T) {
	hits := func(shift int) []Hit {
		return []Hit{
			{Kind: "dropped_error", Line: 9 + shift, Symbol: "load", Subject: "os.ReadFile", Note: "the second"},
			{Kind: "dropped_error", Line: 4 + shift, Symbol: "load", Subject: "os.ReadFile", Note: "the first"},
			{Kind: "dropped_error", Line: 5 + shift, Symbol: "save", Subject: "os.ReadFile"},
		}
	}
	first, moved := FindingsOf("errors.swallowed", "a.go", hits(0)), FindingsOf("errors.swallowed", "a.go", hits(100))
	seen := map[string]bool{}
	for i, f := range first {
		if f.ID != moved[i].ID {
			t.Errorf("%s became %s when its line moved", f.ID, moved[i].ID)
		}
		if seen[f.ID] {
			t.Errorf("two places have the id %s", f.ID)
		}
		seen[f.ID] = true
	}
	if first[0].Note != "the first" || first[2].Places[0] != (arch.Place{File: "a.go", Line: 9}) {
		t.Errorf("not in the order of the lines: %+v", first)
	}
	if one := FindingOf("errors.swallowed", "a.go", 1, hits(0)[0]); one.ID != first[0].ID {
		t.Errorf("the first of its like is %s, and by itself %s", first[0].ID, one.ID)
	}
	if other := FindingsOf("errors.swallowed", "b.go", hits(0)); other[0].ID == first[0].ID {
		t.Error("the same id in another file")
	}
}

func TestFindingOf_SaysHowSureItIs(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		name, sub                   string
		hit                         Hit
		criterion, certainty, level string
	}{
		{"a fact by the catalogue", "tests.disabled", Hit{}, "tests", "fact", "problem"},
		{"a suspicion by the catalogue", "tests.empty", Hit{}, "tests", "suspicion", "hint"},
		{"a fact by the hit", "security.secrets", Hit{Fact: &yes, Grave: true}, "security", "fact", "problem"},
		{"a suspicion by the hit", "build.missing", Hit{Fact: &no}, "build", "suspicion", "hint"},
		{"for a person to look at", "contracts.missing", Hit{ByHand: true}, "contracts", "fact", "hint"},
		{"under the name it had", "clean.heavy", Hit{}, "logic", "fact", "problem"},
	} {
		f := FindingOf(c.sub, "a.go", 1, c.hit)
		if f.Sub != c.sub || f.Criterion != c.criterion || f.Certainty != c.certainty || f.Level != c.level || f.Grave != c.hit.Grave || f.ByHand != c.hit.ByHand {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
	if n := utf8.RuneCountInString(FindingOf("tests.empty", "a.go", 1, Hit{Note: strings.Repeat("ж", 300)}).Note); n != 200 {
		t.Errorf("a note of %d characters", n)
	}
}
