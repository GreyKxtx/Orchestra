package parse

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// maxTestOutput is what is kept of a failed test's output, its end.
	maxTestOutput = 2 << 10
	// maxFailures is the most failures that are named, and the most tests that
	// did not end; all failures are counted.
	maxFailures = 500
	// maxHeld is what is remembered at one time of the packages that have not
	// ended yet: names and output.
	maxHeld = 16 << 20
	// maxName is what is kept of the name of a test or a package.
	maxName = 1 << 10
)

// TestFailure is one test that failed. Test is empty when the package failed
// outside its tests: in TestMain, in an init, by os.Exit.
type TestFailure struct {
	Package, Test string
	// File is from the project's root, with slashes; empty, with Line 0, when
	// the output does not say where or it is outside the project.
	File   string
	Line   int
	Output string // its end, 2 KB at most; a panic keeps its first line
}

// TestRun is the outcome of go test. A test with subtests is not counted
// itself, unless it failed and none of them did. Failed counts a package that
// failed outside its tests as one; a package that does not build is in
// NotBuilt alone. Packages is all that ended, those without tests too.
type TestRun struct {
	Passed, Failed, Skipped, Packages int
	Failures                          []TestFailure
	NotBuilt                          []Diagnostic
	// Unfinished is the tests that began and never ended, 500 at most. They are
	// in none of the numbers. One of them may have ended its package; where the
	// output points to one, that one is in Failures. That is a reading of what
	// the tests wrote, not a word of the go command. A benchmark is not here:
	// it has no end in a good run either.
	Unfinished []TestFailure
	// Truncated: this is not the whole of it. The output was cut or tells
	// nothing, there was more than is kept, a test never ended, or the command
	// failed and nothing here says why. Look here before the numbers.
	Truncated bool
}

// GoTest reads the stream of go test -json. root is the folder the command
// ran in; the module's name is read from its go.mod, as a test's output names
// a file without its folder. When r fails, what was read until then is given
// with the error.
//
// exit gives the exit code of the command, not 0 also when it was stopped. It
// is called once, after r has ended or failed. When it waits for the command
// and r may stop before the command does, by an error or a limit, it has to
// stop the command first: one that writes to a full pipe never ends.
//
// A run is good only when the code is 0 and Truncated is not set. When the
// command failed and neither Failures nor NotBuilt says why, give its standard
// error to Go with the same code: a broken go.mod is told only there.
func GoTest(r io.Reader, root string, exit func() int) (TestRun, error) {
	p := newTestParser(root)
	err := readLines(r, p.line)
	code := exit()
	if err != nil {
		p.run.Truncated = true
		err = fmt.Errorf("read the output of the tests: %w", err)
	}
	return p.end(code != 0), err
}

func newTestParser(root string) *testParser {
	p := &testParser{
		of:       newGoProject(root),
		packages: map[string]*testPackage{},
		broken:   map[string]bool{},
	}
	p.built.of, p.built.failed = p.of, true
	return p
}

type testEvent struct {
	Action, Package, Test, Output, ImportPath, FailedBuild string
}

type testParser struct {
	of       project
	run      TestRun
	packages map[string]*testPackage // those that have not ended
	begun    int
	held     int
	built    goDiagnostics
	broken   map[string]bool // the builds that failed, by ImportPath
	notBuilt []unbuilt
}

// unbuilt is a package that does not build because of another, or of itself.
type unbuilt struct{ pkg, because string }

type testState int

const (
	running testState = iota
	passed
	failed
	skipped
)

type testPackage struct {
	name  string
	order int
	held  int
	tests map[string]*test
	last  *test // the one that wrote last
	own   test  // what the package wrote outside its tests
	// uncounted: a test failed that there was no room to remember.
	uncounted bool
	// unheld: there was no room for the package. It lives for one event and
	// holds nothing.
	unheld bool
}

type test struct {
	name   string
	order  int
	state  testState
	again  bool // it has failed, and runs once more
	paused bool
	out    []byte
	crash  string // the first line of a panic
	stack  bool   // and a stack stands under it
	file   string
	line   int
	// framed: the place is of the panic's stack, which knows better than a
	// line of the log.
	framed bool

	hasChild, childFailed, childRunning bool
}

