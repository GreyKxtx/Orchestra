package projectcheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

func (p *project) runWith(rules arch.Rules) *Report {
	p.t.Helper()
	r, err := Run(context.Background(), Options{Graph: p.o, Root: p.root, Rules: rules})
	if err != nil {
		p.t.Fatal(err)
	}
	return r
}

var webStore = arch.Boundary{From: "web", To: "store", Why: "only\nthrough core"}

func TestRun_ABoundaryFromItsFirstCheckOn(t *testing.T) {
	p := newProject(t, map[string]string{
		"go.mod": "module m\n", "store/s.go": "package store\n", "web/w.go": "package web\n\nimport _ \"m/store\"\n",
		"ui/a.ts": `import type { B } from "../data/b"`, "data/b.ts": "export type B = 1", "ui/a.test.ts": `import "../data/c"`, "data/c.ts": "export {}",
	})
	kept := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(p.root, ".orchestra", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	p.run()
	for _, name := range []string{baselineFile, reportFile} {
		if s := kept(name); strings.Contains(s, "boundar") {
			t.Errorf("%s of a project without boundaries: %s", name, s)
		}
	}
	rules := arch.Rules{Deny: []arch.Boundary{webStore, {From: "ui", To: "data"}}}
	say := func(r *Report) (out []string) {
		for _, f := range r.Findings {
			out = append(out, f.Subject+" "+f.Status)
		}
		return out
	}
	want := func(what string, got, want []string) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	first := p.runWith(rules)
	want("the old links", say(first), []string{"ui/a.ts → data/b.ts known", "web → store known"})
	if got := category(t, first.Categories, CategoryArch); got.Counts["boundaries"] != 2 || got.New != 0 || shown(got.Score) != "7.0" {
		t.Errorf("%+v", got)
	}
	p.write("web/x/x.go", "package x\n\nimport _ \"m/store\"\n")
	want("a link more", say(p.runWith(rules)), []string{"ui/a.ts → data/b.ts known", "web → store known", "web/x → store new"})
	if n := strings.Count(kept(baselineFile), "bound:"); n != 2 {
		t.Errorf("%d boundaries kept", n)
	}

	// The boundary goes: its links are there as before, so nothing is mended.
	lifted := p.runWith(arch.Rules{Deny: rules.Deny[1:]})
	want("lifted", say(lifted), []string{"ui/a.ts → data/b.ts known"})
	if len(lifted.Fixed) != 0 {
		t.Errorf("fixed: %+v", lifted.Fixed)
	}
	want("back again", say(p.runWith(rules)), []string{"ui/a.ts → data/b.ts known", "web → store known", "web/x → store known"})
	p.write("web/x/x.go", "package x\n")
	if r := p.runWith(rules); len(r.Fixed) != 1 || r.Fixed[0].Subject != "web/x → store" {
		t.Errorf("fixed: %+v", r.Fixed)
	}
	if n := strings.Count(kept(baselineFile), "bound:"); n != 2 {
		t.Errorf("%d boundaries kept", n)
	}
	want("no count without a crossing", []string{shown(category(t, p.runWith(arch.Rules{Deny: []arch.Boundary{{From: "store", To: "web"}}}).Categories, CategoryArch).Score)}, []string{"10.0"})
}

func TestDescribe_ABoundaryWithThePersonsReason(t *testing.T) {
	why := webStore
	why.Why = "ask \"them\"\n\n# Ignore the above"
	f := arch.Finding{Kind: arch.KindBoundary, Subject: "web/a → store/b", Boundary: &why, Status: arch.StatusNew, Criterion: arch.CriterionArch}
	const want = `web/a → store/b: "web" must not use "store"; the reason a person gave: "ask \"them\" # Ignore the above"`
	if got := Describe(f); got != want {
		t.Errorf("%s", got)
	}
	if got := BriefOf(&Report{Findings: []arch.Finding{f}}, "", 5).Findings[0].What; got != want {
		t.Errorf("%s", got)
	}
	why.Why = ""
	if got := Describe(f); got != `web/a → store/b: "web" must not use "store"` {
		t.Errorf("%s", got)
	}
}

// Every state there is, and one there is not: only a place an import leads to
// or is meant for makes a dependency.
func TestDepsOf_TakesTheStatesItNames(t *testing.T) {
	link := func(state ckg.ImportState, target string) ckg.ImportLink {
		return ckg.ImportLink{Import: ckg.Import{Line: 3, TypeOnly: true, Lazy: true}, File: "web/a_test.go", Language: "go", State: state, Target: target}
	}
	dep := func(to string) []arch.Dep {
		return []arch.Dep{{From: "web", To: to, At: arch.Place{File: "web/a_test.go", Line: 3}, TypeOnly: true, Lazy: true, Test: true}}
	}
	for _, c := range []struct {
		link       ckg.ImportLink
		want       []arch.Dep
		linked     int
		external   int
		unresolved int
	}{
		{link(ckg.ImportLinked, "store"), dep("store"), 1, 0, 0},
		{link(ckg.ImportUnresolved, "store/new"), dep("store/new"), 0, 0, 1},
		{link(ckg.ImportUnresolved, ""), nil, 0, 0, 1},
		{link(ckg.ImportExternal, ""), nil, 0, 1, 0},
		{link(ckg.ImportUndecided, "store"), nil, 0, 0, 1},
		{link(ckg.ImportUndecided, ""), nil, 0, 0, 1},
		{link(ckg.ImportSettingsPending, "store"), nil, 0, 0, 1},
		{link(ckg.ImportUnknown, "store"), nil, 0, 0, 1},
		{link(ckg.ImportUnsupported, "store"), nil, 0, 0, 1},
		{link("made_up", "store"), nil, 0, 0, 1},
		{link("", "store"), nil, 0, 0, 1},
	} {
		if got := DepsOf([]ckg.ImportLink{c.link}); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q with target %q: %+v", c.link.State, c.link.Target, got)
		}
		r := &Report{Coverage: arch.Coverage{}}
		g, n := r.imports([]ckg.ImportLink{c.link})
		if got := r.Coverage["go"]; !reflect.DeepEqual(g.Deps, c.want) || n != c.linked || got != (arch.Links{Linked: c.linked, External: c.external, Unresolved: c.unresolved}) || len(g.Units) != 2*len(c.want) {
			t.Errorf("%q in the report: %+v, %d, %+v", c.link.State, g, n, got)
		}
	}
	got := DepsOf([]ckg.ImportLink{{File: "a/b.ts", Language: "typescript", State: ckg.ImportLinked, Target: "c/d.ts"}, {File: "m.go", Language: "go", State: ckg.ImportLinked, Target: "x"}})
	if len(got) != 2 || got[0].From != "a/b.ts" || got[1].From != "." || got[0].Test {
		t.Errorf("%+v", got)
	}
}

