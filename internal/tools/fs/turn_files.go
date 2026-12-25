package fs

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
)

// What a turn changed.
//
// Neither the overlay nor the disk can tell it when the turn is over: an edit
// that was committed has left the overlay, and the disk holds the turn's text
// where the former one was, beside what the person and other turns wrote
// meanwhile. So the turn's overlay notes each file as it changes: what it held
// when the turn first touched it — a waiting edit's text, or the disk's — and
// what the turn left there since.
//
// It only looks. A tool does the same with it and without it, and nothing here
// is written to disk. A task's layer notes nothing: its edits are the turn's
// once they are merged (Overlay.Commit). What a task deletes or renames on the
// disk at once is the turn's at once.
//
// turnFiles.mu is taken last, under an overlay's lock or under none, and
// nothing else is locked while it is held.

// TurnFile is a file a turn changed.
type TurnFile struct {
	Path string
	// Before is the text when the turn first touched the file, After the one it
	// left it with. Both are empty when Known is false.
	Before, After string
	Existed       bool // before the turn
	Exists        bool // after it
	// Known: both texts are here. They are not for a file that is large or
	// binary, that lies in an excluded folder or is a link, and for one whose
	// former text is gone: nobody can be blamed for what is in it.
	Known bool
}

// Limits on what a turn remembers, both texts of a file counted. Variables so a
// test can lower them.
var (
	turnFileMaxBytes  int64 = 1 << 20
	turnFilesMaxBytes int64 = 32 << 20
)

type turnFiles struct {
	mu       sync.Mutex
	kept     bool // this overlay is a turn's, and notes while one runs
	on       bool
	excluded map[string]bool
	byKey    map[string]*turnFile
	bytes    int64
}

type turnFile struct {
	path          string
	before, after fileState
	// landed: a text of the turn's reached the disk. Discarding the edit that
	// is staged on top does not undo that.
	landed bool
}

