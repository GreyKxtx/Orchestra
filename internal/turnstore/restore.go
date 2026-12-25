package turnstore

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

var (
	// ErrPlanMoved: the list that was shown is not true any more.
	ErrPlanMoved = errors.New("the files changed since the list was shown")
	// ErrNoUndo: the rewind is not the last one, or its undo is over.
	ErrNoUndo = errors.New("this rewind can no longer be undone")
)

// Result is what a rewind or its undo did. Skipped are the files it left
// alone, with the reason.
type Result struct {
	ID       string
	Restored []string
	Skipped  []Item
}

const (
	kindRewind  = "rewind"  // about to begin, with all it takes to finish or undo
	kindRewound = "rewound" // finished; Paths are where the files are what they were
	kindUndone  = "undone"  // Result is what the undo did
	kindClosed  = "closed"  // the undo is over; Paths as in kindRewound
)

// rewind is one return of a chat. Until it is done its files may be half
// returned, and the disk tells which are.
type rewind struct {
	ID           string       `json:"id"`
	Turns        []string     `json:"turns,omitempty"`
	Digest       string       `json:"digest"` // of the list it was begun with
	Items        []rewindItem `json:"items,omitempty"`
	Conversation string       `json:"conversation"`

	done, undone, closed bool
	paths                map[string]bool // by pathKey
	result               Result          // of the undo
}

type rewindItem struct {
	Path string  `json:"path"`
	Now  State   `json:"now"` // before the rewind, its bytes kept
	Then State   `json:"then"`
	Same bool    `json:"same,omitempty"` // nothing to write
	Seqs []int64 `json:"seqs,omitempty"` // the records it undoes
}

func (rw *rewind) live() bool { return !rw.undone && !rw.closed }

// applyRewind is chatLog.apply for the lines of this file.
func (sess *chatLog) applyRewind(e entry) {
	if e.Kind == kindRewind {
		if e.Rewind == nil {
			return
		}
		// The conversation goes another way: the last undo is not asked again.
		sess.closeUndone()
		rw := *e.Rewind
		if i := sess.rewindAt(rw.ID); i >= 0 {
			sess.rewinds[i] = &rw // continued
		} else {
			sess.rewinds = append(sess.rewinds, &rw)
		}
		return
	}
	i := sess.rewindAt(e.RewindID)
	if i < 0 {
		return
	}
	rw := sess.rewinds[i]
	switch e.Kind {
	case kindRewound, kindClosed:
		rw.done = true
		rw.closed = rw.closed || e.Kind == kindClosed
		rw.paths = map[string]bool{}
		for _, p := range e.Paths {
			rw.paths[pathKey(p)] = true
		}
	case kindUndone:
		sess.closeUndone()
		rw.undone = true
		if e.Result != nil {
			rw.result = *e.Result
		}
	}
}

func (sess *chatLog) closeUndone() {
	for _, rw := range sess.rewinds {
		rw.closed = rw.closed || rw.undone
	}
}

// lastUndone is the rewind whose undo may be asked for again, if any.
func (sess *chatLog) lastUndone() *rewind {
	for _, rw := range sess.rewinds {
		if rw.undone && !rw.closed {
			return rw
		}
	}
	return nil
}

func (sess *chatLog) rewindAt(id string) int {
	return slices.IndexFunc(sess.rewinds, func(rw *rewind) bool { return rw.ID == id })
}

// top is the rewind that can be undone: the last that was not.
func (sess *chatLog) top() *rewind {
	for _, rw := range slices.Backward(sess.rewinds) {
		if rw.live() {
			return rw
		}
	}
	return nil
}

// current is the rewind a cut of these turns continues: the core stopped in
// the middle of it, or before the conversation was cut too.
func (sess *chatLog) current(cut []string) *rewind {
	if rw := sess.top(); rw != nil && len(cut) > 0 && slices.Equal(rw.Turns, cut) {
		return rw
	}
	return nil
}

// undone are the records, by Seq, that rewinds took back. Those of the rewind
// this cut continues still count: its list is to say what it said.
func (s *Store) undone(sess *chatLog, cut []string) map[int64]bool {
	out := map[int64]bool{}
	current := sess.current(cut)
	for _, rw := range sess.rewinds {
		if rw.undone || rw == current {
			continue
		}
		in := rw.paths
		if !rw.done {
			in = map[string]bool{}
			for _, p := range s.inPlace(rw) {
				in[pathKey(p)] = true
			}
		}
		for _, it := range rw.Items {
			if in[pathKey(it.Path)] {
				for _, seq := range it.Seqs {
					out[seq] = true
				}
			}
		}
	}
	return out
}

