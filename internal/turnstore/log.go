package turnstore

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	kindStart   = "start"
	kindIntent  = "intent"
	kindOutcome = "outcome"
	kindVersion = "version"
	kindOutside = "outside"
	kindLog     = "log"   // the first line: Text tells this log from another in its place
	kindSaved   = "saved" // Text is where a text of Path is kept
	kindGap     = "gap"   // lines were lost before this one
)

// outcome is what became of a change that was about to be made.
type outcome string

const (
	open    outcome = ""        // not judged yet
	landed  outcome = "landed"  // the disk holds After
	missed  outcome = "missed"  // the disk holds Before
	unclear outcome = "unclear" // the disk holds neither
)

type verdictOf struct {
	Outcome outcome `json:"outcome"`
	After   State   `json:"after"`
}

// entry is one line of a log.
type entry struct {
	Kind     string      `json:"kind"`
	ID       int64       `json:"id,omitempty"` // of an intent: the Seq of its first change
	Turn     string      `json:"turn,omitempty"`
	Body     string      `json:"body,omitempty"`
	Changes  []Change    `json:"changes,omitempty"`
	Outcomes []verdictOf `json:"outcomes,omitempty"`
	Path     string      `json:"path,omitempty"`
	Hash     string      `json:"hash,omitempty"`
	Origin   *Origin     `json:"origin,omitempty"`
	What     string      `json:"what,omitempty"`
	Text     string      `json:"text,omitempty"`
	Rewind   *rewind     `json:"rewind,omitempty"`
	RewindID string      `json:"rewind_id,omitempty"`
	Paths    []string    `json:"paths,omitempty"`
	Result   *Result     `json:"result,omitempty"`
	At       time.Time   `json:"at,omitzero"`
}

type record struct {
	Change
	outcome outcome
	first   bool // the first change of its intent
}

type start struct {
	pending string // the body with the undecided edits
	line    int
}

type outside struct{ turn, kind, what string }

// chatLog is a chat's log, read into memory.
type chatLog struct {
	name   string    // of its folder
	offset int64     // read up to here
	head   []byte    // the first line
	seen   time.Time // when the file was last written, as this process knows it
	unread error     // why the last reading failed: offset says nothing then
	lost   []entry
	marker string   // left by this process, for lost
	gaps   []string // markers of others: a process that ended with lines unwritten

	line      int
	damagedAt int // the last line that could not be read, 0 when all could
	gapAt     int // the last line that says something is missing
	seq       int64
	records   []*record
	intents   map[int64][]*record
	starts    map[string]start
	notes     map[string]Origin
	outside   []outside
	rewinds   []*rewind
	saved     []savedText // in the order they were kept
}

func newChatLog(name string) *chatLog {
	return &chatLog{name: name, intents: map[int64][]*record{}, starts: map[string]start{}, notes: map[string]Origin{}}
}

// load is the chat's log as it is now. The session is never nil: what could
// not be read is told in the error, and what this process knows is there.
func (s *Store) load(id string) (*chatLog, error) {
	name := dirName(id)
	sess := s.sessions[name]
	if sess == nil {
		sess = newChatLog(name)
		s.sessions[name] = sess
	}
	return sess, s.refresh(sess)
}

// refresh reads what was added to the log since: another core may have. Only
// whole lines count, the rest is a write that was cut.
func (s *Store) refresh(sess *chatLog) (err error) {
	defer func() { sess.unread = err }()
	fail := func(err error) error { return fmt.Errorf("read the journal of changes: %w", err) }
	path, err := s.own(ownFile, sess.name, logName)
	if err != nil {
		return fail(err)
	}
	markers, err := s.markersOf(sess.name)
	if err != nil {
		return fail(err)
	}
	sess.gaps = slices.DeleteFunc(markers, func(m string) bool { return m == sess.marker })
	size, written := int64(0), time.Time{}
	var f *os.File
	if fi, err := os.Lstat(path); err == nil {
		if sess.offset > 0 && fi.Size() == sess.offset && fi.ModTime().Equal(sess.seen) {
			// Nobody wrote to it since. Opening it is not free: a file just
			// written may be scanned first.
			return nil
		}
		size, written = fi.Size(), fi.ModTime()
		if f, err = os.Open(path); err != nil {
			return fail(err)
		}
		defer func() { _ = f.Close() }()
	} else if !isAbsent(err) {
		return fail(err)
	}
	if sess.offset > 0 {
		head := make([]byte, len(sess.head))
		if size >= sess.offset {
			if _, err := f.ReadAt(head, 0); err != nil {
				return fail(err)
			}
		}
		if size < sess.offset || !bytes.Equal(head, sess.head) {
			// Dropped, by another core or by hand; another may be in its place.
			lost, marker := sess.lost, sess.marker
			gaps := sess.gaps
			*sess = *newChatLog(sess.name)
			sess.lost, sess.marker, sess.gaps = lost, marker, gaps
			for _, e := range lost {
				sess.apply(e)
			}
		}
	}
	sess.seen = written
	if size == sess.offset {
		return nil
	}
	data, err := io.ReadAll(io.NewSectionReader(f, sess.offset, size-sess.offset))
	if err != nil {
		return fail(err)
	}
	for {
		line, rest, whole := bytes.Cut(data, []byte("\n"))
		if !whole {
			return nil
		}
		if sess.offset == 0 {
			sess.head = bytes.Clone(line)
		}
		sess.offset += int64(len(line)) + 1
		data = rest
		var e entry
		if json.Unmarshal(line, &e) != nil {
			sess.line++
			sess.damagedAt = sess.line
			continue
		}
		sess.apply(e)
	}
}

