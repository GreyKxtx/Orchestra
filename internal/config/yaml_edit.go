package config

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Editing a YAML file in place.
//
// The settings file is the person's: their comments, blank lines, quotes and
// line endings are in it, and keys no setting knows. Encoding the parsed
// document again loses part of that, so a change is put into the text itself,
// at the place the parser gives for the value. The parser then reads the result, and
// it has to say what the old file said plus the change; when it does not — an
// anchor shared with another block, a spelling this code does not know — the
// edit is refused and the file stays as it was.

// yamlStep is one step of a path into a document: a mapping's key or, with by
// set, the entry of a list whose field by is key. With byIndex key is the
// entry's place, with newIndex that of an entry the file does not have yet.
type yamlStep struct{ key, by string }

const (
	byIndex  = "#"
	newIndex = "+"
)

// yamlChange sets the value at path or deletes it.
type yamlChange struct {
	path  []yamlStep
	value any
	del   bool
	// entry is the whole list entry a change inside one belongs to, for a file
	// that does not have the entry any more; at is how many steps lead to it.
	entry map[string]any
	at    int
	// before is the entry a new one goes in front of, the end when there is none.
	before string
}

// errNotInPlace is a spelling this code does not edit; why says which.
var errNotInPlace = errors.New("written in a way this change cannot be put into")