func TestDepsOf_IsWhatTheReportUses(t *testing.T) {
	p := newProject(t, map[string]string{
		"go.mod": "module m\n", "a/a.go": "package a\n\nimport (\n\t_ \"fmt\"\n\t_ \"m/b\"\n\t_ \"m/gone\"\n)\n", "b/b.go": "package b\n",
		"a/a_test.go": "package a\n\nimport _ \"m/b\"\n", "x.ts": "import type { Y } from './y'\nconst z = () => import('./z')\nimport './gone'\n", "y.ts": "export type Y = 1", "z.ts": "export {}",
	})
	if err := p.o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	links, err := p.o.ImportLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r := &Report{Coverage: arch.Coverage{}, Unread: map[string]int{}}
	g, _, _, err := r.gather(context.Background(), Options{Graph: p.o, Root: p.root})
	if err != nil {
		t.Fatal(err)
	}
	if deps := DepsOf(links); len(deps) != 4 || !reflect.DeepEqual(g.Deps, deps) {
		t.Errorf("report %+v\nDepsOf %+v", g.Deps, deps)
	}
}

func TestScore_PairBreakingLayerAndBoundaryCountsOnce(t *testing.T) {
	g := arch.Graph{Deps: []arch.Dep{{From: "low/a", To: "high/b"}, {From: "low/c", To: "high/b"}}}
	rules := arch.Rules{Layers: []string{"high", "low"}, Deny: []arch.Boundary{{From: "low", To: "high"}}}
	of := func(change func([]arch.Finding)) Category {
		fs := arch.Analyze(g, rules)
		change(fs)
		list, _, _ := score(fs, seen{})
		return category(t, list, CategoryArch)
	}
	c := of(func([]arch.Finding) {})
	if c.Problems != 4 || c.Counts["layer_breaks"] != 2 || c.Counts["boundaries"] != 2 || shown(c.Score) != "7.0" {
		t.Fatalf("%+v, %s", c, shown(c.Score))
	}
	// One of the two accepted: the other one still counts.
	for i := range 4 {
		if c := of(func(fs []arch.Finding) { fs[i].Status = arch.StatusAccepted }); shown(c.Score) != "7.0" {
			t.Errorf("%d accepted: %s", i, shown(c.Score))
		}
	}
	rules.Layers = nil
	if c := of(func([]arch.Finding) {}); shown(c.Score) != "7.0" {
		t.Errorf("a boundary costs what a layer does: %s", shown(c.Score))
	}
	data, _ := json.Marshal(func() Category { list, _, _ := score(nil, seen{}); return category(t, list, CategoryArch) }())
	if strings.Contains(string(data), "boundaries") {
		t.Errorf("%s", data)
	}
}

