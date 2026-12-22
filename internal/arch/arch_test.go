package arch

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func dep(from, to string) Dep {
	return Dep{From: from, To: to, At: Place{File: from, Line: 1}}
}

// graph makes a graph of units from "a>b" pairs.
func graph(pairs ...string) Graph {
	g := Graph{}
	seen := map[string]bool{}
	for _, p := range pairs {
		from, to, _ := strings.Cut(p, ">")
		for _, u := range []string{from, to} {
			if u != "" && !seen[u] {
				seen[u] = true
				g.Units = append(g.Units, Unit{ID: u, Language: "typescript"})
			}
		}
		if to != "" {
			g.Deps = append(g.Deps, dep(from, to))
		}
	}
	return g
}

func ofKind(fs []Finding, kind string) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}

func TestCycle_NamesItsMembersTheShortestCircleAndTheCut(t *testing.T) {
	g := graph("a>b", "b>c", "c>a", "c>d", "d>c", "x>a")
	got := ofKind(Analyze(g, Rules{}), KindCycle)
	if len(got) != 1 {
		t.Fatalf("cycles = %d, want 1: %+v", len(got), got)
	}
	f := got[0]
	if want := []string{"a", "b", "c", "d"}; !reflect.DeepEqual(f.Units, want) {
		t.Errorf("units = %v, want %v", f.Units, want)
	}
	if want := []string{"c", "d", "c"}; !reflect.DeepEqual(f.Circle, want) {
		t.Errorf("circle = %v, want %v", f.Circle, want)
	}
	if len(f.Cut) != 2 {
		t.Errorf("cut = %v, want two dependencies", f.Cut)
	}
	if left := cyclesAfter(g, f.Cut); left != 0 {
		t.Errorf("%d cycles left after the cut", left)
	}
}

func cyclesAfter(g Graph, cut []Dep) int {
	gone := map[[2]string]bool{}
	for _, d := range cut {
		gone[[2]string{d.From, d.To}] = true
	}
	rest := g
	rest.Deps = nil
	for _, d := range g.Deps {
		if !gone[[2]string{d.From, d.To}] {
			rest.Deps = append(rest.Deps, d)
		}
	}
	return len(ofKind(Analyze(rest, Rules{}), KindCycle))
}

// The cut takes the side with fewer imports to change.
func TestCycle_CutsTheCheaperSide(t *testing.T) {
	g := graph("a>b", "b>a")
	g.Deps = append(g.Deps, dep("a", "b"), dep("a", "b"))
	f := ofKind(Analyze(g, Rules{}), KindCycle)[0]
	if len(f.Cut) != 1 || f.Cut[0].From != "b" {
		t.Fatalf("cut = %v, want b>a", f.Cut)
	}
}

