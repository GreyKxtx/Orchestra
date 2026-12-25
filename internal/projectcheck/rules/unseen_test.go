package rules

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
)

// parsing finds one thing in every file it could parse.
func parsing(f *File) []Hit {
	var err error
	if f.Language == "go" {
		_, _, err = f.Go()
	} else if slices.Contains(Scripts, f.Language) {
		_, err = f.Tree()
	}
	if err != nil {
		return nil
	}
	return everyFile(f)
}

func TestRun_WhatWasNotLookedAtIsNamed(t *testing.T) {
	big := strings.Repeat("// x\n", MaxFileBytes/5+1)
	files := map[string]string{
		"a.go": "package a\n", "broken.go": "package {", "testdata/broken.go": "package {", "half.ts": "it('a', () => {\n",
		"grown.go": big, "grown_test.go": big, "data.json": big, "wide.go": "\xff\xfep\x00a\x00", "wide.md": "\xff\xfe#\x00", "logo.png": "a\x00b",
		"grown.pb.go": big, "web/fixtures/broken.go": "package {", "web/__fixtures__/broken.go": "package {",
	}
	p, _ := projectOf(files)
	p.Files = append(p.Files, FileInfo{Path: "locked.go", Language: "go", Unreadable: true})
	// Code the graph did not take in has no language.
	files["large.go"] = "package a\n"
	p.Files = append(p.Files, FileInfo{Path: "large.go"})
	join := &Join{Collect: func(f *File) any { return len(parsing(f)) }, Done: func(*Project, []Got) Outcome {
		return Outcome{State: StateDone, Unseen: []string{"its own"}}
	}}
	langs := []string{"go", "typescript"}
	got := resultsOf(t, registryOf(
		Check{Sub: "tests.empty", Langs: langs, File: parsing},
		Check{Sub: "errors.swallowed", Langs: langs, Join: join},
		Check{Sub: "build.missing", Langs: langs, Project: doneProject},
		Check{Sub: "security.secrets", File: silentFile},
		Check{Sub: "ready.ci", Project: doneProject},
	), p)
	const large = "too large to look at: grown.go; not plain text: wide.go; not taken in by the graph: large.go"
	byFile := []string{"broken.go", "grown.go", "grown_test.go", "half.ts", "large.go", "locked.go", "testdata/broken.go", "web/__fixtures__/broken.go", "web/fixtures/broken.go", "wide.go"}
	for sub, want := range map[string]struct {
		unseen  []string
		partial string
	}{
		"tests.empty":      {byFile, "files that could not be read: 1; files that could not be parsed: 1; " + large},
		"errors.swallowed": {append([]string{"broken.go", "grown.go", "grown_test.go", "half.ts", "its own"}, byFile[4:]...), "files that could not be read: 1; files that could not be parsed: 1; " + large},
		"build.missing":    {[]string{"large.go", "locked.go"}, "files that could not be read: 1; not taken in by the graph: large.go"},
		"security.secrets": {[]string{"data.json", "grown.go", "grown_test.go", "locked.go", "wide.go", "wide.md"}, "files that could not be read: 1; too large to look at: grown.go; not plain text: wide.go"},
		// It said nothing of what it reads: it is told, and its line is not cut.
		"ready.ci": {[]string{"large.go", "locked.go"}, ""},
	} {
		if o := got[sub].Outcome; o.State != StateDone || !reflect.DeepEqual(o.Unseen, want.unseen) || o.Partial != want.partial {
			t.Errorf("%s: %s\nunseen  %q\nwant    %q\npartial %q\nwant    %q", sub, o.State, o.Unseen, want.unseen, o.Partial, want.partial)
		}
	}
}

func TestRun_ManyLargeFilesAreNotAllNamed(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	for _, name := range strings.Fields("b c d e f g h") {
		p.Files = append(p.Files, FileInfo{Path: name + ".go"})
	}
	p.Read = func(string) ([]byte, bool) { return []byte("package a\n"), true }
	o := resultsOf(t, registryOf(Check{Sub: "tests.empty", Langs: []string{"go"}, File: silentFile}), p)["tests.empty"].Outcome
	if o.Partial != "not taken in by the graph: b.go, c.go, d.go, e.go, f.go and 2 more" || len(o.Unseen) != 7 {
		t.Errorf("%+v", o)
	}
}

