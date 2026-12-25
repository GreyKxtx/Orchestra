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
	Text   string   // the document's row after the colon, or the lines under it as one; empty for a build file's
	Source CommandSource
	// From is the file it is from. Commands of one kind out of several build
	// files name them all, as "go.mod, package.json": split it by ", " to open
	// them. No name in it has a comma, a space or a line break.
	From string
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

// listMarkRe is the mark of a list item, or several of items that start on one
// line.
var listMarkRe = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d{1,9}[.)])\s+)+`)

// ParseCommands reads the body of the topic "Commands"; from is the file it
// stands in. Of two rows of a kind the first counts.
//
// A row with text after its colon is read from that line alone. One without has
// its commands on the deeper-indented lines under it or, if it is no list item
// itself, in the list that follows at its own indent, at most one blank line
// below. Those lines make it written even if no command is in them:
// a build file's would take its place otherwise. With none it is not written.
func ParseCommands(text, from string) Commands {
	type row struct {
		indent int
		kind   CommandKind
		at     int // in found, -1 until a line under the row is seen
		taken  bool
		// The list at the row's own indent: it may start on the next line; it
		// has started.
		mayList, inList bool
	}
	var (
		found        Commands
		open         []row // rows the line may stand under, the deepest last
		outer, under fence // code blocks of the text; of the lines under a row
		blanks       int   // blank lines just before
	)
	for _, raw := range splitLines(text) {
		line := lineText(raw)
		code := outer.step(line)
		if strings.TrimSpace(line) == "" {
			blanks++
			continue
		}
		indent := indentOf(line)
		for len(open) > 0 && indent <= open[len(open)-1].indent {
			top := &open[len(open)-1]
			under = fence{}
			if kind, _ := commandRow(line); kind == "" && indent == top.indent && listMarkRe.MatchString(line) &&
				(top.inList || top.mayList && blanks <= 1) {
				top.inList = true
				break
			}
			open = open[:len(open)-1]
		}
		blanks = 0
		inBlock, edge := false, false
		if len(open) > 0 {
			was := under.mark
			rest := strings.TrimLeft(line, " \t")
			if was == "" {
				rest = listMarkRe.ReplaceAllString(rest, "")
			}
			inBlock = under.step(rest)
			edge = inBlock && (was == "" || under.mark == "")
		}
		if !code && !inBlock {
			if kind, value := commandRow(line); kind != "" {
				_, dup := found.Of(kind)
				r := row{indent: indent, kind: kind, at: -1, taken: dup || value != "", mayList: !listMarkRe.MatchString(line)}
				if value != "" && !dup {
					found = append(found, Command{Kind: kind, Lines: codeSpans(value), Text: value, Source: SourceDocument, From: from})
				}
				open, under = append(open, r), fence{}
				continue
			}
		}
		if len(open) == 0 {
			continue
		}
		r := &open[len(open)-1]
		r.mayList = false
		if r.at < 0 && !r.taken {
			// A row of the same kind may have been read since.
			if _, r.taken = found.Of(r.kind); !r.taken {
				r.at = len(found)
				found = append(found, Command{Kind: r.kind, Source: SourceDocument, From: from})
			}
		}
		if r.taken {
			continue
		}
		c := &found[r.at]
		if !edge {
			c.Text = join(" ", c.Text, oneLine(line))
		}
		if !code && !inBlock {
			c.Lines = append(c.Lines, codeSpans(line)...)
		}
	}
	return found.sorted()
}

// commandRow reads a line as "name: value"; kind is "" for any other line. The
// name may be bold or italic, with its colon or without.
func commandRow(line string) (kind CommandKind, value string) {
	m := commandRowRe.FindStringSubmatch(line)
	if m == nil {
		return "", ""
	}
	name, value := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
	bare := strings.Trim(name, "*_")
	if strings.HasSuffix(name, bare) && bare != name {
		value = strings.TrimSpace(strings.TrimLeft(value, "*_")) // the marks close after the colon
	}
	return commandKind(strings.TrimSpace(bare)), value
}

// indentOf is the column a line's text starts at; a tab goes to the next
// fourth.
func indentOf(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4 - n%4
		default:
			return n
		}
	}
	return n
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
