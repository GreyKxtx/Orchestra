package ckg

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A name can be declared in several files of a Go package, of which a build
// takes one: open_windows.go and open_linux.go, or files with build tags.
func TestGraph_ANameDeclaredPerBuildIsInEachFile(t *testing.T) {
	files := map[string]string{
		"go.mod":         "module ex.com/m\n",
		"os/a_linux.go":  "package os\n\nfunc Open() { onLinux() }\n\nfunc onLinux() {}\n",
		"os/b_tagged.go": "//go:build windows\n\npackage os\n\nfunc Open() { onWindows() }\n\nfunc onWindows() {}\n",
		"use/u.go":       "package use\n\nimport \"ex.com/m/os\"\n\nfunc U() { os.Open() }\n",
	}
	const linux, tagged = "os/a_linux.go", "os/b_tagged.go"
	for _, c := range []struct {
		name, edit, content string // an edit without content deletes the file
		want                []string
	}{
		{"as it is", "", "", []string{linux, tagged}},
		{"the first goes on without it", linux, "package os\n", []string{tagged}},
		{"the last goes on without it", tagged, "//go:build windows\n\npackage os\n", []string{linux}},
		{"the first is deleted", linux, "", []string{tagged}},
		{"the last is deleted", tagged, "", []string{linux}},
		{"one is edited", linux, files[linux] + "\nfunc more() {}\n", []string{linux, tagged}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _, orch := indexTree(t, files)
			switch {
			case c.edit == "":
			case c.content == "":
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(c.edit))); err != nil {
					t.Fatal(err)
				}
			default:
				writeTree(t, root, map[string]string{c.edit: c.content})
			}
			update(t, orch)

			spans, err := orch.SymbolSpans(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var in []string
			for _, s := range spans {
				if s.FQN == "ex.com/m/os.Open" {
					in = append(in, s.File)
				}
			}
			if !slices.Equal(in, c.want) {
				t.Errorf("Open is in %q, want %q", in, c.want)
			}
			// Each one's own calls, and who calls the name, whichever is built.
			links := callLinks(t, context.Background(), orch)
			for _, file := range c.want {
				own := map[string]string{linux: "onLinux", tagged: "onWindows"}[file]
				if call := "ex.com/m/os.Open (" + file + ") calls ex.com/m/os." + own + " (" + file + "), linked"; !slices.Contains(links, call) {
					t.Errorf("no %q in %q", call, links)
				}
			}
			if !slices.ContainsFunc(links, func(l string) bool {
				return l == "ex.com/m/use.U (use/u.go) calls ex.com/m/os.Open ("+c.want[0]+"), linked"
			}) {
				t.Errorf("U's call is not linked to the one of %s: %q", c.want[0], links)
			}
		})
	}
}

// perBuild has names declared once per build: a function that calls one of its
// own and one of another package, a type with a method, and who uses them.
var perBuild = map[string]string{
	"go.mod":       "module ex.com/m\n",
	"os/a_unix.go": "package os\n\nimport \"ex.com/m/dep\"\n\ntype File struct{}\n\nfunc Open() { unix(); dep.Shared() }\n\nfunc unix() {}\n\nfunc (File) Close() { dep.Shared() }\n",
	"os/b_win.go":  "package os\n\nimport \"ex.com/m/dep\"\n\ntype File struct{}\n\nfunc Open() {\n\twin()\n\tdep.Shared()\n\tdep.Win()\n}\n\nfunc win() {}\n\nfunc (File) Close() {}\n",
	"os/any.go":    "package os\n\nfunc Any(f File) { Open(); f.Close() }\n",
	"dep/d.go":     "package dep\n\nfunc Shared() {}\n\nfunc Win() {}\n",
	"use/u.go":     "package use\n\nimport \"ex.com/m/os\"\n\nfunc U() { os.Open() }\n",
}

const openFQN = "ex.com/m/os.Open"

