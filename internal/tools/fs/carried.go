package fs

import (
	"path"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
)

// Edits that wait for the user.
//
// A preview turn leaves its edits staged until the user accepts or discards
// them, and the next message used to drop whatever was still staged. The
// overlay now carries those files into the next turn: the model reads and
// edits on top of them, but they are the user's to settle, not the turn's.
// A carried file is one the current turn has not changed. It is left out of
// StagedOps — what the turn's final apply writes, what its final is judged
// by — and kept in PendingOps, what the user is asked about. Changing the
// file makes it the turn's own, the waiting edit included: the change was
// made to that version.

// CarryStaged begins a new turn over what the last one left: what the disk
// already has is dropped, everything else becomes carried.
func (o *Overlay) CarryStaged() {
	if o == nil {
		return
	}
	o.DropSettled()
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, sf := range o.staged {
		sf.carried, sf.waited, sf.owes = true, true, ""
	}
	o.files.restart()
}

// OwnStaged makes files the current turn's own again, as far as they were: a
// resumed turn goes on with what it had already changed. Only whose they are is
// taken from files, not what is in them.
func (o *Overlay) OwnStaged(files []StagedSnapshot) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, f := range files {
		if f.Carried {
			continue
		}
		if sf, ok := o.staged[o.key(f.Path)]; ok {
			sf.carried, sf.waited, sf.owes = false, f.Waited, f.Owes
			o.noteResumedLocked(f, textState(sf.content, sf.hash), false)
			continue
		}
		if _, _, err := resolveWorkspacePath(o.root, f.Path); err != nil {
			continue // out of the project: a checkpoint is a file like any other
		}
		// Accepted between the crash and the resume, it is on the disk.
		if hash := fsutil.ComputeSHA256([]byte(f.Content)); diskHash(o.root, f.Path) == hash {
			o.noteResumedLocked(f, textState(f.Content, hash), true)
		}
	}
}

// TurnPaths names the pending files in which nothing but the current turn's
// work waits. A client that accepts edits by itself accepts these: an edit the
// user had left waiting is still theirs to decide, in a file the turn went on
// with too — accepting that writes both.
func (o *Overlay) TurnPaths() []string {
	out := []string{}
	if o == nil {
		return out
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	for _, sf := range o.staged {
		if !sf.waited && diskHash(o.root, sf.path) != sf.hash {
			out = append(out, sf.path)
		}
	}
	sort.Strings(out)
	return out
}

// PendingOps is every staged file, carried or not, that the disk does not
// hold as staged — what waits for the user — sorted by path. Each op checks
// the version its first edit was made against.
func (o *Overlay) PendingOps() []ops.AnyOp {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	out := make([]ops.AnyOp, 0, len(o.staged))
	for _, sf := range o.staged {
		if diskHash(o.root, sf.path) != sf.hash {
			out = append(out, sf.op())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (sf *stagedFile) op() ops.AnyOp {
	wa := ops.WriteAtomicOp{
		Op:      ops.OpFileWriteAtomic,
		Path:    sf.path,
		Content: sf.content,
		Mode:    sf.mode,
		Conditions: ops.WriteAtomicConditions{
			MustNotExist: sf.isNew,
			FileHash:     sf.diskHash,
		},
	}
	return ops.AnyOp{Op: wa.Op, Path: wa.Path, WriteAtomic: &wa}
}

// DropSettled unstages the files the disk holds as staged: a turn that
// applied wrote them, or the user made the same change. Left staged, such a
// file would come back as pending the moment somebody edits it.
func (o *Overlay) DropSettled() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for key, sf := range o.staged {
		if diskHash(o.root, sf.path) == sf.hash {
			delete(o.staged, key)
		}
	}
}

// SettleWritten records that writtenHash is what relSlash now holds on disk.
// The file leaves the overlay — unless a running turn staged another version
// meanwhile, which then waits as a change to the version just written.
func (o *Overlay) SettleWritten(relSlash, writtenHash string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	key := o.key(relSlash)
	sf, ok := o.staged[key]
	if !ok {
		return
	}
	if sf.hash == writtenHash {
		delete(o.staged, key)
		return
	}
	sf.diskHash = writtenHash
	sf.isNew = false
	sf.waited = false
}

// dropDeleted unstages relSlash and everything under it, in this overlay and
// its owners', after a delete reached the disk: a waiting edit left behind
// would bring the file back when it is accepted.
func (o *Overlay) dropDeleted(relSlash string) {
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		for key := range o.staged {
			if underPath(key, o.key(relSlash)) {
				delete(o.staged, key)
			}
		}
		// A file of the name written after this is a new change.
		for key := range o.base {
			if underPath(key, o.key(relSlash)) {
				delete(o.base, key)
			}
		}
		o.mu.Unlock()
	}
}

// moveRenamed takes the staged edits of relSrc, or of the files under it,
// along with a rename that reached the disk.
func (o *Overlay) moveRenamed(relSrc, relDst string) {
	depth := strings.Count(relSrc, "/") + 1
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		moved := make(map[string]*stagedFile)
		movedBase := make(map[string]string)
		for key, sf := range o.staged {
			if !underPath(key, o.key(relSrc)) {
				continue
			}
			// By parts, not by length: relSrc may spell the directory another
			// way than the file under it does.
			below := strings.Split(sf.path, "/")[depth:]
			sf.path = path.Join(append([]string{relDst}, below...)...)
			to := o.key(sf.path)
			delete(o.staged, key)
			moved[to] = sf
			// A layer's change is still a change to the version it was
			// first made against, under the new name.
			if base, ok := o.base[key]; ok {
				delete(o.base, key)
				movedBase[to] = base
			}
		}
		for key, sf := range moved {
			o.staged[key] = sf
		}
		for key, base := range movedBase {
			o.base[key] = base
		}
		o.mu.Unlock()
	}
}

func underPath(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}
