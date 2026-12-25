package projectdoc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

func hash(text string) string { return fsutil.ComputeSHA256([]byte(text)) }

func TestAdopt_SaysWhatStopsBeingRead(t *testing.T) {
	const theirs = "# Guide\n\nBe kind.\n\n## Commands\n\n- Tests: `go test ./...`\n\n## Release\n\nBy hand.\n"
	root := project(t, map[string]string{"CLAUDE.md": theirs, "go.mod": goMod})
	s := Open(root)
	r := AdoptRequest{From: "CLAUDE.md", Lang: "ru", Hash: hash(theirs)}
	p, err := s.PreviewAdopt(r)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Shadows, []string{"CLAUDE.md"}) || !slices.Equal(p.Moved, []string{"Guide", "Release"}) || p.Before != theirs {
		t.Errorf("%+v", p)
	}
	st, err := s.Adopt(r)
	if err != nil {
		t.Fatal(err)
	}
	if st.Kind != KindAdopted || st.File != FileName || !slices.Equal(st.Shadowed, []string{"CLAUDE.md"}) {
		t.Errorf("%+v", st)
	}
	if readFile(t, root, "CLAUDE.md") != theirs || readFile(t, root, FileName) != p.After {
		t.Error("the source changed, or the preview showed another text")
	}
	if !strings.Contains(p.After, "## About") || st.Doc.Text(TopicStack) != "" {
		t.Errorf("its headings are English and nothing is filled in:\n%s", p.After)
	}
}

func TestAdopt_AnEmptyDocumentLeavesTheOtherFileRead(t *testing.T) {
	root := project(t, map[string]string{"CLAUDE.md": "Theirs.", "go.mod": goMod})
	s := Open(root)
	p, err := s.PreviewAdopt(AdoptRequest{Lang: "en"})
	if err != nil || len(p.Shadows) != 0 || p.Before != "" {
		t.Errorf("%+v, %v", p, err)
	}
	st, err := s.Adopt(AdoptRequest{Lang: "en"})
	if err != nil || st.File != "CLAUDE.md" || st.Replaces != "CLAUDE.md" || !st.Doc.Empty() {
		t.Fatalf("%+v, %v", st, err)
	}
	r := AdoptRequest{From: "CLAUDE.md", Lang: "en", Hash: st.Hash}
	if err := unchanged(t, s, func() error { _, err := s.Adopt(r); return err }); !errors.Is(err, ErrStale) {
		t.Errorf("the hash of another file was taken: %v", err)
	}
	// The preview asks for no hash and gives the one to adopt with.
	if p, err = s.PreviewAdopt(r); err != nil || p.Hash != hash("Theirs.") {
		t.Fatalf("%+v, %v", p, err)
	}
	r.Hash = p.Hash
	st, err = s.Adopt(r)
	if err != nil || st.File != FileName || st.Doc.Rest() != "Theirs." {
		t.Errorf("%+v, %v", st, err)
	}
}

func TestAdopt_NothingAndTheOldTemplateGiveANewDocument(t *testing.T) {
	template := strings.Replace(oldTemplate2, languagesField, " go", 1)
	for name, tc := range map[string]struct {
		files map[string]string
		r     AdoptRequest
	}{
		"nothing":            {map[string]string{}, AdoptRequest{Lang: "ru"}},
		"template":           {map[string]string{FileName: template}, AdoptRequest{From: FileName, Lang: "ru", Hash: hash(template)}},
		"template, by empty": {map[string]string{FileName: template}, AdoptRequest{Lang: "ru", Hash: hash(template)}},
	} {
		tc.files["go.mod"] = goMod
		root := project(t, tc.files)
		st, err := Open(root).Adopt(tc.r)
		if err != nil || string(st.Doc.Bytes()) != string(New(root, "ru").Bytes()) || st.Doc.Text(TopicStack) != "- Go 1.26.0" {
			t.Errorf("%s: %v\n%s", name, err, st.Doc.Bytes())
		}
	}
}

