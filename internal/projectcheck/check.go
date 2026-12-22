// Package projectcheck works out a project's state: what is wrong with it, by
// criterion, for a person and for the model alike. It gathers the facts — from
// the code graph so far — hands them to the packages that judge, and compares
// what they find with what was known before. No model takes part.
package projectcheck

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/fsutil"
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
	g, err := r.gather(ctx, o)
	if err != nil {
		return nil, err
	}
	r.Findings = arch.Analyze(g, o.Rules)
	if r.First {
		base = arch.BaselineOf(r.Findings, base)
	}
	r.Fixed = arch.Compare(r.Findings, base)
	r.Criteria = r.judge()
	if r.First || len(r.Fixed) > 0 {
		if err := writeBaseline(o.Root, without(base, r.Fixed)); err != nil {
			return nil, err
		}
	}
	if err := writeReport(o.Root, r); err != nil {
		return nil, err
	}
	return r, nil
}

// gather makes the graph package arch looks at, and counts what it lacks.
func (r *Report) gather(ctx context.Context, o Options) (arch.Graph, error) {
	var g arch.Graph
	links, err := o.Graph.ImportLinks(ctx)
	if err != nil {
		return g, err
	}
	units := map[string]string{}
	for _, l := range links {
		c := r.Coverage[l.Language]
		switch l.State {
		case ckg.ImportExternal:
			c.External++
		case ckg.ImportUnresolved:
			c.Unresolved++
		default:
			c.Linked++
			from := l.File
			if l.Language == "go" {
				from = path.Dir(l.File)
			}
			units[from], units[l.Target] = l.Language, l.Language
			g.Deps = append(g.Deps, arch.Dep{
				From: from, To: l.Target, At: arch.Place{File: l.File, Line: l.Line},
				TypeOnly: l.TypeOnly, Lazy: l.Lazy, Test: isTestFile(l.File),
			})
		}
		r.Coverage[l.Language] = c
	}
	for id, lang := range units {
		g.Units = append(g.Units, arch.Unit{ID: id, Language: lang, Door: isDoor(id)})
	}
	sort.Slice(g.Units, func(a, b int) bool { return g.Units[a].ID < g.Units[b].ID })

	funcs, err := o.Graph.Functions(ctx, arch.MinComplexity)
	if err != nil {
		return g, err
	}
	generated := map[string]bool{}
	for _, f := range funcs {
		if _, asked := generated[f.File]; !asked {
			generated[f.File] = isGenerated(o.Root, f.File)
		}
		g.Funcs = append(g.Funcs, arch.Func{
			Name: f.Name, At: arch.Place{File: f.File, Line: f.Line}, Lines: f.Lines, Complexity: f.Complexity,
			Test: isTestFile(f.File), Generated: generated[f.File],
		})
	}

	languages, err := o.Graph.Languages(ctx)
	if err != nil {
		return g, err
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
	return g, nil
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
			c.Why = r.blind()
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

// isTestFile reports a file that is there for the tests alone.
func isTestFile(file string) bool {
	base := strings.ToLower(path.Base(file))
	stem := strings.TrimSuffix(base, path.Ext(base))
	if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") ||
		strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(stem, "_test") || base == "conftest.py") {
		return true
	}
	for _, dir := range strings.Split(strings.ToLower(path.Dir(file)), "/") {
		switch dir {
		case "test", "tests", "__tests__", "__mocks__", "testdata", "e2e":
			return true
		}
	}
	return false
}

// isGenerated reports a file no one writes by hand: by its name, or by what
// its first lines say.
func isGenerated(root, file string) bool {
	base := strings.ToLower(path.Base(file))
	for _, mark := range []string{".min.", ".bundle.", ".generated.", ".gen.", ".pb."} {
		if strings.Contains(base, mark) {
			return true
		}
	}
	real, _, err := fsutil.ResolveInWorkspace(root, filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return false
	}
	f, err := os.Open(real)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 2048)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	return bytes.Contains(head, []byte("DO NOT EDIT")) || bytes.Contains(head, []byte("@generated"))
}
