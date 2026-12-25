package backlog

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// samples are the files of testdata that can be edited, each also with CRLF, a
// byte order mark and no line break at the end.
func samples(t testing.TB) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, name := range []string{"plain", "rich", "bare", "log_only"} {
		b, err := os.ReadFile(filepath.Join("testdata", name+".md"))
		if err != nil {
			t.Fatal(err)
		}
		crlf := bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n"))
		out[name] = b
		out[name+"/crlf"] = crlf
		out[name+"/bom"] = append([]byte(utf8BOM), b...)
		out[name+"/no end"] = bytes.TrimRight(b, "\n")
		out[name+"/all"] = append([]byte(utf8BOM), bytes.TrimRight(crlf, "\r\n")...)
	}
	return out
}

func mustParse(t testing.TB, data []byte) Task {
	t.Helper()
	task, err := Parse("ORC-12.md", data)
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, data)
	}
	return task
}

func TestParse_ReadChangesNothing(t *testing.T) {
	for name, data := range samples(t) {
		if task := mustParse(t, data); task.Broken != "" {
			t.Errorf("%s: Broken = %q", name, task.Broken)
		}
		got, err := Apply(data, Edit{})
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: an empty edit changed the file (%v)", name, err)
		}
	}
}

func TestParse_Fields(t *testing.T) {
	all := samples(t)
	want := Task{
		ID: "ORC-12", State: StateTodo, Title: "Граф не видит перенесённую папку",
		Text:  "Папку перенесли в проект, а граф её не показывает до перезапуска.",
		Paths: []string{"internal/ckg"}, From: "person", Created: "2026-12-25",
		Items: []Item{{"Папка видна сразу после переноса", false}, {"Есть тест на этот случай", true}},
		Log:   []Entry{{Date: "2026-12-25", Who: WhoAgent, Text: "причина в наблюдателе, см. watch.go"}},
	}
	for _, v := range []string{"", "/crlf", "/bom", "/no end", "/all"} {
		data := all["plain"+v]
		want.Hash = fsutil.ComputeSHA256(data)
		if got := mustParse(t, data); !reflect.DeepEqual(got, want) {
			t.Errorf("plain%s:\n got %+v\nwant %+v", v, got, want)
		}
	}

	rich := Task{
		ID: "ORC-12", State: StateTodo, Title: "Two lines of a title",
		Text:  "First paragraph.  \nStill the first.\n\n### A heading of my own\n\n```md\n## Done when\n- [ ] not an item\n---\n```",
		Paths: []string{"internal/ckg", "ui/web"}, From: FromAgentOutside, Created: "2026-12-25",
		Items: []Item{{"The folder shows up as soon as it is moved", false}, {"There is a test", true}},
		Log: []Entry{
			{Date: "2026-12-24", Who: WhoPerson, Text: "asked for"},
			{Date: "2026-12-25", Who: WhoAgent, Text: "read an issue that says more", Outside: true},
		},
		Hash: fsutil.ComputeSHA256(all["rich"]),
	}
	if got := mustParse(t, all["rich"]); !reflect.DeepEqual(got, rich) {
		t.Errorf("rich:\n got %+v\nwant %+v", got, rich)
	}
	if got := mustParse(t, all["bare"]); got.State != StateInbox || got.Title != "" {
		t.Errorf("bare: %+v, want an inbox task without a title", got)
	}
}

func TestParse_ConflictIsReadOnly(t *testing.T) {
	header, err := os.ReadFile("testdata/conflict.md")
	if err != nil {
		t.Fatal(err)
	}
	plain := string(samples(t)["plain"])
	for name, c := range map[string]struct {
		data  string
		title string
		state State
	}{
		"in the header": {string(header), "Ours", StateTodo},
		"in the body": {strings.Replace(plain, "- [x] Есть тест на этот случай\n",
			"<<<<<<< HEAD\n- [x] Есть тест\n=======\n- [ ] Есть тест\n>>>>>>> other\n", 1), "Граф не видит перенесённую папку", StateTodo},
		"over the whole file": {"<<<<<<< HEAD\n" + plain + "=======\n" + strings.Replace(plain, "todo", "done", 1) + ">>>>>>> other\n", "Граф не видит перенесённую папку", StateTodo},
		"half resolved":       {plain + ">>>>>>> other\n", "Граф не видит перенесённую папку", StateTodo},
		"crlf":                {strings.ReplaceAll(string(header), "\n", "\r\n"), "Ours", StateTodo},
	} {
		got := mustParse(t, []byte(c.data))
		if got.Broken != BrokenConflict || got.Title != c.title || got.State != c.state || got.Hash == "" {
			t.Errorf("%s: %+v", name, got)
		}
		title := "x"
		if out, err := Apply([]byte(c.data), Edit{Title: &title}); !errors.Is(err, ErrReadOnly) || out != nil {
			t.Errorf("%s: Apply = %q, %v, want ErrReadOnly", name, out, err)
		}
	}
	// What only looks like a conflict is not one.
	for _, line := range []string{"=======", "<<<<<<<<< x", "> >>>>>>> x", "    <<<<<<< x"} {
		if got := mustParse(t, []byte(plain+line+"\n")); got.Broken != "" {
			t.Errorf("%q: Broken = %q", line, got.Broken)
		}
	}
}

