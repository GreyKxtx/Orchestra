package turnstore

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// A file is not overwritten, it is displaced: it goes into the store's own
// folder in the step that puts the other one in its place, and only then is it
// looked at. What a program saved a moment before is there, and goes back.
//
// What stays open:
//   - a program that still has the displaced file open, and writes to it after
//     the look;
//   - a file system that cannot swap, or a folder of the project on another
//     volume than .orchestra: there a file is replaced as
//     fsutil.AtomicWriteFileIf does it, with the moment that leaves;
//   - a stop in the middle leaves the file in the store until the project is
//     opened again.

var (
	errMoved    = errors.New("the folder leads elsewhere")
	errThere    = errors.New("the file is what it should be")
	errChanged  = errors.New("the file changed")
	errKept     = errors.New("the file changed twice, and the text of the first change is kept")
	errReadOnly = errors.New("the file is read-only")
	errLost     = errors.New("the kept bytes are gone or damaged")
)

// Moments of a replacement.
const (
	atChecked   = "checked"   // looked at, and about to be replaced
	atDisplaced = "displaced" // replaced, and what was there not yet looked at
	atGiving    = "giving"    // what was there is about to be put back
)

func (s *Store) moment(name, path string) {
	if s.at != nil {
		s.at(name, path)
	}
}

// Names of the files of one replacement in asideDir. A core that finds one
// knows from it which file of which rewind it belongs to. The random part makes
// them the names of this one replacement: a file that had to stay there is not
// in the way of the next. The two of one replacement share it; names without it
// are of an earlier form.
const (
	partNew = "new" // what is to be put in the project
	partOld = "old" // what was taken from it
)

var asideName = regexp.MustCompile(`^([^~]+)~(rw-[a-z2-7]{26})~([0-9]+)~([ru])(?:~([a-z2-7]{26}))?~(new|old)$`)

// replacing is one file on its way from one version to another.
type replacing struct {
	s        *Store
	sess     *chatLog
	rewind   string // its id
	n        int    // the file's place in rewind.Items
	undo     bool
	token    string // the random part of its names in asideDir
	path     string
	abs      string
	from, to State
	saved    string // where a text that could not go back is kept
}

func (s *Store) replacing(sess *chatLog, rw *rewind, n int, undo bool) *replacing {
	it := rw.Items[n]
	r := &replacing{s: s, sess: sess, rewind: rw.ID, n: n, undo: undo, token: strings.ToLower(rand.Text()), path: it.Path, from: it.Now, to: it.Then}
	if undo {
		r.from, r.to = it.Then, it.Now
	}
	return r
}

func (r *replacing) aside(part string) string {
	way := "r"
	if r.undo {
		way = "u"
	}
	if r.token != "" {
		way += "~" + r.token
	}
	return filepath.Join(r.s.dir, asideDir, fmt.Sprintf("%s~%s~%d~%s~%s", r.sess.name, r.rewind, r.n, way, part))
}

// beside is where the new text is written first: in the file's own folder, so
// that it has the rights a new file gets there.
func (r *replacing) beside() string {
	return filepath.Join(filepath.Dir(r.abs), fmt.Sprintf(".%s-%d.orchestra-tmp", r.rewind, r.n))
}

// replace makes the file what it should be, if it is what is expected at this
// very moment. A file that stays busy is left as it is; one that turns out to
// have changed is put back. The verdict is VerdictRestore when the file holds
// the version that was asked for in the end.
func (s *Store) replace(sess *chatLog, rw *rewind, n int, undo bool) Item {
	r := s.replacing(sess, rw, n, undo)
	it := Item{Path: r.path, Then: r.to}
	check := func() error {
		at, ok := s.sameFile(r.path)
		if !ok || r.abs != "" && at != r.abs {
			return errMoved
		}
		r.abs = at
		var still bool
		it.Now, still = s.readStill(at)
		switch {
		case !still:
			return errChanged
		case same(it.Now, r.to):
			return errThere
		case !same(it.Now, r.from):
			return errChanged
		case isReadOnly(it.Now, r.from, r.to):
			return errReadOnly
		}
		s.moment(atChecked, r.path)
		return nil
	}
	err := check() // before anything is written beside it
	if err == nil {
		if r.to.Absent {
			err = r.takeAway(check)
		} else {
			err = r.put(check, it.Now.Mode)
		}
	}
	it.Verdict, it.Reason, it.Saved = VerdictCannot, reasonWrite, r.saved
	switch {
	case err == nil, errors.Is(err, errThere):
		it.Verdict, it.Reason = VerdictRestore, ""
	case errors.Is(err, errKept):
		it.Verdict, it.Reason = VerdictChanged, reasonKept
	case errors.Is(err, errChanged):
		it.Verdict, it.Reason = VerdictChanged, reasonSince
	case errors.Is(err, errMoved):
		it.Reason = reasonOutside
	case errors.Is(err, errReadOnly):
		it.Reason = reasonReadOnly
	case errors.Is(err, errLost):
		it.Reason = reasonLost
	}
	return s.withSaved(sess, it, rw.ID)
}

