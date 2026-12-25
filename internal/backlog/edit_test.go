package backlog

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func setToday(t *testing.T, date string) {
	t.Helper()
	old := now
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		t.Fatal(err)
	}
	now = func() time.Time { return day }
	t.Cleanup(func() { now = old })
}

// lineDiff is how the lines of b differ from those of a: what is gone and what
// is new, with everything common to both ends left out. Line ends are lines'
// own, except that the last line of a file may gain one when others follow it.
func lineDiff(a, b []byte) (gone, added []string) {
	x, y := splitLines(string(a)), splitLines(string(b))
	same := func(p, q line) bool { return p.text == q.text && (p.eol == q.eol || p.eol == "" || q.eol == "") }
	for len(x) > 0 && len(y) > 0 && same(x[0], y[0]) {
		x, y = x[1:], y[1:]
	}
	for len(x) > 0 && len(y) > 0 && same(x[len(x)-1], y[len(y)-1]) {
		x, y = x[:len(x)-1], y[:len(y)-1]
	}
	for _, l := range x {
		gone = append(gone, l.text)
	}
	for _, l := range y {
		added = append(added, l.text)
	}
	return gone, added
}

func TestApply_TouchesOnlyItsLines(t *testing.T) {
	setToday(t, "2026-12-27")
	type diff struct{ gone, added []string }
	entry := &Entry{Who: WhoAgent, Text: "found it", Outside: true}
	for _, c := range []struct {
		name string
		edit Edit
		want map[string]diff
	}{
		{"title", Edit{Title: ptr("New: one #2")}, map[string]diff{
			"plain":    {[]string{"title: Граф не видит перенесённую папку"}, []string{"title: 'New: one #2'"}},
			"rich":     {[]string{"title: >", "  Two lines", "  of a title"}, []string{"title: 'New: one #2'"}},
			"bare":     {nil, []string{"title: 'New: one #2'"}},
			"log_only": {[]string{`title: 'It''s "closed": yes'`}, []string{"title: 'New: one #2'"}},
		}},
		{"paths", Edit{Paths: ptr([]string{"a/b.go", "c, d"})}, map[string]diff{
			"plain":    {[]string{"paths: [internal/ckg]"}, []string{"paths: [a/b.go, 'c, d']"}},
			"rich":     {[]string{"paths:", "  - internal/ckg   # the graph", "  - ui/web"}, []string{"paths: [a/b.go, 'c, d']"}},
			"bare":     {nil, []string{"paths: [a/b.go, 'c, d']"}},
			"log_only": {nil, []string{"paths: [a/b.go, 'c, d']"}},
		}},
		{"text", Edit{Text: ptr("One.\r\n\r\nTwo.\n")}, map[string]diff{
			"plain": {[]string{"Папку перенесли в проект, а граф её не показывает до перезапуска."}, []string{"One.", "", "Two."}},
			"rich": {[]string{"First paragraph.  ", "Still the first.", "", "### A heading of my own", "", "```md", "## Done when", "- [ ] not an item", "---", "```"},
				[]string{"One.", "", "Two."}},
			"bare":     {nil, []string{"One.", "", "Two."}},
			"log_only": {nil, []string{"One.", "", "Two.", ""}},
		}},
		{"text away", Edit{Text: ptr("")}, map[string]diff{
			"plain": {[]string{"Папку перенесли в проект, а граф её не показывает до перезапуска."}, nil},
			"bare":  {nil, nil},
		}},
		{"add an item", Edit{AddItem: &ItemEdit{Text: "Third"}}, map[string]diff{
			"plain":    {nil, []string{"- [ ] Third"}},
			"rich":     {nil, []string{"- [ ] Third"}},
			"bare":     {nil, []string{"", "## Done when", "- [ ] Third"}},
			"log_only": {nil, []string{"", "## Done when", "- [ ] Third"}},
		}},
		{"log", Edit{Log: entry}, map[string]diff{
			"plain":    {nil, []string{"- 2026-12-27 агент (чужой текст): found it"}},
			"rich":     {nil, []string{"- 2026-12-27 agent (outside text): found it"}},
			"bare":     {nil, []string{"", "## Log", "- 2026-12-27 agent (outside text): found it"}},
			"log_only": {nil, []string{"- 2026-12-27 agent (outside text): found it"}},
		}},
		{"tick", Edit{Tick: &TickEdit{0, "Папка видна сразу после переноса", true}}, map[string]diff{
			"plain": {[]string{"- [ ] Папка видна сразу после переноса"}, []string{"- [x] Папка видна сразу после переноса"}},
		}},
		{"tick of a wrapped item", Edit{Tick: &TickEdit{0, "The folder shows up as soon as it is moved", true}}, map[string]diff{
			"rich": {[]string{"- [ ] The folder shows up"}, []string{"- [x] The folder shows up"}},
		}},
		{"tick off", Edit{Tick: &TickEdit{1, "There is a test", false}}, map[string]diff{
			"rich": {[]string{"* [X] There is a test"}, []string{"* [ ] There is a test"}},
		}},
		{"tick what is ticked", Edit{Tick: &TickEdit{1, "There is a test", true}}, map[string]diff{"rich": {nil, nil}}},
		{"remove an item with what hangs on it", Edit{RemoveItem: &ItemEdit{0, "The folder shows up as soon as it is moved"}}, map[string]diff{
			"rich": {[]string{"- [ ] The folder shows up", "      as soon as it is moved", "  - [ ] a nested one", "  - plain nested", "", "  a paragraph of the item"}, nil},
		}},
		{"what is there already", Edit{State: ptr(StateTodo), Title: ptr("Two lines of a title"), Paths: ptr([]string{"internal/ckg", "ui/web"})},
			map[string]diff{"rich": {nil, nil}}},
	} {
		for sample, want := range c.want {
			for _, variant := range []string{"", "/crlf", "/bom", "/no end", "/all"} {
				data := samples(t)[sample+variant]
				before := append([]byte(nil), data...)
				out, err := Apply(data, c.edit)
				if err != nil {
					t.Errorf("%s of %s%s: %v", c.name, sample, variant, err)
					continue
				}
				if !bytes.Equal(before, data) {
					t.Errorf("%s of %s%s: the input was written to", c.name, sample, variant)
				}
				gone, added := lineDiff(data, out)
				if !reflect.DeepEqual(gone, want.gone) || !reflect.DeepEqual(added, want.added) {
					t.Errorf("%s of %s%s:\n gone %q\nadded %q\n want %q", c.name, sample, variant, gone, added, want)
				}
				crlf := strings.Contains(variant, "crlf") || strings.Contains(variant, "all")
				if crlf != (bytes.Count(out, []byte("\n")) == bytes.Count(out, []byte("\r\n"))) {
					t.Errorf("%s of %s%s: line ends are mixed: %q", c.name, sample, variant, out)
				}
				if bytes.HasSuffix(data, []byte("\n")) != bytes.HasSuffix(out, []byte("\n")) {
					t.Errorf("%s of %s%s: the end of the file changed: %q", c.name, sample, variant, out)
				}
			}
		}
	}
}

