package parse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"
)

// goTest reads out as of a command that failed when out says so.
func goTest(t *testing.T, out, root string) TestRun {
	t.Helper()
	code := 0
	if strings.Contains(out, `"Action":"fail"`) || strings.Contains(out, `"Action":"build-fail"`) || strings.HasPrefix(out, "go: ") {
		code = 1
	}
	run, err := GoTest(strings.NewReader(out), root, exited(code))
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func failure(t *testing.T, run TestRun, pkg, test string) TestFailure {
	t.Helper()
	for _, f := range run.Failures {
		if f.Package == pkg && f.Test == test {
			return f
		}
	}
	t.Fatalf("no failure of %s %s among %+v", pkg, test, run.Failures)
	return TestFailure{}
}

// ev is one line of the stream; output may be empty.
func ev(action, pkg, test, output string) string {
	b, _ := json.Marshal(testEvent{Action: action, Package: pkg, Test: test, Output: output})
	return string(b) + "\n"
}

func TestGoTest_CountsSubtestsOnce(t *testing.T) {
	run := goTest(t, sample(t, "go_test.jsonl"), moduleRoot(t))
	if run.Passed != 4 || run.Failed != 5 || run.Skipped != 1 || run.Packages != 10 || run.Truncated {
		t.Errorf("passed %d, failed %d, skipped %d, packages %d, truncated %v; want 4, 5, 1, 10, false",
			run.Passed, run.Failed, run.Skipped, run.Packages, run.Truncated)
	}
	var calc []string
	for _, f := range run.Failures {
		if f.Package == "example.com/shop/calc" {
			calc = append(calc, f.Test)
		}
	}
	// The second fails by itself, after a subtest that is fine.
	same(t, "failures of calc", calc, []string{"TestAdd/large/even", "TestAfterItsSubtests"})

	even := failure(t, run, "example.com/shop/calc", "TestAdd/large/even")
	if even.File != "calc/calc_test.go" || even.Line != 15 {
		t.Errorf("place = %s:%d, want the line that failed, not the one that logged", even.File, even.Line)
	}
	if want := "    calc_test.go:14: trying\n    calc_test.go:15: got 3, want 4\n--- FAIL: TestAdd/large/even (0.00s)"; even.Output != want {
		t.Errorf("output = %q, want %q", even.Output, want)
	}
}

// A name may have a slash of its own, and nobody but its parent's name tells.
func TestGoTest_ASlashInTheNameIsNoTest(t *testing.T) {
	run := goTest(t, ev("run", "p", "TestA", "")+ev("run", "p", "TestA/x/y", "")+ev("run", "p", "TestA-b", "")+
		ev("fail", "p", "TestA/x/y", "")+ev("fail", "p", "TestA", "")+ev("pass", "p", "TestA-b", "")+ev("fail", "p", "", ""), "")
	if run.Failed != 1 || run.Passed != 1 || len(run.Failures) != 1 || run.Failures[0].Test != "TestA/x/y" {
		t.Errorf("run = %+v", run)
	}
}

func TestGoTest_APackageThatDoesNotBuildIsNotAFailedTest(t *testing.T) {
	run := goTest(t, sample(t, "go_test.jsonl"), `D:\work\проект one`)
	var where []string
	for _, d := range run.NotBuilt {
		where = append(where, fmt.Sprintf("%s %s:%d", strings.TrimPrefix(d.Package, "example.com/shop/"), d.File, d.Line))
	}
	// api does not build because of lib, which is told once.
	same(t, "not built", where, []string{"extb extb/e.go:3", "lib lib/lib.go:3",
		"bad bad/bad.go:6", "bad bad/bad.go:7", "bad bad/bad.go:8", "bad bad/bad_test.go:5", "vet vet/v.go:5"})
	if m := run.NotBuilt[0].Message; !strings.HasSuffix(m, "to add it:\n\tgo get example.com/nowhere/x") {
		t.Errorf("message = %q", m)
	}
	for _, f := range run.Failures {
		switch f.Package {
		case "example.com/shop/extb", "example.com/shop/lib", "example.com/shop/api", "example.com/shop/bad", "example.com/shop/vet":
			t.Errorf("a package that does not build is a failed test: %+v", f)
		}
	}

	if m := run.NotBuilt[2].Message; m != "too many arguments in call to F\n\thave (string, number)\n\twant (int)" {
		t.Errorf("message = %q", m)
	}

	// Before Go 1.24 the compiler's words stand between the events.
	old := goTest(t, sample(t, "go_test_text.jsonl"), "")
	if old.Failed != 0 || len(old.Failures) != 0 || old.Packages != 3 || old.Truncated {
		t.Errorf("run = %+v", old)
	}
	if len(old.NotBuilt) != 6 || old.NotBuilt[1] != run.NotBuilt[2] || old.NotBuilt[0].File != "lib/lib.go" || old.NotBuilt[5] != (Diagnostic{Package: "example.com/shop/api", Message: "the package does not build"}) {
		t.Errorf("not built = %+v", old.NotBuilt)
	}
}

// A C compiler warns of a dependency, and the package builds and passes.
func TestGoTest_AWarningIsNoBrokenBuild(t *testing.T) {
	const warning = "# example.com/c\nx.c:12:5: warning: unused variable\n"
	event, _ := json.Marshal(testEvent{Action: "build-output", ImportPath: "example.com/c", Output: warning})
	good := ev("run", "p", "TestA", "") + ev("pass", "p", "TestA", "") + ev("pass", "p", "", "")
	for name, out := range map[string]string{"an event": string(event) + "\n" + good, "plain text": warning + good} {
		if run := goTest(t, out, ""); len(run.NotBuilt) != 0 || run.Passed != 1 || run.Truncated {
			t.Errorf("%s: %+v", name, run)
		}
	}
	// Where nothing ran at all the go command's words are the whole answer.
	run := goTest(t, "go: errors parsing go.mod:\ngo.mod:2: unknown directive: foo\n", "")
	same(t, "not built", run.NotBuilt, []Diagnostic{{File: "go.mod", Line: 2, Message: "unknown directive: foo"}})
}

func TestGoTest_WhatATestSaysOfOthers(t *testing.T) {
	// It prints the panic it caught, and fails in words of its own.
	run := goTest(t, ev("run", "example.com/shop/a", "TestA", "")+ev("output", "example.com/shop/a", "TestA", "panic: caught\n")+
		ev("output", "example.com/shop/a", "TestA", "    a_test.go:9: wrong\n")+ev("fail", "example.com/shop/a", "TestA", "")+
		// And it prints the end of another package's build.
		ev("output", "example.com/shop/a", "", "FAIL\tother [build failed]\n")+ev("fail", "example.com/shop/a", "", ""), moduleRoot(t))
	if run.Failed != 1 || len(run.NotBuilt) != 0 {
		t.Fatalf("run = %+v", run)
	}
	if f := run.Failures[0]; f.File != "a/a_test.go" || f.Line != 9 {
		t.Errorf("failure = %+v", f)
	}
}

// A short message must not hold on to the long output it was cut from.
func TestGoTest_AMessageLetsItsOutputGo(t *testing.T) {
	// The filler is a word of the build too, so each has two diagnostics.
	filler := strings.Repeat("filler\n", 30_000)
	in, out := io.Pipe()
	go func() {
		enc := json.NewEncoder(out)
		for i := range 40 {
			pkg := fmt.Sprintf("p%d", i)
			_ = enc.Encode(testEvent{Action: "build-output", ImportPath: pkg, Output: "# " + pkg + "\na.go:1:1: x" + pkg + "\n" + filler})
			_ = enc.Encode(testEvent{Action: "build-fail", ImportPath: pkg})
			_ = enc.Encode(testEvent{Action: "output", Package: pkg, Test: "TestA", Output: "panic: x\n" + filler})
			_ = enc.Encode(testEvent{Action: "fail", Package: pkg})
		}
		out.Close()
	}()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	run, err := GoTest(in, "", exited(1))
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if kept := int64(after.HeapAlloc) - int64(before.HeapAlloc); kept > 4<<20 || len(run.NotBuilt) != 80 || run.Failed != 40 {
		t.Errorf("%d diagnostics and %d failures keep %d bytes", len(run.NotBuilt), run.Failed, kept)
	}
	runtime.KeepAlive(run)
}

func TestGoTest_WhatEndsWithoutAWord(t *testing.T) {
	run := goTest(t, sample(t, "go_test.jsonl"), `D:\work\проект one`)

	stuck := failure(t, run, "example.com/shop/stuck", "TestWaits")
	if !strings.HasPrefix(stuck.Output, "panic: test timed out after 2s\n") || stuck.File != "stuck/s_test.go" || stuck.Line != 8 {
		t.Errorf("a test that ran out of time: %+v", stuck)
	}
	boom := failure(t, run, "example.com/shop/boom", "TestAt")
	if !strings.Contains(boom.Output, "index out of range [3]") || boom.File != "boom/boom.go" || boom.Line != 3 {
		t.Errorf("a test that panicked: %+v", boom)
	}
	quiet := failure(t, run, "example.com/shop/quiet", "")
	if !strings.Contains(quiet.Output, "the database did not start") {
		t.Errorf("a package that failed outside its tests: %+v", quiet)
	}

	// One test calls os.Exit while another waits for its turn.
	exits := goTest(t, ev("run", "p", "TestWaits", "")+ev("pause", "p", "TestWaits", "")+ev("run", "p", "TestExits", "")+ev("fail", "p", "", ""), "")
	if exits.Failed != 1 || len(exits.Failures) != 1 || exits.Failures[0].Test != "TestExits" {
		t.Errorf("run = %+v", exits)
	}
	// Two at once: which of them it was is not known.
	either := goTest(t, ev("run", "p", "TestA", "")+ev("run", "p", "TestB", "")+ev("fail", "p", "", ""), "")
	if either.Failed != 1 || len(either.Failures) != 1 || either.Failures[0].Test != "" {
		t.Errorf("run = %+v", either)
	}
}

func TestGoTest_CutOutputSaysSo(t *testing.T) {
	whole := sample(t, "go_test.jsonl")
	mark := `"Action":"fail","Package":"example.com/shop/calc","Test":"TestAdd/large/even"`
	at := strings.Index(whole, mark) + len(mark)

	run := goTest(t, whole[:at-10], "")
	if !run.Truncated || run.Passed != 2 || run.Failed != 0 || len(run.NotBuilt) == 0 {
		t.Errorf("cut inside a line: %+v", run)
	}
	next := at + strings.Index(whole[at:], "\n") + 1
	run = goTest(t, whole[:next], "")
	if !run.Truncated || run.Failed != 1 {
		t.Errorf("cut between two lines: %+v", run)
	}
	run = goTest(t, whole[:at-10]+"\n"+whole[next:], "")
	if !run.Truncated || run.Packages != 10 {
		t.Errorf("a piece of the middle is gone: %+v", run)
	}

	// What was read before the reader failed is kept.
	broken := errors.New("the pipe is gone")
	run, err := GoTest(io.MultiReader(strings.NewReader(whole[:next]), iotest.ErrReader(broken)), "", exited(1))
	if !errors.Is(err, broken) || !run.Truncated || run.Failed != 1 {
		t.Errorf("run = %+v, err = %v", run, err)
	}
}

func TestGoTest_OutputKeepsItsEnd(t *testing.T) {
	var out strings.Builder
	out.WriteString(ev("run", "p", "TestA", ""))
	for i := range 3000 {
		out.WriteString(ev("output", "p", "TestA", fmt.Sprintf("\x1b[31mстрока %d\x1b[0m\n", i)))
	}
	out.WriteString(ev("fail", "p", "TestA", "") + ev("fail", "p", "", ""))
	got := failure(t, goTest(t, out.String(), ""), "p", "TestA").Output
	if len(got) > maxTestOutput || !strings.HasPrefix(got, "строка ") || !strings.HasSuffix(got, "\nстрока 2999") || !printable(got) {
		t.Errorf("%d bytes: %q", len(got), got)
	}
	// A single line without an end is kept by its end too.
	one := ev("run", "p", "TestA", "") + ev("output", "p", "TestA", strings.Repeat("я", 5000)+"END") + ev("fail", "p", "TestA", "") + ev("fail", "p", "", "")
	got = failure(t, goTest(t, one, ""), "p", "TestA").Output
	if len(got) > maxTestOutput || len(got) < maxTestOutput-4 || !strings.HasSuffix(got, "яEND") || !utf8.ValidString(got) {
		t.Errorf("%d bytes, end %q", len(got), got[max(0, len(got)-20):])
	}
}

// repeated is n bytes of the same line over and over, made as it is read.
type repeated struct {
	line []byte
	n    int
	off  int
}

func (r *repeated) Read(p []byte) (int, error) {
	if r.n <= 0 {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && n < r.n {
		c := copy(p[n:min(len(p), r.n)], r.line[r.off:])
		r.off = (r.off + c) % len(r.line)
		n += c
	}
	r.n -= n
	return n, nil
}

// names is a stream that starts tests, each of another name, and ends none.
func names(n, nameLen int) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		pad := strings.Repeat("/x", nameLen/2)
		for i := range n {
			if _, err := io.WriteString(pw, ev("run", "p", fmt.Sprintf("Test%d%s", i, pad), "")); err != nil {
				return
			}
		}
		pw.Close()
	}()
	return pr
}

