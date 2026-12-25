package rules

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"path"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

// projectOf makes a project of files, and reads counts how often each is read.
func projectOf(files map[string]string) (p *Project, reads map[string]int) {
	p, reads = &Project{}, map[string]int{}
	for name, body := range files {
		lang := ckg.LanguageFromExt(path.Ext(name))
		if lang == "unknown" {
			lang = ""
		}
		f := FileInfo{Path: name, Language: lang, Lines: ckg.CountLines([]byte(body)), Test: IsTestFile(name), Generated: IsGenerated(name, nil)}
		if f.own() {
			p.Lines += f.Lines
		}
		p.Files = append(p.Files, f)
	}
	p.Read = func(name string) ([]byte, bool) {
		reads[name]++
		body, ok := files[name]
		return []byte(body), ok
	}
	return p, reads
}

func registryOf(checks ...Check) registry {
	r := newRegistry()
	for _, c := range checks {
		c.Rev, c.On = max(c.Rev, 1), true
		r.register(c)
	}
	return r
}

func resultsOf(t *testing.T, r registry, p *Project) map[string]Result {
	t.Helper()
	list, err := r.run(context.Background(), p, usual)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Result{}
	for _, res := range list {
		out[res.Sub.ID] = res
	}
	return out
}

// everyFile finds one thing in every file it sees.
func everyFile(f *File) []Hit { return []Hit{{Kind: "seen", Line: 1, Subject: f.Path}} }

func seenBy(o Outcome) string {
	var names []string
	for _, f := range o.Findings {
		names = append(names, f.Subject)
	}
	return strings.Join(names, " ")
}

func TestRun_FillsInTheCatalogue(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	r := registryOf(Check{Sub: "tests.empty", Rev: 3, File: everyFile})
	r.register(Check{Sub: "tests.disabled", Rev: 1, File: everyFile}) // off
	list, err := r.run(context.Background(), p, usual)
	if err != nil {
		t.Fatal(err)
	}
	// Nobody registered a condition: contracts, db, foreign_text and ui are out.
	if want := 54 - 4 - 5 - 1 - 1; len(list) != want {
		t.Errorf("%d lines, want %d", len(list), want)
	}
	place := 0
	for _, s := range Catalog() {
		if place < len(list) && list[place].Sub == s {
			place++
		}
	}
	if place != len(list) {
		t.Error("not in the order of the catalogue")
	}
	for _, res := range list {
		switch o := res.Outcome; {
		case res.Sub.ID == "tests.empty":
			if o.State != StateDone || res.Rev != 3 || seenBy(o) != "a.go" || o.Findings[0].Sub != "tests.empty" {
				t.Errorf("%+v", res)
			}
		case o.State != StateNotBuilt || o.Why == "" || res.Rev != 0:
			t.Errorf("%s: %+v", res.Sub.ID, res)
		}
	}
}

func TestRun_AFileIsParsedOnce(t *testing.T) {
	p, reads := projectOf(map[string]string{"a.go": "package a\n", "b.ts": "export {}\n", "c.ts": "export {}\n"})
	goTrees, nodes := map[*ast.File]int{}, map[string]map[any]bool{}
	parse := func(f *File) {
		if f.Language == "go" {
			_, tree, err := f.Go()
			if err != nil {
				t.Error(err)
			}
			goTrees[tree]++
			return
		}
		root, err := f.Tree()
		if err != nil {
			t.Error(err)
			return
		}
		if nodes[f.Path] == nil {
			nodes[f.Path] = map[any]bool{}
		}
		nodes[f.Path][root] = true
	}
	file := func(f *File) []Hit { parse(f); return nil }
	join := &Join{Collect: func(f *File) any { parse(f); return nil }, Done: func(*Project, []Got) Outcome { return Outcome{State: StateDone} }}
	resultsOf(t, registryOf(Check{Sub: "tests.empty", Join: join}, Check{Sub: "tests.disabled", File: file}, Check{Sub: "errors.unclosed", File: file}), p)
	if len(goTrees) != 1 || len(nodes["b.ts"]) != 1 || len(nodes["c.ts"]) != 1 {
		// By number: a node prints itself, and its tree is gone.
		t.Errorf("three checks got %d Go trees, %d and %d others", len(goTrees), len(nodes["b.ts"]), len(nodes["c.ts"]))
	}
	if !reflect.DeepEqual(reads, map[string]int{"a.go": 1, "b.ts": 1, "c.ts": 1}) {
		t.Errorf("reads: %v", reads)
	}
}

