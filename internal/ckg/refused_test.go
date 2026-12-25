package ckg

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/protocol"
)

// A file the parser is not given (internal/treeparse) is one whose content is
// unknown: not empty, not wrong, not right.

// deepText is a text of a tree of more levels than are read, for a file of
// that name.
func deepText(name string) string {
	const n = treeparse.MaxDepth + 1
	switch filepath.Ext(name) {
	case ".css":
		return strings.Repeat("a{", n) + strings.Repeat("}", n) + "\n"
	case ".html":
		return strings.Repeat("<b>", n) + strings.Repeat("</b>", n) + "\n"
	}
	return strings.Repeat("a+", n) + "a\n"
}

func TestUpdateGraph_GoesOnWithoutAFileTooDeepToParse(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	deep := []string{"deep.css", "deep.html", "deep.js", "deep.ts", "deep.tsx", "script.html", "style.html"}
	for _, name := range deep {
		writeGoFile(t, root, name, deepText(name))
	}
	writeGoFile(t, root, "script.html", "<p id=\"x\"></p><script>"+deepText("x.js")+"</script>")
	writeGoFile(t, root, "style.html", "<p id=\"x\"></p><style>"+deepText("x.css")+"</style>")
	writeGoFile(t, root, "good.ts", "export function good() {}\n")
	feed := &listFeed{full: true}
	store.SetChangeFeed(feed)
	update(t, orch)
	if !hasSymbol(t, store, "good") || !hasSymbol(t, store, "Alpha") {
		t.Error("the other files did not reach the graph")
	}
	if slices.Sort(feed.pending); !slices.Equal(feed.pending, deep) {
		t.Errorf("not read, by the pass: %v", feed.pending)
	}
	stamps, err := store.fileStampsUnlocked(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range deep {
		if _, ok := stamps[name]; ok {
			t.Errorf("the graph says it has read %s", name)
		}
	}
}

func TestUpdateGraph_AFileThatGrewTooDeepKeepsItsSymbols(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "x.ts", "export function before() {}\n")
	update(t, orch)
	writeGoFile(t, root, "x.ts", deepText("x.ts"))
	update(t, orch)
	if !hasSymbol(t, store, "before") {
		t.Error("what the graph had of the file is gone")
	}
	writeGoFile(t, root, "x.ts", "export function after() {}\n")
	update(t, orch)
	if !hasSymbol(t, store, "after") || hasSymbol(t, store, "before") {
		t.Error("the file that can be parsed again was not")
	}
}