func spellPath(path []yamlStep) string {
	var b strings.Builder
	for _, s := range path {
		if s.by != "" {
			fmt.Fprintf(&b, "[%s]", s.key)
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(s.key)
	}
	return b.String()
}

// editYAML makes the changes in text and leaves everything else of it as it is.
func editYAML(text []byte, changes []yamlChange) ([]byte, error) {
	data, err := decodeYAMLMap(text)
	if err != nil {
		return nil, err
	}
	e := yamlEditor{text: string(text), data: data}
	for i, ch := range changes {
		if err := e.apply(ch); err != nil {
			// The lines it names are to be those of the file as it is.
			alone := yamlEditor{text: string(text), data: data}
			if first := alone.apply(ch); i > 0 && first != nil {
				err = first
			}
			return nil, err
		}
	}
	return []byte(e.text), nil
}

func decodeYAMLMap(text []byte) (map[string]any, error) {
	var m map[string]any
	if err := yaml.Unmarshal(text, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// yamlEditor holds a file and what it says, in step.
type yamlEditor struct {
	text string
	data map[string]any
	// moved: what is being deleted comes back at another place, so its
	// comments may not go with it.
	moved bool
}

func (e *yamlEditor) apply(ch yamlChange) error {
	if ch.entry != nil {
		if _, there := lookupPath(e.data, ch.path[:ch.at]); !there {
			if ch.del {
				return nil
			}
			if err := travelledSecret(ch); err != nil {
				return err
			}
			ch = yamlChange{path: ch.path[:ch.at], value: ch.entry}
		}
	}
	cur, there := lookupPath(e.data, ch.path)
	if ch.del {
		if !there {
			return nil
		}
		return e.remove(ch.path)
	}
	if there && sameYAML(cur, ch.value) {
		return nil
	}
	if have, ok := cur.([]any); ok && len(have) > 0 {
		if want, ok := ch.value.([]any); ok && len(want) > 0 {
			before := *e
			if e.changeList(ch.path, have, want) == nil {
				return nil
			}
			*e = before // as a whole, then
		}
	}
	// A block the file has by now is filled in, not replaced.
	if wm, ok := ch.value.(map[string]any); ok && ch.path[len(ch.path)-1].by == "" {
		if _, ok := cur.(map[string]any); ok {
			for _, k := range sortedKeys(wm) {
				if err := e.apply(yamlChange{path: append(slices.Clone(ch.path), yamlStep{key: k}), value: wm[k]}); err != nil {
					return err
				}
			}
			return nil
		}
	}
	next := putPath(cloneMap(e.data), ch.path, ch.value).(map[string]any)
	if last := ch.path[len(ch.path)-1]; last.by != "" && !there {
		v, _ := lookupPath(next, ch.path[:len(ch.path)-1])
		list := v.([]any)
		if i := entryIndex(list, yamlStep{ch.before, last.by}); i >= 0 {
			added := list[len(list)-1]
			copy(list[i+1:], list[i:len(list)-1])
			list[i] = added
		}
	}
	return e.commit(ch.path, nil, next)
}

// changeList turns the list at path into want entry by entry, so that those
// that stay keep their text and what is said beside them.
func (e *yamlEditor) changeList(path []yamlStep, have, want []any) error {
	have = slices.Clone(have)
	find := func(list []any, v any) int {
		return slices.IndexFunc(list, func(o any) bool { return sameYAML(o, v) })
	}
	set := func(by string, i int, list []any) error {
		p := append(slices.Clone(path), yamlStep{strconv.Itoa(i), by})
		var gone []yamlStep
		if by == byIndex {
			gone = p
			e.moved = i < len(want) && find(want[i:], have[i]) >= 0
			defer func() { e.moved = false }()
		}
		have = list
		return e.commit(p, gone, putPath(cloneMap(e.data), path, cloneValue(list)).(map[string]any))
	}
	for i, w := range want {
		at := find(have[i:], w)
		for ; at > 0; at-- {
			if err := set(byIndex, i, slices.Delete(slices.Clone(have), i, i+1)); err != nil {
				return err
			}
		}
		if at == 0 {
			continue
		}
		if i < len(have) && find(want[i:], have[i]) < 0 {
			old, ok := have[i].(map[string]any)
			if next, isMap := w.(map[string]any); ok && isMap {
				for _, ch := range diffSettings(old, next, append(slices.Clone(path), yamlStep{strconv.Itoa(i), byIndex})) {
					if err := e.apply(ch); err != nil {
						return err
					}
				}
				have[i] = w
				continue
			}
		}
		if err := set(newIndex, i, slices.Insert(slices.Clone(have), i, w)); err != nil {
			return err
		}
	}
	for i := len(have) - 1; i >= len(want); i-- {
		if err := set(byIndex, i, slices.Clone(have[:i])); err != nil {
			return err
		}
	}
	if got, _ := lookupPath(e.data, path); !sameYAML(got, want) {
		return errNotInPlace
	}
	return nil
}

// remove deletes path, and the blocks it leaves with nothing in them. A
// provider stays: an entry without settings of its own is still an entry.
func (e *yamlEditor) remove(path []yamlStep) error {
	up := path
	for len(up) > 1 {
		parent, _ := lookupPath(e.data, up[:len(up)-1])
		if sizeOf(parent) > 1 {
			break
		}
		if len(up) == 3 && up[0].key == "providers" {
			up = up[:2]
			return e.commit(up, nil, putPath(cloneMap(e.data), up, map[string]any{}).(map[string]any))
		}
		up = up[:len(up)-1]
	}
	err := e.commit(up, path, dropPath(cloneMap(e.data), up).(map[string]any))
	if err != nil && len(up) < len(path) && e.commit(path, path, dropPath(cloneMap(e.data), path).(map[string]any)) == nil {
		return nil // brackets with a comment in them stay, empty
	}
	return err
}

// commit puts next, which differs from the file at path alone, into the text.
// gone is what is deleted, nil when a value is set; path is then gone or the
// block it leaves empty.
func (e *yamlEditor) commit(path, gone []yamlStep, next map[string]any) error {
	was := splitYAML(e.text)
	if err := was.parse(); err != nil {
		return err
	}
	fail := func(err error) error {
		if errors.Is(err, errNotInPlace) {
			err = was.why(path)
		}
		return fmt.Errorf("%s: %w", spellPath(path), err)
	}
	// A value in a block at the very end depends on whether a line break
	// follows it. Where that is in the way, the file gets its last line break,
	// or the block says that it has none (|-).
	for _, end := range []struct{ close, strip bool }{{}, {close: true}, {strip: true}, {close: true, strip: true}} {
		t := splitYAML(e.text)
		if !t.open && (end.close || end.strip) {
			break
		}
		if end.strip && !t.stripLast() {
			break
		}
		if err := t.edit(path, gone, next); err != nil {
			return fail(err)
		}
		if end.close {
			t.open = false
		}
		text := t.String()
		if got, err := decodeYAMLMap([]byte(text)); err != nil || !sameYAML(got, next) {
			continue
		}
		emptied := gone
		if e.moved {
			emptied = nil
		} else if gone == nil {
			old, _ := lookupPath(e.data, path)
			if v, _ := lookupPath(next, path); sizeOf(v) == 0 || reflect.TypeOf(v) != reflect.TypeOf(old) {
				emptied = path // nothing of the old value stays, nor what it said
			}
		}
		if err := was.lostComment(splitYAML(text), emptied); err != nil {
			return fail(err)
		}
		e.text, e.data = text, next
		return nil
	}
	return fail(errNotInPlace)
}

// sameYAML is reflect.DeepEqual for what the parser gives, where a .nan is
// equal to itself.
func sameYAML(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) || (x == nil) != (y == nil) {
			return false
		}
		for k, v := range x {
			if w, there := y[k]; !there || !sameYAML(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		return ok && (x == nil) == (y == nil) && slices.EqualFunc(x, y, sameYAML)
	case float64:
		if y, ok := b.(float64); ok && math.IsNaN(x) && math.IsNaN(y) {
			return true
		}
	}
	return reflect.DeepEqual(a, b)
}

func sizeOf(v any) int {
	switch t := v.(type) {
	case map[string]any:
		return len(t)
	case []any:
		return len(t)
	}
	return 0
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// entryIndex finds the entry of list a step names, -1 when it has none.
func entryIndex(list []any, s yamlStep) int {
	if s.by == byIndex || s.by == newIndex {
		if i, err := strconv.Atoi(s.key); err == nil && i < len(list) {
			return i
		}
		return -1
	}
	return slices.IndexFunc(list, func(v any) bool {
		m, _ := v.(map[string]any)
		name, ok := m[s.by].(string)
		return ok && name == s.key
	})
}

func lookupPath(v any, path []yamlStep) (any, bool) {
	for _, s := range path {
		if s.by != "" {
			list, _ := v.([]any)
			i := entryIndex(list, s)
			if i < 0 {
				return nil, false
			}
			v = list[i]
			continue
		}
		m, _ := v.(map[string]any)
		next, ok := m[s.key]
		if !ok {
			return nil, false
		}
		v = next
	}
	return v, true
}

// putPath is v with value at path; what is missing on the way is made.
func putPath(v any, path []yamlStep, value any) any {
	if len(path) == 0 {
		return value
	}
	s := path[0]
	if s.by != "" {
		list, _ := v.([]any)
		if i := entryIndex(list, s); i >= 0 {
			list[i] = putPath(list[i], path[1:], value)
			return list
		}
		return append(list, putPath(map[string]any{s.by: s.key}, path[1:], value))
	}
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	m[s.key] = putPath(m[s.key], path[1:], value)
	return m
}

func dropPath(v any, path []yamlStep) any {
	s := path[0]
	if s.by != "" {
		list, _ := v.([]any)
		if i := entryIndex(list, s); i >= 0 {
			if len(path) == 1 {
				return slices.Delete(list, i, i+1)
			}
			list[i] = dropPath(list[i], path[1:])
		}
		return list
	}
	if m, _ := v.(map[string]any); m != nil {
		if len(path) == 1 {
			delete(m, s.key)
		} else if sub, ok := m[s.key]; ok {
			m[s.key] = dropPath(sub, path[1:])
		}
	}
	return v
}

// yamlText is a document as lines, each with the line break it had.
type yamlText struct {
	bom   string
	lines [][]rune // the parser counts columns in characters
	eols  []string
	eol   string // the file's own
	open  bool   // the last line has no line break
	doc   yaml.Node
}

// The line breaks the YAML parser counts.
var yamlBreak = regexp.MustCompile("\r\n|[\r\n\u0085\u2028\u2029]")

func splitYAML(text string) *yamlText {
	t := &yamlText{eol: "\n"}
	if strings.HasPrefix(text, "\ufeff") {
		t.bom, text = "\ufeff", strings.TrimPrefix(text, "\ufeff")
	}
	at := 0
	for _, m := range yamlBreak.FindAllStringIndex(text, -1) {
		t.lines, t.eols = append(t.lines, []rune(text[at:m[0]])), append(t.eols, text[m[0]:m[1]])
		at = m[1]
	}
	if len(t.eols) > 0 {
		t.eol = t.eols[0]
	}
	if at < len(text) {
		t.lines, t.eols, t.open = append(t.lines, []rune(text[at:])), append(t.eols, ""), true
	}
	return t
}

func (t *yamlText) String() string {
	var b strings.Builder
	b.WriteString(t.bom)
	for i, line := range t.lines {
		b.WriteString(string(line))
		switch last := i == len(t.lines)-1; {
		case last && t.open:
		case t.eols[i] == "":
			b.WriteString(t.eol)
		default:
			b.WriteString(t.eols[i])
		}
	}
	return b.String()
}

// splice replaces the lines from..to (exclusive) by the given ones.
func (t *yamlText) splice(from, to int, lines []string) {
	runes := make([][]rune, len(lines))
	eols := make([]string, len(lines))
	for i, l := range lines {
		runes[i] = []rune(l)
	}
	if len(lines) > 0 && to > from {
		eols[0] = t.eols[from]
	}
	t.lines = slices.Replace(t.lines, from, to, runes...)
	t.eols = slices.Replace(t.eols, from, to, eols...)
}

func (t *yamlText) parse() error {
	t.doc = yaml.Node{}
	return yaml.Unmarshal([]byte(strings.TrimPrefix(t.String(), t.bom)), &t.doc)
}

// why says what about the value at path is in the way of changing it, and on
// which line.
func (t *yamlText) why(path []yamlStep) error {
	name := func(n *yaml.Node) string {
		switch {
		case n.Kind == yaml.AliasNode:
			return "is the alias *" + n.Value
		case n.Anchor != "":
			return "has the anchor &" + n.Anchor
		case n.Style&yaml.TaggedStyle != 0:
			return "has the tag " + n.Tag
		case n.Kind == yaml.MappingNode && pairIndex(n, "<<") >= 0:
			return "takes keys from an alias (<<)"
		}
		return ""
	}
	n, last := (*yaml.Node)(nil), (*yaml.Node)(nil)
	if len(t.doc.Content) == 1 {
		n = t.doc.Content[0]
	}
	for i := 0; n != nil; i++ {
		last = n
		if what := name(n); what != "" {
			return fmt.Errorf("line %d: the value %s", n.Line, what)
		}
		if i == len(path) {
			break
		}
		next := (*yaml.Node)(nil)
		if s := path[i]; s.by != "" && n.Kind == yaml.SequenceNode {
			if at := seqEntry(n, s); at >= 0 {
				next = n.Content[at]
			}
		} else if s.by == "" && n.Kind == yaml.MappingNode {
			if at := pairIndex(n, s.key); at >= 0 {
				next = n.Content[at+1]
			}
		}
		n = next
	}
	if last == nil {
		return errNotInPlace
	}
	var under func(*yaml.Node) error
	under = func(n *yaml.Node) error {
		if what := name(n); what != "" {
			return fmt.Errorf("line %d: a value in it %s", n.Line, what)
		}
		for _, c := range n.Content {
			if err := under(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := under(last); err != nil {
		return err
	}
	if last.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return fmt.Errorf("line %d: the block scalar is %w", last.Line, errNotInPlace)
	}
	return fmt.Errorf("line %d: %w", last.Line, errNotInPlace)
}

// edit makes the text say next at path; see yamlEditor.commit.
func (t *yamlText) edit(path, gone []yamlStep, next map[string]any) error {
	if err := t.parse(); err != nil {
		return err
	}
	at := func(n int) any { v, _ := lookupPath(next, path[:n]); return v }

	var node *yaml.Node
	if len(t.doc.Content) == 1 {
		node = t.doc.Content[0]
	}
	if node == nil || (node.ShortTag() == "!!null" && node.Value == "") {
		// Nothing but comments, perhaps.
		lines, err := t.renderPair(path[0].key, toYAMLNode(at(1)), 0)
		if err != nil {
			return err
		}
		t.splice(len(t.lines), len(t.lines), lines)
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return errNotInPlace
	}
	if isFlow(node) {
		return t.editFlow(node, path, gone != nil, next)
	}

	for i, s := range path {
		last := i == len(path)-1
		if s.by != "" {
			item := seqEntry(node, s)
			if item < 0 {
				list, _ := at(i).([]any)
				return t.insertItem(node, entryIndex(list, s), at(i+1))
			}
			from, to := t.itemLines(node, item)
			if last && gone != nil {
				t.splice(from, to, nil)
				return nil
			}
			entry := node.Content[item]
			if last || entry.Kind != yaml.MappingNode {
				lines, err := t.renderItem(node, at(i+1))
				if err != nil {
					return err
				}
				t.splice(from, to, lines)
				return nil
			}
			if isFlow(entry) {
				return t.editFlow(entry, path[i+1:], gone != nil, at(i+1))
			}
			node = entry
			continue
		}

		p := pairIndex(node, s.key)
		if p < 0 {
			if gone != nil {
				return errNotInPlace // it comes from an anchor
			}
			return t.insertPair(node, s.key, at(i+1))
		}
		key, value := node.Content[p], node.Content[p+1]
		if last && gone != nil {
			return t.deletePair(node, p, gone[len(path):])
		}
		if last {
			return t.setValue(key, value, at(i+1))
		}
		if isFlow(value) && len(value.Content) > 0 {
			return t.editFlow(value, path[i+1:], gone != nil, at(i+1))
		}
		if want := yaml.MappingNode; (path[i+1].by == "" && value.Kind == want) || (path[i+1].by != "" && value.Kind == yaml.SequenceNode) {
			if len(value.Content) > 0 {
				node = value
				continue
			}
		}
		return t.setValue(key, value, at(i+1))
	}
	return nil
}

func isFlow(n *yaml.Node) bool { return n.Style&yaml.FlowStyle != 0 }

func pairIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func seqEntry(seq *yaml.Node, s yamlStep) int {
	if s.by == byIndex || s.by == newIndex {
		if i, err := strconv.Atoi(s.key); s.by == byIndex && err == nil && i < len(seq.Content) {
			return i
		}
		return -1
	}
	return slices.IndexFunc(seq.Content, func(n *yaml.Node) bool {
		if n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		if n.Kind != yaml.MappingNode {
			return false
		}
		p := pairIndex(n, s.by)
		return p >= 0 && n.Content[p+1].Value == s.key
	})
}

// toYAMLNode is v as nodes, an entry's name before its other fields.
func toYAMLNode(v any) *yaml.Node {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
	nameFirst(&n)
	return &n
}

func nameFirst(n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		for _, by := range []string{"language", "name"} {
			if p := pairIndex(n, by); p > 0 {
				pair := slices.Clone(n.Content[p : p+2])
				n.Content = append(pair, slices.Delete(n.Content, p, p+2)...)
			}
		}
	}
	for _, c := range n.Content {
		nameFirst(c)
	}
}

// encodeLines encodes n as this file would, by its own indentation.
func encodeLines(n *yaml.Node, indent int) ([]string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n"), nil
}

// shift puts the lines col characters to the right; an empty line stays empty.
func shift(lines []string, col int) []string {
	pad := strings.Repeat(" ", col)
	for i, l := range lines {
		if l != "" {
			lines[i] = pad + l
		}
	}
	return lines
}

func (t *yamlText) indent() int {
	return indentOf([]byte(strings.TrimPrefix(t.String(), t.bom)))
}

func (t *yamlText) renderPair(key string, value *yaml.Node, col int) ([]string, error) {
	lines, err := encodeLines(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{toYAMLNode(key), value}}, t.indent())
	return shift(lines, col), err
}

func (t *yamlText) renderItem(seq *yaml.Node, v any) ([]string, error) {
	lines, err := encodeLines(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{toYAMLNode(v)}}, 2)
	return shift(lines, seq.Column-1), err
}

func (t *yamlText) insertPair(m *yaml.Node, key string, v any) error {
	lines, err := t.renderPair(key, toYAMLNode(v), m.Content[0].Column-1)
	if err != nil {
		return err
	}
	_, end := t.pairLines(m, len(m.Content)-2)
	t.splice(end, end, lines)
	return nil
}

// insertItem adds v to a block list as its i-th entry.
func (t *yamlText) insertItem(seq *yaml.Node, i int, v any) error {
	lines, err := t.renderItem(seq, v)
	if err != nil {
		return err
	}
	place, _ := t.itemLines(seq, 0)
	if i > 0 {
		_, place = t.itemLines(seq, i-1)
	} else {
		// Above the comment over the first entry, which is that entry's.
		for place > 0 && strings.HasPrefix(strings.TrimSpace(string(t.lines[place-1])), "#") {
			place--
		}
	}
	t.splice(place, place, lines)
	return nil
}

// deletePair removes the lines of a mapping's pair. below is what was to be
// deleted under it when the pair goes because nothing is left in it: the
// comments beside that stay.
func (t *yamlText) deletePair(m *yaml.Node, p int, below []yamlStep) error {
	key := m.Content[p]
	from, to := t.pairLines(m, p)
	if strings.TrimSpace(string(t.lines[from][:key.Column-1])) != "" {
		// On the line of a list's dash, which the next pair takes over.
		if p+2 >= len(m.Content) || m.Content[p+2].Line-1 < to {
			return errNotInPlace
		}
		n := m.Content[p+2]
		line := string(t.lines[from][:key.Column-1]) + string(t.lines[n.Line-1][n.Column-1:])
		kept := []string{line}
		for i := to; i < n.Line-1; i++ {
			kept = append(kept, string(t.lines[i]))
		}
		t.splice(from, n.Line, kept)
		return nil
	}
	goneFrom, goneTo := from, to
	if len(below) > 0 {
		goneFrom, goneTo = t.linesBelow(m.Content[p+1], below, from, to)
	}
	said := map[int]string{}
	for _, c := range t.comments() {
		said[c.line] = c.text
	}
	for i := to - 1; i >= from; i-- {
		if text, ok := said[i]; ok && (i < goneFrom || i >= goneTo) {
			if !strings.HasPrefix(strings.TrimSpace(string(t.lines[i])), "#") {
				t.splice(i, i+1, shift([]string{text}, key.Column-1))
			}
			continue
		}
		t.splice(i, i+1, nil)
	}
	return nil
}

// linesBelow are the lines of path under node; from, to when they have none of
// their own.
func (t *yamlText) linesBelow(node *yaml.Node, path []yamlStep, from, to int) (int, int) {
	for _, s := range path {
		if isFlow(node) || len(node.Content) == 0 {
			break
		}
		if s.by != "" {
			i := seqEntry(node, s)
			if node.Kind != yaml.SequenceNode || i < 0 {
				break
			}
			from, to = t.itemLines(node, i)
			node = node.Content[i]
			continue
		}
		p := pairIndex(node, s.key)
		if node.Kind != yaml.MappingNode || p < 0 {
			break
		}
		from, to = t.pairLines(node, p)
		node = node.Content[p+1]
	}
	return from, to
}

// setValue replaces the value of a pair. A comment after it on the key's line
// stays.
func (t *yamlText) setValue(key, old *yaml.Node, v any) error {
	node := toYAMLNode(v)
	if len(old.Content) > 0 && isFlow(old) && node.Kind == old.Kind && len(node.Content) > 0 {
		flowAll(node)
	}
	return t.putNode(key, old, node)
}

// putNode writes node as the value of key, where old is.
func (t *yamlText) putNode(key, old, node *yaml.Node) error {
	if old.Anchor != "" || old.Style&yaml.TaggedStyle != 0 || key.Kind != yaml.ScalarNode {
		return errNotInPlace
	}
	keepQuotes(old, node)
	first := key.Line - 1
	colon, ok := t.colonAfter(key)
	if !ok {
		return errNotInPlace
	}
	keyLine := t.lines[first]
	suffix, end := "", first+1
	switch {
	case old.Kind == yaml.ScalarNode && old.Value == "" && old.Style == 0:
		suffix = string(keyLine[colon+1:]) // nothing there but a comment
	case old.Line-1 > first || old.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		if old.Line-1 > first {
			suffix = string(keyLine[colon+1:])
		} else if _, rest, ok := strings.Cut(string(keyLine[colon+1:]), t.blockHeader(old)); ok {
			suffix = rest
		}
		end = t.contentEnd(old, key.Column-1, first)
	default:
		line, col, ok := t.tokenEnd(old)
		if !ok {
			end = t.contentEnd(old, key.Column-1, first)
			break
		}
		suffix, end = string(t.lines[line][col:]), line+1
	}
	if s := strings.TrimSpace(suffix); s == "" {
		suffix = ""
	} else if !strings.HasPrefix(s, "#") {
		return errNotInPlace
	} else if suffix[0] != ' ' && suffix[0] != '\t' {
		suffix = " " + suffix
	}
	lines, err := encodeLines(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "k"}, node}}, t.indent())
	if err != nil {
		return err
	}
	head := strings.TrimPrefix(lines[0], "k:")
	body := shift(lines[1:], key.Column-1)
	t.splice(first, end, append([]string{string(keyLine[:colon+1]) + head + suffix}, body...))
	return nil
}

