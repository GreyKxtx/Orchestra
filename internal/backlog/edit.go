package backlog

import (
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Edit is what to change; nil leaves a field as it is.
type Edit struct {
	Title, Text *string
	State       *State
	Paths       *[]string
	Tick        *TickEdit
	AddItem     *ItemEdit
	RemoveItem  *ItemEdit
	Log         *Entry // the Date may be empty: today
}

// TickEdit marks an item. Index is its place in Task.Items, from zero, and
// Text what it says there: another text at that place is ErrStale. Both speak
// of the file before the edit, whatever else the edit does.
type TickEdit struct {
	Index int
	Text  string
	Done  bool
}

// ItemEdit names an item as TickEdit does. A new item goes to the end of the
// list, and its Index is not read.
type ItemEdit struct {
	Index int
	Text  string
}

var now = time.Now

func today() string { return now().Format("2006-01-02") }

// Apply makes the edit in the bytes of a task's file. Only the lines the edit
// is about change; setting what is already there changes nothing. On an error
// nothing is returned.
func Apply(data []byte, e Edit) ([]byte, error) {
	d, err := readForEdit(data)
	if err != nil {
		return nil, err
	}
	want, err := e.on(d.task)
	if err != nil {
		return nil, err
	}

	steps := []func(*document) error{}
	add := func(asked bool, step func(*document) error) {
		if asked {
			steps = append(steps, step)
		}
	}
	add(want.Title != d.task.Title, func(d *document) error { return d.setHeader("title", want.Title) })
	add(want.State != d.task.State, func(d *document) error { return d.setState(want) })
	add(!sameStrings(want.Paths, d.task.Paths), func(d *document) error { return d.setHeader("paths", want.Paths) })
	add(want.Text != d.task.Text, func(d *document) error { d.setText(want.Text); return nil })
	if e.Tick != nil {
		add(d.task.Items[e.Tick.Index].Done != e.Tick.Done, func(d *document) error { d.tick(e.Tick.Index, e.Tick.Done); return nil })
	}
	if e.RemoveItem != nil {
		add(true, func(d *document) error { d.remove(d.items[e.RemoveItem.Index]); return nil })
	}
	if e.AddItem != nil {
		add(true, func(d *document) error { d.addItem(want.Items[len(want.Items)-1]); return nil })
	}
	if e.Log != nil {
		add(true, func(d *document) error { d.addEntry(want.Log[len(want.Log)-1]); return nil })
	}
	return run(d, data, want, steps)
}

// clearOutside takes the marks of somebody else's text off: a person has read
// the task.
func clearOutside(data []byte) ([]byte, error) {
	d, err := readForEdit(data)
	if err != nil {
		return nil, err
	}
	want := d.task
	want.Log = append([]Entry(nil), want.Log...)
	steps := []func(*document) error{}
	if want.From == FromAgentOutside {
		want.From = FromAgent
		steps = append(steps, func(d *document) error { return d.setWord("from", FromAgentOutside, FromAgent) })
	}
	for i := range want.Log {
		if !want.Log[i].Outside {
			continue
		}
		want.Log[i].Outside = false
		steps = append(steps, func(d *document) error {
			l := &d.lines[d.log[i].start]
			m := entryRe.FindStringSubmatchIndex(l.text)
			l.text = l.text[:m[6]] + l.text[m[7]:]
			return nil
		})
	}
	return run(d, data, want, steps)
}

func readForEdit(data []byte) (*document, error) {
	d, err := read(data)
	if err != nil {
		return nil, err
	}
	if d.task.Broken != "" {
		return nil, fmt.Errorf("%w (%s)", ErrReadOnly, d.task.Broken)
	}
	return d, nil
}

// run takes the steps one by one, reading the lines again after each, and
// compares what came out with what was asked. A header or a body may be laid
// out in ways no step foresaw; then the edit is refused, not half made.
func run(d *document, data []byte, want Task, steps []func(*document) error) ([]byte, error) {
	if len(steps) == 0 {
		return append([]byte(nil), data...), nil
	}
	for _, step := range steps {
		if err := step(d); err != nil {
			return nil, err
		}
		next, err := read(d.bytes())
		if err != nil {
			return nil, err
		}
		if next.task.Broken != "" {
			return nil, errLayout
		}
		d = next
	}
	want.Hash = d.task.Hash
	if !sameTask(want, d.task) {
		return nil, errLayout
	}
	return d.bytes(), nil
}

var errLayout = fmt.Errorf("%w: the file is laid out in a way this edit cannot be made in; change it in an editor", ErrInvalid)

func sameTask(a, b Task) bool {
	if !sameStrings(a.Paths, b.Paths) || len(a.Items) != len(b.Items) || len(a.Log) != len(b.Log) {
		return false
	}
	for i := range a.Items {
		if a.Items[i] != b.Items[i] {
			return false
		}
	}
	for i := range a.Log {
		if a.Log[i] != b.Log[i] {
			return false
		}
	}
	a.Paths, a.Items, a.Log, b.Paths, b.Items, b.Log = nil, nil, nil, nil, nil, nil
	return reflect.DeepEqual(a, b)
}

func sameStrings(a, b []string) bool {
	return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b)
}

