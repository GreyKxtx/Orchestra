package fs

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
)

// What a turn changed.
//
// Neither the overlay nor the disk can tell it when the turn is over: an edit
// that was committed has left the overlay, and the disk holds the turn's text
// where the former one was, beside what the person and other turns wrote
// meanwhile. So the turn's overlay notes each file as it changes: what it held
// when the turn first changed it — a waiting edit's text, or the disk's — and
// what the turn left there since. A tool that failed changed nothing, and
// nothing is noted.
//
// When the turn comes to a file again and it is not as the turn had left it,
// somebody else wrote there in between. Whose lines are whose cannot be told
// from then on, and the file says so (Known). What is written after the turn's
// last change is not looked for.
//
// It only looks. A tool does the same with it and without it, and nothing here
// is written to disk. A task's layer notes nothing: its edits are the turn's
// once they are merged (Overlay.Commit). What a task deletes or renames on the
// disk at once is the turn's at once. How the disk is looked at is in
// turn_files_disk.go.
//
// turnFiles.mu is taken last, under an overlay's lock or under none, and
// nothing else is locked while it is held.

// TurnFile is a file a turn changed.
type TurnFile struct {
	// Path is the file's own, also when it was reached through a folder's link.
	Path string
	// Before is the text when the turn first changed the file, After the one it
	// left it with. Both are empty when Known is false.
	Before, After string
	Existed       bool // before the turn
	Exists        bool // after it
	// Known: both texts are here, and what lies between them is the turn's. It is
	// not so for a file that is large or binary or is a link, for one whose
	// former text is gone, and for one somebody else wrote to between two changes
	// of the turn: nobody can be blamed for what is in it.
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
	resumed  bool // the turn goes on from one that wrote nobody knows what
	excluded map[string]bool
	byKey    map[string]*turnFile
	bytes    int64
}

type turnFile struct {
	path          string
	before, after fileState
	// written is what the turn last wrote to the disk, nil when nothing of it got
	// there. Discarding the edit that is staged on top leaves this.
	written *fileState
	// shared: somebody else wrote to the file between two changes of the turn.
	// Two tasks of the turn that delete or rename in one folder at the same time
	// count as somebody else to each other: each looks at the files before and
	// after its own work, and the other's falls in between.
	shared bool
}

// same reports a file the turn left as it had found it.
func (f *turnFile) same() bool { return !f.shared && sameState(f.before, f.after) }

// cost is the bytes f holds.
func (f *turnFile) cost() int64 {
	n := len(f.before.text) + len(f.after.text)
	if f.written != nil && !sameState(*f.written, f.after) {
		n += len(f.written.text)
	}
	return int64(n)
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
	t.on, t.resumed, t.byKey, t.bytes = t.kept, false, nil, 0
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
	t.on, t.resumed, t.byKey, t.bytes = false, false, nil, 0
}

// ResumeFiles says that the turn goes on from an interrupted one. What the disk
// holds may be that one's work, so the disk no longer tells what a file held
// before the turn.
func (o *Overlay) ResumeFiles() {
	if o == nil {
		return
	}
	t := &o.files
	t.mu.Lock()
	defer t.mu.Unlock()
	t.resumed = t.on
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
		file := TurnFile{Path: f.path, Existed: f.before.exists, Exists: f.after.exists, Known: !f.shared && f.before.held && f.after.held}
		if file.Known {
			file.Before, file.After = f.before.text, f.after.text
		}
		out = append(out, file)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (t *turnFiles) running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.on
}

func (t *turnFiles) room() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return turnFilesMaxBytes - t.bytes
}

