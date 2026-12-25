package ckg

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

// What newSpans answers, by asking every span.
func aroundOf(all []span, pos uint32) int {
	best := -1
	for i, x := range all {
		if pos >= x.start && pos < x.end && (best < 0 || x.end-x.start <= all[best].end-all[best].start) {
			best = i
		}
	}
	return best
}

func holdingOf(all []span, x span) int {
	best := -1
	for i, c := range all {
		if c.start <= x.start && x.end <= c.end && (best < 0 || c.start > all[best].start) {
			best = i
		}
	}
	return best
}

func TestSpans_AnswerAsAskingEach(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	read := treeparse.Read(context.Background(), treeparse.ReadLimit)
	for range 2_000 {
		// Nested or apart, as nodes are, with shared starts, ends and places.
		var all []span
		var fill func(in span, depth int)
		fill = func(in span, depth int) {
			all = append(all, in)
			for at := in.start; at < in.end && depth < 6; {
				start := at + uint32(r.Intn(3))
				end := start + 1 + uint32(r.Intn(12))
				if end > in.end {
					break
				}
				if r.Intn(3) > 0 {
					fill(span{start, end}, depth+1)
				}
				at = end
			}
		}
		fill(span{0, 20}, 0)
		fill(span{22, 30}, 3)
		r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		asked := all
		all = append(slices.Clone(all[:len(all)*2/3]), span{}) // the package has no place
		s := newSpans(all)
		for pos := range uint32(33) {
			if got, want := s.around(pos), aroundOf(all, pos); got != want {
				t.Fatalf("around %d in %v: %d, not %d", pos, all, got, want)
			}
		}
		unique := slices.Clone(all) // of the containers no two are in one place
		slices.SortFunc(unique, func(a, b span) int { return int(a.start)*100 - int(a.end) - int(b.start)*100 + int(b.end) })
		unique = slices.Compact(unique)
		r.Shuffle(len(unique), func(i, j int) { unique[i], unique[j] = unique[j], unique[i] })
		s = newSpans(unique)
		for _, x := range asked {
			if got, want := s.holding(read, x), holdingOf(unique, x); got != want {
				t.Fatalf("holding %v in %v: %d, not %d", x, unique, got, want)
			}
		}
	}
}

