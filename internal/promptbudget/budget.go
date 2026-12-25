// Package promptbudget is the room the constant part of a request may take:
// what every request to the model carries before the conversation begins. The
// model this is counted for runs locally with a window of Window tokens, so a
// text that goes into each request is a decision about the others.
//
// A part has a row in Parts and stands in the request under a label of its
// own, as the memory does in <project_memory>. The test over a real request is
// TestConstantPrompt_* in internal/core.
package promptbudget

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/llm"
)

// Window is the model's window the budget is for, in tokens.
const Window = 20_000

// Ceiling is what all the parts together may take in a chat with a small
// window, in tokens: 51 % of Window. Such a chat gets the small form: the
// schemas of seldom-used tools on demand, and half the memory. With a larger
// window, or one nobody knows, everything is sent, and each part has its own
// ceiling.
const Ceiling = 10_200

// Reserved is the room kept under Ceiling for the parts that are not in the
// request yet: the project's document (1,500) and its backlog (1,000). A part
// that arrives gets a row in Parts and takes its share out of this.
const Reserved = 2_500

// Tokens counts a text of ours: three letters to a token, whatever the
// language, rounded up.
func Tokens(s string) int { return (utf8.RuneCountInString(s) + 2) / 3 }

// WireTokens counts what goes over the wire mostly in English — the schemas,
// the mode's prompt — and what is bounded in bytes: 3.7 bytes to a token,
// rounded up.
func WireTokens(s string) int { return (len(s)*10 + 36) / 37 }

// Cut is the start of s that takes no more than max by Tokens, with "…" at the
// end when something was left out. It does not split a letter.
func Cut(s string, max int) string {
	if Tokens(s) <= max {
		return s
	}
	if max <= 0 {
		return ""
	}
	keep := max*3 - 1
	for i := range s {
		if keep == 0 {
			return s[:i] + "…"
		}
		keep--
	}
	return s
}

// Part is one share of the constant part of a request.
type Part struct {
	Name    string                            // system, tools, memory, project_doc, backlog
	Ceiling int                               // in tokens, in a chat with a large window
	Of      func(req llm.CompleteRequest) int // what it takes in a turn's first request
}

// Parts are the shares a request has today. A new one is a row here and its
// filling in the test; its Of is as a rule Labelled.
var Parts = []Part{
	// Measured on 2026-12-25 in a build chat that is allowed everything, the
	// widest: 2,534 and 9,425 tokens. Rounded up to a hundred, so that growth
	// is a decision.
	{Name: "system", Ceiling: 2_600, Of: systemTokens},
	{Name: "tools", Ceiling: 9_500, Of: toolTokens},
	// The 8 KB of memory.inject_kb; a small window gets half of it. Lessons and the instructions of folders the
	// message names come beside it and are in no part.
	{Name: "memory", Ceiling: 2_220, Of: Labelled("project_memory", WireTokens)},
}

// systemLabels are the labels that belong to the system prompt itself or
// restate the tools. A label that is not here is a part of its own: one that
// nobody listed is missed by every part, and the test says so.
var systemLabels = map[string]bool{
	"":                 true,
	"available_tools":  true,
	"available_agents": true,
	"memory_hint":      true,
	"tool_names":       true,
}

func systemTokens(req llm.CompleteRequest) int {
	var text strings.Builder
	for _, m := range req.Messages {
		for _, b := range Blocks(m) {
			// Text without a label is the system prompt's in its own message only.
			if systemLabels[b.Label] && (b.Label != "" || m.Role == llm.RoleSystem) {
				text.WriteString(b.Text)
			}
		}
	}
	return WireTokens(text.String())
}

func toolTokens(req llm.CompleteRequest) int {
	var text strings.Builder
	for _, d := range req.Tools {
		raw, err := json.Marshal(d)
		if err != nil {
			// A schema that is not JSON: it costs what it holds.
			raw = []byte(d.Function.Name + d.Function.Description + string(d.Function.Parameters))
		}
		text.Write(raw)
	}
	return WireTokens(text.String())
}

// Labelled counts what stands inside <label>…</label>, in whichever message.
func Labelled(label string, count func(string) int) func(llm.CompleteRequest) int {
	return func(req llm.CompleteRequest) int {
		n := 0
		for _, m := range req.Messages {
			for _, b := range Blocks(m) {
				if b.Label == label {
					n += count(b.Inside())
				}
			}
		}
		return n
	}
}

// Block is a piece of a message: one labelled text with its tags, or what
// stands between two of them.
type Block struct {
	Label string // "" for text without one
	Text  string
}

// Inside is the text without its tags.
func (b Block) Inside() string {
	if b.Label == "" {
		return b.Text
	}
	_, in, _ := strings.Cut(b.Text, ">")
	return strings.Trim(strings.TrimSuffix(in, "</"+b.Label+">"), "\n")
}

var opening = regexp.MustCompile(`(?m)^<([a-z][a-z_]*)(?:[ \t][^>\n]*)?>`)

// Split cuts a message into its blocks, which joined are the message. A label
// opens at the start of a line; one inside another is that one's text, and one
// that nothing closes is no label.
func Split(text string) []Block {
	var out []Block
	plain := 0 // where the text without a label began
	for at := 0; ; {
		m := opening.FindStringSubmatchIndex(text[at:])
		if m == nil {
			break
		}
		start, label := at+m[0], text[at+m[2]:at+m[3]]
		closing := "</" + label + ">"
		end := strings.Index(text[at+m[1]:], closing)
		if end < 0 {
			at += m[1]
			continue
		}
		at += m[1] + end + len(closing)
		if start > plain {
			out = append(out, Block{Text: text[plain:start]})
		}
		out = append(out, Block{Label: label, Text: text[start:at]})
		plain = at
	}
	if plain < len(text) {
		out = append(out, Block{Text: text[plain:]})
	}
	return out
}

// Blocks are the blocks of what a message sends: its parts when it has any.
func Blocks(m llm.Message) []Block {
	if len(m.Parts) == 0 {
		return Split(m.Content)
	}
	var text strings.Builder
	for _, p := range m.Parts {
		text.WriteString(p.Text)
	}
	return Split(text.String())
}