// editFlow makes the change inside a {…} or […] and leaves the rest of it, its
// comments too, as it stands. data is what node says after the change.
func (t *yamlText) editFlow(node *yaml.Node, path []yamlStep, del bool, data any) error {
	for {
		s := path[0]
		seq := node.Kind == yaml.SequenceNode
		if open := t.runeAt(node); node.Anchor != "" || (open != '{' && open != '[') || seq != (s.by != "") {
			return errNotInPlace
		}
		child, _ := lookupPath(data, path[:1])
		var i int
		if seq {
			i = seqEntry(node, s)
		} else if i = pairIndex(node, s.key); i >= 0 {
			i /= 2
		}
		switch {
		case i < 0 && del:
			return errNotInPlace // it comes from an anchor
		case i < 0 && seq:
			list, _ := data.([]any)
			return t.flowInsert(node, entryIndex(list, s), "", child)
		case i < 0:
			return t.flowInsert(node, len(node.Content)/2, s.key, child)
		case len(path) == 1 && del:
			return t.flowDelete(node, i)
		}
		key, value := flowEntry(node, i)
		if len(path) > 1 && isFlow(value) && len(value.Content) > 0 {
			node, path, data = value, path[1:], child
			continue
		}
		if len(path) > 1 && value.Kind == yaml.AliasNode {
			return errNotInPlace
		}
		return t.flowReplace(key, value, child)
	}
}

