package projectdoc

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func readFile(t testing.TB, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// openProject is a project with an empty document and a clock that stands.
func openProject(t testing.TB, files map[string]string) (*Store, State) {
	t.Helper()
	root := project(t, files)
	if _, ok := files[FileName]; !ok {
		writeFile(t, root, FileName, string(blank("en").Bytes()))
	}
	s := Open(root)
	s.now = func() time.Time { return time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC) }
	st, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	return s, st
}

// unchanged runs call and checks that it left ORCHESTRA.md as it was.
func unchanged(t testing.TB, s *Store, call func() error) error {
	t.Helper()
	before := readFile(t, s.root, FileName)
	err := call()
	if got := readFile(t, s.root, FileName); got != before {
		t.Errorf("the file changed:\n%s", got)
	}
	return err
}

func setTopic(s *Store, id TopicID, text string, w Write) error {
	_, err := s.SetTopic(id, text, w)
	return err
}

func TestSetTopic_WritesOneTopic(t *testing.T) {
	s, st := openProject(t, nil)
	st, err := s.SetTopic(TopicRules, "\r\n- One.\r\n- Two.\r\n\r\n", Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	if st.Doc.Text(TopicRules) != "- One.\n- Two." || st.Kind != KindAdopted || st.File != FileName {
		t.Errorf("%+v", st)
	}
	want := strings.Replace(string(blank("en").Bytes()), "## Code rules\n", "## Code rules\n\n- One.\n- Two.\n", 1)
	if got := readFile(t, s.root, FileName); got != want {
		t.Errorf("got\n%s", got)
	}
	if again, err := s.SetTopic(TopicRules, "", Write{Hash: st.Hash}); err != nil || !again.Doc.Empty() {
		t.Errorf("not cleared: %v", err)
	}
}

func TestSetTopic_RefusesASeventhTopic(t *testing.T) {
	s, st := openProject(t, nil)
	for _, id := range []TopicID{"seventh", "", "About"} {
		if err := unchanged(t, s, func() error { return setTopic(s, id, "x", Write{Hash: st.Hash}) }); !errors.Is(err, ErrUnknownTopic) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestSetTopic_RefusesTextThatChangesOtherTopics(t *testing.T) {
	doc := string(fullDocument("ru", "x").Bytes())
	s, st := openProject(t, map[string]string{FileName: doc + "\n# Other\n\ntext\n"})
	for _, text := range []string{
		"## Новая", "ok\n# Новая\nx", "## Стек\nx", "```sh\nls", "~~~", "- ```\n  x", "a\n" + Marker + "\nb", "##", "```\n~~~",
	} {
		for _, topic := range Topics {
			if err := unchanged(t, s, func() error { return setTopic(s, topic.ID, text, Write{Hash: st.Hash}) }); !errors.Is(err, ErrBreaksTopics) {
				t.Errorf("%s, %q: %v", topic.ID, text, err)
			}
		}
	}
	for _, text := range []string{"### Часть\nx", "```md\n## Новая\n```", "`" + Marker + "`"} {
		var err error
		if st, err = s.SetTopic(TopicAbout, text, Write{Hash: st.Hash}); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	// The last topic has nothing after it to break.
	s, st = openProject(t, nil)
	if err := setTopic(s, TopicDecisions, "```", Write{Hash: st.Hash}); !errors.Is(err, ErrBreaksTopics) {
		t.Errorf("an open block at the end: %v", err)
	}
}

func TestSetTopic_RefusesOverTheLimit(t *testing.T) {
	s, st := openProject(t, map[string]string{FileName: strings.ReplaceAll(string(blank("ru").Bytes()), "\n", "\r\n")})
	for _, topic := range Topics {
		full := strings.Repeat("ж\n", topic.Limit*3/2-1) + "жж"
		if Tokens(full) != topic.Limit {
			t.Fatalf("%s: the test's text has %d tokens", topic.ID, Tokens(full))
		}
		var over *OverLimitError
		err := unchanged(t, s, func() error { return setTopic(s, topic.ID, full+"ж", Write{Hash: st.Hash}) })
		if !errors.As(err, &over) || *over != (OverLimitError{topic.ID, topic.Limit + 1, topic.Limit}) {
			t.Errorf("%s: %v", topic.ID, err)
		}
		if st, err = s.SetTopic(topic.ID, full, Write{Hash: st.Hash}); err != nil {
			t.Fatalf("%s: exactly the limit: %v", topic.ID, err)
		}
		if st.Doc.Text(topic.ID) != full {
			t.Errorf("%s was cut", topic.ID)
		}
	}
}

func TestSetTopic_RefusesAStaleHash(t *testing.T) {
	s, st := openProject(t, nil)
	writeFile(t, s.root, FileName, readFile(t, s.root, FileName)+"\n- by hand\n")
	for _, hash := range []string{st.Hash, ""} {
		if err := unchanged(t, s, func() error { return setTopic(s, TopicAbout, "x", Write{Hash: hash}) }); !errors.Is(err, ErrStale) {
			t.Errorf("%q: %v", hash, err)
		}
	}
}

func TestSetTopic_TwoAtOnceLoseNothing(t *testing.T) {
	s, st := openProject(t, nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []TopicID{TopicAbout, TopicRules} {
		wg.Go(func() { errs[i] = setTopic(Open(s.root), id, "text", Write{Hash: st.Hash}) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), ErrStale) {
		t.Errorf("%v", errs)
	}
	after, err := s.Read()
	if err != nil || (after.Doc.Text(TopicAbout) == "text") == (after.Doc.Text(TopicRules) == "text") {
		t.Errorf("%v\n%s", err, after.Doc.Bytes())
	}
}

func TestSetTopic_HandwrittenFileIsNotTouched(t *testing.T) {
	s, st := openProject(t, map[string]string{FileName: "## About\n\nMine.\n"})
	if st.Kind != KindHandwritten || st.File != FileName {
		t.Errorf("%+v", st)
	}
	for _, call := range []func() error{
		func() error { return setTopic(s, TopicAbout, "x", Write{Hash: st.Hash}) },
		func() error { _, err := s.AddLine(TopicRules, "x", Write{Hash: st.Hash}); return err },
		func() error { _, _, err := s.Propose(Proposal{Topic: TopicRules, Line: "x"}); return err },
	} {
		if err := unchanged(t, s, call); !errors.Is(err, ErrNotAdopted) {
			t.Errorf("%v", err)
		}
	}
	if err := setTopic(Open(t.TempDir()), TopicAbout, "x", Write{}); !errors.Is(err, ErrNotAdopted) {
		t.Errorf("no file: %v", err)
	}
}

func TestSetTopic_FirstTextAsksBeforeAFileStopsBeingRead(t *testing.T) {
	propose := func(s *Store) string {
		p, _, err := s.Propose(Proposal{Topic: TopicRules, Line: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	for name, change := range map[string]func(s *Store, w Write) (State, error){
		"SetTopic": func(s *Store, w Write) (State, error) { return s.SetTopic(TopicAbout, "x", w) },
		"AddLine":  func(s *Store, w Write) (State, error) { return s.AddLine(TopicAbout, "x", w) },
		"Accept":   func(s *Store, w Write) (State, error) { return s.Accept(propose(s), "", w) },
	} {
		s, st := openProject(t, map[string]string{"CLAUDE.md": "Theirs.\n"})
		if st.Kind != KindAdopted || st.File != "CLAUDE.md" || st.Replaces != "CLAUDE.md" || len(st.Shadowed) != 0 {
			t.Errorf("%s: before: %+v", name, st)
		}
		for _, agreed := range []string{"", "AGENTS.md"} {
			err := unchanged(t, s, func() error { _, err := change(s, Write{Hash: st.Hash, Replaces: agreed}); return err })
			var replaces *ReplacesError
			if !errors.As(err, &replaces) || replaces.File != "CLAUDE.md" {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := s.SetTopic(TopicAbout, " \n", Write{Hash: st.Hash}); err != nil {
			t.Errorf("%s: no text replaces nothing: %v", name, err)
		}
		st, err := change(s, Write{Hash: st.Hash, Replaces: "CLAUDE.md"})
		if err != nil || st.File != FileName || st.Replaces != "" || !slices.Equal(st.Shadowed, []string{"CLAUDE.md"}) {
			t.Errorf("%s: after: %+v, %v", name, st, err)
		}
		// Said once.
		if _, err := s.SetTopic(TopicStack, "y", Write{Hash: st.Hash}); err != nil {
			t.Errorf("%s: the second text: %v", name, err)
		}
	}
}

func TestAddLine_AddsOneItem(t *testing.T) {
	s, st := openProject(t, nil)
	st, err := s.AddLine(TopicRules, " - Errors\n  are wrapped. ", Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	st, err = s.AddLine(TopicRules, "## Two", Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Doc.Text(TopicRules); got != "- Errors are wrapped.\n- ## Two" {
		t.Errorf("got %q", got)
	}
	for line, want := range map[string]error{" \n- ": ErrBadLine, "```sh": ErrBreaksTopics} {
		if err := unchanged(t, s, func() error { _, err := s.AddLine(TopicRules, line, Write{Hash: st.Hash}); return err }); !errors.Is(err, want) {
			t.Errorf("%q: %v", line, err)
		}
	}
	var over *OverLimitError
	if err := unchanged(t, s, func() error {
		_, err := s.AddLine(TopicRules, strings.Repeat("x", 1200), Write{Hash: st.Hash})
		return err
	}); !errors.As(err, &over) {
		t.Errorf("a full topic: %v", err)
	}
}

func TestRead_KnowsTheOldTemplates(t *testing.T) {
	for name, text := range map[string]string{"1": oldTemplate1, "2": oldTemplate2} {
		if !strings.Contains(text, languagesLine) {
			t.Fatalf("template %s has no line of languages", name)
		}
		for _, langs := range []string{"", " go", " go, typescript, c++"} {
			line := strings.Replace(strings.Replace(text, languagesField, "", 1), languagesLine, languagesLine+langs, 1)
			for _, text := range []string{line, strings.ReplaceAll(line, "\n", "\r\n")} {
				if _, st := openProject(t, map[string]string{FileName: text}); st.Kind != KindTemplate || st.File != FileName {
					t.Errorf("%s with %q: %s", name, langs, st.Kind)
				}
			}
			for _, edited := range []string{
				strings.Replace(line, "- Lint:", "- Lint: golangci-lint", 1), line + "\nMine.\n",
				strings.Replace(line, languagesLine+langs, languagesLine+" Go, but see the README first", 1),
			} {
				if _, st := openProject(t, map[string]string{FileName: edited}); st.Kind != KindHandwritten {
					t.Errorf("%s edited: %s", name, st.Kind)
				}
			}
		}
	}
}

func TestRead_WhatIsThere(t *testing.T) {
	root := t.TempDir()
	s := Open(root)
	check := func(kind Kind, file string, shadowed ...string) State {
		t.Helper()
		st, err := s.Read()
		if err != nil || st.Kind != kind || st.File != file || !slices.Equal(st.Shadowed, shadowed) {
			t.Errorf("got %+v, %v", st, err)
		}
		return st
	}
	if st := check(KindNone, ""); st.Hash != "" {
		t.Error("a hash of nothing")
	}
	writeFile(t, root, ".cursorrules", "x")
	writeFile(t, root, "AGENTS.md", " \n")
	writeFile(t, root, "CLAUDE.md", "## Stack\n\nGo")
	if st := check(KindFallback, "CLAUDE.md", ".cursorrules"); st.Hash == "" || st.Doc.Text(TopicStack) != "Go" {
		t.Errorf("%+v", st)
	}
	writeFile(t, root, FileName, "\n")
	check(KindFallback, "CLAUDE.md", ".cursorrules")
	writeFile(t, root, FileName, "mine")
	check(KindHandwritten, FileName, "CLAUDE.md", ".cursorrules")
	if _, err := os.Stat(filepath.Join(root, ".orchestra")); err == nil {
		t.Error("Read made a folder")
	}
}

// CLAUDE.md is often a link to the document, and is then no other file.
func TestRead_ALinkToTheDocumentIsNotShadowed(t *testing.T) {
	s, _ := openProject(t, nil)
	if err := os.Symlink(FileName, filepath.Join(s.root, "CLAUDE.md")); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	st, err := s.Read()
	if err != nil || st.File != "" || st.Replaces != "" {
		t.Fatalf("%+v, %v", st, err)
	}
	st, err = s.SetTopic(TopicAbout, "x", Write{Hash: st.Hash})
	if err != nil || len(st.Shadowed) != 0 {
		t.Errorf("%+v, %v", st, err)
	}
}

func TestStore_LinkOutOfTheProjectIsRefused(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "profile")
	text := string(blank("en").Bytes())
	if err := os.WriteFile(outside, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(t.TempDir())
	if err := os.Symlink(outside, filepath.Join(s.root, FileName)); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	if _, err := s.Adopt(AdoptRequest{Lang: "en"}); err == nil {
		t.Error("written through the link")
	}
	if err := setTopic(s, TopicAbout, "x", Write{}); err == nil {
		t.Error("a topic was written through the link")
	}
	if data, _ := os.ReadFile(outside); string(data) != text {
		t.Error("the file outside changed")
	}
}

func TestProtects_OnlyTheProjectsOwnDocument(t *testing.T) {
	s, _ := openProject(t, map[string]string{"pkg/ORCHESTRA.md": Marker + "\n"})
	for rel, want := range map[string]bool{
		"ORCHESTRA.md": true, "orchestra.MD": true, "./pkg/../ORCHESTRA.md": true, "ORCHESTRA.md.": true,
		".orchestra/doc_proposals.json": true, `.Orchestra\DOC_proposals.json`: true,
		"pkg/ORCHESTRA.md": false, "CLAUDE.md": false, "": false, ".orchestra/plan.json": false,
	} {
		if got := Protects(s.root, rel); got != want {
			t.Errorf("%q: %v", rel, got)
		}
	}
	writeFile(t, s.root, FileName, "by hand")
	if Protects(s.root, FileName) || !Protects(s.root, ".orchestra/doc_proposals.json") {
		t.Error("a file without the marker is a file like any other; the proposals never are")
	}
	if Protects(t.TempDir(), FileName) {
		t.Error("a document that is not there is protected")
	}
}

func TestSetTopic_ALinkInsideTheProjectStaysALink(t *testing.T) {
	s, _ := openProject(t, map[string]string{FileName: "", "docs/x.md": string(blank("en").Bytes())})
	link := s.path(FileName)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("docs", "x.md"), link); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	st, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !Protects(s.root, "docs/x.md") {
		t.Error("the document is not protected under its other name")
	}
	if err := setTopic(s, TopicAbout, "x", Write{Hash: st.Hash}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v", err)
	}
	if Parse([]byte(readFile(t, s.root, "docs/x.md"))).Text(TopicAbout) != "x" {
		t.Error("the file it leads to did not change")
	}
}

func TestSetTopic_ALoneCarriageReturnIsALineEnd(t *testing.T) {
	s, st := openProject(t, nil)
	for text, want := range map[string]string{"a\r": "a", "a\rb\r\r\nc": "a\nb\n\nc"} {
		var err error
		if st, err = s.SetTopic(TopicAbout, text, Write{Hash: st.Hash}); err != nil || st.Doc.Text(TopicAbout) != want {
			t.Fatalf("%q: %q, %v", text, st.Doc.Text(TopicAbout), err)
		}
	}
	if err := setTopic(s, TopicAbout, "a\r## Stack", Write{Hash: st.Hash}); !errors.Is(err, ErrBreaksTopics) {
		t.Errorf("a heading after it: %v", err)
	}
}

func TestAddRule_GoesWhereTheModelReads(t *testing.T) {
	doc := string(blank("en").Bytes())
	for name, tc := range map[string]struct {
		files      map[string]string
		other      string
		file, want string
	}{
		"nothing":                  {nil, "", FileName, "\n- one two\n"},
		"a file only memory knows": {map[string]string{"ORCHESTRA.local.md": "mine"}, "ORCHESTRA.local.md", "ORCHESTRA.local.md", "mine\n- one two\n"},
		"another agent's":          {map[string]string{"CLAUDE.md": "a\r\n"}, "", "CLAUDE.md", "a\r\n\r\n- one two\r\n"},
		"by hand":                  {map[string]string{FileName: "a\n", "CLAUDE.md": "b"}, "", FileName, "a\n\n- one two\n"},
		"an empty document":        {map[string]string{FileName: doc}, "", FileName, strings.Replace(doc, "## Code rules\n", "## Code rules\n\n- one two\n", 1)},
		"headings by hand beside":  {map[string]string{FileName: "# P\n\n## Code rules\n", "CLAUDE.md": "b"}, "CLAUDE.md", "CLAUDE.md", "b\n- one two\n"},
		"an empty document beside": {map[string]string{FileName: doc, "CLAUDE.md": "b"}, FileName, "CLAUDE.md", "b\n- one two\n"},
	} {
		s := Open(project(t, tc.files))
		if err := s.AddRule("- one\n  two", tc.other); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := readFile(t, s.root, tc.file); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
		if err := s.AddRule(" \n- ", tc.other); !errors.Is(err, ErrBadLine) {
			t.Errorf("%s: an empty line: %v", name, err)
		}
	}
	s := Open(t.TempDir())
	if err := s.AddRule("x", "../x.md"); err == nil {
		t.Error("written outside the project")
	}
}

// The state names the file the model reads: headings alone hide no other.
func TestRead_HeadingsAloneHideNothing(t *testing.T) {
	const own, rules = "# My project\n\n## About\n", "RULES"
	for name, tc := range map[string]struct {
		files          map[string]string
		file, replaces string
		shadowed       []string
	}{
		"handwritten":     {map[string]string{FileName: own, "CLAUDE.md": rules}, "CLAUDE.md", "CLAUDE.md", nil},
		"adopted":         {map[string]string{FileName: Marker + "\n" + own, "CLAUDE.md": rules}, "CLAUDE.md", "CLAUDE.md", nil},
		"another's":       {map[string]string{"AGENTS.md": "# Agents", "CLAUDE.md": rules}, "CLAUDE.md", "CLAUDE.md", nil},
		"nobody has text": {map[string]string{FileName: own, "CLAUDE.md": "# Claude"}, FileName, "", []string{"CLAUDE.md"}},
		"bare fallback":   {map[string]string{FileName: "## About\n", "CLAUDE.md": "## Stack\n"}, "", "", nil},
		"bare topics":     {map[string]string{FileName: "## About\n"}, "", "", nil},
	} {
		if _, st := openProject(t, tc.files); st.File != tc.file || st.Replaces != tc.replaces || !slices.Equal(st.Shadowed, tc.shadowed) {
			t.Errorf("%s: %+v", name, st)
		}
	}

	s, st := openProject(t, map[string]string{FileName: Marker + "\n" + own, "CLAUDE.md": rules})
	var asks *ReplacesError
	imports, before := openProject(t, map[string]string{FileName: Marker + "\n@import docs.md\n\n## About\n", "docs.md": "# Title", "CLAUDE.md": rules})
	if _, err := imports.SetTopic(TopicAbout, "A tool.", Write{Hash: before.Hash}); !errors.As(err, &asks) {
		t.Errorf("the first text beside an import of headings takes the place of CLAUDE.md unasked: %v", err)
	}
	asks = nil
	if _, err := s.SetTopic(TopicAbout, "A tool.", Write{Hash: st.Hash}); !errors.As(err, &asks) || asks.File != "CLAUDE.md" {
		t.Errorf("the first text takes the place of CLAUDE.md unasked: %v", err)
	}
}
