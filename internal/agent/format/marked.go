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
// content is JSON, and as JSON in JSON does in a string that is JSON itself: a
// tool's answer is read again when the history is shortened.
func defused(content string) string {
	isJSON := json.Valid([]byte(content))
	if isJSON { // these two stand in it as they are, and would be line ends
		content = strings.NewReplacer("\u2028", `\u2028`, "\u2029", `\u2029`).Replace(content)
	}
	content = defuse.Hidden(content)
	out := defuse.Tags(content)
	if out == content || !isJSON {
		return out
	}
	var at []int // where in content Tags put one
	for i, n := 0, 0; i < len(out); i++ {
		if n < len(content) && out[i] == content[n] {
			n++
		} else {
			at = append(at, n)
		}
	}
	var b strings.Builder
	from := 0
	for i, n := range backslashes(content, at) {
		b.WriteString(content[from:at[i]])
		b.WriteString(strings.Repeat(`\`, n))
		from = at[i]
	}
	return b.String() + content[from:]
}

// backslashes is how many of them make one at each place of text, given in order:
// one, or in JSON twice what the decoded string around the place needs.
func backslashes(text string, at []int) []int {
	out := make([]int, len(at))
	for i := range out {
		out[i] = 1
	}
	if !json.Valid([]byte(text)) {
		return out
	}
	for next, i := 0, 0; next < len(at) && i < len(text); i++ {
		if text[i] != '"' {
			continue
		}
		end := i + 1
		for text[end] != '"' {
			if text[end] == '\\' {
				end++
			}
			end++
		}
		// The string is decoded piece by piece, to know its places.
		var decoded strings.Builder
		var inside []int
		for next < len(at) && at[next] <= i { // outside of any string
			next++
		}
		first, from := next, i+1
		for ; next < len(at) && at[next] <= end; next++ {
			decoded.WriteString(unquoted(text[from:at[next]]))
			inside = append(inside, decoded.Len())
			from = at[next]
		}
		if len(inside) > 0 {
			decoded.WriteString(unquoted(text[from:end]))
			for k, n := range backslashes(decoded.String(), inside) {
				out[first+k] = 2 * n
			}
		}
		i = end
	}
	return out
}

func unquoted(piece string) string {
	var s string
	_ = json.Unmarshal([]byte(`"`+piece+`"`), &s)
	return s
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