// From the run to the comparison: what a file half edited had is not mended,
// what a deleted one had is.
func TestRun_AKnownFindingOfAnUnseenFileIsNotGone(t *testing.T) {
	r := registryOf(Check{Sub: "tests.empty", File: parsing})
	compared := func(files map[string]string, was arch.Baseline) (arch.Compared, []arch.Finding) {
		p, _ := projectOf(files)
		res := resultsOf(t, r, p)["tests.empty"]
		ran := arch.Ran{Revs: map[string]int{"tests.empty": res.Rev}, Unseen: map[string][]string{"tests.empty": res.Outcome.Unseen}}
		return arch.CompareWithin(res.Outcome.Findings, was, ran), res.Outcome.Findings
	}
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n", "c.ts": "export {}\n"})
	was := arch.BaselineOf(resultsOf(t, r, p)["tests.empty"].Outcome.Findings, arch.Baseline{})
	was.Checks = map[string]int{"tests.empty": 1}
	for name, c := range map[string]struct {
		files map[string]string
		gone  int
	}{
		"half edited": {map[string]string{"a.go": "package a\n", "b.go": "package {", "c.ts": "export {"}, 0},
		"grown":       {map[string]string{"a.go": "package a\n", "b.go": strings.Repeat("// x\n", MaxFileBytes/5+1), "c.ts": "export {}\n"}, 0},
		"deleted":     {map[string]string{"a.go": "package a\n", "c.ts": "export {}\n"}, 1},
	} {
		got, findings := compared(c.files, was)
		if len(got.Gone) != c.gone || len(got.Rechecked) != 0 {
			t.Errorf("%s: %+v, want %d gone", name, got, c.gone)
		}
		for _, f := range findings {
			if f.Status != arch.StatusKnown {
				t.Errorf("%s: %s is %s", name, f.Subject, f.Status)
			}
		}
	}
}

func TestRun_NothingToLookAtSaysWhy(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []FileInfo
		body  string
		why   string
	}{
		{"all unreadable", []FileInfo{{Path: "a.go", Language: "go", Unreadable: true}}, "", "none of the files it looks at could be read"},
		{"all too large for the graph", []FileInfo{{Path: "a.go"}}, "package a\n", "every file it could look at is too large, binary or unreadable"},
		{"all too large", []FileInfo{{Path: "a.go", Language: "go", Lines: 1}}, strings.Repeat("x", MaxFileBytes+1), "every file it could look at is too large, binary or unreadable"},
		{"all binary", []FileInfo{{Path: "a.go", Language: "go", Lines: 1}}, "a\x00", "every file it could look at is too large, binary or unreadable"},
	} {
		p := &Project{Files: c.files, Read: func(string) ([]byte, bool) { return []byte(c.body), true }}
		got := resultsOf(t, registryOf(
			Check{Sub: "tests.empty", Langs: []string{"go"}, File: silentFile},
			Check{Sub: "build.missing", Langs: []string{"go"}, Project: doneProject},
		), p)
		if o := got["tests.empty"].Outcome; o.State != StateNotRun || o.Why != c.why {
			t.Errorf("%s: %+v", c.name, o)
		}
		if o := got["build.missing"].Outcome; c.files[0].Lines == 0 && (o.State != StateNotRun || o.Why != c.why) {
			t.Errorf("%s, a check of the graph: %+v", c.name, o)
		}
	}
	p, _ := projectOf(map[string]string{"logo.png": "a\x00"})
	if o := resultsOf(t, registryOf(Check{Sub: "tests.empty", File: silentFile}), p)["tests.empty"].Outcome; o.State != StateNotRun || !strings.Contains(o.Why, "binary") {
		t.Errorf("nothing but a picture: %+v", o)
	}
}

// calls is a join of two sides in little: a line "call x" wants a line
// "route x" in some file, and a line "bad" is wrong by itself.
func calls(couldHold func(arch.Finding, Unseen) bool, told *[]Unseen) Check {
	type side struct{ calls, routes, bad []string }
	return Check{Sub: "contracts.missing", Rev: 1, Langs: []string{"go", "typescript"}, Join: &Join{
		Collect: func(f *File) any {
			if f.Language == "go" {
				if _, _, err := f.Go(); err != nil {
					return nil
				}
			}
			var s side
			for _, l := range strings.Split(string(f.Src), "\n") {
				if x, ok := strings.CutPrefix(l, "// call "); ok {
					s.calls = append(s.calls, x)
				} else if x, ok := strings.CutPrefix(l, "// route "); ok {
					s.routes = append(s.routes, x)
				} else if l == "// bad" {
					s.bad = append(s.bad, l)
				}
			}
			return s
		},
		Done: func(p *Project, got []Got) Outcome {
			if told != nil {
				*told = p.Unseen
			}
			routes := map[string]bool{}
			for _, g := range got {
				for _, r := range g.Fact.(side).routes {
					routes[r] = true
				}
			}
			o := Outcome{State: StateDone}
			for _, g := range got {
				var hits []Hit
				for _, c := range g.Fact.(side).calls {
					if !routes[c] {
						hits = append(hits, Hit{Kind: "missing_endpoint", Subject: c})
					}
				}
				for range g.Fact.(side).bad {
					hits = append(hits, Hit{Kind: "bad", Subject: "bad"})
				}
				o.Findings = append(o.Findings, FindingsOf("contracts.missing", g.Path, hits)...)
			}
			return o
		},
		CouldHold: couldHold,
	}}
}