// readAll does with a script what parseSource does while its tree is open.
func readAll(t *testing.T, name, src string) (*fileCtx, []Node, []Edge) {
	t.Helper()
	ext := filepath.Ext(name)
	lang := sitterLanguageFor(ext)
	ctx := context.Background()
	tree, err := treeparse.Parse(ctx, lang, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	fc := &fileCtx{ext: ext, rootDir: "/w", filePath: "/w/" + name, src: []byte(src), lang: lang, read: treeparse.Read(ctx, time.Minute)}
	root := tree.RootNode()
	importsOf(fc, root)
	parse := parseGenericFile
	if ext == ".go" {
		parse = parseGoFile
	}
	nodes, edges, _, err := parse(fc, root)
	if err != nil {
		t.Fatal(err)
	}
	gatherJSXStyles(fc, root)
	return fc, nodes, edges
}

// Twice the text is twice the work, whatever it is made of. The steps are
// counted, not timed: those of the walks, of the queries and of the lookups.
func TestParseSource_TheWorkGrowsWithTheText(t *testing.T) {
	nest := func(open, end string, n int) string { return strings.Repeat(open, n) + strings.Repeat(end, n) }
	for name, tc := range map[string]struct{ file, before, unit, after string }{
		"nested functions":        {"a.js", "", nest("function f(){if(a){", "}}", 60), ""},
		"tiny classes":            {"a.ts", "", "class A{m(){}}\n", ""},
		"classes in a class":      {"a.java", "class A { ", "class B { void m() { f(); } } ", "}"},
		"classes after nested":    {"a.java", "", nest("class A { ", "}", 40) + " class B { void m() { f(); } } ", ""},
		"a flat array":            {"a.js", "a = [", "1,", "]"},
		"calls":                   {"a.js", "", "f();", ""},
		"calls in a function":     {"a.go", "package p\nfunc f() {\n", "f(T{})\n", "}\n"},
		"requires":                {"a.js", "", "require('a');\n", ""},
		"an import of many names": {"a.py", "from a import b", ", c", "\n"},
		"imports":                 {"a.py", "", "import a\n", ""},
		"className in className":  {"a.jsx", "import './a.css'\n", "a = " + nest("<a className={", "}/>", 30) + ";\n", ""},
	} {
		steps := func(n int) float64 {
			fc, _, _ := readAll(t, tc.file, tc.before+strings.Repeat(tc.unit, n)+tc.after)
			return float64(fc.read.Steps())
		}
		n := 1 + 12_000/len(tc.unit)
		once, twice := steps(n), steps(2*n)
		if once < float64(n) || twice > 2.3*once {
			t.Errorf("%s: %v steps, and %v for twice the text", name, once, twice)
		}
	}
	// A query's own steps count where it finds nothing too.
	if fc, _, _ := readAll(t, "a.js", "a = ["+strings.Repeat("1,", 20_000)+"]"); fc.read.Steps() < 4*40_000 {
		t.Errorf("a flat array: %d steps", fc.read.Steps())
	}
	// And nested deeper it does not grow at all.
	steps := func(depth int) float64 {
		fc, _, _ := readAll(t, "a.js", strings.Repeat(nest("function f(){", "}", depth), 800/depth))
		return float64(fc.read.Steps())
	}
	if flat, deep := steps(1), steps(800); deep > 1.5*flat {
		t.Errorf("800 functions: %v steps apart, %v in each other", flat, deep)
	}
}

func TestComplexity_IsThatOfAllInADefinition(t *testing.T) {
	_, nodes, _ := readAll(t, "a.js", `function a() { if (x) { function b() { for (;;) {} while (y) {} } } }
class C { m() { if (x) {} else if (y) {} } n() {} }
const d = () => x ? 1 : 2;
`)
	got := map[string]int{}
	for _, n := range nodes {
		got[n.ShortName] = n.Complexity
	}
	for name, want := range map[string]int{"a": 3, "b": 2, "C": 0, "C.m": 2, "C.n": 0, "d": 1} {
		if got[name] != want {
			t.Errorf("%s: %d, not %d", name, got[name], want)
		}
	}
}

// endingCtx is over after it was asked so many times.
type endingCtx struct {
	context.Context
	left, asked int
}

func (c *endingCtx) Err() error {
	c.asked++
	if c.left--; c.left < 0 {
		return context.Canceled
	}
	return nil
}

// Wherever a file's reading is ended there is an error and nothing of the
// file, and the next one has its place at once.
func TestParseSource_EndsWithItsContext(t *testing.T) {
	places := freePlaces()
	root := t.TempDir()
	writeGoFile(t, root, "s.css", strings.Repeat(".x { color: red }\n", 100))
	for name, src := range textsToRead() {
		all := &endingCtx{Context: context.Background(), left: 1 << 30}
		if f, err := parseSource(all, "", root, filepath.Join(root, name), []byte(src)); err != nil || len(f.nodes) == 0 {
			t.Fatalf("%s: %d nodes, %v", name, len(f.nodes), err)
		}
		if all.asked < 3 {
			t.Errorf("%s: its context was asked %d times", name, all.asked)
		}
		for n := range all.asked {
			ctx := &endingCtx{Context: context.Background(), left: n}
			f, err := parseSource(ctx, "", root, filepath.Join(root, name), []byte(src))
			if !errors.Is(err, context.Canceled) || f.nodes != nil || f.edges != nil || f.imports != nil {
				t.Errorf("%s, ended when asked %d of %d times: %d nodes, %v", name, n, all.asked, len(f.nodes), err)
			}
		}
		if n := freePlaces(); n != places {
			t.Errorf("%s: %d of %d places are free", name, n, places)
		}
	}
}

// textsToRead are files of each kind the graph reads in a way of its own, each
// of more steps than go by between two looks at the clock.
func textsToRead() map[string]string {
	body := strings.Repeat("function f() { if (a) { return g(1, 2, document.getElementById('i')) } }\n", 60)
	sheet := strings.Repeat(".x { color: red }\n", 300)
	return map[string]string{
		"a.go":        "package p\n" + strings.Repeat("func f() { if a { g(T{}) } }\n", 100),
		"a.js":        "require('a');\n" + body,
		"a.jsx":       "import './s.css'\nconst P = () => <p className=\"x\"/>\n" + body,
		"a.css":       sheet,
		"a.html":      `<link rel="stylesheet" href="s.css"><p id="i" class="x">` + strings.Repeat("<b>a</b>", 100) + "<style>.x { a: b }</style><script>var i = document.getElementById('i');\n" + body + "</script>",
		"script.html": "<script>" + body + "</script>",
		"style.html":  "<style>" + sheet + "</style>",
	}
}

func TestParseSource_EndsAfterItsTime(t *testing.T) {
	limit := readLimit
	readLimit = -time.Second
	defer func() { readLimit = limit }()
	for name, src := range textsToRead() {
		f, err := parseSource(context.Background(), "", "/w", "/w/"+name, []byte(src))
		if !errors.Is(err, treeparse.ErrTooSlow) || !treeparse.InReading(err) || f.nodes != nil || f.edges != nil || f.imports != nil {
			t.Errorf("%s: %d nodes, %v", name, len(f.nodes), err)
		}
	}
}

// takePlaces takes the places to parse that are free: a tree holds each.
func takePlaces() (trees []*sitter.Tree) {
	ctx := treeparse.WithPlaceWait(context.Background(), 50*time.Millisecond)
	for {
		tree, err := treeparse.Parse(ctx, sitterLanguageFor(".go"), []byte("package p\n"))
		if err != nil {
			return trees
		}
		trees = append(trees, tree)
	}
}

func freePlaces() int {
	trees := takePlaces()
	for _, tree := range trees {
		tree.Close()
	}
	return len(trees)
}

// A file whose reading takes too long counts as one that was not read: the
// graph keeps what it had of it, and says so. Its syntax can be checked.
func TestUpdateGraph_AFileReadTooSlowlyKeepsItsSymbols(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "x.ts", "export function before() {}\n")
	update(t, orch)
	slow := strings.Repeat("export function after() { return 1 }\n", 100)
	writeGoFile(t, root, "x.ts", slow)
	limit := readLimit
	readLimit = -time.Second
	defer func() { readLimit = limit }()
	update(t, orch)
	readLimit = limit
	key := refusalKey(".ts", []byte(slow))
	defer refused.noteRead(key, nil)
	if err := store.Unread("x.ts"); !errors.Is(err, treeparse.ErrTooSlow) {
		t.Errorf("not read: %v", err)
	}
	if !hasSymbol(t, store, "before") || hasSymbol(t, store, "after") {
		t.Error("the graph has not what it had")
	}
	if err := refused.getRead(key); !treeparse.InReading(err) {
		t.Errorf("remembered: %v", err)
	}
	if err := ValidateSyntax(context.Background(), "x.ts", []byte(slow)); err != nil {
		t.Errorf("the syntax check: %v", err)
	}
	if err := refused.getRead(key); err == nil {
		t.Error("the syntax check forgot what the graph remembered")
	}
}

