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
// to a text they saw, and all of it is done under the lock.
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
	st, err := s.Read()
	if err != nil {
		return err
	}
	if st.Kind == KindAdopted && st.Replaces == "" {
		_, err := s.addLine(TopicRules, line, Write{Hash: st.Hash})
		return err
	}
	name := st.File
	if name == "" {
		name = other
	}
	if name == "" {
		name = FileName
	}
	// Before the read: a link out of the project reads as no file.
	if err := fsutil.CheckWriteInWorkspace(s.root, s.path(name)); err != nil {
		return err
	}
	data, err := fsutil.ReadInWorkspace(s.root, s.path(name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", name, err)
	}
	eol := Parse(data).eol()
	return s.writeFile(name, append(data, eol+"- "+line+eol...))
}