func TestValidateSyntax_SaysNothingOfATooDeepFile(t *testing.T) {
	for _, name := range []string{"x.ts", "x.js", "x.tsx"} {
		err := ValidateSyntax(context.Background(), name, []byte(deepText(name)))
		if _, wrong := protocol.AsError(err); wrong || !treeparse.Refused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseSource_ARefusedFileIsNotTriedAgain(t *testing.T) {
	_, store, orch := newIndexedTree(t)
	ctx := context.Background()
	src := []byte(deepText("sum.js"))
	if _, err := orch.parseSource(ctx, "sum.js", src, nil); !treeparse.Settled(err) {
		t.Fatalf("got %v", err)
	}
	// What is remembered is what answers, in another orchestrator and to the
	// syntax check too.
	mark := errors.New("remembered")
	key := refusalKey(".js", src)
	if err := refused.get(key); !treeparse.Settled(err) {
		t.Fatalf("remembered: %v", err)
	}
	refused.mu.Lock()
	refused.errs[key] = refusal{err: mark}
	refused.mu.Unlock()
	defer refused.note(key, nil)
	if err := ValidateSyntax(ctx, "x.js", src); !errors.Is(err, mark) {
		t.Errorf("the syntax check: %v", err)
	}
	again := NewOrchestrator(store, filepath.Dir(orch.root))
	if _, err := again.parseSource(ctx, "other.js", src, nil); err != mark {
		t.Errorf("the same text again: %v", err)
	}
	if _, err := again.parseSource(ctx, "sum.js", []byte("function f() {}"), nil); err != nil {
		t.Errorf("a changed file: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := orch.parseSource(canceled, "ok.js", []byte("let a"), nil); err == nil {
		t.Error("a canceled parse gave a result")
	}
	if _, err := orch.parseSource(ctx, "ok.js", []byte("let a"), nil); err != nil {
		t.Errorf("a canceled parse was remembered: %v", err)
	}
}

func TestRefusals_KeepOnlyWhatStaysRefusedAndNotWithoutEnd(t *testing.T) {
	var r refusals
	r.note("canceled", context.Canceled)
	r.note("none", nil)
	if len(r.errs) != 0 {
		t.Errorf("remembered: %v", r.errs)
	}
	for i := range 3 * maxRefusals {
		r.note(strconv.Itoa(i), treeparse.ErrTooComplex)
		if len(r.errs) > maxRefusals {
			t.Fatalf("%d are remembered", len(r.errs))
		}
	}
	if err := r.get(strconv.Itoa(3*maxRefusals - 1)); err != treeparse.ErrTooComplex {
		t.Errorf("the last one: %v", err)
	}
}

// A text refused for time is tried again, each time after twice the pause.
func TestRefusals_OneForTimeIsTriedAgainAfterAGrowingPause(t *testing.T) {
	now := time.Now()
	r := refusals{now: func() time.Time { return now }}
	slow := fmt.Errorf("x: %w", treeparse.ErrTooSlow)
	for i, pause := range []time.Duration{firstPause, 2 * firstPause, 4 * firstPause} {
		r.note("text", slow)
		now = now.Add(pause - time.Second)
		if err := r.get("text"); err != slow {
			t.Errorf("in pause %d: %v", i, err)
		}
		now = now.Add(2 * time.Second)
		if err := r.get("text"); err != nil {
			t.Errorf("after pause %d: %v", i, err)
		}
	}
	r.note("text", nil) // it was parsed
	r.note("text", slow)
	now = now.Add(firstPause + time.Second)
	if err := r.get("text"); err != nil {
		t.Errorf("the pause did not start anew: %v", err)
	}
}

// The store knows which files it could not read, for as long as that is so.
func TestUnreadFiles(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	ctx := context.Background()
	want := func(when string, paths ...string) {
		t.Helper()
		got := slices.Sorted(maps.Keys(store.UnreadFiles(ctx)))
		if !slices.Equal(got, paths) {
			t.Errorf("%s: %v", when, got)
		}
		for _, p := range paths {
			if store.Unread(p) == nil {
				t.Errorf("%s: %s was read", when, p)
			}
		}
	}
	writeGoFile(t, root, "x.ts", deepText("x.ts"))
	writeGoFile(t, root, "y.ts", deepText("y.ts"))
	update(t, orch)
	want("after a walk", "x.ts", "y.ts")
	feed := &listFeed{pending: []string{"x.ts"}}
	store.SetChangeFeed(feed)
	writeGoFile(t, root, "x.ts", "export function f() {}\n")
	update(t, orch)
	want("after a pass over one of them", "y.ts")
	octx, release, err := orch.OverlayContext(ctx, []StagedFile{{Path: "y.ts", Content: []byte("export function g() {}\n")}}, func(string) ([]byte, bool) { return nil, false })
	if err != nil {
		t.Fatal(err)
	}
	if got := store.UnreadFiles(octx); len(got) != 0 {
		t.Errorf("with a staged version: %v", got)
	}
	release()
	if err := os.Remove(filepath.Join(root, "y.ts")); err != nil {
		t.Fatal(err)
	}
	if err := orch.RefreshFile(ctx, "y.ts"); err != nil {
		t.Fatal(err)
	}
	want("once it is gone")
	orch.scanner.readFile = func(string) ([]byte, error) { return nil, errLocked }
	writeGoFile(t, root, "x.ts", "export function f() { return 1 }\n")
	if err := orch.RefreshFile(ctx, "x.ts"); err != nil {
		t.Fatal(err)
	}
	want("locked", "x.ts")
}

func TestParseFile_ARefusedFileIsNotTriedAgain(t *testing.T) {
	root := t.TempDir()
	src := deepText("map.js")
	writeGoFile(t, root, "map.js", src)
	path := filepath.Join(root, "map.js")
	if _, _, _, err := ParseFile(context.Background(), "", root, path); !treeparse.Settled(err) {
		t.Fatalf("got %v", err)
	}
	if err := refused.get(refusalKey(".js", []byte(src))); !treeparse.Settled(err) {
		t.Errorf("remembered: %v", err)
	}
}

// styledBy are the rules the graph links the elements of a file to.
func styledBy(t *testing.T, store *Store, path string) []string {
	t.Helper()
	rows, err := store.db.Query(`SELECT e.target_fqn FROM edges e JOIN nodes n ON n.id = e.source_id
		JOIN files f ON f.id = n.file_id WHERE f.path = ? AND e.relation = 'styled_by' AND e.target_id IS NOT NULL ORDER BY 1`, path)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// A stylesheet that is refused keeps its rules in the graph, and the pages
// that name it keep their links to them, changed or not.
func TestUpdateGraph_PagesOfARefusedStylesheetKeepTheirLinks(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "a.css", ".x { color: red }\n#y { color: red }\n")
	writeGoFile(t, root, "page.html", "<p class=\"x\" id=\"y\">a</p><link rel=\"stylesheet\" href=\"a.css\">\n")
	writeGoFile(t, root, "part.jsx", "import './a.css';\nexport const P = () => <p className=\"x\">a</p>;\n")
	update(t, orch)
	both, one := []string{"a.css::css #y", "a.css::css .x"}, []string{"a.css::css .x"}
	check := func(when string) {
		t.Helper()
		if got := styledBy(t, store, "page.html"); !slices.Equal(got, both) {
			t.Errorf("%s, the page: %v", when, got)
		}
		if got := styledBy(t, store, "part.jsx"); !slices.Equal(got, one) {
			t.Errorf("%s, the component: %v", when, got)
		}
	}
	check("at first")

	writeGoFile(t, root, "a.css", deepText("a.css"))
	fired := 0
	store.OnRefresh(func(RefreshStats) { fired++ })
	for range 3 {
		update(t, orch)
		if st := store.LastRefresh(); st.Parsed != 0 {
			t.Errorf("a pass over nothing that can be read parsed %d", st.Parsed)
		}
	}
	if fired != 0 {
		t.Errorf("%d passes said the graph changed", fired)
	}
	check("the stylesheet refused")

	writeGoFile(t, root, "page.html", "<h1>b</h1>\n<p class=\"x\" id=\"y\">a</p><link rel=\"stylesheet\" href=\"a.css\">\n")
	writeGoFile(t, root, "part.jsx", "import './a.css';\n\nexport const P = () => <p className=\"x\">b</p>;\n")
	update(t, orch)
	if st := store.LastRefresh(); st.Parsed != 2 {
		t.Errorf("two changed pages, parsed %d", st.Parsed)
	}
	check("the pages changed")

	writeGoFile(t, root, "a.css", ".x { color: blue }\n")
	update(t, orch)
	both = one
	check("the stylesheet can be read again")
}

// The view of the graph over staged files says which of them it has not, and
// quotes the version its lines are of.
func TestOverlay_NamesTheStagedFilesItCouldNotRead(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "x.ts", "export function before() { return 'old' }\n")
	update(t, orch)
	staged := deepText("x.ts")
	read := func(rel string) ([]byte, bool) { return []byte(staged), rel == "x.ts" }
	ctx, release, err := orch.OverlayContext(context.Background(), []StagedFile{
		{Path: "x.ts", Content: []byte(staged)}, {Path: "a.go", Content: []byte("package app\n\nfunc Delta() {}\n")},
	}, read)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if unread := UnreadStaged(ctx); len(unread) != 1 || !treeparse.Refused(unread["x.ts"]) {
		t.Errorf("not read: %v", unread)
	}
	if _, ok := overlayRead(ctx, "x.ts"); ok {
		t.Error("the refused text is quoted by the lines of the other")
	}
	if o, err := BuildFileOutline(ctx, store, "x.ts"); err != nil || o.Available || len(o.Symbols) != 0 {
		t.Errorf("the outline of the refused file: %+v, %v", o, err)
	}
	if o, err := BuildFileOutline(ctx, store, "a.go"); err != nil || !o.Available {
		t.Errorf("the outline of the other: %+v, %v", o, err)
	}
	if UnreadStaged(context.Background()) != nil {
		t.Error("unread files without staged ones")
	}
}

// A stylesheet is parsed once in a pass, however many pages link it, and
// before them.
func TestUpdateGraph_AStylesheetIsReadOnceForItsPages(t *testing.T) {
	ctx := context.Background()
	_, store, _ := newIndexedTree(t)
	r := store.newSheetRules(false)
	ctx = withSheetRules(ctx, r)
	src := []byte(".x { color: red }\n")
	if _, _, _, err := parseCSSSource(ctx, "/w", "/w/a.css", src); err != nil {
		t.Fatal(err)
	}
	key := sheetKey("a.css", src)
	if len(r.read[key]) != 1 {
		t.Fatalf("kept: %v", r.read)
	}
	r.read[key] = []cssRule{{fqn: "kept"}}
	if got := linkedRules(ctx, "a.css", src); len(got) != 1 || got[0].fqn != "kept" {
		t.Errorf("a page that links it: %v", got)
	}
	if got := linkedRules(ctx, "a.css", []byte(".y {}\n")); len(got) != 1 || got[0].fqn != "a.css::css .y" {
		t.Errorf("another content: %v", got)
	}
	paths := []string{"b.html", "z.css", "a.jsx", "a.CSS"}
	slices.SortStableFunc(paths, func(a, b string) int { return sheetsFirst(a) - sheetsFirst(b) })
	if want := []string{"z.css", "a.CSS", "b.html", "a.jsx"}; !slices.Equal(paths, want) {
		t.Errorf("in the order %v", paths)
	}
}

// A page is done with before what it holds or links is parsed: a large one
// would wait for its own place for ever otherwise.
func TestParseSource_ALargePageWithLargeParts(t *testing.T) {
	root, _, orch := newIndexedTree(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sheet := strings.Repeat(".x { color: red }\n", 17_000)
	script := strings.Repeat("function f() { return 1 }\n", 11_000)
	writeGoFile(t, root, "s.css", sheet)
	for name, src := range map[string]string{
		"p.html": `<link rel="stylesheet" href="s.css"><p class="x"></p><style>` + sheet + "</style><script>" + script + "</script>",
		"p.jsx":  "import './s.css'\nexport const P = () => <p className=\"x\"/>\n" + script,
	} {
		f, err := orch.parseSource(ctx, name, []byte(src), nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !slices.ContainsFunc(f.edges, func(e Edge) bool { return e.Relation == "styled_by" && strings.HasPrefix(e.TargetFQN, "s.css::") }) {
			t.Errorf("%s: no link to the stylesheet", name)
		}
	}
}
