package checks

import (
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "tests.disabled", Rev: 1, On: true,
		Trial: "Of 19 projects in Go, TypeScript and JavaScript 9 have such tests: 19 found, all looked at, 19 right. Every one was a disabled_test; only_test was met in none.",
		Langs: append([]string{"go"}, rules.Scripts...),
		File:  disabledHits,
	})
}

// disabledHits are the places that keep tests from running, whatever the
// machine. What is off under a condition — the system, a variable, -short —
// runs somewhere.
func disabledHits(f *rules.File) []rules.Hit {
	code := rules.TestCodeOf(f)
	if code == nil {
		return nil
	}
	var hits []rules.Hit
	for _, m := range code.Marks {
		h := rules.Hit{Kind: "disabled_test", Line: m.Line, Symbol: m.Name, Subject: m.How, Note: "it never runs: it is skipped under no condition"}
		if m.Late {
			h.Note = "it always ends here as skipped, under no condition"
		}
		if m.Only {
			h.Kind, h.Note = "only_test", "the other tests of the file do not run while it is marked so"
		}
		hits = append(hits, h)
	}
	return hits
}
