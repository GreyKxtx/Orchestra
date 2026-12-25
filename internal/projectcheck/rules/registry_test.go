package rules

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

func silentFile(*File) []Hit { return nil }

func doneProject(context.Context, *Project) (Outcome, error) {
	return Outcome{State: StateDone}, nil
}

// panicOf is what f panicked with, "" when it did not.
func panicOf(f func()) (said string) {
	defer func() {
		if v := recover(); v != nil {
			said = fmt.Sprint(v)
		}
	}()
	f()
	return ""
}

func TestRegister_AMistakeStopsTheProgram(t *testing.T) {
	ok := Check{Sub: "tests.empty", Rev: 1, File: silentFile}
	for name, c := range map[string]struct {
		change func(*Check)
		says   string
	}{
		"no such line":         {func(c *Check) { c.Sub = "tests.nothing" }, "no such line"},
		"twice":                {func(c *Check) { c.Sub = "tests.disabled" }, "registered twice"},
		"no form":              {func(c *Check) { c.File = nil }, "exactly one"},
		"two forms":            {func(c *Check) { c.Project = doneProject }, "exactly one"},
		"half a Join":          {func(c *Check) { c.File, c.Join = nil, &Join{Collect: func(*File) any { return nil }} }, "both Collect and Done"},
		"CouldHold twice":      {func(c *Check) { c.CouldHold = func(arch.Finding, Unseen) bool { return true } }, "CouldHold"},
		"no revision":          {func(c *Check) { c.Rev = 0 }, "Rev"},
		"a misspelt language":  {func(c *Check) { c.Langs = []string{"golang"} }, `"golang"`},
		"a share file by file": {func(c *Check) { c.Sub = "tests.present" }, "share"},
		"nothing wrong":        {func(*Check) {}, ""},
	} {
		r := newRegistry()
		r.register(Check{Sub: "tests.disabled", Rev: 1, File: silentFile})
		x := ok
		c.change(&x)
		if said := panicOf(func() { r.register(x) }); (said == "") != (c.says == "") || !strings.Contains(said, c.says) {
			t.Errorf("%s: panic %q, want one that says %q", name, said, c.says)
		}
	}
}

func TestRegisterCondition_AMistakeStopsTheProgram(t *testing.T) {
	holds := Condition{Holds: func(*Project, []Got) bool { return true }}
	r := newRegistry()
	r.registerCondition("db", holds)
	for name, f := range map[string]func(){
		"twice":               func() { r.registerCondition("db", holds) },
		"a word nobody uses":  func() { r.registerCondition("database", holds) },
		"no word":             func() { r.registerCondition("", holds) },
		"no Holds":            func() { r.registerCondition("ui", Condition{}) },
		"a misspelt language": func() { r.registerCondition("ui", Condition{Langs: []string{"ts"}, Holds: holds.Holds}) },
	} {
		if panicOf(f) == "" {
			t.Errorf("%s: no panic", name)
		}
	}
}

func TestChecks_AreThoseThatAreOnInTheOrderOfTheCatalogue(t *testing.T) {
	r := newRegistry()
	r.register(Check{Sub: "errors.unclosed", Rev: 1, On: true, File: silentFile})
	r.register(Check{Sub: "tests.empty", Rev: 1, File: silentFile})
	r.register(Check{Sub: "build.missing", Rev: 1, On: true, Project: doneProject})
	names := func(checks []Check) string {
		var out []string
		for _, c := range checks {
			out = append(out, c.Sub)
		}
		return strings.Join(out, " ")
	}
	if got := names(r.on()); got != "build.missing errors.unclosed" {
		t.Errorf("on: %s", got)
	}
	if got := names(r.all()); got != "build.missing tests.empty errors.unclosed" {
		t.Errorf("all: %s", got)
	}
}

func TestLanguages_AreThoseOfTheGraph(t *testing.T) {
	named := map[string]bool{}
	for _, ext := range strings.Fields(".go .py .ts .tsx .js .jsx .java .rs .c .cpp .cs .kt .scala .rb .php .ex .swift .html .css") {
		named[ckg.LanguageFromExt(ext)] = true
	}
	for _, l := range languages {
		if !named[l] {
			t.Errorf("the graph calls nothing %q", l)
		}
		delete(named, l)
	}
	if len(named) > 0 {
		t.Errorf("languages of the graph no check can name: %v", named)
	}
}
