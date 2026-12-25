package ckg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ownprocess"
	"github.com/orchestra/orchestra/internal/treeparse"
)

// longNamed is a class with a long name and many methods: each has it in its
// own name, so the text says far less than what is kept of it.
func longNamed(i, length, methods int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "class C%d%s {\n", i, strings.Repeat("a", length))
	for m := range methods {
		fmt.Fprintf(&b, "m%d() {}\n", m)
	}
	return b.String() + "}\n"
}

// What a pass keeps does not grow with the number of files it takes in: the
// process has no room for all of these at once, and each is let through.
func TestUpdateGraph_ManyFilesOfManyNames(t *testing.T) {
	if ownprocess.Race {
		t.Skip("the race detector takes more memory than the test allows")
	}
	const files = 20
	if ownprocess.Run(t, 170<<20) {
		return
	}
	debug.SetGCPercent(20) // what is kept counts, not what waits for the collector
	portionsOf(t, 8<<20)
	root, store, orch := newIndexedTree(t)
	if _, err := store.db.Exec("PRAGMA synchronous = OFF"); err != nil { // not a test of the disk
		t.Fatal(err)
	}
	sum := 0
	for i := range files {
		src := longNamed(i, 900, 3_000)
		if i == 0 {
			f, err := orch.parseSource(context.Background(), "f0.ts", []byte(src), nil)
			if err != nil {
				t.Fatal(err)
			}
			sum = files * f.size()
		}
		writeGoFile(t, root, fmt.Sprintf("f%d.ts", i), src)
	}
	if sum < 100<<20 {
		t.Fatalf("%d bytes in all are no test", sum)
	}
	update(t, orch)
	if st := store.LastRefresh(); st.Parsed != files || len(store.UnreadFiles(context.Background())) != 0 {
		t.Errorf("the pass: %+v, not read: %v", st, store.UnreadFiles(context.Background()))
	}
}