func TestAdopt_UnclosedFenceIsRefused(t *testing.T) {
	const text = "# Guide\n\n```sh\nls\n```\n\n```sh\n## Stack\n"
	s, st := openProject(t, map[string]string{FileName: text})
	err := unchanged(t, s, func() error {
		_, err := s.Adopt(AdoptRequest{From: FileName, Lang: "en", Hash: st.Hash})
		return err
	})
	if !errors.Is(err, ErrBreaksTopics) || !strings.Contains(err.Error(), "line 7") {
		t.Errorf("%v", err)
	}
}

func TestAdopt_KeepsHandwrittenTextByteForByte(t *testing.T) {
	for name, data := range examples(t) {
		if isBlank(data) || isOldTemplate(data) {
			continue
		}
		s, st := openProject(t, map[string]string{FileName: string(data)})
		if _, err := s.Adopt(AdoptRequest{From: FileName, Lang: "en", Hash: st.Hash}); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := readFile(t, s.root, FileName)
		after, before := Parse([]byte(got)), Parse(data)
		for _, topic := range Topics {
			if !after.Has(topic.ID) || after.Text(topic.ID) != before.Text(topic.ID) {
				t.Errorf("%s: %s", name, topic.ID)
			}
		}
		// Every old part is there in its order: lines were only added.
		rest := got
		for _, p := range append([]part{{body: before.bom}}, before.parts...) {
			i := strings.Index(rest, p.raw())
			if i < 0 {
				t.Errorf("%s: lost %q in\n%s", name, p.raw(), got)
				break
			}
			rest = rest[i+len(p.raw()):]
		}
		if !after.Adopted() || strings.Count(got, Marker) != 1 {
			t.Errorf("%s: the marker:\n%s", name, got)
		}
		if before.eol() == "\r\n" && strings.Count(got, "\n") != strings.Count(got, "\r\n") {
			t.Errorf("%s: mixed line ends", name)
		}
	}
}

func TestAdopt_ATopicOverItsLimitStays(t *testing.T) {
	long := "## About\n\n" + strings.Repeat("x", 1000) + "\n"
	s, st := openProject(t, map[string]string{FileName: long})
	st, err := s.Adopt(AdoptRequest{From: FileName, Lang: "en", Hash: st.Hash})
	if err != nil || len(st.Doc.Text(TopicAbout)) != 1000 {
		t.Fatalf("%v", err)
	}
	// It does not hold up the others.
	if _, err := s.SetTopic(TopicStack, "Go", Write{Hash: st.Hash}); err != nil {
		t.Error(err)
	}
}

func TestAdopt_PreviewWritesNothing(t *testing.T) {
	root := project(t, map[string]string{"CLAUDE.md": "x"})
	if _, err := Open(root).PreviewAdopt(AdoptRequest{From: "CLAUDE.md", Hash: hash("x")}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Errorf("%v, %v", entries, err)
	}
}

func TestAdopt_StaleSourceIsRefused(t *testing.T) {
	root := project(t, map[string]string{"CLAUDE.md": "new"})
	s := Open(root)
	for _, r := range []AdoptRequest{
		{From: "CLAUDE.md", Hash: hash("old")}, {From: "CLAUDE.md"}, {From: "AGENTS.md", Hash: hash("new")},
		{From: FileName}, {Hash: hash("new")},
	} {
		if _, err := s.Adopt(r); !errors.Is(err, ErrStale) {
			t.Errorf("%+v: %v", r, err)
		}
	}
	for _, from := range []string{"README.md", "../CLAUDE.md", "claude.md"} {
		if _, err := s.Adopt(AdoptRequest{From: from, Hash: hash("new")}); err == nil {
			t.Errorf("made from %s", from)
		}
	}
	if _, err := os.Stat(filepath.Join(root, FileName)); err == nil {
		t.Error("a refusal wrote the file")
	}
	// Somebody wrote ORCHESTRA.md since the preview.
	writeFile(t, root, FileName, "mine")
	for _, r := range []AdoptRequest{{From: "CLAUDE.md", Hash: hash("new")}, {Hash: hash("mine")}} {
		if err := unchanged(t, s, func() error { _, err := s.Adopt(r); return err }); !errors.Is(err, ErrHasText) {
			t.Errorf("%+v: %v", r, err)
		}
	}
}