func TestParse_ForeignFile(t *testing.T) {
	plain := string(samples(t)["plain"])
	for name, c := range map[string]struct{ file, data string }{
		"empty":                 {"ORC-12.md", ""},
		"no header":             {"ORC-12.md", "# ORC-12\n\nid: ORC-12\n"},
		"a header of a site":    {"ORC-12.md", "---\nlayout: post\ntitle: x\n---\ntext\n"},
		"another id":            {"ORC-13.md", plain},
		"not a task's name":     {"README.md", plain},
		"a header that is text": {"ORC-12.md", "---\njust words\n---\n"},
		"no end and no id":      {"ORC-12.md", "---\ntitle: x\n"},
		"bad yaml and no id":    {"ORC-12.md", "---\na: [\n---\nid: ORC-12\n"},
		"id below the header":   {"ORC-12.md", "---\ntitle: x\n---\nid: ORC-12\n"},
		"binary":                {"ORC-12.md", "\x00\xff\xfe\x01"},
		"only a rule":           {"ORC-12.md", "---"},
	} {
		if got, err := Parse(c.file, []byte(c.data)); !errors.Is(err, ErrForeign) {
			t.Errorf("%s: %+v, %v, want ErrForeign", name, got, err)
		}
	}
}

func TestParse_BrokenHeader(t *testing.T) {
	title := "x"
	for name, c := range map[string]struct{ file, data, broken string }{
		"bad yaml":        {"ORC-12.md", "---\nid: ORC-12\ntitle: [\n---\n", BrokenFrontMatter},
		"no end":          {"ORC-12.md", "---\nid: ORC-12\ntitle: x\n", BrokenFrontMatter},
		"unknown state":   {"ORC-12.md", "---\nid: ORC-12\nstate: doing\n---\n", BrokenFrontMatter},
		"a key twice":     {"ORC-12.md", "---\nid: ORC-12\ntitle: a\ntitle: b\n---\n", BrokenFrontMatter},
		"title is a list": {"ORC-12.md", "---\nid: ORC-12\ntitle: [a]\n---\n", BrokenFrontMatter},
		"small letters":   {"orc-12.md", "---\nid: orc-12\n---\n", BrokenID},
		"name in small":   {"orc-12.md", "---\nid: ORC-12\n---\n", BrokenID},
	} {
		got, err := Parse(c.file, []byte(c.data))
		if err != nil || got.Broken != c.broken || got.ID != "ORC-12" || got.State != StateInbox {
			t.Errorf("%s: %+v, %v, want Broken %q", name, got, err, c.broken)
		}
		if name == "name in small" {
			continue // Apply is not told the name; the store does not get as far
		}
		if _, err := Apply([]byte(c.data), Edit{Title: &title}); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: Apply: %v, want ErrReadOnly", name, err)
		}
	}
	big := "---\nid: ORC-12\n---\n" + strings.Repeat("x", MaxFile)
	if _, err := Parse("ORC-12.md", []byte(big)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file over the limit: %v", err)
	}
}

// What reorders or hides text is not shown; the file keeps it.
func TestParse_TextForShowing(t *testing.T) {
	data := []byte("---\nid: ORC-12\ntitle: \"a\\u202Eb\\u2066c\\e d\"\n---\none\x1b[2J\x00 \u202etwo\rthree\tfour\nfive\n")
	got := mustParse(t, data)
	if got.Title != "abc  d" {
		t.Errorf("title %q", got.Title)
	}
	if got.Text != "one\x1b[2J\x00 \u202etwo\rthree\tfour\nfive" {
		t.Errorf("Text is for editing and stays: %q", got.Text)
	}
	if shown := got.ShownText(); shown != "one [2J  two three\tfour\nfive" {
		t.Errorf("ShownText = %q", shown)
	}
}

func TestIDs(t *testing.T) {
	for id, want := range map[string]bool{
		"ORC-1": true, "ORC-999999": true, "A2-7": true, "ABCDEFGHIJ-1": true,
		"": false, "O-1": false, "ORC-0": false, "ORC-01": false, "ORC-1000000": false, "orc-1": false,
		"ORC-1\n": false, "1RC-1": false, "ABCDEFGHIJK-1": false, "../ORC-1": false, "ОРС-1": false,
	} {
		if got := ValidID(id); got != want {
			t.Errorf("ValidID(%q) = %v", id, got)
		}
	}
	for name, want := range map[string]bool{
		"ORC-1.md": true, "orc-1.MD": true, "Orc-12.md": true,
		"ORC-1.markdown": false, "ORC-1": false, "ORC-1.md.bak": false, "README.md": false, "worker.py": false,
		"oſc-1.md": false, "x/ORC-1.md": false,
	} {
		if got := IsTaskFileName(name); got != want {
			t.Errorf("IsTaskFileName(%q) = %v", name, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, data := range samples(f) {
		f.Add(data)
	}
	conflict, err := os.ReadFile("testdata/conflict.md")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(conflict)
	f.Add([]byte("---\nid: ORC-12\n? a\n: b\n<<: {title: x}\ntitle: &a t\nfrom: *a\n---\n~~~\n## Log\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		task, err := Parse("ORC-12.md", data)
		if err != nil {
			return
		}
		if out, err := Apply(data, Edit{}); task.Broken == "" && (err != nil || !bytes.Equal(out, data)) {
			t.Fatalf("an empty edit: %v", err)
		}
		// Whatever the file looks like, an edit is made whole or refused.
		title, text, state, paths := "a: 'title' #1", "Text\n\n- [ ] of it", StateDone, []string{"a, b", "[c]"}
		e := Edit{Title: &title, Text: &text, State: &state, Paths: &paths,
			AddItem: &ItemEdit{Text: "new"}, Log: &Entry{Date: "2026-12-25", Who: WhoAgent, Text: "done"}}
		out, err := Apply(data, e)
		if err != nil {
			return
		}
		got := mustParse(t, out)
		if got.Broken != "" || got.Title != title || got.Text != text || got.State != state || !reflect.DeepEqual(got.Paths, paths) ||
			len(got.Items) != len(task.Items)+1 || len(got.Log) != len(task.Log)+1 {
			t.Fatalf("after the edit: %+v\n%q", got, out)
		}
	})
}