// place is a position in the text: before the character at col of line.
type place struct{ line, col int }

func (t *yamlText) runeAt(n *yaml.Node) rune {
	if l := t.lines[n.Line-1]; n.Column-1 < len(l) {
		return l[n.Column-1]
	}
	return 0
}

// flowEntry is the i-th entry of a collection in brackets; key is nil in a list.
func flowEntry(node *yaml.Node, i int) (key, value *yaml.Node) {
	if node.Kind == yaml.SequenceNode {
		return nil, node.Content[i]
	}
	return node.Content[2*i], node.Content[2*i+1]
}

func flowLen(node *yaml.Node) int {
	if node.Kind == yaml.SequenceNode {
		return len(node.Content)
	}
	return len(node.Content) / 2
}

// flowSpan is where the text of an entry begins and ends.
func (t *yamlText) flowSpan(key, value *yaml.Node) (from, to place, ok bool) {
	first := value
	if key != nil {
		first = key
	}
	from = place{first.Line - 1, first.Column - 1}
	if key != nil && value.Kind == yaml.ScalarNode && value.Value == "" && value.Style == 0 {
		// No value: up to the colon, if there is one.
		line, col, ok := t.tokenEnd(key)
		if c, colon := t.colonAfter(key); colon {
			col = c + 1
		}
		return from, place{line, col}, ok
	}
	line, col, ok := t.tokenEnd(value)
	return from, place{line, col}, ok
}

