package format

import (
	"encoding/json"
	"strings"

	"github.com/orchestra/orchestra/internal/defuse"
)

// The mark around text of somebody who is not the user (SEC-8, agent/taint.go).
const (
	MarkOpen  = "<untrusted source=\""
	markHead  = "\">\n" // ends the opening tag
	markClose = "\n</untrusted>"
)

// Mark puts content between the mark's two tags. Neither content nor source has a
// tag or a control word of its own any more (internal/defuse).
func Mark(source, content string) string {
	return remark(MarkOpen+strings.ReplaceAll(defuse.Text(source), "\"", "'")+markHead, content)
}

func remark(open, content string) string { return open + defused(content) + markClose }

// defused is defuse.Text, with its backslash written as JSON writes one where the
// content is JSON: a tool's answer is read again when the history is shortened.
func defused(content string) string {
	content = defuse.Hidden(content)
	out := defuse.Tags(content)
	if out == content || !json.Valid([]byte(content)) {
		return out
	}
	var b strings.Builder
	for i, at := 0, 0; i < len(out); i++ {
		b.WriteByte(out[i])
		if at < len(content) && out[i] == content[at] {
			at++
		} else { // one that Tags put in
			b.WriteByte('\\')
		}
	}
	return b.String()
}

// splitMarked takes a marked tool result apart: what stands before its content, the
// opening tag at the end of it, and the content.
func splitMarked(s string) (open, content string, ok bool) {
	s, closed := strings.CutSuffix(s, markClose)
	at := strings.Index(s, MarkOpen)
	if !closed || at < 0 {
		return "", "", false
	}
	n := strings.Index(s[at:], markHead)
	if n < 0 {
		return "", "", false
	}
	n += at + len(markHead)
	return s[:n], s[n:], true
}

// Unmarked is the content of a marked tool result, and any other as it is.
func Unmarked(s string) string {
	if _, content, ok := splitMarked(s); ok {
		return content
	}
	return s
}

// InMark shortens a tool result with shorten, a marked one between its tags: they
// stay, and what shorten decoded is defused again. ok is what shorten says.
func InMark(s string, shorten func(string) (string, bool)) (string, bool) {
	open, content, marked := splitMarked(s)
	if !marked {
		return shorten(s)
	}
	short, ok := shorten(content)
	if !ok || short == "" {
		return short, ok
	}
	return remark(open, short), true
}

// CloseMark ends a text that was cut at its end: a mark that is open there is
// closed, one whose opening tag is cut goes with it.
func CloseMark(s string) string {
	at := strings.LastIndex(s, MarkOpen)
	switch {
	case at < 0 || strings.Contains(s[at:], markClose):
		return s
	case !strings.Contains(s[at:], markHead):
		return s[:at]
	}
	return s + markClose
}
