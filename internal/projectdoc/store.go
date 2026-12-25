package projectdoc

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Kind is what a project has for a document.
type Kind string

const (
	KindNone        Kind = "none"
	KindTemplate    Kind = "template"    // what `orchestra init` used to write, untouched
	KindHandwritten Kind = "handwritten" // an ORCHESTRA.md of the project's own
	KindAdopted     Kind = "adopted"     // the document Orchestra made (Marker)
	KindFallback    Kind = "fallback"    // no ORCHESTRA.md, another agent's file is read
)

// fallbackNames are the files read when there is no ORCHESTRA.md, in order:
// memory.FallbackNames after its first. A test holds the two together.
var fallbackNames = []string{"AGENTS.md", "CLAUDE.md", ".cursorrules"}

const (
	documentLock  = ".orchestra/ORCHESTRA.md.lock"
	proposalsFile = ".orchestra/doc_proposals.json"
)

var (
	// ErrStale: the file is not the one the caller has seen.
	ErrStale = errors.New("the file has changed since it was read")
	// ErrNotAdopted: Orchestra did not make this file and does not edit it.
	ErrNotAdopted = errors.New(FileName + " is not a document made by Orchestra")
	// ErrUnknownTopic: there are six topics, and this is none of them (or none
	// a line may be proposed for).
	ErrUnknownTopic = errors.New("no such topic")
	// ErrBreaksTopics: with this text the file would read as other topics than
	// it should: a heading of the first or second level, a code block that is
	// not closed, or Marker.
	ErrBreaksTopics = errors.New("the text changes other topics: it has a heading of the first or second level, or a code block that is not closed")
	// ErrNoProposal: it was answered already, or never was.
	ErrNoProposal = errors.New("no such proposal")
	// ErrHasText: ORCHESTRA.md has text the request would lose.
	ErrHasText = errors.New(FileName + " has text of its own")
	// ErrBadLine: a line to add or propose is empty or too long.
	ErrBadLine = errors.New("not a line for the document")
)

// OverLimitError: the topic's text is larger than the topic may be.
type OverLimitError struct {
	Topic         TopicID
	Tokens, Limit int
}

func (e *OverLimitError) Error() string {
	return fmt.Sprintf("%s takes %d tokens of %d", e.Topic, e.Tokens, e.Limit)
}

// ReplacesError: with its first text the document takes the place of File,
// which the model reads now, and nobody said yes to that.
type ReplacesError struct{ File string }

func (e *ReplacesError) Error() string {
	return fmt.Sprintf("with this text the model stops reading %s", e.File)
}

// State is what the project has now.
type State struct {
	Kind     Kind
	File     string   // the file the model reads; "": none
	Hash     string   // of ORCHESTRA.md if there is one, else of File; "": neither
	Replaces string   // the document says nothing and this file is read; the first text ends that
	Doc      Document // ORCHESTRA.md, or File when there is none
	Shadowed []string // instruction files with text that the model does not see
}

// Store reads and changes the document of one project. Changes are made under
// a lock file, so two windows or two processes do not lose each other's.
type Store struct {
	root string
	now  func() time.Time
	// beforeReplace, in tests, runs when the new file is ready and about to take the old one's place.
	beforeReplace func()
}

// Open gives the store of the project in root. It touches nothing.
func Open(root string) *Store { return &Store{root: root, now: time.Now} }

func (s *Store) path(name string) string { return filepath.Join(s.root, filepath.FromSlash(name)) }

// readOwn reads ORCHESTRA.md. One that leads out of the project is not read by
// anybody and counts as missing; writing over it is refused in write.
func (s *Store) readOwn() (data []byte, exists bool, err error) {
	data, err = fsutil.ReadInWorkspace(s.root, s.path(FileName))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", FileName, err)
	}
	return data, true, nil
}

type source struct {
	name string
	data []byte
	says Says
}