// However the files came to the graph, it is the one they make, and so it is
// under an overlay: a call points at the first of the bodies, by path.
func TestGraph_NamesPerBuildAreTheSameByAnyWay(t *testing.T) {
	for name, edits := range map[string]map[string]string{
		"the first is edited":           {"os/a_unix.go": perBuild["os/a_unix.go"] + "\nfunc more() {}\n"},
		"the last is edited":            {"os/b_win.go": perBuild["os/b_win.go"] + "\nfunc more() {}\n"},
		"the first is gone":             {"os/a_unix.go": ""},
		"the last is gone":              {"os/b_win.go": ""},
		"both are gone":                 {"os/a_unix.go": "", "os/b_win.go": ""},
		"the first loses the names":     {"os/a_unix.go": "package os\n\nfunc unix() {}\n"},
		"the last loses the names":      {"os/b_win.go": "package os\n\nfunc win() {}\n"},
		"a third comes before them":     {"os/a.go": "package os\n\nfunc Open() {}\n\nfunc (File) Close() {}\n"},
		"a third comes after them":      {"os/z.go": "package os\n\nfunc Open() {}\n"},
		"a name gets a second file":     {"dep/a.go": "package dep\n\nfunc Win() {}\n"},
		"a file with one of its twice":  {"os/z.go": "package os\n\nfunc init() {}\n\nfunc init() { Open() }\n"},
		"a caller comes":                {"use/v.go": "package use\n\nimport \"ex.com/m/os\"\n\nfunc V(f os.File) { os.Open() }\n"},
		"the first is renamed to last":  {"os/a_unix.go": "", "os/z_unix.go": perBuild["os/a_unix.go"]},
		"another type has the method":   {"os/c.go": "package os\n\ntype Pipe struct{}\n\nfunc (Pipe) Close() {}\n"},
		"the names move to a file more": {"os/a_unix.go": "package os\n", "os/c_unix.go": perBuild["os/a_unix.go"]},
	} {
		t.Run(name, func(t *testing.T) {
			overlayIsFresh(t, perBuild, edits)

			root, store, orch := indexTree(t, perBuild)
			after := map[string]string{}
			for p, text := range perBuild {
				after[p] = text
			}
			for p, text := range edits {
				if after[p] = text; text != "" {
					writeTree(t, root, map[string]string{p: text})
					continue
				}
				delete(after, p)
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(p))); err != nil {
					t.Fatal(err)
				}
			}
			update(t, orch)
			_, fresh, _ := indexTree(t, after)
			if got, want := dumpGraph(t, store), dumpGraph(t, fresh); got != want {
				t.Errorf("refreshed but not fresh:\n%s\nfresh but not refreshed:\n%s", linesOnlyIn(got, want), linesOnlyIn(want, got))
			}
		})
	}
}

