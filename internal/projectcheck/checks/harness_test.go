package checks

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// What the harness catches of the mistakes an author can make with more than
// one file.

type files = map[string]string

// examplesFor makes the examples of one line, and puts the real ones back
// after the test.
func examplesFor(t *testing.T, sub string, byKey map[string]files) {
	t.Helper()
	real := made
	t.Cleanup(func() { made = real })
	made = map[string]map[string]string{}
	for key, of := range byKey {
		kind, name, _ := strings.Cut(key, "/")
		example(sub, kind, name, of)
	}
}

// expectProblems compares what is said of a check with the beginnings of what
// should be.
func expectProblems(t *testing.T, what string, c rules.Check, want ...string) {
	t.Helper()
	got := exampleProblems(t, c, t.TempDir())
	ok := len(got) == len(want)
	for i := range min(len(got), len(want)) {
		ok = ok && strings.Contains(got[i], want[i])
	}
	if !ok {
		t.Errorf("%s: said %q\nwant %q", what, got, want)
	}
}

func noFile(arch.Finding, rules.Unseen) bool  { return false }
func anyFile(arch.Finding, rules.Unseen) bool { return true }

// words is what a file of the examples says, a word a line, with their lines.
func words(f *rules.File) any {
	out := map[string][]int{}
	for i, l := range strings.Split(string(f.Src), "\n") {
		if w, ok := strings.CutPrefix(l, "// "); ok {
			out[w] = append(out[w], i+1)
		}
	}
	return out
}

func wordsJoin(sub string, langs []string, couldHold func(arch.Finding, rules.Unseen) bool, find func(got []rules.Got, says func(rules.Got, string) []int) []arch.Finding) rules.Check {
	return rules.Check{Sub: sub, Rev: 1, Langs: langs, Join: &rules.Join{
		Collect: words, CouldHold: couldHold,
		Done: func(_ *rules.Project, got []rules.Got) rules.Outcome {
			return rules.Outcome{State: rules.StateDone, Findings: find(got, func(g rules.Got, w string) []int { return g.Fact.(map[string][]int)[w] })}
		},
	}}
}

// A call that is wrong by what its declaration in another file says.
func TestExamples_AFindingNamesEveryFileItRestsOn(t *testing.T) {
	examplesFor(t, "errors.swallowed", map[string]files{
		"fires/go":  {"a.go": "package a\n// call\n", "b.go": "package a\n// fails\n"},
		"silent/go": {"a.go": "package a\n// call\n", "b.go": "package a\n// never\n"},
	})
	check := func(both bool, couldHold func(arch.Finding, rules.Unseen) bool) rules.Check {
		return wordsJoin("errors.swallowed", []string{"go"}, couldHold, func(got []rules.Got, says func(rules.Got, string) []int) (out []arch.Finding) {
			for _, call := range got {
				for _, decl := range got {
					if len(says(call, "call")) == 0 || len(says(decl, "fails")) == 0 {
						continue
					}
					f := rules.FindingOf("errors.swallowed", call.Path, 1, rules.Hit{Kind: "swallowed", Line: 2})
					if both {
						f.Places = append(f.Places, arch.Place{File: decl.Path, Line: 2})
					}
					out = append(out, f)
				}
			}
			return out
		})
	}
	expectProblems(t, "one that names both", check(true, noFile))
	expectProblems(t, "one that names the call", check(false, noFile), "fires/go: with b.go unreadable swallowed")
	expectProblems(t, "one that names the call and does not say", check(false, nil), "fires/go: with b.go unreadable swallowed")
}

// What a check reads for itself is hidden from it too, whatever its form.
func TestExamples_WhatACheckReadsItselfIsHidden(t *testing.T) {
	examplesFor(t, "deps.unused", map[string]files{
		"fires/go":  {"a.go": "package a\n", "list.txt": "b.go\n"},
		"silent/go": {"a.go": "package a\n", "b.go": "package a\n", "list.txt": "a.go b.go\n"},
	})
	judge := func(p *rules.Project) rules.Outcome {
		o := rules.Outcome{State: rules.StateDone}
		if list, ok := p.Read("list.txt"); !ok || !strings.Contains(string(list), "a.go") {
			o.Findings = rules.FindingsOf("deps.unused", "a.go", []rules.Hit{{Kind: "unlisted", Line: 1}})
		}
		return o
	}
	langs := []string{"go"}
	for form, check := range map[string]func(func(arch.Finding, rules.Unseen) bool) rules.Check{
		"a join": func(could func(arch.Finding, rules.Unseen) bool) rules.Check {
			return rules.Check{Sub: "deps.unused", Rev: 1, Langs: langs, Join: &rules.Join{
				Collect: words, CouldHold: could, Done: func(p *rules.Project, _ []rules.Got) rules.Outcome { return judge(p) },
			}}
		},
		"a check of the project": func(could func(arch.Finding, rules.Unseen) bool) rules.Check {
			return rules.Check{Sub: "deps.unused", Rev: 1, Langs: langs, CouldHold: could,
				Project: func(_ context.Context, p *rules.Project) (rules.Outcome, error) { return judge(p), nil }}
		},
	} {
		expectProblems(t, form+" that does not say", check(nil))
		expectProblems(t, form+" that says", check(func(_ arch.Finding, u rules.Unseen) bool { return u.Path == "list.txt" }))
		expectProblems(t, form+" that says no file matters", check(noFile), "silent/go: with list.txt unreadable it finds unlisted")
	}
}