// knows reports a file that was noted.
func (t *turnFiles) knows(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.byKey[key] != nil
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

// change notes that the turn made after of now, which is what the file held a
// moment ago. written is what the disk holds of the turn's now, nil when it
// did not write there.
func (t *turnFiles) change(key, path string, now, after fileState, written *fileState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.on || strings.HasPrefix(key, ".orchestra/") {
		return
	}
	f := t.byKey[key]
	switch {
	case f == nil && sameState(now, after):
		return
	case f == nil:
		if t.resumed && now.onDisk {
			now.drop()
		}
		f = t.addLocked(key, path, now)
	case !sameState(f.after, now):
		f.shared = true
	}
	t.setLocked(f, after, written)
}

func (t *turnFiles) addLocked(key, path string, before fileState) *turnFile {
	if t.bytes+int64(len(before.text)) > turnFilesMaxBytes {
		before.drop()
	}
	if t.byKey == nil {
		t.byKey = map[string]*turnFile{}
	}
	f := &turnFile{path: path, before: before, after: before}
	f.after.drop()
	t.byKey[key] = f
	t.bytes += f.cost()
	return f
}

// setLocked notes what the turn left in f, and on the disk when written is not
// nil. A text that is not told of is not kept: of a file that is back as it was,
// or whose former text is not known.
func (t *turnFiles) setLocked(f *turnFile, after fileState, written *fileState) {
	t.bytes -= f.cost()
	f.after = after
	if written != nil {
		f.written = written
	}
	if f.shared {
		f.before.drop()
	}
	if f.written != nil && f.written.exists &&
		(!f.before.held || sameState(*f.written, f.before) || t.bytes+f.cost() > turnFilesMaxBytes) {
		w := *f.written
		w.drop()
		f.written = &w
	}
	if f.after.exists && (f.same() || !f.before.held || t.bytes+f.cost() > turnFilesMaxBytes) {
		f.after.drop()
	}
	t.bytes += f.cost()
}

// turnOverlay is the overlay of the turn o belongs to.
func (o *Overlay) turnOverlay() *Overlay {
	for o != nil && o.parent != nil {
		o = o.parent
	}
	return o
}

// ownPath is where the file at path lies, with the links of its folders
// resolved, and the key it is noted by. A link that is the file itself is not
// followed: it can be deleted and moved, and what it leads to stays.
func (o *Overlay) ownPath(path string) (key, own string) {
	own = path
	if dir := parentKey(path); dir != "" {
		if real, err := toolpath.RealRel(o.root, dir); err == nil {
			own = strings.TrimPrefix(real+path[len(dir):], "/")
		}
	}
	return o.key(own), own
}

// noteLocked notes that the file now holds after. The caller holds o.mu and has
// not changed o yet. from is the hash of the version the change was made to when
// that may not be the one of this moment (stageChange). hashRoom is as in
// lookRoom.
func (o *Overlay) noteLocked(key, path string, after fileState, from *string, hashRoom *int64) {
	if !o.files.running() {
		return
	}
	noted, own := o.ownPath(path)
	now := o.stateLocked(key, path, o.files.room(), o.files.lookRoom(noted, hashRoom))
	if from != nil && *from != now.hash {
		now = fileState{exists: *from != ""}
	}
	o.files.change(noted, own, now, after, nil)
}

func (o *Overlay) noteStagedLocked(key, path, content, hash string, from *string) {
	o.noteLocked(key, path, textState(content, hash), from, nil)
}

// stateLocked is what the turn sees at path: staged, or on disk. The caller
// holds o.mu, for reading at least.
func (o *Overlay) stateLocked(key, path string, room int64, hashRoom *int64) fileState {
	if s, ok := o.stagedStateLocked(key); ok {
		return s
	}
	abs := filepath.Join(o.root, filepath.FromSlash(path))
	file := fileAt(abs)
	s := diskState(abs, room, hashRoom)
	s.file = file
	return s
}

// stagedStateLocked is what the overlay itself says of the file.
func (o *Overlay) stagedStateLocked(key string) (fileState, bool) {
	if sf, ok := o.staged[key]; ok {
		return textState(sf.content, sf.hash), true
	}
	_, gone := o.removed[key]
	return noFile, gone
}

// landed notes that staged edits were written to the disk. They were noted when
// they were staged; an edit that waited, and that the person accepted, is still
// not the turn's.
func (c *Client) landed(ctx context.Context, written []ops.AnyOp) {
	turn := c.at(ctx).Overlay.turnOverlay()
	if turn == nil || !turn.files.running() {
		return
	}
	for _, op := range written {
		if op.WriteAtomic == nil {
			continue
		}
		key, _ := turn.ownPath(op.WriteAtomic.Path)
		content := op.WriteAtomic.Content
		turn.files.landed(key, textState(content, fsutil.ComputeSHA256([]byte(content))))
	}
}

func (t *turnFiles) landed(key string, written fileState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.byKey[key]
	if f == nil {
		return
	}
	t.setLocked(f, f.after, &written)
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
	delete(o.staged, o.key(relSlash))
	noted, _ := o.ownPath(relSlash)
	o.files.dropped(noted)
}

// dropped notes that what was staged for the file is not any more.
func (t *turnFiles) dropped(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if f := t.byKey[key]; f != nil {
		t.droppedLocked(key, f)
	}
}

func (t *turnFiles) droppedLocked(key string, f *turnFile) {
	if f.written != nil {
		t.setLocked(f, *f.written, nil)
		return
	}
	t.bytes -= f.cost()
	delete(t.byKey, key)
}

func (t *turnFiles) allDropped() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, f := range t.byKey {
		t.droppedLocked(key, f)
	}
}

// noteResumedLocked notes a file the turn had changed before its core died, as
// the checkpoint has it; after is what it holds now. The former text is the
// disk's, if the disk has the version the edit was made to and that was the one
// before the turn. A waiting edit's is in no checkpoint once the turn went on
// with it. The path is only as good as the checkpoint: one that leads out of the
// project is not looked at.
func (o *Overlay) noteResumedLocked(f StagedSnapshot, after fileState, disk bool) {
	abs, _, err := resolveWorkspacePath(o.root, f.Path)
	if err != nil || !o.files.running() {
		return
	}
	key, own := o.ownPath(f.Path)
	before := diskState(abs, o.files.room(), o.files.lookRoom(key, nil))
	if f.Waited || f.Rewritten || before.exists == f.IsNew || before.hash != f.DiskHash {
		before = fileState{exists: f.Waited || !f.IsNew}
	}
	if strings.HasPrefix(key, ".orchestra/") {
		return
	}
	t := &o.files
	t.mu.Lock()
	defer t.mu.Unlock()
	noted := t.byKey[key]
	if noted == nil {
		noted = t.addLocked(key, own, before)
	}
	var written *fileState
	if disk {
		written = &after
	}
	t.setLocked(noted, after, written)
}

// rewrittenLocked reports a staged file of the turn whose former text its
// checkpoint cannot vouch for (StagedSnapshot.Rewritten).
func (o *Overlay) rewrittenLocked(sf *stagedFile) bool {
	key, _ := o.ownPath(sf.path)
	t := &o.files
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.byKey[key]
	return f != nil && (f.shared || !f.before.held || f.before.hash != sf.diskHash)
}
