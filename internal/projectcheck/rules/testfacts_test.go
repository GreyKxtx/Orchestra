package rules

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func factsOf(t *testing.T, name, src string) Tests {
	t.Helper()
	language := map[bool]string{true: "go", false: "typescript"}[strings.HasSuffix(name, ".go")]
	f := newFile(FileInfo{Path: name, Language: language}, []byte(src))
	defer f.close()
	return TestFacts(f)
}

const goSample = `package a

import "testing"

func TestAdd(t *testing.T) {
	if add(1, 2) != 3 {
		t.Errorf("not 3")
	}
	equal(t, add(0, 0), 0)
}

func TestSub(t *testing.T) {
	if sub(2, 1) != 1 {
		t.Fatal("not 1")
	}
}

func equal(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%d, want %d", got, want)
	}
}
`

const tsSample = `import { it, describe, expect } from 'vitest'
describe('add', () => {
  it('adds', () => { expect(add(1, 2)).toBe(3); expect(add(0, 0)).toBe(0) })
  it('takes away', () => { expect(sub(2, 1)).toBe(1) })
})
`

// Go builds nothing there, whatever it is called; to the runners of scripts
// such a name says nothing.
func TestTestCodeOf_WhatIsNeverBuilt(t *testing.T) {
	for name, looked := range map[string]bool{
		"a_test.go": true, "in/a_test.go": true, "in_/a_test.go": true,
		"_in/a_test.go": false, "x/_in/y/a_test.go": false, ".in/a_test.go": false, "_a_test.go": false, "x/.a_test.go": false,
		"testdata/a_test.go": false, "testdata/a.test.ts": false,
		"_in/a.test.ts": true,
	} {
		language := map[bool]string{true: "go", false: "typescript"}[strings.HasSuffix(name, ".go")]
		f := newFile(FileInfo{Path: name, Language: language}, []byte(goSample))
		if got := TestCodeOf(f) != nil; got != looked {
			t.Errorf("%s: looked at %v, want %v", name, got, looked)
		}
		f.close()
	}
}

// The grammar finds no end of this one, and the time of a file ends it.
func TestTestFacts_ATextTheGrammarFindsNoEndOf(t *testing.T) {
	src := "esAribe.only('',() => { it.each([: true }, (n) => { n.t.assert.ok(n'',() => { it.each([: true }, (n) => { n.t.assert.ok(n) });test.describe.skip(`c`,async(e)=>{})})\nconst{a:b} =require('./helpers'e"
	f := newFile(FileInfo{Path: "a.test.ts", Language: "typescript"}, []byte(src))
	defer f.close()
	f.parseMost = 300 * time.Millisecond
	start := time.Now()
	facts := TestFacts(f)
	if took := time.Since(start); len(facts.Unread) != 1 || took < f.parseMost || took > 10*time.Second {
		t.Errorf("it took %s, unread %v", took, facts.Unread)
	}
}

func TestTestFacts_NamesAndComparisons(t *testing.T) {
	for _, c := range []struct {
		name, src       string
		names, disabled []string
		checks          int
	}{
		// The call of the file's own helper is a comparison, and so is the one in it.
		{"a_test.go", goSample, []string{"TestAdd", "TestSub"}, nil, 4},
		{"a.test.ts", tsSample, []string{"add › adds", "add › takes away"}, nil, 3},
		{"a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\nfunc Testing(t *testing.T) {}\nfunc (s suite) TestA(t *testing.T) {}\nfunc FuzzA(f *testing.F) {}\n", []string{"FuzzA"}, nil, 0},
		{"a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Skip(\"later\") }\nfunc TestB(t *testing.T) { t.Run(\"x\", func(t *testing.T) { t.SkipNow() }) }\n",
			[]string{"TestA", "TestB"}, []string{"TestA", "TestB/x"}, 0},
		{"a.test.ts", "describe.skip('a', () => { it('b', () => {}); it('c', () => {}) })\nit.todo('d')\n", []string{"a › b", "a › c", "d"}, []string{"a › b", "a › c", "d"}, 0},
		// The one marked is not off: all others are.
		{"a.test.ts", "it.only('a', () => {})\nit('b', () => {})\n", []string{"a", "b"}, []string{"b"}, 0},
		{"a.ts", "it('a', () => { expect(1) })\n", nil, nil, 0},
	} {
		got := factsOf(t, c.name, c.src)
		if !slices.Equal(got.Names, c.names) || got.Checks != c.checks || !slices.Equal(got.Disabled, c.disabled) {
			t.Errorf("%s: %q, %d comparisons, off: %q\nwant %q, %d, %q\n%s", c.name, got.Names, got.Checks, got.Disabled, c.names, c.checks, c.disabled, c.src)
		}
	}
}

