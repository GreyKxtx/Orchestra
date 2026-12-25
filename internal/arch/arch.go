// Package arch judges a project's structure from its graph of dependencies:
// circles, modules everything goes through, functions too heavy to change,
// dependencies against the accepted order of layers. It only computes: the
// graph is handed to it whole, so it knows neither the store nor the model,
// and the same graph always gives the same findings in the same order.
package arch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Place is a line of a file.
type Place struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// Unit is what depends on what: a package in Go, a file elsewhere.
type Unit struct {
	ID       string
	Language string
	// Door is a file that only hands out what its folder has (index.ts,
	// __init__.py): everything goes through it by design.
	Door bool
}

// Dep is one import: From needs To.
type Dep struct {
	From     string `json:"from"`
	To       string `json:"to"`
	At       Place  `json:"at"`
	TypeOnly bool   `json:"type_only,omitempty"` // gone once the types are checked
	Lazy     bool   `json:"lazy,omitempty"`      // loaded when it is needed, not at start
	Test     bool   `json:"test,omitempty"`
}

// binds reports whether the import ties the two together when the program
// starts. The others make no circle that could hurt.
func (d Dep) binds() bool { return !d.TypeOnly && !d.Lazy && !d.Test && d.From != d.To }

// Func is a function with its size.
type Func struct {
	Name       string
	At         Place
	Lines      int
	Complexity int
	Test       bool
	Generated  bool
}

// Graph is everything the analysis looks at.
type Graph struct {
	Units []Unit
	Deps  []Dep
	Funcs []Func
}

// Rules are what the project's owner decided.
type Rules struct {
	// Layers are path prefixes from the top down: a layer may use those below
	// it, never those above.
	Layers []string
	// Deny are the links between folders that must not be.
	Deny []Boundary
}

// Kinds of findings.
const (
	KindCycle = "cycle"
	KindHub   = "hub"
	KindHeavy = "heavy_func"
	KindLayer = "layer_break"
	// KindBoundary is a link a person has forbidden.
	KindBoundary = "boundary"
)

// subOfKind is where the findings of this package stand in the catalogue of
// checks. The reports and baselines of before it name the kind alone.
var subOfKind = map[string]string{
	KindCycle:    "arch.cycles",
	KindLayer:    "arch.layers",
	KindBoundary: "arch.bounds",
	KindHub:      "arch.hubs",
	KindHeavy:    "clean.heavy",
}

// SubOfKind is the part of the catalogue a kind of this package belongs to, ""
// for any other kind.
func SubOfKind(kind string) string { return subOfKind[kind] }

// Criteria of a project's state.
const (
	CriterionArch  = "arch"
	CriterionLogic = "logic"
)

// Levels: a problem is one whoever looks, a hint may be meant.
const (
	LevelProblem = "problem"
	LevelHint    = "hint"
)

// How sure a finding is: a fact is there whoever looks, a suspicion may turn
// out to be nothing.
const (
	CertaintyFact      = "fact"
	CertaintySuspicion = "suspicion"
)

// SourceModel marks a finding a model made; one of a rule has no source.
const SourceModel = "model"

// Finding is one thing to look at.
type Finding struct {
	ID        string   `json:"id"` // stays while the thing itself stays, wherever its lines move
	Criterion string   `json:"criterion"`
	Kind      string   `json:"kind"`
	Level     string   `json:"level"`
	Status    string   `json:"status,omitempty"`
	Subject   string   `json:"subject"`
	Units     []string `json:"units,omitempty"`
	// Places name every file the finding rests on, not only the one to look
	// at: it is gone when all of them were looked at and it was not found. One
	// without a file is the whole project. A cycle and a hub rest on all the
	// code, whatever is named here.
	Places []Place `json:"places,omitempty"`
	// Circle is the shortest way round a cycle, the first unit repeated last.
	Circle []string `json:"circle,omitempty"`
	// Cut are the dependencies to break: the cheapest set found.
	Cut        []Dep `json:"cut,omitempty"`
	In         int   `json:"in,omitempty"`
	Out        int   `json:"out,omitempty"`
	Lines      int   `json:"lines,omitempty"`
	Complexity int   `json:"complexity,omitempty"`

	Sub       string `json:"sub,omitempty"` // the part of the catalogue of checks it belongs to
	Certainty string `json:"certainty,omitempty"`
	Grave     bool   `json:"grave,omitempty"`   // one of it is as bad in a large project as in a small one
	ByHand    bool   `json:"by_hand,omitempty"` // to be looked at by a person; counts for nothing
	Note      string `json:"note,omitempty"`
	Source    string `json:"source,omitempty"`
	Confirmed bool   `json:"confirmed,omitempty"` // a person says it is so: it counts as a fact
	// Boundary is the one that is crossed, its reason as Reason gives it.
	Boundary *Boundary `json:"boundary,omitempty"`
}

// Limits below which size is not worth a word. They come from a look at four
// projects and are floors, not a verdict: a unit must also stand out in its
// own project.
const (
	hubIn, hubOut                   = 10, 15
	heavyLines, heavyComplexity     = 150, 20
	heavyComplexityWhateverTheLines = 60
)

// MinComplexity is the least complexity a function of a finding has: simpler
// ones need not be handed over.
const MinComplexity = heavyComplexity

// Analyze returns the findings, the kinds in a fixed order and the worst of a
// kind first.
func Analyze(g Graph, r Rules) []Finding {
	var out []Finding
	out = append(out, cycles(g)...)
	out = append(out, layerBreaks(g, r.Layers)...)
	out = append(out, boundaryBreaks(g, r.Deny)...)
	out = append(out, hubs(g)...)
	out = append(out, heavyFuncs(g.Funcs)...)
	return out
}

