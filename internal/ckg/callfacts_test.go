package ckg

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// linkLine is a call as "from (file) relation to (file)" and what is known of it.
func linkLine(c CallLink) string {
	s := fmt.Sprintf("%s (%s) %s %s", c.From, c.FromFile, c.Relation, c.To)
	if c.ToFile != "" {
		s += " (" + c.ToFile + ")"
	}
	for _, f := range []struct {
		is   bool
		name string
	}{{c.External, "external"}, {c.Linked, "linked"}, {c.ByName, "by name"}} {
		if f.is {
			s += ", " + f.name
		}
	}
	return s
}

func callLinks(t *testing.T, ctx context.Context, orch *Orchestrator) []string {
	t.Helper()
	links, err := orch.CallLinks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, c := range links {
		out = append(out, linkLine(c))
	}
	return out
}

var callFactsTree = map[string]string{
	"go.mod":   "module ex.com/m\n",
	"a/a.go":   "package a\n\nimport (\n\t\"os\"\n\n\t\"ex.com/m/k\"\n)\n\nfunc Run(t k.T) {\n\thelp()\n\tk.New()\n\tos.Remove(\"x\")\n\tt.Save()\n\tt.Only()\n}\n\nfunc help() {}\n\ntype mine struct{}\n\nfunc (mine) Only() {}\n",
	"k/k.go":   "package k\n\ntype T struct{}\n\nfunc New() T { return T{} }\n\nfunc (T) Save() {}\n\nfunc (T) Only() {}\n",
	"web/a.ts": "import { far } from './b'\nexport class Box { open() {} }\nexport function run(x) {\n  near()\n  far()\n  new Box()\n  x.save()\n}\nfunction near() {}\n",
	"web/b.ts": "export function far() {}\n",
}