// The graph knows nothing of a file it did not take in: nor its functions, nor
// that an import leads to it.
func TestExamples_AHiddenFileIsNotInTheGraph(t *testing.T) {
	const from = "package x\n\nimport \"example.com/x/b\"\n\nvar _ = b.B\n"
	examplesFor(t, "build.missing", map[string]files{
		"fires/go":  {"go.mod": "module example.com/x\n", "a.go": strings.ReplaceAll(from, "x/b", "x/gone")},
		"silent/go": {"go.mod": "module example.com/x\n", "a.go": from, "b/b.go": "package b\n\nfunc B() {}\n"},
	})
	check := func(couldHold func(arch.Finding, rules.Unseen) bool) rules.Check {
		return rules.Check{Sub: "build.missing", Rev: 1, Langs: []string{"go"}, CouldHold: couldHold,
			Project: func(_ context.Context, p *rules.Project) (rules.Outcome, error) {
				o := rules.Outcome{State: rules.StateDone}
				for _, l := range p.Imports {
					if l.State == ckg.ImportUnresolved {
						o.Findings = append(o.Findings, rules.FindingsOf("build.missing", l.File, []rules.Hit{{Kind: "no_package", Line: l.Line, Subject: l.Raw}})...)
					}
				}
				return o, nil
			}}
	}
	expectProblems(t, "one that does not say", check(nil))
	expectProblems(t, "one that says no file matters", check(noFile), "silent/go: with b/b.go unreadable it finds no_package")
}

func unusedRoutes(callers string, couldHold func(arch.Finding, rules.Unseen) bool) rules.Check {
	return wordsJoin("contracts.unused", append([]string{"go"}, rules.Scripts...), couldHold, func(got []rules.Got, says func(rules.Got, string) []int) (out []arch.Finding) {
		for _, g := range got {
			if strings.HasSuffix(g.Path, callers) && len(says(g, "call")) > 0 {
				return nil
			}
		}
		for _, g := range got {
			var hits []rules.Hit
			for _, l := range says(g, "route") {
				hits = append(hits, rules.Hit{Kind: "unused_route", Line: l})
			}
			out = append(out, rules.FindingsOf("contracts.unused", g.Path, hits)...)
		}
		return out
	})
}

// A route nobody calls is a finding about the server alone. That the check
// reads the clients shows when one is hidden and the route is kept back.
func TestExamples_ALanguageMayShowByWhatIsKeptBack(t *testing.T) {
	scripts := func(_ arch.Finding, u rules.Unseen) bool { return u.Language == "typescript" }
	examplesFor(t, "contracts.unused", map[string]files{
		"fires/both":  {"s.go": "package s\n// route\n", "c.ts": "// nothing\n"},
		"silent/both": {"s.go": "package s\n// route\n", "c.ts": "// call\n"},
	})
	expectProblems(t, "one that says", unusedRoutes(".ts", scripts))
	expectProblems(t, "one that does not say", unusedRoutes(".ts", nil))

	// Everything is kept back by everything here, and yet no script is read.
	examplesFor(t, "contracts.unused", map[string]files{
		"fires/both":  {"s.go": "package s\n// route\n", "c.ts": "// nothing\n"},
		"silent/both": {"s.go": "package s\n// route\n", "d.go": "package s\n// call\n", "c.ts": "// nothing\n"},
	})
	for name, could := range map[string]func(arch.Finding, rules.Unseen) bool{"nothing": nil, "any file": anyFile} {
		expectProblems(t, "one that reads no script and says "+name, unusedRoutes(".go", could), "no example that fires has a finding in typescript or javascript")
	}
}