// Only what the checks took from a file stays, not the file.
func TestRun_LetsGoOfEveryFile(t *testing.T) {
	files := map[string]string{}
	for i := range 20 {
		files[fmt.Sprintf("f%02d.go", i)] = "package a\n"
	}
	p, _ := projectOf(files)
	var held []weak.Pointer[File]
	left := 0
	resultsOf(t, registryOf(Check{Sub: "tests.empty", Join: &Join{
		Collect: func(f *File) any { held = append(held, weak.Make(f)); return f.Lines },
		Done: func(_ *Project, got []Got) Outcome {
			runtime.GC()
			for _, h := range held {
				if h.Value() != nil {
					left++
				}
			}
			return Outcome{State: StateDone, Have: len(got)}
		},
	}}), p)
	if len(held) != 20 || left > 1 {
		t.Errorf("%d of %d files are still held", left, len(held))
	}
}

func TestRun_AConditionDoesNotReadAgain(t *testing.T) {
	p, reads := projectOf(map[string]string{"a.go": "package a\n", "b.ts": "export {}\n"})
	r := registryOf(Check{Sub: "contracts.missing", File: everyFile}, Check{Sub: "tests.empty", File: everyFile})
	var saw []string
	r.registerCondition("sides", Condition{
		Langs:   []string{"go"},
		Collect: func(f *File) any { return f.Path },
		Holds: func(_ *Project, got []Got) bool {
			for _, g := range got {
				saw = append(saw, g.Fact.(string))
			}
			return true
		},
	})
	got := resultsOf(t, r, p)
	if !reflect.DeepEqual(saw, []string{"a.go"}) || !reflect.DeepEqual(reads, map[string]int{"a.go": 1, "b.ts": 1}) {
		t.Errorf("the condition saw %v, reads: %v", saw, reads)
	}
	if seenBy(got["contracts.missing"].Outcome) != "a.go b.ts" || got["contracts.unused"].Outcome.State != StateNotBuilt {
		t.Errorf("%+v", got["contracts.missing"])
	}
}

func TestRun_AConditionDecidesWhatIsShown(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	for name, c := range map[string]struct {
		holds func(*Project, []Got) bool
		state State
	}{
		"nobody can tell": {nil, ""},
		"it does not":     {func(*Project, []Got) bool { return false }, ""},
		"it does":         {func(*Project, []Got) bool { return true }, StateDone},
		// Not to know is not the same as no.
		"it panics": {func(*Project, []Got) bool { panic("x") }, StateFailed},
	} {
		r := registryOf(Check{Sub: "db.keys", File: everyFile})
		if c.holds != nil {
			r.registerCondition("db", Condition{Holds: c.holds})
		}
		got := resultsOf(t, r, p)
		if state := got["db.keys"].Outcome.State; state != c.state {
			t.Errorf("%s: %q, want %q", name, state, c.state)
		}
		if _, shown := got["db.loop"]; shown != (c.state != "") {
			t.Errorf("%s: a line without a check is shown: %v", name, shown)
		}
	}
	got := resultsOf(t, registryOf(Check{Sub: "arch.layers", Project: func(context.Context, *Project) (Outcome, error) {
		return Outcome{State: StateNotApplicable, Why: "no layers"}, nil
	}}), p)
	if _, shown := got["arch.layers"]; shown {
		t.Error("a line whose check says it is not about the project is shown")
	}
}

