// Package projectdoc is the project document: ORCHESTRA.md of six topics, each
// with a limit, the text of it that goes to the model, and the way it changes.
//
// A person writes the document, the model only proposes lines for it. The
// package runs nothing and asks no model: a command it reads out of the
// document or a build file is text from the repository, and whoever runs it
// asks for consent first.
package projectdoc

import (
	"slices"
	"strings"
)

// Document is a parsed file: every byte of it, split into the topics and what
// lies between them. It is a value; With gives a changed copy.
type Document struct {
	bom   string
	parts []part
}

// part is a topic with its heading, or a stretch of other text (no topic, no
// head).
type part struct {
	topic TopicID
	head  string // the heading's line as it is in the file, its end included
	body  string
}

func (p part) raw() string { return p.head + p.body }

// Bytes is the file as it was read, byte for byte.
func (d Document) Bytes() []byte {
	var b strings.Builder
	b.WriteString(d.bom)
	for _, p := range d.parts {
		b.WriteString(p.raw())
	}
	return []byte(b.String())
}

// Adopted reports that Orchestra made this document (Marker is in it): only
// such a file has limits and is closed to the model.
func (d Document) Adopted() bool {
	for _, p := range d.parts {
		for _, l := range splitBody(p.body) {
			if l.marker {
				return true
			}
		}
	}
	return false
}

// Lang is the language of the first known heading, "" without one.
func (d Document) Lang() string {
	for _, p := range d.parts {
		if p.topic == "" {
			continue
		}
		_, title := heading(lineText(p.head))
		_, lang := topicByTitle(title)
		return lang
	}
	return ""
}

// Has reports whether the file has the topic's heading.
func (d Document) Has(id TopicID) bool { return d.index(id) >= 0 }

func (d Document) index(id TopicID) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(d.parts, func(p part) bool { return p.topic == id })
}

// Text is the topic's body without the blank lines around it and without
// Marker. Line ends are "\n" whatever the file has, so a text counts the same
// in the window that typed it and in the file that holds it.
func (d Document) Text(id TopicID) string {
	if i := d.index(id); i >= 0 {
		return bodyText(d.parts[i].body)
	}
	return ""
}

// Rest is everything outside the six topics, in file order, without Marker.
func (d Document) Rest() string { return strings.Join(d.restPieces(), "\n\n") }

func (d Document) restPieces() []string {
	var out []string
	for _, p := range d.parts {
		if p.topic != "" {
			continue
		}
		if t := bodyText(p.body); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Empty reports that there is nothing to read: no topic has text and there is
// no other text.
func (d Document) Empty() bool {
	return !slices.ContainsFunc(d.parts, func(p part) bool { return bodyText(p.body) != "" })
}

// Silent reports that the file says nothing to a model: it has headings at
// most. It may still have headings of its own, so it is not always Empty.
func (d Document) Silent() bool {
	var f fence
	for _, p := range d.parts {
		for _, raw := range splitLines(bodyText(p.body)) {
			line := lineText(raw)
			code := f.step(line)
			if level, _ := heading(line); code || level == 0 && strings.TrimSpace(line) != "" {
				return false
			}
		}
	}
	return true
}

// With is the document with the topic's text replaced. A topic the file does
// not have gets its heading, in its place and in the document's language. No
// other byte changes, but a blank line may be added before a new heading.
//
// The text is not checked: one that opens a topic of its own does so.
// Store.SetTopic refuses it.
func (d Document) With(id TopicID, text string) Document {
	return d.with(id, text, d.Lang())
}

func (d Document) with(id TopicID, text, lang string) Document {
	topic, ok := TopicByID(id)
	if !ok {
		return d
	}
	text = cleanText(text)
	eol := d.eol()
	fileText := strings.ReplaceAll(text, "\n", eol)
	d.parts = slices.Clone(d.parts)

	i := d.index(id)
	if i < 0 {
		return d.insert(part{topic: id, head: "## " + topic.Title(lang) + eol, body: freshBody(fileText, eol)}, eol)
	}
	if d.Text(id) == text {
		return d
	}
	p := &d.parts[i]
	last := i == len(d.parts)-1
	if !strings.HasSuffix(p.head, "\n") {
		p.head += eol
	}

	lines := splitBody(p.body)
	first, end := -1, -1
	var markers strings.Builder // Marker in a topic's body outlives the text
	for n, l := range lines {
		switch {
		case l.marker:
			markers.WriteString(strings.TrimRight(l.raw, "\r\n") + eol)
		case !l.blank:
			if first < 0 {
				first = n
			}
			end = n
		}
	}
	switch {
	case first < 0 || text == "":
		p.body = markers.String() + freshBody(fileText, eol)
		if last {
			p.body = strings.TrimSuffix(p.body, eol)
		}
	default:
		var b strings.Builder
		b.WriteString(markers.String())
		for _, l := range lines[:first] {
			if !l.marker {
				b.WriteString(l.raw)
			}
		}
		b.WriteString(fileText)
		b.WriteString(lines[end].raw[len(strings.TrimRight(lines[end].raw, "\r\n")):])
		for _, l := range lines[end+1:] {
			if !l.marker {
				b.WriteString(l.raw)
			}
		}
		p.body = b.String()
	}
	return d
}

// freshBody is a body under a heading that had none, a blank line after it.
func freshBody(text, eol string) string {
	if text == "" {
		return eol
	}
	return eol + text + eol + eol
}

// insert puts a topic the file does not have after the nearest one that goes
// before it, or before the first that goes after, or at the end.
func (d Document) insert(p part, eol string) Document {
	at := len(d.parts)
	before, after := -1, -1
	for i, q := range d.parts {
		if q.topic == "" {
			continue
		}
		switch o := topicOrder(q.topic); {
		case o < topicOrder(p.topic):
			if before < 0 || topicOrder(d.parts[before].topic) < o {
				before = i
			}
		case after < 0:
			after = i
		}
	}
	if before >= 0 {
		at = before + 1
	} else if after >= 0 {
		at = after
	}
	if at > 0 {
		prev := &d.parts[at-1]
		if !strings.HasSuffix(prev.raw(), "\n") {
			prev.body += eol
		}
		if !endsWithBlankLine(prev.raw()) {
			prev.body += eol
		}
	}
	if at == len(d.parts) {
		p.body = strings.TrimSuffix(p.body, eol)
	}
	d.parts = slices.Insert(d.parts, at, p)
	return d
}

func endsWithBlankLine(s string) bool {
	s = strings.TrimSuffix(s, "\n")
	return strings.TrimSpace(s[strings.LastIndexByte(s, '\n')+1:]) == ""
}

// eol is the line end the file uses: that of its first line.
func (d Document) eol() string {
	for _, p := range d.parts {
		if i := strings.IndexByte(p.raw(), '\n'); i >= 0 {
			if i > 0 && p.raw()[i-1] == '\r' {
				return "\r\n"
			}
			return "\n"
		}
	}
	return "\n"
}