// graphText is the graph in words, without the numbers of its rows.
func graphText(t *testing.T, store *Store) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT path || ' ' || hash || ' ' || linked FROM files ORDER BY 1`,
		`SELECT f.path || ' ' || n.fqn || ' ' || n.kind || ' ' || n.line_start FROM nodes n JOIN files f ON f.id = n.file_id ORDER BY 1`,
		`SELECT s.fqn || ' ' || e.relation || ' ' || e.target_fqn || ' ' || COALESCE(t.fqn, '-') || ' ' || e.is_external || ' ' || COALESCE(e.called_as, '-')
			FROM edges e JOIN nodes s ON s.id = e.source_id LEFT JOIN nodes t ON t.id = e.target_id ORDER BY 1`,
	} {
		rows, err := store.db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		rows.Close()
	}
	return b.String()
}

func portionsOf(t *testing.T, bytes int) {
	was := maxPortion
	maxPortion = bytes
	t.Cleanup(func() { maxPortion = was })
}

// A pass that ends after any of its portions leaves a graph that says it is a
// part, and the next pass, in this process or in another, with a watcher or
// for one file only, makes it what a pass that did not end makes.
func TestUpdateGraph_AnEndedPassIsCompletedByTheNext(t *testing.T) {
	portionsOf(t, 1)
	before := map[string]string{
		"a.css":     ".x { color: red }\n#y { color: red }\n",
		"gone.css":  ".g { color: red }\n",
		"page.html": "<p class=\"x z\" id=\"y\">a</p><link rel=\"stylesheet\" href=\"a.css\">\n",
		"left.html": "<p class=\"g\">a</p><link rel=\"stylesheet\" href=\"gone.css\">\n",
		"part.jsx":  "import './a.css';\nexport const P = () => <p className=\"x z\">a</p>;\n",
		"lib.ts":    "export function first() {}\n",
		"use.ts":    "import { first, second } from './lib';\nexport function use() { first(); second() }\n",
	}
	change := func(t *testing.T, root string) {
		writeGoFile(t, root, "a.css", ".x { color: red }\n.z { color: red }\n")
		writeGoFile(t, root, "lib.ts", "\nexport function second() {}\n")
		writeGoFile(t, root, "new.ts", "import { second } from './lib';\nexport function more() { second() }\n")
		if err := os.Remove(filepath.Join(root, "gone.css")); err != nil {
			t.Fatal(err)
		}
	}
	tree := func(t *testing.T) (string, *Store, *Orchestrator) {
		root, store, orch := newIndexedTree(t)
		for name, src := range before {
			writeGoFile(t, root, name, src)
		}
		update(t, orch)
		return root, store, orch
	}
	root, store, orch := tree(t)
	change(t, root)
	portions := 0
	orch.afterPortion = func() { portions++ }
	update(t, orch)
	want := graphText(t, store)
	if portions < 6 || !strings.Contains(want, "page.html::.z styled_by a.css::css .z a.css::css .z") {
		t.Fatalf("%d portions made\n%s", portions, want)
	}
	all := context.Background()

	for name, next := range map[string]func(t *testing.T, root string, store *Store, orch *Orchestrator) *Store{
		"the next pass": func(t *testing.T, _ string, store *Store, orch *Orchestrator) *Store {
			update(t, orch)
			return store
		},
		"a pass for one file": func(t *testing.T, _ string, store *Store, orch *Orchestrator) *Store {
			if err := orch.RefreshFile(all, "a.go"); err != nil {
				t.Fatal(err)
			}
			return store
		},
		"another process": func(t *testing.T, root string, store *Store, _ *Orchestrator) *Store {
			path := databaseOf(t, store)
			_ = store.Close()
			again, err := NewStore(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = again.Close() })
			if again.unfinished(all) && again.UnreadFiles(all)[""] == nil {
				t.Error("opened again, the part reads as whole")
			}
			update(t, NewOrchestrator(again, root))
			return again
		},
	} {
		for _, watched := range []bool{false, true} {
			if watched && name == "another process" {
				continue // its watcher owes a walk
			}
			for end := 1; end <= portions; end++ {
				for _, how := range []string{"ended", "failed"} {
					if how == "failed" && (watched || name != "the next pass") {
						continue
					}
					t.Run(fmt.Sprintf("%s, watched %v, %s after %d", name, watched, how, end), func(t *testing.T) {
						root, store, orch := tree(t)
						if watched {
							w, err := Watch(root, nil)
							if err != nil {
								t.Fatal(err)
							}
							t.Cleanup(func() { _ = w.Close() })
							store.SetChangeFeed(w)
							update(t, orch)
							change(t, root)
							waitNoted(t, w, "a.css", "lib.ts", "new.ts", "gone.css")
						} else {
							change(t, root)
						}
						fired := false
						store.OnRefresh(func(RefreshStats) { fired = true })
						last := store.LastRefresh()
						ctx, cancel := context.WithCancel(all)
						defer cancel()
						n := 0
						orch.afterPortion = func() {
							if n++; n != end {
								return
							}
							if how == "ended" {
								cancel()
							} else if _, err := store.db.Exec(`CREATE TRIGGER no_more BEFORE INSERT ON files BEGIN SELECT RAISE(ABORT, 'no'); END;
								CREATE TRIGGER no_link BEFORE UPDATE OF linked ON files BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
								t.Error(err)
							}
						}
						if err := orch.UpdateGraph(ctx); err == nil {
							t.Fatal("the pass ended well")
						}
						orch.afterPortion = nil
						if store.UnreadFiles(all)[""] == nil || store.Unread("page.html") == nil {
							t.Error("the part reads as whole")
						}
						if store.LastRefresh() != last || fired {
							t.Error("the ended pass counts as one")
						}
						if _, err := store.db.Exec(`DROP TRIGGER IF EXISTS no_more; DROP TRIGGER IF EXISTS no_link`); err != nil {
							t.Fatal(err)
						}
						one := next(t, root, store, orch)
						if got := graphText(t, one); got != want {
							t.Errorf("completed:\n%s\nwanted:\n%s", got, want)
						}
						if u := one.UnreadFiles(all); len(u) != 0 {
							t.Errorf("not read: %v", u)
						}
						if one == store && !fired {
							t.Error("nobody heard of the completed pass")
						}
					})
				}
			}
		}
	}
}

func databaseOf(t *testing.T, store *Store) string {
	t.Helper()
	var seq int
	var name, path string
	if err := store.db.QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &path); err != nil {
		t.Fatal(err)
	}
	return path
}