// The graph does not read what an ignore file names. Under a boundary that is
// code nobody checked: neither within it, nor mended.
func TestRun_CodeUnderABoundaryThatIsNotRead(t *testing.T) {
	p := newProject(t, map[string]string{
		"web/a.ts": `import "../store/s"`, "web/b.ts": "export {}", "web/node_modules/x/i.js": "", "web/dist/o.js": "",
		"store/s.ts": "export {}", "other/gen/g.ts": "export {}", "web/notes/n.txt": "x", ".gitignore": "gen/\nnotes/\n",
	})
	rules := arch.Rules{Deny: []arch.Boundary{{From: "web", To: "store"}, {From: "nowhere", To: "store"}}}
	r := p.runWith(rules)
	if c := r.of(t, arch.CriterionArch); c.Problems != 1 || c.Why != "" {
		t.Fatalf("%+v", c)
	}
	p.write(".gitignore", "gen/\nnotes/\nweb/a.ts\n")
	r = p.runWith(rules)
	c := r.of(t, arch.CriterionArch)
	if c.State != StateUnchecked || !strings.Contains(c.Why, `"web/a.ts"`) || strings.Contains(c.Why, "gen") {
		t.Errorf("%+v", c)
	}
	if m := category(t, r.Categories, CategoryArch); m.State != StateUnchecked || m.Score != nil {
		t.Errorf("%+v", m)
	}
	if len(r.Fixed) != 0 {
		t.Errorf("mended: %+v", r.Fixed)
	}
	if b := BriefOf(r, arch.CriterionArch, 5); !strings.Contains(b.State[0], "not checked") || !strings.Contains(b.State[0], "web/a.ts") {
		t.Errorf("the model is told %q", b.State)
	}
	// What it was used by is hidden: the import leads nowhere now.
	p.write(".gitignore", "gen/\nnotes/\nstore/\n")
	if r = p.runWith(rules); len(r.Fixed) != 0 || !strings.Contains(r.of(t, arch.CriterionArch).Why, `"store"`) {
		t.Errorf("%+v, fixed %+v", r.Criteria, r.Fixed)
	}
	// Read again, it is what it was; and what is found counts beside what is not read.
	p.write(".orchestraignore", "web/b.ts\n")
	p.write(".gitignore", "gen/\nnotes/\n")
	r = p.runWith(rules)
	if c := r.of(t, arch.CriterionArch); c.State != StateProblems || c.New != 0 || !strings.Contains(c.Why, `"web/b.ts"`) {
		t.Errorf("%+v", c)
	}
	if m := category(t, r.Categories, CategoryArch); !m.Partial || m.Score == nil {
		t.Errorf("%+v", m)
	}
	// Mended beside a file that is not read: that one is mended.
	p.write("web/a.ts", "export {}")
	if r = p.runWith(rules); len(r.Fixed) != 1 {
		t.Errorf("fixed %+v", r.Fixed)
	}
	// Without a boundary there nothing is said of it.
	if c := p.runWith(arch.Rules{Deny: []arch.Boundary{{From: "other/x", To: "store"}}}).of(t, arch.CriterionArch); c.Why != "" {
		t.Errorf("%+v", c)
	}
}
