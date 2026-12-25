package fs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// turnHashMaxBytes is how much of the files that are too large to hold one
// delete or rename of a folder reads to tell them apart.
const turnHashMaxBytes int64 = 256 << 20

// fileState is what a path holds. The zero value is a file nothing is known of
// but that it is not there.
type fileState struct {
	exists bool
	held   bool // text is the whole of it
	text   string
	hash   string // "" when it was not read
	// file is the very file on the disk, where a delete or a rename looked: it
	// tells one that was left alone, or only moved, without reading it.
	file   iofs.FileInfo
	onDisk bool // it was the disk that said this
}

var noFile = fileState{held: true}

func textState(text, hash string) fileState {
	s := fileState{exists: true, held: true, text: text, hash: hash}
	if int64(len(text)) > turnFileMaxBytes || strings.IndexByte(text[:min(len(text), 8192)], 0) >= 0 {
		s.drop()
	}
	return s
}

func (s *fileState) drop() { s.held, s.text = false, "" }

// sameState reports that a and b are known to be the same.
func sameState(a, b fileState) bool {
	switch {
	case !a.exists || !b.exists:
		return a.exists == b.exists
	case a.hash != "" && b.hash != "":
		return a.hash == b.hash
	}
	return sameFile(a.file, b.file)
}