// Save is a method of another package, called on a variable: nothing ties the
// name to it. Only is one there and another here, and the name is tied to the
// one here, which is wrong: so it is said to be by name.
func TestCallLinks_GoAndTypeScript(t *testing.T) {
	_, _, orch := indexTree(t, callFactsTree)
	want := []string{
		"ex.com/m/a.Run (a/a.go) calls Save",
		"ex.com/m/a.Run (a/a.go) calls ex.com/m/a.help (a/a.go), linked",
		"ex.com/m/a.Run (a/a.go) calls ex.com/m/a.mine.Only (a/a.go), linked, by name",
		"ex.com/m/a.Run (a/a.go) calls ex.com/m/k.New (k/k.go), linked",
		"ex.com/m/a.Run (a/a.go) calls os.Remove, external",
		"ex.com/m/k.New (k/k.go) instantiates ex.com/m/k.T (k/k.go), linked",
		"web/a.ts::run (web/a.ts) calls save",
		"web/a.ts::run (web/a.ts) calls web/a.ts::near (web/a.ts), linked, by name",
		"web/a.ts::run (web/a.ts) calls web/b.ts::far (web/b.ts), linked, by name",
	}
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// What is called on a field, a result, an index or a variable may be a method
// of any type: it is never to the function of its name beside it, to the
// package's own method only by name, and what is not found has no package.
func TestCallLinks_AGoCallOnSomethingIsNotSure(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":     "module ex.com/m\n",
		"a/close.go": "package a\n\nimport \"io\"\n\ntype C struct{ in io.Closer }\n\nfunc (c *C) clear() { c.in.Close() }\n\nfunc (c *C) Close() {}\n\nfunc viaVar(x io.Closer) { x.Close() }\n\nfunc plain(Close func()) { Close() }\n",
		"b/b.go": `package b

import (
	"net/http"

	"ex.com/m/k"
	"github.com/x/y"
)

type T struct{}

func (T) Save()  {}
func (T) flush() {}
func (T) errs()  {}

type box struct {
	T
	t T
}

func Load() {}

func field(b box)            { b.t.Load(); b.t.Save(); b.T.Save() }
func result()                { k.New().Load(); mk().Save(); http.DefaultClient.Do(nil) }
func index(l []T)            { l[0].Load(); l[0].Save() }
func paren(p *T)             { (*p).Load(); (*p).Save() }
func embedded(b box)         { b.Save(); b.Load() }
func variable(l any)         { l.Load(); l.Gone() }
func own()                   { Load() }
func both(b box)             { Load(); b.t.Load() }
func expression(t T)         { T.Save(t) }
func small(b box)            { b.t.flush(); b.t.close() }
func hidden(errs k.L, f func()) { errs.Add(); f() }
func outside()               { y.Far(); http.Get("") }
`,
		"b/c.go": "package b\n\nfunc (box) close() {}\n\nfunc mk() T { return T{} }\n",
		"k/k.go": "package k\n\ntype L struct{}\n\nfunc New() L { return L{} }\n",
	})
	var got []string
	for _, l := range callLinks(t, context.Background(), orch) {
		if strings.Contains(l, " calls ") {
			got = append(got, strings.NewReplacer("ex.com/m/", "", " (a/close.go)", "", " (b/b.go)", "").Replace(l))
		}
	}
	want := []string{
		"a.C.clear calls a.C.Close, linked, by name",
		"a.viaVar calls a.C.Close, linked, by name",
		"a.plain calls Close",
		"b.field calls Load",
		"b.field calls b.T.Save, linked, by name",
		"b.result calls Do",
		"b.result calls Load",
		"b.result calls b.T.Save, linked, by name",
		"b.result calls b.mk (b/c.go), linked",
		"b.result calls k.New (k/k.go), linked",
		"b.index calls Load",
		"b.index calls b.T.Save, linked, by name",
		"b.paren calls Load",
		"b.paren calls b.T.Save, linked, by name",
		"b.embedded calls Load",
		"b.embedded calls b.T.Save, linked, by name",
		"b.variable calls Gone",
		"b.variable calls Load",
		"b.own calls b.Load, linked",
		"b.both calls Load",
		"b.both calls b.Load, linked",
		"b.expression calls b.T.Save, linked, by name",
		"b.small calls b.T.flush, linked, by name",
		"b.small calls b.box.close (b/c.go), linked, by name",
		"b.hidden calls Add",
		"b.hidden calls f",
		"b.outside calls github.com/x/y.Far",
		"b.outside calls net/http.Get, external",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A call with its type arguments written out is the call without them. An
// element of a field that is called has no name of its own.
func TestCallLinks_GoTypeArguments(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a/a.go": "package a\n\nimport (\n\t\"slices\"\n\n\t\"ex.com/m/k\"\n)\n\ntype box struct{ h []func(int) }\n\nfunc One(s box, i int) {\n\tG[int](1)\n\tG2[int, string](1, \"\")\n\tG0[[]int]()\n\tk.H[int](1)\n\tk.H2[int, k.T](1, 2)\n\tslices.Max[[]int](nil)\n\ts.h[i](1)\n}\n\nfunc G[A any](A) {}\n",
		"a/b.go": "package a\n\nfunc G2[A, B any](A, B) {}\n\nfunc G0[A any]() {}\n",
		"k/k.go": "package k\n\ntype T int\n\nfunc H[A any](A) {}\n\nfunc H2[A, B any](A, A) {}\n",
	})
	want := []string{
		"ex.com/m/a.One (a/a.go) calls ex.com/m/a.G (a/a.go), linked",
		"ex.com/m/a.One (a/a.go) calls ex.com/m/a.G0 (a/b.go), linked",
		"ex.com/m/a.One (a/a.go) calls ex.com/m/a.G2 (a/b.go), linked",
		"ex.com/m/a.One (a/a.go) calls ex.com/m/k.H (k/k.go), linked",
		"ex.com/m/a.One (a/a.go) calls ex.com/m/k.H2 (k/k.go), linked",
		"ex.com/m/a.One (a/a.go) calls slices.Max, external",
	}
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Without a module the files at the root have no package name, and a plain
// call there is a bare name too: it still finds its function.
func TestCallLinks_GoWithoutAModule(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"a.go": "package main\n\nfunc main() { help() }\n",
		"b.go": "package main\n\nfunc help() {}\n",
	})
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, []string{"main (a.go) calls help (b.go), linked, by name"}) {
		t.Errorf("%q", got)
	}
}

