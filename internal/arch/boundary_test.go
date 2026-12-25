package arch

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func crossedPairs(g Graph, deny ...Boundary) []string {
	var out []string
	for _, f := range ofKind(Analyze(g, Rules{Deny: deny}), KindBoundary) {
		out = append(out, f.Subject)
	}
	return out
}

func TestBoundary_FiresAndStaysSilent(t *testing.T) {
	g := graph("web/a>store/b", "store/b>web/a", "webapp/a>store/b", "web>web/x", "web/a>storefront/x", "web>store")
	why := Boundary{From: "web", To: "store", Why: "only through core"}
	expect(t, "pairs", crossedPairs(g, why), []string{"web → store", "web/a → store/b"})
	expect(t, "a slash at the end", crossedPairs(g, Boundary{From: "web/", To: "store/"}), []string{"web → store", "web/a → store/b"})
	expect(t, "no rule", crossedPairs(g), nil)

	g.Deps = append(g.Deps, Dep{From: "web/a", To: "store/b", At: Place{File: "web/a", Line: 7}})
	fs := ofKind(Analyze(g, Rules{Deny: []Boundary{why}}), KindBoundary)
	if len(fs) != 2 {
		t.Fatalf("%+v", fs)
	}
	f := fs[1]
	want := Finding{
		ID: FindingID(KindBoundary, "web/a", "store/b"), Criterion: CriterionArch, Kind: KindBoundary, Level: LevelProblem,
		Subject: "web/a → store/b", Units: []string{"web/a", "store/b"}, Places: []Place{{"web/a", 1}, {"web/a", 7}},
		Boundary: &why, Cut: []Dep{dep("web/a", "store/b"), g.Deps[len(g.Deps)-1]},
	}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("got  %+v\nwant %+v", f, want)
	}
}

func TestBoundary_NestedFolderTakesTheLongestPath(t *testing.T) {
	g := graph("app/x>app/private/y", "app/private/y>app/private/z", "app/private/y>app/x")
	inner := Boundary{From: "app", To: "app/private"}
	expect(t, "into the inner one", crossedPairs(g, inner), []string{"app/x → app/private/y"})
	expect(t, "out of it", crossedPairs(g, Boundary{From: "app/private", To: "app"}), []string{"app/private/y → app/x"})

	// A second boundary for a folder inside takes nothing from the first.
	outer, own := Boundary{From: "web", To: "store"}, Boundary{From: "web/admin", To: "mail"}
	expect(t, "a folder with a boundary of its own", crossedPairs(graph("web/admin/a>store/b"), outer, own), []string{"web/admin/a → store/b"})
	closest := Boundary{From: "web/admin", To: "store", Why: "closest"}
	for _, deny := range [][]Boundary{{outer, closest}, {closest, outer}} {
		if b, ok := Crossed("web/admin/a", "store/b", deny); !ok || b != closest {
			t.Errorf("%+v, %v", b, ok)
		}
	}
}

func TestBoundary_TestImportsAreSilentTypesAreNot(t *testing.T) {
	deny := Boundary{From: "web", To: "store"}
	for name, c := range map[string]struct {
		change func(*Dep)
		found  int
	}{
		"plain": {func(*Dep) {}, 1}, "types": {func(d *Dep) { d.TypeOnly = true }, 1}, "lazy": {func(d *Dep) { d.Lazy = true }, 1}, "test": {func(d *Dep) { d.Test = true }, 0},
	} {
		g := graph("web/a>store/b")
		c.change(&g.Deps[0])
		if got := crossedPairs(g, deny); len(got) != c.found {
			t.Errorf("%s: %v", name, got)
		}
		if got := NewCrossings(nil, g.Deps, []Boundary{deny}); len(got) != c.found {
			t.Errorf("%s: new %v", name, got)
		}
	}
}

func TestBoundary_IDAndReason(t *testing.T) {
	b := Boundary{From: "web", To: "store", Why: "a"}
	if b.ID() != (Boundary{From: "web/", To: "store", Why: "b"}).ID() {
		t.Error("the reason or a slash made another boundary of it")
	}
	if b.ID() == (Boundary{From: "store", To: "web"}).ID() {
		t.Error("the way back is the same boundary")
	}
	b.Why = "  only\r\n through\u2028core\x1b[0m \u202e" + strings.Repeat("ы", 300)
	got := b.Reason()
	if !strings.HasPrefix(got, "only through core [0m ыы") || len([]rune(got)) != 200 || !strings.HasSuffix(got, "…") {
		t.Errorf("%q, %d", got, len([]rune(got)))
	}
}

func TestNewCrossings_PairOfUnits(t *testing.T) {
	deny := []Boundary{{From: "web", To: "store"}}
	at := func(from, to string, line int) Dep {
		return Dep{From: from, To: to, At: Place{File: from + "/f.go", Line: line}}
	}
	before := []Dep{at("web/a", "store/b", 3)}
	say := func(cs []Crossing) (out []string) {
		for _, c := range cs {
			if c.Boundary != deny[0] {
				t.Errorf("%+v", c)
			}
			out = append(out, fmt.Sprintf("%s>%s:%d", c.Dep.From, c.Dep.To, c.Dep.At.Line))
		}
		return out
	}
	expect(t, "moved and repeated", say(NewCrossings(before, []Dep{at("web/a", "store/b", 9), at("web/a", "store/b", 10)}, deny)), nil)
	expect(t, "other units", say(NewCrossings(before, []Dep{at("web/c", "store/b", 4), at("web/a", "store/d", 8), at("web/a", "store/b", 3), at("web/a", "core", 1)}, deny)),
		[]string{"web/a>store/d:8", "web/c>store/b:4"})
	// A test may cross. Its import does not open the way for the others.
	test := at("web/a", "store/b", 3)
	test.Test = true
	expect(t, "only a test had it", say(NewCrossings([]Dep{test}, before, deny)), []string{"web/a>store/b:3"})
}

