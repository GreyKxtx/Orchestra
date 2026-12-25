package backlog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func find(t testing.TB, root string, taken map[string]bool) Found {
	t.Helper()
	f, err := FindCandidates(context.Background(), root, nil, taken)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func titles(f Found) []string {
	var out []string
	for _, c := range f.Candidates {
		out = append(out, c.Title)
	}
	return out
}

// lineOf is where a text is in a sample, from one.
func lineOf(t testing.TB, rel, text string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "import", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	before, _, ok := strings.Cut(string(data), text)
	if !ok {
		t.Fatalf("%q is not in %s", text, rel)
	}
	return strings.Count(before, "\n") + 1
}

func from(f Found, source string) []Candidate {
	var out []Candidate
	for _, c := range f.Candidates {
		if c.Source == source {
			out = append(out, c)
		}
	}
	return out
}

func TestFindCandidates_Checkboxes(t *testing.T) {
	const src = "PLAN.md"
	got := from(find(t, filepath.Join("testdata", "import"), nil), src)
	want := []Candidate{
		{Title: "First thing in `internal/web/rail.go`", Paths: []string{"internal/web/rail.go"}, Line: lineOf(t, src, "- [ ] First")},
		{Title: "Second thing goes on here and here.", Text: "A paragraph of it.\n\n- [ ] its own part\n- [x] a part that is done", Line: lineOf(t, src, "* [ ] Second")},
		{Title: "Third thing, nested in a plain one", Line: lineOf(t, src, "- [ ] Third")},
		{Title: "Fourth thing", Line: lineOf(t, src, "- [ ] Fourth")},
		{Title: "Fifth thing", Line: lineOf(t, src, "1. [ ] Fifth")},
		{Title: "Step 6: the bold is the title", Text: "The rest is not.", Line: lineOf(t, src, "- [ ] **Step 6")},
		{Title: "With a number", Mark: "4.3", Text: "Text.", Line: lineOf(t, src, "- [ ] **4.3")},
		// What a task's file takes for its own is written another way.
		{Title: "Seventh thing", Text: "```yaml\n- - -\n    ## Log\n <<<<<<< HEAD\n```\nafter the code", Line: lineOf(t, src, "- [ ] Seventh")},
		{Title: "Eighth thing", Text: "```go\na\n\nb\n```\nafter it\n- [ ] a part below the code", Line: lineOf(t, src, "- [ ] Eighth")},
		{Title: "Ninth thing", Line: lineOf(t, src, "- [ ] Ninth")},
	}
	compareCandidates(t, got, want, src)
}

func compareCandidates(t *testing.T, got, want []Candidate, src string) {
	t.Helper()
	keys := map[string]bool{}
	for i := range got {
		if !importKeyRe.MatchString(got[i].Key) || keys[got[i].Key] {
			t.Errorf("the key of %q is %q, not one of its own", got[i].Title, got[i].Key)
		}
		keys[got[i].Key] = true
		got[i].Key = ""
	}
	for i := range max(len(got), len(want)) {
		var g, w Candidate
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
			w.Source = src
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s, candidate %d:\n got %#v\nwant %#v", src, i, g, w)
		}
	}
}

func TestFindCandidates_NumberedBold(t *testing.T) {
	const src = "docs/follow-ups/README.md"
	got := from(find(t, filepath.Join("testdata", "import"), nil), src)
	want := []Candidate{
		{Mark: "1.1", Title: "The host check (plan Task 4 Step 4)", Line: lineOf(t, src, "**1.1"),
			Text: "Open a\nworkspace with a recorded session and read the six\nobservations. See `internal/web/rail.go:65` and `internal/web`.\n" +
				"Not a path: `closest()`, `no/such/file.go`, `../outside`.\n\nIt has a second paragraph.\n\n- a nested point\n  - [ ] a nested box\n\n" +
				"```bash\n# a comment, not a heading\n**9.9 Not an item.** in code\n- [ ] nor this\n```",
			Paths: []string{"internal/web/rail.go", "internal/web"}},
		{Mark: "1.2", Title: "The `README`'s title goes on over two lines, not one", Line: lineOf(t, src, "**1.2")},
		{Mark: "1.3", Title: "Closed without an empty line", Text: "and its text.", Line: lineOf(t, src, "**1.3")},
		{Mark: "1.4", Title: "And the next one", Text: "Text.", Line: lineOf(t, src, "**1.4")},
		{Title: "still open below it", Line: lineOf(t, src, "- [ ] still")},
		{Mark: "2.4", Title: "Перенос строки в списке", Text: "Текст.\n\n- - -\n\n**7 modes** are not a number of an item, nor is **18.09, a date**.", Line: lineOf(t, src, "**2.4")},
		{Mark: "2.5", Title: "In a list", Text: "Its text\ngoes on.", Line: lineOf(t, src, "- **2.5")},
	}
	compareCandidates(t, got, want, src)
}

