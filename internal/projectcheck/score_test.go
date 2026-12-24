package projectcheck

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

func found(criterion, kind, level, status string, n int) []arch.Finding {
	out := make([]arch.Finding, n)
	for i := range out {
		out[i] = arch.Finding{ID: fmt.Sprintf("%s:%s:%d", kind, status, i), Criterion: criterion, Kind: kind, Level: level, Status: status}
	}
	return out
}

func cyclesOf(n int) []arch.Finding {
	return found(arch.CriterionArch, arch.KindCycle, arch.LevelProblem, arch.StatusKnown, n)
}

func heavyOf(n int) []arch.Finding {
	return found(arch.CriterionLogic, arch.KindHeavy, arch.LevelHint, arch.StatusKnown, n)
}

func category(t *testing.T, list []Category, name string) Category {
	t.Helper()
	for _, c := range list {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no category %s in %+v", name, list)
	return Category{}
}

func shown(score *float64) string {
	if score == nil {
		return "none"
	}
	return fmt.Sprintf("%.1f", *score)
}

func TestScore_Table(t *testing.T) {
	whole := seen{complexity: true, packages: 107, described: 107}
	untested := whole
	untested.withoutTests = 12
	undocumented := whole
	undocumented.withoutDocs = 12
	blind := whole
	blind.blind = true
	unread := whole
	unread.unread = true
	accepted := found(arch.CriterionArch, arch.KindCycle, arch.LevelProblem, arch.StatusAccepted, 1)
	clones := found(CriterionClones, "clone", arch.LevelHint, arch.StatusKnown, 4)

	for _, c := range []struct {
		name, category, score, state string
		partial                      bool
		findings                     []arch.Finding
		facts                        seen
	}{
		{"nothing wrong", CategoryArch, "10.0", StateGood, false, nil, whole},
		{"one circle", CategoryArch, "8.5", StateProblems, false, cyclesOf(1), whole},
		{"ten circles", CategoryArch, "0.0", StateProblems, false, cyclesOf(10), whole},
		{"a hint", CategoryArch, "9.8", StateHints, false, found(arch.CriterionArch, arch.KindHub, arch.LevelHint, arch.StatusNew, 1), whole},
		{"an accepted circle", CategoryArch, "10.0", StateGood, false, accepted, whole},
		{"a circle in a graph seen in part", CategoryArch, "8.0", StateProblems, true, cyclesOf(1), blind},
		{"nothing in a graph seen in part", CategoryArch, "none", StateUnchecked, false, nil, blind},
		{"nothing wrong, some languages unread", CategoryArch, "8.0", StateGood, true, nil, unread},
		{"23 heavy functions", CategoryClean, "7.7", StateHints, true, heavyOf(23), whole},
		{"no heavy function", CategoryClean, "8.0", StateGood, true, nil, whole},
		{"heavy functions and clones", CategoryClean, "7.5", StateHints, true, append(heavyOf(23), clones...), whole},
		{"12 of 107 without tests", CategoryTests, "8.0", StateHints, true, nil, untested},
		{"every package tested", CategoryTests, "8.0", StateGood, true, nil, whole},
		{"12 of 107 without docs", CategoryDocs, "8.9", StateHints, false, nil, undocumented},
		{"no Go", CategoryDocs, "none", StateUnchecked, false, nil, seen{complexity: true}},
		{"no code to measure", CategoryClean, "none", StateUnchecked, false, nil, seen{}},
	} {
		list, _, _ := score(c.findings, c.facts)
		got := category(t, list, c.category)
		if shown(got.Score) != c.score || got.State != c.state || got.Partial != c.partial {
			t.Errorf("%s: score %s, state %s, partial %v; want %s, %s, %v", c.name, shown(got.Score), got.State, got.Partial, c.score, c.state, c.partial)
		}
	}
}

func TestScore_EightCategoriesAndTheirMean(t *testing.T) {
	findings := append(cyclesOf(1), heavyOf(23)...)
	findings = append(findings, found(arch.CriterionArch, arch.KindCycle, arch.LevelProblem, arch.StatusAccepted, 2)...)
	findings[0].Status = arch.StatusNew
	list, total, checked := score(findings, seen{complexity: true, packages: 10, withoutTests: 5, described: 10})
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	if got := fmt.Sprint(names); got != "[build tests security arch clean fragile deps docs]" {
		t.Fatal(got)
	}
	// tests 5.0, arch 8.5, clean 7.7, docs 10.0
	if shown(total) != "7.8" || checked != 4 {
		t.Errorf("total %s of %d", shown(total), checked)
	}
	if a := category(t, list, CategoryArch); a.Problems != 1 || a.New != 1 || a.Counts["cycles"] != 1 {
		t.Errorf("arch: %+v", a)
	}
	for name, want := range map[string]string{
		CategoryClean: "map[heavy:23]", CategoryTests: "map[packages:10 without_tests:5]", CategoryDocs: "map[packages:10 without_docs:0]",
		CategoryBuild: "map[]", CategoryDeps: "map[]",
	} {
		if got := fmt.Sprint(category(t, list, name).Counts); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestScore_NothingCheckedHasNoTotal(t *testing.T) {
	r := newProject(t, map[string]string{"notes.md": "# x\n"}).run()
	if r.Total != nil || r.Checked != 0 || len(r.Categories) != 8 {
		t.Fatalf("total %s of %d in %+v", shown(r.Total), r.Checked, r.Categories)
	}
	for _, c := range r.Categories {
		if c.State != StateUnchecked || c.Score != nil {
			t.Errorf("%+v", c)
		}
	}
}

func TestScore_NoGoMeansTestsUnchecked(t *testing.T) {
	r := newProject(t, map[string]string{"a.ts": "export {}"}).run()
	for _, name := range []string{CategoryTests, CategoryDocs} {
		if c := category(t, r.Categories, name); c.State != StateUnchecked || c.Score != nil || c.Counts != nil {
			t.Errorf("%s: %+v", name, c)
		}
	}
	if r.Shape != nil {
		t.Errorf("shape: %+v", r.Shape)
	}
	// arch 10.0, clean 8.0
	if shown(r.Total) != "9.0" || r.Checked != 2 {
		t.Errorf("total %s of %d", shown(r.Total), r.Checked)
	}
}

func TestScore_BlindGraphIsNotTen(t *testing.T) {
	r := newProject(t, map[string]string{"a.ts": `import b from "@/b"` + "\n" + `import c from "@/c"`, "b.ts": "export {}"}).run()
	if c := category(t, r.Categories, CategoryArch); c.State != StateUnchecked || c.Score != nil {
		t.Fatalf("%+v", c)
	}
}

// A language whose imports are not read is a part of the project not looked at.
func TestScore_UnreadLanguageCapsArch(t *testing.T) {
	r := newProject(t, map[string]string{"a.ts": "export {}", "b.rb": "def b\nend\n"}).run()
	if c := category(t, r.Categories, CategoryArch); shown(c.Score) != "8.0" || !c.Partial {
		t.Errorf("score %s, %+v", shown(c.Score), c)
	}
}

// The files the graph has are what is counted: what the project leaves out of
// it is left out of the numbers too.
func TestRun_GoPackagesAndSize(t *testing.T) {
	r := newProject(t, map[string]string{
		"go.mod":                 "module example.com/x\n",
		"a/a.go":                 "// Package a does a.\npackage a\n",
		"a/a_test.go":            "package a_test\n",
		"b/b.go":                 "package b\n\nimport _ \"example.com/x/a\"\n",
		"b/more.go":              "//go:generate stringer\npackage b\n\nimport _ \"example.com/x/a\"\n",
		"c/c.go":                 "package c\n",
		"c/doc.go":               "/*\nPackage c does c.\n*/\npackage c\n",
		"gen/x.pb.go":            "// Code generated by x. DO NOT EDIT.\npackage gen\n",
		"only/only_test.go":      "package only\n",
		"testdata/t/t.go":        "package t\n",
		"web/deep/er/app.tsx":    "export {}\n",
		"web/deep/er/other.js":   "export {}",
		"web/site.css":           "a{}\n",
		"vendor/v/v.go":          "package v\n",
		".orchestra/unused/u.go": "package u\n",
	}).run()
	tests := category(t, r.Categories, CategoryTests)
	docs := category(t, r.Categories, CategoryDocs)
	if got := fmt.Sprint(tests.Counts); got != "map[packages:3 without_tests:2]" {
		t.Errorf("tests: %s", got)
	}
	if got := fmt.Sprint(docs.Counts); got != "map[packages:3 without_docs:1]" {
		t.Errorf("docs: %s", got)
	}
	s := r.Size
	// a, b, c, gen, only, testdata, testdata/t, web, web/deep, web/deep/er
	if s.Files != 12 || s.Lines != 22 || s.Folders != 10 || s.Links != 2 {
		t.Errorf("size: %+v", s)
	}
	if got := fmt.Sprint(s.Languages); got != "[{go 9 19} {css 1 1} {javascript 1 1} {typescript 1 1}]" {
		t.Errorf("languages: %s", got)
	}
}

func TestReport_OldFileStillReads(t *testing.T) {
	old, err := os.ReadFile(filepath.Join("testdata", "check_v28.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := newProject(t, map[string]string{".orchestra/" + reportFile: string(old)})
	r, err := Last(p.root)
	if err != nil {
		t.Fatal(err)
	}
	if r.of(t, arch.CriterionArch).Problems != 1 || len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
	// What the old check did not measure is not sent as measured zeroes.
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"categories"`, `"total"`, `"checked"`, `"size"`, `"shape"`} {
		if strings.Contains(string(out), key) {
			t.Errorf("%s in %s", key, out)
		}
	}
}