func TestSymbolSpans_OfTheProject(t *testing.T) {
	_, _, orch := indexTree(t, callFactsTree)
	spans, err := orch.SymbolSpans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, s := range spans {
		got = append(got, fmt.Sprintf("%s:%d-%d %s %s %s = %s", s.File, s.Line, s.EndLine, s.Language, s.Kind, s.Name, s.FQN))
	}
	want := []string{
		"a/a.go:9-15 go func Run = ex.com/m/a.Run",
		"a/a.go:17-17 go func help = ex.com/m/a.help",
		"a/a.go:19-19 go struct mine = ex.com/m/a.mine",
		"a/a.go:21-21 go method mine.Only = ex.com/m/a.mine.Only",
		"k/k.go:3-3 go struct T = ex.com/m/k.T",
		"k/k.go:5-5 go func New = ex.com/m/k.New",
		"k/k.go:7-7 go method T.Save = ex.com/m/k.T.Save",
		"k/k.go:9-9 go method T.Only = ex.com/m/k.T.Only",
		"web/a.ts:2-2 typescript struct Box = web/a.ts::Box",
		"web/a.ts:2-2 typescript method Box.open = web/a.ts::Box.open",
		"web/a.ts:3-8 typescript func run = web/a.ts::run",
		"web/a.ts:9-9 typescript func near = web/a.ts::near",
		"web/b.ts:1-1 typescript func far = web/b.ts::far",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSymbolSpans_ReadUnderAnOverlay(t *testing.T) {
	_, _, orch := indexTree(t, callFactsTree)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	staged := strings.Replace(callFactsTree["a/a.go"], "\thelp()\n", "\tstagedOne()\n", 1) + "\nfunc stagedOne() {}\n"
	octx, release, err := orch.OverlayContext(ctx, []StagedFile{{Path: "a/a.go", Content: []byte(staged)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	spans, err := orch.SymbolSpans(octx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(spans, func(s SymbolSpan) bool { return s.FQN == "ex.com/m/a.stagedOne" && s.File == "a/a.go" }) {
		t.Errorf("the staged function is not in %+v", spans)
	}
	const call = "ex.com/m/a.Run (a/a.go) calls ex.com/m/a.stagedOne (a/a.go), linked"
	if got := callLinks(t, octx, orch); !slices.Contains(got, call) || slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "a.help") }) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
}

func TestCallLinks_ClosedStore(t *testing.T) {
	_, store, orch := indexTree(t, map[string]string{"a.py": "def f(): pass\n"})
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := orch.CallLinks(context.Background()); !errors.Is(err, errStoreClosed) {
		t.Errorf("calls: %v", err)
	}
	if _, err := orch.SymbolSpans(context.Background()); !errors.Is(err, errStoreClosed) {
		t.Errorf("symbols: %v", err)
	}
}

// The order is the project's, and not that in which its files got to the graph.
func TestCallLinks_StableOrder(t *testing.T) {
	root, _, orch := indexTree(t, callFactsTree)
	before := callLinks(t, context.Background(), orch)
	spans, err := orch.SymbolSpans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// A file read again gets new rows at the end of the tables.
	writeTree(t, root, map[string]string{"a/a.go": callFactsTree["a/a.go"] + "\n// again\n"})
	update(t, orch)
	if after := callLinks(t, context.Background(), orch); !slices.Equal(after, before) || len(after) == 0 {
		t.Errorf("before\n%s\nafter\n%s", strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
	again, err := orch.SymbolSpans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again, spans) || len(spans) == 0 {
		t.Errorf("before %+v\nafter %+v", spans, again)
	}
}
