package backlog

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// State is what the file says of a task. What the window shows (ShownState)
// follows the chats as well and is never written.
type State string

const (
	StateInbox State = "inbox"
	StateTodo  State = "todo"
	StateDone  State = "done"
)

func validState(s State) bool { return s == StateInbox || s == StateTodo || s == StateDone }

// Who wrote an entry of the log.
const (
	WhoPerson = "person"
	WhoAgent  = "agent"
)

// Where a task came from, besides "check:<problem id>" and "docs/x.md#<key>".
const (
	FromPerson = "person"
	FromAgent  = "agent"
	// FromAgentOutside: the turn that wrote the task had read somebody else's
	// text, and no person has looked at it since.
	FromAgentOutside = "agent-outside"
)

// Why a file is for reading only (Task.Broken).
const (
	BrokenConflict    = "conflict"     // the marks of a Git merge are in it
	BrokenFrontMatter = "front_matter" // the header cannot be read, or not edited line by line
	BrokenID          = "id"           // the id or the file's name is not spelled the way ids are: orc-12
)

// Item is one line of "Done when".
type Item struct {
	Text string
	Done bool
}

// Entry is one line of the log.
type Entry struct {
	Date, Who, Text string // Who: WhoPerson or WhoAgent
	Outside         bool   // the turn had read somebody else's text
}

// Task is what a file says.
type Task struct {
	ID, Title string
	// Text is the description as the file has it, for editing: with whatever
	// control characters somebody has put there. ShownText is for showing, to a
	// person and to a model; the fields of one line are clean already.
	Text            string
	State           State
	Paths           []string
	From            string
	Created, Closed string // 2026-12-25; Apply sets and clears Closed together with StateDone
	Items           []Item
	Log             []Entry // the oldest first
	Hash            string  // fsutil.ComputeSHA256 of the file's bytes
	Broken          string  // why the file is for reading only, or ""
}

// ShownText is Text without what moves a cursor or turns the order of letters
// around: a description must read the way it is written.
func (t Task) ShownText() string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		return shownRune(r)
	}, strings.ReplaceAll(t.Text, "\r\n", "\n"))
}

// Row is a task and what the store knows of it.
type Row struct {
	Task
	ChangedOutside bool // the file changed around the store since a person saw it
}

// The limits of what is written. What a file already holds is read as it is.
const (
	MaxTitle   = 120 // characters, as those below
	MaxText    = 4000
	MaxItem    = 200
	MaxItems   = 30
	MaxEntry   = 300
	MaxPaths   = 20
	MaxPathLen = 300
	MaxFile    = 64 << 10 // bytes
)

var (
	// ErrForeign: the file is not a task of ours and is left alone.
	ErrForeign = errors.New("not a backlog task file")
	// ErrStale: what the edit names is not in the file any more.
	ErrStale = errors.New("the backlog task has changed")
	// ErrReadOnly: the file is broken (Task.Broken), and a person has to repair it.
	ErrReadOnly = errors.New("the backlog task file is for reading only")
	// ErrTooLarge: the file is over MaxFile, or would be.
	ErrTooLarge = errors.New("the backlog task file is too large")
	// ErrInvalid: the value cannot be written; the error says why.
	ErrInvalid = errors.New("not written")
)

var (
	idRe   = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,5}$`)
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// ValidID reports an id the way ids are spelled: ORC-12.
func ValidID(id string) bool { return idRe.MatchString(id) }

// IsTaskFileName reports the name of a task's file, ORC-12.md, in any case:
// some file systems take orc-12.MD for the same file.
func IsTaskFileName(name string) bool { return idOfFile(name) != "" }

// idOfFile is the id a file's name stands for, or "".
func idOfFile(name string) string {
	stem, ok := strings.CutSuffix(asciiUpper(name), ".MD")
	if !ok || !ValidID(stem) {
		return ""
	}
	return stem
}

// asciiUpper leaves other letters alone: strings.ToUpper makes an S of ſ,
// which is another name to every file system.
func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

// oneLine is s as a field of one line takes it: line breaks (YAML knows more
// of them than \n) and control characters become spaces, and the characters
// that turn the order of letters around go.
func oneLine(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\r\n", " ")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return shownRune(r)
	}, s))
}

func shownRune(r rune) rune {
	switch {
	case unicode.IsControl(r):
		return ' '
	case r >= '\u202A' && r <= '\u202E', r >= '\u2066' && r <= '\u2069':
		return -1
	}
	return r
}

// langOf is the language a new file's headings take: that of its title.
func langOf(title string) string {
	for _, r := range title {
		if unicode.Is(unicode.Cyrillic, r) {
			return "ru"
		}
	}
	return "en"
}