func (p *testParser) line(line []byte, long bool) {
	whole := line
	line = bytes.TrimSpace(line)
	if long {
		p.run.Truncated = true
		return
	}
	if len(line) == 0 || line[0] != '{' {
		// The compiler's words, before Go 1.24, or the rest of an event that
		// lost its beginning.
		if bytes.HasSuffix(line, []byte(`"}`)) || bytes.Contains(line, []byte(`"Elapsed":`)) {
			p.run.Truncated = true
			return
		}
		if p.built.from != "" {
			p.built.from, p.built.pkg, p.built.open = "", "", false
		}
		p.built.line(plainLine(string(whole)), string(whole)) // with its indent: it may go on with the last
		return
	}
	var e testEvent
	if err := json.Unmarshal(line, &e); err != nil {
		p.run.Truncated = true
		return
	}
	switch e.Action {
	case "build-output":
		if from := p.name(e.ImportPath); from != p.built.from {
			p.built.from = strings.Clone(from)
			p.built.open = false
			p.built.pkg = packageName(p.built.from)
		}
		eachLine(e.Output, p.built.line)
	case "build-fail":
		p.breaks(p.name(e.ImportPath))
	case "start", "run", "pause", "cont", "output", "pass", "fail", "skip":
		if p.built.from == "" {
			p.built.under = false
		}
		if e.Package == "" {
			p.run.Truncated = true
			return
		}
		p.event(e)
	case "":
		p.run.Truncated = true
	}
}

// breaks notes a build that failed. What the others said is a warning.
func (p *testParser) breaks(build string) {
	if len(p.broken) < MaxDiagnostics {
		p.broken[strings.Clone(build)] = true
	} else if !p.broken[build] {
		p.run.Truncated = true
	}
}

func (p *testParser) name(s string) string {
	if len(s) > maxName {
		p.run.Truncated = true
	}
	return clean(head(s, maxName))
}

// hold takes n bytes of what may be held, or says there is no room.
func (p *testParser) hold(pk *testPackage, n int) bool {
	if n > 0 && (pk.unheld || p.held+n > maxHeld) {
		p.run.Truncated = true
		return false
	}
	p.held += n
	pk.held += n
	return true
}

func (p *testParser) event(e testEvent) {
	name := p.name(e.Package)
	pk := p.packages[name]
	if pk == nil {
		pk = &testPackage{name: name, order: p.begun, tests: map[string]*test{}}
		p.begun++
		if p.hold(pk, len(name)+512) {
			p.packages[name] = pk
		} else {
			pk.unheld = true
		}
	}
	if e.Test == "" {
		switch e.Action {
		case "output":
			p.write(pk, &pk.own, e.Output)
		case "pass", "fail", "skip":
			p.ended(pk, e)
		}
		return
	}

	name = p.name(e.Test)
	t := pk.tests[name]
	if t == nil {
		if !p.hold(pk, len(name)+256) {
			p.uncounted(pk, name, e.Action)
			return
		}
		t = &test{name: name, order: len(pk.tests)}
		pk.tests[name] = t
	}
	switch e.Action {
	case "run":
		// With -count a test runs again. That it failed once stays.
		if t.again = t.state == failed; !t.again {
			t.state = running
		}
	case "pause":
		t.paused = true
	case "cont":
		t.paused = false
	case "output":
		if p.write(pk, t, e.Output) {
			pk.last = t
		}
	case "pass":
		p.finish(pk, t, passed)
	case "skip":
		p.finish(pk, t, skipped)
	case "fail":
		p.finish(pk, t, failed)
	}
}

func (p *testParser) finish(pk *testPackage, t *test, state testState) {
	t.again = false
	if t.state == failed {
		return
	}
	t.state = state
	if state != failed { // nobody will ask what it wrote
		p.hold(pk, -len(t.out))
		t.out = nil
	}
}

// uncounted is the outcome of a test there was no room to remember.
func (p *testParser) uncounted(pk *testPackage, name, action string) {
	switch action {
	case "pass":
		p.run.Passed++
	case "skip":
		p.run.Skipped++
	case "fail":
		pk.uncounted = true
		p.fail(pk, &test{name: name})
	}
}

var (
	logLine   = regexp.MustCompile(`^\s+([^\s:/\\]+_test\.go):(\d{1,9}): `)
	frameLine = regexp.MustCompile(`^\t(.+\.go):(\d{1,9})(?: \+0x[0-9a-f]+)?$`)
)

// write keeps the end of what a test wrote, and where it says it failed. It
// says whether these are the test's own words.
func (p *testParser) write(pk *testPackage, t *test, out string) bool {
	if strings.HasPrefix(out, "=== ") {
		switch word, _, _ := strings.Cut(out[4:], " "); word {
		case "RUN", "PAUSE", "CONT", "NAME":
			return false // the framework's own, not the test's
		}
	}
	for line := range strings.Lines(out) {
		p.place(pk, t, line)
	}
	// Twice what is given back: colours and broken letters change the length.
	const keep = 2 * maxTestOutput
	if len(out) > keep {
		out = out[len(out)-keep:]
	}
	if n := len(t.out); n+len(out) > 2*keep {
		t.out = t.out[:copy(t.out, t.out[n+len(out)-keep:])]
		p.hold(pk, len(t.out)-n)
	}
	if p.hold(pk, len(out)) {
		t.out = append(t.out, out...)
	}
	return true
}