// replace puts text, one line, in the place of what is between from and to.
func (t *yamlText) replace(from, to place, text string) {
	line := string(t.lines[from.line][:from.col]) + text + string(t.lines[to.line][to.col:])
	eol := t.eols[to.line]
	t.lines = slices.Replace(t.lines, from.line, to.line+1, []rune(line))
	t.eols = slices.Replace(t.eols, from.line, to.line+1, eol)
}

// flowText spells v, with its key when there is one, for a place in brackets.
func (t *yamlText) flowText(key string, v *yaml.Node) (string, error) {
	n := &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{v}}
	if key != "" {
		n = &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{toYAMLNode(key), v}}
	}
	flowAll(n)
	lines, err := encodeLines(n, 2)
	if err != nil {
		return "", err
	}
	if len(lines) != 1 {
		return "", errNotInPlace
	}
	return lines[0][1 : len(lines[0])-1], nil
}

func (t *yamlText) flowReplace(key, value *yaml.Node, v any) error {
	_, to, ok := t.flowSpan(key, value)
	if !ok {
		return errNotInPlace
	}
	node := toYAMLNode(v)
	keepQuotes(value, node)
	text, err := t.flowText("", node)
	if err != nil {
		return err
	}
	from := place{value.Line - 1, value.Column - 1}
	if key != nil && value.Kind == yaml.ScalarNode && value.Value == "" && value.Style == 0 {
		from, text = to, " "+text
		if _, colon := t.colonAfter(key); !colon {
			text = ":" + text
		}
	}
	t.replace(from, to, text)
	return nil
}