// takeAway deletes the file.
func (r *replacing) takeAway(check func() error) error {
	if _, err := r.s.ownFolder(asideDir); err != nil {
		return err
	}
	old := r.aside(partOld)
	err := fsutil.TakeFileIf(r.abs, old, check)
	if errors.Is(err, fsutil.ErrNoSwap) {
		return fsutil.RemoveFileIf(r.abs, check)
	}
	if err != nil {
		return err
	}
	r.s.moment(atDisplaced, r.path)
	return r.look(old)
}

// put writes the file; mode is that of the one there.
func (r *replacing) put(check func() error, mode uint32) error {
	s := r.s
	body, err := s.readBlob(r.to.Hash)
	if err != nil {
		return errLost
	}
	perm := os.FileMode(r.to.Mode).Perm()
	if !r.from.Absent && mode != r.from.Mode {
		perm = os.FileMode(mode).Perm() // somebody's, since the list
	}
	if perm == 0 {
		perm = 0o644
	}
	if _, err := s.ownFolder(asideDir); err != nil {
		return err
	}
	// Windows does not swap with a read-only file.
	readOnlyLater := runtime.GOOS == "windows" && !r.from.Absent && perm&0o200 == 0
	prepare := perm
	if readOnlyLater {
		prepare |= 0o200
	}
	tmp := r.beside()
	_ = os.Remove(tmp) // of this same rewind, cut before
	if err := fsutil.NewFile(tmp, body, prepare); err != nil {
		return err
	}
	if r.from.Absent {
		err := fsutil.MoveFileIf(tmp, r.abs, check)
		if err != nil {
			_ = os.Remove(tmp)
		}
		switch {
		case errors.Is(err, fsutil.ErrNoSwap):
			return fsutil.AtomicWriteFileIf(r.abs, body, perm, check)
		case errors.Is(err, fs.ErrExist):
			return errChanged
		}
		return err
	}
	fresh, old := r.aside(partNew), r.aside(partOld)
	displaced := ""
	if err = fsutil.MoveFileIf(tmp, fresh, always); err != nil {
		_ = os.Remove(tmp)
	} else if displaced, err = s.swap(fresh, r.abs, old, check); displaced == "" || err != nil {
		_ = os.Remove(fresh)
	}
	switch {
	case displaced == "" && errors.Is(err, fsutil.ErrNoSwap):
		return fsutil.AtomicWriteFileIf(r.abs, body, perm, check)
	case displaced == "":
		return err
	case err != nil:
		// Taken away, and nothing put in its place.
		if fsutil.MoveFileIf(displaced, r.abs, always) != nil {
			return r.keepText(displaced)
		}
		return err
	}
	s.moment(atDisplaced, r.path)
	if err := r.look(displaced); err != nil {
		return err
	}
	if readOnlyLater {
		if now, still := s.readStill(r.abs); still && same(now, r.to) {
			_ = os.Chmod(r.abs, perm)
		}
	}
	return nil
}

func always() error { return nil }

// look judges a file that was displaced: a version the store has the bytes of
// is no longer needed, any other is somebody's and goes back.
func (r *replacing) look(displaced string) error {
	now, still := r.s.readStill(displaced)
	if still && r.needless(now) {
		// Not deleted, it is found and judged again at the next opening.
		_ = os.Remove(displaced)
		return nil
	}
	return r.giveBack(displaced)
}

// needless: one of the two versions of this rewind, and its bytes are in the
// store or in the project. A person may have saved the very same: without the
// bytes elsewhere it is not deleted.
func (r *replacing) needless(now State) bool {
	if !same(now, r.from) && !same(now, r.to) {
		return false
	}
	if _, err := r.s.readBlob(now.Hash); err == nil {
		return true
	}
	abs, ok := r.s.sameFile(r.path)
	if !ok {
		return false
	}
	there, still := r.s.readStill(abs)
	return still && !there.Absent && same(there, now)
}