func TestGoTest_HostileStreamsAreBounded(t *testing.T) {
	const size, some = 16 << 20, 4 << 20
	for _, tc := range []struct {
		name      string
		in        io.Reader
		truncated bool
	}{
		{"16 MB of ordinary output", io.MultiReader(strings.NewReader(ev("run", "p", "TestA", "")),
			&repeated{line: []byte(ev("output", "p", "TestA", "a line of the log\n")), n: size},
			strings.NewReader("\n"+ev("fail", "p", "TestA", "")+ev("fail", "p", "", ""))), true},
		{"a line without an end", &repeated{line: []byte(`{"Action":"output",`), n: some}, true},
		{"plain text without an end", &repeated{line: []byte("a.go:1:1: "), n: some}, true},
		{"tests that never end", names(80_000, 20), true},
		{"long deep names", names(20_000, 1000), true},
		{"plain diagnostics", &repeated{line: []byte("a.go:1:1: x\n\tmore\n"), n: some}, false},
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		run, err := GoTest(tc.in, "", exited(1))
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		if kept := int64(after.HeapAlloc) - int64(before.HeapAlloc); kept > 8<<20 {
			t.Errorf("%s: the result keeps %d bytes", tc.name, kept)
		}
		if run.Truncated != tc.truncated {
			t.Errorf("%s: truncated = %v", tc.name, run.Truncated)
		}
		for _, f := range run.Failures {
			if len(f.Output) > maxTestOutput {
				t.Errorf("%s: an output of %d bytes", tc.name, len(f.Output))
			}
		}
		runtime.KeepAlive(run)
	}
}

