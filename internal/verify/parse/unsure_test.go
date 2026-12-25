package parse

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// What a program printed never makes a result look better than the command's
// exit code allows.

func exited(code int) func() int { return func() int { return code } }

func unfinished(run TestRun) string {
	var names []string
	for _, f := range run.Unfinished {
		names = append(names, f.Test)
	}
	return strings.Join(names, " ")
}

func TestGoTest_TestsThatNeverEndedAreTold(t *testing.T) {
	for _, tc := range []struct {
		name, out  string
		failed     string
		unfinished string
	}{
		{"two hang and one fails", sample(t, "go_test_hang.jsonl"), "TestC", "TestA TestB"},
		{"two run when the package fails", ev("fail", "p", "TestA", "") + ev("run", "p", "TestB", "") + ev("run", "p", "TestC", "") + ev("fail", "p", "", ""),
			"TestA", "TestB TestC"},
		{"the package passes", ev("run", "p", "TestA", "") + ev("pass", "p", "", ""), "", "TestA"},
		{"a subtest, and its parent with it", ev("run", "p", "TestA", "") + ev("run", "p", "TestA/x", "") + ev("pass", "p", "", ""), "", "TestA/x"},
		{"the output is cut", ev("run", "p", "TestA", ""), "", "TestA"},
		{"one panics beside another", ev("run", "p", "TestA", "") + ev("run", "p", "TestB", "") + ev("output", "p", "TestB", "panic: no\n") +
			ev("output", "p", "TestB", "goroutine 7 [running]:\n") + ev("fail", "p", "", ""), "TestB", "TestA"},
		// It printed a panic it caught; who ended the package is not known.
		{"one has caught a panic", ev("run", "p", "TestA", "") + ev("output", "p", "TestA", "panic: caught\n") + ev("run", "p", "TestB", "") + ev("fail", "p", "", ""),
			"", "TestA TestB"},
		{"one has caught a panic with its stack", ev("run", "p", "TestA", "") + ev("output", "p", "TestA", "panic: caught\n") +
			ev("output", "p", "TestA", "goroutine 7 [running]:\n") + ev("run", "p", "TestB", "") + ev("output", "p", "TestB", "bye\n") + ev("fail", "p", "", ""),
			"", "TestA TestB"},
		{"one has caught a panic, and time runs out", ev("run", "p", "TestA", "") + ev("run", "p", "TestB", "") + ev("output", "p", "TestA", "panic: caught\n") +
			ev("output", "p", "TestA", "panic: test timed out after 2s\n") + ev("output", "p", "TestA", "goroutine 7 [running]:\n") + ev("fail", "p", "", ""),
			"", "TestA TestB"},
	} {
		run := goTest(t, tc.out, "")
		var failed []string
		for _, f := range run.Failures {
			failed = append(failed, f.Test)
		}
		if got := strings.Join(failed, " "); got != tc.failed || unfinished(run) != tc.unfinished || !run.Truncated {
			t.Errorf("%s: failed %q, unfinished %q, truncated %v; want %q, %q, true", tc.name, got, unfinished(run), run.Truncated, tc.failed, tc.unfinished)
		}
	}
}

func TestGoTest_WordsAreNoBuild(t *testing.T) {
	// A benchmark has no end in a good run; and TestMain prints the go
	// command's words about a build after a test that failed.
	run := goTest(t, sample(t, "go_test_words.jsonl"), "")
	if run.Passed != 1 || run.Failed != 1 || run.Packages != 2 || len(run.NotBuilt) != 0 || len(run.Unfinished) != 0 || run.Truncated {
		t.Errorf("run = %+v", run)
	}
	const words = "FAIL\tp [build failed]\n"
	good := goTest(t, ev("run", "p", "TestA", "")+ev("pass", "p", "TestA", "")+ev("output", "p", "", words)+ev("pass", "p", "", ""), "")
	if good.Passed != 1 || len(good.NotBuilt) != 0 {
		t.Errorf("a good package: %+v", good)
	}
	// Nor is it a build when the package has more to say.
	main := goTest(t, ev("output", "p", "", "no database\n")+ev("output", "p", "", words)+ev("output", "p", "", "FAIL\tp\t0.1s\n")+ev("fail", "p", "", ""), "")
	if main.Failed != 1 || len(main.NotBuilt) != 0 {
		t.Errorf("a TestMain that gave up: %+v", main)
	}
	old := goTest(t, ev("output", "p", "", words)+ev("fail", "p", "", ""), "")
	same(t, "not built", old.NotBuilt, []Diagnostic{{Package: "p", Message: "the package does not build"}})
}

