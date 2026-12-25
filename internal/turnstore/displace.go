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
// knows from it which file of which rewind it belongs to.
const (
	partNew = "new" // what is to be put in the project
	partOld = "old" // what was taken from it
)

var asideName = regexp.MustCompile(`^([^~]+)~(rw-[a-z2-7]{26})~([0-9]+)~([ru])~(new|old)$`)

// replacing is one file on its way from one version to another.
type replacing struct {
	s        *Store
	sess     *chatLog
	rewind   string // its id
	n        int    // the file's place in rewind.Items
	undo     bool
	path     string
	abs      string
	from, to State
	saved    string // where a text that could not go back is kept
}

func (s *Store) replacing(sess *chatLog, rw *rewind, n int, undo bool) *replacing {
	it := rw.Items[n]
	r := &replacing{s: s, sess: sess, rewind: rw.ID, n: n, undo: undo, path: it.Path, from: it.Now, to: it.Then}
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
	return sess.withSaved(it, rw.ID)
}

// takeAway deletes the file.
func (r *replacing) takeAway(check func() error) error {
	if _, err := r.s.ownFolder(asideDir); err != nil {
		return err
	}
	old := r.aside(partOld)
	err := fsutil.MoveFileIf(r.abs, old, check)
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
	if readOnlyLater {
		_ = os.Chmod(r.abs, perm)
	}
	return r.look(displaced)
}

func always() error { return nil }

// look judges a file that was displaced: a version the store has the bytes of
// is no longer needed, any other is somebody's and goes back.
func (r *replacing) look(displaced string) error {
	now, still := r.s.readStill(displaced)
	if still && (same(now, r.from) || same(now, r.to)) && r.s.hasBlob(now) {
		// Not deleted, it is found and judged again at the next opening.
		_ = os.Remove(displaced)
		return nil
	}
	return r.giveBack(displaced)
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
		case same(got, there) && ours:
			_ = os.Remove(next)
			return errChanged
		case same(got, there):
			return r.keepText(next) // an earlier text, and the later one is back
		}
		// Saved between the look and the swap: that one is the latest.
		displaced, there, ours = next, mine, false
	}
	return r.keepText(displaced)
}

// keepText keeps a file that cannot go back, under its own name in a folder of
// its own. It is somebody's text: the store never deletes it.
func (r *replacing) keepText(file string) error {
	s := r.s
	at := file
	folder := strings.ToLower(rand.Text())
	if dir, err := s.ownFolder(savedDir, folder); err == nil {
		if to := filepath.Join(dir, filepath.Base(r.abs)); os.Rename(file, to) == nil {
			at = to
		}
	}
	if rel, err := filepath.Rel(s.real, at); err == nil {
		at = filepath.ToSlash(rel)
	}
	r.saved = at
	_ = s.log(r.sess, entry{Kind: kindSaved, RewindID: r.rewind, Path: r.path, Text: at}, true)
	return errKept
}

func savedKey(rewind, path string) string { return rewind + "\x00" + pathKey(path) }

// withSaved adds to a file that was left alone where a text of it is kept, if
// this rewind had to keep one.
func (sess *chatLog) withSaved(it Item, rewind string) Item {
	if at := sess.saved[savedKey(rewind, it.Path)]; at != "" && it.Verdict != VerdictRestore && it.Verdict != VerdictSame {
		it.Verdict, it.Reason, it.Saved = VerdictChanged, reasonKept, at
	}
	return it
}

// settleAside ends the replacements of a chat that a core left in the middle:
// what it had displaced goes back or is dropped, and what it had prepared is
// deleted. What belongs to no known rewind is left where it is.
func (s *Store) settleAside(sess *chatLog) {
	for _, rw := range sess.rewinds {
		if rw.closed || rw.undone {
			continue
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
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	done := map[string]bool{}
	for _, e := range entries {
		m := asideName.FindStringSubmatch(e.Name())
		if m == nil || m[1] != sess.name || done[strings.Join(m[2:5], "~")] {
			continue
		}
		done[strings.Join(m[2:5], "~")] = true
		i := slices.IndexFunc(sess.rewinds, func(rw *rewind) bool { return rw.ID == m[2] })
		n, err := strconv.Atoi(m[3])
		if i < 0 || err != nil || n >= len(sess.rewinds[i].Items) {
			continue
		}
		s.replacing(sess, sess.rewinds[i], n, m[4] == "u").settle()
	}
}

func (r *replacing) settle() {
	fresh, old := r.aside(partNew), r.aside(partOld)
	there := func(file string) bool {
		_, err := os.Lstat(file)
		return err == nil
	}
	abs, ok := r.s.sameFile(r.path)
	r.abs = abs
	if !ok {
		// Its folder leads elsewhere now. What is the store's own goes, the
		// rest cannot go back.
		r.abs = filepath.Join(r.s.real, filepath.FromSlash(r.path))
	}
	for _, file := range []string{old, fresh} {
		if !there(file) {
			continue
		}
		now, _ := r.s.readState(file)
		known := same(now, r.from) || same(now, r.to)
		switch {
		case !ok && !known:
			_ = r.keepText(file)
		case !ok:
			_ = os.Remove(file)
		case file == old && !r.to.Absent && there(fresh) && !there(r.abs):
			// The system stopped between the two halves of a swap.
			if fsutil.MoveFileIf(old, r.abs, always) != nil {
				_ = r.look(old)
			}
		default:
			_ = r.look(file)
		}
	}
}