func TestTestsWeaker_CountsWhatWentAway(t *testing.T) {
	for _, c := range []struct {
		what, name, src   string
		from, to          []string
		fewer             int
		disabled, removed []string
	}{
		{what: "nothing", name: "a_test.go", src: goSample},
		{"a test", "a_test.go", goSample, []string{"func TestSub(t *testing.T) {\n\tif sub(2, 1) != 1 {\n\t\tt.Fatal(\"not 1\")\n\t}\n}\n"}, []string{""}, 1, nil, []string{"TestSub"}},
		{"a comparison", "a_test.go", goSample, []string{"\tequal(t, add(0, 0), 0)\n"}, []string{""}, 1, nil, nil},
		{"a skip", "a_test.go", goSample, []string{"\tif sub("}, []string{"\tt.Skip(\"later\")\n\tif sub("}, 0, []string{"TestSub"}, nil},
		{"another name", "a_test.go", goSample, []string{"TestSub"}, []string{"TestTakeAway"}, 0, nil, nil},
		{"another name, and a skip", "a_test.go", goSample, []string{"TestSub", "TestAdd(t *testing.T) {\n"}, []string{"TestTakeAway", "TestAdd(t *testing.T) {\n\tt.SkipNow()\n"}, 0, []string{"TestAdd"}, nil},
		{"another layout", "a_test.go", goSample, []string{"equal(t, add(0, 0), 0)"}, []string{"equal(\n\t\tt,\n\t\tadd(0, 0), 0)"}, 0, nil, nil},
		{"another value to compare with", "a_test.go", goSample, []string{"add(0, 0), 0"}, []string{"add(0, 0), 1"}, 0, nil, nil},
		// A test made two has as many comparisons.
		{"a test in two", "a_test.go", goSample, []string{"\tequal(t, add(0, 0), 0)\n"}, []string{"}\n\nfunc TestAddZero(t *testing.T) {\n\tequal(t, add(0, 0), 0)\n"}, 0, nil, nil},
		// A new test does not make up for what another lost.
		{"one lost and another made", "a_test.go", goSample, []string{"\tequal(t, add(0, 0), 0)\n"}, []string{"}\n\nfunc TestNew(t *testing.T) {\n\tequal(t, neg(1), -1)\n\tequal(t, neg(2), -2)\n"}, 1, nil, nil},
		{"half a file", "a_test.go", goSample, []string{"func equal("}, []string{"func equal"}, 0, nil, nil},

		{"a test", "a.test.ts", tsSample, []string{"  it('takes away', () => { expect(sub(2, 1)).toBe(1) })\n"}, []string{""}, 1, nil, []string{"add › takes away"}},
		{"a comparison", "a.test.ts", tsSample, []string{"; expect(add(0, 0)).toBe(0)"}, []string{""}, 1, nil, nil},
		{"a skip", "a.test.ts", tsSample, []string{"it('adds'"}, []string{"it.skip('adds'"}, 0, []string{"add › adds"}, nil},
		{"one alone", "a.test.ts", tsSample, []string{"it('adds'"}, []string{"it.only('adds'"}, 0, []string{"add › takes away"}, nil},
		{"another name of the group", "a.test.ts", tsSample, []string{"describe('add'"}, []string{"describe('sum'"}, 0, nil, nil},
		{"half a file", "a.test.ts", tsSample, []string{"})\n})"}, []string{"})\n"}, 0, nil, nil},
	} {
		after := c.src
		for i, from := range c.from {
			if !strings.Contains(after, from) {
				t.Fatalf("%s: no %q", c.what, from)
			}
			after = strings.Replace(after, from, c.to[i], 1)
		}
		fewer, disabled, removed, unsure := TestsWeaker(factsOf(t, c.name, c.src), factsOf(t, c.name, after))
		if half := c.what == "half a file"; half != (len(unsure) == 1) {
			t.Errorf("%s, without %s: not compared %q", c.name, c.what, unsure)
		}
		if fewer != c.fewer || !slices.Equal(disabled, c.disabled) || !slices.Equal(removed, c.removed) {
			t.Errorf("%s, without %s: %d fewer, off %q, gone %q; want %d, %q, %q", c.name, c.what, fewer, disabled, removed, c.fewer, c.disabled, c.removed)
		}
	}
}