// "No route for this call" is not said while a file nobody looked at could
// hold the route.
func TestRun_WhatAnUnseenFileCouldHoldIsNotCalledAbsent(t *testing.T) {
	const client = "// call /a\n// bad\n"
	serverFile := func(f arch.Finding, u Unseen) bool { return f.Kind == "missing_endpoint" && u.Language == "go" }
	big := strings.Repeat("// x\n", MaxFileBytes/5+1)
	for _, c := range []struct {
		name      string
		couldHold func(arch.Finding, Unseen) bool
		files     map[string]string
		found     string
		held      int
		partial   string
		told      []Unseen
	}{
		{"everything seen", serverFile, map[string]string{"c.ts": client, "s.go": "package s\n"}, "/a bad", 0, "", nil},
		{"a broken server", serverFile, map[string]string{"c.ts": client, "s.go": "package {\n// route /a\n"}, "bad", 1,
			"files that could not be parsed: 1; not checked in full, 1 finding kept back: s.go could hold what it misses",
			[]Unseen{{"s.go", "go", "it could not be parsed"}}},
		{"a large server", serverFile, map[string]string{"c.ts": client, "s.go": big}, "bad", 1,
			"too large to look at: s.go; not checked in full, 1 finding kept back: s.go could hold what it misses",
			[]Unseen{{"s.go", "go", "it is too large"}}},
		{"another client", serverFile, map[string]string{"c.ts": client, "d.ts": big}, "/a bad", 0,
			"too large to look at: d.ts", []Unseen{{"d.ts", "typescript", "it is too large"}}},
		{"a join that does not say", nil, map[string]string{"c.ts": client, "d.ts": big}, "", 2,
			"too large to look at: d.ts; not checked in full, 2 findings kept back: d.ts could hold what they miss",
			[]Unseen{{"d.ts", "typescript", "it is too large"}}},
		{"a join that does not say, everything seen", nil, map[string]string{"c.ts": client}, "/a bad", 0, "", nil},
	} {
		p, _ := projectOf(c.files)
		var told []Unseen
		res, err := RunOnly(context.Background(), p, calls(c.couldHold, &told))
		if err != nil {
			t.Fatal(err)
		}
		o := res[0].Outcome
		if o.State != StateDone || seenBy(o) != c.found || len(o.Held) != c.held || o.Partial != c.partial {
			t.Errorf("%s: %s, found %q, held %d\npartial %q\nwant    %q", c.name, o.State, seenBy(o), len(o.Held), o.Partial, c.partial)
		}
		if !reflect.DeepEqual(told, c.told) {
			t.Errorf("%s: Done was told %+v, want %+v", c.name, told, c.told)
		}
		if p.Unseen != nil {
			t.Errorf("%s: the project itself was changed", c.name)
		}
	}
}

func TestRun_EveryReasonAFileIsUnseenIsTold(t *testing.T) {
	files := map[string]string{"half.ts": "it('a', () => {\n", "wide.go": "\xff\xfea\x00", "stuck.go": "package a\n", "left.go": "package a\n"}
	p, _ := projectOf(files)
	for i := range p.Files {
		if p.Files[i].Path == "left.go" {
			p.Files[i].Language = ""
		}
	}
	p.Files = append(p.Files, FileInfo{Path: "locked.go", Language: "go", Unreadable: true})
	var told []Unseen
	c := calls(nil, &told)
	collect := c.Join.Collect
	c.Join.Collect = func(f *File) any {
		switch f.Path {
		case "stuck.go":
			return forever(f)
		case "half.ts":
			_, _ = f.Tree()
		}
		return collect(f)
	}
	most := usual
	most.file = 20 * time.Millisecond
	res, err := runOnly(context.Background(), p, most, []Check{c})
	if err != nil {
		t.Fatal(err)
	}
	want := []Unseen{
		{"half.ts", "typescript", "it could not be parsed in full: a syntax error, or newer than the parser knows"}, {"left.go", "go", "the graph did not take it in, most often for being over 512 KiB"},
		{"locked.go", "go", "it could not be read"}, {"stuck.go", "go", "it took too long"}, {"wide.go", "go", "it is not plain text"},
	}
	if !reflect.DeepEqual(told, want) {
		t.Errorf("told %+v\nwant %+v", told, want)
	}
	var paths []string
	for _, u := range told {
		paths = append(paths, u.Path)
	}
	if o := res[0].Outcome; !reflect.DeepEqual(o.Unseen, paths) {
		t.Errorf("Outcome.Unseen is %v, Done was told %v", o.Unseen, paths)
	}
}

func TestRun_ACouldHoldThatPanicsFailsItsCheck(t *testing.T) {
	p, _ := projectOf(map[string]string{"c.ts": "// call /a\n", "s.go": "package {"})
	res, err := RunOnly(context.Background(), p, calls(func(arch.Finding, Unseen) bool { panic("x") }, nil))
	if err != nil || res[0].Outcome.State != StateFailed || len(res[0].Outcome.Findings) != 0 {
		t.Errorf("%+v, %v", res, err)
	}
}

// forever never ends by itself.
func forever(f *File) []Hit {
	for {
		f.Checkpoint()
		time.Sleep(time.Millisecond)
	}
}

