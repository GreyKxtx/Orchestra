package backlog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Parse reads the file of a task. name is the file's name: the header must
// carry the same id, or the file is somebody else's (ErrForeign). A file of
// ours that cannot be edited is returned with Broken set, not as an error.
func Parse(name string, data []byte) (Task, error) {
	want := idOfFile(name)
	if want == "" {
		return Task{}, ErrForeign
	}
	d, err := read(data)
	if err != nil {
		return Task{}, err
	}
	t := d.task
	if asciiUpper(t.ID) != want {
		return Task{}, ErrForeign
	}
	if t.Broken == "" && name != t.ID+".md" {
		t.Broken = BrokenID
	}
	t.ID = want
	return t, nil
}

type line struct{ text, eol string }

func (l line) blank() bool { return strings.TrimSpace(l.text) == "" }

// span is the lines [start, end).
type span struct{ start, end int }

type field struct {
	span
	key, value *yaml.Node
}

type sectionKind int

const (
	sectionItems sectionKind = iota
	sectionLog
)

type section struct {
	span // start is the heading
	kind sectionKind
	lang string
}

// document is a file as lines with the places of what was read in it.
type document struct {
	bom      string
	lines    []line
	eol      string           // the line end new lines take
	front    int              // the line that closes the header, -1 without one
	fields   map[string]field // the header's keys
	textEnd  int              // the description is what stands between front and here
	sections []section
	items    []span // where task.Items are, by index
	log      []span // where task.Log is, by index
	fenced   []bool // by line: code between fences, the fences included
	task     Task
}

// unmarshal is a variable so that a test can count what is asked of it.
var unmarshal = yaml.Unmarshal

const utf8BOM = "\uFEFF"

func splitLines(s string) []line {
	var out []line
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return append(out, line{text: s})
		}
		text, eol := s[:i], "\n"
		if strings.HasSuffix(text, "\r") {
			text, eol = text[:i-1], "\r\n"
		}
		out = append(out, line{text, eol})
		s = s[i+1:]
	}
	return out
}

func (d *document) bytes() []byte {
	var b strings.Builder
	b.WriteString(d.bom)
	for _, l := range d.lines {
		b.WriteString(l.text)
		b.WriteString(l.eol)
	}
	return []byte(b.String())
}

var (
	rawIDRe = regexp.MustCompile(`^id:[ \t]*["']?([A-Za-z0-9-]+)["']?[ \t]*(?:#.*)?$`)
	// Seven signs and then a space or nothing, as Git writes them. "=======" is
	// also how Markdown underlines a heading, so alone it says nothing.
	conflictRe = regexp.MustCompile(`^(?:<{7}|>{7})(?: |$)`)
)

func isRule(text string) bool { return strings.TrimRight(text, " \t") == "---" }

// read finds everything an edit needs. The file is ours when its header has an
// id; whether it is the right one, Parse decides.
func read(data []byte) (*document, error) {
	// Of a file over the limit only the owner is asked, and the beginning of it
	// tells: work must not grow with a file that is not ours to shorten.
	tooLarge := len(data) > MaxFile
	if tooLarge {
		data = data[:MaxFile]
	}
	s, hasBOM := strings.CutPrefix(string(data), utf8BOM)
	d := &document{lines: splitLines(s), eol: "\n", front: -1, fields: map[string]field{}}
	if hasBOM {
		d.bom = utf8BOM
	}
	if len(d.lines) == 0 {
		return nil, ErrForeign
	}
	if d.lines[0].eol != "" {
		d.eol = d.lines[0].eol
	}
	conflict := false
	for _, l := range d.lines {
		if conflictRe.MatchString(l.text) {
			conflict = true
			break
		}
	}
	if !isRule(d.lines[0].text) && !(conflict && conflictRe.MatchString(d.lines[0].text)) {
		return nil, ErrForeign
	}
	if isRule(d.lines[0].text) {
		for i := 1; i < len(d.lines); i++ {
			if isRule(d.lines[i].text) {
				d.front = i
				break
			}
		}
	}
	headErr := ErrTooLarge
	if !tooLarge {
		headErr = d.readHeader()
	}
	if headErr != nil {
		// Both a bad header and a merge defeat YAML; whose file it is and what
		// it is called can still be told, line by line.
		d.readHeaderLoosely()
	}
	if d.task.ID == "" {
		return nil, ErrForeign
	}
	if tooLarge {
		return nil, ErrTooLarge
	}
	d.task.Hash = fsutil.ComputeSHA256(data)
	switch {
	case conflict:
		d.task.Broken = BrokenConflict
	case headErr != nil:
		d.task.Broken = BrokenFrontMatter
	case !ValidID(d.task.ID):
		d.task.Broken = BrokenID
	}
	if d.front >= 0 {
		d.readBody()
	}
	return d, nil
}