func TestGo_AFailedBuildIsNeverAnEmptyList(t *testing.T) {
	const noMain = "runtime.main_main·f: function main is undeclared in the main package"
	for _, tc := range []struct {
		name, out string
		want      []Diagnostic
	}{
		{"no main", "# example.com/shop/nomain\n" + noMain + "\n", []Diagnostic{{Package: "example.com/shop/nomain", Message: noMain}}},
		{"two packages in a folder", "found packages a (a.go) and b (b.go) in /work/two\n", []Diagnostic{{Message: "found packages a (a.go) and b (b.go) in /work/two"}}},
		{"no files", "no Go files in /work/x\n", []Diagnostic{{Message: "no Go files in /work/x"}}},
		{"nothing but tests", "example.com/shop/a: no non-test Go files in /work/a\n", []Diagnostic{{Message: "example.com/shop/a: no non-test Go files in /work/a"}}},
		{"outside", "directory ../.. outside main module or its selected dependencies\n", []Diagnostic{{Message: "directory ../.. outside main module or its selected dependencies"}}},
		{"a pattern", "pattern ./...: directory prefix . does not contain main module\n", []Diagnostic{{Message: "pattern ./...: directory prefix . does not contain main module"}}},
		{"no folder", "stat /work/x: directory not found\n", []Diagnostic{{Message: "stat /work/x: directory not found"}}},
		{"no package", "package nosuch is not in std (/go/src/nosuch)\n", []Diagnostic{{Message: "package nosuch is not in std (/go/src/nosuch)"}}},
		{"the end of the tests is not of the heading", "# p\na.go:1:2: undefined: x\nFAIL\tp [build failed]\nok  \tq\t0.1s\nFAIL\n",
			[]Diagnostic{{File: "a.go", Line: 1, Col: 2, Package: "p", Message: "undefined: x"}}},
		{"unknown words", "\x1b[31mkilled\x1b[0m\n", []Diagnostic{{Message: "killed"}}},
		{"unknown words beside known ones", "a.go:1:2: undefined: x\ncollect2: ld returned 1\n", []Diagnostic{{File: "a.go", Line: 1, Col: 2, Message: "undefined: x"}, {Message: "collect2: ld returned 1"}}},
		{"no word", "", []Diagnostic{{Message: "the command failed (exit code 1) and said nothing"}}},
	} {
		same(t, tc.name, Go(tc.out, "", 1), tc.want)
	}
	// A linker warns, and the program is built.
	same(t, "a warning", Go("# p\nld: warning: ignoring duplicate libraries: '-lm'\n", "", 0), []Diagnostic(nil))
	same(t, "tsc", TSC("Killed\n", "", 137), []Diagnostic{{Message: "the command failed (exit code 137):\nKilled"}})
	if got := Go(strings.Repeat("я", 1<<20), "", 1); len(got) != 1 || len(got[0].Message) > maxMessage || !printable(got[0].Message) {
		t.Errorf("long unknown words: %d diagnostics", len(got))
	}
}

func TestGoTest_EveryBrokenBuildIsNamed(t *testing.T) {
	const unbuilt = "the package does not build"
	build := func(pkg, words string) string {
		return fmt.Sprintf(`{"ImportPath":%q,"Action":"build-output","Output":%q}`+"\n", pkg, words)
	}
	broken := func(pkg string) string { return fmt.Sprintf(`{"ImportPath":%q,"Action":"build-fail"}`+"\n", pkg) }

	run := goTest(t, broken("q [q.test]")+build("p", "?\n")+broken("p"), "")
	same(t, "without a word", run.NotBuilt, []Diagnostic{{Package: "p", Message: unbuilt}, {Package: "q", Message: unbuilt}})
	run = goTest(t, build("p", "# p\nlink: duplicated definition of symbol x\n")+broken("p")+
		`{"Action":"fail","Package":"p","FailedBuild":"p"}`+"\n", "")
	same(t, "in the linker's words", run.NotBuilt, []Diagnostic{{Package: "p", Message: "link: duplicated definition of symbol x"}})
}

func TestGoTest_AStreamThatTellsNothingSaysSo(t *testing.T) {
	for name, out := range map[string]string{
		"empty":                   "",
		"plain text":              "FAIL\nexit status 1\nFAIL\tp\t0.1s\n",
		"no package in the event": ev("fail", "", "TestA", "") + ev("pass", "p", "", ""),
		"no event":                "{}\n" + ev("pass", "p", "", ""),
	} {
		if run := goTest(t, out, ""); !run.Truncated {
			t.Errorf("%s: %+v", name, run)
		}
	}
}