func TestRun_ACheckIsLeftWhenItsTimeIsUp(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	stuckOnA := func(f *File) []Hit {
		if f.Path == "a.go" {
			return forever(f)
		}
		return everyFile(f)
	}
	r := registryOf(Check{Sub: "tests.empty", File: stuckOnA}, Check{Sub: "tests.disabled", File: everyFile})
	most := limits{check: time.Minute, file: 20 * time.Millisecond, parse: time.Second, parseAll: time.Second}
	list, err := r.run(context.Background(), p, most)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range list {
		switch o := res.Outcome; res.Sub.ID {
		case "tests.empty":
			if o.State != StateDone || seenBy(o) != "b.go" || !reflect.DeepEqual(o.Unseen, []string{"a.go"}) || o.Partial != "files that took too long: 1" {
				t.Errorf("the stuck one: %+v", o)
			}
		case "tests.disabled":
			if seenBy(o) != "a.go b.go" {
				t.Errorf("the one beside it: %+v", o)
			}
		}
	}
	if found, ran := r.fileFindings(context.Background(), "a.go", "go", []byte("package a\n"), most); len(found) != 1 || !reflect.DeepEqual(ran, map[string]int{"tests.disabled": 1}) {
		t.Errorf("of one file: %+v, %v", found, ran)
	}
	// Stuck on every file, it is the check that has not run.
	most.file, most.check = time.Minute, 20*time.Millisecond
	res, err := runOnly(context.Background(), p, most, []Check{{Sub: "tests.empty", Rev: 1, File: forever}})
	if err != nil || res[0].Outcome.State != StateNotRun {
		t.Errorf("%+v, %v", res, err)
	}
}