// check is what a check does with its findings and the baseline.
func check(g Graph, b Baseline, deny ...Boundary) ([]string, Baseline) {
	fs := Analyze(g, Rules{Deny: deny})
	b, _ = b.MeetBoundaries(fs, deny)
	Compare(fs, b)
	return statuses(fs), b
}

func TestBaseline_RuleSeenFirstMakesItsFindingsKnown(t *testing.T) {
	web, mail := Boundary{From: "web", To: "store"}, Boundary{From: "mail", To: "store"}
	g := graph("web/a>store/b", "mail/a>store/b")
	got, b := check(g, Baseline{}, web)
	expect(t, "seen first", got, []string{StatusKnown})
	g.Deps = append(g.Deps, dep("web/c", "store/b"))
	got, b = check(g, b, web)
	expect(t, "added after", got, []string{StatusKnown, StatusNew})
	// Another boundary is met for the first time; the first one is not.
	got, b = check(g, b, web, mail)
	expect(t, "a second boundary", got, []string{StatusKnown, StatusKnown, StatusNew})
	// It goes, and when it comes back it is met again.
	_, b = check(g, b, mail)
	expect(t, "the list", b.Boundaries, []string{mail.ID()})
	got, _ = check(g, b, web, mail)
	expect(t, "it came back", got, []string{StatusKnown, StatusKnown, StatusKnown})
}

// A narrower boundary drawn over one that was met does not make old what came
// in between.
func TestBaseline_AnOverlappingBoundaryHidesNothingNew(t *testing.T) {
	outer, inner := Boundary{From: "web", To: "store"}, Boundary{From: "web/admin", To: "store"}
	_, b := check(graph("web/a>store/b"), Baseline{}, outer)
	g := graph("web/a>store/b", "web/admin/x>store/b")
	for _, deny := range [][]Boundary{{outer}, {outer, inner}, {inner, outer}, {outer}} {
		var got []string
		got, b = check(g, b, deny...)
		expect(t, "statuses", got, []string{StatusKnown, StatusNew})
	}
}

func TestBaseline_MeetKeepsWhatWasAccepted(t *testing.T) {
	deny := Boundary{From: "web", To: "store"}
	fs := Analyze(graph("web/a>store/b"), Rules{Deny: []Boundary{deny}})
	was := Baseline{Checks: map[string]int{"arch.bounds": 1}, Findings: []Known{{ID: fs[0].ID, Kind: KindBoundary, Accepted: "for now"}}}
	b, changed := was.MeetBoundaries(fs, []Boundary{deny, deny})
	if !changed || !reflect.DeepEqual(b.Findings, was.Findings) || len(b.Checks) != 1 || len(b.Boundaries) != 1 || was.Boundaries != nil {
		t.Errorf("%v %+v", changed, b)
	}
	if _, changed = b.MeetBoundaries(fs, []Boundary{deny}); changed {
		t.Error("nothing changed")
	}
	if made := BaselineOf(fs, b); !reflect.DeepEqual(made.Boundaries, b.Boundaries) {
		t.Errorf("%+v", made)
	}
}

func TestBaseline_OldFileWithoutBoundariesLoads(t *testing.T) {
	var b Baseline
	if err := json.Unmarshal([]byte(`{"findings": [{"id": "hub:x", "kind": "hub", "subject": "core"}]}`), &b); err != nil {
		t.Fatal(err)
	}
	got, met := check(graph("web/a>store/b"), b, Boundary{From: "web", To: "store"})
	expect(t, "statuses", got, []string{StatusKnown})
	if len(met.Findings) != 2 {
		t.Errorf("%+v", met.Findings)
	}
	again, _ := json.Marshal(b)
	if s := string(again); strings.Contains(s, "boundaries") {
		t.Errorf("a project without boundaries got %s", s)
	}
}

// Such a baseline was never checked for boundaries, though it was for all else
// that this package finds.
func TestCompareWithin_OldBaselineKnewNoBoundaries(t *testing.T) {
	deny := Boundary{From: "web", To: "store"}
	ran := Ran{Revs: map[string]int{"arch.bounds": 1, "arch.hubs": 1}}
	now := func() []Finding { return Analyze(graph("web/a>store/b"), Rules{Deny: []Boundary{deny}}) }
	old := now()
	CompareWithin(old, Baseline{}, ran)
	expect(t, "never checked", statuses(old), []string{StatusKnown})
	seen := now()
	CompareWithin(seen, Baseline{Boundaries: []string{deny.ID()}}, ran)
	expect(t, "checked, and not there then", statuses(seen), []string{StatusNew})
}
