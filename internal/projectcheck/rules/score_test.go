package rules

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

// lineOf is a line that went as o says.
func lineOf(id string, o Outcome) Result {
	s, ok := SubOf(id)
	if !ok {
		panic(id)
	}
	if o.State == "" {
		o.State = StateDone
	}
	return Result{Sub: s, Outcome: o, Rev: 1}
}

func found(findings ...arch.Finding) Outcome { return Outcome{Findings: findings} }

func fact() arch.Finding {
	return arch.Finding{Kind: "x", Certainty: arch.CertaintyFact, Level: arch.LevelProblem}
}
func suspicion() arch.Finding {
	return arch.Finding{Kind: "x", Certainty: arch.CertaintySuspicion, Level: arch.LevelHint}
}
func grave(f arch.Finding) arch.Finding     { f.Grave = true; return f }
func accepted(f arch.Finding) arch.Finding  { f.Status = arch.StatusAccepted; return f }
func confirmed(f arch.Finding) arch.Finding { f.Confirmed = true; return f }
func byHand(f arch.Finding) arch.Finding    { f.ByHand = true; return f }
func many(n int, f arch.Finding) (out []arch.Finding) {
	for range n {
		out = append(out, f)
	}
	return out
}

func said(x *float64) string {
	if x == nil {
		return "none"
	}
	return fmt.Sprint(*x)
}

// marked are the mark and the capping line of a category, of a small project.
func marked(t *testing.T, name string, results ...Result) string {
	t.Helper()
	for _, c := range Score(results, 100).Categories {
		if c.Name == name {
			return said(c.Score) + " " + c.Capped
		}
	}
	return "no category"
}