// inPlace are the files a rewind has returned. One that was not finished is
// judged by the disk; of a finished one, a file that is back at what it was
// before is one an undo that was cut has already taken.
func (s *Store) inPlace(rw *rewind) []string {
	var out []string
	for _, it := range rw.Items {
		var now State
		if abs, ok := s.sameFile(it.Path); ok {
			now, _ = s.readState(abs)
		}
		if rw.done && rw.paths[pathKey(it.Path)] && (it.Same || !same(now, it.Now)) || !rw.done && same(now, it.Then) {
			out = append(out, it.Path)
		}
	}
	return out
}

// enterAlone takes the store for a rewind: no Record of this process is
// between its reading of a file and its writing of it. Another core's may be;
// each file is checked again before it is written.
func (s *Store) enterAlone(ctx context.Context) (leave func(), err error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		leave := s.enter(true)
		if s.locked != nil {
			err := s.locked
			leave()
			return nil, fmt.Errorf("return the files: %w", err)
		}
		if s.running == 0 {
			return leave, nil
		}
		leave()
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// Restore returns the files of a plan to what they were, if the list is still
// the one digest names, and keeps conversation for Undo. The caller cuts the
// conversation itself, after this. A plan without items keeps the conversation
// only.
//
// A Restore that was stopped is continued by another with the same turns: with
// the digest it had, or with that of a new list.
func (s *Store) Restore(ctx context.Context, p Plan, digest string, conversation []byte) (Result, error) {
	leave, err := s.enterAlone(ctx)
	if err != nil {
		return Result{}, err
	}
	defer leave()
	sess, err := s.load(p.Session)
	if err != nil {
		return Result{}, err
	}
	fresh, seqs, err := s.plan(ctx, sess, p.Session, p.Turns)
	if err != nil {
		return Result{}, err
	}
	rw := &rewind{ID: "rw-" + strings.ToLower(rand.Text()), Turns: fresh.Turns, Digest: digest}
	before := sess.current(p.Turns)
	if before != nil {
		rw.ID, rw.Items = before.ID, slices.Clone(before.Items)
	}
	var skipped []Item
	switch {
	case fresh.Digest == digest:
		skipped = s.take(rw, fresh.Items, seqs)
	case before != nil && before.Digest == digest:
		// The list that was agreed to: nothing is added to it.
		for _, it := range fresh.Items {
			begun := slices.ContainsFunc(rw.Items, func(old rewindItem) bool { return pathKey(old.Path) == pathKey(it.Path) })
			if !begun && it.Verdict != VerdictSame {
				skipped = append(skipped, it)
			}
		}
	default:
		return Result{}, ErrPlanMoved
	}
	if err := s.putBlob(conversation, false); err != nil {
		return Result{}, fmt.Errorf("keep the conversation for the undo: %w", err)
	}
	rw.Conversation = fsutil.ComputeSHA256(conversation)
	if top := sess.top(); top != nil && before == nil && !top.done {
		// Another cut after one that was stopped: that one ends as it is.
		if err := s.writeAndApply(sess, entry{Kind: kindRewound, RewindID: top.ID, Paths: s.inPlace(top)}); err != nil {
			return Result{}, err
		}
	}
	e := entry{Kind: kindRewind, Rewind: rw}
	if err := s.writeAndApply(sess, e); err != nil {
		return Result{}, err // nothing was touched
	}

	res := Result{ID: rw.ID, Skipped: skipped}
	var paths []string
	for _, it := range rw.Items {
		if it.Same {
			paths = append(paths, it.Path)
			continue
		}
		if err := s.pause(ctx, it.Path); err != nil {
			return res, err
		}
		if out := s.replace(it.Path, it.Now, it.Then); out.Verdict == VerdictRestore {
			res.Restored = append(res.Restored, it.Path)
			paths = append(paths, it.Path)
		} else {
			res.Skipped = append(res.Skipped, out)
		}
	}
	res.sort()
	// Not written, it is an unfinished rewind whose files all are in place.
	_ = s.writeAndApply(sess, entry{Kind: kindRewound, RewindID: rw.ID, Paths: paths})
	return res, nil
}

// writeAndApply is log for a line that must not be believed before it is on
// the disk: failed, it is as if it had not been tried.
func (s *Store) writeAndApply(sess *chatLog, e entry) error {
	if err := s.write(sess, e, true); err != nil {
		return err
	}
	sess.apply(e)
	return nil
}

// take adds to rw what the list returns, with the present bytes kept for the
// undo and the old ones checked. It gives the files that stay as they are.
func (s *Store) take(rw *rewind, items []Item, seqs map[string][]int64) (skipped []Item) {
	for _, it := range items {
		key := pathKey(it.Path)
		at := slices.IndexFunc(rw.Items, func(old rewindItem) bool { return pathKey(old.Path) == key })
		if at >= 0 && !rw.Items[at].Same {
			continue // begun already, and replace judges it anew
		}
		next := rewindItem{Path: it.Path, Now: it.Now, Then: it.Then, Seqs: seqs[key]}
		switch it.Verdict {
		case VerdictSame:
			next.Same = true
		case VerdictRestore:
			var ok bool
			if next.Now, ok = s.keepForUndo(&it); !ok {
				skipped = append(skipped, it)
				continue
			}
		default:
			skipped = append(skipped, it)
			continue
		}
		if at >= 0 {
			rw.Items[at] = next
		} else {
			rw.Items = append(rw.Items, next)
		}
	}
	return skipped
}

func (s *Store) keepForUndo(it *Item) (State, bool) {
	if !it.Then.Absent {
		if _, err := s.readBlob(it.Then.Hash); err != nil {
			it.Verdict, it.Reason = VerdictCannot, reasonLost
			return State{}, false
		}
	}
	abs, ok := s.sameFile(it.Path)
	if !ok {
		it.Verdict, it.Reason = VerdictCannot, reasonOutside
		return State{}, false
	}
	now, data := s.readState(abs)
	if !same(now, it.Now) {
		it.Now, it.Verdict, it.Reason = now, VerdictChanged, reasonSince
		return State{}, false
	}
	if now = s.keep(now, data); !now.Absent && !now.Kept {
		it.Verdict, it.Reason = VerdictCannot, now.Why
		return State{}, false
	}
	return now, true
}

// pause is the place between two files where a rewind may stop.
func (s *Store) pause(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.beforeReplace != nil {
		return s.beforeReplace(path)
	}
	return nil
}

var (
	errMoved    = errors.New("the folder leads elsewhere")
	errThere    = errors.New("the file is what it should be")
	errChanged  = errors.New("the file changed")
	errReadOnly = errors.New("the file is read-only")
)

// readStill is readState with one more look after the reading: what was written
// while a large file was read and hashed is noticed too. false: the file is
// being written right now.
func (s *Store) readStill(abs string) (State, bool) {
	for range 3 {
		before, errBefore := os.Lstat(abs)
		st, _ := s.readState(abs)
		if s.afterRead != nil {
			s.afterRead()
		}
		after, errAfter := os.Lstat(abs)
		if errBefore != nil && errAfter != nil ||
			errBefore == nil && errAfter == nil && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) {
			return st, true
		}
	}
	st, _ := s.readState(abs)
	return st, false
}