// giveBack puts a displaced file back where it was: errChanged. Should the
// path hold something newer by then, the newer one stays and the text of this
// one is kept: errKept.
func (r *replacing) giveBack(displaced string) error {
	s := r.s
	there, ours := r.to, true // what the path should still hold, and whether that is ours to drop
	for range 5 {
		now, still := s.readStill(r.abs)
		if !still {
			continue
		}
		s.moment(atGiving, r.path)
		if now.Absent && there.Absent {
			err := fsutil.MoveFileIf(displaced, r.abs, always)
			if err == nil {
				return errChanged
			}
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			break
		}
		if !same(now, there) {
			break
		}
		free := r.aside(partNew)
		if free == displaced {
			free = r.aside(partOld)
		}
		mine, _ := s.readState(displaced)
		next, err := s.swap(displaced, r.abs, free, always)
		if next == "" {
			break
		}
		if err != nil {
			_ = fsutil.MoveFileIf(next, r.abs, always)
			break
		}
		got, _ := s.readState(next)
		switch {
		case same(got, there) && ours && r.needless(got):
			_ = os.Remove(next)
			return errChanged
		case same(got, there):
			// An earlier text, or bytes that are nowhere else, and the later
			// one is back.
			return r.keepText(next)
		}
		// Saved between the look and the swap: that one is the latest.
		displaced, there, ours = next, mine, false
	}
	return r.keepOrWait(displaced, there)
}

// keepOrWait is keepText for a file that may still go back. One that cannot be
// moved at all, as when another program holds it, waits in asideDir while the
// path holds the version there: it is judged again at the next settling, and is
// not written down as kept.
func (r *replacing) keepOrWait(file string, there State) error {
	if r.toSaved(file) {
		return r.noteKept()
	}
	if now, still := r.s.readStill(r.abs); still && same(now, there) {
		return errKept
	}
	return r.noteKept()
}

// keepText keeps a file that cannot go back, under its own name in a folder of
// its own. It is somebody's text: the store never deletes it.
func (r *replacing) keepText(file string) error {
	r.toSaved(file)
	return r.noteKept()
}

// toSaved moves a file into savedDir if it can, and sets where it is now.
func (r *replacing) toSaved(file string) (moved bool) {
	s := r.s
	at := file
	folder := strings.ToLower(rand.Text())
	if dir, err := s.ownFolder(savedDir, folder); err == nil {
		if to := filepath.Join(dir, filepath.Base(r.abs)); os.Rename(file, to) == nil {
			at, moved = to, true
		} else {
			_ = os.Remove(dir)
		}
	}
	if rel, err := filepath.Rel(s.real, at); err == nil {
		at = filepath.ToSlash(rel)
	}
	r.saved = at
	return moved
}

// noteKept writes down where the text is.
func (r *replacing) noteKept() error {
	if !r.sess.keptAt(r.saved) {
		_ = r.s.log(r.sess, entry{Kind: kindSaved, RewindID: r.rewind, Path: r.path, Text: r.saved, At: time.Now().UTC()}, true)
	}
	return errKept
}

// SavedText is a text of a file that could not go back to it, because the file
// held a newer one.
type SavedText struct {
	Path string    // of the file
	At   string    // where the text is, from the project's root
	Time time.Time // when it was put there
}

type savedText struct {
	SavedText
	rewind string
}

// SavedTexts are all the texts kept in this chat that are still there, the
// earliest first. Of one file there may be several.
func (s *Store) SavedTexts(session string) ([]SavedText, error) {
	defer s.enter(false)()
	sess, err := s.load(session)
	var out []SavedText
	for _, one := range sess.saved {
		// One that waited in asideDir and got its place in savedDir later was
		// written down twice, and is only at the second.
		if s.isThere(one) {
			out = append(out, one.SavedText)
		}
	}
	return out, err
}

func (s *Store) isThere(one savedText) bool {
	at := filepath.FromSlash(one.At)
	if !filepath.IsLocal(at) {
		return false
	}
	fi, err := os.Lstat(filepath.Join(s.real, at))
	return err == nil && !fi.IsDir()
}