// fallbacks are the other instruction files the model may read: those that have
// text, or, when none has, those with headings other than the bare topics.
// One that is ORCHESTRA.md under another name (a link) is not another file.
func (s *Store) fallbacks() []source {
	own, _ := os.Stat(s.path(FileName))
	var out, silent []source
	for _, name := range fallbackNames {
		data, err := fsutil.ReadInWorkspace(s.root, s.path(name))
		if err != nil {
			continue
		}
		if st, err := os.Stat(s.path(name)); err == nil && own != nil && os.SameFile(own, st) {
			continue
		}
		switch says := Judge(data, s.root, s.root); says {
		case SaysText:
			out = append(out, source{name, data, says})
		case SaysHeadings:
			silent = append(silent, source{name, data, says})
		}
	}
	if len(out) == 0 {
		return silent
	}
	return out
}

func isBlank(data []byte) bool {
	return strings.TrimSpace(strings.TrimPrefix(string(data), byteOrderMark)) == ""
}

// Read tells what the project has. It writes nothing.
func (s *Store) Read() (State, error) {
	own, exists, err := s.readOwn()
	if err != nil {
		return State{}, err
	}
	return s.stateOf(own, exists, s.fallbacks()), nil
}

func (s *Store) stateOf(own []byte, exists bool, others []source) State {
	st := State{Kind: KindNone, Doc: Parse(own)}
	if exists {
		st.Hash = fsutil.ComputeSHA256(own)
	}
	read := func() {
		// Headings of its own are read only where no other file says more.
		says := Judge(own, s.root, s.root)
		if says == SaysText || says == SaysHeadings && (len(others) == 0 || others[0].says == SaysHeadings) {
			st.File = FileName
		} else if len(others) > 0 {
			st.File, st.Replaces = others[0].name, others[0].name
			others = others[1:]
		}
	}
	switch {
	case st.Doc.Adopted():
		st.Kind = KindAdopted
		read()
	case isBlank(own):
		if len(others) == 0 {
			break
		}
		st.Kind, st.File, st.Doc = KindFallback, others[0].name, Parse(others[0].data)
		if !exists {
			st.Hash = fsutil.ComputeSHA256(others[0].data)
		}
		others = others[1:]
	case isOldTemplate(own):
		st.Kind, st.File = KindTemplate, FileName
	default:
		st.Kind = KindHandwritten
		read()
	}
	for _, o := range others {
		st.Shadowed = append(st.Shadowed, o.name)
	}
	return st
}

// lock takes the two locks every change is made under, always in this order:
// the document's own (the document and its proposals), then the project's,
// which the applier holds while it writes the edits of a turn, ORCHESTRA.md
// among them. The applier takes only the second and never calls the store, so
// neither waits for the other in a circle.
func (s *Store) lock() (release func(), err error) {
	if err := s.checkLocks(); err != nil {
		return nil, err
	}
	document, err := fsutil.LockFile(s.path(documentLock))
	if err != nil {
		return nil, err
	}
	project, err := fsutil.LockProject(s.root)
	if err != nil {
		document()
		return nil, err
	}
	return func() {
		project()
		document()
	}, nil
}

// checkLocks reports a lock file that would lie outside the project.
func (s *Store) checkLocks() error {
	for _, path := range []string{s.path(documentLock), fsutil.ProjectLockPath(s.root)} {
		if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
			return err
		}
	}
	return nil
}