// With the call and the route in one file, hiding it hides both.
func TestExamples_OneThatHoldsNothingBackShowsTwoFiles(t *testing.T) {
	fires := files{"s.go": "package s\n// route\n"}
	check := func(couldHold func(arch.Finding, rules.Unseen) bool) rules.Check {
		c := unusedRoutes(".go", couldHold)
		c.Langs = []string{"go"}
		return c
	}
	examplesFor(t, "contracts.unused", map[string]files{"fires/go": fires, "silent/go": {"s.go": "package s\n// route\n// call\n"}})
	expectProblems(t, "one that says no file matters", check(noFile), "no silent example has two files")
	expectProblems(t, "one that does not say", check(nil))
	examplesFor(t, "contracts.unused", map[string]files{"fires/go": fires, "silent/go": {"s.go": "package s\n// route\n", "c.go": "package s\n// call\n"}})
	expectProblems(t, "one that says no file matters, on two files", check(noFile), "silent/go: with c.go unreadable it finds unused_route")
	examplesFor(t, "contracts.unused", map[string]files{"fires/go": fires, "silent/go": {"s.go": "package s\n", "c.go": "package s\n"}})
	expectProblems(t, "one that finds nothing absent", wordsJoin("contracts.unused", []string{"go"}, noFile, func(got []rules.Got, says func(rules.Got, string) []int) (out []arch.Finding) {
		for _, g := range got {
			if len(says(g, "route")) > 0 {
				out = append(out, rules.FindingOf("contracts.unused", g.Path, 1, rules.Hit{Kind: "route", Line: 2}))
			}
		}
		return out
	}))
}

func TestExamples_APlaceIsInTheProject(t *testing.T) {
	examplesFor(t, "clean.stubs", map[string]files{"fires/go": {"a.go": "package a\n// stub\n"}, "silent/go": {"a.go": "package a\n"}})
	for _, c := range []struct {
		name  string
		place arch.Place
		says  []string
	}{
		{"the last line", arch.Place{File: "a.go", Line: 2}, nil},
		{"the whole file", arch.Place{File: "a.go"}, nil},
		{"the whole project", arch.Place{}, nil},
		{"past the end", arch.Place{File: "a.go", Line: 3}, []string{"fires/go: stub is at a.go:3"}},
		{"before the start", arch.Place{File: "a.go", Line: -1}, []string{"fires/go: stub is at a.go:-1"}},
		{"a file that is not there", arch.Place{File: "b.go", Line: 1}, []string{"fires/go: stub is at b.go:1"}},
		{"a line of no file", arch.Place{Line: 1}, []string{"fires/go: stub is at :1"}},
	} {
		expectProblems(t, c.name, wordsJoin("clean.stubs", nil, nil, func(got []rules.Got, says func(rules.Got, string) []int) []arch.Finding {
			if len(says(got[0], "stub")) == 0 {
				return nil
			}
			f := rules.FindingOf("clean.stubs", "a.go", 1, rules.Hit{Kind: "stub", Line: 2})
			f.Places = append(f.Places, c.place)
			return []arch.Finding{f}
		}), c.says...)
	}
}

// An example seldom has two alike in one file, a project always does.
func TestExamples_LikeFindingsAreToldApart(t *testing.T) {
	src := "package a\n\nimport \"fmt\"\n\n// stub\nfunc F() { fmt.Println() }\n"
	examplesFor(t, "clean.stubs", map[string]files{
		"fires/go": {"a.go": src}, "silent/go": {"a.go": strings.ReplaceAll(src, "stub", "done")},
		"fires/ts": {"a.ts": "// stub\nexport function f() {}\n"}, "silent/ts": {"a.ts": "export {}\n"},
	})
	check := func(count bool) rules.Check {
		return wordsJoin("clean.stubs", append([]string{"go"}, rules.Scripts...), nil, func(got []rules.Got, says func(rules.Got, string) []int) (out []arch.Finding) {
			for _, g := range got {
				var hits []rules.Hit
				for _, l := range says(g, "stub") {
					hits = append(hits, rules.Hit{Kind: "stub", Line: l})
				}
				if count {
					out = append(out, rules.FindingsOf("clean.stubs", g.Path, hits)...)
					continue
				}
				for _, h := range hits {
					out = append(out, rules.FindingOf("clean.stubs", g.Path, 1, h))
				}
			}
			return out
		})
	}
	expectProblems(t, "one that counts them", check(true))
	expectProblems(t, "one that does not", check(false), "fires/go: with the code of a.go twice in it two findings are stub:", "fires/ts: with the code of a.ts twice in it two findings are stub:")
}

// A known form of a key is certain, where the line is suspicion by default.
func TestExamples_ALineOfBothKindsHasAFact(t *testing.T) {
	yes := true
	for _, sub := range []string{"security.secrets", "errors.races"} {
		examplesFor(t, sub, map[string]files{"fires/go": {"a.go": "package a // TODO\n"}, "silent/go": {"a.go": "package a\n"}})
		check := func(fact *bool) rules.Check {
			return rules.Check{Sub: sub, Rev: 1, File: func(f *rules.File) []rules.Hit {
				hits := todo(f)
				for i := range hits {
					hits[i].Fact = fact
				}
				return hits
			}}
		}
		expectProblems(t, sub+" that says so", check(&yes))
		expectProblems(t, sub+" that forgot", check(nil), "no example that fires has a finding that is a fact")
	}
}