// on is the task as it reads after the edit, or why the edit is refused.
func (e Edit) on(t Task) (Task, error) {
	var err error
	// What is there already is not held to the limits: a file written by hand
	// may be over them.
	if e.Title != nil && oneLine(*e.Title) != t.Title {
		if t.Title, err = checkLine("the title", *e.Title, MaxTitle); err != nil {
			return t, err
		}
	}
	if e.Text != nil {
		if s := cleanText(*e.Text); s != t.Text {
			if err := checkText(s); err != nil {
				return t, err
			}
			t.Text = s
		}
	}
	if e.State != nil && *e.State != t.State {
		if !validState(*e.State) {
			return t, fmt.Errorf("%w: %q is not a state; there are inbox, todo and done", ErrInvalid, *e.State)
		}
		t.State = *e.State
		t.Closed = ""
		if t.State == StateDone {
			t.Closed = today()
		}
	}
	if e.Paths != nil && !sameStrings(*e.Paths, t.Paths) {
		if t.Paths, err = checkPaths(*e.Paths); err != nil {
			return t, err
		}
	}
	items := append([]Item(nil), t.Items...)
	if e.Tick != nil {
		if err := hasItem(t, e.Tick.Index, e.Tick.Text); err != nil {
			return t, err
		}
		items[e.Tick.Index].Done = e.Tick.Done
	}
	if e.RemoveItem != nil {
		i := e.RemoveItem.Index
		if err := hasItem(t, i, e.RemoveItem.Text); err != nil {
			return t, err
		}
		items = append(items[:i], items[i+1:]...)
	}
	if e.AddItem != nil {
		text, err := checkLine("the item", e.AddItem.Text, MaxItem)
		if err != nil {
			return t, err
		}
		if len(items) >= MaxItems {
			return t, fmt.Errorf("%w: a task has at most %d items", ErrInvalid, MaxItems)
		}
		items = append(items, Item{Text: text})
	}
	t.Items = items
	if e.Log != nil {
		entry, err := checkEntry(*e.Log)
		if err != nil {
			return t, err
		}
		t.Log = append(append([]Entry(nil), t.Log...), entry)
	}
	return t, nil
}

func hasItem(t Task, i int, text string) error {
	if i < 0 || i >= len(t.Items) || t.Items[i].Text != oneLine(text) {
		return fmt.Errorf("%w: item %d is not %q any more", ErrStale, i+1, oneLine(text))
	}
	return nil
}