// writeFile replaces a file as a whole; before is what the change was made
// from, nil for no file. An editor takes no lock, so the file is compared once
// more at the last moment: one that has changed stays, and is ErrStale. A link
// to a file of the project stays a link.
func (s *Store) writeFile(name string, before, data []byte) error {
	path := s.path(name)
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		perm = st.Mode().Perm()
	}
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if path, err = fsutil.RealPath(path); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return fsutil.AtomicWriteFileIf(path, data, perm, func() error {
		if s.beforeReplace != nil {
			s.beforeReplace()
		}
		now, err := fsutil.ReadInWorkspace(s.root, s.path(name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if (err == nil) != (before != nil) || !bytes.Equal(now, before) {
			return ErrStale
		}
		return nil
	})
}

// Write is what a change rests on.
type Write struct {
	Hash string // of the ORCHESTRA.md the person has seen
	// Replaces is the file the person agreed to stop the model reading (see
	// State.Replaces); "": they were not asked.
	Replaces string
}

// SetTopic replaces the text of one topic. Whatever it refuses leaves the file
// as it was.
func (s *Store) SetTopic(id TopicID, text string, w Write) (State, error) {
	if _, ok := TopicByID(id); !ok {
		return State{}, fmt.Errorf("%w: %q", ErrUnknownTopic, id)
	}
	release, err := s.lock()
	if err != nil {
		return State{}, err
	}
	defer release()
	return s.change(id, w, func(string) string { return text })
}

// AddLine adds one item to the end of a topic's text. A decision gets today's
// date unless the line has one.
func (s *Store) AddLine(id TopicID, line string, w Write) (State, error) {
	if _, ok := TopicByID(id); !ok {
		return State{}, fmt.Errorf("%w: %q", ErrUnknownTopic, id)
	}
	release, err := s.lock()
	if err != nil {
		return State{}, err
	}
	defer release()
	return s.addLine(id, line, w)
}

func (s *Store) addLine(id TopicID, line string, w Write) (State, error) {
	line = oneLine(line)
	if line == "" {
		return State{}, fmt.Errorf("%w: it is empty", ErrBadLine)
	}
	if id == TopicDecisions && !dateRe.MatchString(line) {
		line = s.now().Format(time.DateOnly) + ": " + line
	}
	return s.change(id, w, func(old string) string { return join("\n", old, "- "+line) })
}

var (
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\b[\s:.,—–-]*`)
	bulletRe = regexp.MustCompile(`^[-*+](?: |$)`)
)

// oneLine is a list item's text: no line breaks and no mark of a list.
func oneLine(s string) string {
	return bulletRe.ReplaceAllString(strings.Join(strings.Fields(s), " "), "")
}

// change makes one topic's new text out of its old one and writes the file. The
// lock is held and the topic is known.
func (s *Store) change(id TopicID, w Write, edit func(old string) string) (State, error) {
	own, exists, err := s.readOwn()
	if err != nil {
		return State{}, err
	}
	before := Parse(own)
	if !exists || !before.Adopted() {
		return State{}, ErrNotAdopted
	}
	if fsutil.ComputeSHA256(own) != w.Hash {
		return State{}, ErrStale
	}
	text := cleanText(edit(before.Text(id)))
	topic, _ := TopicByID(id)
	if n := Tokens(text); n > topic.Limit {
		return State{}, &OverLimitError{Topic: id, Tokens: n, Limit: topic.Limit}
	}
	after := Parse(before.With(id, text).Bytes())
	if openFence(text).mark != "" || !after.Has(id) || after.Text(id) != text || !sameButTopic(before, after, id) {
		return State{}, ErrBreaksTopics
	}
	others := s.fallbacks()
	if file := s.stateOf(own, true, others).Replaces; file != "" && w.Replaces != file && s.stateOf(after.Bytes(), true, others).File == FileName {
		return State{}, &ReplacesError{File: file}
	}
	if err := s.writeFile(FileName, own, after.Bytes()); err != nil {
		return State{}, err
	}
	return s.Read()
}

// sameButTopic reports that the two read the same outside one topic.
func sameButTopic(a, b Document, id TopicID) bool {
	for _, t := range Topics {
		if t.ID != id && (a.Has(t.ID) != b.Has(t.ID) || a.Text(t.ID) != b.Text(t.ID)) {
			return false
		}
	}
	return a.Adopted() == b.Adopted() && slices.Equal(a.restPieces(), b.restPieces())
}

// Protects reports that rel, a path in the project, is not the model's to
// write: the document Orchestra made and the proposals for it. An ORCHESTRA.md
// somebody wrote by hand is a file like any other.
func Protects(root, rel string) bool {
	name := fsutil.CanonicalPath(rel)
	if name == proposalsFile || sameFile(root, rel, proposalsFile) {
		return true
	}
	if name != strings.ToLower(FileName) && !sameFile(root, rel, FileName) {
		return false
	}
	own, exists, err := Open(root).readOwn()
	return err != nil || exists && Parse(own).Adopted()
}

// sameFile finds a file under a name that does not look like it: a link, or
// the short name Windows gives it.
func sameFile(root, rel, name string) bool {
	a, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return false
	}
	b, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
	return err == nil && os.SameFile(a, b)
}