// The view over staged files keeps no more than a pass does.
func TestOverlay_StagedFilesOverTheBound(t *testing.T) {
	_, _, orch := newIndexedTree(t)
	small, large := longNamed(1, 100, 10), longNamed(2, 100, 100)
	portionsOf(t, 20_000)
	ctx, release, err := orch.OverlayContext(context.Background(), []StagedFile{
		{Path: "large.ts", Content: []byte(large)}, {Path: "s1.ts", Content: []byte(small)}, {Path: "s2.ts", Content: []byte(small)},
		{Path: "s3.ts", Content: []byte(small)}, {Path: "s4.ts", Content: []byte(small)}, {Path: "s5.ts", Content: []byte(small)}, {Path: "s6.ts", Content: []byte(small)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	unread := UnreadStaged(ctx)
	if unread["large.ts"] == nil || unread["s1.ts"] != nil || unread["s6.ts"] == nil {
		t.Errorf("not read: %v", unread)
	}
}

// databaseSize is what the graph takes on disk, with what waits in its log.
func databaseSize(t *testing.T, store *Store) int64 {
	t.Helper()
	var sum int64
	for _, suffix := range []string{"", "-wal"} {
		if info, err := os.Stat(databaseOf(t, store) + suffix); err == nil {
			sum += info.Size()
		}
	}
	return sum
}

func manyClasses(n int) (selector, attribute string) {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("c%d", i)
	}
	return "." + strings.Join(names, ",."), strings.Join(names, " ")
}

// A rule is named in every relation to it, so a long list of selectors is
// not its name.
func TestUpdateGraph_APageOfOneRuleForManyClasses(t *testing.T) {
	list, classes := manyClasses(4_000)
	rulesOf := map[string]int{"page.html": 3, "linked.html": 1, "part.jsx": 1}
	for name, files := range map[string]map[string]string{
		"page.html":   {"page.html": "<style>" + list + "{color:red}\n" + list + "{color:blue}\n" + list + ",.d{color:blue}</style><p class=\"" + classes + "\">a</p>\n"},
		"linked.html": {"a.css": list + "{color:red}", "linked.html": "<link rel=\"stylesheet\" href=\"a.css\"><p class=\"" + classes + "\">a</p>\n"},
		"part.jsx":    {"a.css": list + "{color:red}", "part.jsx": "import './a.css';\nexport const P = () => <p className=\"" + classes + "\">a</p>;\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root, store, orch := newIndexedTree(t)
			for file, src := range files {
				writeGoFile(t, root, file, src)
			}
			update(t, orch)
			var rules, styled int
			if err := store.db.QueryRow(`SELECT COUNT(DISTINCT target_fqn), COUNT(target_id) FROM edges WHERE relation = 'styled_by'`).Scan(&rules, &styled); err != nil {
				t.Fatal(err)
			}
			if rules != rulesOf[name] || styled != 4_000*rules {
				t.Errorf("%d relations to %d rules", styled, rules)
			}
			if size := databaseSize(t, store); size > 30<<20 {
				t.Errorf("the graph takes %d bytes", size)
			}
		})
	}
}

// Relations a page has to rules count with the full name of the rule, and a
// page that is refused for the stylesheets it links is tried again with others.
func TestParseSource_RelationsToRulesAreCounted(t *testing.T) {
	_, classes := manyClasses(100)
	var sheet strings.Builder
	for i := range 900 { // of about 1,000 bytes each, and 100 relations to each
		list, _ := manyClasses(100)
		fmt.Fprintf(&sheet, "%s,.r%d%s{color:red}\n", list, i, strings.Repeat("r", 500))
	}
	attr := "<p class=\"" + classes + "\">a</p>\n"
	root, _, orch := newIndexedTree(t)
	ctx := context.Background()
	page := "<style>" + sheet.String()[:500_000] + "</style>" + attr
	if _, err := orch.parseSource(ctx, "p.html", []byte(page), nil); !treeparse.Refused(err) || !treeparse.InReading(err) {
		t.Errorf("a page with the rules in it: %v", err)
	}
	for name, src := range map[string]string{
		"l.html": "<link rel=\"stylesheet\" href=\"a.css\">" + attr,
		"l.jsx":  "import './a.css';\nexport const P = () => <p className=\"" + classes + "\">a</p>;\n",
	} {
		writeGoFile(t, root, "a.css", sheet.String())
		if _, err := orch.parseSource(ctx, name, []byte(src), nil); err == nil {
			t.Errorf("%s: taken in", name)
		}
		writeGoFile(t, root, "a.css", ".c1{color:red}\n")
		if f, err := orch.parseSource(ctx, name, []byte(src), nil); err != nil || len(f.edges) == 0 {
			t.Errorf("%s with another stylesheet: %v", name, err)
		}
	}
}

// What the parser refuses of a page is refused for good, with stylesheets too.
func TestParseSource_ARefusedScriptOfAPageWithAStylesheet(t *testing.T) {
	root, _, orch := newIndexedTree(t)
	writeGoFile(t, root, "a.css", ".x { color: red }\n")
	page := []byte("<link rel=\"stylesheet\" href=\"a.css\"><p class=\"x\">a</p><script>" + strings.Repeat("\"", 60_000) + "</script>\n")
	_, err := orch.parseSource(context.Background(), "p.html", page, nil)
	if !errors.Is(err, treeparse.ErrTooComplex) || !treeparse.Settled(err) || treeparse.InReading(err) {
		t.Fatalf("got %v", err)
	}
	if err := refused.getRead(refusalKey(".html", page)); !treeparse.Settled(err) {
		t.Errorf("remembered: %v", err)
	}
}

// All the parts of a page count together.
func TestParseSource_ThePartsOfAPageCountTogether(t *testing.T) {
	_, _, orch := newIndexedTree(t)
	part := "<script>" + longNamed(1, 6_000, 1_000) + "</script>\n" // about 12 MB
	ctx := context.Background()
	if _, err := orch.parseSource(ctx, "one.html", []byte(part), nil); err != nil {
		t.Errorf("one: %v", err)
	}
	if _, err := orch.parseSource(ctx, "four.html", []byte(strings.Repeat(part, 4)), nil); !treeparse.Refused(err) {
		t.Errorf("four: %v", err)
	}
}

// The stylesheets a pass has read are not all kept.
func TestSheetRules_KeepAFewOfMany(t *testing.T) {
	_, store, _ := newIndexedTree(t)
	r := store.newSheetRules(false)
	ctx := withSheetRules(context.Background(), r)
	for i := range 10 {
		noteSheet(ctx, "a.css", []byte{byte(i)}, []cssRule{{selector: strings.Repeat("a", maxSheets/8)}})
		sum := 0
		for _, rules := range r.read {
			sum += rulesSize(rules)
		}
		if len(r.read) == 0 || sum > maxSheets || sum != r.kept {
			t.Fatalf("after %d: %d bytes, counted %d", i, sum, r.kept)
		}
	}
}

// A call is not written with the full name of a symbol that is very long, and
// a linker does not remember all it has looked up.
func TestLinkCalls_ToASymbolOfALongName(t *testing.T) {
	root, store, orch := newIndexedTree(t)
	calls := func(name string) string {
		var b strings.Builder
		for i := range 200 {
			fmt.Fprintf(&b, "function %s%d() { %s() }\n", name, i, name)
		}
		return b.String()
	}
	writeGoFile(t, root, "a.ts", calls("near")+"class Near { near() {} }\n")
	writeGoFile(t, root, "b.ts", calls("far")+"class "+strings.Repeat("F", 20_000)+" { far() {} }\n")
	update(t, orch)
	for file, want := range map[string]int{"a.ts": 200, "b.ts": 0} {
		var linked int
		if err := store.db.QueryRow(`SELECT COUNT(e.target_id) FROM edges e JOIN nodes n ON n.id = e.source_id JOIN files f ON f.id = n.file_id
			WHERE f.path = ? AND e.relation = 'calls'`, file).Scan(&linked); err != nil || linked != want {
			t.Errorf("%s: %d calls linked, %v", file, linked, err)
		}
	}

	l, err := newLinker(context.Background(), store.db)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	long := strings.Repeat("n", maxFound/4)
	for i := range 6 {
		if _, err := l.look(context.Background(), lookup{name: fmt.Sprint(i, long)}); err != nil {
			t.Fatal(err)
		}
	}
	if l.kept > maxFound || len(l.found) > 3 {
		t.Errorf("%d names kept, %d bytes", len(l.found), l.kept)
	}
}