// comma finds the comma between two places, comments left out.
func (t *yamlText) comma(from, to place) (place, bool) {
	for p := from; p.line <= to.line; p = (place{p.line + 1, 0}) {
		for l := t.lines[p.line]; p.col < len(l) && (p.line < to.line || p.col < to.col) && l[p.col] != '#'; p.col++ {
			if l[p.col] == ',' {
				return p, true
			}
		}
	}
	return place{}, false
}

// flowInsert adds an entry as the i-th one.
func (t *yamlText) flowInsert(node *yaml.Node, i int, key string, v any) error {
	text, err := t.flowText(key, toYAMLNode(v))
	if err != nil {
		return err
	}
	line, col, ok := t.tokenEnd(node)
	if !ok {
		return errNotInPlace
	}
	end, n := place{line, col - 1}, flowLen(node)
	if i < n {
		at, _, _ := t.flowSpan(flowEntry(node, i))
		t.replace(at, at, text+", ")
		return nil
	}
	if n == 0 {
		t.replace(end, end, text)
		return nil
	}
	first, last, ok := t.flowSpan(flowEntry(node, n-1))
	if !ok {
		return errNotInPlace
	}
	after, trailing := t.comma(last, end)
	if last.line == end.line {
		if trailing {
			t.replace(place{after.line, after.col + 1}, place{after.line, after.col + 1}, " "+text)
		} else {
			t.replace(last, last, ", "+text)
		}
		return nil
	}
	// The bracket is on a line of its own, and so is the new entry; what is
	// said after the last one stays with it.
	if strings.TrimSpace(string(t.lines[end.line][:end.col])) != "" {
		t.replace(end, end, text+" ")
	} else {
		in := end.col + t.indent()
		if indentation(t.lines[first.line]) == first.col {
			in = first.col
		}
		t.splice(end.line, end.line, []string{strings.Repeat(" ", in) + text})
	}
	if !trailing {
		t.replace(last, last, ",")
	}
	return nil
}

// flowDelete takes the i-th entry out, with its comma and what is said after
// it when it has the line to itself.
func (t *yamlText) flowDelete(node *yaml.Node, i int) error {
	line, col, ok := t.tokenEnd(node)
	from, to, spanned := t.flowSpan(flowEntry(node, i))
	if !ok || !spanned {
		return errNotInPlace
	}
	end := place{line, col - 1}
	if i+1 < flowLen(node) {
		end, _, _ = t.flowSpan(flowEntry(node, i+1))
	}
	comma, found := t.comma(to, end)
	if found {
		to = place{comma.line, comma.col + 1}
	}
	var before place
	if i > 0 {
		if _, before, ok = t.flowSpan(flowEntry(node, i-1)); !ok {
			return errNotInPlace
		}
	}
	rest := strings.TrimLeft(string(t.lines[to.line][to.col:]), " \t")
	if strings.HasPrefix(rest, "#") && (i == 0 || before.line < from.line) {
		rest = ""
	}
	head := string(t.lines[from.line][:from.col])
	if strings.HasPrefix(rest, "#") && (!found || !strings.HasSuffix(head, " ")) {
		rest = " " + rest
	}
	switch {
	case strings.TrimSpace(head) == "" && rest == "":
		t.lines = slices.Delete(t.lines, from.line, to.line+1)
		t.eols = slices.Delete(t.eols, from.line, to.line+1)
	default:
		if rest == "" {
			from.col = len([]rune(strings.TrimRight(head, " \t")))
		}
		to.col = len(t.lines[to.line])
		t.replace(from, to, rest)
	}
	if !found && i > 0 {
		// The one before is the last now.
		if comma, ok := t.comma(before, from); ok {
			until := place{comma.line, comma.col + 1}
			if comma.line == from.line {
				until.col = max(until.col, from.col)
			}
			t.replace(comma, until, "")
		}
	}
	return nil
}

// keepQuotes has a new string in the quotes of the old one.
func keepQuotes(old, node *yaml.Node) {
	if old.Kind == yaml.ScalarNode && node.Kind == yaml.ScalarNode && node.ShortTag() == "!!str" && !strings.Contains(node.Value, "\n") {
		if quoted := old.Style & (yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle); quoted != 0 {
			node.Style = quoted
		}
	}
}

func flowAll(n *yaml.Node) {
	if n.Kind != yaml.ScalarNode {
		n.Style = yaml.FlowStyle
	} else if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		n.Style = yaml.DoubleQuotedStyle
	}
	for _, c := range n.Content {
		flowAll(c)
	}
}

