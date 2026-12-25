package projectdoc

import "strings"

// Says is how much an instruction file has for a model.
type Says int

const (
	SaysNothing  Says = iota // no text, or bare topics
	SaysHeadings             // headings of its own: read when no file says more
	SaysText
)

// Judge tells how much the instruction file with these bytes says, with the
// files it imports put in; dir is its folder and root the project's. The one
// answer to it: what the model reads (memory) and what the window calls the
// model's file (Store) are chosen by it.
func Judge(data []byte, dir, root string) Says {
	doc := Parse([]byte(ExpandImports(Instructions(string(data)), dir, root)))
	switch {
	case !doc.Silent():
		return SaysText
	case !doc.Empty():
		return SaysHeadings
	default:
		return SaysNothing
	}
}

// Instructions is an instruction file without the blank lines around it and,
// in a document Orchestra made, without its marker and the headings that have
// nothing under them: those are for the window, not for a model. The indent of
// the first line stays, it may be code.
func Instructions(text string) string {
	text = strings.TrimPrefix(text, byteOrderMark)
	for {
		line, rest, more := strings.Cut(text, "\n")
		if !more || strings.TrimSpace(line) != "" {
			break
		}
		text = rest
	}
	if text = strings.TrimRight(text, " \t\r\n"); strings.TrimSpace(text) == "" {
		return ""
	}
	if doc := Parse([]byte(text)); doc.Adopted() {
		return doc.ForPrompt(PromptOptions{Whole: true})
	}
	return text
}
