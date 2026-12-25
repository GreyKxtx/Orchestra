package projectdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CommandKind is what a command of the project is for.
type CommandKind string

const (
	CommandDev   CommandKind = "dev"
	CommandTest  CommandKind = "test"
	CommandCheck CommandKind = "check"
	CommandDemo  CommandKind = "demo"
	CommandProd  CommandKind = "prod"
)

// CommandKinds is the order of the topic's rows.
var CommandKinds = []CommandKind{CommandDev, CommandTest, CommandCheck, CommandDemo, CommandProd}

var commandNames = map[CommandKind]map[string]string{
	CommandDev:   {"ru": "Разработка", "en": "Dev"},
	CommandTest:  {"ru": "Тесты", "en": "Tests"},
	CommandCheck: {"ru": "Проверка", "en": "Check"},
	CommandDemo:  {"ru": "Демо", "en": "Demo"},
	CommandProd:  {"ru": "Прод", "en": "Prod"},
}

// CommandSource says who named the command.
type CommandSource string

const (
	SourceDocument CommandSource = "document"
	SourceManifest CommandSource = "manifest"
)

// Command is one row of the topic "Commands". It is text from the repository:
// whoever runs it asks for consent and gives Key to remember the answer by.
type Command struct {
	Kind   CommandKind
	Lines  []string // the commands in order, each out of its own backticks; empty: nothing to run
	Text   string   // the document's row after the colon, as written; empty for a build file's
	Source CommandSource
	From   string // the file it is from; several build files are listed with ", "
}

// Key is a print of the command's text (Kind and Lines) and of nothing else:
// consent given to one text does not pass to another.
func (c Command) Key() string {
	// Each part with its length in front, byte for byte: no two texts are
	// written the same.
	h := sha256.New()
	for _, s := range append([]string{string(c.Kind)}, c.Lines...) {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Commands are a project's commands, one of a kind, in the order of CommandKinds.
type Commands []Command

// Of finds the command of a kind.
func (cs Commands) Of(kind CommandKind) (Command, bool) {
	if i := slices.IndexFunc(cs, func(c Command) bool { return c.Kind == kind }); i >= 0 {
		return cs[i], true
	}
	return Command{}, false
}

var commandRowRe = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d{1,9}[.)])\s+)?([^:]+):(.*)$`)

// ParseCommands reads the body of the topic "Commands"; from is the file it
// stands in. Of two rows of a kind the first counts, and a row with nothing
// after its colon is not written yet.
func ParseCommands(text, from string) Commands {
	var found Commands
	var f fence
	for _, raw := range splitLines(text) {
		line := lineText(raw)
		if f.step(line) {
			continue
		}
		m := commandRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		kind, value := commandKind(strings.TrimSpace(m[1])), strings.TrimSpace(m[2])
		if _, dup := found.Of(kind); kind == "" || value == "" || dup {
			continue
		}
		found = append(found, Command{Kind: kind, Lines: codeSpans(value), Text: value, Source: SourceDocument, From: from})
	}
	return found.sorted()
}

func commandKind(name string) CommandKind {
	for kind, names := range commandNames {
		for _, n := range names {
			if strings.EqualFold(n, name) {
				return kind
			}
		}
	}
	return ""
}

func (cs Commands) sorted() Commands {
	slices.SortFunc(cs, func(a, b Command) int {
		return slices.Index(CommandKinds, a.Kind) - slices.Index(CommandKinds, b.Kind)
	})
	return cs
}

// RenderCommands is the body of the topic with these commands. A kind that was
// not found has no row.
func RenderCommands(cs Commands, lang string) string {
	var rows []string
	for _, c := range cs {
		names := commandNames[c.Kind]
		name, ok := names[lang]
		if !ok {
			name = names["en"]
		}
		value := c.Text
		if value == "" {
			spans := make([]string, len(c.Lines))
			for i, l := range c.Lines {
				spans[i] = codeSpan(l)
			}
			value = strings.Join(spans, ", ")
		}
		rows = append(rows, "- "+name+": "+value)
	}
	return strings.Join(rows, "\n")
}

// codeSpan puts s in backticks, more of them than s has in a row.
func codeSpan(s string) string {
	if !strings.Contains(s, "`") {
		return "`" + s + "`"
	}
	marks := "``"
	for strings.Contains(s, marks) {
		marks += "`"
	}
	return marks + " " + s + " " + marks
}