// replace makes the file to, if it is from at this very moment: that is looked
// at again before every attempt, and a file that stays busy is left as it is.
// The verdict is VerdictRestore when the file holds to in the end.
func (s *Store) replace(path string, from, to State) Item {
	it := Item{Path: path, Then: to}
	var abs string
	check := func() error {
		at, ok := s.sameFile(path)
		if !ok || abs != "" && at != abs {
			return errMoved
		}
		abs = at
		var still bool
		it.Now, still = s.readStill(abs)
		switch {
		case !still:
			return errChanged
		case same(it.Now, to):
			return errThere
		case !same(it.Now, from):
			return errChanged
		case isReadOnly(it.Now, from, to):
			return errReadOnly
		}
		return nil
	}
	err := check() // before anything is written beside it
	if err == nil && to.Absent {
		err = fsutil.RemoveFileIf(abs, check)
	} else if err == nil {
		body, lost := s.readBlob(to.Hash)
		if lost != nil {
			it.Verdict, it.Reason = VerdictCannot, reasonLost
			return it
		}
		mode := os.FileMode(to.Mode).Perm()
		if !from.Absent && it.Now.Mode != from.Mode {
			mode = os.FileMode(it.Now.Mode).Perm() // somebody's, since the list
		}
		if mode == 0 {
			mode = 0o644
		}
		err = fsutil.AtomicWriteFileIf(abs, body, mode, check)
	}
	switch {
	case err == nil, errors.Is(err, errThere):
		it.Verdict = VerdictRestore
	case errors.Is(err, errChanged):
		it.Verdict, it.Reason = VerdictChanged, reasonSince
	case errors.Is(err, errMoved):
		it.Verdict, it.Reason = VerdictCannot, reasonOutside
	case errors.Is(err, errReadOnly):
		it.Verdict, it.Reason = VerdictCannot, reasonReadOnly
	default:
		it.Verdict, it.Reason = VerdictCannot, reasonWrite
	}
	return it
}