func TestRun_APanickingCheckIsFailedAndAlone(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n", "c.go": "package c\n"})
	calls := 0
	const secret = "hunter2-the-password"
	got := resultsOf(t, registryOf(
		Check{Sub: "tests.empty", File: func(f *File) []Hit {
			calls++
			if f.Path == "b.go" {
				var none []Hit
				return none[calls:]
			}
			return everyFile(f)
		}},
		Check{Sub: "tests.disabled", File: func(f *File) []Hit { panic("cannot read " + secret) }},
		Check{Sub: "errors.swallowed", Join: &Join{Collect: func(*File) any { return 1 }, Done: func(*Project, []Got) Outcome { panic(errors.New(secret)) }}},
		Check{Sub: "build.missing", Project: func(context.Context, *Project) (Outcome, error) { panic(1) }},
		Check{Sub: "deps.unused", Project: func(context.Context, *Project) (Outcome, error) {
			return Outcome{State: StateDone}, errors.New("go.mod is broken")
		}},
		Check{Sub: "docs.start", Project: func(context.Context, *Project) (Outcome, error) { return Outcome{}, nil }},
		Check{Sub: "errors.unclosed", File: everyFile},
	), p)
	for sub, why := range map[string]string{
		"tests.empty": "b.go: panic: runtime error: slice bounds", "tests.disabled": "a.go: panic", "errors.swallowed": "panic",
		"build.missing": "panic", "deps.unused": "go.mod is broken", "docs.start": "did not say",
	} {
		o := got[sub].Outcome
		if o.State != StateFailed || !strings.Contains(o.Why, why) || len(o.Findings) != 0 || strings.Contains(o.Why, secret) {
			t.Errorf("%s: %+v", sub, o)
		}
	}
	if calls != 2 {
		t.Errorf("called %d times, want no more after it failed", calls)
	}
	if o := got["errors.unclosed"].Outcome; o.State != StateDone || seenBy(o) != "a.go b.go c.go" {
		t.Errorf("the check beside them: %+v", o)
	}
}

// endless ties up what it found and never comes to an end by itself.
func endless(p *Project, _ []Got) Outcome {
	for {
		p.Checkpoint()
	}
}

