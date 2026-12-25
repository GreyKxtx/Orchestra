// Package turnstore is the journal of what each turn changed on the disk:
// which file, from which bytes to which, and whose version that was. It lets a
// chat go back to the start of a turn with its files, and take that back.
//
// It never overwrites what somebody else wrote. What it does not know it says
// it does not know, and leaves the file alone.
package turnstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	blobsDir = "blobs"
	logName  = "log.jsonl"

	defaultFileLimit  = 8 << 20
	defaultTotalLimit = 512 << 20
)

// Source is the route a change took to the disk.
type Source string

const (
	SourceWrite  Source = "write"
	SourceDelete Source = "delete"
	SourceRename Source = "rename"
	SourceAccept Source = "accept"
	SourceOps    Source = "ops"
	SourceRewind Source = "rewind"
)

// Origin is who made a version. Mixed: the person's hand is in it too.
type Origin struct {
	Turn     string `json:"turn,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Mixed    bool   `json:"mixed,omitempty"`
}

// Change is one file changed once. Turn is the turn that wrote it to the disk,
// Owner.Turn the one that made the version: they differ when an edit is
// accepted later.
type Change struct {
	Seq     int64     `json:"seq"`
	Session string    `json:"session,omitempty"`
	Turn    string    `json:"turn,omitempty"`
	Path    string    `json:"path"`
	Source  Source    `json:"source"`
	Before  State     `json:"before"`
	After   State     `json:"after"`
	Owner   Origin    `json:"owner"` // who made After, settled when it was recorded
	At      time.Time `json:"at"`
}

// Next is what a file is about to become. Hash is that of the raw bytes, as
// fsutil.ComputeSHA256 gives it; with Data it may be left out.
type Next struct {
	Path   string
	Absent bool
	Hash   string
	Data   []byte
}

// Limits bound one kept file and all of them together: 0 is 8 MiB and 512 MiB.
type Limits struct{ File, Total int64 }

// Store is the journal of one project.
//
// Every use holds the project's lock file and mu, in that order: two cores may
// work on one project. Neither is held while Record's do runs, so do may
// record again; Restore and Undo wait until none runs in this process, and
// must not be called from one.
type Store struct {
	root string // as given
	real string // with its links resolved
	dir  string // .orchestra/turns
	lim  Limits

	mu       sync.Mutex
	locked   error // why the project's lock is not held, nil when it is
	sessions map[string]*chatLog
	total    int64 // bytes of all bodies
	running  int   // Record calls inside do

	// beforeReplace is called before each file Restore and Undo write; an
	// error stops them there. For tests.
	beforeReplace func(path string) error
}

// errNoJournal: nothing was ever recorded in this project.
var errNoJournal = errors.New("this project has no journal of changes")

// Open opens the journal of the project at root and settles what a core that
// stopped in the middle of a write left open. It creates nothing.
func Open(root string, lim Limits) (*Store, error) {
	if root == "" {
		return nil, errors.New("open the journal of changes: the project root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("open the journal of changes: %w", err)
	}
	real, err := fsutil.RealPath(abs)
	if err != nil {
		return nil, fmt.Errorf("open the journal of changes: %w", err)
	}
	if lim.File <= 0 {
		lim.File = defaultFileLimit
	}
	if lim.Total <= 0 {
		lim.Total = defaultTotalLimit
	}
	s := &Store{root: abs, real: real, dir: filepath.Join(abs, ".orchestra", "turns"), lim: lim, sessions: map[string]*chatLog{}}
	defer s.enter(false)()
	if s.locked != nil {
		// No journal yet, or one that cannot be used: each call says so itself,
		// and the project opens all the same.
		return s, nil
	}
	if entries, err := s.blobEntries(); err == nil {
		for _, e := range entries {
			if fi, err := e.Info(); err == nil {
				s.total += fi.Size()
			}
		}
	}
	dirs, err := s.sessionDirs()
	if err != nil {
		return s, nil
	}
	for _, name := range dirs {
		sess := newChatLog(name)
		if s.refresh(sess) == nil {
			s.settle(sess)
		}
	}
	return s, nil
}

// enter takes the store. Without the lock file (nothing to lock yet and write
// is false, or it cannot be taken) the caller still gets in, and s.locked says
// why nothing can be written.
func (s *Store) enter(write bool) (leave func()) {
	release, err := s.lockProject(write)
	s.mu.Lock()
	s.locked = err
	return func() {
		s.mu.Unlock()
		if release != nil {
			release()
		}
	}
}

func (s *Store) lockProject(write bool) (func(), error) {
	path := filepath.Join(s.dir, ".lock")
	if !write {
		if _, err := os.Stat(s.dir); errors.Is(err, fs.ErrNotExist) {
			return nil, errNoJournal
		}
	}
	if err := s.privateDir(s.dir); err != nil {
		return nil, err
	}
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return nil, err
	}
	return fsutil.LockFile(path)
}

// privateDir makes a folder of the journal: it holds the text of the project's
// files, and is nobody else's to read.
func (s *Store) privateDir(dir string) error {
	if err := fsutil.CheckWriteInWorkspace(s.root, dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o700)
}

// Record runs do, which makes the files next names what next says, and writes
// down what they were and what became of them. do runs exactly once and its
// error is returned as it is: a journal that fails does not stop the write, it
// makes the file one that cannot be returned.
//
// The order is the point: the old body, then the intent, then the disk. A core
// that stops anywhere leaves enough to judge what happened.
func (s *Store) Record(_ context.Context, session, turn string, src Source, next []Next, do func() error) error {
	sess, id := func() (*chatLog, int64) {
		defer s.enter(true)()
		sess, _ := s.load(session)
		id := s.intend(sess, session, turn, src, next)
		if id != 0 {
			s.running++
		}
		return sess, id
	}()
	if id == 0 {
		return do()
	}
	ok := false
	defer func() {
		defer s.enter(true)()
		s.running--
		_ = s.refresh(sess)
		s.judge(sess, id, ok)
	}()
	err := do()
	ok = err == nil
	return err
}

// intend keeps the bodies and writes the intent down; 0 when none of the files
// is the journal's business.
func (s *Store) intend(sess *chatLog, chat, turn string, src Source, next []Next) int64 {
	var changes []Change
	at := map[string]int{}
	now := time.Now().UTC()
	for _, n := range next {
		rel, abs, err := s.resolve(n.Path)
		if err != nil {
			continue
		}
		after := State{Absent: n.Absent}
		if !n.Absent {
			after.Hash, after.Size = n.Hash, int64(len(n.Data))
			if n.Data != nil {
				after.Hash = fsutil.ComputeSHA256(n.Data)
			}
		}
		owner := Origin{Turn: turn}
		if o, ok := sess.notes[noteKey(rel, after.Hash)]; ok && (after.Absent || after.Hash != "") {
			owner = o
			if owner.Turn == "" {
				owner.Turn = turn
			}
		}
		c := Change{Seq: sess.seq + int64(len(changes)) + 1, Session: chat, Turn: turn, Path: rel, Source: src, After: after, Owner: owner, At: now}
		if i, twice := at[pathKey(rel)]; twice {
			// Foo.go renamed to foo.go is one file where names have no case.
			if !n.Absent {
				c.Seq, c.Before = changes[i].Seq, changes[i].Before
				changes[i] = c
			}
			continue
		}
		c.Before = s.keep(s.readState(abs))
		at[pathKey(rel)] = len(changes)
		changes = append(changes, c)
	}
	if len(changes) == 0 {
		return 0
	}
	id := changes[0].Seq
	_ = s.log(sess, entry{Kind: kindIntent, ID: id, Changes: changes}, true)
	return id
}

// judge writes down what became of an intent. The disk says it, not do: a do
// that failed may have written some of its files. ok: do has run and did not
// fail, so a file whose new hash was not told is what do made it.
func (s *Store) judge(sess *chatLog, id int64, ok bool) {
	recs := sess.intents[id]
	if len(recs) == 0 {
		return // the chat was deleted meanwhile
	}
	e := entry{Kind: kindOutcome, ID: id}
	for _, r := range recs {
		v := verdictOf{Outcome: unclear, After: r.After}
		_, abs, err := s.resolve(r.Path)
		if err == nil {
			now, _ := s.readState(abs)
			told := r.After.Absent || r.After.Hash != ""
			switch {
			case same(now, r.Before):
				v.Outcome = missed
			case told && same(now, r.After), !told && ok && now.Hash != "":
				v.Outcome, v.After = landed, now
				v.After.Why = ""
			}
		}
		e.Outcomes = append(e.Outcomes, v)
	}
	_ = s.log(sess, e, false)
}

// settle judges the intents a core that is gone left open. One that is not
// gone writes its own outcome later, and the last one counts.
func (s *Store) settle(sess *chatLog) {
	for _, r := range sess.records {
		if r.outcome == open && r.first {
			s.judge(sess, r.Seq, false)
		}
	}
}

// TurnStarted marks the start of a turn. pending are the edits nobody has
// decided on at that moment, in whatever form the caller gives them.
func (s *Store) TurnStarted(session, turn string, pending []byte) error {
	defer s.enter(true)()
	sess, err := s.load(session)
	if err != nil {
		return err
	}
	if err := s.putBlob(pending, false); err != nil {
		return fmt.Errorf("record the start of a turn: %w", err)
	}
	return s.log(sess, entry{Kind: kindStart, Turn: turn, Body: fsutil.ComputeSHA256(pending)}, false)
}

// NoteVersion tells who made a version of a file, on the disk or not yet. An
// empty hash is the version in which the file is not there.
func (s *Store) NoteVersion(session, path, hash string, o Origin) error {
	rel, _, err := s.resolve(path)
	if err != nil {
		return nil // not the journal's business
	}
	defer s.enter(true)()
	sess, err := s.load(session)
	if err != nil {
		return err
	}
	if was, ok := sess.notes[noteKey(rel, hash)]; ok && was == o {
		return nil
	}
	return s.log(sess, entry{Kind: kindVersion, Path: rel, Hash: hash, Origin: &o}, false)
}

// OriginOf is the last NoteVersion of this version in this chat.
func (s *Store) OriginOf(session, path, hash string) (Origin, bool) {
	rel, _, err := s.resolve(path)
	if err != nil {
		return Origin{}, false
	}
	defer s.enter(false)()
	sess, _ := s.load(session)
	o, ok := sess.notes[noteKey(rel, hash)]
	return o, ok
}

// NoteOutside records what a turn did that no journal takes back: kind is
// "command", "commit" or "sent", what one line without secrets.
func (s *Store) NoteOutside(session, turn, kind, what string) error {
	defer s.enter(true)()
	sess, err := s.load(session)
	if err != nil {
		return err
	}
	return s.log(sess, entry{Kind: kindOutside, Turn: turn, What: kind, Text: what}, false)
}

// resolve gives the one name of a file in the project, whichever links it was
// named through, and its path. It refuses what leads outside, and what is not
// the journal's: git's store and Orchestra's own records.
func (s *Store) resolve(p string) (rel, abs string, err error) {
	if p != strings.TrimSpace(p) {
		return "", "", fmt.Errorf("a file whose name begins or ends with a space is not recorded: %q", p)
	}
	abs, given, err := fsutil.ResolveInWorkspace(s.root, p)
	if err != nil {
		return "", "", err
	}
	// The folder is resolved, the file is not: a link in its place is not what
	// the journal keeps, and must be seen as one.
	parent, rest := filepath.Dir(abs), filepath.Base(abs)
	for {
		if _, err := os.Lstat(parent); err == nil {
			break
		}
		up := filepath.Dir(parent)
		if up == parent {
			return "", "", fmt.Errorf("cannot resolve %s", p)
		}
		parent, rest = up, filepath.Join(filepath.Base(parent), rest)
	}
	real, err := fsutil.RealPath(parent)
	if err != nil {
		return "", "", fmt.Errorf("cannot resolve %s: %w", p, err)
	}
	abs = filepath.Join(real, rest)
	rel, err = filepath.Rel(s.real, abs)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", "", fmt.Errorf("%s %w", p, fsutil.ErrOutsideWorkspace)
	}
	rel = filepath.ToSlash(rel)
	for _, name := range []string{given, rel} {
		top, _, _ := strings.Cut(fsutil.CanonicalPath(name), "/")
		if fsutil.IsGitPath(name) || top == ".orchestra" {
			return "", "", fmt.Errorf("%s is not recorded", p)
		}
	}
	return rel, abs, nil
}

// pathKey is what two spellings of one file share. Where a file system usually
// has no case the names fold; should it have one after all, two files make one
// broken chain, and a broken chain is left alone.
func pathKey(rel string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(rel)
	}
	return rel
}

func noteKey(rel, hash string) string { return pathKey(rel) + "\x00" + hash }

// --- the log of one chat ---

const (
	kindStart   = "start"
	kindIntent  = "intent"
	kindOutcome = "outcome"
	kindVersion = "version"
	kindOutside = "outside"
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
	name   string // of its folder
	offset int64  // read up to here
	unread error  // why the last reading failed: offset says nothing then
	lost   []entry

	line      int
	damagedAt int // the last line that could not be read, 0 when all could
	seq       int64
	records   []*record
	intents   map[int64][]*record
	starts    map[string]start
	notes     map[string]Origin
	outside   []outside
	rewinds   []*rewind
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
	path := filepath.Join(s.dir, sess.name, logName)
	fi, err := os.Stat(path)
	size := int64(0)
	switch {
	case err == nil:
		size = fi.Size()
	case !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR):
		return fmt.Errorf("read the journal of changes: %w", err)
	}
	if size < sess.offset {
		// Dropped, by another core or by hand.
		lost := sess.lost
		*sess = *newChatLog(sess.name)
		sess.lost = lost
		for _, e := range lost {
			sess.apply(e)
		}
	}
	if size == sess.offset {
		return nil
	}
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return fmt.Errorf("read the journal of changes: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("read the journal of changes: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.NewSectionReader(f, sess.offset, size-sess.offset))
	if err != nil {
		return fmt.Errorf("read the journal of changes: %w", err)
	}
	for {
		line, rest, whole := bytes.Cut(data, []byte("\n"))
		if !whole {
			return nil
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
	case kindRewind, kindRewound, kindUndone, kindClosed:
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
	}
	sess.apply(e)
	return err
}

// write appends to the log what was lost before and e, right after the last
// whole line. The caller has just refreshed the session under this lock.
func (s *Store) write(sess *chatLog, e entry, sync bool) error {
	if s.locked != nil {
		return s.locked
	}
	if sess.unread != nil {
		return sess.unread
	}
	var buf []byte
	for _, one := range append(sess.lost[:len(sess.lost):len(sess.lost)], e) {
		line, err := json.Marshal(one)
		if err != nil {
			return fmt.Errorf("write the journal of changes: %w", err)
		}
		buf = append(append(buf, line...), '\n')
	}
	path := filepath.Join(s.dir, sess.name, logName)
	if err := s.privateDir(filepath.Dir(path)); err != nil {
		return err
	}
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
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
	sess.offset += int64(len(buf))
	sess.lost = nil
	return nil
}

func (s *Store) logPath(id string) string { return filepath.Join(s.dir, dirName(id), logName) }

// sessionDirs are the folders of the chats that have a journal.
func (s *Store) sessionDirs() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != blobsDir {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

var plainName = regexp.MustCompile(`^([a-z0-9_-]{1,80}|[0-9]{8}T[0-9]{6}-[0-9a-f]{1,32})$`)

// dirName is the folder of a chat: its id, or a hash of one that is no folder
// name everywhere. The empty id is a chat too: changes made in none.
func dirName(id string) string {
	if plainName.MatchString(id) && id != blobsDir && filepath.IsLocal(id) {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return "id-" + hex.EncodeToString(sum[:16])
}
