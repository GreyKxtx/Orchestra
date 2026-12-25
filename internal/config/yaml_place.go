package config

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Where in the text of a YAML file a value, a comment or a token begins and
// ends; yaml_edit.go changes it there.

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
