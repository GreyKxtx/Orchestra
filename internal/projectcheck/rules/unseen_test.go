package rules

import (
	"context"
	"errors"
	"go/ast"
	"reflect"
	"slices"
	"strings"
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
		"grown.pb.go": big,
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
	const large = "too large to look at: grown.go, large.go, wide.go"
	byFile := []string{"broken.go", "grown.go", "grown_test.go", "half.ts", "large.go", "locked.go", "testdata/broken.go", "wide.go"}
	for sub, want := range map[string]struct {
		unseen  []string
		partial string
	}{
		"tests.empty":      {byFile, "files that could not be read: 1; files that could not be parsed: 1; " + large},
		"errors.swallowed": {append([]string{"broken.go", "grown.go", "grown_test.go", "half.ts", "its own"}, byFile[4:]...), "files that could not be read: 1; files that could not be parsed: 1; " + large},
		"build.missing":    {[]string{"large.go", "locked.go"}, "files that could not be read: 1; too large to look at: large.go"},
		"security.secrets": {[]string{"data.json", "grown.go", "grown_test.go", "locked.go", "wide.go", "wide.md"}, "files that could not be read: 1; too large to look at: grown.go, wide.go"},
		"ready.ci":         {nil, ""},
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
	if o.Partial != "too large to look at: b.go, c.go, d.go, e.go, f.go and 2 more" || len(o.Unseen) != 7 {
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
	// Stuck on every file, it is the check that has failed.
	most.file, most.check = time.Minute, 20*time.Millisecond
	res, err := runOnly(context.Background(), p, most, []Check{{Sub: "tests.empty", Rev: 1, File: forever}})
	if err != nil || res[0].Outcome.State != StateFailed {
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