func TestRun_ACheckIsLeftWhenTheRunIsCancelled(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	c := Check{Sub: "tests.empty", Rev: 1, File: forever}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if res, err := RunOnly(ctx, p, c); !errors.Is(err, context.DeadlineExceeded) || res != nil {
		t.Errorf("%+v, %v", res, err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if found, ran := registryOf(c).fileFindings(ctx, "a.go", "go", []byte("package a\n"), usual); len(found)+len(ran) != 0 {
		t.Errorf("%+v, %v", found, ran)
	}
}

// A file slow to parse is one nobody looked at, and many of them do not add up.
func TestRun_ParsingHasALimit(t *testing.T) {
	slow := "x = " + strings.Repeat("a + ", 100_000) + "a\n"
	p, _ := projectOf(map[string]string{"a.ts": slow, "b.ts": slow, "c.ts": "export {}\n"})
	c := Check{Sub: "tests.empty", Rev: 1, Langs: []string{"typescript"}, File: parsing}
	run := func(most limits) Outcome {
		t.Helper()
		res, err := runOnly(context.Background(), p, most, []Check{c})
		if err != nil {
			t.Fatal(err)
		}
		return res[0].Outcome
	}
	if o := run(usual); seenBy(o) != "a.ts b.ts c.ts" {
		t.Fatalf("given time: %+v", o)
	}
	most := usual
	most.parse = time.Millisecond
	if o := run(most); !slices.Contains(o.Unseen, "a.ts") || !slices.Contains(o.Unseen, "b.ts") || !strings.HasPrefix(o.Partial, "files that could not be parsed") {
		t.Errorf("one file: %+v", o)
	}
	most = usual
	most.parseAll = time.Microsecond
	if o := run(most); len(o.Unseen) < 2 {
		t.Errorf("all files: %+v", o)
	}
}

func TestWalk_GoesThroughTheWholeTreeInOrder(t *testing.T) {
	f := newFile(FileInfo{Path: "a.ts", Language: "typescript"}, []byte("f(1, [2, 3]);\ng(4);\n"))
	defer f.close()
	root, err := f.Tree()
	if err != nil {
		t.Fatal(err)
	}
	var want, got []string
	var recurse func(n *sitter.Node)
	recurse = func(n *sitter.Node) {
		want = append(want, n.Type()+" "+n.Content(f.Src))
		for i := range int(n.ChildCount()) {
			recurse(n.Child(i))
		}
	}
	recurse(root)
	f.Walk(root, func(n *sitter.Node) bool { got = append(got, n.Type()+" "+n.Content(f.Src)); return true })
	if len(got) < 15 || !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}

	var numbers []string
	f.Walk(root, func(n *sitter.Node) bool {
		if n.Type() == "number" {
			numbers = append(numbers, n.Content(f.Src))
		}
		return n.Type() != "array"
	})
	if !slices.Equal(numbers, []string{"1", "4"}) {
		t.Errorf("with the array passed over: %v", numbers)
	}
	// Below a node, not beside it.
	f.Walk(root.Child(0), func(n *sitter.Node) bool {
		if strings.HasPrefix(n.Content(f.Src), "g") {
			t.Errorf("from the first statement it came to %q", n.Content(f.Src))
		}
		return true
	})
	f.Walk(nil, func(*sitter.Node) bool { t.Error("visited nothing"); return true })
}

// The walkers stop with the run, wherever in the file they are.
func TestWalkers_StopWhenTheRunIsCancelled(t *testing.T) {
	for name, file := range map[string]struct {
		info FileInfo
		src  string
		walk func(f *File, seen func()) error
	}{
		"Walk": {FileInfo{Path: "a.ts", Language: "typescript"}, "f(1, 2, 3)\n", func(f *File, seen func()) error {
			root, err := f.Tree()
			f.Walk(root, func(*sitter.Node) bool { seen(); return true })
			return err
		}},
		"Inspect": {FileInfo{Path: "a.go", Language: "go"}, "package a\n\nvar x = []int{1, 2, 3}\n", func(f *File, seen func()) error {
			_, tree, err := f.Go()
			f.Inspect(tree, func(ast.Node) bool { seen(); return true })
			return err
		}},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		f := newFile(file.info, []byte(file.src))
		f.ctx = ctx
		visits := 0
		var err error
		why, left := guarded(func() {
			err = file.walk(f, func() {
				if visits++; visits == 3 {
					cancel()
				}
			})
		})
		if visits != 3 || !left || why != "" || err != nil {
			t.Errorf("%s: %d visits after a cancel in the third; left %v, %q, %v", name, visits, left, why, err)
		}
		f.close()
		cancel()
	}
}

// absent is a check that finds a project without a list.txt, or with one that
// says nothing of a.go, in the two forms that can.
func absent(name string, couldHold func(arch.Finding, Unseen) bool) map[string]Check {
	judge := func(p *Project) Outcome {
		o := Outcome{State: StateDone}
		if list, ok := p.Read(name); !ok || !strings.Contains(string(list), "a.go") {
			o.Findings = []arch.Finding{FindingOf("deps.unused", "a.go", 1, Hit{Kind: "unlisted", Line: 1, Subject: "a.go"})}
		}
		return o
	}
	langs := []string{"go"}
	return map[string]Check{
		"a join": {Sub: "deps.unused", Rev: 1, Langs: langs, Join: &Join{
			Collect: func(*File) any { return nil }, Done: func(p *Project, _ []Got) Outcome { return judge(p) }, CouldHold: couldHold,
		}},
		"a check of the project": {Sub: "deps.unused", Rev: 1, Langs: langs, CouldHold: couldHold,
			Project: func(_ context.Context, p *Project) (Outcome, error) { return judge(p), nil }},
	}
}

// A file a check asks for itself and does not get is one nobody looked at. One
// that is not there is not: that it is absent is what the check may find.
func TestRun_AFileACheckReadsItselfCanBeUnseen(t *testing.T) {
	const heldBack = "not checked in full, 1 finding kept back: list.txt could hold what it misses"
	list := func(f arch.Finding, u Unseen) bool { return u.Path == "list.txt" }
	for _, c := range []struct {
		name      string
		reads     string
		list      string // "" for none
		locked    bool
		couldHold func(arch.Finding, Unseen) bool
		found     string
		unseen    []string
		partial   string
	}{
		{"it is listed", "list.txt", "a.go", false, nil, "", nil, ""},
		{"it is not", "list.txt", "b.go", false, nil, "a.go", nil, ""},
		{"there is no list", "list.txt", "", false, nil, "a.go", nil, ""},
		{"it cannot be read", "list.txt", "a.go", true, nil, "", []string{"list.txt"}, "files that could not be read: 1; " + heldBack},
		{"it cannot be read, and the check says so", "list.txt", "a.go", true, list, "", []string{"list.txt"}, "files that could not be read: 1; " + heldBack},
		{"it is called by another name", "sub/../list.txt", "a.go", true, nil, "", []string{"list.txt"}, "files that could not be read: 1; " + heldBack},
		{"it is too large", "list.txt", "a.go" + strings.Repeat("\n", MaxFileBytes), false, nil, "", []string{"list.txt"}, "too large to look at: list.txt; " + heldBack},
		{"it is in UTF-16", "list.txt", "\xff\xfea\x00.\x00g\x00o\x00", false, nil, "", []string{"list.txt"}, "not plain text: list.txt; " + heldBack},
		{"it does not matter", "list.txt", "a.go", true, func(arch.Finding, Unseen) bool { return false }, "a.go", []string{"list.txt"}, "files that could not be read: 1"},
	} {
		for form, check := range absent(c.reads, c.couldHold) {
			files := map[string]string{"a.go": "package a\n"}
			if c.list != "" {
				files["list.txt"] = c.list
			}
			p, _ := projectOf(files)
			read := p.Read
			p.Read = func(name string) ([]byte, bool) {
				if name = path.Clean(name); c.locked && name == "list.txt" {
					return nil, false
				}
				return read(name)
			}
			res, err := RunOnly(context.Background(), p, check)
			if err != nil {
				t.Fatal(err)
			}
			held := 0
			if strings.Contains(c.partial, heldBack) {
				held = 1
			}
			if o := res[0].Outcome; o.State != StateDone || seenBy(o) != c.found || !slices.Equal(o.Unseen, c.unseen) || o.Partial != c.partial || len(o.Held) != held {
				t.Errorf("%s, %s: %s, found %q, held %d, unseen %q\npartial %q\nwant    %q", form, c.name, o.State, seenBy(o), len(o.Held), o.Unseen, o.Partial, c.partial)
			}
		}
	}
}

// "It is not about this project" is said of what is not there as well.
func TestRun_NotApplicableForWantOfAFileIsNotRun(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "list.txt": "x"})
	read := p.Read
	p.Read = func(name string) ([]byte, bool) {
		if name == "list.txt" {
			return nil, false
		}
		return read(name)
	}
	about := func(p *Project) bool { _, ok := p.Read("list.txt"); return ok }
	r := registryOf(Check{Sub: "db.keys", File: silentFile}, Check{Sub: "deps.unused", Project: func(_ context.Context, p *Project) (Outcome, error) {
		if !about(p) {
			return Outcome{State: StateNotApplicable, Why: "there is no list"}, nil
		}
		return Outcome{State: StateDone}, nil
	}})
	r.registerCondition("db", Condition{Holds: func(p *Project, _ []Got) bool { return about(p) }})
	got := resultsOf(t, r, p)
	if o := got["deps.unused"].Outcome; o.State != StateNotRun || o.Why != "could not look at list.txt (it could not be read)" {
		t.Errorf("a check: %+v", o)
	}
	if o := got["db.keys"].Outcome; o.State != StateNotRun || o.Why != "could not tell whether it is about this project: could not look at list.txt (it could not be read)" {
		t.Errorf("a condition: %+v", o)
	}
	p, _ = projectOf(map[string]string{"a.go": "package a\n"})
	if got := resultsOf(t, r, p); len(got["deps.unused"].Outcome.State)+len(got["db.keys"].Outcome.State) != 0 {
		t.Errorf("without a list: %+v, %+v", got["deps.unused"], got["db.keys"])
	}
}