// A text that got no place to be parsed was not tried: it is not known, not
// remembered, and read as soon as there is one.
func TestParseSource_WithoutAPlace(t *testing.T) {
	_, _, orch := newIndexedTree(t)
	trees := takePlaces()
	ctx := treeparse.WithPlaceWait(context.Background(), 50*time.Millisecond)
	src := []byte("export function waited() {}\n")
	if _, err := orch.parseSource(ctx, "w.ts", src, nil); !errors.Is(err, treeparse.ErrNoPlace) {
		t.Errorf("the graph: %v", err)
	}
	if err := ValidateSyntax(ctx, "w.ts", src); !errors.Is(err, treeparse.ErrNoPlace) {
		t.Errorf("the syntax check: %v", err)
	}
	if err := refused.getRead(refusalKey(".ts", src)); err != nil {
		t.Errorf("remembered: %v", err)
	}
	for _, tree := range trees {
		tree.Close()
	}
	if f, err := orch.parseSource(ctx, "w.ts", src, nil); err != nil || len(f.nodes) != 2 {
		t.Errorf("with a place: %d nodes, %v", len(f.nodes), err)
	}
}

func TestRefusals_AFullMemoryStillAnswers(t *testing.T) {
	now := time.Now()
	r := refusals{now: func() time.Time { return now }}
	for i := range maxRefusals / 2 {
		r.note("slow "+strconv.Itoa(i), treeparse.ErrTooSlow)
	}
	for i := range maxRefusals / 2 {
		r.note("deep "+strconv.Itoa(i), treeparse.ErrTooDeep)
	}
	now = now.Add(firstPause)
	for i := range maxRefusals / 2 {
		r.note("more "+strconv.Itoa(i), treeparse.ErrTooDeep)
	}
	for i := range maxRefusals / 2 {
		if r.get("deep "+strconv.Itoa(i)) == nil {
			t.Fatal("one that holds was dropped for those whose pause is over")
		}
	}
	// Passes over a few more than there is room for find most of them.
	r = refusals{}
	tried := 0
	for range 5 {
		tried = 0
		for i := range maxRefusals + 10 {
			if key := strconv.Itoa(i); r.get(key) == nil {
				tried++
				r.note(key, treeparse.ErrTooDeep)
			}
		}
	}
	if len(r.errs) != maxRefusals || tried > maxRefusals/4 {
		t.Errorf("%d remembered, %d tried again", len(r.errs), tried)
	}
	for range 20 {
		r.note("0", treeparse.ErrTooSlow)
	}
	if p := r.errs["0"].pause; p != longestPause {
		t.Errorf("a pause of %v", p)
	}
}