func TestApply_StateAndBack(t *testing.T) {
	setToday(t, "2026-12-27")
	for name, data := range samples(t) {
		if strings.HasPrefix(name, "log_only") || strings.HasPrefix(name, "bare") {
			continue // one is closed already; the other has no state, and gets a line for it that stays
		}
		done, err := Apply(data, Edit{State: ptr(StateDone)})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := mustParse(t, done); got.State != StateDone || got.Closed != "2026-12-27" {
			t.Errorf("%s: %+v", name, got)
		}
		if again, err := Apply(done, Edit{State: ptr(StateDone)}); err != nil || !bytes.Equal(again, done) {
			t.Errorf("%s: closing twice changed the file (%v)", name, err)
		}
		back, err := Apply(done, Edit{State: ptr(StateTodo)})
		if err != nil || !bytes.Equal(back, data) {
			t.Errorf("%s: closed and opened again, the file is another (%v):\n%s", name, err, back)
		}
	}
	rich, err := Apply(samples(t)["rich"], Edit{State: ptr(StateDone)})
	if err != nil || !bytes.Contains(rich, []byte("state: \"done\" # moved on Monday\n")) {
		t.Errorf("the state's own quotes and comment are gone (%v)", err)
	}
	opened, err := Apply(samples(t)["log_only"], Edit{State: ptr(StateInbox)})
	if err != nil || bytes.Contains(opened, []byte("closed: 2026")) {
		t.Errorf("an open task keeps the day it was closed (%v):\n%s", err, opened)
	}
}

