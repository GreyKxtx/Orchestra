package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// newIndexedCore is a core over files, with their graph built.
func newIndexedCore(t *testing.T, files map[string]string) *Core {
	t.Helper()
	c := newGraphTestCore(t)
	writeMapFiles(t, c.workspaceRoot, files)
	if _, err := c.IndexRebuild(context.Background(), IndexRebuildParams{}); err != nil {
		t.Fatal(err)
	}
	return c
}

func writeMapFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIndexGraph_SizesMatchTheDisk(t *testing.T) {
	files := map[string]string{
		"pkg/a.go": "package pkg\n\nfunc A() {}\n",
		"pkg/b.go": "package pkg",
		"c.py":     "",
	}
	c := newIndexedCore(t, files)
	g, err := c.IndexGraph(context.Background(), IndexGraphParams{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		lines, bytes int
		lang         string
	}{"pkg/a.go": {3, len(files["pkg/a.go"]), "go"}, "pkg/b.go": {1, 11, "go"}, "c.py": {0, 0, "python"}}
	seen := 0
	for _, n := range g.Nodes {
		if n.Group != "file" {
			continue
		}
		w := want[n.ID]
		seen++
		if n.Lines == nil || n.Bytes == nil || *n.Lines != w.lines || *n.Bytes != w.bytes || n.Language != w.lang {
			raw, _ := json.Marshal(n)
			t.Errorf("%s = %s, want %+v", n.ID, raw, w)
		}
		// The outline of the same file counts the same.
		out, err := c.IndexOutline(context.Background(), IndexOutlineParams{Path: n.ID})
		if err != nil || out.Lines != w.lines || out.Bytes != w.bytes {
			t.Errorf("outline of %s: %d lines, %d bytes, %v", n.ID, out.Lines, out.Bytes, err)
		}
	}
	if seen != len(want) {
		t.Errorf("%d file nodes, want %d", seen, len(want))
	}
}

// Empty lists travel as [], with and without a graph.
func TestIndexGraph_EmptyListsAreLists(t *testing.T) {
	c := newGraphTestCore(t)
	for _, level := range []string{"file", "symbol"} {
		g, err := c.IndexGraph(context.Background(), IndexGraphParams{Level: level})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(g)
		for _, want := range []string{`"nodes":[]`, `"links":[]`, `"folder_links":[]`, `"other_truncated":false`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s: no %s in %s", level, want, raw)
			}
		}
		if !strings.Contains(string(raw), `"other_files":[]`) {
			t.Errorf("%s: other_files in %s", level, raw)
		}
	}
}

func TestIndexGraph_OtherFiles(t *testing.T) {
	c := newIndexedCore(t, map[string]string{
		"README.md":            "# x\n",
		"a.py":                 "x = 1\n",
		".orchestra/x.json":    "{}",
		"node_modules/m/a.md":  "m",
		".orchestra.env":       "KEY=1",
		".orchestra.local.yml": "a: 1",
		"b/only.py":            "import a\n",
	})
	g, err := c.IndexGraph(context.Background(), IndexGraphParams{})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range g.OtherFiles {
		paths = append(paths, f.Path)
	}
	// .orchestra.yml is the project's settings: a name, never what is in it.
	if got := strings.Join(paths, " "); got != ".orchestra.yml README.md" || g.OtherTruncated {
		t.Errorf("other files = %q, truncated %v", got, g.OtherTruncated)
	}
	if len(g.FolderLinks) != 1 || g.FolderLinks[0].Source != "b" || g.FolderLinks[0].Target != "." {
		t.Errorf("folder links = %+v", g.FolderLinks)
	}
}

