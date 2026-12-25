// Package rules holds the catalogue of what a project's state is made of, the
// checks that fill it in, and the one pass over the project's files that runs
// them. A check is a file of its own in internal/projectcheck/checks that
// registers itself; this package knows none of them.
package rules

import "slices"

// Kind is what a part of the catalogue measures.
type Kind string

const (
	KindFill    Kind = "fill"    // how much of what should be there is there
	KindQuality Kind = "quality" // how well what is there is made
	KindNote    Kind = "note"    // for information, no part of the mark
)

// Need is what a check cannot do without a person's consent.
type Need uint8

const (
	NeedRun   Need = 1 << iota // a command of the project
	NeedNet                    // the network
	NeedModel                  // a model
)

// Sub is a line of the catalogue: one thing about a project that is checked by
// itself.
type Sub struct {
	ID       string // "tests.empty"
	Category string // "tests"
	Kind     Kind
	Fact     bool   // how sure its findings are when they do not say
	Stage    string // of the work, in which it is made: "1", "4", "5", "5b", "6"
	Needs    Need
	When     string // which projects it is about: "" all, or the word of a Condition
	Slip     bool   // one of the slips models make more often than people
}

// Where only some of a line's findings are facts (known keys among secrets,
// races seen by a run), the line says suspicion and those findings say Fact
// themselves: what forgets to say must not sound surer than it is.
var catalog = []Sub{
	{ID: "build.compiles", Kind: KindQuality, Fact: true, Stage: "5", Needs: NeedRun},
	{ID: "build.warnings", Kind: KindQuality, Fact: true, Stage: "5", Needs: NeedRun},
	{ID: "build.missing", Kind: KindQuality, Fact: true, Stage: "5", Slip: true},
	{ID: "build.platforms", Kind: KindFill, Stage: "5b"},

	{ID: "tests.present", Kind: KindFill, Fact: true, Stage: "1"},
	{ID: "tests.pass", Kind: KindQuality, Fact: true, Stage: "5", Needs: NeedRun},
	{ID: "tests.coverage", Kind: KindFill, Fact: true, Stage: "5", Needs: NeedRun},
	{ID: "tests.disabled", Kind: KindQuality, Fact: true, Stage: "5", Slip: true},
	{ID: "tests.empty", Kind: KindQuality, Stage: "5", Slip: true},

	{ID: "security.secrets", Kind: KindQuality, Stage: "5"},
	{ID: "security.tainted_path", Kind: KindQuality, Stage: "5"},
	{ID: "security.weak_protection", Kind: KindQuality, Stage: "5"},
	{ID: "security.access", Kind: KindQuality, Stage: "5", Needs: NeedModel},
	{ID: "security.logic", Kind: KindQuality, Stage: "5", Needs: NeedModel},
	{ID: "security.foreign_text", Kind: KindQuality, Stage: "5", Needs: NeedModel, When: "model"},
	{ID: "security.settings", Kind: KindQuality, Stage: "5b"},
	{ID: "security.personal_logs", Kind: KindQuality, Stage: "5b"},
	{ID: "security.outbound", Kind: KindNote, Fact: true, Stage: "5b"},

	{ID: "contracts.missing", Kind: KindQuality, Fact: true, Stage: "5", When: "sides"},
	{ID: "contracts.unused", Kind: KindQuality, Stage: "5", When: "sides"},
	{ID: "contracts.fields", Kind: KindQuality, Stage: "5", When: "sides"},
	{ID: "contracts.compat", Kind: KindQuality, Fact: true, Stage: "5b", When: "sides"},

	{ID: "errors.swallowed", Kind: KindQuality, Stage: "5", Slip: true},
	{ID: "errors.no_timeout", Kind: KindQuality, Stage: "5"},
	{ID: "errors.unclosed", Kind: KindQuality, Stage: "5"},
	{ID: "errors.races", Kind: KindQuality, Stage: "5b", Needs: NeedRun},

	{ID: "arch.cycles", Kind: KindQuality, Fact: true, Stage: "1"},
	{ID: "arch.layers", Kind: KindQuality, Fact: true, Stage: "1"},
	{ID: "arch.hubs", Kind: KindQuality, Stage: "1"},
	{ID: "arch.bounds", Kind: KindQuality, Fact: true, Stage: "6"},

	{ID: "clean.heavy", Kind: KindQuality, Fact: true, Stage: "1"},
	{ID: "clean.clones", Kind: KindQuality, Fact: true, Stage: "5"},
	{ID: "clean.stubs", Kind: KindQuality, Stage: "5", Slip: true},
	{ID: "clean.dead", Kind: KindQuality, Stage: "5b"},

	{ID: "fragile.repairs", Kind: KindQuality, Fact: true, Stage: "5"},
	{ID: "fragile.hidden", Kind: KindQuality, Stage: "5b"},

	{ID: "db.keys", Kind: KindQuality, Fact: true, Stage: "4", When: "db"},
	{ID: "db.indexes", Kind: KindQuality, Stage: "4", When: "db"},
	{ID: "db.queries", Kind: KindQuality, Fact: true, Stage: "4", When: "db"},
	{ID: "db.rollback", Kind: KindFill, Fact: true, Stage: "4", When: "db"},
	{ID: "db.loop", Kind: KindQuality, Stage: "5b", When: "db"},

	{ID: "deps.vulnerable", Kind: KindQuality, Fact: true, Stage: "5", Needs: NeedRun | NeedNet},
	{ID: "deps.outdated", Kind: KindQuality, Fact: true, Stage: "5", Needs: NeedNet},
	{ID: "deps.unused", Kind: KindQuality, Stage: "5"},
	{ID: "deps.licenses", Kind: KindQuality, Stage: "5b"},

	{ID: "docs.packages", Kind: KindFill, Fact: true, Stage: "1"},
	{ID: "docs.start", Kind: KindFill, Fact: true, Stage: "5"},
	{ID: "docs.lies", Kind: KindQuality, Stage: "5b"},

	{ID: "ready.settings", Kind: KindFill, Fact: true, Stage: "5"},
	{ID: "ready.ci", Kind: KindFill, Fact: true, Stage: "5"},
	{ID: "ready.start", Kind: KindFill, Fact: true, Stage: "5"},
	{ID: "ready.log", Kind: KindFill, Stage: "5"},
	{ID: "ready.weight", Kind: KindQuality, Fact: true, Stage: "5b"},
	{ID: "ready.ui", Kind: KindQuality, Stage: "5b", When: "ui"},
}

var subs = map[string]Sub{}

func init() {
	for i := range catalog {
		s := &catalog[i]
		s.Category = categoryOf(s.ID)
		subs[s.ID] = *s
	}
}

// Catalog lists the lines in the order they are shown.
func Catalog() []Sub { return slices.Clone(catalog) }

// SubOf is the line of an id.
func SubOf(id string) (Sub, bool) {
	s, ok := subs[id]
	return s, ok
}