func TestCycle_TypeOnlyLazyAndTestImportsMakeNone(t *testing.T) {
	for name, change := range map[string]func(*Dep){
		"type only": func(d *Dep) { d.TypeOnly = true },
		"lazy":      func(d *Dep) { d.Lazy = true },
		"test":      func(d *Dep) { d.Test = true },
	} {
		g := graph("a>b", "b>a")
		change(&g.Deps[1])
		if got := ofKind(Analyze(g, Rules{}), KindCycle); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestCycle_AFileThatImportsItselfIsNone(t *testing.T) {
	if got := ofKind(Analyze(graph("a>a"), Rules{}), KindCycle); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

// A long chain must not exhaust the stack, and a big knot must end.
func TestCycle_BigGraphs(t *testing.T) {
	var pairs []string
	for i := range 20000 {
		pairs = append(pairs, fmt.Sprintf("n%05d>n%05d", i, (i+1)%20000))
	}
	got := ofKind(Analyze(graph(pairs...), Rules{}), KindCycle)
	if len(got) != 1 || len(got[0].Cut) != 1 {
		t.Fatalf("one ring of 20000: %d findings", len(got))
	}
	pairs = nil
	for i := range 300 {
		for _, j := range []int{1, 7, 31, 113} {
			pairs = append(pairs, fmt.Sprintf("k%03d>k%03d", i, (i*j+j)%300))
		}
	}
	g := graph(pairs...)
	f := ofKind(Analyze(g, Rules{}), KindCycle)
	if len(f) == 0 {
		t.Fatal("no knot")
	}
	var cut []Dep
	for _, c := range f {
		cut = append(cut, c.Cut...)
	}
	if left := cyclesAfter(g, cut); left != 0 {
		t.Errorf("%d cycles left after the cut", left)
	}
}

func star(centre string, in, out int) []string {
	var p []string
	for i := range in {
		p = append(p, fmt.Sprintf("in%02d>%s", i, centre))
	}
	for i := range out {
		p = append(p, fmt.Sprintf("%s>out%02d", centre, i))
	}
	return p
}

func TestHub_ManyBothWaysIsAProblemOneWayIsNot(t *testing.T) {
	if got := ofKind(Analyze(graph(star("core", 14, 25)...), Rules{}), KindHub); len(got) != 1 || got[0].Units[0] != "core" || got[0].In != 14 || got[0].Out != 25 {
		t.Errorf("both ways: %+v", got)
	}
	door := graph(star("core/index.ts", 14, 25)...)
	for i := range door.Units {
		door.Units[i].Door = door.Units[i].ID == "core/index.ts"
	}
	if got := ofKind(Analyze(door, Rules{}), KindHub); len(got) != 0 {
		t.Errorf("a folder's door: %+v", got)
	}
	// Everything leaves it and hardly anything comes: the place that puts the
	// program together.
	if got := ofKind(Analyze(graph(star("app", 1, 40)...), Rules{}), KindHub); len(got) != 0 {
		t.Errorf("composition root: %+v", got)
	}
	// Everything comes and nothing leaves: a base package.
	if got := ofKind(Analyze(graph(star("base", 40, 1)...), Rules{}), KindHub); len(got) != 0 {
		t.Errorf("base: %+v", got)
	}
}

func TestHeavyFunction(t *testing.T) {
	g := Graph{Funcs: []Func{
		{Name: "Core.SessionMessage", At: Place{"internal/core/a.go", 10}, Lines: 349, Complexity: 38},
		{Name: "table", At: Place{"internal/core/b.go", 1}, Lines: 400, Complexity: 1},
		{Name: "small", At: Place{"internal/core/b.go", 1}, Lines: 20, Complexity: 5},
		{Name: "TestAll", At: Place{"internal/core/b_test.go", 1}, Lines: 400, Complexity: 60, Test: true},
		{Name: "gen", At: Place{"x.pb.go", 1}, Lines: 400, Complexity: 60, Generated: true},
	}}
	got := ofKind(Analyze(g, Rules{}), KindHeavy)
	if len(got) != 1 || got[0].Subject != "Core.SessionMessage" || got[0].Places[0].Line != 10 {
		t.Fatalf("%+v", got)
	}
}

func TestLayers_ADependencyAgainstTheAcceptedOrder(t *testing.T) {
	g := graph("internal/cli>internal/core", "internal/core>patch/ops", "patch/ops>internal/core", "other>internal/cli")
	r := Rules{Layers: []string{"internal/cli", "internal/core", "patch"}}
	got := ofKind(Analyze(g, r), KindLayer)
	if len(got) != 1 || got[0].Cut[0].From != "patch/ops" {
		t.Fatalf("%+v", got)
	}
}

func TestIDs_StayWhenLinesMoveAndOrderChanges(t *testing.T) {
	g := graph("a>b", "b>c", "c>a")
	first := Analyze(g, Rules{})
	h := graph("c>a", "a>b", "b>c")
	for i := range h.Deps {
		h.Deps[i].At.Line = 77
	}
	second := Analyze(h, Rules{})
	if first[0].ID != second[0].ID || first[0].ID == "" {
		t.Fatalf("%q, then %q", first[0].ID, second[0].ID)
	}
}

func TestCompare_NewKnownAndGone(t *testing.T) {
	was := Baseline{Findings: []Known{
		{ID: "heavy:x", Kind: KindHeavy},
		{ID: "heavy:gone", Kind: KindHeavy},
		{ID: "heavy:ok", Kind: KindHeavy, Accepted: "generated by hand"},
		{ID: "cycle:old", Kind: KindCycle, Units: []string{"a", "b", "c"}},
	}}
	now := []Finding{
		{ID: "heavy:x", Kind: KindHeavy},
		{ID: "heavy:y", Kind: KindHeavy},
		{ID: "heavy:ok", Kind: KindHeavy},
		{ID: "cycle:smaller", Kind: KindCycle, Units: []string{"a", "b"}},
		{ID: "cycle:grown", Kind: KindCycle, Units: []string{"a", "b", "c", "d"}},
	}
	gone := Compare(now, was)
	want := []string{StatusKnown, StatusNew, StatusAccepted, StatusKnown, StatusNew}
	for i, f := range now {
		if f.Status != want[i] {
			t.Errorf("%s: %s, want %s", f.ID, f.Status, want[i])
		}
	}
	if len(gone) != 1 || gone[0].ID != "heavy:gone" {
		t.Errorf("gone = %+v", gone)
	}
}

func TestCoverage_CannotJudgeBelowTheFloor(t *testing.T) {
	c := Coverage{"typescript": {Linked: 2, Unresolved: 3760}, "go": {Linked: 900, External: 5000}}
	if c.Enough("typescript") {
		t.Error("2 of 3762 is enough")
	}
	if !c.Enough("go") {
		t.Error("go is not enough")
	}
	if got := c["typescript"].Share(); got > 0.01 {
		t.Errorf("share = %v", got)
	}
	if got := (Links{External: 4}).Share(); got != 1 {
		t.Errorf("a language with only outside imports: %v", got)
	}
}