// FindingID names a finding by what it is about. What a person accepted is
// kept under it: another way to make it would bring all of that back.
func FindingID(kind string, about ...string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + strings.Join(about, "\x00")))
	return kind + ":" + hex.EncodeToString(sum[:6])
}

// hubs are the units that much depends on and that depend on much: a change
// anywhere reaches them, and a change in them reaches everything. Many ways
// out alone is the place that puts the program together, many ways in alone
// is a base package.
func hubs(g Graph) []Finding {
	in, out := map[string]map[string]bool{}, map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, k, v string) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][v] = true
	}
	for _, d := range g.Deps {
		if !d.Test && d.From != d.To {
			add(out, d.From, d.To)
			add(in, d.To, d.From)
		}
	}
	ins, outs := make([]int, 0, len(g.Units)), make([]int, 0, len(g.Units))
	for _, u := range g.Units {
		ins, outs = append(ins, len(in[u.ID])), append(outs, len(out[u.ID]))
	}
	minIn, minOut := max(hubIn, percentile(ins, 95)), max(hubOut, percentile(outs, 95))
	var found []Finding
	for _, u := range g.Units {
		i, o := len(in[u.ID]), len(out[u.ID])
		if u.Door || i < minIn || o < minOut {
			continue
		}
		found = append(found, Finding{
			ID: FindingID(KindHub, u.ID), Criterion: CriterionArch, Kind: KindHub, Level: LevelHint,
			Subject: u.ID, Units: []string{u.ID}, In: i, Out: o,
		})
	}
	sort.Slice(found, func(a, b int) bool {
		x, y := found[a], found[b]
		if x.In*x.Out != y.In*y.Out {
			return x.In*x.Out > y.In*y.Out
		}
		return x.Subject < y.Subject
	})
	return found
}

// percentile is the value p percent of values are not above.
func percentile(values []int, p int) int {
	if len(values) == 0 {
		return 0
	}
	s := append([]int(nil), values...)
	sort.Ints(s)
	return s[(len(s)-1)*p/100]
}

// heavyFuncs are the functions too long and too branched to hold in mind. A
// long table is not one: it has no branches.
func heavyFuncs(funcs []Func) []Finding {
	var found []Finding
	seen := map[string]int{}
	for _, f := range funcs {
		if f.Test || f.Generated {
			continue
		}
		if (f.Lines < heavyLines || f.Complexity < heavyComplexity) && f.Complexity < heavyComplexityWhateverTheLines {
			continue
		}
		about := []string{f.At.File, f.Name}
		key := strings.Join(about, "\x00")
		if seen[key]++; seen[key] > 1 { // a second one of the name in the file
			about = append(about, fmt.Sprint(seen[key]))
		}
		found = append(found, Finding{
			ID: FindingID(KindHeavy, about...), Criterion: CriterionLogic, Kind: KindHeavy, Level: LevelHint,
			Subject: f.Name, Places: []Place{f.At}, Lines: f.Lines, Complexity: f.Complexity,
		})
	}
	sort.SliceStable(found, func(a, b int) bool {
		x, y := found[a], found[b]
		if x.Complexity != y.Complexity {
			return x.Complexity > y.Complexity
		}
		return x.Lines > y.Lines
	})
	return found
}

// layerBreaks are the dependencies that go up the accepted order.
func layerBreaks(g Graph, layers []string) []Finding {
	return pairBreaks(g, KindLayer, func(a, b string) bool {
		from, to := layerOf(a, layers), layerOf(b, layers)
		return from >= 0 && to >= 0 && from > to
	})
}

// pairBreaks makes a finding of every pair of units whose link is against a
// rule. The imports of tests are against none.
func pairBreaks(g Graph, kind string, against func(from, to string) bool) []Finding {
	pairs := map[[2]string][]Dep{}
	for _, d := range g.Deps {
		if d.Test || d.From == d.To {
			continue
		}
		k := [2]string{d.From, d.To}
		if _, known := pairs[k]; known || against(d.From, d.To) {
			pairs[k] = append(pairs[k], d)
		}
	}
	var found []Finding
	for k, deps := range pairs {
		sortDeps(deps)
		f := Finding{
			ID: FindingID(kind, k[0], k[1]), Criterion: CriterionArch, Kind: kind, Level: LevelProblem,
			Subject: k[0] + " → " + k[1], Units: k[:], Cut: deps,
		}
		for _, d := range deps {
			f.Places = append(f.Places, d.At)
		}
		found = append(found, f)
	}
	sort.Slice(found, func(a, b int) bool { return found[a].Subject < found[b].Subject })
	return found
}

// layerOf is the place of a unit in the order, by the longest prefix, or -1.
func layerOf(id string, layers []string) int {
	best, length := -1, -1
	for i, l := range layers {
		l = strings.TrimSuffix(l, "/")
		if (id == l || strings.HasPrefix(id, l+"/")) && len(l) > length {
			best, length = i, len(l)
		}
	}
	return best
}

func sortDeps(deps []Dep) {
	sort.Slice(deps, func(a, b int) bool {
		x, y := deps[a], deps[b]
		if x.From != y.From {
			return x.From < y.From
		}
		if x.To != y.To {
			return x.To < y.To
		}
		if x.At.File != y.At.File {
			return x.At.File < y.At.File
		}
		return x.At.Line < y.At.Line
	})
}
