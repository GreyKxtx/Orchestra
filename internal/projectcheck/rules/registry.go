package rules

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/orchestra/orchestra/internal/arch"
)

// Check fills in one line of the catalogue. It has exactly one of File, Join
// and Project. No check starts a command of the project or reaches the network:
// what needs that reads the result of a run a person asked for.
type Check struct {
	Sub   string
	Rev   int    // from 1; raise it when the check finds other things than before
	On    bool   // off, the line stays "this version does not check it" for a person
	Trial string // what a trial on real projects showed, in words
	// Langs are the languages of the graph the check reads, by the names the
	// graph gives them: "tsx" and "jsx" are languages of their own, see
	// Scripts. Empty: any file of the project, documents and settings too.
	Langs     []string
	Generated bool // it sees the files no one writes by hand as well

	// File looks at one file with no regard to the rest of the project.
	File func(*File) []Hit
	// Join collects from every file and judges once it has them all.
	Join *Join
	// Project looks at the project as the graph has it. It must give up when
	// ctx is done. Its error is shown: it must not quote a file, which may
	// hold somebody's key.
	Project func(ctx context.Context, p *Project) (Outcome, error)
	// CouldHold is of a Project check what Join.CouldHold is of a Join.
	CouldHold func(f arch.Finding, u Unseen) bool
}

// Join is a check in two steps.
type Join struct {
	// Collect takes from a file what Done needs, nil for nothing. It must be
	// made of the check's own strings and numbers: a node of the file's tree
	// is gone once the file is, and touching it then kills the program.
	Collect func(*File) any
	Done    func(p *Project, got []Got) Outcome // got is in the order of the paths
	// CouldHold keeps the check from calling absent what it has not looked
	// for. After Done it is asked of every finding and every file of p.Unseen,
	// and those Done asked p.Read for in vain: if that file could hold what
	// would make the finding wrong — the route a call has no route for — the
	// finding is not made, and the line says it was not checked in full. False
	// for a finding that rests only on what was seen. Without CouldHold any
	// unseen file holds back every finding.
	CouldHold func(f arch.Finding, u Unseen) bool
}

// Got is what Collect took from a file.
type Got struct {
	Path string
	Fact any
}

// Condition tells which projects some lines of the catalogue are about. It
// collects in the same pass over the files the checks look at.
type Condition struct {
	// Langs are as in Check. Say them: when Holds says no and a file in them
	// could not be looked at, the lines are shown and say that nobody can tell.
	// Without them a Collect is doubted for any file that could not be read, and
	// a condition with no Collect for none but those Holds asked for itself: its
	// lines then vanish though the answer may lie in a file nobody could see.
	Langs   []string
	Collect func(*File) any                  // as in Join; nil when Project says enough
	Holds   func(p *Project, got []Got) bool // got is in the order of the paths
}

// Hit is a place a check found, before it is a finding.
type Hit struct {
	Kind    string // a word that never changes: "empty_test"
	Line    int
	Symbol  string // the function around the place, "" outside of any
	Subject string // what exactly; never the value of a secret
	Note    string // one phrase, cut at 200 characters
	Fact    *bool  // nil: as the catalogue has it
	Grave   bool   // as bad in a large project as in a small one; may cap the category
	ByHand  bool   // to be looked at by a person: listed, and counts for nothing
}

// State is how a check went.
type State string

const (
	StateDone          State = "done"
	StateNotApplicable State = "not_applicable" // nothing in this project for it to be about
	// The check exists and did not get through here.
	StateNoConsent   State = "no_consent"
	StateNoNetwork   State = "no_network"
	StateUnsupported State = "unsupported"
	StateFailed      State = "failed"
	StateNotRun      State = "not_run"
	StateStale       State = "stale"
	// There is no such check yet.
	StateNotBuilt State = "not_built"
)

// Outcome is what a check has to say.
type Outcome struct {
	State    State // must be said: an outcome with none is a failed check
	Have, Of int   // of a KindFill line
	Findings []arch.Finding
	Counts   map[string]int
	Partial  string // what was not looked at; the category is then capped
	Note     string // what cannot be read by its nature: said beside the mark, and costs nothing
	// Unseen are the files that were not looked at, or not whole: they could
	// not be read or parsed, are too large, or took too long. What was known of
	// them is neither gone nor new. The run fills it in, with the files a check
	// asked Project.Read for in vain; a check adds those it read and could make
	// nothing of, and CouldHold is asked of them too.
	Unseen []string
	// Held are the ids of the findings CouldHold kept back: what was known of
	// them is not gone. The run fills it in; what a check says here is dropped.
	Held []string
	Why  string // of every state but StateDone
}