// fileState is what a path holds. The zero value is a file nothing is known of
// but that it is not there.
type fileState struct {
	exists bool
	held   bool // text is the whole of it
	text   string
	hash   string // "" when it was not read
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

// diskState reads what abs holds. A link is not followed: the file it leads to
// has a name of its own.
func diskState(abs string, room int64) fileState {
	info, err := os.Lstat(abs)
	switch {
	case errors.Is(err, iofs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && info.IsDir():
		return noFile
	case err != nil || !info.Mode().IsRegular() || info.Size() > min(turnFileMaxBytes, room):
		return fileState{exists: true}
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return fileState{exists: true}
	}
	return textState(string(b), fsutil.ComputeSHA256(b))
}

func (f *turnFile) same() bool {
	return f.before.exists == f.after.exists && f.before.hash == f.after.hash && (!f.before.exists || f.before.hash != "")
}

// cost is the bytes f holds; a file that is back as it was holds one text.
func (f *turnFile) cost() int64 {
	if f.same() {
		return int64(len(f.before.text))
	}
	return int64(len(f.before.text) + len(f.after.text))
}

// RecordFiles makes o a turn's overlay that notes what the turn changes, from
// now on. excludeDirs are the folders that are no part of the project's text.
func (o *Overlay) RecordFiles(excludeDirs []string) {
	if o == nil {
		return
	}
	excluded := make(map[string]bool, len(excludeDirs))
	for _, d := range excludeDirs {
		if d = strings.Trim(filepath.ToSlash(strings.TrimSpace(d)), "/"); d != "" {
			excluded[o.key(d)] = true
		}
	}
	t := &o.files
	t.mu.Lock()
	t.kept, t.excluded = true, excluded
	t.mu.Unlock()
	t.restart()
}

func (t *turnFiles) restart() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.on, t.byKey, t.bytes = t.kept, nil, 0
}

// StopFiles forgets what was noted, and notes nothing until the next turn
// begins (CarryStaged).
func (o *Overlay) StopFiles() {
	if o == nil {
		return
	}
	t := &o.files
	t.mu.Lock()
	defer t.mu.Unlock()
	t.on, t.byKey, t.bytes = false, nil, 0
}

// TurnFiles are the files the turn changed, by path. One it left as it had
// found it is not among them.
func (o *Overlay) TurnFiles() []TurnFile {
	if o == nil {
		return nil
	}
	t := &o.files
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []TurnFile
	for _, f := range t.byKey {
		if f.same() {
			continue
		}
		file := TurnFile{Path: f.path, Existed: f.before.exists, Exists: f.after.exists, Known: f.before.held && f.after.held}
		if file.Known {
			file.Before, file.After = f.before.text, f.after.text
		}
		out = append(out, file)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// wants reports whether a change of the file is noted, and whether what it was
// before still has to be told.
func (t *turnFiles) wants(key string) (wanted, first bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.on || strings.HasPrefix(key, ".orchestra/") {
		return false, false
	}
	_, known := t.byKey[key]
	return true, !known
}

// isExcluded reports a path that is or lies in an excluded folder, named or by
// its path. excluded does not change once the overlay is in use.
func (t *turnFiles) isExcluded(key string) bool {
	for p := key; p != ""; p = parentKey(p) {
		if t.excluded[p] || t.excluded[p[strings.LastIndexByte(p, '/')+1:]] {
			return true
		}
	}
	return false
}

func parentKey(key string) string { return key[:max(strings.LastIndexByte(key, '/'), 0)] }

func (t *turnFiles) room() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return turnFilesMaxBytes - t.bytes
}

// begin notes what the file held before the turn, the first time it is asked.
func (t *turnFiles) begin(key, path string, before fileState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.on || t.byKey[key] != nil {
		return
	}
	if t.isExcluded(parentKey(key)) || t.bytes+int64(len(before.text)) > turnFilesMaxBytes {
		if before.exists {
			before.drop()
		}
	}
	if t.byKey == nil {
		t.byKey = map[string]*turnFile{}
	}
	f := &turnFile{path: path, before: before, after: before}
	t.byKey[key] = f
	t.bytes += f.cost()
}

// leave notes what the turn left in a file that begin was told of.
func (t *turnFiles) leave(key string, after fileState, landed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.byKey[key]
	if f == nil {
		return
	}
	t.bytes -= f.cost()
	f.after = after
	if after.exists && (t.isExcluded(parentKey(key)) || t.bytes+f.cost() > turnFilesMaxBytes) {
		f.after.drop()
	}
	f.landed = f.landed || landed
	t.bytes += f.cost()
}

// turnOverlay is the overlay of the turn o belongs to.
func (o *Overlay) turnOverlay() *Overlay {
	for o != nil && o.parent != nil {
		o = o.parent
	}
	return o
}

// noteLocked notes that the file now holds after. The caller holds o.mu and has
// not changed o yet. from is the hash of the version the change was made to when
// that may not be the one of this moment (stageChange).
func (o *Overlay) noteLocked(key, path string, after fileState, from *string) {
	wanted, first := o.files.wants(key)
	if !wanted {
		return
	}
	if first {
		before := o.stateLocked(key, path)
		if from != nil && *from != before.hash {
			before = fileState{exists: *from != ""}
		}
		o.files.begin(key, path, before)
	}
	o.files.leave(key, after, false)
}

func (o *Overlay) noteStagedLocked(key, path, content, hash string, from *string) {
	o.noteLocked(key, path, textState(content, hash), from)
}

// stateLocked is what the turn sees at path: staged, or on disk. The caller
// holds o.mu, for reading at least.
func (o *Overlay) stateLocked(key, path string) fileState {
	if sf, ok := o.staged[key]; ok {
		return textState(sf.content, sf.hash)
	}
	if _, gone := o.removed[key]; gone {
		return noFile
	}
	room := o.files.room()
	if o.files.isExcluded(parentKey(key)) {
		room = -1 // that it is there is all that is asked
	}
	return diskState(filepath.Join(o.root, filepath.FromSlash(path)), room)
}

// changingDisk is called before relSrc is deleted from the disk, or renamed to
// relDst there, by the turn's agent or a task's, whose layer has no say in it;
// the returned function once it was tried. The files are looked at again then: a
// folder can go in part.
func (o *Overlay) changingDisk(relSrc, relDst string) (tried func()) {
	turn := o.turnOverlay()
	if turn == nil || !turn.files.running() {
		return func() {}
	}
	type noted struct{ key, path string }
	var files []noted
	look := func(path string) {
		key := turn.key(path)
		wanted, first := turn.files.wants(key)
		if !wanted {
			return
		}
		files = append(files, noted{key, path})
		if first {
			turn.mu.RLock()
			before := turn.stateLocked(key, path)
			turn.mu.RUnlock()
			turn.files.begin(key, path, before)
		}
	}
	relSrc = turn.Spelling(relSrc)
	if relDst != "" {
		relDst = turn.Spelling(relDst)
	}
	for _, path := range turn.filesUnder(relSrc, relDst) {
		look(path)
		if relDst != "" {
			look(movedPath(path, relSrc, relDst))
		}
	}
	return func() {
		for _, f := range files {
			turn.mu.RLock()
			turn.files.leave(f.key, turn.stateLocked(f.key, f.path), true)
			turn.mu.RUnlock()
		}
	}
}

func (t *turnFiles) running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.on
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
		path := w.turn.Spelling(f.path)
		key := w.turn.key(path)
		if wanted, first := w.turn.files.wants(key); !wanted {
			continue
		} else if first {
			before := noFile
			if f.existed {
				before = textState(f.before, fsutil.ComputeSHA256([]byte(f.before)))
			}
			w.turn.files.begin(key, path, before)
		}
		w.turn.files.leave(key, after, true)
	}
}