// The queries of a language run as one, and each finds what it finds alone.
func TestQueries_FindTogetherWhatEachFinds(t *testing.T) {
	src, err := os.ReadFile("parser.go")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a.go": string(src),
		"a.ts": "import {a} from 'b'; export * from 'c'; abstract class A { m() { this.f(g()) } x = () => 1 }\nconst B = class { n() {} }; const h = () => require('d');",
		"a.ex": "defmodule A do\n  alias B.C\n  def f(x) when x > 1, do: C.g(x)\n  def h, do: f(1)\nend\n",
	} {
		fc, _, _ := readAll(t, name, text)
		tree, err := treeparse.Parse(context.Background(), fc.lang, fc.src)
		if err != nil {
			t.Fatal(err)
		}
		fc.matches = nil
		fc.match(tree.RootNode())
		for _, q := range queriesFor(fc.ext) {
			alone, err := sitter.NewQuery([]byte(q), fc.lang)
			if err != nil {
				t.Fatal(err)
			}
			qc := sitter.NewQueryCursor()
			qc.Exec(alone, tree.RootNode())
			var want, got []string
			for m, ok := qc.NextMatch(); ok; m, ok = qc.NextMatch() {
				if strings.Contains(q, "(#") {
					m = qc.FilterPredicates(m, fc.src)
				}
				for _, c := range m.Captures {
					want = append(want, alone.CaptureNameForId(c.Index)+strconv.Itoa(int(c.Node.StartByte())))
				}
			}
			for _, m := range fc.matches[q] {
				for _, c := range m {
					got = append(got, fc.queries().names[c.Index]+strconv.Itoa(int(c.Node.StartByte())))
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: %s: %v, alone %v", name, q, got, want)
			}
		}
		tree.Close()
	}
}