// Scripts are the languages of the graph that JavaScript and TypeScript are
// written in: a check of the one that leaves the others out sees half of it.
var Scripts = []string{"typescript", "tsx", "javascript", "jsx"}

// languages are the names the graph gives. A misspelt one would make a check
// that never sees a file.
var languages = []string{
	"go", "python", "typescript", "tsx", "javascript", "jsx", "java", "rust", "c", "cpp", "csharp",
	"kotlin", "scala", "ruby", "php", "elixir", "swift", "html", "css",
}

type registry struct {
	checks     map[string]Check
	conditions map[string]Condition
}

func newRegistry() registry {
	return registry{checks: map[string]Check{}, conditions: map[string]Condition{}}
}

// global is filled by the init functions of the checks and only read after.
var global = newRegistry()

// Register adds a check. It is called from init, and a check that cannot be
// added is a mistake in the program: it panics.
func Register(c Check) { global.register(c) }

// RegisterCondition says how to tell whether the lines with this word are
// about a project. It is called from init and panics like Register.
func RegisterCondition(when string, c Condition) { global.registerCondition(when, c) }

// Checks are the checks that are on, in the order of the catalogue.
func Checks() []Check { return global.on() }

// Registered are all checks, those that are off too.
func Registered() []Check { return global.all() }

func (r registry) register(c Check) {
	fail := func(what string) { panic(fmt.Sprintf("rules: check %q: %s", c.Sub, what)) }
	s, ok := subs[c.Sub]
	if !ok {
		fail("no such line in the catalogue")
	}
	if _, twice := r.checks[c.Sub]; twice {
		fail("registered twice")
	}
	forms := 0
	for _, has := range []bool{c.File != nil, c.Join != nil, c.Project != nil} {
		if has {
			forms++
		}
	}
	switch {
	case forms != 1:
		fail("it must have exactly one of File, Join and Project")
	case c.Join != nil && (c.Join.Collect == nil || c.Join.Done == nil):
		fail("a Join must have both Collect and Done")
	case c.File != nil && s.Kind == KindFill:
		fail("a share of something cannot be told file by file: use Join or Project")
	case c.CouldHold != nil && c.Project == nil:
		fail("CouldHold is of a Project check; a Join has its own, and a File check misses nothing in other files")
	case c.Rev < 1:
		fail("Rev starts from 1")
	}
	if l, ok := unknownLanguage(c.Langs); ok {
		fail(fmt.Sprintf("the graph has no language %q", l))
	}
	c.Langs = slices.Clone(c.Langs)
	r.checks[c.Sub] = c
}

func (r registry) registerCondition(when string, c Condition) {
	fail := func(what string) { panic(fmt.Sprintf("rules: condition %q: %s", when, what)) }
	if when == "" || !slices.ContainsFunc(catalog, func(s Sub) bool { return s.When == when }) {
		fail("no line of the catalogue asks for it")
	}
	if _, twice := r.conditions[when]; twice {
		fail("registered twice")
	}
	if c.Holds == nil {
		fail("it must have Holds")
	}
	if l, ok := unknownLanguage(c.Langs); ok {
		fail(fmt.Sprintf("the graph has no language %q", l))
	}
	c.Langs = slices.Clone(c.Langs)
	r.conditions[when] = c
}

func unknownLanguage(langs []string) (string, bool) {
	for _, l := range langs {
		if !slices.Contains(languages, l) {
			return l, true
		}
	}
	return "", false
}

func (r registry) all() []Check {
	out := make([]Check, 0, len(r.checks))
	for _, c := range r.checks {
		out = append(out, c)
	}
	return inOrder(out)
}

func (r registry) on() []Check {
	return slices.DeleteFunc(r.all(), func(c Check) bool { return !c.On })
}

// inOrder sorts checks by the catalogue.
func inOrder(checks []Check) []Check {
	place := make(map[string]int, len(catalog))
	for i, s := range catalog {
		place[s.ID] = i
	}
	slices.SortFunc(checks, func(a, b Check) int { return cmp.Compare(place[a.Sub], place[b.Sub]) })
	return checks
}
