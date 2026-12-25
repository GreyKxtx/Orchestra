// Package turnstore is the journal of what each turn changed on the disk:
// which file, from which bytes to which, and whose version that was. It lets a
// chat go back to the start of a turn with its files, and take that back.
//
// It never overwrites what somebody else wrote. What it does not know it says
// it does not know, and leaves the file alone.
package turnstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	blobsDir = "blobs"
	gapsDir  = "gaps"
	asideDir = "aside" // files on their way out of the project or into it
	savedDir = "saved" // texts that could not go back; never deleted
	logName  = "log.jsonl"

	defaultFileLimit  = 8 << 20
	defaultTotalLimit = 512 << 20
)

// ownDirs are the folders of the store that are not a chat's.
var ownDirs = []string{blobsDir, gapsDir, asideDir, savedDir}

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
	dir  string // .orchestra/turns under real
	lim  Limits

	mu       sync.Mutex
	locked   error // why the project's lock is not held, nil when it is
	sessions map[string]*chatLog
	total    int64 // bytes of all bodies
	running  int   // Record calls inside do

	// beforeReplace is called before each file Restore and Undo write; an
	// error stops them there. For tests.
	beforeReplace func(path string) error
	// afterRead is called between the two looks of readStill. For tests.
	afterRead func()
	// at is called at the moments of a replacement where the file may change
	// under it or the core may stop. For tests.
	at func(moment, path string)
	// swap is fsutil.SwapFileIf. For tests.
	swap func(prepared, path, aside string, check func() error) (string, error)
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
	s := &Store{root: abs, real: real, dir: filepath.Join(real, ".orchestra", "turns"), lim: lim, sessions: map[string]*chatLog{}, swap: fsutil.SwapFileIf}
	defer s.enter(false)()
	if s.locked != nil {
		// No journal yet, or one that cannot be used: each call says so itself,
		// and the project opens all the same.
		return s, nil
	}
	if entries, err := s.ownEntries(blobsDir, bodyName); err == nil {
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
			s.settleAside(sess)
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

// ownOrMake is the store's folder; errNoJournal when it is not there and
// nothing is to be written.
func (s *Store) ownOrMake(write bool) (string, error) {
	if write {
		return s.ownFolder()
	}
	path, err := s.own(ownDir)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); isAbsent(err) {
		return "", errNoJournal
	}
	return path, nil
}

func (s *Store) lockProject(write bool) (func(), error) {
	if _, err := s.ownOrMake(write); err != nil {
		return nil, err
	}
	if err := s.checkRoot(); err != nil {
		return nil, err
	}
	// With a link in the place of one of them, no part of the journal is used.
	for _, folder := range ownDirs {
		if _, err := s.own(ownDir, folder); errors.Is(err, errLinked) {
			return nil, err
		}
	}
	path, err := s.own(ownFile, ".lock")
	if err != nil {
		return nil, err
	}
	return fsutil.LockFile(path)
}

// Record runs do, which makes the files next names what next says, and writes
// down what they were and what became of them. do runs exactly once and its
// error is returned as it is: a journal that fails does not stop the write, it
// makes the file one that cannot be returned. This process knows which; the
// next one knows that something is missing, if a marker of the gap could be
// written (see mark), and that is the limit: with nothing writable there, a
// change made then is in no list after a restart.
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
// gone writes its own outcome later, and the last one counts. Should it die
// after the write and before its outcome, a change judged as missed here stays
// out of the lists; and if a later turn changes the file again, a rewind past
// both returns it to what the missed write left, not to what was before it.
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
	sess, _ := s.load(session) // what cannot be read cannot be written either: log says so
	if err := s.putBlob(pending, false); err != nil {
		return fmt.Errorf("record the start of a turn: %w", err)
	}
	return s.log(sess, entry{Kind: kindStart, Turn: turn, Body: fsutil.ComputeSHA256(pending)}, false)
}

// NoteVersion tells who made a version of a file, on the disk or not yet. An
// empty hash is the version in which the file is not there. On an error the
// caller may go on: it is remembered here and written with the next line, and
// should the process end before that, the lists say they may be short. The same
// goes for NoteOutside.
func (s *Store) NoteVersion(session, path, hash string, o Origin) error {
	rel, _, err := s.resolve(path)
	if err != nil {
		return nil // not the journal's business
	}
	defer s.enter(true)()
	sess, _ := s.load(session)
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
	sess, _ := s.load(session)
	return s.log(sess, entry{Kind: kindOutside, Turn: turn, What: kind, Text: what}, false)
}

// resolve gives the one name of a file in the project, whichever links it was
// named through, and its path. It refuses what leads outside, and what is not
// the journal's: git's store and Orchestra's own records.
func (s *Store) resolve(p string) (rel, abs string, err error) {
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