func TestGoTest_TheExitCodeHasTheLastWord(t *testing.T) {
	read := func(out string, code int) TestRun {
		run, err := GoTest(strings.NewReader(out), "", exited(code))
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	good := ev("run", "p", "TestA", "") + ev("pass", "p", "TestA", "") + ev("pass", "p", "", "")
	if run := read(good, 0); run.Truncated || run.Passed != 1 {
		t.Errorf("a good run: %+v", run)
	}
	if run := read(good, 1); !run.Truncated {
		t.Errorf("all is well, and the command failed: %+v", run)
	}
	// Then what the go command said beside the events is the answer.
	run := read("go: updates to go.mod needed\n"+good, 1)
	same(t, "not built", run.NotBuilt, []Diagnostic{{Message: "updates to go.mod needed"}})

	// But a warning may be all it said, and the reason is not known.
	if run := read("# example.com/c\nx.c:12:5: warning: unused variable\n"+good, 1); !run.Truncated {
		t.Errorf("a warning is taken for the reason: %+v", run)
	}

	// The code is asked for when the stream has ended, and once.
	in, asked := strings.NewReader(good), 0
	if _, err := GoTest(in, "", func() int {
		if asked++; in.Len() != 0 {
			t.Error("asked before the end")
		}
		return 0
	}); err != nil || asked != 1 {
		t.Errorf("asked %d times, %v", asked, err)
	}
}

func TestGoCover_NamesAreBounded(t *testing.T) {
	const line = "/x.go:3.1,5.2 1 1\n"
	if got, err := GoCover(strings.NewReader("mode: set\n"+strings.Repeat("p", maxPath)+line), shopDir); err == nil {
		t.Errorf("a name over the bound: %v", got)
	}
	pr, pw := io.Pipe()
	go func() {
		_, err := io.WriteString(pw, "mode: set\n")
		pad := strings.Repeat("p", 900)
		for i := 0; i < 20_000 && err == nil; i++ {
			_, err = fmt.Fprintf(pw, "%s%d%s", pad, i, line)
		}
		pw.Close()
	}()
	got, err := GoCover(pr, shopDir)
	pr.Close()
	if err == nil || got != nil {
		t.Errorf("18 MB of names: %v, %v", len(got), err)
	}
}

func TestGoCover_ALastLineWithoutItsEndIsCut(t *testing.T) {
	for _, in := range []string{"mode: set", "mode: set\np/x.go:3.1,5.2 1 1\np/x.go:7.1,9.2 1 1"} {
		if got, err := GoCover(strings.NewReader(in), shopDir); err == nil || got != nil {
			t.Errorf("%q: %v, %v", in, got, err)
		}
	}
}

func TestClean_TitlesWithoutAnEndAreReadOnce(t *testing.T) {
	line := strings.Repeat("\x1b]", 4000) + " a.go:"
	out := strings.Repeat(line+"\n", 1000)
	begun := time.Now()
	clean(out)
	if took := time.Since(begun); took > time.Second {
		t.Errorf("8 MB took %v", took)
	}
	if got := clean("\x1b]no end\n\x1b]0;title\x07text"); got != "no end\ntext" {
		t.Errorf("clean = %q", got)
	}
}

func TestClean_WhatIsNotSeenIsTakenOut(t *testing.T) {
	if got := clean("a\u202eog.x\u200b\u2028\u2066\u061c\u00ad\U000e0041b"); got != "aog.xb" {
		t.Errorf("clean = %q", got)
	}
	// A joiner is part of a word in some scripts.
	if got := clean("می\u200cخواهم"); got != "می\u200cخواهم" {
		t.Errorf("clean = %q", got)
	}
}

// Without what is not seen the name is another file's.
func TestDiagnostics_ANameWithUnseenLettersIsNoFile(t *testing.T) {
	same(t, "go", Go("a\u200b.go:1:2: undefined: x\n\x1b[31mb.go\x1b[0m:1:2: undefined: y\n", "", 1),
		[]Diagnostic{{Message: "undefined: x"}, {File: "b.go", Line: 1, Col: 2, Message: "undefined: y"}})
	same(t, "tsc", TSC("a\u202e.ts(1,2): error TS1: x\n", "", 1), []Diagnostic{{Message: "TS1: x"}})
	const pkg = "example.com/shop/a"
	run := goTest(t, ev("run", pkg, "TestA", "")+ev("output", pkg, "TestA", "    a\u200b_test.go:9: wrong\n")+ev("fail", pkg, "TestA", "")+ev("fail", pkg, "", ""), moduleRoot(t))
	if f := run.Failures[0]; f.File != "" || f.Line != 0 {
		t.Errorf("failure = %+v", f)
	}
}

func TestGoTest_ASecondRunThatHangsIsTold(t *testing.T) {
	run := goTest(t, ev("run", "p", "TestA", "")+ev("fail", "p", "TestA", "")+ev("run", "p", "TestA", "")+ev("fail", "p", "", ""), "")
	if run.Failed != 1 || unfinished(run) != "TestA" || !run.Truncated {
		t.Errorf("run = %+v", run)
	}
	run = goTest(t, ev("run", "p", "TestA", "")+ev("fail", "p", "TestA", "")+ev("run", "p", "TestA", "")+ev("pass", "p", "TestA", "")+ev("fail", "p", "", ""), "")
	if run.Failed != 1 || len(run.Unfinished) != 0 || run.Truncated {
		t.Errorf("both ended: %+v", run)
	}
}
