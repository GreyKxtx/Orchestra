// Package projectcheck works out a project's state: what is wrong with it, by
// criterion, for a person and for the model alike. It gathers the facts — from
// the code graph so far — hands them to the packages that judge, and compares
// what they find with what was known before. No model takes part.
package projectcheck

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// Criteria beside those of package arch.
const (
	CriterionBuild    = "build"
	CriterionTests    = "tests"
	CriterionClones   = "clones"
	CriterionSecurity = "security"
	CriterionFragile  = "fragile"
)

// States of a criterion. Good is said only of what was looked at whole.
const (
	StateGood      = "good"
	StateProblems  = "problems"
	StateHints     = "hints"
	StateUnchecked = "unchecked"
)

// Criterion is one line of the state.
type Criterion struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Problems int    `json:"problems,omitempty"`
	Hints    int    `json:"hints,omitempty"`
	New      int    `json:"new,omitempty"`
	Accepted int    `json:"accepted,omitempty"` // not counted among the problems and the hints
	// Why is what the check did not see. Beside "good" it is a note.
	Why string `json:"why,omitempty"`

	brief string // Why for the model; "" in a report that was read back
}

// Report is a project's state.
type Report struct {
	At       time.Time      `json:"at"`
	First    bool           `json:"first,omitempty"` // there was nothing to compare with
	Criteria []Criterion    `json:"criteria"`
	Findings []arch.Finding `json:"findings"`
	Fixed    []arch.Known   `json:"fixed,omitempty"` // known before and gone since
	Coverage arch.Coverage  `json:"coverage,omitempty"`
	// Unread are the languages of the project whose imports are not read, with
	// the number of files.
	Unread map[string]int `json:"unread,omitempty"`
	// Categories are the marks, always all eight; a report of an older check
	// has none of what follows. Total is the mean of the marked ones, Checked
	// their number. None of it is for the model: see BriefOf.
	Categories []Category `json:"categories,omitempty"`
	Total      *float64   `json:"total,omitempty"`
	Checked    int        `json:"checked,omitempty"`
	Size       Size       `json:"size,omitzero"`
	Shape      *Shape     `json:"shape,omitempty"`

	unseen unseen // what of the boundaries was not checked
	untold untold
}

// untold are the imports that name no target, the tests' aside: it lies in how
// they are written, so they are noted and hold nothing back (S5-40).
type untold struct {
	running, unread    int    // only running the code tells; the statement was not understood
	aRunning, anUnread string // the first of each
}

func (u *untold) count(l ckg.ImportLink) {
	n, first := &u.running, &u.aRunning
	if l.State == ckg.ImportUnknown {
		n, first = &u.unread, &u.anUnread
	}
	if *n++; *n == 1 {
		*first = fmt.Sprintf("%s:%d: %s", l.File, l.Line, l.Raw)
	}
}

func (u untold) note() string {
	var parts []string
	switch u.running {
	case 0:
	case 1:
		parts = append(parts, "of 1 import only running the code tells the target, as in "+u.aRunning)
	default:
		parts = append(parts, fmt.Sprintf("of %d imports only running the code tells the target, as in %s", u.running, u.aRunning))
	}
	switch u.unread {
	case 0:
	case 1:
		parts = append(parts, "1 import statement could not be read, as in "+u.anUnread)
	default:
		parts = append(parts, fmt.Sprintf("%d import statements could not be read, as in %s", u.unread, u.anUnread))
	}
	return strings.Join(parts, "; ")
}

// Options say what to check.
type Options struct {
	Graph *ckg.Orchestrator
	Root  string
	Rules arch.Rules
	// Stale, if set, says why the rules are not for the code the graph has:
	// they are checked, and what is found is all that can be said.
	Stale string
}

// running lets one check at a time read and write the baseline: a person's and
// the agents' may come together.
var running sync.Mutex