// pairLines are the lines of a block mapping's pair, itemLines those of a
// block list's item: from its first line to the one after its last, the blank
// lines and the comments that follow it left out.
func (t *yamlText) pairLines(m *yaml.Node, p int) (from, to int) {
	key := m.Content[p]
	return key.Line - 1, t.contentEnd(m.Content[p+1], key.Column-1, key.Line-1)
}

func (t *yamlText) itemLines(seq *yaml.Node, i int) (from, to int) {
	col := seq.Column - 1
	from = seq.Content[i].Line - 1
	for from > seq.Line-1 && !t.dashAt(from, col) {
		from--
	}
	return from, t.contentEnd(seq.Content[i], col, from)
}

func (t *yamlText) dashAt(line, col int) bool {
	l := t.lines[line]
	return indentation(l) == col && col < len(l) && l[col] == '-' && (col+1 == len(l) || l[col+1] == ' ' || l[col+1] == '\t')
}

func indentation(line []rune) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

// contentEnd is the line after the last one of value, which belongs to the
// key or dash at column col of line first.
func (t *yamlText) contentEnd(value *yaml.Node, col, first int) int {
	end := max(first, t.lastTokenLine(value)) + 1
	list := value.Kind == yaml.SequenceNode && !isFlow(value) && value.Column-1 == col
	for i := end; i < len(t.lines); i++ {
		if strings.TrimSpace(string(t.lines[i])) == "" {
			continue
		}
		in := indentation(t.lines[i])
		if in > col || (list && t.dashAt(i, col)) {
			end = i + 1
			continue
		}
		if in < len(t.lines[i]) && t.lines[i][in] == '#' {
			continue
		}
		break
	}
	if s := lastScalar(value); s != nil && strings.Contains(t.blockHeader(s), "+") {
		for end < len(t.lines) && strings.TrimSpace(string(t.lines[end])) == "" {
			end++ // blank lines that are part of the value
		}
	}
	return end
}

func lastScalar(n *yaml.Node) *yaml.Node {
	for n.Kind != yaml.ScalarNode {
		if len(n.Content) == 0 {
			return nil
		}
		n = n.Content[len(n.Content)-1]
	}
	return n
}

// blockHeader is the "|", ">2-" and so on of a block scalar, "" for another node.
func (t *yamlText) blockHeader(n *yaml.Node) string {
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 || n.Line < 1 || n.Line > len(t.lines) || n.Column > len(t.lines[n.Line-1]) {
		return ""
	}
	for _, f := range strings.Fields(string(t.lines[n.Line-1][n.Column-1:])) {
		if f[0] == '|' || f[0] == '>' {
			return f
		}
	}
	return ""
}

// stripLast has the block scalar the file ends in say that no line break
// follows its text; false when it does not end in one.
func (t *yamlText) stripLast() bool {
	if t.parse() != nil {
		return false
	}
	n := lastScalar(&t.doc)
	if n == nil {
		return false
	}
	head := t.blockHeader(n)
	if head == "" || strings.Contains(head, "-") {
		return false
	}
	line := string(t.lines[n.Line-1])
	at := strings.LastIndex(line[:len(string(t.lines[n.Line-1][:n.Column-1]))+strings.Index(string(t.lines[n.Line-1][n.Column-1:]), head)+len(head)], head)
	t.lines[n.Line-1] = []rune(line[:at] + strings.Trim(head, "+") + "-" + line[at+len(head):])
	return true
}

type yamlComment struct {
	line int
	text string
}

// comments lists every comment of the text: the parser drops some of those in
// brackets. The document has to be parsed.
func (t *yamlText) comments() []yamlComment {
	type span struct{ from, to place }
	var quoted []span
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			at := place{n.Line - 1, n.Column - 1}
			if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
				l := t.lines[at.line]
				for at.col < len(l) && (l[at.col] == '&' || l[at.col] == '!') { // an anchor or a tag first
					for at.col < len(l) && l[at.col] != ' ' {
						at.col++
					}
					for at.col < len(l) && l[at.col] == ' ' {
						at.col++
					}
				}
				if at.col < len(l) {
					if line, col, ok := t.quoteEnd(at.line, at.col); ok {
						quoted = append(quoted, span{at, place{line, col}})
					}
				}
			} else if t.blockHeader(n) != "" {
				quoted = append(quoted, span{place{at.line + 1, 0}, place{t.blockEnd(n), 0}})
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&t.doc)
	var out []yamlComment
	for i, l := range t.lines {
		for col, c := range l {
			if c != '#' || col > 0 && l[col-1] != ' ' && l[col-1] != '\t' {
				continue
			}
			if slices.ContainsFunc(quoted, func(s span) bool {
				return (i > s.from.line || i == s.from.line && col >= s.from.col) && (i < s.to.line || i == s.to.line && col < s.to.col)
			}) {
				continue
			}
			out = append(out, yamlComment{i, strings.TrimSpace(string(l[col:]))})
			break
		}
	}
	return out
}

// blockEnd is the line after the text of a block scalar.
func (t *yamlText) blockEnd(n *yaml.Node) int {
	deeper := 0 // spaces that are part of the value's first line
	for _, l := range strings.Split(n.Value, "\n") {
		if strings.TrimSpace(l) != "" {
			deeper = len(l) - len(strings.TrimLeft(l, " "))
			break
		}
	}
	col := -1
	end := n.Line
	for ; end < len(t.lines); end++ {
		if strings.TrimSpace(string(t.lines[end])) == "" {
			continue
		}
		in := indentation(t.lines[end])
		if col < 0 {
			if strings.TrimSpace(n.Value) == "" {
				break
			}
			col = in - deeper
		}
		if in < col {
			break
		}
	}
	return end
}