// Undo takes the chat's last rewind back, finished or not, and gives the
// conversation it kept. A file changed since the rewind is left alone.
//
// It can be called again: stopped in the middle or failed, it goes on, and
// nothing of the chat is to be changed on an error. Finished, it gives the same
// result and the conversation once more and touches no file, until CloseUndo or
// the next Restore, over a restart too: the caller saves the conversation only
// after this returns. LastUndone tells that such an undo is there.
func (s *Store) Undo(ctx context.Context, session, id string) (Result, []byte, error) {
	leave, err := s.enterAlone(ctx)
	if err != nil {
		return Result{}, nil, err
	}
	defer leave()
	sess, err := s.load(session)
	if err != nil {
		return Result{}, nil, err
	}
	if last := sess.lastUndone(); last != nil && last.ID == id {
		conversation, err := s.readBlob(last.Conversation)
		if err != nil {
			return Result{}, nil, err
		}
		return last.result, conversation, nil
	}
	rw := sess.top()
	if rw == nil || rw.ID != id {
		return Result{}, nil, ErrNoUndo
	}
	conversation, err := s.readBlob(rw.Conversation)
	if err != nil {
		return Result{}, nil, err
	}
	res := Result{ID: id}
	for _, it := range rw.Items {
		if it.Same || rw.done && !rw.paths[pathKey(it.Path)] {
			continue // the rewind did not write it
		}
		if err := s.pause(ctx, it.Path); err != nil {
			return res, nil, err
		}
		out := s.replace(it.Path, it.Then, it.Now)
		switch {
		case out.Verdict != VerdictRestore:
			res.Skipped = append(res.Skipped, out)
		case rw.done || !same(out.Now, it.Now):
			res.Restored = append(res.Restored, it.Path)
		}
	}
	res.sort()
	if err := s.writeAndApply(sess, entry{Kind: kindUndone, RewindID: id, Result: &res}); err != nil {
		return res, nil, err
	}
	return res, conversation, nil
}

func (r *Result) sort() {
	slices.Sort(r.Restored)
	slices.SortFunc(r.Skipped, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
}

// LastUndone is the rewind whose undo finished and can still be asked for
// again. A caller that finds one after a restart may not have saved the
// conversation: it calls Undo with this id and saves it.
func (s *Store) LastUndone(session string) (id string, ok bool) {
	defer s.enter(false)()
	sess, _ := s.load(session)
	if rw := sess.lastUndone(); rw != nil {
		return rw.ID, true
	}
	return "", false
}

// Undoable is the rewind Undo would take back: one that is not undone yet.
func (s *Store) Undoable(session string) (id string, ok bool) {
	defer s.enter(false)()
	sess, _ := s.load(session)
	if rw := sess.top(); rw != nil {
		return rw.ID, true
	}
	return "", false
}

// CloseUndo ends every undo of the chat: the next turn goes on from here. A
// rewind that was stopped stays as far as it came.
func (s *Store) CloseUndo(session string) error {
	defer s.enter(false)()
	sess, err := s.load(session)
	if err != nil {
		return err
	}
	for _, rw := range sess.rewinds {
		if !rw.closed {
			err = errors.Join(err, s.log(sess, entry{Kind: kindClosed, RewindID: rw.ID, Paths: s.inPlace(rw)}, false))
		}
	}
	return err
}
