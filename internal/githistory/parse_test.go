package githistory

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

// logged is a commit the way git log writes it: status and names in turn.
func logged(n int, subject string, changes ...string) string {
	s := fmt.Sprintf("commit\x00%040x\x00%040x\x00%d\x00%s\x00", n, n-1, 1_700_000_000+n, subject)
	if len(changes) > 0 {
		s += "\n" + strings.Join(changes, "\x00") + "\x00"
	}
	return s
}

func files(t *testing.T, log string) [][]string {
	t.Helper()
	h, err := Parse(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, c := range h.Commits {
		out = append(out, c.Files)
	}
	return out
}

func TestParse_NamesWithSpacesAndRussian(t *testing.T) {
	odd := []string{"a file.go", "папка/файл.go", "two\nlines", `"quoted".go`, "-rf", "commit", "\nM", "tab\there"}
	var changes []string
	for _, name := range odd {
		changes = append(changes, "M", name)
	}
	got := files(t, logged(2, "change", changes...)+logged(1, "first", "A", "commit"))
	want := [][]string{{"\nM", `"quoted".go`, "-rf", "a file.go", "commit", "tab\there", "two\nlines", "папка/файл.go"}, {"commit"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestParse_RenameKeepsTheHistory(t *testing.T) {
	got := files(t, logged(6, "edit", "M", "c")+
		logged(5, "again", "R090", "b", "c")+
		logged(4, "edit", "M", "b")+
		logged(3, "move", "R100", "a", "b", "M", "x")+
		logged(2, "edit", "M", "a")+
		logged(1, "first", "A", "a", "A", "x"))
	want := [][]string{{"c"}, {"c"}, {"c"}, {"c", "x"}, {"c"}, {"c", "x"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	// Two files that changed places, in one commit.
	got = files(t, logged(3, "swap", "R100", "a", "b", "R100", "b", "a")+logged(2, "edit", "M", "a")+logged(1, "edit", "M", "b"))
	if want := [][]string{{"a", "b"}, {"b"}, {"a"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("changed places: got %q, want %q", got, want)
	}

	// The name is taken again after the rename: the new file is another one.
	got = files(t, logged(3, "new", "A", "a")+logged(2, "move", "R100", "a", "b")+logged(1, "edit", "M", "a"))
	if want := [][]string{{"a"}, {"b"}, {"b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("a name taken again: got %q, want %q", got, want)
	}

	// Before the file was added its name was another file's.
	got = files(t, logged(5, "move", "R100", "a", "b")+logged(4, "new", "A", "a")+logged(3, "gone", "D", "a")+
		logged(2, "move", "R100", "x", "y")+logged(1, "edit", "M", "a", "M", "x"))
	if want := [][]string{{"b"}, {"b"}, {"a"}, {"y"}, {"a", "y"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("a name of two files: got %q, want %q", got, want)
	}

	// A copy has a history of its own.
	got = files(t, logged(2, "copy", "C100", "a", "b")+logged(1, "edit", "M", "a"))
	if want := [][]string{{"b"}, {"a"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("a copy: got %q, want %q", got, want)
	}
}

func TestParse_WhatIsAFix(t *testing.T) {
	for line, want := range map[string]bool{
		"fix: the door":              true,
		"Fix(api): the door":         true,
		"Fixed a race":               true,
		"FIXES the build":            true,
		"bugfix/door":                true,
		"Hotfix for the door":        true,
		"Исправлена дверь":           true,
		"исправил":                   true,
		"Починка двери":              true,
		"Close the door (Fixes #12)": true,
		"Fixtures for the tests":     false,
		"fixup! Add a door":          false,
		"Fixed-point numbers":        true, // the word alone does not tell
		"Add a fix":                  false,
		"Prefix the names":           false,
		"prefixes #1 and #2":         false,
		"Add a door":                 false,
		"Revert \"fix: the door\"":   false,
		"":                           false,
		"\xff\xfe":                   false,
	} {
		h, err := Parse(strings.NewReader(logged(1, line, "M", "a")))
		if err != nil || len(h.Commits) != 1 {
			t.Fatalf("%q: %v", line, err)
		}
		if h.Commits[0].Fix != want {
			t.Errorf("%q: Fix is %v", line, !want)
		}
	}
}

func TestParse_BrokenIsAnError(t *testing.T) {
	good := logged(2, "x", "M", "a") + logged(1, "y", "R100", "a", "b")
	for name, log := range map[string]string{
		"other text":        "commit 1234\nAuthor: x\n",
		"cut in a name":     good[:len(good)-1],
		"cut before a name": good[:len(good)-4],
		"no such status":    logged(1, "x", "Q", "a"),
		"no name":           logged(1, "x", "M", ""),
		"no hash":           "commit\x00zz\x00\x001\x00x\x00",
		"no time":           strings.Replace(good, "1700000001", "yesterday", 1),
	} {
		if h, err := Parse(strings.NewReader(log)); err == nil {
			t.Errorf("%s: read as %d commits", name, len(h.Commits))
		}
	}
	h, err := Parse(strings.NewReader(""))
	if err != nil || h == nil || len(h.Commits) != 0 || h.Cut {
		t.Errorf("nothing: %+v, %v", h, err)
	}
}

// commits is an endless history.
type commits struct {
	n    int
	rest string
	each func(n int) string
}

func (c *commits) Read(p []byte) (int, error) {
	if c.rest == "" {
		c.n++
		c.rest = c.each(c.n)
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

func TestParse_WithoutEndIsCut(t *testing.T) {
	long := strings.Repeat("long", 1<<20)
	for name, each := range map[string]func(int) string{
		"many commits":    func(n int) string { return logged(n, "x", "M", "a") },
		"many names":      func(n int) string { return logged(n, "x", strings.Split(strings.Repeat("M a ", 999)+"M a", " ")...) },
		"long first line": func(n int) string { return logged(n, long, "M", "a") },
	} {
		h, err := Parse(&commits{each: each})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !h.Cut || h.Why == "" || len(h.Commits) == 0 {
			t.Errorf("%s: %d commits, cut %v %q", name, len(h.Commits), h.Cut, h.Why)
		}
	}
	// A name without an end is no name.
	h, err := Parse(&commits{rest: strings.TrimSuffix(logged(1, "x", "M", "a"), "a\x00"), each: func(int) string { return long }})
	if err != nil || !h.Cut || len(h.Commits) != 0 {
		t.Errorf("a name without an end: %+v, %v", h, err)
	}
}

func TestParse_ReadErrorIsSaid(t *testing.T) {
	broken := errors.New("broken")
	_, err := Parse(io.MultiReader(strings.NewReader(logged(1, "x", "M", "a")), failing{broken}))
	if !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

func FuzzParse(f *testing.F) {
	f.Add(logged(2, "fix", "R100", "a", "b") + logged(1, "x", "M", "a"))
	f.Add("commit\x00\x00")
	f.Fuzz(func(t *testing.T, log string) {
		h, err := Parse(strings.NewReader(log))
		if (h == nil) == (err == nil) {
			t.Errorf("history %v, error %v", h, err)
		}
		if err != nil {
			return
		}
		for _, c := range h.Commits {
			for i, name := range c.Files {
				if name == "" || i > 0 && c.Files[i-1] >= name {
					t.Errorf("files %q", c.Files)
				}
			}
		}
	})
}