func (d *document) readHeader() error {
	if d.front < 0 {
		return errors.New("the header has no end")
	}
	var b strings.Builder
	for _, l := range d.lines[1:d.front] {
		b.WriteString(l.text)
		b.WriteString("\n")
	}
	var doc yaml.Node
	if err := unmarshal([]byte(b.String()), &doc); err != nil {
		return err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("the header is not a list of keys")
	}
	pairs := doc.Content[0].Content
	starts := make([]int, 0, len(pairs)/2+1)
	for i := 0; i < len(pairs); i += 2 {
		k := pairs[i]
		// The header's first line is line 1 of the file, as YAML counts.
		if k.Column != 1 || k.Line < 1 || k.Line >= d.front || !startsWithKey(d.lines[k.Line].text, k.Value) {
			return fmt.Errorf("the key %q does not stand on a line of its own", k.Value)
		}
		if n := len(starts); n > 0 && starts[n-1] >= k.Line {
			return errors.New("two keys on one line")
		}
		starts = append(starts, k.Line)
	}
	starts = append(starts, d.front)
	fields := map[string]field{}
	for i := 0; i < len(pairs); i += 2 {
		start, end := starts[i/2], starts[i/2+1]
		k := pairs[i]
		// A comment above the next key is about that key. In a folded or literal
		// value a line that is set in is text, whatever it begins with.
		block := pairs[i+1].Style&(yaml.FoldedStyle|yaml.LiteralStyle) != 0
		for end > start+1 {
			text := d.lines[end-1].text
			if !block {
				text = strings.TrimSpace(text)
			}
			if !d.lines[end-1].blank() && !strings.HasPrefix(text, "#") {
				break
			}
			end--
		}
		if _, twice := fields[k.Value]; twice {
			return fmt.Errorf("the key %q is there twice", k.Value)
		}
		fields[k.Value] = field{span{start, end}, k, pairs[i+1]}
	}

	var t Task
	for key, to := range t.scalars() {
		f, ok := fields[key]
		if !ok {
			continue
		}
		v, err := scalar(f.value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		*to = v
	}
	if t.State == "" {
		t.State = StateInbox
	}
	if !validState(t.State) {
		return fmt.Errorf("state: %q is not a state", t.State)
	}
	if f, ok := fields["paths"]; ok {
		var err error
		if t.Paths, err = scalars(f.value); err != nil {
			return fmt.Errorf("paths: %w", err)
		}
	}
	d.fields, d.task = fields, t
	return nil
}

// scalars are the fields of the header that hold one value.
func (t *Task) scalars() map[string]*string {
	return map[string]*string{
		"id": &t.ID, "state": (*string)(&t.State), "title": &t.Title,
		"from": &t.From, "created": &t.Created, "closed": &t.Closed,
	}
}

func startsWithKey(text, key string) bool {
	for _, q := range []string{"", `"`, `'`} {
		if rest, ok := strings.CutPrefix(text, q+key+q); ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":") {
			return true
		}
	}
	return false
}

func scalar(n *yaml.Node) (string, error) {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	if n.Kind != yaml.ScalarNode {
		return "", errors.New("one value is expected")
	}
	if n.Tag == "!!null" {
		return "", nil
	}
	return oneLine(n.Value), nil
}