func TestRun_ACheckThatTakesTooLongIsNotRun(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	calls := 0
	r := registryOf(
		Check{Sub: "build.missing", Project: func(ctx context.Context, _ *Project) (Outcome, error) {
			<-ctx.Done()
			return Outcome{}, ctx.Err()
		}},
		Check{Sub: "tests.empty", File: func(*File) []Hit { calls++; time.Sleep(20 * time.Millisecond); return nil }},
		Check{Sub: "errors.swallowed", Join: &Join{Collect: func(*File) any { return nil }, Done: endless}},
	)
	list, err := r.run(context.Background(), p, limits{check: time.Millisecond, file: time.Millisecond, parse: time.Second, parseAll: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range list {
		if res.Rev > 0 && (res.Outcome.State != StateNotRun || !strings.Contains(res.Outcome.Why, "longer than 1ms")) {
			t.Errorf("%s: %+v", res.Sub.ID, res.Outcome)
		}
	}
	if calls != 1 {
		t.Errorf("called %d times", calls)
	}
}

func TestRun_CancelledIsAnErrorAndNoReport(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	calls := 0
	for name, check := range map[string]func(cancel func()) Check{
		"between files": func(cancel func()) Check {
			return Check{Sub: "tests.empty", File: func(*File) []Hit { calls++; cancel(); return nil }}
		},
		"in a check of the project": func(cancel func()) Check {
			return Check{Sub: "build.missing", Project: func(ctx context.Context, _ *Project) (Outcome, error) {
				cancel()
				return Outcome{}, ctx.Err()
			}}
		},
		"in the end of a Join": func(cancel func()) Check {
			return Check{Sub: "errors.swallowed", Join: &Join{Collect: func(*File) any { return nil }, Done: func(p *Project, got []Got) Outcome {
				cancel()
				return endless(p, got)
			}}}
		},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		c := check(cancel)
		c.Rev = 1
		if list, err := registryOf(c).run(ctx, p, usual); !errors.Is(err, context.Canceled) || list != nil {
			t.Errorf("%s: %d results, error %v", name, len(list), err)
		}
		cancel()
		if list, err := RunOnly(ctx, p, c); !errors.Is(err, context.Canceled) || list != nil {
			t.Errorf("%s, alone: %d results, error %v", name, len(list), err)
		}
	}
	if calls != 1 {
		t.Errorf("a cancelled run went on to another file: %d calls", calls)
	}
}

func TestRun_SameProjectSameOrder(t *testing.T) {
	files := map[string]string{}
	for i := range 12 {
		files[fmt.Sprintf("d%d/f.go", i)] = "package a\n"
	}
	var order []string
	r := registryOf(
		Check{Sub: "tests.empty", File: func(f *File) []Hit {
			return []Hit{{Kind: "k", Line: 3, Subject: "x"}, {Kind: "k", Line: 1, Subject: "x"}}
		}},
		Check{Sub: "errors.swallowed", Join: &Join{Collect: func(f *File) any { return f.Lines }, Done: func(_ *Project, got []Got) Outcome {
			order = nil
			for _, g := range got {
				order = append(order, g.Path)
			}
			return Outcome{State: StateDone}
		}}},
	)
	var first []Result
	for range 5 {
		p, _ := projectOf(files) // a map: the files come in another order each time
		got, err := r.run(context.Background(), p, usual)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = got
		}
		if !reflect.DeepEqual(got, first) {
			t.Fatal("the same project gave another report")
		}
		if len(order) != 12 || !slices.IsSorted(order) {
			t.Fatalf("Done got the files as %v", order)
		}
	}
}

func TestRun_WhatAFileCheckSees(t *testing.T) {
	big := strings.Repeat("x", MaxFileBytes+1)
	p, reads := projectOf(map[string]string{
		"a.go": "package a\n", "a_test.go": "package a\n", "a.pb.go": "package a\n", "said.go": "// DO NOT EDIT\npackage a\n",
		"big.txt": big, "logo.bin": "a\x00b", "README.md": "# A\n",
	})
	got := resultsOf(t, registryOf(
		Check{Sub: "tests.empty", Langs: []string{"go"}, File: everyFile},
		Check{Sub: "tests.disabled", File: everyFile},
		Check{Sub: "security.secrets", Generated: true, File: everyFile},
	), p)
	for sub, want := range map[string]string{
		"tests.empty":      "a.go a_test.go",
		"tests.disabled":   "README.md a.go a_test.go",
		"security.secrets": "README.md a.go a.pb.go a_test.go said.go",
	} {
		if o := got[sub].Outcome; seenBy(o) != want || o.State != StateDone || o.Partial != "" {
			t.Errorf("%s saw %q, want %q: %+v", sub, seenBy(o), want, o)
		}
	}
	if reads["a.go"] != 1 {
		t.Errorf("reads: %v", reads)
	}
}

func TestRun_LanguagesOfACheck(t *testing.T) {
	lines := func(n int) string { return strings.Repeat("\n", n) }
	for _, c := range []struct {
		name    string
		files   map[string]string
		state   State
		partial string
	}{
		{"its own", map[string]string{"a.go": lines(10)}, StateDone, ""},
		{"a tenth in another", map[string]string{"a.go": lines(90), "b.py": lines(10)}, StateDone, ""},
		{"more than a tenth in others", map[string]string{"a.go": lines(80), "b.py": lines(10), "c.rs": lines(10)}, StateDone, "not looked at: python, rust"},
		{"others that are no code of the project", map[string]string{
			"a.go": lines(10), "a.css": lines(90), "a_test.py": lines(90), "b.gen.ts": lines(90), "a.md": lines(90),
		}, StateDone, ""},
		{"none", map[string]string{"b.py": lines(10)}, StateUnsupported, ""},
		{"none but a fixture", map[string]string{"b.py": lines(10), "testdata/a.go": lines(10)}, StateUnsupported, ""},
		{"nothing but tests", map[string]string{"a_test.go": lines(10)}, StateDone, ""},
		{"an empty project", nil, StateUnsupported, ""},
	} {
		p, _ := projectOf(c.files)
		got := resultsOf(t, registryOf(
			Check{Sub: "tests.empty", Langs: []string{"go"}, File: silentFile},
			Check{Sub: "build.missing", Langs: []string{"go"}, Project: doneProject},
		), p)
		for _, sub := range []string{"tests.empty", "build.missing"} {
			if o := got[sub].Outcome; o.State != c.state || o.Partial != c.partial || (o.Why == "") != (o.State == StateDone) {
				t.Errorf("%s: %s: %+v", c.name, sub, o)
			}
		}
	}
}

// What was not looked at is never clean.
func TestRun_NotLookedAtIsSaid(t *testing.T) {
	parse := func(f *File) []Hit {
		if _, _, err := f.Go(); err != nil {
			return nil
		}
		return everyFile(f)
	}
	r := registryOf(Check{Sub: "tests.empty", Langs: []string{"go"}, File: parse}, Check{Sub: "security.secrets", File: silentFile})
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package {", "b_test.go": "package {", "testdata/broken.go": "package {"})
	p.Files = append(p.Files, FileInfo{Path: "gone.go", Language: "go"}, FileInfo{Path: "locked.go", Language: "go", Unreadable: true})
	got := resultsOf(t, r, p)
	if o := got["tests.empty"].Outcome; o.Partial != "files that could not be read: 2; files that could not be parsed: 2" || seenBy(o) != "a.go" {
		t.Errorf("%+v", o)
	}
	if o := got["security.secrets"].Outcome; o.Partial != "files that could not be read: 2" {
		t.Errorf("a check that parses nothing: %+v", o)
	}

	p, _ = projectOf(nil)
	if o := resultsOf(t, r, p)["security.secrets"].Outcome; o.State != StateNotRun || o.Why == "" {
		t.Errorf("an empty project: %+v", o)
	}
	p.Files = []FileInfo{{Path: "locked.txt", Unreadable: true}}
	if o := resultsOf(t, r, p)["security.secrets"].Outcome; o.State != StateNotRun || !strings.Contains(o.Why, "read") {
		t.Errorf("nothing could be read: %+v", o)
	}
}

func TestRunOnly_AsksNeitherOnNorTheCondition(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	got, err := RunOnly(context.Background(), p, Check{Sub: "contracts.fields", Rev: 2, File: everyFile})
	if err != nil || len(got) != 1 || got[0].Sub.ID != "contracts.fields" || got[0].Rev != 2 || seenBy(got[0].Outcome) != "a.go" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestFileFindings_AreThoseOfTheRun(t *testing.T) {
	files := map[string]string{"a.go": "package a\n\nfunc f() {}\n\nfunc f() {}\n"}
	twice := func(f *File) []Hit {
		_, tree, err := f.Go()
		if err != nil {
			return nil
		}
		var hits []Hit
		for range tree.Decls {
			hits = append(hits, Hit{Kind: "k", Subject: "f"})
		}
		return hits
	}
	r := registryOf(
		Check{Sub: "tests.empty", Rev: 4, Langs: []string{"go"}, File: twice},
		Check{Sub: "tests.disabled", Langs: Scripts, File: everyFile},
		Check{Sub: "errors.unclosed", File: func(*File) []Hit { panic("x") }},
		Check{Sub: "build.missing", Project: doneProject},
	)
	p, _ := projectOf(files)
	whole := resultsOf(t, r, p)["tests.empty"].Outcome.Findings
	one, ran := r.fileFindings(context.Background(), "a.go", "go", []byte(files["a.go"]), usual)
	if len(one) != 2 || !reflect.DeepEqual(one, whole) {
		t.Errorf("of the file %+v, of the run %+v", one, whole)
	}
	if !reflect.DeepEqual(ran, map[string]int{"tests.empty": 4}) {
		t.Errorf("ran: %v", ran)
	}
	// A file half written says nothing of what it had.
	if one, ran = r.fileFindings(context.Background(), "a.go", "go", []byte("package a\nfunc f( {"), usual); len(one)+len(ran) != 0 {
		t.Errorf("a broken file: %+v, %v", one, ran)
	}
	r = registryOf(Check{Sub: "tests.disabled", Langs: Scripts, File: func(f *File) []Hit { _, _ = f.Tree(); return nil }})
	if _, ran = r.fileFindings(context.Background(), "a.ts", "typescript", []byte("it('a', () => {})\n"), usual); len(ran) != 1 {
		t.Errorf("a whole script: ran %v", ran)
	}
	if _, ran = r.fileFindings(context.Background(), "a.ts", "typescript", []byte("it('a', () => {\n"), usual); len(ran) != 0 {
		t.Errorf("a broken script: ran %v", ran)
	}
	if one, ran = r.fileFindings(context.Background(), "a.pb.go", "go", []byte(files["a.go"]), usual); len(one)+len(ran) != 0 {
		t.Errorf("a generated file: %+v, %v", one, ran)
	}
}

// A check may leave a place to another only where that one looks too.
func TestFile_RunsAreTheChecksOfThisRun(t *testing.T) {
	const asks, asked = "errors.no_timeout", "errors.unclosed"
	leaves := Check{Sub: asks, Rev: 1, On: true, File: func(f *File) []Hit {
		if f.Runs(asked) {
			f.LeavesTo(asked)
			return nil
		}
		return everyFile(f)
	}}
	files := map[string]string{"a.go": "package a\n", "b.ts": "b()\n"}
	other := Check{Sub: asked, Rev: 1, On: true, Langs: []string{"go"}, File: everyFile}
	off, join, panics := other, other, other
	off.On = false
	join.File, join.Join = nil, &Join{Collect: func(*File) any { return nil }, Done: func(*Project, []Got) Outcome { return Outcome{State: StateDone} }}
	panics.File = func(*File) []Hit { panic("x") }
	for _, c := range []struct {
		name        string
		other       Check
		whole, file string // what is found in all of the project, and in a.go alone
		ran         bool   // whether the one who asks says anything of a.go alone
	}{
		{"both", other, "b.ts", "", true},
		{"the other is off", off, "a.go b.ts", "a.go", true},
		{"the other needs all files", join, "b.ts", "a.go", true},
		{"the other falls", panics, "b.ts", "", false},
	} {
		r := newRegistry()
		r.register(leaves)
		r.register(c.other)
		p, _ := projectOf(files)
		if got := seenBy(resultsOf(t, r, p)[asks].Outcome); got != c.whole {
			t.Errorf("%s: of the project %q, want %q", c.name, got, c.whole)
		}
		found, ran := r.fileFindings(context.Background(), "a.go", "go", []byte(files["a.go"]), usual)
		found = slices.DeleteFunc(found, func(f arch.Finding) bool { return f.Sub != asks })
		if got := seenBy(Outcome{Findings: found}); got != c.file || (ran[asks] > 0) != c.ran {
			t.Errorf("%s: of the file %q, ran %v, want %q", c.name, got, ran, c.file)
		}
	}
	p, _ := projectOf(files)
	if got, err := RunOnly(context.Background(), p, leaves); err != nil || seenBy(got[0].Outcome) != "a.go b.ts" {
		t.Errorf("alone: %+v, %v", got, err)
	}
}

// What was left to a check that did not get through nobody found: the one that
// left it must not look as if it had seen all.
func TestRun_WhatWasLeftToAFailedCheckIsSaid(t *testing.T) {
	const asker = "errors.no_timeout"
	asks := func(owner string) Check {
		return Check{Sub: asker, Rev: 1, On: true, Langs: []string{"go"}, File: func(f *File) []Hit {
			if f.Runs(owner) {
				f.LeavesTo(owner)
				return nil
			}
			return everyFile(f)
		}}
	}
	files := map[string]string{"a.go": "package a\n", "b.go": "package a\n", "c.go": "package a\n", "d.go": "package a\n"}
	trouble := func(do func(f *File)) func(*File) []Hit {
		return func(f *File) []Hit {
			if f.Path == "c.go" {
				do(f)
			}
			return everyFile(f)
		}
	}
	panics := trouble(func(*File) { panic("x") })
	slow := trouble(func(f *File) {
		f.until = time.Now().Add(-time.Second)
		f.Checkpoint()
	})
	for _, c := range []struct {
		name, owner string
		file        func(*File) []Hit
		join        *Join
		found       string
		doubt       []string // the files the asker says nothing sure of
	}{
		{"all is well", "errors.unclosed", everyFile, nil, "", nil},
		{"one after it falls in the third file", "errors.unclosed", panics, nil, "d.go", []string{"a.go", "b.go", "c.go", "d.go"}},
		{"one before it falls in the third file", "errors.swallowed", panics, nil, "c.go d.go", []string{"a.go", "b.go", "c.go", "d.go"}},
		{"one after it is too slow with the third file", "errors.unclosed", slow, nil, "", []string{"c.go"}},
		{"one before it is too slow with the third file", "errors.swallowed", slow, nil, "", []string{"c.go"}},
		{"one that falls when it has all files", "errors.swallowed", nil, &Join{
			Collect: func(*File) any { return nil }, Done: func(*Project, []Got) Outcome { panic("x") },
		}, "", []string{"a.go", "b.go", "c.go", "d.go"}},
	} {
		owner := Check{Sub: c.owner, Rev: 1, On: true, Langs: []string{"go"}, File: c.file, Join: c.join}
		p, _ := projectOf(files)
		r := newRegistry()
		r.register(asks(c.owner))
		r.register(owner)
		both, at := []Check{asks(c.owner), owner}, 0
		if c.owner < "errors.unclosed" { // as in the catalogue
			both, at = []Check{owner, asks(c.owner)}, 1
		}
		only, err := RunOnly(context.Background(), p, both...)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range []Outcome{resultsOf(t, r, p)[asker].Outcome, only[at].Outcome} {
			if o.State != StateDone || seenBy(o) != c.found || !slices.Equal(o.Unseen, c.doubt) || strings.Contains(o.Partial, c.owner) != (c.doubt != nil) {
				t.Errorf("%s: %s, found %q, unseen %q, partial %q", c.name, o.State, seenBy(o), o.Unseen, o.Partial)
			}
		}
	}
}

// The order the two come in changes nothing.
func TestFileFindings_WhoeverLeansOnAFailedCheckDidNotRun(t *testing.T) {
	for _, owner := range []string{"errors.swallowed", "errors.unclosed"} {
		asks := Check{Sub: "errors.no_timeout", File: func(f *File) []Hit {
			if f.Runs(owner) {
				f.LeavesTo(owner)
				return nil
			}
			return everyFile(f)
		}}
		r := registryOf(asks, Check{Sub: owner, File: func(*File) []Hit { panic("x") }}, Check{Sub: "clean.stubs", File: everyFile})
		found, ran := r.fileFindings(context.Background(), "a.go", "go", []byte("package a\n"), usual)
		if len(found) != 1 || !reflect.DeepEqual(ran, map[string]int{"clean.stubs": 1}) {
			t.Errorf("%s: %+v, ran %v", owner, found, ran)
		}
	}
}

func TestVersion_IsOfTheChecksThatAreOn(t *testing.T) {
	a, b := Check{Sub: "tests.empty", Rev: 1, On: true}, Check{Sub: "tests.disabled", Rev: 1, On: true}
	v := Version([]Check{a, b})
	if !strings.HasPrefix(v, "1-") || len(v) != len("1-ab12cd") {
		t.Errorf("version %q", v)
	}
	if other := Version([]Check{b, a}); other != v {
		t.Errorf("in another order: %s, want %s", other, v)
	}
	off := Check{Sub: "clean.stubs", Rev: 1}
	if other := Version([]Check{a, b, off}); other != v {
		t.Errorf("with one that is off: %s, want %s", other, v)
	}
	a.Rev = 2
	if Version([]Check{a, b}) == v || Version([]Check{b}) == v {
		t.Error("another revision, or a check less, and the same version")
	}
}

// Findings a check made by itself keep the order it gave them.
func TestRun_TheOrderOfAnOutcomeIsTheChecks(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	worst := []arch.Finding{{ID: "z", Sub: "arch.hubs"}, {ID: "a", Sub: "arch.hubs"}}
	got := resultsOf(t, registryOf(Check{Sub: "arch.hubs", Project: func(context.Context, *Project) (Outcome, error) {
		return Outcome{State: StateDone, Findings: worst}, nil
	}}), p)
	if !reflect.DeepEqual(got["arch.hubs"].Outcome.Findings, worst) {
		t.Errorf("%+v", got["arch.hubs"].Outcome.Findings)
	}
}