// lostComment reports a comment of t that next does not have, other than those
// on the lines of what was deleted, or one it has twice.
func (t *yamlText) lostComment(next *yamlText, gone []yamlStep) error {
	if err := next.parse(); err != nil {
		return err
	}
	left := map[string]int{}
	for _, c := range next.comments() {
		left[c.text]++
	}
	from, to := -1, -1
	if gone != nil {
		from, to = t.linesOf(gone)
	}
	were := t.comments()
	// Those that may go are counted last: another may say the same.
	slices.SortStableFunc(were, func(a, b yamlComment) int {
		in := func(c yamlComment) int {
			if c.line >= from && c.line < to {
				return 1
			}
			return 0
		}
		return in(a) - in(b)
	})
	for _, c := range were {
		if left[c.text]--; left[c.text] < 0 && (c.line < from || c.line >= to) {
			return fmt.Errorf("line %d: the comment there would be lost", c.line+1)
		}
	}
	for _, n := range left {
		if n > 0 {
			return errNotInPlace
		}
	}
	return nil
}

// linesOf are the lines of the value at path with its key or dash.
func (t *yamlText) linesOf(path []yamlStep) (from, to int) {
	if len(t.doc.Content) != 1 {
		return -1, -1
	}
	node := t.doc.Content[0]
	for _, s := range path {
		i := -1
		if s.by != "" && node.Kind == yaml.SequenceNode {
			i = seqEntry(node, s)
		} else if s.by == "" && node.Kind == yaml.MappingNode {
			i = pairIndex(node, s.key)
		}
		if i < 0 {
			break
		}
		switch {
		case isFlow(node):
			if node.Kind == yaml.MappingNode {
				i /= 2
			}
			key, value := flowEntry(node, i)
			a, b, ok := t.flowSpan(key, value)
			if !ok {
				return from, to
			}
			from, to, node = a.line, b.line+1, value
		case s.by != "":
			from, to = t.itemLines(node, i)
			node = node.Content[i]
		default:
			from, to = t.pairLines(node, i)
			node = node.Content[i+1]
		}
	}
	return from, to
}

// lastTokenLine is the last line of the brackets and quotes under n, which may
// close to the left of the block they are in.
func (t *yamlText) lastTokenLine(n *yaml.Node) int {
	last := n.Line - 1
	if isFlow(n) || n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		if line, _, ok := t.tokenEnd(n); ok {
			return line
		}
		return last
	}
	for _, c := range n.Content {
		last = max(last, t.lastTokenLine(c))
	}
	return last
}

// colonAfter is the column of the colon that ends a key.
func (t *yamlText) colonAfter(key *yaml.Node) (int, bool) {
	line, col, ok := t.tokenEnd(key)
	if !ok || line != key.Line-1 {
		return 0, false
	}
	for l := t.lines[line]; col < len(l); col++ {
		if l[col] == ':' {
			return col, true
		}
		if l[col] != ' ' {
			break
		}
	}
	return 0, false
}

// tokenEnd is where the text of a node on one line, or in brackets or quotes,
// ends; ok is false for one that is written otherwise.
func (t *yamlText) tokenEnd(n *yaml.Node) (line, col int, ok bool) {
	line, col = n.Line-1, n.Column-1
	if line < 0 || line >= len(t.lines) || col >= len(t.lines[line]) {
		return 0, 0, false
	}
	switch l := t.lines[line]; {
	case n.Kind == yaml.AliasNode:
		return line, col + 1 + len([]rune(n.Value)), true
	case isFlow(n):
		return t.closing(line, col)
	case n.Kind != yaml.ScalarNode:
		return 0, 0, false
	case n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0:
		return t.quoteEnd(line, col)
	default:
		v := []rune(n.Value)
		if col+len(v) > len(l) || !slices.Equal(l[col:col+len(v)], v) {
			return 0, 0, false
		}
		return line, col + len(v), true
	}
}

// quoteEnd is the place after the quote that closes the one at line, col.
func (t *yamlText) quoteEnd(line, col int) (int, int, bool) {
	quote := t.lines[line][col]
	if quote != '"' && quote != '\'' {
		return 0, 0, false
	}
	for col++; line < len(t.lines); line, col = line+1, 0 {
		for l := t.lines[line]; col < len(l); col++ {
			switch {
			case quote == '"' && l[col] == '\\':
				col++
			case l[col] == quote && quote == '\'' && col+1 < len(l) && l[col+1] == quote:
				col++
			case l[col] == quote:
				return line, col + 1, true
			}
		}
	}
	return 0, 0, false
}

// closing is the place after the bracket that closes the one at line, col.
func (t *yamlText) closing(line, col int) (int, int, bool) {
	depth, fresh := 0, true // fresh: a quote here opens a quoted value
	for ; line < len(t.lines); line, col = line+1, 0 {
		for col < len(t.lines[line]) {
			l := t.lines[line]
			switch c := l[col]; {
			case (c == '"' || c == '\'') && fresh:
				var ok bool
				if line, col, ok = t.quoteEnd(line, col); !ok {
					return 0, 0, false
				}
				fresh = false
				continue
			case c == '#' && (col == 0 || l[col-1] == ' ' || l[col-1] == '\t'):
				col = len(l)
				continue
			case c == '[' || c == '{':
				depth, fresh = depth+1, true
			case c == ']' || c == '}':
				if depth, fresh = depth-1, false; depth == 0 {
					return line, col + 1, true
				}
			case c == ',' || c == ':':
				fresh = true
			case c != ' ' && c != '\t':
				fresh = false
			}
			col++
		}
	}
	return 0, 0, false
}

// indentOf is the indentation the file already uses for nested keys, so what
// is added looks like the rest; 2 when it has no nesting to go by.
func indentOf(data []byte) int {
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if n := len(line) - len(trimmed); n > 0 && strings.TrimSpace(trimmed) != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "- ") {
			return n
		}
	}
	return 2
}