func scalars(n *yaml.Node) ([]string, error) {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	list := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		list = n.Content
	}
	var out []string
	for _, c := range list {
		v, err := scalar(c)
		if err != nil {
			return nil, err
		}
		if v != "" {
			out = append(out, v)
		}
	}
	return out, nil
}

// readHeaderLoosely takes the first line of every key it can read: in a merge
// that is our side.
func (d *document) readHeaderLoosely() {
	end := d.front
	if end < 0 {
		end = len(d.lines)
	}
	var t Task
	to := t.scalars()
	tried := map[string]bool{} // each key once: a hostile file can repeat one a hundred thousand times
	for _, l := range d.lines[:end] {
		if m := rawIDRe.FindStringSubmatch(l.text); m != nil && t.ID == "" {
			t.ID = m[1]
			continue
		}
		key, _, ok := strings.Cut(l.text, ":")
		if !ok || key == "id" || to[key] == nil || tried[key] {
			continue
		}
		tried[key] = true
		var one map[string]yaml.Node
		if unmarshal([]byte(l.text), &one) != nil {
			continue
		}
		n := one[key]
		if v, err := scalar(&n); err == nil && (key != "state" || validState(State(v))) {
			*to[key] = v
		}
	}
	if t.State == "" {
		t.State = StateInbox
	}
	d.task = t
}