func TestApply_KeepsComments(t *testing.T) {
	data := []byte("---\nid: ORC-12\ntitle: old   # why\npaths: [a] # where\n---\n")
	out, err := Apply(data, Edit{Title: ptr("new"), Paths: ptr([]string{"b"})})
	want := "---\nid: ORC-12\ntitle: new   # why\npaths: [b] # where\n---\n"
	if err != nil || string(out) != want {
		t.Errorf("got %q, %v", out, err)
	}
}

func TestApply_ItemMoved(t *testing.T) {
	data := samples(t)["plain"]
	for _, e := range []Edit{
		{Tick: &TickEdit{0, "Есть тест на этот случай", true}},
		{Tick: &TickEdit{2, "x", true}},
		{Tick: &TickEdit{-1, "x", true}},
		{RemoveItem: &ItemEdit{1, "Папка видна сразу после переноса"}},
		{Title: ptr("changed"), RemoveItem: &ItemEdit{1, "нет такого"}},
	} {
		if out, err := Apply(data, e); !errors.Is(err, ErrStale) || out != nil {
			t.Errorf("%+v: %q, %v, want ErrStale", e, out, err)
		}
	}
}

func TestApply_SeveralAtOnce(t *testing.T) {
	setToday(t, "2026-12-27")
	out, err := Apply(samples(t)["plain"], Edit{
		Title: ptr("T"), Text: ptr("a\nb"), State: ptr(StateDone),
		RemoveItem: &ItemEdit{0, "Папка видна сразу после переноса"},
		Tick:       &TickEdit{1, "Есть тест на этот случай", false},
		AddItem:    &ItemEdit{Text: "ещё"}, Log: &Entry{Who: WhoPerson, Text: "всё"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `---
id: ORC-12
state: done
title: T
paths: [internal/ckg]
from: person
created: 2026-12-25
closed: 2026-12-27
---
a
b

## Готово, когда
- [ ] Есть тест на этот случай
- [ ] ещё

## Записи
- 2026-12-25 агент: причина в наблюдателе, см. watch.go
- 2026-12-27 человек: всё
`
	if string(out) != want {
		t.Errorf("got:\n%s", out)
	}
}

func TestApply_Limits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("я", n) }
	data := samples(t)["plain"]
	for name, c := range map[string]struct {
		edit Edit
		ok   bool
	}{
		"title at the limit":        {Edit{Title: ptr(long(MaxTitle))}, true},
		"title over it":             {Edit{Title: ptr(long(MaxTitle + 1))}, false},
		"empty title":               {Edit{Title: ptr(" \n ")}, false},
		"text at the limit":         {Edit{Text: ptr(long(MaxText))}, true},
		"text over it":              {Edit{Text: ptr(long(MaxText + 1))}, false},
		"item at the limit":         {Edit{AddItem: &ItemEdit{Text: long(MaxItem)}}, true},
		"item over it":              {Edit{AddItem: &ItemEdit{Text: long(MaxItem + 1)}}, false},
		"entry at the limit":        {Edit{Log: &Entry{Who: WhoAgent, Text: long(MaxEntry)}}, true},
		"entry over it":             {Edit{Log: &Entry{Who: WhoAgent, Text: long(MaxEntry + 1)}}, false},
		"entry by nobody":           {Edit{Log: &Entry{Text: "x"}}, false},
		"entry on no day":           {Edit{Log: &Entry{Who: WhoAgent, Text: "x", Date: "today"}}, false},
		"paths over the limit":      {Edit{Paths: ptr(strings.Split(strings.Repeat("a ", MaxPaths+1), " "))}, false},
		"unknown state":             {Edit{State: ptr(State("doing"))}, false},
		"our heading":               {Edit{Text: ptr("a\n## Записи\nb")}, false},
		"our heading, other words":  {Edit{Text: ptr("#  done WHEN: ##")}, false},
		"the header's mark":         {Edit{Text: ptr("a\n--- \nb")}, false},
		"a merge mark":              {Edit{Text: ptr("<<<<<<< HEAD")}, false},
		"an open fence":             {Edit{Text: ptr("```go\nx")}, false},
		"a closed fence":            {Edit{Text: ptr("```go\nx\n```")}, true},
		"a heading of one's own":    {Edit{Text: ptr("## Log of changes\n\n- [ ] x")}, true},
		"nothing but control signs": {Edit{AddItem: &ItemEdit{Text: "\x00\x1b"}}, false},
	} {
		out, err := Apply(data, c.edit)
		if c.ok && err != nil || !c.ok && (!errors.Is(err, ErrInvalid) || out != nil) {
			t.Errorf("%s: %v", name, err)
		}
	}

	var items strings.Builder
	for i := range MaxItems {
		fmt.Fprintf(&items, "- [ ] %d\n", i)
	}
	full := []byte("---\nid: ORC-12\n---\n## Done when\n" + items.String())
	if _, err := Apply(full, Edit{AddItem: &ItemEdit{Text: "one more"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("an item over the limit: %v", err)
	}
	// A description written by hand may be longer; it does not stand in the way.
	wordy := []byte("---\nid: ORC-12\n---\n" + long(MaxText+1) + "\n## Done when\n- [ ] a\n")
	if _, err := Apply(wordy, Edit{Tick: &TickEdit{0, "a", true}, Text: ptr(long(MaxText + 1))}); err != nil {
		t.Errorf("a tick under a long description: %v", err)
	}
	big := []byte("---\nid: ORC-12\n---\n" + strings.Repeat("x", MaxFile-40) + "\n")
	if _, err := Apply(big, Edit{Log: &Entry{Who: WhoAgent, Text: long(100)}}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file grown over the limit: %v", err)
	}
}

func TestApply_OneLineFieldsStayOnOneLine(t *testing.T) {
	const s = "a\r\nb\nc\u2028d\u0085e\tf"
	out, err := Apply(samples(t)["plain"], Edit{Title: ptr(s), Paths: ptr([]string{s}), AddItem: &ItemEdit{Text: s}, Log: &Entry{Who: WhoAgent, Text: s}})
	if err != nil {
		t.Fatal(err)
	}
	got := mustParse(t, out)
	const want = "a b c d e f"
	if got.Title != want || got.Paths[0] != want || got.Items[2].Text != want || got.Log[1].Text != want {
		t.Errorf("%+v", got)
	}
}

// A file laid out in a way no step expects is left as it is.
func TestApply_RefusesWhatItCannotKeep(t *testing.T) {
	for name, c := range map[string]struct {
		data string
		edit Edit
	}{
		"a section behind an open fence": {"---\nid: ORC-12\n---\n```\ncode\n", Edit{AddItem: &ItemEdit{Text: "x"}}},
		"an anchor others lean on":       {"---\nid: ORC-12\ntitle: &t old\nfrom: *t\n---\n", Edit{Title: ptr("new")}},
	} {
		if out, err := Apply([]byte(c.data), c.edit); err == nil || out != nil {
			t.Errorf("%s: %q, %v", name, out, err)
		}
	}
}

func TestClearOutside(t *testing.T) {
	data := samples(t)["rich"]
	out, err := clearOutside(data)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(string(data), "from: agent-outside", "from: agent", 1), "agent (outside text):", "agent:", 1)
	if string(out) != want {
		t.Errorf("got:\n%s", out)
	}
	if again, err := clearOutside(out); err != nil || !bytes.Equal(again, out) {
		t.Errorf("a second time: %v", err)
	}
}

func TestNew_ParsesBack(t *testing.T) {
	for _, title := range []string{
		"Plain", "a: b", "#hash # and more", `"quoted" and 'quoted'`, "---", "- [ ] x", "[a, b]", "{a: b}", "null", "123", "true", "~",
		"2026-12-25", "@at", "%x", "`code`", "! bang", "& amp", "* star", "| pipe", "> fold", "ends with:", `back\slash`, "🙂 emoji", "Граф: не видит «папку»", "?",
	} {
		for _, lang := range []string{"ru", "en"} {
			want := Task{
				ID: "ORC-12", State: StateDone, Title: title, Text: "Text\n\n```\n## Log\n```", Paths: []string{title, "b"},
				From: "docs/x.md#0123456789abcdef", Created: "2026-12-25", Closed: "2026-12-26",
				Items: []Item{{title, false}, {"second", true}},
				Log:   []Entry{{"2026-12-25", WhoPerson, title, false}, {"2026-12-26", WhoAgent, "x: y", true}},
			}
			data := New(want, lang)
			got := mustParse(t, data)
			got.Hash = ""
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s %q:\n got %+v\nwant %+v\n%s", lang, title, got, want, data)
			}
			if w := languages[lang]; !bytes.Contains(data, []byte("\n## "+w.items+"\n")) || !bytes.Contains(data, []byte("\n## "+w.log+"\n")) {
				t.Errorf("%s: the headings are in another language:\n%s", lang, data)
			}
		}
	}

	plain := samples(t)["plain"]
	task := mustParse(t, plain)
	if got := New(task, langOf(task.Title)); !bytes.Equal(got, plain) {
		t.Errorf("a new file is not laid out like the sample:\n%s", got)
	}
	if checked, err := checkTask(task); err != nil || !reflect.DeepEqual(checked, task) {
		t.Errorf("checkTask: %+v, %v", checked, err)
	}
}

// An item wrapped without being set in is one item: nothing goes between its
// lines, and all of them go with it.
func TestApply_ItemWrappedWithoutIndent(t *testing.T) {
	const head = "---\nid: ORC-12\n---\n## Done when\n"
	const item = "- [ ] first part\nof the same item\n"
	for _, below := range []string{"", "\nA paragraph.\n", "- plain\n", "### Heading\n", "```\ncode\n```\n", "> quote\n", "***\n", "- [x] next\nof it\n"} {
		data := []byte(head + item + below)
		if got := mustParse(t, data).Items[0].Text; got != "first part of the same item" {
			t.Errorf("before %q: %q", below, got)
		}
		out, err := Apply(data, Edit{RemoveItem: &ItemEdit{0, "first part of the same item"}})
		if err != nil || string(out) != head+below {
			t.Errorf("removed before %q: %q, %v", below, out, err)
		}
		if below != "" {
			continue
		}
		out, err = Apply(data, Edit{AddItem: &ItemEdit{Text: "new"}})
		if err != nil || string(out) != head+item+"- [ ] new\n" {
			t.Errorf("added: %q, %v", out, err)
		}
	}
}

func TestApply_FoldedTitleWithAHash(t *testing.T) {
	data := []byte("---\nid: ORC-12\ntitle: >\n  a\n  # hash\n\n# about the state\nstate: todo\n---\n")
	if got := mustParse(t, data).Title; got != "a # hash" {
		t.Fatalf("title %q", got)
	}
	out, err := Apply(data, Edit{Title: ptr("b")})
	if want := "---\nid: ORC-12\ntitle: b\n\n# about the state\nstate: todo\n---\n"; err != nil || string(out) != want {
		t.Errorf("%q, %v", out, err)
	}
	data = []byte("---\nid: ORC-12\ntitle: a\n  # a note\nstate: todo\n---\n")
	out, err = Apply(data, Edit{Title: ptr("b")})
	if want := strings.Replace(string(data), "title: a", "title: b", 1); err != nil || string(out) != want {
		t.Errorf("a note under a plain title: %q, %v", out, err)
	}
}