func (p *testParser) place(pk *testPackage, t *test, line string) {
	// The last one: a test may print a panic it caught, and end by another.
	if strings.HasPrefix(line, "panic: ") || strings.HasPrefix(line, "fatal error: ") {
		t.crash = strings.Clone(strings.TrimSpace(clean(head(line, 256))))
		t.stack, t.framed = false, false
		return
	}
	stack := t.crash != ""
	t.stack = t.stack || stack && strings.HasPrefix(line, "goroutine ")
	if t.framed || !strings.Contains(line, ".go:") {
		return
	}
	raw := line
	line = plainLine(line)
	if stack {
		if m := frameLine.FindStringSubmatch(line); m != nil && strings.Contains(raw, m[1]) {
			file := slashes(m[1])
			if !isAbs(file) { // built with -trimpath: the package's path
				dir, ok := p.of.dir(path.Dir(file))
				if !ok {
					return
				}
				file = path.Join(dir, path.Base(file))
			}
			if file = p.of.rel(file); file != "" {
				t.file, t.framed = file, true
				t.line, _ = strconv.Atoi(m[2])
			}
			return
		}
	}
	// The last one: a test logs first and gives up last.
	if m := logLine.FindStringSubmatch(line); m != nil && strings.Contains(raw, m[1]) {
		dir, ok := p.of.dir(pk.name)
		if !ok {
			return
		}
		if file := p.of.rel(path.Join(dir, m[1])); file != "" {
			t.file = file
			t.line, _ = strconv.Atoi(m[2])
		}
	}
}

// saysUnbuilt: go test before Go 1.24 says only in words that a package does
// not build. A test's program can print them too, so they are believed when
// they are all there is of a package that failed.
func (pk *testPackage) saysUnbuilt() bool {
	if len(pk.tests) > 0 {
		return false
	}
	why, ok := strings.CutPrefix(strings.TrimSpace(string(pk.own.out)), "FAIL\t"+pk.name+" ")
	return ok && (why == "[build failed]" || why == "[setup failed]")
}

// ended counts a package that has ended.
func (p *testParser) ended(pk *testPackage, e testEvent) {
	p.run.Packages++
	p.held -= pk.held
	delete(p.packages, pk.name)
	if e.FailedBuild != "" || e.Action == "fail" && pk.saysUnbuilt() {
		if e.FailedBuild != "" {
			p.breaks(p.name(e.FailedBuild))
		}
		if len(p.notBuilt) < MaxDiagnostics {
			p.notBuilt = append(p.notBuilt, unbuilt{pk.name, packageName(p.name(e.FailedBuild))})
		} else {
			p.run.Truncated = true
		}
		return
	}
	if p.count(pk, e.Action == "fail") == 0 && e.Action == "fail" && !pk.uncounted {
		p.fail(pk, &pk.own)
	}
}

// count counts the tests of a package and says how many failed.
func (p *testParser) count(pk *testPackage, blame bool) int {
	tests := make([]*test, 0, len(pk.tests))
	for _, t := range pk.tests {
		tests = append(tests, t)
	}
	underTheirParents(tests, func(t *test, above []*test) {
		for i := len(above) - 1; i >= 0 && (t.state == running || t.again) && !above[i].childRunning; i-- {
			above[i].childRunning = true
		}
	})
	if t := pk.culprit(tests); blame && t != nil {
		t.state = failed
	}
	underTheirParents(tests, func(t *test, above []*test) {
		if len(above) > 0 {
			above[len(above)-1].hasChild = true
		}
		for i := len(above) - 1; i >= 0 && t.state == failed && !above[i].childFailed; i-- {
			above[i].childFailed = true
		}
	})
	slices.SortFunc(tests, func(a, b *test) int { return cmp.Compare(a.order, b.order) })
	n := 0
	for _, t := range tests {
		switch {
		case t.state == failed && !t.childFailed:
			n++
			p.fail(pk, t)
		case t.state == passed && !t.hasChild:
			p.run.Passed++
		case t.state == skipped && !t.hasChild:
			p.run.Skipped++
		}
		if (t.state == running || t.again) && !t.childRunning && !t.benchmark() {
			p.run.Truncated = true
			if len(p.run.Unfinished) < maxFailures {
				p.run.Unfinished = append(p.run.Unfinished, t.told(pk))
			}
		}
	}
	return n
}