// What is held is given back when a package ends, and never passes the bound.
func TestGoTest_WhatIsHeldIsBounded(t *testing.T) {
	read := func(in io.Reader) *testParser {
		p := newTestParser("")
		most := 0
		if err := readLines(in, func(line []byte, long bool) {
			p.line(line, long)
			most = max(most, p.held)
		}); err != nil {
			t.Fatal(err)
		}
		if most > maxHeld {
			t.Errorf("held %d bytes, the bound is %d", most, maxHeld)
		}
		return p
	}
	if p := read(strings.NewReader(sample(t, "go_test.jsonl"))); p.held != 0 || len(p.packages) != 0 {
		t.Errorf("%d bytes of %d packages are held after the last one ended", p.held, len(p.packages))
	}
	full := read(names(30_000, 1000))
	before := full.held
	for i := range 1000 {
		pkg := fmt.Sprintf("late%d", i) + strings.Repeat("p", 900)
		full.line([]byte(ev("output", pkg, "TestX", strings.Repeat("x", 2000))), false)
		full.line([]byte(ev("fail", pkg, "", "")), false)
	}
	if full.held > maxHeld || full.held > before+maxName+512 {
		t.Errorf("packages that ended still hold: %d bytes, %d before them", full.held, before)
	}
	if full.run.Failed != 1000 || full.run.Packages != 1000 {
		t.Errorf("failed %d of %d packages, want each counted", full.run.Failed, full.run.Packages)
	}
}