// keptAt: the file at this place is a text that was kept.
func (sess *chatLog) keptAt(at string) bool {
	return slices.ContainsFunc(sess.saved, func(one savedText) bool { return one.At == at })
}

// withSaved adds to a file that was left alone where a text of it is kept, if
// this rewind had to keep one: the last of them that is still there.
func (s *Store) withSaved(sess *chatLog, it Item, rewind string) Item {
	if it.Verdict == VerdictRestore || it.Verdict == VerdictSame {
		return it
	}
	for _, one := range slices.Backward(sess.saved) {
		if one.rewind == rewind && pathKey(one.Path) == pathKey(it.Path) && s.isThere(one) {
			it.Verdict, it.Reason, it.Saved = VerdictChanged, reasonKept, one.At
			break
		}
	}
	return it
}

// settleAside ends the replacements of a chat that a core left in the middle:
// what it had displaced goes back or is dropped, and what it had prepared is
// deleted. What belongs to no known rewind is left where it is. waiting are the
// rewinds a file of which is still in the store afterwards, as when another
// program holds it.
//
// It is called before anything makes the leftovers harder to judge: before an
// undo is closed, and before bodies or a journal are deleted.
func (s *Store) settleAside(sess *chatLog) (waiting map[string]bool) {
	if s.locked != nil {
		return nil
	}
	for _, rw := range sess.rewinds {
		if rw.closed || rw.undone || rw.done && !rw.undoing {
			continue // nothing was cut in it
		}
		for n := range rw.Items {
			r := s.replacing(sess, rw, n, false)
			if at, ok := s.sameFile(r.path); ok && !rw.Items[n].Same {
				r.abs = at
				_ = os.Remove(r.beside())
			}
		}
	}
	dir, err := s.own(ownDir, asideDir)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir) // a link too: it was in the place of a file
	if err != nil {
		return nil
	}
	waiting = map[string]bool{}
	done := map[string]bool{}
	for _, e := range entries {
		m := asideName.FindStringSubmatch(e.Name())
		if m == nil || m[1] != sess.name {
			continue
		}
		one := strings.Join(m[2:6], "~")
		if done[one] {
			continue
		}
		done[one] = true
		i := sess.rewindAt(m[2])
		n, err := strconv.Atoi(m[3])
		if i < 0 || err != nil || n >= len(sess.rewinds[i].Items) {
			continue
		}
		rw := sess.rewinds[i]
		r := s.replacing(sess, rw, n, m[4] == "u")
		r.token = m[5]
		if r.settle(rw.closed || rw.undone || rw.done && !r.undo) {
			waiting[rw.ID] = true
		}
	}
	return waiting
}

// settle judges what is left of one replacement. over: the rewind, or its undo,
// was finished after it. Then the project has gone on, and nothing is put into
// it, but for a file that a swap cut in half took away. waits: a file is still
// there, a text that is kept there included: only the log names it.
func (r *replacing) settle(over bool) (waits bool) {
	fresh, old := r.aside(partNew), r.aside(partOld)
	there := func(file string) bool {
		_, err := os.Lstat(file)
		return err == nil
	}
	kept := func(file string) bool {
		rel, err := filepath.Rel(r.s.real, file)
		return err == nil && r.sess.keptAt(filepath.ToSlash(rel))
	}
	abs, ok := r.s.sameFile(r.path)
	r.abs = abs
	if !ok {
		// Its folder leads elsewhere now, and nothing can go back.
		r.abs = filepath.Join(r.s.real, filepath.FromSlash(r.path))
	}
	for _, file := range []string{old, fresh} {
		if !there(file) {
			continue
		}
		if kept(file) {
			_ = r.keepText(file) // there may be room for it in savedDir now
			continue
		}
		if ok && file == old && !r.to.Absent && there(fresh) && !there(r.abs) &&
			fsutil.MoveFileIf(old, r.abs, always) == nil {
			continue // the system had stopped between the two halves of a swap
		}
		now, still := r.s.readStill(file)
		switch {
		case !still || now.Why == whyUnreadable:
			// Somebody holds it: whose it is shows the next time.
		case ok && !over:
			_ = r.look(file)
		case r.needless(now):
			_ = os.Remove(file)
		case over:
			_ = r.keepText(file) // it cannot go back any more
		default:
			_ = r.keepOrWait(file, r.to)
		}
	}
	for _, file := range []string{old, fresh} {
		waits = waits || there(file)
	}
	return waits
}
