package checks

import (
	"errors"
	"fmt"
	"go/ast"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// made are the examples the tests of the checks make, by "<id>/fires/<name>".
var made = map[string]map[string]string{}

// example adds an example that cannot lie in testdata: a key, which is put
// together when the test runs and is nowhere in the repository, or a folder
// Git leaves out. Call it from init of the check's own test; kind is "fires"
// or "silent".
func example(sub, kind, name string, files map[string]string) {
	key := path.Join(sub, kind, name)
	if _, twice := made[key]; twice || kind != "fires" && kind != "silent" {
		panic("checks: example " + key)
	}
	made[key] = files
}

func TestChecks_FireAndStaySilent(t *testing.T) {
	for _, c := range rules.Registered() {
		t.Run(c.Sub, func(t *testing.T) {
			for _, problem := range exampleProblems(t, c, "testdata") {
				t.Error(problem)
			}
		})
	}
}

func TestChecks_TrialIsWritten(t *testing.T) {
	for _, c := range rules.Registered() {
		if problem := trialProblem(c); problem != "" {
			t.Errorf("%s: %s", c.Sub, problem)
		}
	}
}

func trialProblem(c rules.Check) string {
	if c.On && strings.TrimSpace(c.Trial) == "" {
		return "it is on and Trial does not say how it did on real projects"
	}
	return ""
}

// examplesOf are the examples of a kind a check has, by name.
func examplesOf(dir, sub, kind string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	of := filepath.Join(dir, sub, kind)
	entries, err := os.ReadDir(of)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			return nil, fmt.Errorf("%s lies in %s/%s itself: every example is a folder there", e.Name(), sub, kind)
		}
		if out[e.Name()], err = filesIn(filepath.Join(of, e.Name())); err != nil {
			return nil, err
		}
	}
	for key, files := range made {
		if name, ok := strings.CutPrefix(key, path.Join(sub, kind)+"/"); ok {
			if _, twice := out[name]; twice {
				return nil, fmt.Errorf("example %s is both in testdata and made", key)
			}
			out[name] = files
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no example in %s", path.Join("testdata", sub, kind))
	}
	return out, nil
}

// exampleProblems is what is wrong with a check by its examples.
func exampleProblems(t *testing.T, c rules.Check, dir string) (problems []string) {
	t.Helper()
	sub, _ := rules.SubOf(c.Sub)
	fired, silent := map[string]bool{}, map[string]bool{} // by family of languages
	for _, kind := range []string{"fires", "silent"} {
		examples, err := examplesOf(dir, c.Sub, kind)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(examples)) {
			say := func(format string, args ...any) {
				problems = append(problems, kind+"/"+name+": "+fmt.Sprintf(format, args...))
			}
			held := ""
			p, watched := projectOf(t, examples[name]), watchFacts(c, &held)
			o := runOn(t, watched, p)
			if o.State != rules.StateDone {
				say("the check did not get through: %s, %s", o.State, o.Why)
				continue
			}
			if o.Partial != "" || len(o.Unseen) > 0 {
				say("not all of it was looked at, so it proves nothing: %q, unseen %q", o.Partial, o.Unseen)
			}
			found := len(o.Findings) > 0 || sub.Kind == rules.KindFill && o.Have < o.Of
			switch {
			case kind == "fires" && !found:
				say("nothing was found")
			case kind == "silent" && found:
				say("found %d of %d, and %+v", o.Have, o.Of, o.Findings)
			}
			if held != "" {
				say("Collect keeps a %s, which does not outlive the file", held)
			}
			ids := map[string]bool{}
			for _, f := range o.Findings {
				if f.Sub != c.Sub || f.Kind == "" || f.ID == "" {
					say("a finding not made by rules.FindingOf: %+v", f)
				}
				if ids[f.ID] {
					say("two findings are %s: rules.FindingsOf tells them apart", f.ID)
				}
				ids[f.ID] = true
			}
			if c.Join != nil {
				for _, hidden := range p.Files {
					for _, f := range withHidden(t, c, p, hidden.Path).Findings {
						if !ids[f.ID] {
							say("with %s unreadable it finds %s %q, which is not so: CouldHold must say that the file could hold what the finding misses", hidden.Path, f.Kind, f.Subject)
						}
					}
				}
			}
			// Go goes through a map in another order each time.
			for range 5 {
				if again := runOn(t, c, p); !reflect.DeepEqual(again, o) {
					say("the same project gave another outcome")
					break
				}
			}
			// A language counts as fired when something was found in it, not when
			// a file in it lay beside. A share is found in no file.
			places := map[string]bool{}
			for _, f := range o.Findings {
				for _, at := range f.Places {
					places[at.File] = true
				}
			}
			for _, f := range p.Files {
				switch {
				case kind == "silent":
					silent[family(f.Language)] = true
				case places[f.Path] || len(o.Findings) == 0:
					fired[family(f.Language)] = true
				}
			}
		}
	}
	asked := map[string]bool{}
	for _, l := range c.Langs {
		f := family(l)
		if asked[f] {
			continue
		}
		asked[f] = true
		if !fired[f] {
			problems = append(problems, "no example that fires has a finding in "+f)
		}
		if !silent[f] {
			problems = append(problems, "no silent example has a file in "+f)
		}
	}
	return problems
}

