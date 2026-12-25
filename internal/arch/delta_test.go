package arch

import (
	"encoding/json"
	"reflect"
	"testing"
)

func statuses(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Status)
	}
	return out
}

func ids(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func knownIDs(ks []Known) []string {
	var out []string
	for _, k := range ks {
		out = append(out, k.ID)
	}
	return out
}

func expect(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

// The ids of what a person has accepted are kept in projects: another name for
// the same finding would bring it back.
func TestFindingID_IsWhatItWas(t *testing.T) {
	g := graph(append(star("core", 14, 25), "a>b", "b>c", "c>a", "low>high")...)
	g.Funcs = []Func{
		{Name: "f", At: Place{"a/a.go", 1}, Lines: 200, Complexity: 40},
		{Name: "f", At: Place{"a/a.go", 300}, Lines: 200, Complexity: 30},
	}
	expect(t, "ids", ids(Analyze(g, Rules{Layers: []string{"high", "low"}})), []string{
		"cycle:7480420917b6", "layer_break:aae53095c0ce", "hub:7ed103b22046",
		"heavy_func:fdde6bd1a076", "heavy_func:f62b767c6881",
	})
	if got := FindingID(KindHeavy, "a/a.go", "f", "2"); got != "heavy_func:f62b767c6881" {
		t.Errorf("FindingID = %s", got)
	}
}

func TestSubOfKind(t *testing.T) {
	for kind, want := range map[string]string{
		KindCycle: "arch.cycles", KindLayer: "arch.layers", KindHub: "arch.hubs", KindHeavy: "clean.heavy", KindBoundary: "arch.bounds", "empty_test": "",
	} {
		if got := SubOfKind(kind); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
}

func TestCompareWithin_WhatDidNotRunIsNotGone(t *testing.T) {
	was := Baseline{
		Checks: map[string]int{"arch.cycles": 1, "clean.heavy": 1, "tests.empty": 2},
		Findings: []Known{
			{ID: "cycle:x", Kind: KindCycle, Units: []string{"a", "b"}},
			{ID: "heavy:x", Kind: KindHeavy},
			{ID: "empty_test:x", Kind: "empty_test", Sub: "tests.empty"},
			{ID: "of_no_check", Kind: "of_no_check"},
		},
	}
	ran := map[string]int{"arch.cycles": 1}
	if gone := CompareWithin(nil, was, Ran{Revs: ran}).Gone; len(gone) != 1 || gone[0].ID != "cycle:x" {
		t.Errorf("gone = %+v, want the cycle alone", gone)
	}
	ran["clean.heavy"], ran["tests.empty"] = 1, 2
	if gone := CompareWithin(nil, was, Ran{Revs: ran}).Gone; len(gone) != 3 {
		t.Errorf("gone = %+v, want the three that were checked", gone)
	}
}

func TestCompareWithin_ANewCheckBringsNoNewProblems(t *testing.T) {
	was := Baseline{
		Checks: map[string]int{"clean.heavy": 1, "tests.empty": 1},
		Findings: []Known{
			{ID: "empty_test:ok", Kind: "empty_test", Sub: "tests.empty", Accepted: "a smoke test"},
			{ID: "empty_test:yes", Kind: "empty_test", Sub: "tests.empty", Confirmed: true},
		},
	}
	now := func() []Finding {
		return []Finding{
			{ID: "disabled_test:x", Kind: "disabled_test", Sub: "tests.disabled"},
			{ID: "empty_test:x", Kind: "empty_test", Sub: "tests.empty"},
			{ID: "empty_test:ok", Kind: "empty_test", Sub: "tests.empty"},
			{ID: "empty_test:yes", Kind: "empty_test", Sub: "tests.empty"},
			{ID: "heavy:x", Kind: KindHeavy},
		}
	}
	// The baseline has never seen the first check.
	fs := now()
	CompareWithin(fs, was, Ran{Revs: map[string]int{"clean.heavy": 1, "tests.empty": 1, "tests.disabled": 1}})
	expect(t, "a new check", statuses(fs), []string{StatusKnown, StatusNew, StatusAccepted, StatusKnown, StatusNew})
	if !fs[3].Confirmed || fs[1].Confirmed {
		t.Errorf("confirmed: %+v", fs)
	}
	// Nor what the raised revision of the second one looks for. What a person
	// said of a finding holds for as long as it is the same one.
	fs = now()
	CompareWithin(fs, was, Ran{Revs: map[string]int{"clean.heavy": 1, "tests.empty": 2, "tests.disabled": 1}})
	expect(t, "a raised revision", statuses(fs), []string{StatusKnown, StatusKnown, StatusAccepted, StatusKnown, StatusNew})
}

// A baseline as the versions before the catalogue wrote it.
func TestCompareWithin_OldBaselineStillReads(t *testing.T) {
	const file = `{
  "findings": [
    {
      "id": "cycle:7480420917b6",
      "kind": "cycle",
      "subject": "a",
      "units": ["a", "b", "c"]
    },
    {
      "id": "heavy_func:fdde6bd1a076",
      "kind": "heavy_func",
      "subject": "f",
      "accepted": "a table"
    },
    {
      "id": "hub:7ed103b22046",
      "kind": "hub",
      "subject": "core"
    }
  ]
}`
	var was Baseline
	if err := json.Unmarshal([]byte(file), &was); err != nil {
		t.Fatal(err)
	}
	now := []Finding{
		{ID: "cycle:smaller", Kind: KindCycle, Units: []string{"a", "b"}},
		{ID: "heavy_func:fdde6bd1a076", Kind: KindHeavy, Sub: "clean.heavy"},
		{ID: "layer_break:x", Kind: KindLayer, Sub: "arch.layers"},
		{ID: "empty_test:x", Kind: "empty_test", Sub: "tests.empty"},
	}
	ran := map[string]int{"arch.cycles": 1, "arch.layers": 1, "arch.hubs": 1, "clean.heavy": 1, "tests.empty": 1}
	gone := CompareWithin(now, was, Ran{Revs: ran}).Gone
	expect(t, "statuses", statuses(now), []string{StatusKnown, StatusAccepted, StatusNew, StatusKnown})
	if len(gone) != 1 || gone[0].Kind != KindHub {
		t.Errorf("gone = %+v, want the hub", gone)
	}
}

// A file nobody looked at has neither lost its findings nor got new ones.
func TestCompareWithin_AFileNotLookedAtStaysAsItWas(t *testing.T) {
	was := Baseline{Checks: map[string]int{"tests.empty": 1, "tests.disabled": 1}, Findings: []Known{
		{ID: "unseen", Kind: "empty_test", Sub: "tests.empty", File: "b.go"},
		{ID: "seen by its check", Kind: "disabled_test", Sub: "tests.disabled", File: "b.go"},
		{ID: "deleted", Kind: "empty_test", Sub: "tests.empty", File: "gone.go"},
		{ID: "of an old baseline", Kind: "empty_test", Sub: "tests.empty"},
		{ID: "of an old baseline, all seen", Kind: "disabled_test", Sub: "tests.disabled"},
	}}
	now := []Finding{
		{ID: "x", Kind: "empty_test", Sub: "tests.empty", Places: []Place{{File: "b.go"}}},
		{ID: "y", Kind: "empty_test", Sub: "tests.empty", Places: []Place{{File: "a.go"}}},
	}
	c := CompareWithin(now, was, Ran{Revs: was.Checks, Unseen: map[string][]string{"tests.empty": {"b.go"}}})
	expect(t, "gone", knownIDs(c.Gone), []string{"seen by its check", "deleted", "of an old baseline, all seen"})
	expect(t, "statuses", statuses(now), []string{StatusKnown, StatusNew})
}

// A finding rests on every file it has a place in: a call here and the
// declaration there. While one of them is unseen it is neither gone nor new.
func TestCompareWithin_AFindingOfTwoFilesIsGoneWhenBothWereSeen(t *testing.T) {
	two := func(id string, files ...string) Finding {
		f := Finding{ID: id, Kind: "swallowed", Sub: "errors.swallowed"}
		for i, file := range files {
			f.Places = append(f.Places, Place{File: file, Line: i + 1})
		}
		return f
	}
	was := BaselineOf([]Finding{two("a and b", "a.go", "b.go"), two("a and c", "a.go", "c.go"), two("a", "a.go", "a.go")}, Baseline{})
	was.Checks = map[string]int{"errors.swallowed": 1}
	now := []Finding{two("new, a and b", "a.go", "b.go"), two("new, a and c", "a.go", "c.go")}
	c := CompareWithin(now, was, Ran{Revs: was.Checks, Unseen: map[string][]string{"errors.swallowed": {"b.go"}}})
	expect(t, "gone", knownIDs(c.Gone), []string{"a and c", "a"})
	expect(t, "statuses", statuses(now), []string{StatusKnown, StatusNew})
	c = CompareWithin(nil, was, Ran{Revs: was.Checks})
	expect(t, "gone, both seen", knownIDs(c.Gone), []string{"a and b", "a and c", "a"})
}

// A finding kept back for want of a file is not mended, though its own file
// was seen.
func TestCompareWithin_AHeldFindingIsNotGone(t *testing.T) {
	was := Baseline{Checks: map[string]int{"contracts.missing": 1}, Findings: []Known{
		{ID: "held", Sub: "contracts.missing", File: "a.ts"}, {ID: "mended", Sub: "contracts.missing", File: "a.ts"},
	}}
	c := CompareWithin(nil, was, Ran{Revs: was.Checks, Held: []string{"held"}})
	expect(t, "gone", knownIDs(c.Gone), []string{"mended"})
	expect(t, "rechecked", knownIDs(c.Rechecked), nil)
}

// What another revision of a check does not find is not mended.
func TestCompareWithin_WhatARaisedCheckDropsIsNotGone(t *testing.T) {
	was := Baseline{Checks: map[string]int{"tests.empty": 1, "tests.disabled": 1}, Findings: []Known{
		{ID: "of the raised one", Kind: "empty_test", Sub: "tests.empty", File: "a.go"},
		{ID: "in a file it did not see", Kind: "empty_test", Sub: "tests.empty", File: "b.go"},
		{ID: "of the other", Kind: "disabled_test", Sub: "tests.disabled", File: "a.go"},
	}}
	c := CompareWithin(nil, was, Ran{Revs: map[string]int{"tests.empty": 2, "tests.disabled": 1}, Unseen: map[string][]string{"tests.empty": {"b.go"}}})
	expect(t, "gone", knownIDs(c.Gone), []string{"of the other"})
	expect(t, "rechecked", knownIDs(c.Rechecked), []string{"of the raised one"})
	// The four of the first stage were checked by revision 1.
	old := Baseline{Findings: []Known{{ID: "h", Kind: KindHeavy}, {ID: "u", Kind: KindHub}}}
	c = CompareWithin(nil, old, Ran{Revs: map[string]int{"clean.heavy": 1, "arch.hubs": 2}})
	expect(t, "gone of an old baseline", knownIDs(c.Gone), []string{"h"})
	expect(t, "rechecked of an old baseline", knownIDs(c.Rechecked), []string{"u"})
}

// Some findings rest on more than the files they name: a hub names none, a
// cycle only the edges to cut, and a place without a file is the whole project.
func TestCompareWithin_WhatRestsOnTheWholeProjectIsGoneWhenAllWasSeen(t *testing.T) {
	findings := []Finding{
		{ID: "hub", Kind: KindHub},
		{ID: "cycle", Kind: KindCycle, Units: []string{"a", "b"}, Places: []Place{{File: "a/a.go", Line: 3}}},
		{ID: "no readme", Kind: "no_readme", Sub: "docs.start", Places: []Place{{}}},
		{ID: "a.go and all", Kind: "x", Sub: "docs.start", Places: []Place{{File: "a.go"}, {}}},
		{ID: "a.go", Kind: "x", Sub: "docs.start", Places: []Place{{File: "a.go"}}},
	}
	checks := map[string]int{"arch.hubs": 1, "arch.cycles": 1, "docs.start": 1}
	was := BaselineOf(findings, Baseline{Checks: checks})
	// Of before there were files, or lines of a catalogue.
	old := Baseline{Findings: []Known{{ID: "hub", Kind: KindHub}, {ID: "cycle", Kind: KindCycle}, {ID: "heavy", Kind: KindHeavy}}}
	code := func(file string) bool { return file == "core/b.go" }
	for _, c := range []struct {
		name, unseen string
		code         func(string) bool
		gone, old    []string
	}{
		{"everything seen", "", code, []string{"hub", "cycle", "no readme", "a.go and all", "a.go"}, []string{"hub", "cycle", "heavy"}},
		{"code", "core/b.go", code, []string{"a.go"}, nil},
		{"a picture", "logo.png", code, []string{"hub", "cycle", "a.go"}, []string{"hub", "cycle"}},
		{"a picture, and nobody says what is code", "logo.png", nil, []string{"a.go"}, nil},
	} {
		ran := Ran{Revs: map[string]int{"arch.hubs": 1, "arch.cycles": 1, "docs.start": 1, "clean.heavy": 1}, Unseen: map[string][]string{}, Code: c.code}
		if c.unseen != "" {
			for sub := range ran.Revs {
				ran.Unseen[sub] = []string{c.unseen}
			}
		}
		expect(t, c.name+", gone", knownIDs(CompareWithin(nil, was, ran).Gone), c.gone)
		expect(t, c.name+", gone of an old baseline", knownIDs(CompareWithin(nil, old, ran).Gone), c.old)
		// What is found is there, whatever else was not looked at.
		now := []Finding{{ID: "another hub", Kind: KindHub}, {ID: "another cycle", Kind: KindCycle, Units: []string{"x", "y"}}}
		CompareWithin(now, was, ran)
		expect(t, c.name+", new", statuses(now), []string{StatusNew, StatusNew})
	}
	// Another line's unseen file is no matter of this one.
	ran := Ran{Revs: checks, Unseen: map[string][]string{"arch.cycles": {"core/b.go"}}, Code: code}
	expect(t, "of another line", knownIDs(CompareWithin(nil, was, ran).Gone), []string{"hub", "no readme", "a.go and all", "a.go"})
}

// Before there were Files a baseline had the first one alone.
func TestCompareWithin_ABaselineWithOneFileStillReads(t *testing.T) {
	var was Baseline
	if err := json.Unmarshal([]byte(`{"findings":[{"id":"unseen","kind":"empty_test","sub":"tests.empty","file":"b.go"},
		{"id":"seen","kind":"empty_test","sub":"tests.empty","file":"a.go"}],"checks":{"tests.empty":1}}`), &was); err != nil {
		t.Fatal(err)
	}
	c := CompareWithin(nil, was, Ran{Revs: was.Checks, Unseen: map[string][]string{"tests.empty": {"b.go"}}})
	expect(t, "gone", knownIDs(c.Gone), []string{"seen"})
}

func TestBaselineOf_RemembersTheFilesAndSharesNothing(t *testing.T) {
	was := Baseline{Checks: map[string]int{"tests.empty": 1}}
	b := BaselineOf([]Finding{
		{ID: "x", Places: []Place{{File: "b.go", Line: 3}, {File: "a.go"}, {}, {File: "b.go", Line: 9}}},
		{ID: "nowhere", Places: []Place{{}}},
	}, was)
	expect(t, "files", b.Findings[0].Files, []string{"b.go", "a.go", ""})
	expect(t, "files of what is in none", b.Findings[1].Files, []string{""})
	data, err := json.Marshal(b.Findings)
	if want := `[{"id":"x","kind":"","files":["b.go","a.go",""]},{"id":"nowhere","kind":"","files":[""]}]`; err != nil || string(data) != want {
		t.Errorf("%s, %v\nwant %s", data, err, want)
	}
	b.Checks["tests.empty"] = 2
	if was.Checks["tests.empty"] != 1 {
		t.Error("a change of the new baseline changed the old one")
	}
}

func TestBaselineOf_KeepsWhatAPersonSaidAndWhatWasChecked(t *testing.T) {
	was := Baseline{Checks: map[string]int{"tests.empty": 3}, Findings: []Known{{ID: "x", Confirmed: true}, {ID: "y", Accepted: "so"}}}
	b := BaselineOf([]Finding{{ID: "x", Kind: "empty_test", Sub: "tests.empty"}, {ID: "y"}}, was)
	want := Baseline{Checks: was.Checks, Findings: []Known{
		{ID: "x", Kind: "empty_test", Sub: "tests.empty", Confirmed: true}, {ID: "y", Accepted: "so"},
	}}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("%+v, want %+v", b, want)
	}
}

func cycleOf(units ...string) Finding {
	return Finding{ID: FindingID(KindCycle, units...), Kind: KindCycle, Units: units}
}

func TestDelta_ACycleThatGrewIsAddedAndNotGone(t *testing.T) {
	small, other, grown := cycleOf("a", "b"), cycleOf("c", "d"), cycleOf("a", "b", "c", "d")
	d := DeltaOf([]Finding{small, other}, []Finding{grown})
	expect(t, "added", ids(d.Added), []string{grown.ID})
	expect(t, "gone", ids(d.Gone), nil)
}

func TestDelta_ACycleThatShrankIsNeither(t *testing.T) {
	big := cycleOf("a", "b", "c", "d")
	for _, after := range [][]Finding{{cycleOf("a", "b")}, {cycleOf("a", "b"), cycleOf("c", "d")}} {
		d := DeltaOf([]Finding{big}, after)
		expect(t, "added", ids(d.Added), nil)
		expect(t, "gone", ids(d.Gone), nil)
	}
	d := DeltaOf([]Finding{big}, nil)
	expect(t, "gone altogether", ids(d.Gone), []string{big.ID})
}

func TestDelta_MovedLinesAreNoChange(t *testing.T) {
	at := func(line int) []Finding {
		return Analyze(Graph{Funcs: []Func{{Name: "f", At: Place{"a.go", line}, Lines: 200, Complexity: 40}}}, Rules{})
	}
	d := DeltaOf(at(10), at(90))
	if len(at(10)) != 1 || len(d.Added)+len(d.Gone) != 0 {
		t.Errorf("%+v", d)
	}
}

func TestDelta_AcceptedAndByHandAreLeftOut(t *testing.T) {
	plain := func(id string) Finding { return Finding{ID: id, Kind: "k"} }
	accepted := func(id string) Finding { return Finding{ID: id, Kind: "k", Status: StatusAccepted} }
	byHand := func(id string) Finding { return Finding{ID: id, Kind: "k", ByHand: true} }
	d := DeltaOf(
		[]Finding{plain("gone"), accepted("was accepted"), byHand("was by hand"), plain("accepted since"), accepted("taken back")},
		[]Finding{plain("added"), accepted("came accepted"), byHand("came by hand"), accepted("accepted since"), plain("taken back")},
	)
	// To accept a finding does not mend it, and to take that back breaks nothing.
	expect(t, "added", ids(d.Added), []string{"added"})
	expect(t, "gone", ids(d.Gone), []string{"gone"})
}