// checkTask is what New expects of its caller: the limits Apply holds an edit
// to, for a whole task.
func checkTask(t Task) (Task, error) {
	var err error
	if t.Title, err = checkLine("the title", t.Title, MaxTitle); err != nil {
		return t, err
	}
	t.Text = cleanText(t.Text)
	if err := checkText(t.Text); err != nil {
		return t, err
	}
	if !validState(t.State) {
		return t, fmt.Errorf("%w: %q is not a state; there are inbox, todo and done", ErrInvalid, t.State)
	}
	if t.Paths, err = checkPaths(t.Paths); err != nil {
		return t, err
	}
	if len(t.Items) > MaxItems {
		return t, fmt.Errorf("%w: a task has at most %d items", ErrInvalid, MaxItems)
	}
	t.Items = append([]Item(nil), t.Items...)
	for i := range t.Items {
		if t.Items[i].Text, err = checkLine("the item", t.Items[i].Text, MaxItem); err != nil {
			return t, err
		}
	}
	t.Log = append([]Entry(nil), t.Log...)
	for i := range t.Log {
		if t.Log[i], err = checkEntry(t.Log[i]); err != nil {
			return t, err
		}
	}
	return t, nil
}

func checkLine(what, s string, limit int) (string, error) {
	s = oneLine(s)
	if s == "" {
		return "", fmt.Errorf("%w: %s is empty", ErrInvalid, what)
	}
	if n := utf8.RuneCountInString(s); n > limit {
		return "", fmt.Errorf("%w: %s has %d characters, the limit is %d", ErrInvalid, what, n, limit)
	}
	return s, nil
}

func checkEntry(e Entry) (Entry, error) {
	var err error
	if e.Text, err = checkLine("the log entry", e.Text, MaxEntry); err != nil {
		return e, err
	}
	if e.Date == "" {
		e.Date = today()
	}
	if !dateRe.MatchString(e.Date) {
		return e, fmt.Errorf("%w: %q is not a date", ErrInvalid, e.Date)
	}
	if e.Who != WhoPerson && e.Who != WhoAgent {
		return e, fmt.Errorf("%w: a log entry is by a person or by the agent, not by %q", ErrInvalid, e.Who)
	}
	return e, nil
}

func checkPaths(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		if oneLine(p) == "" {
			continue
		}
		p, err := checkLine("the path", p, MaxPathLen)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if len(out) > MaxPaths {
		return nil, fmt.Errorf("%w: a task has at most %d paths", ErrInvalid, MaxPaths)
	}
	return out, nil
}

// cleanText is a description as the file holds it: \n between lines, no
// control characters, no empty lines around it.
func cleanText(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return ' '
		}
		return r
	}, s)
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// checkText refuses what would be read back as something else: a line of the
// description that looks like the program's own, or a code fence left open,
// which would take the sections below into the code.
func checkText(s string) error {
	if n := utf8.RuneCountInString(s); n > MaxText {
		return fmt.Errorf("%w: the description has %d characters, the limit is %d", ErrInvalid, n, MaxText)
	}
	lines := splitLines(s)
	for i, l := range lines {
		if _, _, _, ours := ourHeading(l.text); ours {
			return fmt.Errorf("%w: line %d of the description, %q, is the heading of a section the program keeps itself; word it differently", ErrInvalid, i+1, strings.TrimSpace(l.text))
		}
		if strings.TrimSpace(l.text) == "---" {
			return fmt.Errorf("%w: line %d of the description is \"---\", which marks the header of the file; use *** for a rule", ErrInvalid, i+1)
		}
		if conflictRe.MatchString(l.text) {
			return fmt.Errorf("%w: line %d of the description looks like the mark of a Git merge conflict", ErrInvalid, i+1)
		}
	}
	if _, open := fencedLines(lines); open != "" {
		return fmt.Errorf("%w: a code fence in the description is not closed", ErrInvalid)
	}
	return nil
}

// headerOrder is where a key the file does not have yet goes: after the
// nearest one before it here.
var headerOrder = []string{"id", "state", "title", "paths", "from", "created", "closed"}

