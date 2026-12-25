package memory

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

func memoryStore(t *testing.T, content string) (*Store, string) {
	t.Helper()
	setHome(t, t.TempDir())
	root := t.TempDir()
	path := filepath.Join(root, ".orchestra", "memory", "agent.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return concurrentStore(root), root
}

func entriesOf(t *testing.T, s *Store, scope string) []Entry {
	t.Helper()
	out, err := s.Entries(scope)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func texts(entries []Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Text)
	}
	return out
}

func forget(t *testing.T, s *Store, text string) {
	t.Helper()
	for _, e := range entriesOf(t, s, "project") {
		if e.Text == text {
			if err := s.Forget("project", e.ID); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no entry %q", text)
}

func TestEntries_NewestFirstWithTypeAndDate(t *testing.T) {
	// The second was restated in its place: the file's order is not the age.
	s, _ := memoryStore(t, "\n---\n* by hand\n* two lines\n"+
		"\n---\n*2026-09-03T10:00:00Z* (by task_1, run r) [feedback]\n\n[pin] use tabs\n"+
		"\n---\n*2026-09-01T10:00:00Z* [user]\n\nolder\n\nsecond paragraph\n"+
		"\n---\n*2026-09-02T10:00:00Z* [project]\n\nmiddle\n")
	at := func(day int) time.Time { return time.Date(2026, 9, day, 10, 0, 0, 0, time.UTC) }
	want := []Entry{
		{Type: TypeFeedback, Text: "[pin] use tabs", At: at(3), Pinned: true},
		{Type: TypeProject, Text: "middle", At: at(2)},
		{Type: TypeUser, Text: "older\n\nsecond paragraph", At: at(1)},
		{Type: TypeProject, Text: "* by hand\n* two lines"},
	}
	got := entriesOf(t, s, "project")
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		g := got[i]
		if len(g.ID) != 12 || g.Scope != "project" {
			t.Errorf("%d: id %q, scope %q", i, g.ID, g.Scope)
		}
		g.ID, g.Scope = "", ""
		if g != w {
			t.Errorf("%d: got %+v, want %+v", i, g, w)
		}
	}
}

func TestEntries_GlobalIsTheUsersOwn(t *testing.T) {
	s, _ := memoryStore(t, "")
	if got := entriesOf(t, s, "global"); len(got) != 0 {
		t.Fatalf("no file yet: %+v", got)
	}
	cfg := DefaultConfig()
	writer := NewStore(t.TempDir(), "", cfg)
	for _, text := range []string{"prefers tabs", "prefers tests first"} {
		if _, err := writer.AppendEntry("global", TypeUser, text); err != nil {
			t.Fatal(err)
		}
	}
	// s has global memory switched off: what is kept can still be seen and
	// forgotten.
	got := entriesOf(t, s, "global")
	if len(got) != 2 || got[0].Scope != "global" {
		t.Fatalf("got %+v", got)
	}
	if err := s.Forget("global", got[0].ID); err != nil {
		t.Fatal(err)
	}
	if left := entriesOf(t, s, "global"); len(left) != 1 || left[0] != got[1] {
		t.Errorf("left %+v, want %+v", left, got[1])
	}
}

func TestEntries_UnknownScopeIsAnError(t *testing.T) {
	s, _ := memoryStore(t, "\n---\none\n")
	for _, scope := range []string{"", "session", "repo", "../x"} {
		if _, err := s.Entries(scope); err == nil {
			t.Errorf("Entries(%q) gave no error", scope)
		}
		if err := s.Forget(scope, "x"); err == nil || errors.Is(err, ErrNoEntry) {
			t.Errorf("Forget(%q): %v", scope, err)
		}
	}
}

func TestForget_LeavesTheOthersByteForByte(t *testing.T) {
	const (
		first  = "\n---\n*2026-09-01T10:00:00Z* [project]\n\nfirst  \n\n\n"
		second = "\n---\n  second, by hand\n"
		third  = "\n---\n\n\n\tthird\t\n\n"
		twin   = "\n---\ntwin\n"
	)
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for name, tc := range map[string]struct{ before, text, after string }{
		"first":                                  {first + second + third, "first", second + third},
		"middle":                                 {first + second + third, "second, by hand", first + third},
		"last":                                   {first + second + third, "third", first + second},
		"only":                                   {second, "second, by hand", ""},
		"one of two the same":                    {twin + second + twin, "twin", twin + second},
		"no mark at the start":                   {"loose\n" + second + third, "loose", second + third},
		"before a loose start":                   {"loose\n" + second, "second, by hand", "loose\n"},
		"Windows line ends, first":               {crlf(first + second + third), "first", crlf(second + third)},
		"Windows line ends, middle":              {crlf(first + second + third), "second, by hand", crlf(first + third)},
		"Windows line ends, last":                {crlf(first + second + third), "third", crlf(first + second)},
		"Windows line ends, no blank line first": {"---\r\none\r\n---\r\ntwo\r\n", "one", "\r\n---\r\ntwo\r\n"},
		"mixed line ends":                        {crlf(first) + second + crlf(third), "second, by hand", crlf(first + third)},
		"mixed within a mark":                    {"\n---\none\r\n---\ntwo\n---\r\nthree\r\n", "two", "\n---\none\n---\r\nthree\r\n"},
		"empty between":                          {first + "\n---\n" + "\n---\n" + second[5:], "first", "\n---\n" + "\n---\n" + second[5:]},
	} {
		t.Run(name, func(t *testing.T) {
			s, root := memoryStore(t, tc.before)
			before := entriesOf(t, s, "project")
			forget(t, s, tc.text)
			got := agentMD(t, root)
			if got != tc.after {
				t.Errorf("got  %q\nwant %q", got, tc.after)
			}
			var want []string
			gone := false
			for _, e := range before {
				if !gone && e.Text == tc.text {
					gone = true
					continue
				}
				want = append(want, e.ID)
			}
			var left []string
			for _, e := range entriesOf(t, s, "project") {
				left = append(left, e.ID)
			}
			if strings.Join(left, " ") != strings.Join(want, " ") {
				t.Errorf("left %v, want %v", left, want)
			}
			// What is written next is an entry of its own.
			if _, err := s.AppendEntry("project", TypeProject, "written afterwards"); err != nil {
				t.Fatal(err)
			}
			if after := entriesOf(t, s, "project"); len(after) != len(want)+1 || after[0].Text != "written afterwards" {
				t.Errorf("after the next write: %+v", after)
			}
		})
	}
}

// A person forgets what they were shown, so all that goes is shown.
func TestEntries_TextOnTheDateLineIsShown(t *testing.T) {
	for entry, want := range map[string]string{
		"*2026-09-01T10:00:00Z* deploys go to staging\nsecond line":       "*2026-09-01T10:00:00Z* deploys go to staging\nsecond line",
		"*2026-09-01T10:00:00Z* [project] deploys\n\nsecond line":         "*2026-09-01T10:00:00Z* [project] deploys\n\nsecond line",
		"*2026-09-01T10:00:00Z* [staging]\n\nsecond line":                 "*2026-09-01T10:00:00Z* [staging]\n\nsecond line",
		"*2026-09-01T10:00:00Z*\n\nonly a date":                           "only a date",
		"*2026-09-01T10:00:00Z* (by task_1, run r) [user]\r\n\r\nwritten": "written",
	} {
		s, _ := memoryStore(t, "\n---\n"+entry+"\n")
		got := entriesOf(t, s, "project")
		wantType := TypeProject
		if strings.Contains(entry, "[user]\r") {
			wantType = TypeUser
		}
		if len(got) != 1 || got[0].Text != want || got[0].At.IsZero() || got[0].Type != wantType {
			t.Errorf("%q: got %+v", entry, got)
		}
	}
}

func TestForget_AFileSavedMeanwhileIsKept(t *testing.T) {
	const content = "\n---\none\n\n---\ntwo\n"
	s, root := memoryStore(t, content)
	path := filepath.Join(root, ".orchestra", "memory", "agent.md")
	const saved = content + "\n---\nsaved in an editor\n"
	s.beforeReplace = func() {
		if err := os.WriteFile(path, []byte(saved), 0o644); err != nil {
			t.Error(err)
		}
	}
	id := entriesOf(t, s, "project")[0].ID
	if err := s.Forget("project", id); !errors.Is(err, ErrStale) {
		t.Errorf("Forget: %v", err)
	}
	if got := agentMD(t, root); got != saved {
		t.Errorf("the file is %q", got)
	}
	if left, _ := filepath.Glob(path + ".tmp*"); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	s.beforeReplace = nil
	if err := s.Forget("project", id); err != nil {
		t.Errorf("asked again: %v", err)
	}
}

func TestForget_UnknownIDChangesNothing(t *testing.T) {
	const content = "\n---\none\n\n---\ntwo\n"
	s, root := memoryStore(t, content)
	for _, id := range []string{"", "0123456789ab", entriesOf(t, s, "project")[0].ID[:6]} {
		if err := s.Forget("project", id); !errors.Is(err, ErrNoEntry) {
			t.Errorf("Forget(%q): %v", id, err)
		}
	}
	if got := agentMD(t, root); got != content {
		t.Errorf("the file changed: %q", got)
	}
	empty := t.TempDir()
	if err := concurrentStore(empty).Forget("project", "0123456789ab"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("no file: %v", err)
	}
	if left, _ := os.ReadDir(empty); len(left) != 0 {
		t.Errorf("made something in a project without memory: %v", left)
	}
}

func TestForget_AndAppendTogether(t *testing.T) {
	s, root := memoryStore(t, "")
	for i := range 5 {
		if _, err := s.AppendEntry("project", TypeProject, seedFact(i)); err != nil {
			t.Fatal(err)
		}
	}
	gone := entriesOf(t, s, "project")
	var wg sync.WaitGroup
	for _, e := range gone {
		wg.Go(func() {
			if err := concurrentStore(root).Forget("project", e.ID); err != nil {
				t.Error(err)
			}
		})
	}
	for i := range 20 {
		wg.Go(func() {
			if _, err := concurrentStore(root).AppendEntry("project", TypeProject, newFact(i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got := "\n" + strings.Join(texts(entriesOf(t, s, "project")), "\n") + "\n"
	for i := range 20 {
		if strings.Count(got, "\n"+newFact(i)+"\n") != 1 {
			t.Errorf("fact %d is lost", i)
		}
	}
	for _, e := range gone {
		if strings.Contains(got, e.Text) {
			t.Errorf("%q came back", e.Text)
		}
	}
}

func TestEntries_LinkOutOfTheProjectIsNotRead(t *testing.T) {
	outside := t.TempDir()
	const secret = "\n---\nsecret of another folder\n"
	target := filepath.Join(outside, "agent.md")
	if err := os.WriteFile(target, []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, outside, filepath.Join(root, ".orchestra", "memory"))
	s := concurrentStore(root)
	got, err := s.Entries("project")
	if len(got) != 0 || !errors.Is(err, fsutil.ErrOutsideWorkspace) {
		t.Errorf("%+v, %v", got, err)
	}
	id := entryID("secret of another folder")
	if err := s.Forget("project", id); !errors.Is(err, fsutil.ErrOutsideWorkspace) {
		t.Errorf("Forget: %v", err)
	}
	if data, _ := os.ReadFile(target); string(data) != secret {
		t.Errorf("the other folder's file is %q", data)
	}
	if left, _ := os.ReadDir(outside); len(left) != 1 {
		t.Errorf("written outside: %v", left)
	}
}

func TestForget_IsGoneFromTheNextInject(t *testing.T) {
	s, _ := memoryStore(t, "")
	for _, text := range []string{"deploys go through staging", "tests need a database"} {
		if _, err := s.AppendEntry("project", TypeProject, text); err != nil {
			t.Fatal(err)
		}
	}
	forget(t, s, "deploys go through staging")
	block := s.Inject(0).Block
	if strings.Contains(block, "staging") || !strings.Contains(block, "tests need a database") {
		t.Errorf("block:\n%s", block)
	}
}
