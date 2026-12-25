// Package commands says which commands check a project: what its build files
// give and what its document names, with the words that will really run and a
// key a person's consent is remembered by. It runs nothing.
//
// The build files are read by internal/projectdoc, which names the project's
// commands for a person: both mean the same by "test". What is decided here is
// what of it may run as a check, how its output is read and what consent
// covers.
//
// Consent covers the words and the files they name, not the project's code: a
// test runs what the project holds, installed packages too, and a tool follows
// its own settings, which are not looked at here (pytest.ini, "jest" in
// package.json). Whoever asks says so; Besides has it command by command.
//
// Whoever runs a command sets NoDefaultCurrentDirectoryInExePath=1 in its
// environment: without it Windows looks for a program in the project's folder
// before anywhere else. A file that would be found so is a doubt here, but it
// may come after the list was made. It also gives git the safe settings of
// internal/git (SafeEnv), without the secrets that environment may have: go and
// other tools ask git for the state of the project, and git starts what the
// project's own .git/config names. With that and GOFLAGS=-buildvcs=false in the
// environment golangci-lint, which starts go itself, could be Known; until it is
// given both, it is not.
package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Kind is what a command checks. They run in this order.
type Kind string

const (
	Build Kind = "build"
	Vet   Kind = "vet"
	Types Kind = "types"
	Test  Kind = "test"
	Cover Kind = "cover"
)

var kinds = []Kind{Build, Vet, Types, Test, Cover}

// The names of what reads a command's output (internal/verify/parse).
const (
	parserGoTest = "go_test_json"
	parserGo     = "go_diag"
	parserTSC    = "tsc"
)

const (
	sourceDetected = "detected"
	sourceDoc      = "doc"
)

// coverFile stands in an argument for the file a run writes its cover profile
// to: WithCoverFile puts a real one there, after the key is compared.
const coverFile = "{cover}"

// Command is one command to run, in a folder of the project.
type Command struct {
	Kind    Kind     `json:"kind"`
	Line    string   `json:"line,omitempty"`    // through the shell, as a person wrote it
	Program string   `json:"program,omitempty"` // or a program with its arguments
	Args    []string `json:"args,omitempty"`
	Dir     string   `json:"dir,omitempty"`    // from the project's root
	Parser  string   `json:"parser,omitempty"` // go_test_json | go_diag | tsc | ""
	Source  string   `json:"source"`           // detected | doc
	// Script is what a package manager will run for it, in order: the script
	// with its pre- and post- ones, and the scripts they run in turn. It is as
	// it may be shown. A script that is called in a way not known here is left
	// out, and Doubts and Hidden say so.
	Script []string `json:"script,omitempty"`
	// Files are what it names or its manager is set up by. Their content is in
	// the key and is not shown.
	Files []File `json:"files,omitempty"`
	// Hidden: it runs something whose words stand neither in Line nor in
	// Script — a Makefile, a script file, another program's tasks, an install
	// that comes first.
	Hidden bool `json:"hidden,omitempty"`
	// Known: every word of it and of the scripts behind it has a rule here, out
	// of a short list of programs (known.go), and every file of the project it
	// leads to is in the key. False for whatever was not made by this package.
	Known bool `json:"known,omitempty"`
	// Doubts say why it is not Known, the first few of them.
	Doubts []Note `json:"doubts,omitempty"`
	// Besides is what may run or choose what runs beside the words shown. A
	// person is told of it with the command; it is in the key.
	Besides []Note `json:"besides,omitempty"`

	raw string // a print of the scripts as they are, and of the ones Script cannot tell
}

// List is what checks a project, and what does not though it might be thought
// to.
type List struct {
	Commands []Command `json:"commands"`
	LeftOut  []LeftOut `json:"left_out,omitempty"`
}

// LeftOut is something that is not on the list. Text and Detail are as they
// may be shown.
type LeftOut struct {
	Kind Kind   `json:"kind,omitempty"` // empty: whatever the folder has
	Dir  string `json:"dir,omitempty"`
	Text string `json:"text,omitempty"` // the command, where there is one
	Note
}