func TestIndexOutline_WholeSymbol(t *testing.T) {
	ctx := context.Background()
	var long strings.Builder
	long.WriteString("package p\n\nfunc Long(x int) int {\n")
	for i := range 198 {
		fmt.Fprintf(&long, "\tx += %d\n", i)
	}
	long.WriteString("\treturn x\n}\n\nfunc Short(x int) {\n\tif x > 0 {\n\t}\n}\n")
	// Over 256 KB of two-byte letters inside one function, so placed that the
	// limit falls in the middle of one.
	huge := "package p\n\nfunc Huge() string {\n\treturn `_" + strings.Repeat("я", 150_000) + "`\n}\n"
	c := newIndexedCore(t, map[string]string{"p/long.go": long.String(), "p/huge.go": huge, "p/s.css": ".box { color: red }\n"})

	list, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/long.go"})
	if err != nil {
		t.Fatal(err)
	}
	fqn := map[string]string{}
	for _, s := range list.Symbols {
		fqn[s.Name] = s.FQN
		// A straight function has no branches, which is not the same as none counted.
		want := map[string]int{"Long": 0, "Short": 1}[s.Name]
		if s.Kind == "func" && (s.Complexity == nil || *s.Complexity != want) {
			raw, _ := json.Marshal(s.OutlineSymbol)
			t.Errorf("%s: %s, want complexity %d", s.Name, raw, want)
		}
	}

	one, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/long.go", Symbol: fqn["Long"]})
	if err != nil {
		t.Fatal(err)
	}
	if len(one.Symbols) != 1 || one.Symbols[0].Name != "Long" || one.Symbols[0].Truncated {
		t.Fatalf("symbols = %+v", one.Symbols)
	}
	text := one.Symbols[0].Preview
	if !strings.HasPrefix(text, "func Long(") || !strings.HasSuffix(text, "\treturn x\n}") || strings.Count(text, "\n") != 200 {
		t.Fatalf("not the whole function: %d lines, %q…", strings.Count(text, "\n")+1, text[:40])
	}

	big, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/huge.go"})
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, s := range big.Symbols {
		if s.Name == "Huge" {
			id = s.FQN
		}
	}
	cut, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/huge.go", Symbol: id})
	if err != nil {
		t.Fatal(err)
	}
	got := cut.Symbols[0]
	if !got.Truncated || len(got.Preview) > 256<<10 || len(got.Preview) < 256<<10-4 || !utf8.ValidString(got.Preview) {
		t.Errorf("cut to %d bytes, truncated %v, valid %v", len(got.Preview), got.Truncated, utf8.ValidString(got.Preview))
	}

	// A rule of a stylesheet has no branches to count, and no number stands in.
	css, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/s.css"})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(css); len(css.Symbols) == 0 || strings.Contains(string(raw), "complexity") {
		t.Errorf("css: %s", raw)
	}

	_, err = c.IndexOutline(ctx, IndexOutlineParams{Path: "p/long.go", Symbol: "x/p.Gone"})
	if pe, ok := protocol.AsError(err); !ok || pe.Code != protocol.InvalidParams || !strings.Contains(pe.Message, "x/p.Gone") {
		t.Errorf("an unknown symbol: %v", err)
	}
	_, err = c.IndexOutline(ctx, IndexOutlineParams{Path: "../out.go", Symbol: fqn["Long"]})
	if pe, ok := protocol.AsError(err); !ok || pe.Code != protocol.PathTraversal {
		t.Errorf("a path outside the project: %v", err)
	}
}