func (sess *chatLog) apply(e entry) {
	sess.line++
	switch e.Kind {
	case kindStart:
		// A turn that is continued started where it started.
		if _, again := sess.starts[e.Turn]; !again {
			sess.starts[e.Turn] = start{pending: e.Body, line: sess.line}
		}
	case kindIntent:
		recs := make([]*record, len(e.Changes))
		for i, c := range e.Changes {
			recs[i] = &record{Change: c, first: i == 0}
			sess.seq = max(sess.seq, c.Seq)
		}
		sess.intents[e.ID] = recs
		sess.records = append(sess.records, recs...)
	case kindOutcome:
		for i, r := range sess.intents[e.ID] {
			if i < len(e.Outcomes) {
				r.outcome, r.After = e.Outcomes[i].Outcome, e.Outcomes[i].After
			}
		}
	case kindVersion:
		if e.Origin != nil {
			sess.notes[noteKey(e.Path, e.Hash)] = *e.Origin
		}
	case kindOutside:
		sess.outside = append(sess.outside, outside{e.Turn, e.What, e.Text})
	case kindSaved:
		sess.saved = append(sess.saved, savedText{SavedText{Path: e.Path, At: e.Text, Time: e.At}, e.RewindID})
	case kindGap:
		sess.gapAt = sess.line
	case kindRewind, kindRewound, kindUndoing, kindUndone, kindClosed:
		sess.applyRewind(e)
	}
}

// log writes a line and applies it. One that cannot be written stays in memory
// and is written before the next, and its files are not to be returned: what
// is not on the disk does not outlive the process.
func (s *Store) log(sess *chatLog, e entry, sync bool) error {
	err := s.write(sess, e, sync)
	if err != nil {
		for i := range e.Changes {
			e.Changes[i].Before.Kept = false
			e.Changes[i].Before.Why = whyJournal
		}
		sess.lost = append(sess.lost, e)
		s.mark(sess)
	}
	sess.apply(e)
	return err
}

// write appends to the log what was lost before and e, right after the last
// whole line. The caller has just refreshed the session under this lock, and
// applies e: what is written only here, memory may not say before the disk.
func (s *Store) write(sess *chatLog, e entry, sync bool) error {
	if s.locked != nil {
		return s.locked
	}
	if sess.unread != nil {
		return sess.unread
	}
	var lines []entry
	if sess.offset == 0 {
		lines = append(lines, entry{Kind: kindLog, Text: rand.Text()})
	}
	if len(sess.gaps) > 0 {
		// Here and not at the end of time: the turns that start after it are
		// known in full.
		lines = append(lines, entry{Kind: kindGap})
	}
	lines = append(append(lines, sess.lost...), e)
	var buf []byte
	for _, one := range lines {
		line, err := json.Marshal(one)
		if err != nil {
			return fmt.Errorf("write the journal of changes: %w", err)
		}
		buf = append(append(buf, line...), '\n')
	}
	if _, err := s.ownFolder(sess.name); err != nil {
		return err
	}
	path, err := s.own(ownFile, sess.name, logName)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("write the journal of changes: %w", err)
	}
	err = f.Truncate(sess.offset)
	if err == nil {
		_, err = f.WriteAt(buf, sess.offset)
	}
	if err == nil && sync {
		err = f.Sync()
	}
	if err != nil {
		_ = f.Truncate(sess.offset)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write the journal of changes: %w", err)
	}
	if sess.offset == 0 {
		sess.head, _, _ = bytes.Cut(buf, []byte("\n"))
	}
	sess.offset += int64(len(buf))
	sess.lost = nil
	sess.seen = time.Time{} // read again next time, should this not be known
	if fi, err := os.Lstat(path); err == nil {
		sess.seen = fi.ModTime()
	}
	if len(sess.gaps) > 0 {
		sess.apply(entry{Kind: kindGap})
	}
	// A marker that stays makes a list say once more that it may be short.
	if sess.marker != "" {
		sess.gaps = append(sess.gaps, sess.marker)
	}
	for _, m := range sess.gaps {
		_ = s.removeOwn(gapsDir, m)
	}
	sess.gaps, sess.marker = nil, ""
	return nil
}

func (s *Store) logPath(id string) string { return filepath.Join(s.dir, dirName(id), logName) }

// sessionDirs are the folders of the chats that have a journal.
func (s *Store) sessionDirs() ([]string, error) {
	path, err := s.own(ownDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if isAbsent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !slices.Contains(ownDirs, e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

var plainName = regexp.MustCompile(`^([a-z0-9_-]{1,80}|[0-9]{8}T[0-9]{6}-[0-9a-f]{1,32})$`)

// dirName is the folder of a chat: its id, or a hash of one that is no folder
// name everywhere. The empty id is a chat too: changes made in none.
func dirName(id string) string {
	if plainName.MatchString(id) && !slices.Contains(ownDirs, id) && filepath.IsLocal(id) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return "id-" + hex.EncodeToString(sum[:16])
}