var (
	headingRe = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
	fenceRe   = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})(.*)$")
	listRe    = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d{1,9}[.)])(?:[ \t]|$)`)
	itemRe    = regexp.MustCompile(`^ ?(?:[-*+]|\d{1,9}[.)])[ \t]+\[([ xX])\](?:[ \t]+(.*))?$`)
	entryRe   = regexp.MustCompile(`^ ?[-*+][ \t]+(\d{4}-\d{2}-\d{2})[ \t]+([^\s(:]+)([ \t]*\([^)]*\))?[ \t]*:(?:[ \t]+(.*))?$`)
)

// words are what the program writes into the body, by language.
type words struct{ items, log, person, agent, outside string }

var languages = map[string]words{
	"ru": {"Готово, когда", "Записи", "человек", "агент", "чужой текст"},
	"en": {"Done when", "Log", "person", "agent", "outside text"},
}

// ourHeading reports a heading that names one of our sections, whatever its
// level.
func ourHeading(text string) (kind sectionKind, lang string, level int, ok bool) {
	m := headingRe.FindStringSubmatch(text)
	if m == nil {
		return 0, "", 0, false
	}
	name := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(m[2]), "#: \t"))
	for lang, w := range languages {
		if strings.EqualFold(name, w.items) {
			return sectionItems, lang, len(m[1]), true
		}
		if strings.EqualFold(name, w.log) {
			return sectionLog, lang, len(m[1]), true
		}
	}
	return 0, "", len(m[1]), false
}

// fencedLines tells which lines are code between fences, the fences included,
// and the last fence if it was left open.
func fencedLines(lines []line) (in []bool, open string) {
	in = make([]bool, len(lines))
	fence := ""
	for i, l := range lines {
		in[i], fence = fenced(l.text, fence)
	}
	return in, fence
}

// fenced tells of one line whether it is code or a fence, and which fence is open
// after it, when fence is open before it.
func fenced(text, fence string) (in bool, after string) {
	m := fenceRe.FindStringSubmatch(text)
	switch {
	case fence != "":
		if m != nil && strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == "" {
			return true, ""
		}
		return true, fence
	case m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")):
		return true, m[1]
	}
	return false, ""
}

func (d *document) readBody() {
	first := d.front + 1
	fenced := make([]bool, first, len(d.lines))
	body, _ := fencedLines(d.lines[first:])
	fenced = append(fenced, body...)
	d.fenced = fenced

	open := -1 // the section the line is in
	for i := first; i < len(d.lines); i++ {
		if fenced[i] {
			continue
		}
		kind, lang, level, ours := ourHeading(d.lines[i].text)
		if level == 0 || level > 2 {
			continue
		}
		if open >= 0 {
			d.sections[open].end = i
			open = -1
		}
		if ours && level == 2 {
			d.sections = append(d.sections, section{span{i, len(d.lines)}, kind, lang})
			open = len(d.sections) - 1
		}
	}

	d.textEnd = len(d.lines)
	if len(d.sections) > 0 {
		d.textEnd = d.sections[0].start
	}
	at := d.textSpan()
	parts := make([]string, 0, at.end-at.start)
	for _, l := range d.lines[at.start:at.end] {
		parts = append(parts, l.text)
	}
	d.task.Text = strings.ToValidUTF8(strings.Join(parts, "\n"), "\uFFFD")

	for _, s := range d.sections {
		for i := s.start + 1; i < s.end; i++ {
			if fenced[i] {
				continue
			}
			if s.kind == sectionItems {
				if m := itemRe.FindStringSubmatch(d.lines[i].text); m != nil {
					d.items = append(d.items, d.listItem(i, s.end))
					d.task.Items = append(d.task.Items, Item{Text: d.wrapped(m[2], i, s.end), Done: m[1] != " "})
				}
				continue
			}
			if m := entryRe.FindStringSubmatch(d.lines[i].text); m != nil {
				who, outside, ok := readWho(m[2], m[3])
				if !ok {
					continue
				}
				d.log = append(d.log, d.listItem(i, s.end))
				d.task.Log = append(d.task.Log, Entry{Date: m[1], Who: who, Text: d.wrapped(m[4], i, s.end), Outside: outside})
			}
		}
	}
}

func readWho(name, mark string) (who string, outside, ok bool) {
	mark = strings.Trim(mark, " \t()")
	for _, w := range languages {
		switch {
		case strings.EqualFold(name, w.person):
			who = WhoPerson
		case strings.EqualFold(name, w.agent):
			who = WhoAgent
		}
		outside = outside || mark != "" && strings.EqualFold(mark, w.outside)
	}
	return who, outside, who != "" && (mark == "" || outside)
}

// textSpan is the description without the empty lines around it.
func (d *document) textSpan() span {
	s := span{d.front + 1, d.textEnd}
	for s.start < s.end && d.lines[s.start].blank() {
		s.start++
	}
	for s.end > s.start && d.lines[s.end-1].blank() {
		s.end--
	}
	return s
}

func indented(text string) bool {
	return strings.HasPrefix(text, "  ") || strings.HasPrefix(text, "\t") || strings.HasPrefix(text, " \t")
}

// goesOn reports a line that is written without being set in and still belongs to
// the paragraph above it, as Markdown has it: text right below text.
func (d *document) goesOn(at int) bool {
	l := d.lines[at]
	if l.blank() || d.lines[at-1].blank() || d.fenced[at] || d.fenced[at-1] || listRe.MatchString(l.text) || headingRe.MatchString(l.text) {
		return false
	}
	text := strings.TrimSpace(l.text)
	if strings.HasPrefix(text, ">") {
		return false
	}
	return !isMarkdownRule(text)
}

// isMarkdownRule reports a rule, or the underline of a heading: nothing but
// signs of one kind.
func isMarkdownRule(text string) bool {
	signs := strings.Join(strings.Fields(text), "")
	return signs != "" && strings.Trim(signs, signs[:1]) == "" && strings.Contains("*-_=", signs[:1])
}

// listItem is the line at with all that hangs on it: the lines set in below and
// those its text goes on in.
func (d *document) listItem(at, limit int) span {
	end := at + 1
	for i := at + 1; i < limit; i++ {
		if d.lines[i].blank() {
			continue
		}
		if !indented(d.lines[i].text) && !d.goesOn(i) {
			break
		}
		end = i + 1
	}
	return span{at, end}
}

// wrapped is the text of a list line with the lines it was wrapped onto.
func (d *document) wrapped(text string, at, limit int) string {
	parts := []string{oneLine(text)}
	for i := at + 1; i < limit && d.goesOn(i); i++ {
		parts = append(parts, oneLine(d.lines[i].text))
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