func TestIndexSearch(t *testing.T) {
	ctx := context.Background()
	var many strings.Builder
	many.WriteString("package m\n\n")
	for i := range 60 {
		fmt.Fprintf(&many, "func Many%02d() {}\n", i)
	}
	c := newIndexedCore(t, map[string]string{
		"m/many.go":     many.String(),
		"a/a.go":        "package a\n\ntype Reload struct{}\n\nfunc Loader() {}\n\nfunc (Reload) Load() {}\n\nfunc Ключ() {}\n\nfunc snake_case() {}\n",
		"testdata/t.go": "package t\n\nfunc Load() {}\n",
		"w/p.css":       ".load { color: red }\n",
		"w/c.ts":        "export class Widget {}\nexport interface Widgets {}\n",
		"w/d.py":        "class Widgety:\n    pass\n",
	})
	search := func(q string, limit int) []wire.IndexSymbolHit {
		t.Helper()
		res, err := c.IndexSearch(ctx, IndexSearchParams{Query: q, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		if res.Symbols == nil || !res.Available {
			t.Fatalf("%q: %+v", q, res)
		}
		return res.Symbols
	}
	names := func(hits []wire.IndexSymbolHit) string {
		var out []string
		for _, h := range hits {
			out = append(out, h.Name)
		}
		return strings.Join(out, " ")
	}
	// A method's own name counts as the name: exact, then start, then middle.
	got := search("LOAD", 0)
	if names(got) != "Reload.Load Loader Reload" {
		t.Errorf("load: %q", names(got))
	}
	if h := got[0]; h.Path != "a/a.go" || h.Kind != "method" || h.Line != 7 || h.FQN == "" {
		t.Errorf("hit = %+v", h)
	}
	if got := names(search("кЛЮЧ", 0)); got != "Ключ" {
		t.Errorf("cyrillic: %q", got)
	}
	// A class of another language is a type too.
	if got := names(search("widget", 0)); got != "Widget Widgets Widgety" {
		t.Errorf("classes: %q", got)
	}
	for q, want := range map[string]string{"_": "snake_case", "%": "", `\`: "", "": "", "   ": "", "a_c": ""} {
		if got := names(search(q, 0)); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
	for limit, want := range map[int]int{0: 50, 1000: 50, -1: 50, 3: 3} {
		if got := len(search("many", limit)); got != want {
			t.Errorf("limit %d: %d hits, want %d", limit, got, want)
		}
	}

	empty, err := newGraphTestCore(t).IndexSearch(ctx, IndexSearchParams{Query: "load"})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(empty); !strings.Contains(string(raw), `"symbols":[]`) {
		t.Errorf("no graph yet: %s", raw)
	}
}

// Before its first pass a project has no map, not a map of nothing but other
// files; once a pass has found no code, its documents are the map.
func TestIndexGraph_BeforeTheFirstPass(t *testing.T) {
	ctx := context.Background()
	other := func(c *Core) []string {
		t.Helper()
		g, err := c.IndexGraph(ctx, IndexGraphParams{})
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, f := range g.OtherFiles {
			out = append(out, f.Path)
		}
		return out
	}
	code := newGraphTestCore(t)
	writeMapFiles(t, code.workspaceRoot, map[string]string{"a.go": "package a\n", "README.md": "x"})
	if got := other(code); len(got) != 0 {
		t.Errorf("never indexed: other files %v", got)
	}

	docs := newGraphTestCore(t)
	writeMapFiles(t, docs.workspaceRoot, map[string]string{"README.md": "x"})
	if _, err := docs.IndexRebuild(ctx, IndexRebuildParams{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(other(docs), " "); got != ".orchestra.yml README.md" {
		t.Errorf("documents alone: other files %q", got)
	}
}

const twoFunctions = "package p\n\nfunc First() int {\n\treturn 1\n}\n\nfunc Second() int {\n\treturn 2\n}\n"

// outlineOf is index.outline of p/a.go, one symbol of it when name is given,
// each symbol as "name|preview|stale".
func outlineOf(t *testing.T, ctx context.Context, c *Core, fqn string) []string {
	t.Helper()
	res, err := c.IndexOutline(ctx, IndexOutlineParams{Path: "p/a.go", Symbol: fqn})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, s := range res.Symbols {
		if s.Kind == "package" && fqn == "" {
			continue
		}
		raw, _ := json.Marshal(s)
		out = append(out, fmt.Sprintf("%s|%s|%v", s.Name, s.Preview, strings.Contains(string(raw), `"stale":true`)))
	}
	return out
}

func wantOutline(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// The graph's line ranges are of the file as the last pass read it. What the
// file says now is not to be cut by them.
func TestIndexOutline_AChangedFile(t *testing.T) {
	ctx := context.Background()
	const first, second = "func First() int {\n\treturn 1\n}", "func Second() int {\n\treturn 2\n}"
	const above = "func Above() {\n}"
	moved := strings.Replace(twoFunctions, "func First", above+"\n\nfunc First", 1)
	indexed := func() *Core { return newIndexedCore(t, map[string]string{"p/a.go": twoFunctions}) }

	c := indexed()
	writeMapFiles(t, c.workspaceRoot, map[string]string{"p/a.go": moved})
	wantOutline(t, "one symbol of a file that moved it", outlineOf(t, ctx, c, "p.Second"), "Second|"+second+"|false")

	c = indexed()
	writeMapFiles(t, c.workspaceRoot, map[string]string{"p/a.go": moved})
	wantOutline(t, "the previews of a file that moved them", outlineOf(t, ctx, c, ""),
		"Above|"+above+"|false", "First|"+first+"|false", "Second|"+second+"|false")

	writeMapFiles(t, c.workspaceRoot, map[string]string{"p/a.go": "package p\n"})
	wantOutline(t, "a symbol that is gone", outlineOf(t, ctx, c, "p.Second"), "Second||true")

	c = indexed()
	if err := os.Remove(filepath.Join(c.workspaceRoot, "p", "a.go")); err != nil {
		t.Fatal(err)
	}
	wantOutline(t, "a symbol of a file that is gone", outlineOf(t, ctx, c, "p.Second"), "Second||true")
}

func TestIndexOutline_AFileThatWillNotHoldStill(t *testing.T) {
	ctx := context.Background()
	c := newIndexedCore(t, map[string]string{"p/a.go": twoFunctions})
	writes := 0
	c.indexHook = func(point string) {
		if point == "outline read" {
			writes++
			writeMapFiles(t, c.workspaceRoot, map[string]string{"p/a.go": twoFunctions + strings.Repeat("\n// x", writes)})
		}
	}
	wantOutline(t, "one symbol", outlineOf(t, ctx, c, "p.Second"), "Second||true")
	wantOutline(t, "the previews", outlineOf(t, ctx, c, ""), "First||true", "Second||true")
}

func TestIndexOutline_ARefreshThatFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := newIndexedCore(t, map[string]string{"p/a.go": twoFunctions})
	writeMapFiles(t, c.workspaceRoot, map[string]string{"p/a.go": "// moved\n" + twoFunctions})
	c.indexHook = func(point string) {
		if point == "outline refresh" {
			cancel()
		}
	}
	wantOutline(t, "one symbol", outlineOf(t, ctx, c, "p.Second"), "Second||true")
}

// The walk of the project holds no lock of the tools: whoever changes what the
// index is of, or closes, does not wait for a disk.
func TestIndexGraph_HoldsNothingWhileItWalks(t *testing.T) {
	for what, change := range map[string]func(c *Core){
		"a new scope": func(c *Core) { c.tools.SetIndexRuntime([]string{"x"}, config.EmbedConfig{}) },
		"a close":     func(c *Core) { _ = c.tools.Close() },
	} {
		c := newIndexedCore(t, map[string]string{"a.py": "x = 1\n", "README.md": "x"})
		waited, walks := false, 0
		done := make(chan struct{})
		c.indexHook = func(point string) {
			if point != "map walk" {
				return
			}
			walks++
			go func() { change(c); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				waited = true
			}
		}
		// After a close the answer may be an error; it is not a crash.
		_, err := c.IndexGraph(context.Background(), IndexGraphParams{})
		<-done
		if waited || walks != 1 {
			t.Errorf("%s during the walk: waited %v, walks %d (%v)", what, waited, walks, err)
		}
	}
}

// A file that grew past what is read for counting has no number of lines, not
// the number of its beginning.
func TestIndexGraph_LinesOfAFileTooLargeToCount(t *testing.T) {
	c := newIndexedCore(t, map[string]string{"a.py": "x = 1\n"})
	big := strings.Repeat("x = 1\n", 9<<20/6)
	writeMapFiles(t, c.workspaceRoot, map[string]string{"a.py": big})
	g, err := c.IndexGraph(context.Background(), IndexGraphParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range g.Nodes {
		if n.ID != "a.py" {
			continue
		}
		if n.Lines != nil || n.Bytes == nil || *n.Bytes != len(big) {
			raw, _ := json.Marshal(n)
			t.Errorf("node = %s", raw)
		}
		return
	}
	t.Error("no node")
}

// Past the budget of an answer's preview lines a symbol has no preview, and
// says so.
func TestIndexOutline_NoEmptyPreviewWithoutAWord(t *testing.T) {
	var src strings.Builder
	src.WriteString("package p\n")
	for i := range 60 {
		fmt.Fprintf(&src, "\nfunc F%02d() {\n%s}\n", i, strings.Repeat("\t_ = 1\n", 45))
	}
	c := newIndexedCore(t, map[string]string{"p/a.go": src.String()})
	res, err := c.IndexOutline(context.Background(), IndexOutlineParams{Path: "p/a.go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Symbols {
		if s.Preview == "" && !s.Truncated {
			t.Fatalf("%s: no preview and no word of it", s.Name)
		}
	}
}
