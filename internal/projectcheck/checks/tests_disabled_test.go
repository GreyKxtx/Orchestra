package checks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// saidOf is each finding as "kind line subject".
func testsSaid(o rules.Outcome) []string {
	var said []string
	for _, f := range o.Findings {
		said = append(said, fmt.Sprintf("%s %d %s", f.Kind, f.Places[0].Line, f.Subject))
	}
	return said
}

func TestTestsDisabled_Go(t *testing.T) {
	const head = "package a\n\nimport (\n\t\"runtime\"\n\t\"testing\"\n)\n\nvar _ = runtime.GOOS\n\n"
	for _, c := range []struct {
		what, body string
		want       []string
	}{
		{"the first line", "t.Skip(\"later\")\n\tcheck(t)", []string{"disabled_test 11 t.Skip"}},
		{"after other work", "x := 1\n\tt.SkipNow()\n\tcheck(t, x)", []string{"disabled_test 12 t.SkipNow"}},
		{"a part", "t.Run(\"b\", func(t *testing.T) { t.Skipf(\"%d\", 1) })", []string{"disabled_test 11 t.Skipf"}},
		{"every part", "for _, c := range cases {\n\t\tt.Run(c.name, func(t *testing.T) { t.Skip() })\n\t}", []string{"disabled_test 12 t.Skip"}},
		{"testing.Short", "if testing.Short() {\n\t\tt.Skip(\"long\")\n\t}\n\tcheck(t)", nil},
		{"the system", "if runtime.GOOS == \"windows\" {\n\t\tt.Skip(\"no\")\n\t}", nil},
		{"a switch", "switch runtime.GOOS {\n\tcase \"linux\":\n\t\tt.Skip(\"no\")\n\t}", nil},
		{"a way out before", "if ready() {\n\t\tcheck(t)\n\t\treturn\n\t}\n\tt.Skip(\"not ready\")", nil},
		{"the next row", "for _, c := range cases {\n\t\tif c.ok {\n\t\t\tcontinue\n\t\t}\n\t\tt.Skip()\n\t}", nil},
		{"all was compared", "t.Error(\"x\")\n\tt.Skip(\"the rest is for later\")", nil},
		{"another's Skip", "p.Skip()", nil},
		{"in a cleanup", "t.Cleanup(func() { t.Skip() })", nil},
	} {
		src := head + "func TestA(t *testing.T) {\n\t" + c.body + "\n}\n"
		if got := testsSaid(outcomeOf(t, registered(t, "tests.disabled"), map[string]string{"a_test.go": src})); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	skipped := head + "func TestA(t *testing.T) {\n\tt.Skip()\n}\n"
	for name, src := range map[string]string{
		"a_windows_test.go":      skipped,
		"tagged_test.go":         "//go:build linux\n\n" + skipped,
		"testdata/a_test.go":     skipped,
		"a.go":                   skipped,
		"helper_test.go":         strings.Replace(skipped, "TestA", "needsNet", 1),
		"by_another_a_test.go":   strings.Replace(skipped, "*testing.T", "*mine.T", 1),
		"no_parameter_x_test.go": head + "func TestA() {\n\tt.Skip()\n}\n",
	} {
		if got := testsSaid(outcomeOf(t, registered(t, "tests.disabled"), map[string]string{name: src})); got != nil {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Whatever a line directive says, the place is one of this file.
	got := testsSaid(outcomeOf(t, registered(t, "tests.disabled"), map[string]string{"a_test.go": "//line grammar.y:5000\n" + skipped}))
	if !slices.Equal(got, []string{"disabled_test 12 t.Skip"}) {
		t.Errorf("with a line directive: %q", got)
	}
}

// A test that does something first does run.
func TestTestsDisabled_LoopsAndNamesOfItsOwn(t *testing.T) {
	const head = "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n"
	for _, c := range []struct {
		what, file, src string
		found           int
	}{
		{"until it is ready", "a_test.go", head + "\tfor !ready() {\n\t\tt.Skip(\"no\")\n\t}\n\tcheck(t)\n}\n", 0},
		{"over what is missing", "a_test.go", head + "\tfor _, m := range missing() {\n\t\tt.Skip(m)\n\t}\n\tcheck(t)\n}\n", 0},
		{"a loop with no condition", "a_test.go", head + "\tfor {\n\t\tt.Skip(\"no\")\n\t}\n}\n", 1},
		{"every part of a table", "a_test.go", head + "\tfor range rows {\n\t\tt.Run(\"x\", func(t *testing.T) { t.Skip(\"no\") })\n\t}\n}\n", 1},
		{"fit of the runner", "a.test.ts", "fit('a', () => { expect(1).toBe(1) })\n", 1},
		{"fit of the project", "a.test.ts", "import { fit } from './fit'\n\nfit('a', () => { expect(1).toBe(1) })\n", 0},
		{"fit of this file", "a.test.ts", "fit('a', () => { expect(1).toBe(1) })\n\nfunction fit(name, work) { work() }\n", 0},
		{"test of the project", "a.test.ts", "import { test } from './fixtures'\n\ntest.only('a', () => { expect(1).toBe(1) })\n", 1},
	} {
		if o := outcomeOf(t, registered(t, "tests.disabled"), map[string]string{c.file: c.src}); len(o.Findings) != c.found {
			t.Errorf("%s: %+v", c.what, o.Findings)
		}
	}
}

func TestTestsDisabled_SaysWhatRuns(t *testing.T) {
	for body, late := range map[string]bool{
		"t.Skip()\n\tcheck(t)": false, "x := 1\n\tt.Skip()\n\tcheck(t, x)": true, "x := 1\n\t{\n\t\tt.Skip()\n\t}\n\tcheck(t, x)": true,
		"x := 1\n\tt.Run(\"b\", func(t *testing.T) { t.Skip() })\n\tcheck(t, x)": false,
	} {
		o := outcomeOf(t, registered(t, "tests.disabled"), map[string]string{"a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\t" + body + "\n}\n"})
		if len(o.Findings) != 1 || strings.Contains(o.Findings[0].Note, "never runs") == late {
			t.Errorf("%s: %+v", body, o.Findings)
		}
	}
}

func TestTestsDisabled_Scripts(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
	}{
		{"it.skip('a', () => { expect(1).toBe(1) })", []string{"disabled_test 1 it.skip"}},
		{"xit('a', () => {})", []string{"disabled_test 1 xit"}},
		{"xdescribe('a', () => { it('b', () => {}) })", []string{"disabled_test 1 xdescribe"}},
		{"describe.skip('a', () => {\n  it('b', () => {})\n})", []string{"disabled_test 1 describe.skip"}},
		{"describe('a', () => {\n  test.todo('b')\n})", []string{"disabled_test 2 test.todo"}},
		{"test('a', { skip: true }, () => {})", []string{"disabled_test 1 test { skip }"}},
		{"it.skip.each([1, 2])('a %d', (n) => {})", []string{"disabled_test 1 it.skip.each"}},
		{"test.describe.skip('a', () => {})", []string{"disabled_test 1 test.describe.skip"}},
		{"it.only('a', () => {})\nit('b', () => {})", []string{"only_test 1 it.only"}},
		{"fdescribe(`a`, () => {})", []string{"only_test 1 fdescribe"}},
		{"cases.forEach((c) => { it.skip('a', () => {}) })", []string{"disabled_test 1 it.skip"}},

		{"it('a', () => {})", nil},
		{"if (!process.env.DB) { it.skip('a', () => {}) } else { it('a', () => {}) }", nil},
		{"const maybe = process.env.DB ? it : it.skip\nmaybe('a', () => {})", nil},
		{";(process.env.DB ? it : it.skip)('a', () => {})", nil},
		{"process.env.DB || it.skip('a', () => {})", nil},
		{"it.skipIf(process.platform === 'win32')('a', () => {})", nil},
		{"test('a', async () => { test.skip(browserName === 'webkit', 'not there') })", nil},
		{"test('a', () => { test.skip() })", nil},
		{"function later(name) { it.skip(name, () => {}) }", nil},
		{"function later() { it.skip('a', () => {}) }", nil},
		{"onLinux(() => { it.skip('a', () => {}) })", nil},
		{"stream.skip('a', () => {})", nil},
		{"test('a', { skip: !process.env.DB }, () => {})", nil},
	} {
		if got := testsSaid(outcomeOf(t, registered(t, "tests.disabled"), map[string]string{"a.test.ts": c.src + "\n"})); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.src, got, c.want)
		}
	}
	if got := testsSaid(outcomeOf(t, registered(t, "tests.disabled"), map[string]string{"list.ts": "it.skip('a', () => {})\n"})); got != nil {
		t.Errorf("in a file that is no test: %q", got)
	}
}
