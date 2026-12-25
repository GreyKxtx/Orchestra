// Package proof holds what an item of a task is proven by: the claim attached
// to it, the record of the core's last run of it, and whether that record still
// speaks of the code as it is now. It is data and rules only: it runs no
// command and asks nobody, whoever does tells it what came of it.
package proof

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Kind is what a claim points at.
type Kind string

const (
	Command Kind = "command" // proves by itself: it ends as expected or not
	Shot    Kind = "shot"    // a picture for the person to look at
	Place   Kind = "code"    // a place in the code for the person to look at
)

// Claim is what an item is said to be proven by. It says nothing of whether it
// is: only a Record does.
type Claim struct {
	Kind         Kind     `json:"kind"`
	Command      string   `json:"command,omitempty"`
	ExpectExit   int      `json:"expect_exit,omitempty"`
	ExpectStdout string   `json:"expect_stdout,omitempty"`
	Shot         string   `json:"shot,omitempty"`  // name of a stored picture
	Path         string   `json:"path,omitempty"`  // a place in the code: the file
	Quote        string   `json:"quote,omitempty"` // and its text
	Scope        []string `json:"scope,omitempty"` // files and folders, set by a person only; empty is the whole project
	ByModel      bool     `json:"by_model,omitempty"`
}

// byPerson reports a claim that shows what to look at and proves nothing until
// a person has.
func (c Claim) byPerson() bool { return c.Kind == Shot || c.Kind == Place }

// Validate refuses a claim that could prove nothing, or something else than
// what it shows.
func (c Claim) Validate() error {
	onlyFor := func(kind Kind, set bool, field string) error {
		if set && c.Kind != kind {
			return fmt.Errorf("%s belongs to a proof of kind %q, not %q", field, kind, c.Kind)
		}
		return nil
	}
	if err := errors.Join(
		onlyFor(Command, c.Command != "", "command"),
		onlyFor(Command, c.ExpectExit != 0, "expect_exit"),
		onlyFor(Command, c.ExpectStdout != "", "expect_stdout"),
		onlyFor(Shot, c.Shot != "", "shot"),
		onlyFor(Place, c.Path != "", "path"),
		onlyFor(Place, c.Quote != "", "quote"),
	); err != nil {
		return err
	}
	switch c.Kind {
	case Command:
		if strings.TrimSpace(c.Command) == "" {
			return errors.New("the command is empty")
		}
		if strings.ContainsRune(c.Command, 0) {
			return errors.New("the command holds a NUL byte")
		}
	case Shot:
		if c.Shot == "" || c.Shot == "." || c.Shot == ".." || strings.ContainsAny(c.Shot, `/\:`) {
			return fmt.Errorf("%q is not the name of a picture", c.Shot)
		}
	case Place:
		if err := checkPath(c.Path); err != nil {
			return err
		}
		if strings.TrimSpace(c.Quote) == "" {
			return errors.New("the quote is empty")
		}
		if len(c.Scope) > 0 {
			return errors.New("a place in the code has no scope: it is its own")
		}
	default:
		return fmt.Errorf("unknown kind of proof %q", c.Kind)
	}
	if len(c.Scope) > 0 && c.ByModel {
		return errors.New("only a person narrows the scope of a proof")
	}
	for _, s := range c.Scope {
		if err := checkPath(s); err != nil {
			return fmt.Errorf("scope: %w", err)
		}
		if isText(s) {
			return fmt.Errorf("scope: %s is a text, and no change of a text makes a proof stale", s)
		}
	}
	return nil
}

// checkPath takes a path of the project's code as a View names it: from the
// root, with /, in its shortest form.
func checkPath(p string) error {
	switch {
	case p == "" || p == ".":
		return errors.New("the path is empty")
	case strings.Contains(p, `\`):
		return fmt.Errorf("path %q: write it with /", p)
	case path.IsAbs(p), len(p) > 1 && p[1] == ':' && unicode.IsLetter(rune(p[0])):
		return fmt.Errorf("path %q: write it from the root of the project", p)
	case slices.Contains(strings.Split(p, "/"), ".."):
		return fmt.Errorf("path %q leads out of the project", p)
	case path.Clean(p) != p:
		return fmt.Errorf("path %q: write it as %q", p, path.Clean(p))
	case isRecord(p):
		return fmt.Errorf("path %q is not the project's code", p)
	}
	return nil
}

// isRecord reports a path inside a repository's store or Orchestra's own
// folder.
func isRecord(p string) bool {
	return fsutil.IsGitPath(p) || slices.Contains(strings.Split(fsutil.CanonicalPath(p), "/"), ".orchestra")
}

// isBackup reports the copy an accept leaves beside a file it changed. It is
// no code, or the accept itself would make the proof stale.
func isBackup(p string) bool { return strings.HasSuffix(strings.ToLower(p), ".orchestra.bak") }

// isText reports a file of words only. The tasks are such files too.
func isText(p string) bool { return strings.EqualFold(path.Ext(p), ".md") }

// Digest names what the claim proves. A record and an approval hold for one
// digest: another command or expectation is another claim. Who proposed it is
// not part of it, so a person's approval does not change what was approved.
func (c Claim) Digest() string {
	scope := slices.Clone(c.Scope)
	slices.Sort(scope)
	return digestOf(append([]string{
		"claim", string(c.Kind), c.Command, strconv.Itoa(c.ExpectExit), c.ExpectStdout, c.Shot, c.Path, c.Quote,
	}, scope...)...)
}

// digestOf hashes the parts so that no two lists of them read the same.
func digestOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		addPart(h, p)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func addPart(h hash.Hash, p string) {
	fmt.Fprintf(h, "%d:", len(p))
	h.Write([]byte(p))
}