func TestFindCandidates_Limits(t *testing.T) {
	const box = "- [ ] thing\n"
	t.Run("files", func(t *testing.T) {
		root := project(t, "p")
		for i := range MaxImportFiles + 1 {
			put(t, root, fmt.Sprintf("docs/%03d.md", i), box)
		}
		f := find(t, root, nil)
		if f.Files != MaxImportFiles || !f.Truncated || len(f.Candidates) != MaxImportFiles {
			t.Errorf("%d files, %d candidates, truncated %v", f.Files, len(f.Candidates), f.Truncated)
		}
	})
	t.Run("files that give nothing", func(t *testing.T) {
		root := project(t, "p")
		for i := range MaxImportFiles {
			put(t, root, fmt.Sprintf("docs/%03d.md", i), "\xff")
		}
		put(t, root, "docs/z.md", box)
		if f := find(t, root, nil); f.Files != MaxImportFiles || !f.Truncated || len(f.Candidates) != 0 {
			t.Errorf("%d files, %d candidates, truncated %v", f.Files, len(f.Candidates), f.Truncated)
		}
	})
	t.Run("candidates", func(t *testing.T) {
		root := project(t, "p")
		var b strings.Builder
		for i := range MaxCandidates + 1 {
			fmt.Fprintf(&b, "- [ ] %d\n", i)
		}
		put(t, root, "a.md", b.String())
		f := find(t, root, nil)
		if len(f.Candidates) != MaxCandidates || !f.Truncated {
			t.Fatalf("%d candidates, truncated %v", len(f.Candidates), f.Truncated)
		}
		// What was taken before does not stand in the way of the rest.
		f = find(t, root, map[string]bool{f.Candidates[0].Key: true, f.Candidates[7].Key: true})
		if len(f.Candidates) != MaxCandidates+1 || f.Truncated || !f.Candidates[7].Taken || f.Candidates[8].Taken {
			t.Errorf("%d candidates with two taken, truncated %v", len(f.Candidates), f.Truncated)
		}
	})
	t.Run("a large file", func(t *testing.T) {
		root := project(t, "p")
		put(t, root, "a.md", box+strings.Repeat("x", MaxImportFile))
		put(t, root, "b.md", box+strings.Repeat("x", MaxImportFile-len(box)))
		if f := find(t, root, nil); len(f.Candidates) != 1 || f.Candidates[0].Source != "b.md" || !f.Truncated || f.Files != 2 {
			t.Errorf("%+v", f)
		}
	})
	t.Run("names", func(t *testing.T) {
		defer func(old int) { maxEntries = old }(maxEntries)
		maxEntries = 50
		root := project(t, "p")
		put(t, root, "docs/a.md", box)
		for i := range 60 {
			put(t, root, fmt.Sprintf("docs/many/%d.txt", i), "")
		}
		put(t, root, "docs/z.md", box)
		if f := find(t, root, nil); !f.Truncated || len(f.Candidates) != 1 || f.Candidates[0].Source != "docs/a.md" {
			t.Errorf("%+v", f)
		}
	})
	t.Run("names in the project's folder", func(t *testing.T) {
		defer func(old int) { maxEntries = old }(maxEntries)
		maxEntries = 50
		root := project(t, "p")
		for i := range 60 {
			put(t, root, fmt.Sprintf("%d.txt", i), "")
		}
		put(t, root, "docs/a.md", box)
		if f := find(t, root, nil); !f.Truncated || len(f.Candidates) != 1 {
			t.Errorf("%+v", f)
		}
	})
	t.Run("where", func(t *testing.T) {
		root := project(t, "p")
		for _, rel := range []string{"a.md", "docs/b.MD", "docs/deep/er/c.md", // these
			"sub/d.md", "docs/e.txt", ".orchestra/tasks/f.md", "docs/build/g.md", "docs/h.md", "docs/.git/i.md"} {
			put(t, root, rel, box)
		}
		put(t, root, "docs/tasks/ORC-1.md", taskFile("ORC-1", "ours")+box)
		var asked []string
		f, err := FindCandidates(context.Background(), root, func(rel string) bool {
			asked = append(asked, rel)
			return rel == "docs/build" || rel == "docs/h.md"
		}, nil)
		var got []string
		for _, c := range f.Candidates {
			got = append(got, c.Source)
		}
		if err != nil || strings.Join(got, " ") != "a.md docs/b.MD docs/deep/er/c.md" || f.Truncated || f.Files != 4 { // the fourth is the task of ours
			t.Errorf("%q, %+v, %v", got, f, err)
		}
		if strings.Contains(strings.Join(asked, " "), "docs/build/") {
			t.Errorf("a folder that is skipped was gone into: %q", asked)
		}
	})
	t.Run("a title and a text too long", func(t *testing.T) {
		root := project(t, "p")
		long := strings.Repeat("слово ", 60)
		put(t, root, "a.md", "- [ ] "+long+"\n\n  ```\n"+strings.Repeat("  code "+long+"\n", 30)+"  ```\n")
		c := find(t, root, nil).Candidates[0]
		if n := utf8.RuneCountInString(c.Title); n > MaxTitle || n < MaxTitle/2 || !strings.HasSuffix(c.Title, "слово…") {
			t.Errorf("the title has %d characters: %q", n, c.Title)
		}
		if n := utf8.RuneCountInString(c.Text); n > MaxText || n < MaxText/2 || !strings.HasPrefix(c.Text, strings.TrimSpace(long)) || !strings.HasSuffix(c.Text, "\n```") {
			t.Errorf("the text has %d characters and ends with %q", n, c.Text[max(0, len(c.Text)-40):])
		}
		if _, err := checkTask(c.Task()); err != nil {
			t.Error(err)
		}
	})
}

