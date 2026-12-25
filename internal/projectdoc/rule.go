package projectdoc

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// AddRule puts a rule a person agreed to where the model reads its rules: in a
// document Orchestra made, into "Code rules" within its limit; in any other
// file, at its end. No hash is asked for: the person answered to the line, not
// to a text they saw. So a file that somebody saves meanwhile is read anew and
// gets the line then; ErrStale says that it changed every time.
//
// While another agent's file is read beside an empty document the rule goes
// into that file: with a first text in the document the model would stop
// reading it. other is the file to use when the project has none of those the
// store knows; "" is ORCHESTRA.md.
func (s *Store) AddRule(line, other string) error {
	line = oneLine(line)
	if line == "" {
		return fmt.Errorf("%w: it is empty", ErrBadLine)
	}
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	for range ruleAttempts {
		if err = s.addRule(line, other); !errors.Is(err, ErrStale) {
			break
		}
	}
	return err
}

// ruleAttempts is how often a rule is tried on a file that keeps changing.
const ruleAttempts = 5

// RuleFile is the file AddRule would write to now, for the question put to the
// person.
func (s *Store) RuleFile(other string) (string, error) {
	st, err := s.Read()
	if err != nil {
		return "", err
	}
	return st.ruleFile(other), nil
}

func (st State) ruleFile(other string) string {
	switch {
	case st.Kind == KindAdopted && st.Replaces == "":
		return FileName
	case st.File != "":
		return st.File
	case other != "":
		return other
	default:
		return FileName
	}
}

func (s *Store) addRule(line, other string) error {
	st, err := s.Read()
	if err != nil {
		return err
	}
	if st.Kind == KindAdopted && st.Replaces == "" {
		_, err := s.addLine(TopicRules, line, Write{Hash: st.Hash})
		return err
	}
	name := st.ruleFile(other)
	// Before the read: a link out of the project reads as no file.
	if err := fsutil.CheckWriteInWorkspace(s.root, s.path(name)); err != nil {
		return err
	}
	data, err := fsutil.ReadInWorkspace(s.root, s.path(name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", name, err)
	}
	eol := Parse(data).eol()
	return s.writeFile(name, data, append(data, eol+"- "+line+eol...))
}
