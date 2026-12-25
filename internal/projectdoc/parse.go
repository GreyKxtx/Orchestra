package projectdoc

import (
	"regexp"
	"strings"
)

const byteOrderMark = "\ufeff"

// Parse splits a file into topics and the rest. A topic is a second-level
// heading from the list and all under it up to the next heading of the first
// or second level; a heading inside a code block is text. The second heading
// of one topic is other text too. Any input is a document.
func Parse(data []byte) Document {
	text := string(data)
	var d Document
	if strings.HasPrefix(text, byteOrderMark) {
		d.bom, text = byteOrderMark, text[len(byteOrderMark):]
	}
	var (
		f    fence
		cur  part
		body strings.Builder
	)
	flush := func() {
		cur.body = body.String()
		body.Reset()
		if cur.raw() != "" {
			d.parts = append(d.parts, cur)
		}
	}
	for _, raw := range splitLines(text) {
		line := lineText(raw)
		if !f.step(line) {
			if level, title := heading(line); level == 1 || level == 2 {
				id := TopicID("")
				if level == 2 {
					id, _ = topicByTitle(title)
				}
				if id != "" && (cur.topic == id || d.Has(id)) {
					id = ""
				}
				switch {
				case id != "":
					flush()
					cur = part{topic: id, head: raw}
					continue
				case cur.topic != "":
					flush()
					cur = part{}
				}
			}
		}
		body.WriteString(raw)
	}
	flush()
	return d
}

// splitLines cuts s into lines that keep their ends.
func splitLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// lineText is a line without its end.
func lineText(raw string) string {
	return strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
}

var headingRe = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)

// heading reads a line as a heading; level 0 means it is none.
func heading(line string) (level int, title string) {
	m := headingRe.FindStringSubmatch(line)
	if m == nil {
		return 0, ""
	}
	return len(m[1]), strings.TrimSpace(m[2])
}

// fence follows the code blocks of a text line by line. The zero value stands
// outside of one.
type fence struct {
	mark  string // what opened the block, ``` or longer; "" outside
	width int    // the indent of the list item that holds the block
	line  int    // the line the open block started on, from 1
	n     int    // lines seen
}

var fenceRe = regexp.MustCompile("^( {0,3}(?:(?:[-*+]|[0-9]{1,9}[.)]) {1,4})*)(`{3,}|~{3,})(.*)$")

// step takes the next line and reports whether it belongs to a code block,
// the lines that open and close it included.
func (f *fence) step(line string) bool {
	f.n++
	if f.mark != "" {
		rest := strings.TrimLeft(line, " ")
		indent := len(line) - len(rest)
		if rest != "" && indent < f.width {
			// The list item is over, and its code block with it.
			f.mark = ""
		} else {
			run := len(rest) - len(strings.TrimLeft(rest, f.mark[:1]))
			if indent <= f.width+3 && run >= len(f.mark) && strings.TrimSpace(rest[run:]) == "" {
				f.mark = ""
			}
			return true
		}
	}
	m := fenceRe.FindStringSubmatch(line)
	if m == nil || m[2][0] == '`' && strings.Contains(m[3], "`") {
		return false
	}
	f.mark, f.line, f.width = m[2], f.n, 0
	if strings.TrimSpace(m[1]) != "" {
		f.width = len(m[1])
	}
	return true
}

// openFence is the state of the code blocks at the end of text: mark is not
// empty when one was never closed.
func openFence(text string) fence {
	var f fence
	for _, raw := range splitLines(text) {
		f.step(lineText(raw))
	}
	return f
}

type bodyLine struct {
	raw           string
	marker, blank bool
}

func splitBody(body string) []bodyLine {
	var f fence
	var out []bodyLine
	for _, raw := range splitLines(body) {
		line := strings.TrimSpace(raw)
		in := f.step(lineText(raw))
		out = append(out, bodyLine{raw: raw, marker: !in && line == Marker, blank: line == ""})
	}
	return out
}

// bodyText is a body as it is shown: see Document.Text.
func bodyText(body string) string {
	var b strings.Builder
	for _, l := range splitBody(body) {
		if !l.marker {
			b.WriteString(l.raw)
		}
	}
	return cleanText(b.String())
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// cleanText gives text "\n" line ends and drops the blank lines around it. The
// indent of the first line stays: it may be code. A lone "\r" is a line end too.
func cleanText(text string) string {
	lines := strings.Split(lineEnds.Replace(text), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