// Run brings the graph up to date, checks the project and keeps the result in
// .orchestra. The first report is what later ones are compared with.
func Run(ctx context.Context, o Options) (*Report, error) {
	running.Lock()
	defer running.Unlock()
	base, had, err := readBaseline(o.Root)
	if err != nil {
		return nil, err
	}
	if err := o.Graph.UpdateGraph(ctx); err != nil {
		return nil, fmt.Errorf("update the code graph: %w", err)
	}
	r := &Report{At: time.Now().UTC(), First: !had, Coverage: arch.Coverage{}, Unread: map[string]int{}}
	var last *Report
	if had {
		last, _ = Last(o.Root) // one that cannot be read tells nothing, and is written anew
	}
	g, sources, links, err := r.gather(ctx, o)
	if err != nil {
		return nil, err
	}
	if r.unseen, err = unseenOf(ctx, o, sources, links); err != nil {
		return nil, err
	}
	r.Findings = arch.Analyze(g, o.Rules)
	if r.First {
		base = arch.BaselineOf(r.Findings, base)
	}
	base, met := base.MeetBoundaries(r.Findings, o.Rules.Deny)
	// What crossed a boundary that was not checked whole is there for all
	// anybody knows: it stays known and is not mended.
	base, gone, moved := r.keep(base, arch.Compare(r.Findings, base), last)
	r.Fixed = mended(gone, o.Rules.Deny)
	r.Criteria = r.judge()
	r.measure(sources, linkedPairs(links))
	if r.First || met || moved || len(gone) > 0 {
		if err := writeBaseline(o.Root, without(base, gone)); err != nil {
			return nil, err
		}
	}
	if err := writeReport(o.Root, r); err != nil {
		return nil, err
	}
	return r, nil
}

// mended is what is gone because the code changed. Of a boundary that was taken
// away nobody looked whether its links are there still.
func mended(gone []arch.Known, deny []arch.Boundary) []arch.Known {
	return slices.DeleteFunc(slices.Clone(gone), func(k arch.Known) bool {
		return k.Kind == arch.KindBoundary && !crosses(k, deny)
	})
}

// measure fills in the marks, the size and the kind of the project.
func (r *Report) measure(sources []source, links int) {
	facts := seen{blind: r.blind() != "", unseen: r.unseen.any()}
	lines, goLines := 0, 0 // of the project's own code
	for _, s := range sources {
		if !s.own() {
			continue
		}
		facts.complexity = facts.complexity || ckg.MeasuresComplexity(s.Path)
		// Not r.Unread: a fixture in another language is no part of the project.
		facts.unread = facts.unread || !ckg.LinksImports(s.Language)
		lines += s.lines
		if s.Language == "go" {
			goLines += s.lines
		}
	}
	// The Go packages speak for the project only when Go is half of it or more.
	var packages []goPackage
	if 2*goLines >= lines {
		packages = goPackages(sources)
	}
	facts.packages = len(packages)
	for _, p := range packages {
		if !p.test {
			facts.withoutTests++
		}
		facts.unreadable = facts.unreadable || p.unreadable
		if p.read {
			facts.described++
			if !p.doc {
				facts.withoutDocs++
			}
		}
	}
	r.Categories, r.Total, r.Checked = score(r.Findings, facts)
	r.Size = sizeOf(sources, links)
	r.Shape = shapeOf(packages, sources, r.Findings, facts.blind)
}

// gather makes the graph package arch looks at, and counts what it lacks. It
// also returns the files as read, and what became of their imports.
func (r *Report) gather(ctx context.Context, o Options) (arch.Graph, []source, []ckg.ImportLink, error) {
	links, err := o.Graph.ImportLinks(ctx)
	if err != nil {
		return arch.Graph{}, nil, nil, err
	}
	g := r.imports(links)

	files, err := o.Graph.ProjectFiles(ctx)
	if err != nil {
		return g, nil, nil, err
	}
	sources, err := readSources(ctx, o.Root, files)
	if err != nil {
		return g, nil, nil, err
	}
	generated := map[string]bool{}
	for _, s := range sources {
		generated[s.Path] = s.generated
	}
	funcs, err := o.Graph.Functions(ctx, arch.MinComplexity)
	if err != nil {
		return g, nil, nil, err
	}
	for _, f := range funcs {
		g.Funcs = append(g.Funcs, arch.Func{
			Name: f.Name, At: arch.Place{File: f.File, Line: f.Line}, Lines: f.Lines, Complexity: f.Complexity,
			Test: isTestFile(f.File), Generated: generated[f.File],
		})
	}

	languages, err := o.Graph.Languages(ctx)
	if err != nil {
		return g, nil, nil, err
	}
	for lang, n := range languages {
		switch {
		case ckg.LinksImports(lang):
			if _, ok := r.Coverage[lang]; !ok {
				r.Coverage[lang] = arch.Links{}
			}
		case lang != "html" && lang != "css":
			r.Unread[lang] = n
		}
	}
	return g, sources, links, nil
}

