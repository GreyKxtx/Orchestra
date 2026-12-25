package projectdoc

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// TopicID names a topic. The window and the tools pass it, never a heading.
type TopicID string

const (
	TopicAbout        TopicID = "about"
	TopicStack        TopicID = "stack"
	TopicArchitecture TopicID = "architecture"
	TopicCommands     TopicID = "commands"
	TopicRules        TopicID = "rules"
	TopicDecisions    TopicID = "decisions"
)

// Topic is one of the six parts of the document.
type Topic struct {
	ID     TopicID
	Titles map[string]string // heading by language: "ru", "en"
	Limit  int               // tokens, as Tokens counts them
}

// Title is the topic's heading in lang, the English one for a language there
// are no headings in.
func (t Topic) Title(lang string) string {
	if s, ok := t.Titles[lang]; ok {
		return s
	}
	return t.Titles["en"]
}

// Topics is the one list of them, in the order they stand in the file.
var Topics = []Topic{
	{TopicAbout, map[string]string{"ru": "Что это", "en": "About"}, 150},
	{TopicStack, map[string]string{"ru": "Стек", "en": "Stack"}, 150},
	{TopicArchitecture, map[string]string{"ru": "Архитектура", "en": "Architecture"}, 300},
	{TopicCommands, map[string]string{"ru": "Команды", "en": "Commands"}, 250},
	{TopicRules, map[string]string{"ru": "Правила кода", "en": "Code rules"}, 400},
	{TopicDecisions, map[string]string{"ru": "Решения", "en": "Decisions"}, 250},
}

const (
	// TotalLimit is what the whole document may take of a request, in tokens.
	TotalLimit = 1500
	// FileName is the document's name in the project's root.
	FileName = "ORCHESTRA.md"
	// Marker is the line that says Orchestra made the document.
	Marker = "<!-- orchestra:project-doc v1 -->"

	runesPerToken = 3
)

// TopicByID finds a topic.
func TopicByID(id TopicID) (Topic, bool) {
	if i := topicOrder(id); i >= 0 {
		return Topics[i], true
	}
	return Topic{}, false
}

func topicOrder(id TopicID) int {
	return slices.IndexFunc(Topics, func(t Topic) bool { return t.ID == id })
}

// topicByTitle finds the topic a heading opens and the heading's language.
func topicByTitle(title string) (TopicID, string) {
	for _, t := range Topics {
		for lang, s := range t.Titles {
			if strings.EqualFold(s, title) {
				return t.ID, lang
			}
		}
	}
	return "", ""
}

// Tokens is the document's measure: a token is three letters, rounded up. The
// window shows this number and the core refuses by it.
func Tokens(s string) int {
	return (utf8.RuneCountInString(s) + runesPerToken - 1) / runesPerToken
}