func (d *document) setHeader(key string, value any) error {
	v, err := yamlLine(value)
	if err != nil {
		return err
	}
	f, ok := d.fields[key]
	if !ok {
		at := 1
		for _, k := range headerOrder {
			if k == key {
				break
			}
			if before, ok := d.fields[k]; ok {
				at = before.end
			}
		}
		d.insert(at, key+": "+v)
		return nil
	}
	text := d.lines[f.start].text
	colon := strings.Index(text[len(key):], ":") + len(key)
	d.lines[f.start].text = text[:colon+1] + " " + v + trailingComment(text[colon+1:], f)
	d.remove(span{f.start + 1, f.end})
	return nil
}

// trailingComment is the comment after a value, with the space before it.
func trailingComment(text string, f field) string {
	nodes := append([]*yaml.Node{f.value, f.key}, f.value.Content...)
	for _, n := range nodes {
		if n.LineComment == "" {
			continue
		}
		if i := strings.LastIndex(text, n.LineComment); i > 0 {
			return text[len(strings.TrimRight(text[:i], " \t")):]
		}
	}
	return ""
}

// setWord changes one word of a header line and keeps how it is written:
// a task closed and opened again is the same file, to the byte.
func (d *document) setWord(key, old, new string) error {
	f, ok := d.fields[key]
	if ok && f.end == f.start+1 {
		l := &d.lines[f.start]
		if head, rest, found := strings.Cut(l.text[len(key):], old); found {
			l.text = l.text[:len(key)] + head + new + rest
			return nil
		}
	}
	return d.setHeader(key, new)
}

func (d *document) setState(want Task) error {
	if err := d.setWord("state", string(d.task.State), string(want.State)); err != nil {
		return err
	}
	next, err := read(d.bytes())
	if err != nil {
		return err
	}
	*d = *next
	if want.Closed != "" {
		return d.setHeader("closed", want.Closed)
	}
	if f, ok := d.fields["closed"]; ok {
		d.remove(f.span)
	}
	return nil
}

// yamlLine is a string or a list of strings as YAML writes them on one line.
func yamlLine(value any) (string, error) {
	if s, ok := value.(string); ok && dateRe.MatchString(s) {
		return s, nil // a date is written plain, though YAML would quote it to keep it text
	}
	if list, ok := value.([]string); ok {
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, s := range list {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s})
		}
		value = n
	}
	b, err := yaml.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	s := strings.TrimSuffix(string(b), "\n")
	if strings.Contains(s, "\n") {
		return "", errLayout
	}
	return s, nil
}

func (d *document) setText(text string) {
	at := d.textSpan()
	var lines []string
	for _, l := range splitLines(text) {
		lines = append(lines, l.text)
	}
	if at.start == at.end {
		// Nothing there yet: right under the header, with an empty line before
		// what follows.
		at = span{d.front + 1, d.front + 1}
		if at.end < len(d.lines) && !d.lines[at.end].blank() {
			lines = append(lines, "")
		}
	}
	atEnd := at.end == len(d.lines)
	lastEOL := d.lines[len(d.lines)-1].eol
	d.remove(at)
	d.insert(at.start, lines...)
	if atEnd && len(lines) > 0 {
		d.lines[len(d.lines)-1].eol = lastEOL
	}
}

func (d *document) tick(i int, done bool) {
	l := &d.lines[d.items[i].start]
	at := itemRe.FindStringSubmatchIndex(l.text)[2]
	mark := " "
	if done {
		mark = "x"
	}
	l.text = l.text[:at] + mark + l.text[at+1:]
}

func (d *document) addItem(item Item) {
	if n := len(d.items); n > 0 {
		d.insert(d.items[n-1].end, itemLine(item))
		return
	}
	d.addToSection(sectionItems, itemLine(item))
}