// A Project check is told of every file nobody can look at, in whatever
// language, and is shown none: no file is read for it but code the graph left
// out. Its line is cut for the languages it reads.
func TestRun_AProjectCheckIsToldOfEveryUnseenFile(t *testing.T) {
	p, reads := projectOf(map[string]string{"b.ts": "export {}\n", "README.md": "# A\n", "logo.png": "a\x00", "left.py": "x = 1\n"})
	for i := range p.Files {
		if p.Files[i].Path == "left.py" {
			p.Files[i].Language = ""
		}
	}
	p.Files = append(p.Files, FileInfo{Path: "go.mod", Unreadable: true}, FileInfo{Path: "locked.ts", Language: "typescript", Unreadable: true})
	want := []Unseen{{"go.mod", "", "it could not be read"}, {"left.py", "python", "the graph did not take it in, most often for being over 512 KiB"}, {"locked.ts", "typescript", "it could not be read"}}
	for partial, langs := range map[string][]string{"": nil, "files that could not be read: 1": Scripts} {
		var told []Unseen
		clear(reads)
		res, err := RunOnly(context.Background(), p, Check{Sub: "build.missing", Rev: 1, Langs: langs, Project: func(_ context.Context, p *Project) (Outcome, error) {
			told = p.Unseen
			return Outcome{State: StateDone}, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(told, want) {
			t.Errorf("of %v it was told %+v\nwant %+v", langs, told, want)
		}
		if o := res[0].Outcome; !slices.Equal(o.Unseen, []string{"go.mod", "left.py", "locked.ts"}) || o.Partial != partial {
			t.Errorf("of %v: %+v, want partial %q", langs, o, partial)
		}
		if !reflect.DeepEqual(reads, map[string]int{"left.py": 1}) {
			t.Errorf("of %v: reads %v", langs, reads)
		}
	}
}

// What a check could make nothing of, it says itself, and it is asked of it
// like of the rest. What it says it held is not taken from it.
func TestRun_AProjectCheckMayNameWhatItCouldNotJudge(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n", "package.json": "{"})
	var asked []Unseen
	couldHold := func(_ arch.Finding, u Unseen) bool { asked = append(asked, u); return true }
	outcome := Outcome{State: StateDone, Unseen: []string{"package.json"}, Held: []string{"its own"},
		Findings: []arch.Finding{FindingOf("deps.unused", "a.go", 1, Hit{Kind: "x"})}}
	project := func(context.Context, *Project) (Outcome, error) { return outcome, nil }
	res, err := RunOnly(context.Background(), p, Check{Sub: "deps.unused", Rev: 1, CouldHold: couldHold, Project: project})
	if err != nil {
		t.Fatal(err)
	}
	if o := res[0].Outcome; len(o.Findings) != 0 || !slices.Equal(o.Held, []string{outcome.Findings[0].ID}) ||
		o.Partial != "not checked in full, 1 finding kept back: package.json could hold what it misses" {
		t.Errorf("%+v", o)
	}
	if !reflect.DeepEqual(asked, []Unseen{{"package.json", "", "the check could make nothing of it"}}) {
		t.Errorf("asked of %+v", asked)
	}
	outcome.Unseen = nil
	res, err = RunOnly(context.Background(), p, Check{Sub: "deps.unused", Rev: 1, Project: project})
	if err != nil {
		t.Fatal(err)
	}
	if o := res[0].Outcome; len(o.Findings) != 1 || len(o.Held) != 0 || o.Partial != "" {
		t.Errorf("with nothing unseen: %+v", o)
	}
}

func TestRun_ACheckMayReadFromManyGoroutines(t *testing.T) {
	p := &Project{Read: func(string) ([]byte, bool) { return nil, false }}
	var want []string
	for i := range 50 {
		want = append(want, fmt.Sprintf("f%02d.txt", i))
		p.Files = append(p.Files, FileInfo{Path: want[i]})
	}
	res, err := RunOnly(context.Background(), p, Check{Sub: "deps.unused", Rev: 1, Project: func(_ context.Context, p *Project) (Outcome, error) {
		var wg sync.WaitGroup
		for _, f := range p.Files {
			for range 2 {
				wg.Add(1)
				go func() { defer wg.Done(); p.Read(f.Path) }()
			}
		}
		wg.Wait()
		return Outcome{State: StateDone}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if o := res[0].Outcome; !slices.Equal(o.Unseen, want) || o.Partial != "files that could not be read: 50" {
		t.Errorf("%+v", o)
	}
}

// Whether a line is about a project may lie in a file nobody could look at.
// Then it does not vanish: it says so. A file that cannot matter by its
// language, and a fixture, bring up no line.
func TestRun_ALineIsNotLeftOutForAFileNobodyLookedAt(t *testing.T) {
	const client, server, neither = "// call\n", "// route\n", "export {}\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		state State // "" when the line is not shown
		why   string
	}{
		{"two sides", map[string]string{"c.ts": client, "s.go": "package s\n" + server}, StateDone, ""},
		{"no server", map[string]string{"c.ts": client, "s.go": "package s\n"}, "", ""},
		{"a server that does not parse", map[string]string{"c.ts": client, "s.go": "package {\n" + server}, StateNotRun, "s.go (it could not be parsed)"},
		{"a server with syntax errors", map[string]string{"c.ts": client, "s.ts": "app.get('/a', () => {\n"}, StateNotRun, "s.ts (it could not be parsed in full: a syntax error, or newer than the parser knows)"},
		{"a server too large", map[string]string{"c.ts": client, "s.go": strings.Repeat("// x\n", MaxFileBytes/5+1)}, StateNotRun, "s.go (it is too large)"},
		{"no server, and a file of another language", map[string]string{"c.ts": client, "locked.py": "", "locked.png": ""}, "", ""},
		{"no server, and fixtures that do not parse", map[string]string{"c.ts": client, "testdata/a.go": "package {", "testdata/b.ts": "it('a', () => {\n",
			"web/fixtures/c.ts": "it('a', () => {\n", "web/__fixtures__/d.go": "package {"}, "", ""},
	} {
		p, _ := projectOf(c.files)
		for i, f := range p.Files {
			p.Files[i].Unreadable = strings.HasPrefix(f.Path, "locked")
		}
		langs := []string{"go", "typescript"}
		collect := func(f *File) any {
			if parsing(f) == nil {
				return nil
			}
			return string(f.Src)
		}
		sides := func(got []Got) bool {
			calls, routes := false, false
			for _, g := range got {
				calls = calls || strings.Contains(g.Fact.(string), client)
				routes = routes || strings.Contains(g.Fact.(string), server)
			}
			return calls && routes
		}
		r := registryOf(Check{Sub: "contracts.missing", Langs: langs, File: silentFile}, Check{Sub: "errors.unclosed", Langs: langs, Join: &Join{
			Collect: collect, Done: func(_ *Project, got []Got) Outcome {
				if !sides(got) {
					return Outcome{State: StateNotApplicable, Why: "one side"}
				}
				return Outcome{State: StateDone}
			},
		}})
		r.registerCondition("sides", Condition{Langs: langs, Collect: collect, Holds: func(_ *Project, got []Got) bool { return sides(got) }})
		got := resultsOf(t, r, p)
		for sub, before := range map[string]string{"contracts.missing": "could not tell whether it is about this project: could not look at ", "errors.unclosed": "could not look at "} {
			why := c.why
			if why != "" {
				why = before + why
			}
			if o := got[sub].Outcome; o.State != c.state || o.Why != why {
				t.Errorf("%s: %s: %q, %q, want %q, %q", c.name, sub, o.State, o.Why, c.state, why)
			}
		}
	}
}

// A condition, or a check of the project, that asks the graph alone is no
// surer of it: what is missing there in its languages may be in such a file.
func TestRun_ALineIsNotLeftOutForAFileTheGraphMisses(t *testing.T) {
	for name, c := range map[string]struct {
		langs []string
		left  string
		state State
	}{
		"its language":              {[]string{"go"}, "db.go", StateNotRun},
		"another language":          {[]string{"go"}, "db.py", ""},
		"it does not say of which":  {nil, "db.go", ""},
		"its language, a test only": {[]string{"go"}, "db_test.go", ""},
	} {
		p, _ := projectOf(map[string]string{"a.go": "package a\n", c.left: "x\n"})
		for i, f := range p.Files {
			if f.Path == c.left {
				p.Files[i].Language = ""
			}
		}
		r := registryOf(Check{Sub: "db.keys", File: silentFile}, Check{Sub: "deps.unused", Langs: c.langs, Project: func(context.Context, *Project) (Outcome, error) {
			return Outcome{State: StateNotApplicable}, nil
		}})
		r.registerCondition("db", Condition{Langs: c.langs, Holds: func(*Project, []Got) bool { return false }})
		got := resultsOf(t, r, p)
		for _, sub := range []string{"db.keys", "deps.unused"} {
			if o := got[sub].Outcome; o.State != c.state || c.state != "" && !strings.Contains(o.Why, "could not look at "+c.left+" (the graph did not take it in, most often for being over 512 KiB)") {
				t.Errorf("%s: %s: %+v", name, sub, o)
			}
		}
	}
}

// What a hub and a cycle may rest on is told by the name of a file.
func TestIsCode(t *testing.T) {
	for file, want := range map[string]bool{"core/b.go": true, "web/a.tsx": true, "go.sum": false, "package-lock.json": false, "logo.png": false} {
		if IsCode(file) != want {
			t.Errorf("%s: %v", file, !want)
		}
	}
}

// long is a loop that a Checkpoint has to end, and that ends by itself all the
// same, for a test that fails and does not hang.
func long(p *Project) {
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		p.Checkpoint()
	}
}

func TestRun_TheLastStepHasTheTimeOfItsCheck(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	most := usual
	most.check = 30 * time.Millisecond
	collect := func(f *File) any { return f.Path }
	join := func(before time.Duration, done func(*Project)) Check {
		return Check{Sub: "tests.empty", Rev: 1, Join: &Join{
			Collect: func(f *File) any { time.Sleep(before); return f.Path },
			Done: func(p *Project, _ []Got) Outcome {
				done(p)
				return Outcome{State: StateDone, Findings: []arch.Finding{{ID: "x"}}}
			},
		}}
	}
	for name, c := range map[string]Check{
		"a Join":               join(0, long),
		"what Collect left it": join(20*time.Millisecond, func(p *Project) { time.Sleep(15 * time.Millisecond); p.Checkpoint() }),
		"a check of the project": {Sub: "tests.empty", Rev: 1, Project: func(_ context.Context, p *Project) (Outcome, error) {
			long(p)
			return Outcome{State: StateDone, Findings: []arch.Finding{{ID: "x"}}}, nil
		}},
	} {
		start := time.Now()
		res, err := runOnly(context.Background(), p, most, []Check{c})
		if o := res[0].Outcome; err != nil || o.State != StateNotRun || !strings.Contains(o.Why, "longer than 30ms") || len(o.Findings) != 0 {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s took %s", name, took)
		}
	}
	// A condition is asked with every check off, too.
	holds := func(p *Project, _ []Got) bool { long(p); return true }
	r := registryOf()
	r.registerCondition("sides", Condition{Langs: []string{"go"}, Collect: collect, Holds: holds})
	start := time.Now()
	list, err := r.run(context.Background(), p, most)
	if took := time.Since(start); err != nil || took > time.Second {
		t.Errorf("a condition took %s, %v", took, err)
	}
	shown := false
	for _, res := range list {
		shown = shown || res.Sub.ID == "contracts.missing" && res.Outcome.State == StateNotBuilt
	}
	if !shown {
		t.Error("a line nobody can tell the use of is left out")
	}
	r = registryOf(Check{Sub: "contracts.missing", File: everyFile})
	r.registerCondition("sides", Condition{Langs: []string{"go"}, Collect: collect, Holds: holds})
	if list, err = r.run(context.Background(), p, most); err != nil {
		t.Fatal(err)
	}
	for _, res := range list {
		if o := res.Outcome; res.Sub.ID == "contracts.missing" && (o.State != StateNotRun || !strings.Contains(o.Why, "longer than 30ms")) {
			t.Errorf("%+v", o)
		}
	}
}

func TestRun_TheLastStepIsLeftWhenTheRunIsCancelled(t *testing.T) {
	p, _ := projectOf(map[string]string{"a.go": "package a\n"})
	ctx, cancel := context.WithCancel(context.Background())
	c := Check{Sub: "tests.empty", Rev: 1, Join: &Join{Collect: func(*File) any { return 1 }, Done: func(p *Project, _ []Got) Outcome {
		cancel()
		long(p)
		return Outcome{State: StateDone}
	}}}
	start := time.Now()
	if _, err := RunOnly(ctx, p, c); !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}

// One word for what a fixture is: a folder of these names, in any case.
func TestIsFixture_IsAFolderInAnyCase(t *testing.T) {
	for file, want := range map[string]bool{"a/testdata/x.go": true, "a/TestData/x.go": true, "Fixtures/x.go": true, "a/fixtures": false, "a/x.go": false, "test/x.go": false} {
		if got := isFixture(file); got != want || want && !IsTestFile(file) {
			t.Errorf("%s: %v", file, got)
		}
	}
}
