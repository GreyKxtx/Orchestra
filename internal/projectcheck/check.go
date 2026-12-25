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
	Why      string `json:"why,omitempty"`      // it was not checked, or not all of it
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

	unseen []string // code under a boundary that the graph leaves out
}

// Options say what to check.
type Options struct {
	Graph *ckg.Orchestrator
	Root  string
	Rules arch.Rules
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
	g, sources, links, err := r.gather(ctx, o)
	if err != nil {
		return nil, err
	}
	if r.unseen, err = codeNotRead(ctx, o); err != nil {
		return nil, err
	}
	r.Findings = arch.Analyze(g, o.Rules)
	if r.First {
		base = arch.BaselineOf(r.Findings, base)
	}
	base, met := base.MeetBoundaries(r.Findings, o.Rules.Deny)
	// What crossed a boundary in code that is not read now is there for all
	// anybody knows: it stays known and is not mended.
	gone := slices.DeleteFunc(arch.Compare(r.Findings, base), r.outOfSight)
	r.Fixed = mended(gone, g.Deps)
	r.Criteria = r.judge()
	r.measure(sources, links)
	if r.First || met || len(gone) > 0 {
		if err := writeBaseline(o.Root, without(base, gone)); err != nil {
			return nil, err
		}
	}
	if err := writeReport(o.Root, r); err != nil {
		return nil, err
	}
	return r, nil
}

// mended is what is gone because the code changed. A link that is there still,
// while the boundary it crossed was taken away, is not.
func mended(gone []arch.Known, deps []arch.Dep) []arch.Known {
	there := map[string]bool{}
	for _, d := range deps {
		if !d.Test {
			there[arch.FindingID(arch.KindBoundary, d.From, d.To)] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(gone), func(k arch.Known) bool { return there[k.ID] })
}

// measure fills in the marks, the size and the kind of the project.
func (r *Report) measure(sources []source, links int) {
	facts := seen{blind: r.blind() != "", unseen: len(r.unseen) > 0}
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
// also returns the files as read, and the number of links between them and
// what they import.
func (r *Report) gather(ctx context.Context, o Options) (arch.Graph, []source, int, error) {
	links, err := o.Graph.ImportLinks(ctx)
	if err != nil {
		return arch.Graph{}, nil, 0, err
	}
	g, imported := r.imports(links)

	files, err := o.Graph.ProjectFiles(ctx)
	if err != nil {
		return g, nil, 0, err
	}
	sources, err := readSources(ctx, o.Root, files)
	if err != nil {
		return g, nil, 0, err
	}
	generated := map[string]bool{}
	for _, s := range sources {
		generated[s.Path] = s.generated
	}
	funcs, err := o.Graph.Functions(ctx, arch.MinComplexity)
	if err != nil {
		return g, nil, 0, err
	}
	for _, f := range funcs {
		g.Funcs = append(g.Funcs, arch.Func{
			Name: f.Name, At: arch.Place{File: f.File, Line: f.Line}, Lines: f.Lines, Complexity: f.Complexity,
			Test: isTestFile(f.File), Generated: generated[f.File],
		})
	}

	languages, err := o.Graph.Languages(ctx)
	if err != nil {
		return g, nil, 0, err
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
	return g, sources, imported, nil
}

// imports makes the units and the dependencies of the graph, counts what became
// of the imports, and returns the number of links between a file and what it
// imports.
func (r *Report) imports(links []ckg.ImportLink) (arch.Graph, int) {
	var g arch.Graph
	linked := map[[2]string]bool{} // a file and what it imports, once
	units := map[string]string{}
	for _, l := range links {
		c := r.Coverage[l.Language]
		switch l.State {
		case ckg.ImportExternal:
			c.External++
		case ckg.ImportLinked:
			c.Linked++
			if l.File != l.Target {
				linked[[2]string{l.File, l.Target}] = true
			}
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
	return g, len(linked)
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
			c.Why = strings.Join(slices.DeleteFunc([]string{r.blind(), r.notRead()}, func(s string) bool { return s == "" }), "; ")
		}
		switch {
		case c.Problems > 0:
			c.State = StateProblems
		case c.Hints > 0:
			c.State = StateHints
		case c.Why != "":
			c.State = StateUnchecked
		}
	}
	return out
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

// codeNotRead is the code under a boundary that an ignore file or exclude_dirs
// keeps from the graph. Tests are held to no boundary.
func codeNotRead(ctx context.Context, o Options) ([]string, error) {
	var folders []string
	for _, b := range o.Rules.Deny {
		folders = append(folders, b.From, b.To)
	}
	left, err := o.Graph.LeftOut(ctx, folders)
	if err != nil {
		return nil, fmt.Errorf("look for code that is not read: %w", err)
	}
	return slices.DeleteFunc(left, isTestFile), nil
}

// notRead says what code under a boundary was not looked at, or "".
func (r *Report) notRead() string {
	const most = 3
	if len(r.unseen) == 0 {
		return ""
	}
	var names []string
	for _, p := range r.unseen[:min(most, len(r.unseen))] {
		names = append(names, fmt.Sprintf("%q", p))
	}
	if more := len(r.unseen) - most; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	return "code under a boundary was not read, an ignore file or exclude_dirs leaves it out: " + strings.Join(names, ", ")
}

// outOfSight reports a crossing that may be gone only because the file it was
// in, or what that file used, is not read now.
func (r *Report) outOfSight(k arch.Known) bool {
	if k.Kind != arch.KindBoundary {
		return false
	}
	_, to, _ := strings.Cut(k.Subject, " → ")
	return slices.ContainsFunc(r.unseen, func(p string) bool {
		in := func(file string) bool { return file == p || strings.HasPrefix(file, p+"/") }
		return slices.ContainsFunc(append(slices.Clone(k.Files), k.File), in) || in(to) || path.Dir(p) == to
	})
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