// A document is somebody's text: what cannot be read as one is passed over, and
// no layout makes the search long.
func TestFindCandidates_HostileDocuments(t *testing.T) {
	root := project(t, "p")
	fill := func(s string) string { return strings.Repeat(s, MaxImportFile/4/len(s)) }
	put(t, root, "a.md", "- [ ] good\n")
	put(t, root, "binary.md", "- [ ] x\n\x00\x01")
	put(t, root, "latin.md", "- [ ] caf\xe9\n")
	put(t, root, "utf16.md", "\xff\xfe-\x00 \x00")
	put(t, root, "docs/folder.md/b.md", "- [ ] under a folder with a document's name\n")
	for i, s := range []string{"**1.1 ", "**1.1 a\n", "- [ ] ", "- [ ] \n", "- [ ] **\n", "`a`", "```\n", "- [ ] a\n\n\n\n", "  - [ ] a\n", "\t", "~~", "[", "**", "- [ ] `a` `b/c`\n", "- [ ] a\n  - [ ] b\n    - [ ] c\n",
		"- [ ] ~~a~~\n  - [ ] ~~b~~\n", "~~**1.1 a**~~\n- [ ] ~~b~~\n", "- [ ] ~~a~~\n\n  x\n"} {
		put(t, root, fmt.Sprintf("docs/h%02d.md", i), fill(s))
	}
	put(t, root, "docs/z.md", "- [ ] last\u202e one\x1b[2J\n")
	defer func(old int) { maxCandidates = old }(maxCandidates)
	maxCandidates = 1 << 20
	start := time.Now()
	f := find(t, root, nil)
	// Going over the lines again for each line would take many minutes; a busy
	// computer gets its share.
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("the search took %v", d)
	}
	if !f.Truncated {
		t.Error("documents that cannot be read as a text are not told of")
	}
	got := titles(f)
	if got[0] != "good" || got[len(got)-1] != "last one [2J" {
		t.Errorf("first %q, last %q", got[0], got[len(got)-1])
	}
	for _, c := range f.Candidates {
		if strings.HasPrefix(c.Source, "binary") || strings.HasPrefix(c.Source, "latin") || strings.HasPrefix(c.Source, "utf16") {
			t.Errorf("%s was read as a text", c.Source)
		}
		if _, err := checkTask(c.Task()); err != nil {
			t.Fatalf("%s:%d cannot become a task: %v", c.Source, c.Line, err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindCandidates(ctx, root, nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled search: %v", err)
	}
	if _, err := FindCandidates(context.Background(), filepath.Join(root, "nowhere"), nil, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a project that is not there: %v", err)
	}
	if f := find(t, project(t, "empty"), nil); f.Files != 0 || f.Truncated || len(f.Candidates) != 0 {
		t.Errorf("an empty project: %+v", f)
	}
}

func TestFindCandidates_SourceIsUnchanged(t *testing.T) {
	root := project(t, "p")
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "import"))); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	state := func() map[string]string {
		out := map[string]string{}
		err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			st, err := e.Info()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(p)
			out[p] = st.ModTime().String() + string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for p := range state() {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	before := state()
	if f := find(t, root, nil); len(f.Candidates) == 0 || f.Files != 2 {
		t.Fatalf("%+v", f)
	}
	if !reflect.DeepEqual(state(), before) {
		t.Error("the documents, or what is beside them, changed")
	}
}

func TestCandidate_TakenOnce(t *testing.T) {
	root := project(t, "Orchestra")
	const doc = "docs/list.md"
	put(t, root, doc, "- [ ] one\n- [ ] two\n  more\n")
	s := open(root, new(setting))
	c := find(t, root, nil).Candidates[1]
	made, err := s.Add(c.Task())
	if err != nil || made.State != StateInbox || made.Title != c.Title || made.From != doc+"#"+c.Key {
		t.Fatalf("%+v, %v", made, err)
	}
	taken := func() map[string]bool {
		t.Helper()
		m, err := s.Imported(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	check := func(when, text string, want ...bool) {
		t.Helper()
		put(t, root, doc, text)
		var got []bool
		for _, c := range find(t, root, taken()).Candidates {
			got = append(got, c.Taken)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: taken %v, want %v", when, got, want)
		}
	}
	check("as it was", "- [ ] one\n- [ ] two\n  more\n", false, true)
	if err := s.Delete(made.ID, ""); err != nil {
		t.Fatal(err)
	}
	check("the task deleted", "- [ ] one\n- [ ] two\n  more\n", false, true)
	check("the lines moved", "# New\n\n- [ ] zero\n- [ ] two\n  more\n\ntext\n\n- [ ] one\n", false, true, false)
	check("other line ends", "- [ ] one\r\n- [ ] two\r\n  more\r\n", false, true)
	check("the text changed", "- [ ] one\n- [ ] two\n  and more\n", false, false)
	check("the same twice", "- [ ] two\n  more\n- [ ] two\n  more\n", true)
	put(t, root, "docs/other.md", "- [ ] two\n  more\n")
	check("in another document", "- [ ] one\n", false, false)
}

func TestFindCandidates_StaysInside(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	put(t, base, "outside/a.md", "- [ ] secret\n")
	put(t, root, "own.md", "- [ ] own `../outside/a.md` `docs/out/a.md` `C:/Windows` `//server/share` `own.md`\n")
	put(t, root, "docs/b.md", "- [ ] b\n")
	link(t, filepath.Join(base, "outside"), filepath.Join(root, "docs", "out"))
	link(t, root, filepath.Join(root, "docs", "round"))
	if err := os.Symlink(filepath.Join(base, "outside", "a.md"), filepath.Join(root, "link.md")); err != nil {
		t.Logf("no links to files here: %v", err)
	}
	f := find(t, root, nil)
	if got := strings.Join(titles(f), "|"); strings.Contains(got, "secret") || len(f.Candidates) != 2 {
		t.Errorf("%q", got)
	}
	if got := f.Candidates[0].Paths; !reflect.DeepEqual(got, []string{"own.md"}) {
		t.Errorf("paths %q", got)
	}

	// The folder itself.
	other := filepath.Join(base, "other")
	put(t, other, "a.md", "- [ ] a\n")
	link(t, filepath.Join(base, "outside"), filepath.Join(other, "docs"))
	if got := titles(find(t, other, nil)); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("docs as a link: %q", got)
	}
}

func inDocument(text string) []Candidate {
	return candidatesIn(context.Background(), "docs/x.md", []byte(text))
}

func TestCandidatesIn_Title(t *testing.T) {
	for _, tc := range []struct{ doc, title, text string }{
		{"- [ ] **Do not** delete the lock file", "Do not delete the lock file", ""},
		{"- [ ] **Never** write twice\n\n  Text.", "Never write twice", "Text."},
		{"- [ ] **A title.** Text", "A title", "Text"},
		{"- [ ] **A title:** text", "A title", "text"},
		{"- [ ] **A title**: text", "A title", "text"},
		{"- [ ] **A title**\n\n  Text", "A title", "Text"},
		{"- [ ] **4.3 A title** text", "A title", "text"},
		{"- [ ] ~~old~~ new wording", "~~old~~ new wording", ""},
		{"- [ ] **~~old~~** new wording", "~~old~~ new wording", ""},
		{"**4.3 ~~Old~~ New.** Text", "~~Old~~ New", "Text"},
		{"- [ ] ~~old~~.", "", ""},
		{"- [ ] ~~old~~ ~~and older~~", "", ""},
		{"~~**4.3 Old.**~~ closed since", "", ""},
	} {
		var title, text string
		if got := inDocument(tc.doc); len(got) == 1 {
			title, text = got[0].Title, got[0].Text
		} else if len(got) > 1 {
			t.Errorf("%q gave %d candidates", tc.doc, len(got))
		}
		if title != tc.title || text != tc.text {
			t.Errorf("%q: title %q, text %q", tc.doc, title, text)
		}
	}
}

func TestCandidatesIn_KeyOutlivesTicks(t *testing.T) {
	key := func(doc string) string {
		t.Helper()
		got := inDocument(doc)
		if len(got) != 1 {
			t.Fatalf("%q gave %d candidates", doc, len(got))
		}
		return got[0].Key
	}
	const open = "- [ ] a\n  - [ ] b\n  1. [ ] c\n"
	for _, doc := range []string{"- [ ] a\n  - [x] b\n  1. [ ] c\n", "- [ ] a\n  - [X] b\n  1. [x] c\n"} {
		if key(doc) != key(open) {
			t.Errorf("%q has another key than with open parts", doc)
		}
	}
	if key("**1.1 a**\n\n- [x] b\n") != key("**1.1 a**\n\n- [ ] b\n") {
		t.Error("a part of a numbered item, ticked, gives another key")
	}
	if key("- [ ] a\n  - [x] d\n  1. [ ] c\n") == key(open) {
		t.Error("another part gives the same key")
	}
}

func TestCandidatesIn_Layout(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		want      []string // title|text
	}{
		{"an underlined heading", "**1.1 A.** Text.\n\nNext\nchapter\n====\n\nIts text.\n", []string{"A|Text."}},
		{"underlined with dashes", "**1.1 A.** Text.\n\nNext\n---\n\nIts text.\n", []string{"A|Text."}},
		{"a rule is no underline", "**1.1 A.** Text.\n\nMore.\n\n---\n\n- b\n---\nEnd.\n", []string{"A|Text.\n\nMore.\n\n- - -\n\n- b\n- - -\nEnd."}},
		{"boxes in a comment", "<!--\n- [ ] a\n**1.1 b**\n-->\n- [ ] c\n<!-- - [ ] d -->\n", []string{"c|"}},
		{"a comment in an item", "**1.1 A.** Text.\n\n<!--\n**1.2 b**\n-->\n\nMore.\n", []string{"A|Text.\n\n<!--\n**1.2 b**\n-->\n\nMore."}},
		{"an odd fence in a comment", "<!-- a\n```\n-->\n- [ ] x\n", []string{"x|"}},
		{"a fence behind a comment", "<!--\n```\n-->\n```\n- [ ] a\n```\n- [ ] b\n", []string{"b|"}},
		{"a comment never closed", "<!-- \n- [ ] a\n", []string{"a|"}},
		{"the sign of a comment in code", "```\n<!--\n```\n- [ ] a\n\n-->\n", []string{"a|"}},
	} {
		var got []string
		for _, c := range inDocument(tc.doc) {
			got = append(got, c.Title+"|"+c.Text)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestCandidatesIn_Source(t *testing.T) {
	// Its task would look like one from a check, and be offered again.
	for _, name := range []string{"check:a.md", "\u202echeck:a.md"} {
		if got := candidatesIn(context.Background(), name, []byte("- [ ] a\n")); len(got) != 0 {
			t.Errorf("%q: %+v", name, got)
		}
	}
	got := candidatesIn(context.Background(), "docs/a\n\u202eb  c.md", []byte("- [ ] a\n"))
	if len(got) != 1 || got[0].Source != "docs/a b  c.md" {
		t.Errorf("%+v", got)
	}
}

// endsAfter is a context that ends when it has been asked n times.
type endsAfter struct {
	context.Context
	n int
}

func (c *endsAfter) Err() error {
	if c.n--; c.n < 0 {
		return context.Canceled
	}
	return nil
}

func TestCandidatesIn_Ends(t *testing.T) {
	ctx := &endsAfter{context.Background(), 20}
	if got := candidatesIn(ctx, "a.md", []byte(strings.Repeat("- [ ] a\n", 1000))); len(got) > 20 {
		t.Errorf("%d candidates after the context has ended", len(got))
	}
	// Items that are closed, or have no title, one in another over one long code:
	// the code is not gone through again for each of them. The measure is the same
	// document with plain points, which a busy computer slows as much.
	took := func(item string) time.Duration {
		var b strings.Builder
		for i := range 450 {
			b.WriteString(strings.Repeat(" ", i) + item)
		}
		b.WriteString(strings.Repeat(" ", 450) + "```\n")
		b.WriteString(strings.Repeat("x\n", (MaxImportFile-b.Len())/2))
		start := time.Now()
		if got := inDocument(b.String()); len(got) != 0 {
			t.Errorf("%q: %d candidates", item, len(got))
		}
		return time.Since(start)
	}
	plain := took("- a\n")
	for _, item := range []string{"- [ ] ~~a~~\n", "- [ ] **1.1 a\n"} {
		if d := took(item); d > 20*plain+100*time.Millisecond {
			t.Errorf("%q, one in another: %v for one document, %v with plain points", item, d, plain)
		}
	}
}

func FuzzFindCandidates(f *testing.F) {
	for _, rel := range []string{"PLAN.md", "docs/follow-ups/README.md"} {
		data, err := os.ReadFile(filepath.Join("testdata", "import", filepath.FromSlash(rel)))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(data))
	}
	f.Add("- [ ] a\n  <!--\n b\n===\n-->\nc\n---\n**~~1.1 a~~ b**\n- [ ] **a** ~~b\nc~~\n")
	f.Add("- [ ] ```\n  ~~~\n  ---\n**1.1 a\n\n**b** ## Log\n")
	f.Fuzz(func(t *testing.T, text string) {
		for _, c := range candidatesIn(context.Background(), "docs/x.md", []byte(text)) {
			task, err := checkTask(c.Task())
			if err != nil {
				t.Fatalf("%#v cannot become a task: %v", c, err)
			}
			task.ID, task.Created = "ORC-12", "2026-12-25"
			got := mustParse(t, New(task, "en"))
			if got.Broken != "" || got.Title != c.Title || got.Text != c.Text || importKey(got.From) != c.Key {
				t.Fatalf("%#v came back as %#v", c, got)
			}
		}
	})
}