func TestGoTest_CountsBeyondWhatItNames(t *testing.T) {
	var out strings.Builder
	for i := range maxFailures + 50 {
		out.WriteString(ev("fail", "p", fmt.Sprintf("Test%d", i), ""))
	}
	out.WriteString(ev("fail", "p", "", ""))
	run := goTest(t, out.String(), "")
	if run.Failed != maxFailures+50 || len(run.Failures) != maxFailures || !run.Truncated {
		t.Errorf("failed %d, named %d, truncated %v", run.Failed, len(run.Failures), run.Truncated)
	}
}

func FuzzGoTest(f *testing.F) {
	f.Add([]byte(sample(f, "go_test.jsonl")))
	f.Add([]byte(sample(f, "go_test_text.jsonl")))
	f.Add([]byte(ev("run", "p", "TestA", "") + ev("output", "p", "TestA", "panic: \x1b]x\n\t/work/a/x.go:3 +0x1\n") + ev("fail", "p", "", "")))
	f.Fuzz(func(t *testing.T, out []byte) {
		run, err := GoTest(bytes.NewReader(out), "/work/a", exited(1))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range run.NotBuilt {
			checkDiagnostic(t, d)
		}
		for _, x := range run.Failures {
			checkFile(t, x.File)
			if len(x.Output) > maxTestOutput || !printable(x.Output) || !printable(x.Test) || !printable(x.Package) || (x.File == "") != (x.Line == 0) {
				t.Errorf("failure %#v", x)
			}
		}
		if len(run.Failures) > run.Failed {
			t.Errorf("%d failures named, %d counted", len(run.Failures), run.Failed)
		}
	})
}
