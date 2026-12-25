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
	Text   string   // the document's row after the colon, or the lines under it as one, code blocks left out; empty for a build file's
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

// follows is what stands at the own indent of a row that is no list item, right
// under it.
type follows int

const (
	nothing follows = iota
	aList
	aParagraph
	aBlock
)

// openRow is a row the next lines may belong to.
type openRow struct {
	indent int
	kind   CommandKind
	at     int     // in the commands found, -1 until a line under the row is seen
	taken  bool    // the row's own line said it, or another row of the kind did
	plain  bool    // no list item, and nothing under it yet
	under  follows // what has started at its indent
}

// keeps reports whether a line at the row's own indent or left of it still
// belongs to it. code: the line is in a code block; opens: it starts one.
func (r *openRow) keeps(line string, code, opens bool, blanks int) bool {
	if code && !opens {
		return r.under == aBlock // whatever its indent, up to the block's end
	}
	if r.under == aBlock || indentOf(line) < r.indent {
		return false
	}
	if kind, _ := commandRow(line); kind != "" {
		return false
	}
	starts := r.plain && blanks <= 1
	level, _ := heading(line)
	switch {
	case listMarkRe.MatchString(line):
		if starts {
			r.under = aList
		}
		return r.under == aList
	case opens:
		if starts {
			r.under = aBlock
		}
		return starts
	case level > 0:
		return false
	case starts:
		r.under = aParagraph
	}
	return starts || r.under == aParagraph && blanks == 0
}

// ParseCommands reads the body of the topic "Commands"; from is the file it
// stands in. Of two rows of a kind the first counts.
//
// A row with text after its colon is read from that line alone. One without has
// its commands on the deeper-indented lines under it. If it is no list item
// itself they may also stand at its own indent, at most one blank line below:
// a list up to its end, or a paragraph. Those lines make it written even if no
// command is in them, and so does a code block, whose lines are a sample and
// never commands: a build file's would take the row's place otherwise. With
// nothing under it the row is not written.
func ParseCommands(text, from string) Commands {
	var (
		found        Commands
		open         []openRow // rows the line may stand under, the deepest last
		outer, under fence     // code blocks of the text; of the lines under a row
		blanks       int       // blank lines just before
	)
	for _, raw := range splitLines(text) {
		line := lineText(raw)
		code := outer.step(line)
		opens := code && outer.mark != "" && outer.line == outer.n
		if strings.TrimSpace(line) == "" {
			blanks++
			continue
		}
		indent := indentOf(line)
		for len(open) > 0 {
			top := &open[len(open)-1]
			if indent > top.indent && (code || top.under != aBlock) {
				break // under it, but for what follows the end of a block
			}
			under = fence{}
			if top.keeps(line, code, opens, blanks) {
				break
			}
			open = open[:len(open)-1]
		}
		blanks = 0
		inBlock := false
		if len(open) > 0 {
			rest := strings.TrimLeft(line, " \t")
			if under.mark == "" {
				rest = listMarkRe.ReplaceAllString(rest, "")
			}
			inBlock = under.step(rest)
		}
		if !code && !inBlock {
			if kind, value := commandRow(line); kind != "" {
				_, dup := found.Of(kind)
				if value != "" && !dup {
					found = append(found, Command{Kind: kind, Lines: codeSpans(value), Text: value, Source: SourceDocument, From: from})
				}
				open, under = append(open, openRow{
					indent: indent, kind: kind, at: -1, taken: dup || value != "", plain: !listMarkRe.MatchString(line),
				}), fence{}
				continue
			}
		}
		if len(open) == 0 {
			continue
		}
		r := &open[len(open)-1]
		r.plain = false
		if r.at < 0 && !r.taken {
			// A row of the same kind may have been read since.
			if _, r.taken = found.Of(r.kind); !r.taken {
				r.at = len(found)
				found = append(found, Command{Kind: r.kind, Source: SourceDocument, From: from})
			}
		}
		if r.taken || code || inBlock {
			continue
		}
		c := &found[r.at]
		c.Text = join(" ", c.Text, oneLine(line))
		c.Lines = append(c.Lines, codeSpans(line)...)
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

// KindNamed is the kind called so: its identifier, or its row's name in either
// language; "" for no kind.
func KindNamed(name string) CommandKind {
	if slices.Contains(CommandKinds, CommandKind(name)) {
		return CommandKind(name)
	}
	return commandKind(name)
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
		if value != "" && !slices.Equal(codeSpans(value), c.Lines) {
			// Joined out of several lines, backticks may pair up otherwise.
			value = strings.ReplaceAll(value, "`", "")
			if len(c.Lines) > 0 {
				value = ""
			}
		}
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
