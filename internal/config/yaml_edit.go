package config

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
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
// set, the entry of a list whose field by is key.
type yamlStep struct{ key, by string }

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

var errNotInPlace = errors.New("it is written in a way this change cannot be put into")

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
	for _, ch := range changes {
		if err := e.apply(ch); err != nil {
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
	if there && reflect.DeepEqual(cur, ch.value) {
		return nil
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
	return e.commit(up, path, dropPath(cloneMap(e.data), up).(map[string]any))
}

// commit puts next, which differs from the file at path alone, into the text.
// gone is what is deleted, nil when a value is set; path is then gone or the
// block it leaves empty.
func (e *yamlEditor) commit(path, gone []yamlStep, next map[string]any) error {
	t := splitYAML(e.text)
	if err := t.edit(path, gone, next); err != nil {
		return fmt.Errorf("%s: %w", spellPath(path), err)
	}
	text := t.String()
	if got, err := decodeYAMLMap([]byte(text)); err != nil || !reflect.DeepEqual(got, next) {
		return fmt.Errorf("%s: %w", spellPath(path), errNotInPlace)
	}
	e.text, e.data = text, next
	return nil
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

// edit makes the text say next at path; see yamlEditor.commit.
func (t *yamlText) edit(path, gone []yamlStep, next map[string]any) error {
	if err := yaml.Unmarshal([]byte(strings.TrimPrefix(t.String(), t.bom)), &t.doc); err != nil {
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
	for i := to - 1; i >= from; i-- {
		inner := strings.TrimSpace(string(t.lines[i]))
		if (i < goneFrom || i >= goneTo) && strings.HasPrefix(inner, "#") {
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
	if old.Kind == yaml.SequenceNode && !isFlow(old) {
		if done, err := t.editScalarList(old, v); done || err != nil {
			return err
		}
	}
	if len(old.Content) > 0 && isFlow(old) && node.Kind == old.Kind && len(node.Content) > 0 && !hasComment(old) {
		flowAll(node)
	}
	return t.putNode(key, old, node)
}

// editScalarList brings a block list of plain values to v by taking lines out
// and adding some at its end; done is false when that does not give v.
func (t *yamlText) editScalarList(seq *yaml.Node, v any) (done bool, err error) {
	want, ok := v.([]any)
	if !ok || len(seq.Content) == 0 {
		return false, nil
	}
	have := make([]any, len(seq.Content))
	for i, n := range seq.Content {
		if n.Kind != yaml.ScalarNode || n.Anchor != "" || n.Decode(&have[i]) != nil {
			return false, nil
		}
	}
	for _, w := range want {
		if sizeOf(w) > 0 || reflect.TypeOf(w) == nil || reflect.TypeOf(w).Kind() == reflect.Map || reflect.TypeOf(w).Kind() == reflect.Slice {
			return false, nil
		}
	}
	kept := 0
	drop := map[int]bool{}
	for i, h := range have {
		if kept < len(want) && want[kept] == h {
			kept++
		} else {
			drop[i] = true
		}
	}
	if kept == 0 {
		return false, nil
	}
	for _, w := range want[kept:] {
		if slices.Contains(have, w) {
			return false, nil // another order
		}
	}
	for i := len(want) - 1; i >= kept; i-- {
		lines, err := t.renderItem(seq, want[i])
		if err != nil {
			return false, err
		}
		_, end := t.itemLines(seq, len(have)-1)
		t.splice(end, end, lines)
	}
	for i := len(have) - 1; i >= 0; i-- {
		if drop[i] {
			from, to := t.itemLines(seq, i)
			t.splice(from, to, nil)
		}
	}
	return true, nil
}

func hasComment(n *yaml.Node) bool {
	return n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" || slices.ContainsFunc(n.Content, hasComment)
}

// putNode writes node as the value of key, where old is.
func (t *yamlText) putNode(key, old, node *yaml.Node) error {
	if old.Anchor != "" || old.Style&yaml.TaggedStyle != 0 || key.Kind != yaml.ScalarNode {
		return errNotInPlace
	}
	if old.Kind == yaml.ScalarNode && node.Kind == yaml.ScalarNode && node.ShortTag() == "!!str" && !strings.Contains(node.Value, "\n") {
		if quoted := old.Style & (yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle); quoted != 0 {
			node.Style = quoted
		}
	}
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

// editFlow makes the change inside a {…} or […], which is then written anew;
// one that holds comments becomes a block, which has room for them. data is
// what node says after the change.
func (t *yamlText) editFlow(node *yaml.Node, path []yamlStep, del bool, data any) error {
	line, col, ok := t.tokenEnd(node)
	if !ok || node.Anchor != "" {
		return errNotInPlace
	}
	commented := hasComment(node)
	if !changeNode(node, path, del, data) {
		return errNotInPlace
	}
	if commented {
		old := *node
		openCommented(node)
		if key := parentKey(&t.doc, node); key != nil {
			return t.putNode(key, &old, node)
		}
		if node != t.doc.Content[0] {
			return errNotInPlace
		}
		lines, err := encodeLines(node, 2)
		if err != nil {
			return err
		}
		t.splice(node.Line-1, line+1, lines)
		return nil
	}
	lines, err := encodeLines(node, 2)
	if err != nil {
		return err
	}
	if len(lines) != 1 {
		return errNotInPlace
	}
	first := node.Line - 1
	t.splice(first, line+1, []string{string(t.lines[first][:node.Column-1]) + lines[0] + string(t.lines[line][col:])})
	return nil
}

// openCommented makes blocks of the brackets that hold comments.
func openCommented(n *yaml.Node) {
	if !hasComment(n) {
		return
	}
	n.Style &^= yaml.FlowStyle
	for _, c := range n.Content {
		openCommented(c)
	}
}

func parentKey(n, child *yaml.Node) *yaml.Node {
	for i, c := range n.Content {
		if c == child {
			if n.Kind == yaml.MappingNode && i%2 == 1 {
				return n.Content[i-1]
			}
			return nil
		}
		if key := parentKey(c, child); key != nil {
			return key
		}
	}
	return nil
}

// changeNode makes the change on the nodes under n; data is what n says after.
func changeNode(n *yaml.Node, path []yamlStep, del bool, data any) bool {
	s := path[0]
	child, _ := lookupPath(data, path[:1])
	at := -1
	switch {
	case s.by != "" && n.Kind == yaml.SequenceNode:
		at = seqEntry(n, s)
	case s.by == "" && n.Kind == yaml.MappingNode:
		if at = pairIndex(n, s.key); at >= 0 {
			at++
		}
	default:
		return false
	}
	value := toYAMLNode(child)
	flowAll(value)
	switch {
	case at < 0 && del:
		return false
	case at < 0 && s.by != "":
		list, _ := data.([]any)
		n.Content = slices.Insert(n.Content, entryIndex(list, s), value)
	case at < 0:
		n.Content = append(n.Content, toYAMLNode(s.key), value)
	case len(path) == 1 && del && s.by != "":
		n.Content = slices.Delete(n.Content, at, at+1)
	case len(path) == 1 && del:
		n.Content = slices.Delete(n.Content, at-1, at+1)
	case len(path) == 1 || !changeNode(n.Content[at], path[1:], del, child):
		if old := n.Content[at]; old.Kind == yaml.ScalarNode && value.Kind == yaml.ScalarNode && value.ShortTag() == "!!str" {
			if quoted := old.Style & (yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle); quoted != 0 && value.Style == 0 {
				value.Style = quoted
			}
			value.LineComment = old.LineComment
		}
		n.Content[at] = value
	}
	return true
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
	return end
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
