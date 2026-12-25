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
// test runs what the project holds, installed packages too, and whoever asks
// says so.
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
	// with its pre- and post- ones, and the scripts they run in turn.
	Script []string `json:"script,omitempty"`
	// Files are what it names or its manager is set up by. Their content is in
	// the key and is not shown.
	Files []File `json:"files,omitempty"`
	// Hidden: it runs something whose words stand neither in Line nor in
	// Script — a Makefile, a script file, another program's tasks.
	Hidden bool `json:"hidden,omitempty"`
}

// File is one file behind a command.
type File struct {
	Path string `json:"path"` // from the project's root, or as it is written when it is outside
	Sum  string `json:"-"`    // of its content and of where a link leads
	// Unread: it is not there, too large or outside the project, so the key
	// does not know what is in it.
	Unread bool `json:"unread,omitempty"`
}

// Unsure reports that the key does not cover all that the command names:
// consent to it holds for one run, not for the next one with the same key.
func (c Command) Unsure() bool {
	return slices.ContainsFunc(c.Files, func(f File) bool { return f.Unread })
}

// Text is the command in one line, as a person is shown it. The folder is not
// in it.
func (c Command) Text() string {
	if c.Line != "" {
		return c.Line
	}
	words := []string{c.Program}
	for _, a := range c.Args {
		if a == "" || strings.ContainsAny(a, " \t\n\"'\\;&|<>()$`*?#") {
			a = strconv.Quote(a)
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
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
	put("v1", strconv.Itoa(len(list)))
	for _, c := range list {
		put(string(c.Kind), c.Line, c.Program, c.Dir, strconv.FormatBool(c.Hidden))
		put(c.Args...)
		put(c.Script...)
		put(strconv.Itoa(len(c.Files)))
		for _, f := range c.Files {
			put(f.Path, f.Sum, strconv.FormatBool(f.Unread))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// inOrder sorts by kind and keeps the order within one.
func inOrder(list []Command) []Command {
	slices.SortStableFunc(list, func(a, b Command) int {
		return slices.Index(kinds, a.Kind) - slices.Index(kinds, b.Kind)
	})
	return list
}