func expectMark(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestScore_TenByOneCheckOfFiveSaysOneOfFive(t *testing.T) {
	m := Score([]Result{
		lineOf("tests.present", Outcome{State: StateNotBuilt}), lineOf("tests.pass", Outcome{State: StateNotBuilt}),
		lineOf("tests.coverage", Outcome{State: StateNotBuilt}), lineOf("tests.disabled", Outcome{}), lineOf("tests.empty", Outcome{State: StateNotBuilt}),
	}, 100)
	if len(m.Categories) != 1 {
		t.Fatalf("%+v", m)
	}
	c := m.Categories[0]
	if c.Name != "tests" || said(c.Score) != "10" || c.Checked != 1 || c.Of != 5 || c.Partial || c.State != MarkGood || len(c.Subs) != 5 {
		t.Errorf("%+v", c)
	}
	if said(m.Total) != "10" || m.Checked != 1 || m.SubsChecked != 1 || m.SubsOf != 5 || said(m.Quality) != "10" || m.Fill != nil {
		t.Errorf("%+v", m)
	}
}

func TestScore_DoesNotCompileIsZero(t *testing.T) {
	missing := lineOf("build.missing", Outcome{})
	expectMark(t, "broken", marked(t, "build", lineOf("build.compiles", found(grave(fact()))), missing), "0 build.compiles")
	expectMark(t, "sound", marked(t, "build", lineOf("build.compiles", Outcome{}), missing), "10 ")
}

func TestScore_FailingTestsAreAtMostFour(t *testing.T) {
	good := []Result{lineOf("tests.disabled", Outcome{}), lineOf("tests.empty", Outcome{})}
	expectMark(t, "one fails", marked(t, "tests", append(good, lineOf("tests.pass", found(grave(fact()))))...), "4 tests.pass")
	// Below the cap by itself, it is not the cap that lowers it.
	expectMark(t, "all fail", marked(t, "tests", lineOf("tests.pass", found(many(4, grave(fact()))...))), "0 ")
	// Elsewhere a grave finding has its price and no cap.
	expectMark(t, "in another category", marked(t, "clean", lineOf("clean.stubs", found(grave(fact())))), "7 ")
}

func TestScore_AKnownKeyCapsUntilItIsAccepted(t *testing.T) {
	expectMark(t, "a key", marked(t, "security", lineOf("security.secrets", found(grave(fact())))), "4 security.secrets")
	expectMark(t, "accepted", marked(t, "security", lineOf("security.secrets", found(accepted(grave(fact()))))), "10 ")
	expectMark(t, "a hole in a library", marked(t, "deps", lineOf("deps.vulnerable", found(grave(fact())))), "4 deps.vulnerable")
}

func TestScore_ASuspicionCapsOnlyWhenConfirmed(t *testing.T) {
	path := grave(suspicion())
	expectMark(t, "a suspicion", marked(t, "security", lineOf("security.tainted_path", found(path))), "7 ")
	expectMark(t, "confirmed", marked(t, "security", lineOf("security.tainted_path", found(confirmed(path)))), "4 security.tainted_path")
	expectMark(t, "confirmed and accepted", marked(t, "security", lineOf("security.tainted_path", found(accepted(confirmed(path))))), "10 ")
	expectMark(t, "by hand", marked(t, "security", lineOf("security.tainted_path", found(byHand(confirmed(path))))), "4 security.tainted_path")
}

// What a person was asked and confirmed is a problem and a fact like any
// other.
func TestScore_ConfirmedByHandCounts(t *testing.T) {
	f := confirmed(byHand(suspicion()))
	m := Score([]Result{lineOf("contracts.fields", found(f, byHand(suspicion())))}, 100)
	c := m.Categories[0]
	if s := c.Subs[0]; said(c.Score) != "9" || c.State != MarkProblems || s.Problems != 1 || s.Hints != 0 || s.ByHand != 1 || c.Problems != 1 {
		t.Errorf("%+v", c)
	}
	expectMark(t, "accepted since", marked(t, "contracts", lineOf("contracts.fields", found(accepted(f)))), "10 ")
}

// A line that found only what a person has to look at does not know yet how
// good it is.
func TestScore_OnlyByHandIsNoMark(t *testing.T) {
	open := lineOf("contracts.fields", found(byHand(suspicion()), byHand(fact()), accepted(fact())))
	m := Score([]Result{open}, 100)
	c := m.Categories[0]
	if c.Score != nil || c.State != MarkUnchecked || c.Checked != 0 || c.Of != 1 || c.Subs[0].Quality != nil || c.Subs[0].ByHand != 2 || c.Subs[0].Accepted != 1 || m.Total != nil || m.Quality != nil {
		t.Errorf("%+v", m)
	}
	expectMark(t, "beside another line", marked(t, "contracts", open, lineOf("contracts.unused", found(suspicion()))), "9.7 ")
	expectMark(t, "with one that is open", marked(t, "contracts", lineOf("contracts.fields", found(byHand(fact()), suspicion()))), "9.7 ")
	expectMark(t, "all accepted", marked(t, "contracts", lineOf("contracts.fields", found(accepted(byHand(fact()))))), "10 ")
	// What fills has its share all the same.
	expectMark(t, "a share", marked(t, "tests", lineOf("tests.present", Outcome{Have: 1, Of: 2, Findings: []arch.Finding{byHand(suspicion())}})), "5 ")
}

// What a client calls and nothing is seen to answer is no part of any mark,
// whatever a person says of it.
func TestScore_MissingContractsMoveNoMark(t *testing.T) {
	others := []Result{
		lineOf("contracts.unused", found(suspicion(), suspicion())), lineOf("tests.disabled", found(fact())),
		lineOf("tests.present", Outcome{Have: 1, Of: 2}),
	}
	// Without the lines themselves, which say what they found.
	marks := func(results []Result) string {
		m := Score(results, 100)
		for i := range m.Categories {
			m.Categories[i].Subs = nil
		}
		out := fmt.Sprint(said(m.Total), said(m.Fill), said(m.Quality), m.Checked, m.SubsChecked, m.SubsOf)
		for _, c := range m.Categories {
			score := said(c.Score)
			c.Score = nil
			out += fmt.Sprintf(" %s %+v", score, c)
		}
		return out
	}
	want := marks(others)
	person := byHand(suspicion())
	for name, o := range map[string]Outcome{
		"an empty list":        {},
		"a list":               found(person, person, person),
		"a confirmed one":      found(confirmed(person), person),
		"a grave one":          found(confirmed(grave(person))),
		"one accepted":         found(accepted(person)),
		"in part":              {Partial: "could not look at old.py", Findings: []arch.Finding{confirmed(person)}},
		"not to the end":       {State: StateNotRun, Why: "it took too long"},
		"nothing, with a note": {Note: "3 addresses are known only while the program runs"},
	} {
		if got := marks(append(append([]Result{}, others...), lineOf("contracts.missing", o))); got != want {
			t.Errorf("%s:\n%s\nwithout it:\n%s", name, got, want)
		}
	}
	// Alone in its category it gives that none.
	if m := Score([]Result{lineOf("contracts.missing", found(person))}, 100); m.Total != nil || m.Quality != nil || m.SubsOf != 0 || m.Categories[0].Score != nil || m.Categories[0].Subs[0].ByHand != 1 {
		t.Errorf("%+v", m)
	}
}

func TestScore_SuspicionsTakeAtMostThree(t *testing.T) {
	expectMark(t, "one", marked(t, "errors", lineOf("errors.unclosed", found(suspicion()))), "9.7 ")
	expectMark(t, "fifty", marked(t, "errors", lineOf("errors.unclosed", found(many(50, suspicion())...))), "7 ")
	expectMark(t, "fifty and grave ones", marked(t, "errors", lineOf("errors.unclosed", found(append(many(50, suspicion()), many(5, grave(suspicion()))...)...))), "7 ")
	expectMark(t, "fifty and two facts", marked(t, "errors", lineOf("errors.unclosed", found(append(many(50, suspicion()), fact(), fact())...))), "5 ")
	// Confirmed, it is a fact.
	expectMark(t, "four confirmed", marked(t, "errors", lineOf("errors.unclosed", found(many(4, confirmed(suspicion()))...))), "6 ")
}

func TestScore_SizeSoftensOrdinaryFindingsAndNotGraveOnes(t *testing.T) {
	of := func(lines int, fs ...arch.Finding) string {
		return said(Score([]Result{lineOf("clean.clones", found(fs...))}, lines).Total)
	}
	expectMark(t, "4 in a small one", of(100, many(4, fact())...), "6")
	expectMark(t, "4 in ten thousand lines", of(10_000, many(4, fact())...), "6")
	expectMark(t, "4 in forty thousand", of(40_000, many(4, fact())...), "9")
	expectMark(t, "a grave one in forty thousand", of(40_000, grave(fact())), "7")
	expectMark(t, "suspicions in forty thousand", of(40_000, many(20, suspicion())...), "8.5")
}

func TestScore_PricesOfTheFirstStage(t *testing.T) {
	of := func(sub, kind, certainty string) string {
		return said(Score([]Result{lineOf(sub, found(arch.Finding{Kind: kind, Certainty: certainty}))}, 100).Total)
	}
	expectMark(t, "a cycle", of("arch.cycles", arch.KindCycle, arch.CertaintyFact), "8.5")
	expectMark(t, "a layer", of("arch.layers", arch.KindLayer, arch.CertaintyFact), "8.5")
	expectMark(t, "a hub", of("arch.hubs", arch.KindHub, arch.CertaintySuspicion), "9.8")
	expectMark(t, "a heavy function", of("clean.heavy", arch.KindHeavy, arch.CertaintyFact), "9.9")
	// One that does not say is what its line is.
	expectMark(t, "in a line of facts", of("clean.clones", "x", ""), "9")
	expectMark(t, "in a line of suspicions", of("clean.stubs", "x", ""), "9.7")
}

func TestScore_NotBuiltDoesNotCapAndNotRunDoes(t *testing.T) {
	done := lineOf("security.secrets", Outcome{})
	for state, want := range map[State]string{
		StateNotBuilt: "10 ", StateNotApplicable: "10 ", StateDone: "10 ",
		StateNotRun: "8 security.access", StateNoConsent: "8 security.access", StateNoNetwork: "8 security.access",
		StateUnsupported: "8 security.access", StateFailed: "8 security.access", StateStale: "8 security.access",
	} {
		expectMark(t, string(state), marked(t, "security", done, lineOf("security.access", Outcome{State: state})), want)
	}
	expectMark(t, "in part", marked(t, "security", lineOf("security.secrets", Outcome{Partial: "x"})), "8 security.secrets")
	expectMark(t, "in part, and lower by itself", marked(t, "clean", lineOf("clean.clones", Outcome{Partial: "x", Findings: many(4, fact())})), "6 ")
	// What is for information takes nothing off, however it went.
	expectMark(t, "a line for information", marked(t, "security", done, lineOf("security.outbound", Outcome{State: StateFailed})), "10 ")
	// The lower of two caps is the one that is named.
	expectMark(t, "both caps", marked(t, "tests", lineOf("tests.coverage", Outcome{State: StateNotRun}), lineOf("tests.disabled", Outcome{}),
		lineOf("tests.empty", Outcome{}), lineOf("tests.pass", found(grave(fact())))), "4 tests.pass")
}

func TestScore_NotApplicableIsNotInTheCount(t *testing.T) {
	m := Score([]Result{
		lineOf("security.secrets", Outcome{}), lineOf("security.access", Outcome{State: StateNotApplicable}),
		lineOf("security.outbound", Outcome{}), lineOf("security.settings", Outcome{State: StateNotBuilt}),
		lineOf("db.keys", Outcome{State: StateNotApplicable}),
		// Nothing there to have a share of.
		lineOf("docs.packages", Outcome{}),
	}, 100)
	if len(m.Categories) != 1 || m.Categories[0].Checked != 1 || m.Categories[0].Of != 2 || len(m.Categories[0].Subs) != 3 || m.SubsOf != 2 {
		t.Errorf("%+v", m)
	}
}

func TestScore_AcceptedAndByHandCostNothing(t *testing.T) {
	byHand := fact()
	byHand.ByHand, byHand.Status = true, arch.StatusNew
	fresh, hint := fact(), suspicion()
	fresh.Status, hint.Status = arch.StatusNew, arch.StatusKnown
	m := Score([]Result{lineOf("clean.clones", found(accepted(fact()), byHand, fresh, hint, confirmed(suspicion())))}, 100)
	if len(m.Categories) != 1 {
		t.Fatalf("%+v", m)
	}
	c := m.Categories[0]
	want := SubMark{Sub: "clean.clones", State: "done", Kind: "quality", Quality: tenth(7.7), Problems: 2, Hints: 1, New: 1, Accepted: 1, ByHand: 1}
	if !reflect.DeepEqual(c.Subs, []SubMark{want}) {
		t.Errorf("%+v, quality %s\nwant %+v", c.Subs, said(c.Subs[0].Quality), want)
	}
	if c.Problems != 2 || c.Hints != 1 || c.New != 1 || c.State != MarkProblems {
		t.Errorf("%+v", c)
	}
}

func TestScore_NothingCheckedHasNoTotal(t *testing.T) {
	m := Score([]Result{lineOf("tests.pass", Outcome{State: StateNotRun, Why: "w"}), lineOf("deps.unused", Outcome{State: StateNotBuilt})}, 0)
	if m.Total != nil || m.Fill != nil || m.Quality != nil || m.Checked != 0 || m.SubsChecked != 0 || m.SubsOf != 2 || len(m.Categories) != 2 {
		t.Fatalf("%+v", m)
	}
	for _, c := range m.Categories {
		if c.Score != nil || c.State != MarkUnchecked || c.Capped != "" {
			t.Errorf("%+v", c)
		}
	}
	if m := Score(nil, 0); m.Total != nil || len(m.Categories) != 0 {
		t.Errorf("of nothing: %+v", m)
	}
}

// Three numbers: of the categories, of the lines that are a share, and of
// those that are a quality.
func TestScore_MeansOfCategoriesAndOfKinds(t *testing.T) {
	m := Score([]Result{
		lineOf("tests.present", Outcome{Have: 1, Of: 4, Counts: map[string]int{"packages": 4}, Partial: ""}),
		lineOf("tests.disabled", found(fact())),
		lineOf("docs.packages", Outcome{Have: 3, Of: 4}),
		lineOf("deps.unused", Outcome{}),
	}, 100)
	// tests (2.5 + 9) / 2, docs 7.5, deps 10.
	if len(m.Categories) != 3 || said(m.Categories[0].Score) != "5.8" || said(m.Categories[1].Score) != "7.5" || m.Categories[1].State != MarkHints {
		t.Errorf("%+v", m.Categories)
	}
	if said(m.Total) != "7.8" || said(m.Fill) != "50" || said(m.Quality) != "9.5" || m.Checked != 3 {
		t.Errorf("total %s, fill %s, quality %s, %d", said(m.Total), said(m.Fill), said(m.Quality), m.Checked)
	}
	if len(m.Categories) > 0 {
		if s := m.Categories[0].Subs[0]; said(s.Fill) != "25" || s.Quality != nil || s.Counts["packages"] != 4 || s.Kind != "fill" {
			t.Errorf("%+v", s)
		}
	}
}

func TestScore_SaysWhatALineNeeds(t *testing.T) {
	m := Score([]Result{lineOf("deps.vulnerable", Outcome{State: StateNoConsent, Why: "w"}), lineOf("tests.empty", Outcome{State: StateNotBuilt})}, 0)
	if len(m.Categories) != 2 {
		t.Fatalf("%+v", m)
	}
	if s := m.Categories[0].Subs[0]; !reflect.DeepEqual(s.Needs, []string{"run", "net"}) || s.Slip || s.Why != "w" || s.State != "no_consent" {
		t.Errorf("%+v", s)
	}
	if s := m.Categories[1].Subs[0]; s.Needs != nil || !s.Slip {
		t.Errorf("%+v", s)
	}
}

// The scoring changes nothing it is given.
func TestScore_IsPure(t *testing.T) {
	in := []Result{lineOf("clean.clones", found(fact(), suspicion())), lineOf("tests.present", Outcome{Have: 1, Of: 3, Counts: map[string]int{"a": 1}})}
	copied := []Result{lineOf("clean.clones", found(fact(), suspicion())), lineOf("tests.present", Outcome{Have: 1, Of: 3, Counts: map[string]int{"a": 1}})}
	first, second := Score(in, 100), Score(in, 100)
	if !reflect.DeepEqual(in, copied) || !reflect.DeepEqual(first, second) || len(first.Categories) != 2 {
		t.Errorf("%+v\n%+v", first, second)
	}
}

// Nothing counted in an incomplete look is not "nothing there".
func TestScore_NothingCountedInPartIsNotNothingThere(t *testing.T) {
	clean := lineOf("tests.disabled", Outcome{})
	part := lineOf("tests.present", Outcome{Partial: "x.go was not read", Findings: []arch.Finding{suspicion()}})
	if clean.Sub.Kind != KindQuality || part.Sub.Kind != KindFill {
		t.Fatalf("%s, %s", clean.Sub.Kind, part.Sub.Kind)
	}
	m := Score([]Result{clean, part}, 100)
	c := m.Categories[0]
	if said(c.Score) != "8" || c.Capped != "tests.present" || !c.Partial || c.Checked != 1 || c.Of != 2 || len(c.Subs) != 2 || c.Subs[1].Fill != nil || c.Subs[1].Hints != 1 {
		t.Errorf("%+v", c)
	}
	if m.Fill != nil {
		t.Errorf("filled %v", *m.Fill)
	}
}

// What cannot be read by its nature is said beside the mark, and costs nothing.
func TestScore_ANoteCostsNothing(t *testing.T) {
	c := Score([]Result{lineOf("contracts.unused", Outcome{Note: "3 addresses are known only while the program runs"})}, 100).Categories[0]
	if said(c.Score) != "10" || c.Partial || c.Capped != "" || len(c.Subs) != 1 || c.Subs[0].Note != "3 addresses are known only while the program runs" {
		t.Errorf("%+v", c)
	}
}
