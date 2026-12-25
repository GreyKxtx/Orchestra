package projectdoc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An editor takes no lock: it saves between the store's read and its write.
// saves is how many times it does, each time with another text.
func editorSaves(t *testing.T, s *Store, name string, saves int, text func(i int) string) {
	t.Helper()
	i := 0
	s.beforeReplace = func() {
		if i == saves {
			return
		}
		i++
		if err := os.WriteFile(filepath.Join(s.root, name), []byte(text(i)), 0o644); err != nil {
			t.Error(err)
		}
	}
}

func TestAddRule_KeepsWhatAnEditorSavesMeanwhile(t *testing.T) {
	adopted := func(about string) string {
		return string(blank("en").With(TopicAbout, about).Bytes())
	}
	for name, tc := range map[string]struct {
		file, before string
		saved        func(i int) string
	}{
		"document": {FileName, adopted("Mine."), func(i int) string { return adopted(fmt.Sprintf("Saved %d.", i)) }},
		"by hand":  {FileName, "mine\n", func(i int) string { return fmt.Sprintf("Saved %d.\n", i) }},
		"another":  {"AGENTS.md", "theirs\n", func(i int) string { return fmt.Sprintf("Saved %d.\n", i) }},
		"no file":  {FileName, "", func(i int) string { return fmt.Sprintf("Saved %d.\n", i) }},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{tc.file: tc.before}
			if tc.before == "" {
				files = nil
			}
			s := Open(project(t, files))
			editorSaves(t, s, tc.file, 2, tc.saved)
			if err := s.AddRule("the rule", ""); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, s.root, tc.file)
			if !strings.Contains(got, "Saved 2.") || strings.Count(got, "- the rule") != 1 {
				t.Errorf("got\n%s", got)
			}

			// One that never stops is not waited for, and loses nothing.
			editorSaves(t, s, tc.file, -1, tc.saved)
			if err := s.AddRule("late", ""); !errors.Is(err, ErrStale) {
				t.Errorf("err = %v", err)
			}
			if got := readFile(t, s.root, tc.file); !strings.Contains(got, "Saved 5.") || strings.Contains(got, "late") {
				t.Errorf("got\n%s", got)
			}
			left, _ := filepath.Glob(filepath.Join(s.root, "*.tmp-*"))
			if len(left) > 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

// A change made for a text the person saw is not made for another.
func TestWrites_RefuseWhatAnEditorSavesMeanwhile(t *testing.T) {
	doc := string(blank("en").With(TopicAbout, "Mine.").Bytes())
	const saved = "Saved in an editor.\n"
	for name, tc := range map[string]struct {
		before string
		write  func(s *Store, st State) error
	}{
		"SetTopic": {doc, func(s *Store, st State) error {
			_, err := s.SetTopic(TopicAbout, "Other.", Write{Hash: st.Hash})
			return err
		}},
		"Adopt": {"By hand.\n", func(s *Store, st State) error {
			_, err := s.Adopt(AdoptRequest{From: FileName, Lang: "en", Hash: st.Hash})
			return err
		}},
		"Adopt with no file": {"", func(s *Store, _ State) error {
			_, err := s.Adopt(AdoptRequest{Lang: "en"})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{FileName: tc.before}
			if tc.before == "" {
				files = nil
			}
			s := Open(project(t, files))
			st, err := s.Read()
			if err != nil {
				t.Fatal(err)
			}
			editorSaves(t, s, FileName, 1, func(int) string { return saved })
			if err := tc.write(s, st); !errors.Is(err, ErrStale) {
				t.Errorf("err = %v", err)
			}
			if got := readFile(t, s.root, FileName); got != saved {
				t.Errorf("got\n%s", got)
			}
		})
	}
}
