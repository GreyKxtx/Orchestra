package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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
		if level == "symbol" && !strings.Contains(string(raw), `"other_files":[]`) {
			t.Errorf("symbol: other_files in %s", raw)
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