// withHidden runs the check on the project with one of its files unreadable.
func withHidden(t *testing.T, c rules.Check, p *rules.Project, file string) rules.Outcome {
	t.Helper()
	q := *p
	q.Files = slices.Clone(p.Files)
	for i := range q.Files {
		if q.Files[i].Path == file {
			q.Files[i].Unreadable = true
		}
	}
	return runOn(t, c, &q)
}

// family is the language an example is asked for: one of the four a script
// can be written in will do for all.
func family(language string) string {
	if slices.Contains(rules.Scripts, language) {
		return "typescript or javascript"
	}
	return language
}

// watchFacts is the check with its Collect watched for what must not be kept.
func watchFacts(c rules.Check, held *string) rules.Check {
	if c.Join == nil {
		return c
	}
	join := *c.Join
	collect := join.Collect
	join.Collect = func(f *rules.File) any {
		fact := collect(f)
		if name := partOfFile(reflect.ValueOf(fact), map[uintptr]bool{}); name != "" {
			*held = name
		}
		return fact
	}
	c.Join = &join
	return c
}

// partOfFile names the type of a syntax tree, or the file, that v leads to.
func partOfFile(v reflect.Value, seen map[uintptr]bool) string {
	if !v.IsValid() {
		return ""
	}
	if t := v.Type(); t == reflect.TypeFor[rules.File]() || t.PkgPath() == "go/ast" || strings.HasSuffix(t.PkgPath(), "/go-tree-sitter") {
		return t.String()
	}
	var parts []reflect.Value
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || seen[v.Pointer()] {
			return ""
		}
		seen[v.Pointer()] = true
		parts = append(parts, v.Elem())
	case reflect.Interface:
		parts = append(parts, v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			parts = append(parts, v.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			parts = append(parts, v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			parts = append(parts, k, v.MapIndex(k))
		}
	}
	for _, p := range parts {
		if name := partOfFile(p, seen); name != "" {
			return name
		}
	}
	return ""
}

// --- the harness itself ---

// todo finds the word TODO.
func todo(f *rules.File) []rules.Hit {
	if strings.Contains(string(f.Src), "TODO") {
		return []rules.Hit{{Kind: "todo", Line: 1, Subject: "TODO"}}
	}
	return nil
}

// todoStrings finds the string TODO as a check of two languages should: by
// the trees, with the walkers that stop when the run does.
func todoStrings(f *rules.File) []rules.Hit {
	var hits []rules.Hit
	found := func(line int, text string) {
		if strings.Trim(text, "\"'") == "TODO" {
			hits = append(hits, rules.Hit{Kind: "todo", Line: line, Subject: "TODO"})
		}
	}
	if f.Language == "go" {
		set, tree, err := f.Go()
		if err != nil {
			return nil
		}
		f.Inspect(tree, func(n ast.Node) bool {
			if s, ok := n.(*ast.BasicLit); ok {
				found(set.Position(s.Pos()).Line, s.Value)
			}
			return true
		})
		return hits
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	f.Walk(root, func(n *sitter.Node) bool {
		if n.Type() == "string" {
			found(int(n.StartPoint().Row)+1, n.Content(f.Src))
			return false
		}
		return true
	})
	return hits
}

func TestExamples_WhatIsWrongWithACheckIsSaid(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("clean.stubs/fires/go/a.go", "package a\n\n// TODO\n")
	write("clean.stubs/silent/go/a.go", "package a\n")
	write("clean.stubs/fires/both/a.go", "package a\n\n// TODO\n")
	write("clean.stubs/fires/both/b.ts", "// nothing of the kind\n")
	write("docs.lies/fires/loose.go", "package a\n")
	write("docs.lies/silent/go/a.go", "package a\n")

	// The examples of the real checks are none of this test's.
	defer func(real map[string]map[string]string) { made = real }(made)
	made = map[string]map[string]string{}
	example("ready.ci", "fires", "made", map[string]string{"a.txt": "TODO"})
	example("ready.ci", "silent", "made", map[string]string{"a.txt": "done"})
	for _, kind := range []string{"fires", "silent"} {
		say := map[string]string{"fires": "TODO", "silent": "done"}[kind]
		example("clean.clones", kind, "go", map[string]string{"a.go": "package a\n\nvar x = \"" + say + "\"\n"})
		example("clean.clones", kind, "ts", map[string]string{"a.ts": "f('" + say + "')\n"})
		example("clean.dead", kind, "torn", map[string]string{"a.ts": "f('" + say + "')\nit('a', () => {\n"})
		example("errors.races", kind, "mixed", map[string]string{"a.go": "package a // " + say + "\n", "b.py": "x = 1\ny = 1\n"})
	}

	good := rules.Check{Sub: "clean.stubs", Rev: 1, File: todo}
	if o := outcomeOf(t, good, map[string]string{"a.go": "package a // TODO\n", "b.md": "TODO\n"}); o.State != rules.StateDone || len(o.Findings) != 2 {
		t.Errorf("a check on files of a test: %+v", o)
	}
	join := func(collect func(*rules.File) any, done func(got []rules.Got) []rules.Hit) rules.Check {
		return rules.Check{Sub: "clean.stubs", Rev: 1, Join: &rules.Join{Collect: collect, Done: func(_ *rules.Project, got []rules.Got) rules.Outcome {
			return rules.Outcome{State: rules.StateDone, Findings: rules.FindingsOf("clean.stubs", "a.go", done(got))}
		}}}
	}
	for _, c := range []struct {
		name  string
		check rules.Check
		says  []string
	}{
		{"a good one", good, nil},
		{"of one language, on an example of two", rules.Check{Sub: "clean.stubs", Rev: 1, Langs: []string{"go"}, File: todo}, []string{"fires/both: not all of it was looked at"}},
		{"with made examples", rules.Check{Sub: "ready.ci", Rev: 1, Join: &rules.Join{
			Collect: func(f *rules.File) any { return len(todo(f)) },
			Done: func(_ *rules.Project, got []rules.Got) rules.Outcome {
				return rules.Outcome{State: rules.StateDone, Of: 1, Have: 1 - got[0].Fact.(int)}
			},
		}}, nil},
		{"without examples", rules.Check{Sub: "fragile.hidden", Rev: 1, File: todo}, []string{"no example in testdata/fragile.hidden/fires", "no example in testdata/fragile.hidden/silent"}},
		{"that walks trees of two languages", rules.Check{Sub: "clean.clones", Rev: 1, Langs: append([]string{"go"}, rules.Scripts...), File: todoStrings}, nil},
		{"on examples that do not parse", rules.Check{Sub: "clean.dead", Rev: 1, File: todoStrings}, []string{"fires/torn: not all of it was looked at", "silent/torn: not all of it was looked at"}},
		{"on examples half in another language", rules.Check{Sub: "errors.races", Rev: 1, Langs: []string{"go"}, File: todo}, []string{"fires/mixed: not all of it was looked at", "silent/mixed: not all of it was looked at"}},
		{"with a loose file", rules.Check{Sub: "docs.lies", Rev: 1, File: todo}, []string{"every example is a folder"}},
		{"that never fires", rules.Check{Sub: "clean.stubs", Rev: 1, File: func(*rules.File) []rules.Hit { return nil }}, []string{"fires/both: nothing was found", "fires/go: nothing was found"}},
		{"that always fires", rules.Check{Sub: "clean.stubs", Rev: 1, File: func(*rules.File) []rules.Hit { return []rules.Hit{{Kind: "x"}} }}, []string{"silent/go: found"}},
		{"that panics", rules.Check{Sub: "clean.stubs", Rev: 1, File: func(*rules.File) []rules.Hit { panic("x") }}, []string{"fires/both: the check did not get through: failed", "fires/go: the check did not get through: failed", "silent/go: the check did not get through: failed"}},
		{"with a language left out", rules.Check{Sub: "clean.stubs", Rev: 1, Langs: append([]string{"go"}, rules.Scripts...), File: todo}, []string{"no example that fires has a finding in typescript or javascript", "no silent example has a file in typescript or javascript"}},
		{"that keeps the file", join(func(f *rules.File) any { return struct{ in []any }{[]any{f}} }, func(got []rules.Got) []rules.Hit {
			return todo(got[0].Fact.(struct{ in []any }).in[0].(*rules.File))
		}), []string{"fires/both: Collect keeps a rules.File", "fires/go: Collect keeps a rules.File", "silent/go: Collect keeps a rules.File"}},
		{"that keeps a tree", join(func(f *rules.File) any {
			_, tree, _ := f.Go()
			return map[string]any{f.Path: tree, "TODO": len(todo(f))}
		}, func(got []rules.Got) []rules.Hit {
			return make([]rules.Hit, got[0].Fact.(map[string]any)["TODO"].(int))
		}), []string{"fires/both: Collect keeps a ast.File", "fires/both: a finding not made by", "fires/go: Collect keeps a ast.File", "fires/go: a finding not made by", "silent/go: Collect keeps a ast.File"}},
	} {
		got := exampleProblems(t, c.check, dir)
		ok := len(got) == len(c.says)
		for i := range min(len(got), len(c.says)) {
			ok = ok && strings.Contains(got[i], c.says[i])
		}
		if !ok {
			t.Errorf("a check %s: said %q, want %q", c.name, got, c.says)
		}
	}

	twice := rules.Check{Sub: "clean.stubs", Rev: 1, Join: &rules.Join{
		Collect: func(f *rules.File) any { return len(todo(f)) },
		Done: func(_ *rules.Project, got []rules.Got) rules.Outcome {
			o := rules.Outcome{State: rules.StateDone}
			for range 2 * got[0].Fact.(int) {
				o.Findings = append(o.Findings, rules.FindingOf("clean.stubs", "a.go", 1, rules.Hit{Kind: "todo"}))
			}
			return o
		},
	}}
	if got := exampleProblems(t, twice, dir); len(got) != 2 || !strings.Contains(got[0], "two findings are") {
		t.Errorf("two findings with one id: %q", got)
	}
	calls := 0
	fickle := rules.Check{Sub: "clean.stubs", Rev: 1, File: func(f *rules.File) []rules.Hit {
		calls++
		hits := todo(f)
		for i := range hits {
			hits[i].Subject = fmt.Sprint(calls)
		}
		return hits
	}}
	if got := exampleProblems(t, fickle, dir); len(got) != 2 || !strings.Contains(got[0], "another outcome") {
		t.Errorf("another answer each time: %q", got)
	}
}

// The harness hides the files of a join's examples one by one: what is then
// found and was not before is a false finding.
func TestExamples_AJoinThatCallsAbsentWhatItDidNotSee(t *testing.T) {
	defer func(real map[string]map[string]string) { made = real }(made)
	made = map[string]map[string]string{}
	example("contracts.missing", "fires", "go", map[string]string{"c.go": "package c // call\n", "d.go": "package c\n"})
	example("contracts.missing", "silent", "go", map[string]string{"c.go": "package c // call\n", "s.go": "package c // route\n"})
	check := func(couldHold func(arch.Finding, rules.Unseen) bool) rules.Check {
		return rules.Check{Sub: "contracts.missing", Rev: 1, Langs: []string{"go"}, Join: &rules.Join{
			Collect: func(f *rules.File) any { return string(f.Src) },
			Done: func(_ *rules.Project, got []rules.Got) rules.Outcome {
				o := rules.Outcome{State: rules.StateDone}
				for _, g := range got {
					if strings.Contains(g.Fact.(string), "route") {
						return o
					}
				}
				for _, g := range got {
					if strings.Contains(g.Fact.(string), "call") {
						o.Findings = append(o.Findings, rules.FindingOf("contracts.missing", g.Path, 1, rules.Hit{Kind: "missing_endpoint"}))
					}
				}
				return o
			},
			CouldHold: couldHold,
		}}
	}
	if got := exampleProblems(t, check(nil), t.TempDir()); len(got) != 0 {
		t.Errorf("one that does not say: %q", got)
	}
	if got := exampleProblems(t, check(func(_ arch.Finding, u rules.Unseen) bool { return u.Language == "go" }), t.TempDir()); len(got) != 0 {
		t.Errorf("one that says: %q", got)
	}
	got := exampleProblems(t, check(func(arch.Finding, rules.Unseen) bool { return false }), t.TempDir())
	if len(got) != 1 || !strings.Contains(got[0], "silent/go: with s.go unreadable it finds") {
		t.Errorf("one that says no file matters: %q", got)
	}
}

func TestTrialProblem_OfACheckThatIsOn(t *testing.T) {
	for _, c := range []struct {
		check rules.Check
		wrong bool
	}{{rules.Check{On: true, Trial: " "}, true}, {rules.Check{On: true, Trial: "5 projects"}, false}, {rules.Check{}, false}} {
		if got := trialProblem(c.check); (got != "") != c.wrong {
			t.Errorf("%+v: %q", c.check, got)
		}
	}
}

// What the checks get in an example is what they get in the product.
func TestProjectOf_IsAWholeProject(t *testing.T) {
	p := projectOf(t, map[string]string{
		"go.mod":      "module example.com/x\n",
		"a/a.go":      "package a\n\nimport \"example.com/x/gone\"\n\nfunc F() { gone.G() }\n",
		"a/a_test.go": "package a\n",
		"a/a.gen.go":  "package a\n",
		"web/b.ts":    "export {}\n",
		"README.md":   "# X\n",
		".gitignore":  "left/\n",
		// The owner's order of layers.
		".orchestra.yml": "architecture:\n  layers: [web, a]\n",
		"left/out.txt":   "x\n",
	})
	got := map[string]rules.FileInfo{}
	for _, f := range p.Files {
		got[f.Path] = f
	}
	want := map[string]rules.FileInfo{
		"go.mod":         {Path: "go.mod", Lines: 1},
		"a/a.go":         {Path: "a/a.go", Language: "go", Module: "example.com/x", Lines: 5},
		"a/a_test.go":    {Path: "a/a_test.go", Language: "go", Module: "example.com/x", Lines: 1, Test: true},
		"a/a.gen.go":     {Path: "a/a.gen.go", Language: "go", Module: "example.com/x", Lines: 1, Generated: true},
		"web/b.ts":       {Path: "web/b.ts", Language: "typescript", Lines: 1},
		"README.md":      {Path: "README.md", Lines: 1},
		".gitignore":     {Path: ".gitignore", Lines: 1},
		".orchestra.yml": {Path: ".orchestra.yml", Lines: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files: %+v\nwant   %+v", got, want)
	}
	if !slices.Equal(p.Layers, []string{"web", "a"}) {
		t.Errorf("layers %v", p.Layers)
	}
	if p.Lines != 6 {
		t.Errorf("%d lines of its own, want 6", p.Lines)
	}
	if len(p.Imports) != 1 || p.Imports[0].State != ckg.ImportUnresolved || len(p.Funcs) != 1 || p.Funcs[0].Name != "F" {
		t.Errorf("imports %+v, functions %+v", p.Imports, p.Funcs)
	}
	beside := filepath.Join(filepath.Dir(p.Root), "beside.txt")
	if err := os.WriteFile(beside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Read("../beside.txt"); ok {
		t.Error("it reads outside of the project")
	}
}