func TestAdopt_ASourceChangedSinceThePreviewIsRefused(t *testing.T) {
	s, _ := openProject(t, map[string]string{"CLAUDE.md": "seen"})
	r := AdoptRequest{From: "CLAUDE.md", Lang: "en"}
	p, err := s.PreviewAdopt(r)
	if err != nil || !strings.Contains(p.After, "seen") {
		t.Fatalf("%+v, %v", p, err)
	}
	writeFile(t, s.root, "CLAUDE.md", "never seen")
	st, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{p.Hash, st.Hash, ""} {
		r.Hash = h
		if err := unchanged(t, s, func() error { _, err := s.Adopt(r); return err }); !errors.Is(err, ErrStale) {
			t.Errorf("%q: %v", h, err)
		}
	}
}

func TestAdopt_KeepsTheTemplatesLanguages(t *testing.T) {
	// 450 letters: "- " and 64 names of five with ", " between them.
	var many []string
	for i := range 100 {
		many = append(many, fmt.Sprintf("l%04d", i))
	}
	for name, tc := range map[string]struct {
		langs string
		files map[string]string
		want  string
	}{
		"no build file":               {"java, ruby", nil, "- java, ruby"},
		"one is found":                {"go, typescript", map[string]string{"go.mod": goMod, "web/app.ts": "x"}, "- typescript\n- Go 1.26.0"},
		"all are found":               {"go", map[string]string{"go.mod": goMod}, "- Go 1.26.0"},
		"more than there is room for": {strings.Join(many, ", "), nil, "- " + strings.Join(many[:64], ", ")},
	} {
		text := strings.Replace(oldTemplate2, languagesField, " "+tc.langs, 1)
		files := map[string]string{FileName: text}
		for f, body := range tc.files {
			files[f] = body
		}
		for _, from := range []string{"", FileName} {
			st, err := Open(project(t, files)).Adopt(AdoptRequest{From: from, Lang: "en", Hash: hash(text)})
			if err != nil || st.Doc.Text(TopicStack) != tc.want {
				t.Errorf("%s: %q, %v", name, st.Doc.Text(TopicStack), err)
			}
		}
	}
}

func TestPreviewAdopt_RefusesWhatAdoptCannotWrite(t *testing.T) {
	s := Open(t.TempDir())
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), filepath.Join(s.root, FileName)); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	if _, err := s.PreviewAdopt(AdoptRequest{Lang: "en"}); err == nil {
		t.Error("shows a document that cannot be written")
	}
}

func FuzzAdoptText(f *testing.F) {
	for _, data := range examples(f) {
		f.Add(data)
	}
	for _, s := range []string{"0\r", "a\r\r\n## Stack\r", "x\r## About\n\ry", "- ```\r\n  x\r\n\r\n## Stack\r\nGo"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := adoptText(source{name: FileName, data: data}, "en")
		if err != nil {
			if openFence(string(data)).mark == "" {
				t.Fatalf("%q is refused: %v", data, err)
			}
			return
		}
		rest := string(d.Bytes())
		for _, p := range Parse(data).parts {
			i := strings.Index(rest, p.raw())
			if i < 0 {
				t.Fatalf("%q lost %q: %q", data, p.raw(), d.Bytes())
			}
			rest = rest[i+len(p.raw()):]
		}
		for _, topic := range Topics {
			if !d.Has(topic.ID) {
				t.Fatalf("%q: no %s", data, topic.ID)
			}
		}
	})
}