func TestTraverse_ANamePerBuildIsOneNodeInAllItsFiles(t *testing.T) {
	_, store, _ := indexTree(t, perBuild)
	ctx := context.Background()
	both := func(what string, n *Node) {
		t.Helper()
		if n == nil || n.RelPath != "os/a_unix.go" || len(n.Others) != 1 || n.Others[0].RelPath != "os/b_win.go" || n.Others[0].LineStart != 7 {
			t.Errorf("%s: %+v", what, n)
		}
	}
	for name, traverse := range map[string]func(context.Context, string, TraversalDirection, TraversalOptions) (*Subgraph, error){"breadth": store.TraverseBFS, "depth": store.TraverseDFS} {
		sg, err := traverse(ctx, openFQN, DirectionBoth, TraversalOptions{MaxDepth: 1})
		if err != nil {
			t.Fatal(err)
		}
		both(name+", the root", sg.Root)
		for _, want := range []string{"ex.com/m/os.unix", "ex.com/m/os.win", "ex.com/m/dep.Shared", "ex.com/m/dep.Win", "ex.com/m/os.Any", "ex.com/m/use.U"} {
			if sg.Nodes[want] == nil {
				t.Errorf("%s: %s is not there", name, want)
			}
		}
		if len(sg.Nodes) != 7 || len(sg.Edges) != 6 {
			t.Errorf("%s: %d nodes, %d edges", name, len(sg.Nodes), len(sg.Edges))
		}
		if sg, err = traverse(ctx, "ex.com/m/use.U", DirectionDownstream, TraversalOptions{MaxDepth: 1}); err != nil {
			t.Fatal(err)
		}
		both(name+", called", sg.Nodes[openFQN])
		// Reached by the one body that calls it, it is still in both files.
		if sg, err = traverse(ctx, "ex.com/m/dep.Win", DirectionUpstream, TraversalOptions{MaxDepth: 1}); err != nil {
			t.Fatal(err)
		}
		if n := sg.Nodes[openFQN]; n == nil || n.RelPath != "os/b_win.go" || len(n.Others) != 1 || n.Others[0].RelPath != "os/a_unix.go" {
			t.Errorf("%s, a caller: %+v", name, n)
		}
	}
	path, err := store.FindPath(ctx, "ex.com/m/use.U", "ex.com/m/os.win", 5)
	if err != nil || path == nil || len(path.Nodes) != 3 {
		t.Fatalf("path %+v, %v", path, err)
	}
	both("on the path", path.Nodes[1])
	p := NewProvider(store, t.TempDir())
	if callers, err := p.Callers(ctx, "ex.com/m/dep.Shared"); err != nil || len(callers) != 2 {
		t.Errorf("callers of Shared %+v, %v: want Open and Close once each", callers, err)
	}
	if callees, err := p.Callees(ctx, openFQN); err != nil || len(callees) != 4 {
		t.Errorf("callees of Open %+v, %v", callees, err)
	}
}

func TestExplore_ANamePerBuildShowsAllItsBodies(t *testing.T) {
	root, store, _ := indexTree(t, perBuild)
	p := NewProvider(store, root)
	for _, query := range []string{openFQN, "Open"} {
		got, err := p.ExploreSymbol(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		for want, times := range map[string]int{
			"in `os/a_unix.go`": 1, "in `os/b_win.go`": 1, "unix(); dep.Shared()": 1, "\twin()\n": 1, "ambiguous": 0, "<ckg_subgraph": 1, "use.U (use/u.go:5)": 1,
		} {
			if n := strings.Count(got, want); n != times {
				t.Errorf("%s: %q %d times, want %d in\n%s", query, want, n, times, got)
			}
		}
	}
	if found, err := store.FindRelevantNodes(context.Background(), "open", 2); err != nil || len(found) != 1 || found[0].FQN != openFQN || found[0].LineEnd != 7 {
		t.Errorf("found for a prompt: %+v, %v", found, err)
	}
	got, err := p.ExploreSymbol(context.Background(), "ex.com/m/use.U")
	if err != nil || !strings.Contains(got, "os.Open (os/a_unix.go:7, os/b_win.go:7)") {
		t.Errorf("%v\n%s", err, got)
	}
	pkg, err := p.explorePackage(context.Background(), "os")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- `Open` (a_unix.go:7, b_win.go:7)", "- `File` (struct, a_unix.go:5-5, b_win.go:5-5) — 1 methods: Close"} {
		if strings.Count(pkg, want) != 1 {
			t.Errorf("no %q once in\n%s", want, pkg)
		}
	}
	// A name two packages have, one of them per build: two symbols.
	writeTree(t, root, map[string]string{"use/o.go": "package use\n\nfunc Open() {}\n"})
	update(t, NewOrchestrator(store, root))
	if got, err = p.ExploreSymbol(context.Background(), "Open"); err != nil || !strings.Contains(got, "is ambiguous: 2 symbols match") || strings.Count(got, "- `") != 3 {
		t.Errorf("%v\n%s", err, got)
	}
}