// culprit is the test that ended a package that failed, among those that did
// not end; nil when the output does not say. A panic is the last thing a
// program writes, with its stack: a test may also print one that it caught.
// Time runs out for all at once, so that panic is of no test in particular.
func (pk *testPackage) culprit(tests []*test) *test {
	if t := pk.last; t != nil && t.state == running && t.stack && !strings.HasPrefix(t.crash, "panic: test timed out") {
		return t
	}
	var only *test
	for _, t := range tests {
		if t.state != running || t.paused || t.childRunning || t.benchmark() {
			continue
		}
		if only != nil {
			return nil
		}
		only = t
	}
	return only
}

func (t *test) benchmark() bool { return strings.HasPrefix(t.name, "Benchmark") }

// underTheirParents visits the tests, each with those it is a subtest of,
// the outermost first. Sorted with the slash before every other character, a
// test stands right before its subtests: no name is taken apart, however many
// slashes it has.
func underTheirParents(tests []*test, visit func(t *test, above []*test)) {
	slices.SortFunc(tests, func(a, b *test) int { return slashFirst(a.name, b.name) })
	var above []*test
	for _, t := range tests {
		for len(above) > 0 && !strings.HasPrefix(t.name, above[len(above)-1].name+"/") {
			above = above[:len(above)-1]
		}
		visit(t, above)
		above = append(above, t)
	}
}

func slashFirst(a, b string) int {
	for i := range min(len(a), len(b)) {
		switch {
		case a[i] == b[i]:
		case a[i] == '/':
			return -1
		case b[i] == '/':
			return 1
		default:
			return cmp.Compare(a[i], b[i])
		}
	}
	return cmp.Compare(len(a), len(b))
}

func (p *testParser) fail(pk *testPackage, t *test) {
	p.run.Failed++
	if len(p.run.Failures) >= maxFailures {
		p.run.Truncated = true
		return
	}
	p.run.Failures = append(p.run.Failures, t.told(pk))
}

func (t *test) told(pk *testPackage) TestFailure {
	return TestFailure{Package: pk.name, Test: t.name, File: t.file, Line: t.line, Output: t.output()}
}

func (t *test) output() string {
	out := strings.Trim(clean(string(t.out)), "\n")
	if len(out) <= maxTestOutput {
		return out
	}
	// A stack is long, and what went wrong stands above it.
	if end := tail(out, maxTestOutput); t.crash == "" || strings.Contains(end, t.crash) {
		return end
	}
	const gap = "\n...\n"
	return t.crash + gap + tail(out, maxTestOutput-len(t.crash)-len(gap))
}

// end closes the run: a package that has not ended was cut off, and its tests
// that did end count.
func (p *testParser) end(bad bool) TestRun {
	open := make([]*testPackage, 0, len(p.packages))
	for _, pk := range p.packages {
		open = append(open, pk)
	}
	slices.SortFunc(open, func(a, b *testPackage) int { return cmp.Compare(a.order, b.order) })
	for _, pk := range open {
		p.run.Truncated = true
		p.count(pk, false)
	}

	// Plain text does not say whose build it is of; it is of a broken one when
	// there is one, and when the command failed and no test did.
	plain := len(p.notBuilt) > 0 || bad && p.run.Failed == 0
	told := map[string]bool{}
	once := map[Diagnostic]bool{} // a package and its test build say the same
	for i, d := range p.built.list {
		from := p.built.froms[i]
		if from == "" && !plain || from != "" && !p.broken[from] {
			continue
		}
		told[d.Package], told[packageName(from)] = true, true
		if !once[d] {
			once[d] = true
			p.run.NotBuilt = append(p.run.NotBuilt, d)
		}
	}
	tell := func(pkg string) {
		if !told[pkg] {
			told[pkg] = true
			p.run.NotBuilt = append(p.run.NotBuilt, Diagnostic{Package: pkg, Message: "the package does not build"})
		}
	}
	for _, build := range slices.Sorted(maps.Keys(p.broken)) {
		tell(packageName(build))
	}
	for _, u := range p.notBuilt {
		if u.because == "" || !told[u.because] {
			tell(u.pkg)
		}
	}
	if len(p.built.list) >= MaxDiagnostics || len(p.run.NotBuilt) > MaxDiagnostics {
		p.run.NotBuilt = p.run.NotBuilt[:min(len(p.run.NotBuilt), MaxDiagnostics)]
		p.run.Truncated = true
	}
	// The command failed, and no test and no build says why: what stands in
	// NotBuilt then is only what the go command said beside the packages.
	if bad && p.run.Failed == 0 && p.run.Packages > 0 && len(p.notBuilt) == 0 && len(p.broken) == 0 {
		p.run.Truncated = true
	}
	if len(p.run.NotBuilt) == 0 && p.run.Packages == 0 {
		p.run.Truncated = true
	}
	return p.run
}
