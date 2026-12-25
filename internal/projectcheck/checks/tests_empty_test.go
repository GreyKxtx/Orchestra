package checks

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func TestTestsEmpty_Go(t *testing.T) {
	const imports = "package a\n\nimport (\n\t\"testing\"\n\t\"os\"\n\t\"example.com/x/check\"\n)\n\n"
	empty := []string{"TestA"}
	for _, c := range []struct {
		what, code string
		want       []string
	}{
		{"a call and no more", "func TestA(t *testing.T) { add(1, 2) }", empty},
		{"nothing at all", "func TestA(t *testing.T) {}", empty},
		{"parts that compare nothing", "func TestA(t *testing.T) { t.Run(\"b\", func(t *testing.T) { t.Log(add(1, 2)) }) }", empty},
		{"a helper that compares nothing", "func TestA(t *testing.T) { start(t) }\n\nfunc start(t *testing.T) { t.Helper(); add(1, 2) }", empty},
		{"an error's own text", "func TestA(t *testing.T) { _ = err.Error() }", empty},

		{"a comparison", "func TestA(t *testing.T) { if add(1, 2) != 3 { t.Fatal() } }", nil},
		{"t.Fail", "func TestA(t *testing.T) { if add(1, 2) != 3 { t.Fail() } }", nil},
		{"one in a part", "func TestA(t *testing.T) { t.Run(\"b\", func(t *testing.T) { t.Error(1) }) }", nil},
		{"a helper that compares", "func TestA(t *testing.T) { equal(t, 1) }\n\nfunc equal(t *testing.T, n int) { t.Error(n) }", nil},
		{"by another helper", "func TestA(t *testing.T) { all(t) }\n\nfunc all(t *testing.T) { equal(t, 1) }\n\nfunc equal(t *testing.T, n int) { t.Error(n) }", nil},
		{"helpers that call each other", "func TestA(t *testing.T) { b(t) }\n\nfunc b(t *testing.T) { c(t) }\n\nfunc c(t *testing.T) { b(t) }", empty},
		{"a method of what has the test", "func TestA(t *testing.T) { h := &harness{t: t}; h.want(1) }\n\ntype harness struct{ t *testing.T }\n\nfunc (h *harness) want(n int) { h.t.Errorf(\"%d\", n) }", nil},
		{"a helper in a variable", "func TestA(t *testing.T) { equal(t) }\n\nvar equal = func(t *testing.T) { t.Error(1) }", nil},
		{"a helper of another package", "func TestA(t *testing.T) { check.Equal(t, 1, 2) }", nil},
		{"what another package made of it", "func TestA(t *testing.T) { c := check.New(t); c.Equal(1, 2) }", nil},
		{"a row's own function", "func TestA(t *testing.T) { for _, c := range cases { c.check(t) } }", nil},
		{"a function nobody declares here", "func TestA(t *testing.T) { dotImported(t) }", nil},
		{"the test put away", "func TestA(t *testing.T) { current = t; run() }", nil},
		{"t.Fatal handed on", "func TestA(t *testing.T) { onError(t.Fatal) }", nil},
		{"a panic", "func TestA(t *testing.T) { if add(1, 2) != 3 { panic(\"x\") } }", nil},
		{"a helper process", "func TestA(t *testing.T) { if os.Getenv(\"X\") == \"\" { return }; os.Exit(0) }", nil},
		{"a program for another test", "func TestA(t *testing.T) { mode := os.Getenv(\"X\"); print(mode) }", nil},
		{"one that says it is for a crash", "func TestA(t *testing.T) {\n\tvar m *M\n\tm.Close() // must not panic\n}", nil},
		{"one that says it is for an end", "func TestA(t *testing.T) {\n\t// The next line shouldn't infinite-loop.\n\tadd(1, 2)\n}", nil},
		{"one of what fuzzing found", "func TestAddWithFuzz(t *testing.T) { add(1, 2) }", nil},
		{"what the compiler compares", "func TestA(t *testing.T) { var _ Key = newKey() }", nil},
		{"one called for a race", "func TestAddRace(t *testing.T) { add(1, 2) }", nil},
		{"one that is off", "func TestA(t *testing.T) { t.Skip() }", nil},
		{"one of fuzzing", "func FuzzA(f *testing.F) { f.Fuzz(func(t *testing.T, s string) { add(1, len(s)) }) }", nil},
		{"TestMain", "func TestMain(m *testing.M) { m.Run() }", nil},
		{"no test at all", "func TestHelper(t *testing.T, n int) {}", nil},
	} {
		var got []string
		for _, f := range outcomeOf(t, registered(t, "tests.empty"), map[string]string{"a_test.go": imports + c.code + "\n"}).Findings {
			got = append(got, f.Subject)
			if f.Kind != "empty_test" || f.Certainty != arch.CertaintySuspicion {
				t.Errorf("%s: %+v", c.what, f)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}

func TestTestsEmpty_Scripts(t *testing.T) {
	empty := []string{"a"}
	for _, c := range []struct {
		src  string
		want []string
	}{
		{"it('a', () => { add(1, 2) })", empty},
		{"it('a', async () => {})", empty},
		{"describe('a', () => { it('b', () => { add(1, 2) }) })", []string{"a › b"}},
		{"function start() { add(1, 2) }\nit('a', () => { start() })", empty},
		{"it.each([1, 2])('a', (n) => { add(n, n) })", empty},

		{"it('a', () => { expect(add(1, 2)).toBe(3) })", nil},
		{"import { equal } from 'node:assert'\nit('a', () => { equal(add(1, 2), 3) })", nil},
		{"const { strict } = require('assert')\nit('a', () => { strict.equal(add(1, 2), 3) })", nil},
		{"function three(n) { expect(n).toBe(3) }\nit('a', () => { three(add(1, 2)) })", nil},
		{"const three = (n) => { expect(n).toBe(3) }\nit('a', () => { three(add(1, 2)) })", nil},
		{"it('a', () => { run({ then: (n) => { expect(n).toBe(3) } }) })", nil},
		{"it('a', () => { if (add(1, 2) !== 3) throw new Error('not 3') })", nil},
		{"it('a', (done) => { load(done) })", nil},
		{"test('a', (t) => { t.is(add(1, 2), 3) })", nil},
		{"it('a', () => { add(1, 2).should.equal(3) })", nil},
		{"it('a', () => request(app).get('/').expect(200))", nil},
		{"it('a', async () => { await screen.findByText('three') })", nil},
		{"afterEach(() => { expect(errors).toEqual([]) })\nit('a', () => { add(1, 2) })", nil},
		{"it('a', () => {\n  // @ts-expect-error a string is no number\n  add('1', 2)\n})", nil},
		{"it('renders without crashing', () => { render(1) })", nil},
		{"it('does not throw', () => { render(1) })", nil},
		{"it.skip('a', () => {})", nil},
		{"describe.skip('b', () => { it('a', () => {}) })", nil},
		{"it.todo('a')", nil},
		{"import { three } from './gone.helper'\nit('a', () => { three(add(1, 2)) })", nil},
		{"it('a', threeOf)", nil},
	} {
		var got []string
		for _, f := range outcomeOf(t, registered(t, "tests.empty"), map[string]string{"a.test.ts": c.src + "\n"}).Findings {
			got = append(got, f.Subject)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.src, got, c.want)
		}
	}
}

func TestTestsEmpty_AHelperInAnotherFile(t *testing.T) {
	const test = "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { start(t) }\n"
	helper := func(body string) string {
		return "package a\n\nimport \"testing\"\n\nfunc start(t *testing.T) { " + body + " }\n"
	}
	const script = "import { start } from './start.helper'\nit('a', () => { start() })\n"
	for _, c := range []struct {
		what   string
		files  map[string]string
		places []string
	}{
		{"one that compares nothing", map[string]string{"a_test.go": test, "start_test.go": helper("t.Helper()")}, []string{"a_test.go", "start_test.go"}},
		{"one that compares", map[string]string{"a_test.go": test, "start_test.go": helper("t.Error(1)")}, nil},
		{"one of another folder", map[string]string{"a_test.go": test, "b/start_test.go": helper("t.Helper()")}, nil},
		{"one that is no test file", map[string]string{"a_test.go": test, "start.go": helper("t.Error(1)")}, nil},
		{"a script that compares nothing", map[string]string{"a.test.ts": script, "start.helper.ts": "export function start() { add(1) }\n"}, []string{"a.test.ts", "start.helper.ts"}},
		{"a script that compares", map[string]string{"a.test.ts": script, "start.helper.ts": "export function start() { expect(1).toBe(2) }\n"}, nil},
		{"the code under test", map[string]string{"a.test.ts": strings.ReplaceAll(script, ".helper", ""), "start.ts": "export function start() { if (!x) throw new Error('x') }\n"}, []string{"a.test.ts"}},
	} {
		var places []string
		for _, f := range outcomeOf(t, registered(t, "tests.empty"), c.files).Findings {
			for _, p := range f.Places {
				places = append(places, p.File)
			}
		}
		if !slices.Equal(places, c.places) {
			t.Errorf("%s: %q, want %q", c.what, places, c.places)
		}
	}
}

// A method in a file nobody could look at may be what compares.
func TestTestsEmpty_IsKeptBackForAnUnseenFileBesideIt(t *testing.T) {
	c := registered(t, "tests.empty")
	files := map[string]string{
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { h := harness{t: t}; h.want(1) }\n",
		"a/h_test.go": "package a\n\nimport \"testing\"\n\ntype harness struct{ t *testing.T }\n\nfunc (h harness) want(n int) { h.t.Error(n) ",
	}
	if o := outcomeOf(t, c, files); len(o.Findings) != 0 || len(o.Held) != 1 {
		t.Errorf("beside it: %+v", o)
	}
	files["b/h_test.go"] = files["a/h_test.go"]
	delete(files, "a/h_test.go")
	if o := outcomeOf(t, c, files); len(o.Findings) != 1 || len(o.Held) != 0 {
		t.Errorf("in another folder: %+v", o)
	}
}

// What is off is a finding of the other check.
func TestTestsDisabledAndEmpty_ShareNoPlace(t *testing.T) {
	p := projectOf(t, map[string]string{
		"a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Skip() }\n\nfunc TestB(t *testing.T) {}\n\nfunc TestC(t *testing.T) { t.Run(\"d\", func(t *testing.T) { t.Skip() }) }\n",
		"a.test.ts": "it.skip('a', () => {})\nit('b', () => {})\ndescribe.skip('c', () => { it('d', () => {}) })\n",
		"b.test.ts": "it.only('a', () => {})\nit('b', () => {})\n",
	})
	at := map[arch.Place]string{}
	for _, sub := range []string{"tests.disabled", "tests.empty"} {
		for _, f := range runOn(t, registered(t, sub), p).Findings {
			if had := at[f.Places[0]]; had != "" {
				t.Errorf("%v is of %s and of %s", f.Places[0], had, sub)
			}
			at[f.Places[0]] = sub
		}
	}
	if len(at) != 7 {
		t.Errorf("%v", at)
	}
}

// What a check does with a file must not grow with the square of it.
func TestTestsChecks_ALongFileTakesNoLongTime(t *testing.T) {
	took := emptyTook(t, 4000)
	if took < 4*time.Second {
		return
	}
	// Or the machine is slow, and then it is slow with a quarter, too.
	if part := emptyTook(t, 1000); took > 9*part {
		t.Errorf("%s, and %s for a quarter", took, part)
	}
}

// emptyTook is the time for a file of n tests and as many helpers, in a chain.
func emptyTook(t *testing.T, n int) time.Duration {
	t.Helper()
	var g, s strings.Builder
	g.WriteString("package a\n\nimport \"testing\"\n\n")
	s.WriteString("import { it } from 'vitest'\n")
	for i := range n {
		fmt.Fprintf(&g, "func TestA%d(t *testing.T) { h%d(t) }\n\nfunc h%d(t *testing.T) { h%d(t) }\n\n", i, i, i, i+1)
		fmt.Fprintf(&s, "function h%d() { h%d() }\nit('a%d', () => { h%d() })\n", i, i+1, i, i)
	}
	fmt.Fprintf(&g, "func h%d(t *testing.T) {}\n", n)
	// Without a graph, which takes much longer than the check.
	files := map[string]string{"a_test.go": g.String(), "a.test.ts": s.String()}
	p := &rules.Project{
		Files: []rules.FileInfo{{Path: "a_test.go", Language: "go", Test: true, Lines: 1}, {Path: "a.test.ts", Language: "typescript", Test: true, Lines: 1}},
		Read:  func(name string) ([]byte, bool) { src, ok := files[name]; return []byte(src), ok },
	}
	start := time.Now()
	o := runOn(t, registered(t, "tests.empty"), p)
	took := time.Since(start)
	if len(o.Findings) != 2*n {
		t.Errorf("%d findings, not looked at: %q", len(o.Findings), o.Partial)
	}
	return took
}