func TestMap_ANamePerBuildIsOneSymbolOfBothFiles(t *testing.T) {
	_, store, orch := indexTree(t, perBuild)
	ctx := context.Background()
	g, err := BuildGraphData(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for _, n := range g.Nodes {
		ids[n.ID]++
		switch n.ID {
		case openFQN:
			if n.Meta["file"] != "os/a_unix.go" || n.Meta["calls_out"] != 4 || n.Meta["calls_in"] != 2 {
				t.Errorf("Open: %+v", n.Meta)
			}
		case "os/a_unix.go", "os/b_win.go":
			if n.Meta["symbols"] != 5 && n.Meta["symbols"] != 4 { // the package is of one of them
				t.Errorf("%s: %+v", n.ID, n.Meta)
			}
		}
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("%d nodes with the id %s", n, id)
		}
	}
	links := map[GraphLink]int{}
	for _, l := range g.Links {
		links[l]++
	}
	for l, n := range links {
		if n != 1 {
			t.Errorf("%d links %+v", n, l)
		}
	}
	for _, file := range []string{"os/a_unix.go", "os/b_win.go"} {
		if links[GraphLink{Source: openFQN, Target: file, Relation: "in_file"}] != 1 {
			t.Errorf("Open is not in %s", file)
		}
	}

	if g, err = BuildFileGraphData(ctx, store); err != nil {
		t.Fatal(err)
	}
	weights := map[string]int{}
	for _, l := range g.Links {
		weights[l.Source+" "+l.Relation+" "+l.Target] = l.Weight
	}
	for want, weight := range map[string]int{
		"use/u.go calls os/a_unix.go": 1, "use/u.go calls os/b_win.go": 1, // whichever is built
		"os/a_unix.go calls dep/d.go": 2, "os/b_win.go calls dep/d.go": 2, // each its own
	} {
		if weights[want] < weight || weights[want] > weight+1 { // and the package's import, for one of them
			t.Errorf("%s: %d, want %d in %v", want, weights[want], weight, weights)
		}
	}

	st, err := store.IndexStats(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	// Open, Close, unix, win, Any, Shared, Win, U; File; os, dep, use.
	if st.Funcs != 8 || st.Types != 1 || st.Packages != 3 || st.Nodes != 12 {
		t.Errorf("%+v", st)
	}
	hits, err := orch.SearchSymbols(ctx, "open", 10)
	if err != nil || len(hits) != 2 || hits[0].Path == hits[1].Path {
		t.Errorf("a search gives a place in each file: %+v, %v", hits, err)
	}
}

func TestOutlineAndFacts_ANamePerBuildIsInEachFileWithItsOwn(t *testing.T) {
	_, store, orch := indexTree(t, perBuild)
	ctx := context.Background()
	for file, calls := range map[string]int{"os/a_unix.go": 2, "os/b_win.go": 3} {
		o, err := BuildFileOutline(ctx, store, file)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(o.Symbols, func(s OutlineSymbol) bool { return s.FQN == openFQN })
		if i < 0 || o.Symbols[i].CallsOut != calls || o.Symbols[i].CallsIn != 2 {
			t.Errorf("%s: %+v", file, o.Symbols)
		}
	}
	functions, err := orch.Functions(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int{}
	for _, f := range functions {
		if f.Name == "Open" {
			sizes[f.File] = f.Lines
		}
	}
	if len(sizes) != 2 || sizes["os/a_unix.go"] != 1 || sizes["os/b_win.go"] != 5 {
		t.Errorf("sizes of Open: %v", sizes)
	}
	links := callLinks(t, ctx, orch)
	for _, want := range []string{
		openFQN + " (os/a_unix.go) calls ex.com/m/os.unix (os/a_unix.go), linked",
		openFQN + " (os/b_win.go) calls ex.com/m/os.win (os/b_win.go), linked",
		"ex.com/m/use.U (use/u.go) calls " + openFQN + " (os/a_unix.go), linked",
		"ex.com/m/use.U (use/u.go) calls " + openFQN + " (os/b_win.go), linked",
		"ex.com/m/os.Any (os/any.go) calls ex.com/m/os.File.Close (os/a_unix.go), linked, by name",
		"ex.com/m/os.Any (os/any.go) calls ex.com/m/os.File.Close (os/b_win.go), linked, by name",
	} {
		if !slices.Contains(links, want) {
			t.Errorf("no %q in\n%s", want, strings.Join(links, "\n"))
		}
	}
}

func TestImpact_ANamePerBuildIsReachedInEachFile(t *testing.T) {
	root, _, orch := indexTree(t, perBuild)
	for _, c := range []struct {
		name, file, from, to string
		want                 []string
	}{
		{"one body changes", "os/b_win.go", "win()\n", "win(); win()\n", []string{"1 calls os/any.go: Any", "1 calls use/u.go: U"}},
		{"one body goes", "os/a_unix.go", "func Open() { unix(); dep.Shared() }\n", "", []string{"1 calls os/any.go: Any", "1 calls use/u.go: U"}},
		{"what both call", "dep/d.go", "Shared() {}", "Shared() { println() }", []string{
			"1 calls os/a_unix.go: Open File.Close", "1 calls os/b_win.go: Open", "2 calls os/any.go: Any", "2 calls use/u.go: U"}},
		{"what one calls", "dep/d.go", "Win() {}", "Win() { println() }", []string{"1 calls os/b_win.go: Open", "2 calls os/any.go: Any", "2 calls use/u.go: U"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(perBuild[c.file], c.from, c.to, 1)})
			if f := said(got); !slices.Equal(f, c.want) {
				t.Errorf("files:\n got %q\nwant %q", f, c.want)
			}
		})
	}
	// One body calls near, the other far off: the second is not taken for seen.
	files := map[string]string{
		"go.mod": "module ex.com/m\n", "a.go": "package m\n\nfunc A() {}\n\nfunc B() { A() }\n",
		"x_unix.go": "package m\n\nfunc X() { A() }\n", "x_win.go": "package m\n\nfunc X() { B() }\n",
	}
	root, _, orch = indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"a.go": strings.Replace(files["a.go"], "A() {}", "A() { println() }", 1)})
	if f := said(got); !slices.Equal(f, []string{"1 calls x_unix.go: X", "2 calls x_win.go: X"}) {
		t.Errorf("files: %q", f)
	}
}