// Note is a reason, and what it is about.
type Note struct {
	Reason Reason `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// Reason is why a command is not on the list, or is not Known.
type Reason string

// Why something is left out.
const (
	NotACheck  Reason = "not_a_check"       // it serves or ships, or the document names it for that
	Loads      Reason = "loads"             // it loads something from the network or installs
	NotFound   Reason = "not_found"         // the script or the program it calls cannot be found
	Unreadable Reason = "unreadable"        // a folder or a build file cannot be read
	Unseen     Reason = "unseen_characters" // a name or a path in it is not what it looks like
	OverLimit  Reason = "over_limit"        // there is more than is taken or read
	Outside    Reason = "outside_workspace" // the workspace above does not name the folder
	FromTop    Reason = "run_from_top"      // the top of its workspace has the same script
	NoCommand  Reason = "no_command"        // the document's row names no command
	NotClear   Reason = "not_clear"         // the document's options cannot be read, so not kept either
)

// Why a command is not Known; OverLimit is one too.
const (
	ShellForm      Reason = "shell_form"
	UnknownProgram Reason = "unknown_program"
	UnknownOption  Reason = "unknown_option"
	UnknownFolder  Reason = "unknown_folder"
	AnyPackage     Reason = "any_package" // it runs in packages nobody here can name
	Variable       Reason = "variable"
	Setup          Reason = "manager_setup"
	UnreadFile     Reason = "unread_file"
	RunsItself     Reason = "runs_itself" // a script that comes back to itself: it may never end
	MayInstall     Reason = "may_install" // its manager may install the packages first; one of Besides too
)

// What Besides tells of.
const (
	InstallScript Reason = "install_script" // a script an install runs, with its words
	ManagerHook   Reason = "manager_hook"   // a file whose code the manager runs
	ToolSettings  Reason = "tool_settings"  // the tool follows its own settings in the project, which are not looked at
)

// File is one file behind a command.
type File struct {
	Path string `json:"path"` // from the project's root, or as it is written when it is outside
	Sum  string `json:"-"`    // of its content and of where a link leads
	// Unread: it is not there, too large or outside the project, so the key
	// does not know what is in it.
	Unread bool `json:"unread,omitempty"`
}

// Unsure reports that the key may not cover all that the command runs: consent
// to it holds for one run, not for the next one with the same key. That is the
// rule, and a Known command the exception.
func (c Command) Unsure() bool {
	return !c.Known || slices.ContainsFunc(c.Files, func(f File) bool { return f.Unread })
}

// Text is the command in one line, as a person is shown it: what is not seen
// is written out, as \u200b. Line and Args are as they run. The folder is not
// in it.
func (c Command) Text() string {
	if c.Line != "" {
		return shown(c.Line)
	}
	words := []string{c.Program}
	for _, a := range c.Args {
		if a == "" || strings.ContainsAny(a, " \t\n\"'\\;&|<>()$`*?#") {
			a = strconv.Quote(a)
		}
		words = append(words, a)
	}
	return shown(strings.Join(words, " "))
}

// WithCoverFile is the command with the file its cover profile goes to. The
// key is of the command without it.
func (c Command) WithCoverFile(file string) Command {
	c.Args = slices.Clone(c.Args)
	for i := range c.Args {
		c.Args[i] = strings.ReplaceAll(c.Args[i], coverFile, file)
	}
	return c
}

// Key is a print of the list: its order, every command with its folder, the
// scripts behind it and the content of the files it names. Consent is to
// exactly this. It is worked out from a list just made by Detect, WithDoc or
// Resolve: the sums of the files do not travel in JSON.
func Key(list []Command) string {
	h := sha256.New()
	// Each part with its length in front, each list with its count: no two
	// lists are written the same.
	put := func(parts ...string) {
		fmt.Fprintf(h, "%d[", len(parts))
		for _, s := range parts {
			fmt.Fprintf(h, "%d:%s", len(s), s)
		}
	}
	put("v2", strconv.Itoa(len(list)))
	for _, c := range list {
		put(string(c.Kind), c.Line, c.Program, c.Dir, c.raw, strconv.FormatBool(c.Hidden), strconv.FormatBool(c.Known))
		put(c.Args...)
		put(c.Script...)
		for _, b := range c.Besides {
			put(string(b.Reason), b.Detail)
		}
		put(strconv.Itoa(len(c.Besides)))
		put(strconv.Itoa(len(c.Files)))
		for _, f := range c.Files {
			put(f.Path, f.Sum, strconv.FormatBool(f.Unread))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// inOrder sorts by kind, keeps the order within one, and cuts the list to
// maxCommands. The tests are never cut: a list without them reads as checked.
func (l List) inOrder() List {
	slices.SortStableFunc(l.Commands, func(a, b Command) int {
		return slices.Index(kinds, a.Kind) - slices.Index(kinds, b.Kind)
	})
	room := maxCommands
	for _, c := range l.Commands {
		if c.Kind == Test {
			room--
		}
	}
	kept := []Command{}
	for _, c := range l.Commands {
		if c.Kind != Test {
			if room--; room < 0 {
				l.LeftOut = append(l.LeftOut, c.leftOut(Note{OverLimit, fmt.Sprintf("%d commands", maxCommands)}))
				continue
			}
		}
		kept = append(kept, c)
	}
	l.Commands = kept
	return l
}

func (c Command) leftOut(why Note) LeftOut {
	return LeftOut{Kind: c.Kind, Dir: shown(c.Dir), Text: c.Text(), Note: why}
}