func (d *document) addEntry(e Entry) {
	d.addToSection(sectionLog, entryLine(e, languages[d.lang(sectionLog)]))
}

// addToSection puts a line at the end of the last section of the kind, and the
// section at the end of the file when there is none.
func (d *document) addToSection(kind sectionKind, text string) {
	for i := len(d.sections) - 1; i >= 0; i-- {
		s := d.sections[i]
		if s.kind != kind {
			continue
		}
		at := s.end
		for d.lines[at-1].blank() {
			at--
		}
		d.insert(at, text)
		return
	}
	var add []string
	if !d.lines[len(d.lines)-1].blank() {
		add = append(add, "")
	}
	d.insert(len(d.lines), append(add, heading(kind, languages[d.lang(kind)]), text)...)
}

// lang is the language the file's headings are in; a file without any goes by
// its title.
func (d *document) lang(kind sectionKind) string {
	lang := ""
	for _, s := range d.sections {
		if s.kind == kind {
			return s.lang
		}
		lang = s.lang
	}
	if lang == "" {
		lang = langOf(d.task.Title)
	}
	return lang
}

// insert puts lines before the line at. A file that does not end with a line
// break goes on not ending with one.
func (d *document) insert(at int, texts ...string) {
	add := make([]line, len(texts))
	for i, t := range texts {
		add[i] = line{t, d.eol}
	}
	if n := len(add); n > 0 && at == len(d.lines) && at > 0 && d.lines[at-1].eol == "" {
		d.lines[at-1].eol = d.eol
		add[n-1].eol = ""
	}
	rest := append(add, d.lines[at:]...)
	d.lines = append(d.lines[:at:at], rest...)
}

func (d *document) remove(s span) {
	d.lines = append(d.lines[:s.start:s.start], d.lines[s.end:]...)
}

func heading(kind sectionKind, w words) string {
	if kind == sectionItems {
		return "## " + w.items
	}
	return "## " + w.log
}

func itemLine(i Item) string {
	if i.Done {
		return "- [x] " + i.Text
	}
	return "- [ ] " + i.Text
}

func entryLine(e Entry, w words) string {
	who := w.agent
	if e.Who == WhoPerson {
		who = w.person
	}
	if e.Outside {
		who += " (" + w.outside + ")"
	}
	return "- " + e.Date + " " + who + ": " + e.Text
}

// New is the file of a new task. Its caller has checked the task (Store.Add
// does); lang, "ru" or "en", is only that of the headings and of who wrote an
// entry.
func New(t Task, lang string) []byte {
	w, ok := languages[lang]
	if !ok {
		w = languages["en"]
	}
	var b strings.Builder
	b.WriteString("---\n")
	key := func(name string, value any) {
		// A string and a list of strings always have a form in YAML.
		v, _ := yamlLine(value)
		b.WriteString(name + ": " + v + "\n")
	}
	key("id", t.ID)
	key("state", string(t.State))
	key("title", oneLine(t.Title))
	if len(t.Paths) > 0 {
		key("paths", t.Paths)
	}
	for _, f := range []struct{ name, value string }{{"from", t.From}, {"created", t.Created}, {"closed", t.Closed}} {
		if f.value != "" {
			key(f.name, oneLine(f.value))
		}
	}
	b.WriteString("---\n")
	if text := cleanText(t.Text); text != "" {
		b.WriteString(text + "\n")
	}
	if len(t.Items) > 0 {
		b.WriteString("\n" + heading(sectionItems, w) + "\n")
		for _, i := range t.Items {
			b.WriteString(itemLine(Item{oneLine(i.Text), i.Done}) + "\n")
		}
	}
	if len(t.Log) > 0 {
		b.WriteString("\n" + heading(sectionLog, w) + "\n")
		for _, e := range t.Log {
			e.Text = oneLine(e.Text)
			b.WriteString(entryLine(e, w) + "\n")
		}
	}
	return []byte(b.String())
}