// ownBodies are names that several files declare, and callers beside one of
// them: per build in one folder, and two programs with one module name.
var ownBodies = map[string]string{
	"go.mod":         "module ex.com/m\n",
	"p/x_unix.go":    "package p\n\nfunc help() {}\n\nfunc X() { help() }\n",
	"p/y_windows.go": "package p\n\nfunc help() {}\n\nfunc Y() { help() }\n",
	"p/any.go":       "package p\n\nfunc Any() { help() }\n",
	"use/u.go":       "package use\n\nimport \"ex.com/m/p\"\n\nfunc U() { p.Y() }\n",
	"ex/one/go.mod":  "module example\n",
	"ex/one/main.go": "package main\n\nfunc main() { run() }\n",
	"ex/one/run.go":  "package main\n\nfunc run() {}\n",
	"ex/two/go.mod":  "module example\n",
	"ex/two/main.go": "package main\n\nfunc main() { run() }\n",
	"ex/two/run.go":  "package main\n\nfunc run() {}\n",
}

func TestCallLinks_ACallerWithTheNameBesideItCallsThatOne(t *testing.T) {
	_, _, orch := indexTree(t, ownBodies)
	want := []string{
		"example.main (ex/one/main.go) calls example.run (ex/one/run.go), linked",
		"example.main (ex/two/main.go) calls example.run (ex/two/run.go), linked",
		"ex.com/m/p.Any (p/any.go) calls ex.com/m/p.help (p/x_unix.go), linked",
		"ex.com/m/p.Any (p/any.go) calls ex.com/m/p.help (p/y_windows.go), linked",
		"ex.com/m/p.X (p/x_unix.go) calls ex.com/m/p.help (p/x_unix.go), linked",
		"ex.com/m/p.Y (p/y_windows.go) calls ex.com/m/p.help (p/y_windows.go), linked",
		"ex.com/m/use.U (use/u.go) calls ex.com/m/p.Y (p/y_windows.go), linked",
	}
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestImpact_ACallerWithTheNameBesideItCallsThatOne(t *testing.T) {
	root, _, orch := indexTree(t, ownBodies)
	changed := func(file, name string) string {
		return strings.Replace(ownBodies[file], "func "+name+"() {}", "func "+name+"() { println() }", 1)
	}
	for _, c := range []struct {
		name  string
		edits map[string]string
		want  []string
	}{
		{"one build's", map[string]string{"p/y_windows.go": changed("p/y_windows.go", "help")}, []string{"1 calls p/any.go: Any", "2 calls use/u.go: U"}},
		{"one build's goes", map[string]string{"p/y_windows.go": "package p\n\nfunc Y() {}\n"}, []string{"1 calls p/any.go: Any", "1 calls use/u.go: U"}},
		{"one program's", map[string]string{"ex/one/run.go": changed("ex/one/run.go", "run")}, []string{"1 calls ex/one/main.go: main"}},
		{"both programs'", map[string]string{"ex/one/run.go": changed("ex/one/run.go", "run"), "ex/two/run.go": changed("ex/two/run.go", "run")},
			[]string{"1 calls ex/one/main.go: main", "1 calls ex/two/main.go: main"}},
		{"one takes the other's text", map[string]string{
			"ex/one/run.go": changed("ex/one/run.go", "run"), "ex/two/run.go": "package main\n\nfunc run() { print() }\n"},
			[]string{"1 calls ex/one/main.go: main", "1 calls ex/two/main.go: main"}},
		{"one moves away from its caller", map[string]string{"p/y_windows.go": "package p\n\nfunc Y() { help() }\n", "p/z_windows.go": "package p\n\nfunc help() { println() }\n"},
			[]string{"1 calls p/any.go: Any", "2 calls use/u.go: U"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := said(impactOf(t, root, orch, ImpactOptions{}, c.edits)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMap_ACallerWithTheNameBesideItCallsThatOne(t *testing.T) {
	_, store, _ := indexTree(t, ownBodies)
	g, err := BuildFileGraphData(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range g.Links {
		if l.Relation == "calls" {
			got = append(got, l.Source+" "+l.Target)
		}
	}
	slices.Sort(got)
	want := []string{"ex/one/main.go ex/one/run.go", "ex/two/main.go ex/two/run.go", "p/any.go p/x_unix.go", "p/any.go p/y_windows.go", "use/u.go p/y_windows.go"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// x.A() may be to T.A, which the same function also names in full: when a
// second type gets an A, the graph is still the one a fresh index makes.
func TestGraph_ACallByNameBesideOneInFull(t *testing.T) {
	tree := map[string]string{
		"go.mod": "module ex.com/m\n",
		"t.go":   "package m\n\ntype T struct{}\n\nfunc (T) A() {}\n\nfunc U(t T, x any) { x.A(); T.A(t) }\n",
		"s.go":   "package m\n\ntype S struct{}\n",
	}
	for name, edits := range map[string]map[string]string{
		"another type gets the method": {"s.go": "package m\n\ntype S struct{}\n\nfunc (S) A() {}\n"},
		"its own file is edited":       {"t.go": tree["t.go"] + "\nfunc more() {}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			overlayIsFresh(t, tree, edits)
			root, store, orch := indexTree(t, tree)
			writeTree(t, root, edits)
			update(t, orch)
			after := maps.Clone(tree)
			maps.Copy(after, edits)
			_, fresh, _ := indexTree(t, after)
			if got, want := dumpGraph(t, store), dumpGraph(t, fresh); got != want {
				t.Errorf("refreshed but not fresh:\n%s\nfresh but not refreshed:\n%s", linesOnlyIn(got, want), linesOnlyIn(want, got))
			}
		})
	}
}
