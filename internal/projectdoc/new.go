package projectdoc

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// New is a new document: Marker, the six headings, and "Stack" and "Commands"
// from the build files in root. There is nothing else in it, no title and no
// hint: any text at all would stop another instructions file being read.
func New(root, lang string) Document { return newDocument(root, lang, nil) }

// newDocument is New for a project whose languages were named before: those the
// build files do not show stand first in "Stack".
func newDocument(root, lang string, languages []string) Document {
	return blank(lang).
		With(TopicStack, stackWith(root, lang, languages)).
		With(TopicCommands, RenderCommands(DetectCommands(root), lang))
}

func stackWith(root, lang string, languages []string) string {
	topic, _ := TopicByID(TopicStack)
	limit := topic.Limit * runesPerToken
	found := DetectStack(root, lang, limit)

	var known []string
	for _, line := range strings.Split(found, "\n") {
		if s, ok := strings.CutPrefix(line, "- "); ok {
			name, _, _ := strings.Cut(s, " ")
			known = append(known, strings.ToLower(strings.TrimSuffix(name, ",")))
		}
	}
	row := ""
	for _, l := range languages {
		if slices.Contains(known, strings.ToLower(l)) {
			continue
		}
		known = append(known, strings.ToLower(l))
		next := join(", ", row, l)
		if row == "" {
			next = "- " + l
		}
		if utf8.RuneCountInString(next) > limit {
			break
		}
		row = next
	}
	if row == "" {
		return found
	}
	return join("\n", row, DetectStack(root, lang, limit-utf8.RuneCountInString(row)-1))
}

// blank is a document of six empty topics.
func blank(lang string) Document {
	d := Parse([]byte(Marker + "\n"))
	for _, t := range Topics {
		d = d.with(t.ID, "", lang)
	}
	return d
}
