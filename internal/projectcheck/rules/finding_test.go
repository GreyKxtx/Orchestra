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

// The ids package arch gives these today, literally: under them people's
// decisions are kept.
func TestFindingOf_TheKindsThatWereKeepTheirIDs(t *testing.T) {
	for _, c := range []struct {
		sub string
		n   int
		hit Hit
		id  string
	}{
		{"clean.heavy", 1, Hit{Kind: arch.KindHeavy, Subject: "f"}, "heavy_func:fdde6bd1a076"},
		{"clean.heavy", 1, Hit{Kind: arch.KindHeavy, Subject: "f", Symbol: "f"}, "heavy_func:fdde6bd1a076"},
		{"clean.heavy", 2, Hit{Kind: arch.KindHeavy, Subject: "f"}, "heavy_func:f62b767c6881"},
		{"arch.hubs", 1, Hit{Kind: arch.KindHub, Subject: "core"}, "hub:7ed103b22046"},
		{"arch.layers", 1, Hit{Kind: arch.KindLayer, Subject: "low → high"}, "layer_break:aae53095c0ce"},
		{"arch.bounds", 1, Hit{Kind: arch.KindBoundary, Subject: "web → store"}, arch.FindingID(arch.KindBoundary, "web", "store")},
		{"arch.cycles", 1, Hit{Kind: arch.KindCycle, Subject: "a → b → c"}, "cycle:7480420917b6"},
	} {
		if got := FindingOf(c.sub, "a/a.go", c.n, c.hit).ID; got != c.id {
			t.Errorf("%s, %q: %s, want %s", c.sub, c.hit.Subject, got, c.id)
		}
	}
	// The symbol is no part of the first id, so it must not hide the second.
	two := FindingsOf("clean.heavy", "a/a.go", []Hit{{Kind: arch.KindHeavy, Subject: "f", Symbol: "x"}, {Kind: arch.KindHeavy, Subject: "f", Symbol: "y"}})
	if two[1].ID != "heavy_func:f62b767c6881" {
		t.Errorf("the second of a name: %s", two[1].ID)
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
		{"for a person to look at", "contracts.missing", Hit{ByHand: true}, "contracts", "suspicion", "hint"},
		{"a fact for a person to look at", "contracts.unused", Hit{ByHand: true, Fact: &yes}, "contracts", "fact", "hint"},
		{"under the name and the level it had", "clean.heavy", Hit{Kind: arch.KindHeavy}, "logic", "fact", "hint"},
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