func sameFile(a, b iofs.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// diskState reads what abs holds. A link is not followed: the file it leads to
// has a name of its own. A text that is larger than room is hashed and not held;
// hashRoom, when it is not nil, is how much may still be read for that.
func diskState(abs string, room int64, hashRoom *int64) fileState {
	info, err := os.Lstat(abs)
	if errors.Is(err, iofs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && info.IsDir() {
		return fileState{held: true, onDisk: true}
	}
	s := fileState{exists: true, onDisk: true}
	if err != nil || !info.Mode().IsRegular() {
		return s
	}
	if info.Size() <= min(turnFileMaxBytes, room) {
		if b, err := os.ReadFile(abs); err == nil {
			s = textState(string(b), fsutil.ComputeSHA256(b))
			s.onDisk = true
		}
		return s
	}
	if hashRoom != nil {
		if info.Size() > *hashRoom {
			return s
		}
		*hashRoom -= info.Size()
	}
	s.hash = hashOf(abs)
	return s
}

// hashOf is fsutil.ComputeSHA256 of a file that need not fit in memory, "" when
// it cannot be read.
func hashOf(abs string) string {
	f, err := os.Open(abs)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// fileAt is the file at abs, or nil.
func fileAt(abs string) iofs.FileInfo {
	info, err := os.Lstat(abs)
	if err != nil || info.IsDir() {
		return nil
	}
	os.SameFile(info, info) // Windows looks up which file it is when first asked
	return info
}

// touched is one path a delete or a rename may change.
type touched struct {
	key, path  string // as the overlay has it
	noted, own string // as the turn's files have it
	now        fileState
	from       int // for the new place of a renamed file, its old one; else -1
}

// changingDisk is called before relSrc is deleted from the disk, or renamed to
// relDst there, by the turn's agent or a task's, whose layer has no say in it;
// the returned function once it was tried. The files are looked at again then: a
// folder can go in part, and a try that failed may have changed nothing.
func (o *Overlay) changingDisk(relSrc, relDst string) (tried func()) {
	turn := o.turnOverlay()
	if turn == nil || !turn.files.running() {
		return func() {}
	}
	relSrc = turn.Spelling(relSrc)
	_, ownSrc := turn.ownPath(relSrc)
	ownDst := ""
	if relDst != "" {
		relDst = turn.Spelling(relDst)
		_, ownDst = turn.ownPath(relDst)
	}
	room, hashRoom := turn.files.room(), turnHashMaxBytes
	var files []touched
	look := func(path, own string, from int) {
		f := touched{key: turn.key(path), path: path, noted: turn.key(own), own: own, from: from}
		f.now = turn.look(f, room, &hashRoom)
		room -= int64(len(f.now.text))
		files = append(files, f)
	}
	for _, path := range turn.filesUnder(relSrc, relDst) {
		look(path, movedPath(path, relSrc, ownSrc), -1)
		if relDst != "" {
			to := movedPath(path, relSrc, relDst)
			look(to, movedPath(to, relDst, ownDst), len(files)-1)
		}
	}
	return func() {
		for _, f := range files {
			var moved *fileState
			if f.from >= 0 {
				moved = &files[f.from].now
			}
			if after := turn.lookAgain(f, moved, &hashRoom); !sameState(f.now, after) {
				turn.files.change(f.noted, f.own, f.now, after, true)
			}
		}
	}
}

// look is what the turn sees at f before a delete or a rename.
func (o *Overlay) look(f touched, room int64, hashRoom *int64) fileState {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if s, ok := o.stagedStateLocked(f.key); ok {
		return s
	}
	if o.files.knows(f.noted) {
		hashRoom = nil // it is compared with what the turn left there
	}
	abs := filepath.Join(o.root, filepath.FromSlash(f.path))
	file := fileAt(abs)
	s := diskState(abs, room, hashRoom)
	s.file = file
	return s
}

// lookAgain is look once it was tried. A file that is the one that was there, or
// at the place it came from (moved), is not read again.
func (o *Overlay) lookAgain(f touched, moved *fileState, hashRoom *int64) fileState {
	o.mu.RLock()
	_, staged := o.stagedStateLocked(f.key)
	o.mu.RUnlock()
	if !staged {
		file := fileAt(filepath.Join(o.root, filepath.FromSlash(f.path)))
		switch {
		case sameFile(f.now.file, file):
			return f.now
		case moved != nil && sameFile(moved.file, file):
			return *moved
		}
	}
	return o.look(f, o.files.room(), hashRoom)
}

// filesUnder are the files at relSrc or below it, on disk and staged. Excluded
// folders are left out, unless relDst takes them out of the excluded ones.
func (o *Overlay) filesUnder(relSrc, relDst string) []string {
	var out []string
	seen := map[string]bool{}
	_ = filepath.WalkDir(filepath.Join(o.root, filepath.FromSlash(relSrc)), func(p string, d iofs.DirEntry, err error) error {
		if err != nil {
			return nil // the tool will say what it cannot do
		}
		rel, err := filepath.Rel(o.root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !d.IsDir() {
			seen[o.key(rel)] = true
			out = append(out, rel)
			return nil
		}
		if o.files.isExcluded(o.key(rel)) && (relDst == "" || o.files.isExcluded(o.key(movedPath(rel, relSrc, relDst)))) {
			return filepath.SkipDir
		}
		return nil
	})
	for _, rel := range o.stagedUnder(relSrc) {
		if !seen[o.key(rel)] {
			out = append(out, rel)
		}
	}
	return out
}

// movedPath is where path, which is relSrc or lies below it, goes when relSrc
// becomes relDst. By parts, not by length: the two may be spelled differently.
func movedPath(path, relSrc, relDst string) string {
	below := strings.Split(path, "/")[strings.Count(relSrc, "/")+1:]
	return strings.Join(append([]string{relDst}, below...), "/")
}

// diskWrites notes files written straight to the disk. The applier shows their
// whole texts to its check, right before it writes them.
type diskWrites struct {
	turn  *Overlay
	files []diskWrite
}

type diskWrite struct {
	path          string
	before, after string
	existed       bool
}

// writingDisk notes what the agent behind ctx writes to the disk without
// staging it: check goes through it, and wrote is called when it was tried.
func (c *Client) writingDisk(ctx context.Context) *diskWrites {
	w := &diskWrites{}
	if turn := c.at(ctx).Overlay.turnOverlay(); turn != nil && turn.files.running() {
		w.turn = turn
	}
	return w
}

func (w *diskWrites) check(ask func(path, before, after string) error) func(path, before, after string) error {
	return func(path, before, after string) error {
		if err := ask(path, before, after); err != nil || w.turn == nil {
			return err
		}
		existed := before != ""
		if !existed {
			_, err := os.Lstat(filepath.Join(w.turn.root, filepath.FromSlash(path)))
			existed = err == nil
		}
		w.files = append(w.files, diskWrite{path, before, after, existed})
		return nil
	}
}

func (w *diskWrites) wrote(err error) {
	for _, f := range w.files {
		after := textState(f.after, fsutil.ComputeSHA256([]byte(f.after)))
		if err != nil && diskHash(w.turn.root, f.path) != after.hash {
			continue // the batch failed before it came to this one
		}
		now := noFile
		if f.existed {
			now = textState(f.before, fsutil.ComputeSHA256([]byte(f.before)))
		}
		now.onDisk = true
		key, own := w.turn.ownPath(w.turn.Spelling(f.path))
		w.turn.files.change(key, own, now, after, true)
	}
}