// landed notes that staged edits were written to the disk. They were noted when
// they were staged; an edit that waited, and that the person accepted, is still
// not the turn's.
func (c *Client) landed(ctx context.Context, written []ops.AnyOp) {
	turn := c.at(ctx).Overlay.turnOverlay()
	if turn == nil {
		return
	}
	t := &turn.files
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, op := range written {
		if f := t.byKey[turn.key(opPath(op))]; f != nil {
			f.landed = true
		}
	}
}

// DropStaged unstages a file whose edit the person threw away. It is nowhere
// now, so it is nothing the turn changed; what the turn had written to the disk
// before it still is.
func (o *Overlay) DropStaged(relSlash string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	key := o.key(relSlash)
	delete(o.staged, key)
	o.droppedLocked(key)
}

// droppedLocked notes that what was staged at key is not any more. The caller
// holds o.mu.
func (o *Overlay) droppedLocked(key string) {
	t := &o.files
	t.mu.Lock()
	f := t.byKey[key]
	if f != nil && !f.landed {
		t.bytes -= f.cost()
		delete(t.byKey, key)
		f = nil
	}
	t.mu.Unlock()
	if f != nil {
		t.leave(key, o.stateLocked(key, f.path), true)
	}
}

// allDroppedLocked is droppedLocked for every file.
func (o *Overlay) allDroppedLocked() {
	t := &o.files
	t.mu.Lock()
	keys := make([]string, 0, len(t.byKey))
	for key := range t.byKey {
		keys = append(keys, key)
	}
	t.mu.Unlock()
	for _, key := range keys {
		o.droppedLocked(key)
	}
}

// noteResumedLocked notes a file the turn had changed before its core died, as
// the checkpoint has it; after is what it holds now. The former text is the
// disk's, if the disk has the version the edit was made to. A waiting edit's is
// in no checkpoint once the turn went on with it.
func (o *Overlay) noteResumedLocked(f StagedSnapshot, after fileState, landed bool) {
	key := o.key(f.Path)
	wanted, first := o.files.wants(key)
	if !wanted {
		return
	}
	if first {
		before := diskState(filepath.Join(o.root, filepath.FromSlash(f.Path)), o.files.room())
		if f.Waited || before.exists == f.IsNew || before.hash != f.DiskHash {
			before = fileState{exists: f.Waited || !f.IsNew}
		}
		o.files.begin(key, f.Path, before)
	}
	o.files.leave(key, after, landed)
}