// A file that is not there has no tests: one that came made nothing weaker, and
// one that went took all of its own.
func TestTestsWeaker_AFileThatCameOrWent(t *testing.T) {
	all := factsOf(t, "a_test.go", goSample)
	if fewer, disabled, removed, _ := TestsWeaker(Tests{}, all); fewer != 0 || disabled != nil || removed != nil {
		t.Errorf("a new file: %d, %q, %q", fewer, disabled, removed)
	}
	if fewer, _, removed, _ := TestsWeaker(all, Tests{}); fewer != 3 || !slices.Equal(removed, []string{"TestAdd", "TestSub"}) {
		t.Errorf("a file that went: %d, %q", fewer, removed)
	}
	// Moved to another file of what was changed at once.
	if fewer, disabled, removed, _ := TestsWeaker(JoinTests(all, Tests{}), JoinTests(Tests{}, all)); fewer != 0 || disabled != nil || removed != nil {
		t.Errorf("a file by another name: %d, %q, %q", fewer, disabled, removed)
	}
}

// One file nobody could read hides nothing of the others, and is named.
func TestTestsWeaker_AFileNobodyCouldRead(t *testing.T) {
	const half = "package a\n\nfunc TestC(t *testing.T) {\n"
	a, b, c := factsOf(t, "a_test.go", goSample), factsOf(t, "b_test.go", strings.ReplaceAll(goSample, "Test", "TestMore")), factsOf(t, "b_test.go", half)
	for _, x := range []struct {
		what          string
		before, after Tests
		fewer, gone   int
		unsure        []string
	}{
		{"broken after", JoinTests(a, b), JoinTests(Tests{}, c), 3, 2, []string{"b_test.go"}},
		{"broken before", JoinTests(a, c), JoinTests(Tests{}, b), 3, 2, []string{"b_test.go"}},
		{"broken on both sides", JoinTests(a, c), c, 3, 2, []string{"b_test.go"}},
		{"nothing else changed", JoinTests(a, b), JoinTests(a, c), 0, 0, []string{"b_test.go"}},
		{"all read", JoinTests(a, b), b, 3, 2, nil},
	} {
		fewer, off, removed, unsure := TestsWeaker(x.before, x.after)
		if fewer != x.fewer || len(removed) != x.gone || off != nil || !slices.Equal(unsure, x.unsure) {
			t.Errorf("%s: %d fewer, gone %q, off %q, not compared %q", x.what, fewer, removed, off, unsure)
		}
	}
	if all := JoinTests(a, c, c); !slices.Equal(all.Unread, []string{"b_test.go"}) || len(all.Names) != 2 {
		t.Errorf("%+v", all)
	}
}

// What a test hands itself to may stand in another file of its package.
func TestTestsWeaker_AHelperInAnotherFile(t *testing.T) {
	const head = "package a\n\nimport \"testing\"\n\n"
	helper := factsOf(t, "a/h_test.go", head+"func equal(t *testing.T, a, b int) { same(t, a, b) }\nfunc start(t *testing.T) {}\n")
	deeper := factsOf(t, "a/s_test.go", head+"func same(t *testing.T, a, b int) { if a != b { t.Fatal() } }\n")
	was := factsOf(t, "a/a_test.go", head+"func TestA(t *testing.T) { start(t); equal(t, 1, 1); equal(t, 2, 2) }\n")
	now := factsOf(t, "a/a_test.go", head+"func TestA(t *testing.T) { equal(t, 1, 1) }\n")
	if fewer, _, _, _ := TestsWeaker(JoinTests(was, helper, deeper), JoinTests(now, helper, deeper)); fewer != 1 {
		t.Errorf("%d fewer, want 1", fewer)
	}
	if all := JoinTests(was, helper, deeper); all.Checks != 4 { // two in the test, one in each helper
		t.Errorf("%d comparisons, want 4", all.Checks)
	}
	// One of the name in another package is another one.
	other := factsOf(t, "b/h_test.go", head+"func equal(t *testing.T, a, b int) { t.Fatal() }\n")
	if all := JoinTests(was, other); all.Checks != 1 {
		t.Errorf("%d comparisons, want 1", all.Checks)
	}
}
