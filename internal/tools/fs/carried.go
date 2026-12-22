package fs

import (
	"sort"
	"strings"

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
		sf.carried = true
	}
}

// OwnStaged makes the named files the current turn's own again: a resumed
// turn goes on with what it had already changed.
func (o *Overlay) OwnStaged(paths []string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, p := range paths {
		if sf, ok := o.staged[p]; ok {
			sf.carried = false
		}
	}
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
	paths := make([]string, 0, len(o.staged))
	for p, sf := range o.staged {
		if diskHash(o.root, p) != sf.hash {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	out := make([]ops.AnyOp, 0, len(paths))
	for _, p := range paths {
		out = append(out, o.staged[p].op(p))
	}
	return out
}

func (sf *stagedFile) op(relSlash string) ops.AnyOp {
	wa := ops.WriteAtomicOp{
		Op:      ops.OpFileWriteAtomic,
		Path:    relSlash,
		Content: sf.content,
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
	for p, sf := range o.staged {
		if diskHash(o.root, p) == sf.hash {
			delete(o.staged, p)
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
	sf, ok := o.staged[relSlash]
	if !ok {
		return
	}
	if sf.hash == writtenHash {
		delete(o.staged, relSlash)
		return
	}
	sf.diskHash = writtenHash
	sf.isNew = false
}

// dropDeleted unstages relSlash and everything under it, in this overlay and
// its owners', after a delete reached the disk: a waiting edit left behind
// would bring the file back when it is accepted.
func (o *Overlay) dropDeleted(relSlash string) {
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		for p := range o.staged {
			if underPath(p, relSlash) {
				delete(o.staged, p)
			}
		}
		o.mu.Unlock()
	}
}

// dropStagedOnly unstages a file the disk does not have, wherever
// between this overlay and the turn's it is staged, and reports whether there
// was one: deleting it has nothing to do on disk.
func (o *Overlay) dropStagedOnly(relSlash string) bool {
	dropped := false
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		if _, ok := o.staged[relSlash]; ok {
			delete(o.staged, relSlash)
			dropped = true
		}
		o.mu.Unlock()
	}
	return dropped
}

// moveRenamed takes the staged edits of relSrc, or of the files under it,
// along with a rename that reached the disk.
func (o *Overlay) moveRenamed(relSrc, relDst string) {
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		moved := make(map[string]*stagedFile)
		for p, sf := range o.staged {
			if underPath(p, relSrc) {
				to := relDst + strings.TrimPrefix(p, relSrc)
				delete(o.staged, p)
				moved[to] = sf
				// A layer's change is still a change to the version it was
				// first made against, under the new name.
				if base, ok := o.base[p]; ok {
					delete(o.base, p)
					o.base[to] = base
				}
			}
		}
		for p, sf := range moved {
			o.staged[p] = sf
		}
		o.mu.Unlock()
	}
}

func underPath(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}