// imports makes the units and the dependencies of the graph, and counts what
// became of the imports.
func (r *Report) imports(links []ckg.ImportLink) arch.Graph {
	var g arch.Graph
	units := map[string]string{}
	for _, l := range links {
		if l.Untold() {
			if !isTestFile(l.File) {
				r.untold.count(l)
			}
			continue
		}
		c := r.Coverage[l.Language]
		switch l.State {
		case ckg.ImportExternal:
			c.External++
		case ckg.ImportLinked:
			c.Linked++
		default: // meant for the project, and nobody can say for what in it
			c.Unresolved++
		}
		r.Coverage[l.Language] = c
		if d, ok := depOf(l); ok {
			units[d.From], units[d.To] = l.Language, l.Language
			g.Deps = append(g.Deps, d)
		}
	}
	for id, lang := range units {
		g.Units = append(g.Units, arch.Unit{ID: id, Language: lang, Door: isDoor(id)})
	}
	sort.Slice(g.Units, func(a, b int) bool { return g.Units[a].ID < g.Units[b].ID })
	return g
}

// linkedPairs counts the links between a file and what it imports, each once.
func linkedPairs(links []ckg.ImportLink) int {
	linked := map[[2]string]bool{}
	for _, l := range links {
		if l.State == ckg.ImportLinked && l.File != l.Target {
			linked[[2]string{l.File, l.Target}] = true
		}
	}
	return len(linked)
}

// judge sums the findings up by criterion.
func (r *Report) judge() []Criterion {
	const notYet = "this version does not check it"
	out := []Criterion{
		{Name: CriterionBuild, State: StateUnchecked, Why: notYet},
		{Name: CriterionTests, State: StateUnchecked, Why: notYet},
		{Name: arch.CriterionArch, State: StateGood},
		{Name: arch.CriterionLogic, State: StateGood},
		{Name: CriterionClones, State: StateUnchecked, Why: notYet},
		{Name: CriterionSecurity, State: StateUnchecked, Why: notYet},
		{Name: CriterionFragile, State: StateUnchecked, Why: notYet},
	}
	for i := range out {
		c := &out[i]
		if c.State == StateUnchecked {
			continue
		}
		for _, f := range r.Findings {
			switch {
			case f.Criterion != c.Name:
				continue
			case f.Status == arch.StatusAccepted:
				c.Accepted++
				continue
			case f.Level == arch.LevelProblem:
				c.Problems++
			default:
				c.Hints++
			}
			if f.Status == arch.StatusNew {
				c.New++
			}
		}
		if c.Name == arch.CriterionArch {
			c.Why = sentences(r.unseen.stale, r.blind(), r.unseen.text(false))
			c.brief = sentences(r.unseen.stale, r.blind(), r.unseen.text(true), r.unseen.note(), r.untold.note())
		}
		switch {
		case c.Problems > 0:
			c.State = StateProblems
		case c.Hints > 0:
			c.State = StateHints
		case c.Why != "":
			c.State = StateUnchecked
		}
		if c.Name == arch.CriterionArch {
			c.Why = sentences(c.Why, r.unseen.note(), r.untold.note())
		}
	}
	return out
}

func sentences(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "; ")
}

// blind says what of the project's structure the graph does not see, or "".
func (r *Report) blind() string {
	var parts []string
	for _, lang := range sorted(r.Coverage) {
		if !r.Coverage.Enough(lang) {
			parts = append(parts, fmt.Sprintf("%s: only %.0f%% of the project's own imports are linked", lang, 100*r.Coverage[lang].Share()))
		}
	}
	if len(r.Coverage) == 0 {
		parts = append(parts, "no language whose imports are read")
	}
	return strings.Join(parts, "; ")
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func isDoor(file string) bool {
	base := path.Base(file)
	return base == "__init__.py" || strings.TrimSuffix(base, path.Ext(base)) == "index"
}

// The check and the rules must agree on what is a test and what is generated.
func isTestFile(file string) bool               { return rules.IsTestFile(file) }
func isGenerated(file string, data []byte) bool { return rules.IsGenerated(file, data) }
