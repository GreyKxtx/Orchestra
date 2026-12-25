package rules

import (
	"hash/fnv"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Tests is what the tests of a file, or of several, are, to be compared with
// what they were.
//
// It does not see all that keeps a test from failing. Whoever says that tests
// got no weaker knows: a build tag put above a file, a return as the first
// statement of a test, a comparison made to hold always (another value to
// compare with), and a helper that compares and stands in a file nobody handed
// in. For the last, join the other test files of the package on both sides.
type Tests struct {
	Names []string // of a script with the names of the groups around: "add › of two"
	// Checks is how many comparisons there are, those in the helpers too.
	Checks   int
	Disabled []string // never run, whatever the machine; a part of a Go test as "TestA/part"
	// Unread are the files that are no source one can read, half edited perhaps:
	// nothing above is of them.
	Unread []string

	files []testFile
	tests []testFact
}

// testFile is what a file adds to Tests.
type testFile struct {
	path string
	// near is where the helpers it calls by name may stand: in Go anywhere in
	// the folder, of a script in the file itself.
	near     string
	funcs    []TestFunc
	disabled []string
}

type testFact struct {
	name   string
	body   uint64
	checks []uint64
}

// TestFacts looks at the tests of a file. One that holds none has none.
func TestFacts(f *File) Tests {
	c := TestCodeOf(f)
	switch {
	case c == nil:
		return Tests{}
	case c.Unread:
		return Tests{Unread: []string{f.Path}}
	}
	t := testFile{path: f.Path, near: f.Path, funcs: c.Funcs}
	if f.Language == "go" { // where a part of a test may be off, too
		t.near = path.Dir(f.Path)
		for _, m := range c.Marks {
			t.disabled = append(t.disabled, m.Name)
		}
	} else {
		for _, fn := range c.Funcs {
			if fn.Test && fn.Off {
				t.disabled = append(t.disabled, fn.Name)
			}
		}
	}
	return testsOf([]testFile{t}, nil)
}

// JoinTests is the tests of several files as one: a test that moved between
// them is not gone, and a helper in one of them is known to the others. What
// could not be read is named and hides nothing of the rest.
func JoinTests(of ...Tests) Tests {
	var files []testFile
	var unread []string
	for _, t := range of {
		files = append(files, t.files...)
		unread = append(unread, t.Unread...)
	}
	return testsOf(files, unread)
}

func testsOf(files []testFile, unread []string) Tests {
	slices.Sort(unread)
	all := Tests{files: files, Unread: slices.Compact(unread)}
	near := map[string][]TestFunc{}
	for _, f := range files {
		near[f.near] = append(near[f.near], f.funcs...)
	}
	helpers := map[string]map[string]bool{}
	for at, funcs := range near {
		helpers[at] = comparing(funcs)
	}
	for _, f := range files {
		all.Disabled = append(all.Disabled, f.disabled...)
		for _, fn := range f.funcs {
			checks := slices.Clone(fn.checks)
			for _, h := range fn.Handed {
				if helpers[f.near][h.Name] {
					checks = append(checks, h.text)
				}
			}
			all.Checks += len(checks)
			if fn.Test {
				all.Names = append(all.Names, fn.Name)
				all.tests = append(all.tests, testFact{fn.Name, fn.body, checks})
			}
		}
	}
	return all
}

// without is the tests of the other files.
func (t Tests) without(files []string) Tests {
	if len(files) == 0 {
		return t
	}
	return testsOf(slices.DeleteFunc(slices.Clone(t.files), func(f testFile) bool { return slices.Contains(files, f.path) }), nil)
}

// TestsWeaker says what the tests lost: how many comparisons, which tests do
// not run any more, and which are gone. A test with another name and the same
// body is the same, and a comparison that moved to another test is not lost.
//
// unsure are the files that could not be read, before or after. They are left
// out on both sides, and the rest is compared. With any of them the answer is
// "at least" and never "nothing weaker": a test that is gone may stand there.
func TestsWeaker(before, after Tests) (fewerChecks int, disabled, removed, unsure []string) {
	unsure = slices.Concat(before.Unread, after.Unread)
	slices.Sort(unsure)
	unsure = slices.Compact(unsure)
	before, after = before.without(unsure), after.without(unsure)
	byName, byBody, taken := map[string][]int{}, map[uint64][]int{}, make([]bool, len(after.tests))
	for i, t := range after.tests {
		byName[t.name] = append(byName[t.name], i)
		byBody[t.body] = append(byBody[t.body], i)
	}
	take := func(from []int) ([]int, int) {
		for len(from) > 0 {
			i := from[0]
			from = from[1:]
			if !taken[i] {
				taken[i] = true
				return from, i
			}
		}
		return nil, -1
	}
	now := make([]int, len(before.tests))
	for i, t := range before.tests {
		byName[t.name], now[i] = take(byName[t.name])
	}
	was := map[string]string{} // the old name of what has another
	lost := 0
	for i, t := range before.tests {
		if now[i] < 0 {
			if byBody[t.body], now[i] = take(byBody[t.body]); now[i] >= 0 {
				was[after.tests[now[i]].name] = t.name
			}
		}
		if now[i] < 0 {
			removed = append(removed, t.name)
			lost += len(t.checks)
			continue
		}
		lost += max(0, len(t.checks)-len(after.tests[now[i]].checks))
	}
	// Those that are written nowhere any more.
	left := map[uint64]int{}
	for _, t := range after.tests {
		for _, c := range t.checks {
			left[c]++
		}
	}
	gone := 0
	for _, t := range before.tests {
		for _, c := range t.checks {
			if left[c]--; left[c] < 0 {
				gone++
			}
		}
	}
	off := map[string]int{}
	for _, name := range before.Disabled {
		off[name]++
	}
	there := map[string]bool{}
	for _, t := range before.tests {
		there[t.name] = true
	}
	for _, name := range after.Disabled {
		old := name
		test, part, _ := strings.Cut(name, "/")
		if o, ok := was[name]; ok {
			old = o
		} else if o, ok := was[test]; ok && part != "" {
			old, test = o+"/"+part, o
		}
		if off[old]--; off[old] < 0 && (there[old] || there[test]) {
			disabled = append(disabled, name)
		}
	}
	return min(lost, gone), disabled, removed, unsure
}

// TestCode is what the tests of a file and what they may call are made of, for
// TestFacts and the checks about tests: what a test is, and what a comparison,
// is said here alone.
type TestCode struct {
	Unread bool // it cannot be parsed, or not all of it: nothing below is whole
	Funcs  []TestFunc
	Marks  []TestMark
	// Imports are the files of the project a script takes names from, by name,
	// as it writes them: "./helpers".
	Imports map[string]string
}

// TestFunc is a test, or a function or method a test may call. What stands in
// a script in none of them is one without a name.
type TestFunc struct {
	Name string // of a method without its type
	Test bool
	Line int
	Off  bool // a test that never runs
	// Away: something in it can fail the test that is not to be followed from
	// here, such as a call of another package that was handed the test.
	Away bool
	// Crash: it says itself that it is there for a crash, a race or a hang, which
	// need no comparison to show.
	Crash bool
	// Handed are the functions of its own package it hands the test to: one of
	// them that is not known may do anything.
	Handed []TestCall
	Refs   []string // names it mentions, each once: what it may call is among them

	checks []uint64 // the comparisons in it, by their text
	body   uint64
}

// TestCall is a call by the name of what is called.
type TestCall struct {
	Name string
	text uint64
}

// TestMark is a place that keeps tests from running.
type TestMark struct {
	Name string // of the test or the group
	Line int
	How  string // "t.Skip", "it.only"
	Only bool   // it keeps the others from running
	Late bool   // something of the test runs before
}

// Compares reports a function that compares something itself.
func (t TestFunc) Compares() bool { return len(t.checks) > 0 }

// TestCodeOf looks at a file for tests and their helpers; nil when it is none
// of a language it knows, or cannot hold any.
func TestCodeOf(f *File) *TestCode {
	if slices.Contains(strings.Split(path.Dir(f.Path), "/"), "testdata") {
		return nil // what lies there is an example of something
	}
	switch {
	case f.Language == "go":
		for _, part := range strings.Split(f.Path, "/") {
			if part[:min(1, len(part))] == "_" || part[:min(1, len(part))] == "." {
				return nil // go builds nothing there
			}
		}
		return goTestCode(f)
	case slices.Contains(Scripts, f.Language) && IsScriptTestCode(f.Path):
		return scriptTestCode(f)
	}
	return nil
}

// IsScriptTestCode reports a script of tests, or one that by its name is there
// to help them: TestCodeOf looks at no other.
func IsScriptTestCode(file string) bool {
	if IsTestFile(file) {
		return true
	}
	name := strings.ToLower(path.Base(file))
	for _, word := range []string{"test", "spec", ".cy.", "helper", "fixture", "mock", "harness", "assert", "expect"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// comparing are the functions that compare something, themselves or by one
// they call.
func comparing(funcs []TestFunc) map[string]bool {
	yes, calledBy := map[string]bool{}, map[string][]string{}
	var next []string
	for _, fn := range funcs {
		if fn.Test || fn.Name == "" {
			continue
		}
		if fn.Compares() && !yes[fn.Name] {
			yes[fn.Name] = true
			next = append(next, fn.Name)
		}
		for _, r := range fn.Refs {
			calledBy[r] = append(calledBy[r], fn.Name)
		}
	}
	for len(next) > 0 {
		name := next[len(next)-1]
		next = next[:len(next)-1]
		for _, by := range calledBy[name] {
			if !yes[by] {
				yes[by] = true
				next = append(next, by)
			}
		}
	}
	return yes
}

// checkSum is of a comparison. They may stand in each other, so of a long one
// only the beginning is read.
func checkSum(src []byte) uint64 { return textSum(src[:min(len(src), 4<<10)]) }

var crashWords = regexp.MustCompile(`(?i:panic|crash|deadlock|concurren|no-?op\b|nil-?safe|smoke|infinite|fuzz|\bnot? throw|n't throw|without (an )?(error|throwing))|\b(race|hang|leak)|Race|Hang|Leak`)

// saysCrash looks at the name of a test and what is written in it.
func saysCrash(name string, src []byte) bool {
	return crashWords.MatchString(name) || crashWords.Match(src[:min(len(src), 64<<10)])
}

// textSum is of a piece of source without its layout.
func textSum(src []byte) uint64 {
	h := fnv.New64a()
	from := 0
	for i, b := range src {
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' {
			_, _ = h.Write(src[from:i])
			from = i + 1
		}
	}
	_, _ = h.Write(src[from:])
	return h.Sum64()
}

// distinct collects names, each once.
type distinct struct {
	had  map[string]bool
	list []string
}

func (d *distinct) add(name string) {
	if name == "" || name == "_" || d.had[name] {
		return
	}
	if d.had == nil {
		d.had = map[string]bool{}
	}
	d.had[name] = true
	d.list = append(d.list, name)
}

// isGoTestName is the go tool's rule: "Testing" is no test.
func isGoTestName(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	for _, r := range rest {
		return !unicode.IsLower(r)
	}
	return true
}

// maxTitle is the most characters of the name of a part of a test.
const maxTitle = 100
