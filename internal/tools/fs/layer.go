package fs

import (
	"context"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/internal/wsview"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// Task layers.
//
// Every agent of a turn used to stage into the one overlay: a worker that
// failed, was cancelled or timed out left its edits staged, and the turn's
// final apply wrote them (ORC-1). A worker's checks built everything staged,
// so it failed on a sibling's half-done file or passed because a sibling
// fixed it (ORC-12).
//
// A layer is a task's own overlay over its owner's. Reads fall through it to
// the owner's view and then the disk, live; writes stay in the layer. Commit
// merges the layer into the owner when the task succeeded, and Discard drops
// it when it did not. Commit refuses a file the owner's view changed since
// the layer first wrote it — another task committed there in between — so two
// workers on one file are a conflict, not a silent overwrite.

type layerState int

const (
	layerOpen layerState = iota
	layerMerged
	layerDiscarded
)

// ErrLayerDiscarded is Commit on a layer whose owner was discarded: the task
// that would have received the change failed, so the change goes with it.
var ErrLayerDiscarded = errors.New("the owning task's changes were discarded")

// MergeConflict is Commit refusing files the owner changed since the layer
// first wrote them.
type MergeConflict struct {
	Paths []string
}

func (e *MergeConflict) Error() string {
	return fmt.Sprintf("merge conflict: %s changed since this task wrote it (another task committed a change there first)",
		strings.Join(e.Paths, ", "))
}

// Fork returns a layer over o. A layer that has been merged has nothing of its
// own left, so a fork of it is a fork of the overlay it merged into. Nil when
// o is nil or not staging: outside a dry run writes go to disk and there is
// nothing to layer.
func (o *Overlay) Fork() *Overlay {
	for o != nil && o.stateOf() == layerMerged {
		o = o.parent
	}
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	if !o.DryRun {
		return nil
	}
	return &Overlay{
		root:          o.root,
		DryRun:        o.DryRun,
		ASTGate:       o.ASTGate,
		commitsToDisk: o.commitsToDisk,
		appliesAtEnd:  o.appliesAtEnd,
		staged:        make(map[string]*stagedFile),
		parent:        o,
		base:          make(map[string]string),
	}
}

// Owner is the overlay o's changes go to when it commits: its parent, or the
// first one up that has not itself merged. Nil for a turn's overlay.
func (o *Overlay) Owner() *Overlay {
	if o == nil {
		return nil
	}
	p := o.parent
	for p != nil && p.stateOf() == layerMerged {
		p = p.parent
	}
	return p
}

// IsLayer reports whether o is a task layer rather than a turn's overlay.
func (o *Overlay) IsLayer() bool { return o != nil && o.parent != nil }

func (o *Overlay) stateOf() layerState {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.state
}

// Commit merges the layer into its owner and returns the paths it merged.
// Nothing is merged on a conflict: the layer is discarded and the error names
// the files.
func (o *Overlay) Commit() ([]string, error) {
	if o == nil || o.parent == nil {
		return nil, nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	switch o.state {
	case layerMerged:
		return nil, nil
	case layerDiscarded:
		return nil, ErrLayerDiscarded
	}
	parent := o.parent
	for parent != nil && parent.stateOf() == layerMerged {
		parent = parent.parent
	}
	if parent == nil || parent.stateOf() == layerDiscarded {
		o.discardLocked()
		return nil, ErrLayerDiscarded
	}
	parent.mu.Lock()
	defer parent.mu.Unlock()

	var conflicts []string
	for key, sf := range o.staged {
		current := parent.currentHashLocked(sf.path)
		if current != o.base[key] && current != sf.hash {
			conflicts = append(conflicts, sf.path)
		}
	}
	for key, r := range o.removed {
		if current := parent.currentHashLocked(r.path); current != "" && current != o.base[key] {
			conflicts = append(conflicts, r.path)
		}
	}
	if len(conflicts) > 0 {
		sort.Strings(conflicts)
		o.discardLocked()
		return nil, &MergeConflict{Paths: conflicts}
	}
	paths := make([]string, 0, len(o.staged))
	for key, sf := range o.staged {
		parent.mergeLocked(key, sf, o.base[key])
		paths = append(paths, sf.path)
	}
	hashRoom := turnHashMaxBytes
	for key, r := range o.removed {
		if _, ok := parent.base[key]; !ok && parent.parent != nil {
			parent.base[key] = o.base[key]
		}
		parent.removeLocked(key, r, &hashRoom)
		paths = append(paths, r.path)
	}
	parent.removedDirs = append(parent.removedDirs, o.removedDirs...)
	for key, from := range o.origins {
		if parent.origins == nil {
			parent.origins = map[string]origin{}
		}
		parent.origins[key] = from
	}
	sort.Strings(paths)
	o.clearLocked()
	o.state = layerMerged
	return paths, nil
}

// OwnPaths are the files staged or deleted in this overlay itself, sorted,
// without what it sees of its owners.
func (o *Overlay) OwnPaths() []string {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.ownPathsLocked()
}

func (o *Overlay) ownPathsLocked() []string {
	paths := make([]string, 0, len(o.staged)+len(o.removed))
	for _, sf := range o.staged {
		paths = append(paths, sf.path)
	}
	for _, r := range o.removed {
		paths = append(paths, r.path)
	}
	sort.Strings(paths)
	return paths
}

// Discard drops the layer's changes and returns the paths it dropped. A
// no-op on a layer already merged.
func (o *Overlay) Discard() []string {
	if o == nil || o.parent == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.state != layerOpen {
		return nil
	}
	paths := o.ownPathsLocked()
	o.discardLocked()
	return paths
}

// CurrentContent is what relSlash holds as o sees it: staged in o or an owner,
// else on disk. ok is false when the file exists in neither.
func (o *Overlay) CurrentContent(relSlash string) (string, bool) {
	return o.currentContent(nil, relSlash)
}

// ReadFile is relSlash as o sees it, for the runtime's checks (wsview.View):
// staged in o or an owner, else on disk, where a file that resolves outside
// the project is fsutil.ErrOutsideWorkspace.
func (o *Overlay) ReadFile(relSlash string) ([]byte, error) {
	rel := wsview.Clean(relSlash)
	if c, _, ok := o.stagedContent(rel); ok {
		return []byte(c), nil
	}
	if o.gone(rel) {
		return nil, fmt.Errorf("%s: %w", relSlash, iofs.ErrNotExist)
	}
	return wsview.Disk(o.root).ReadFile(rel)
}

func (o *Overlay) discardLocked() {
	o.clearLocked()
	o.state = layerDiscarded
}

// currentHashLocked is currentHash for a caller holding o.mu: o's own staged
// version, else its owner's view, else the disk.
func (o *Overlay) currentHashLocked(relSlash string) string {
	if sf, ok := o.staged[o.key(relSlash)]; ok {
		return sf.hash
	}
	if _, ok := o.removed[o.key(relSlash)]; ok {
		return ""
	}
	if o.parent != nil {
		return o.parent.currentHash(relSlash)
	}
	return diskHash(o.root, relSlash)
}

// mergeLocked takes a committed child's version of a file. The child's base is
// what the change was made against, and becomes this layer's base when it had
// not written the file itself — so its own commit is checked against the same
// version further up. The owner's agent has not seen that version: it is
// foreign to it.
func (o *Overlay) mergeLocked(key string, child *stagedFile, childBase string) {
	o.noteStagedLocked(key, child.path, child.content, child.hash, nil)
	if sf, ok := o.staged[key]; ok {
		sf.content = child.content
		sf.hash = child.hash
		if child.owes != "" {
			sf.owes = child.owes
		}
		sf.foreign = true
		sf.carried = false
		return
	}
	merged := *child
	merged.foreign, merged.carried, merged.waited = true, false, false
	if o.parent == nil {
		// The version on disk now is the one the change was made to, or
		// Commit would have refused it. The one the child noted can be older:
		// the user may have accepted the turn's edit under it since.
		_, removed := o.removed[key]
		merged.diskHash = o.currentHashLocked(child.path)
		if removed {
			merged.diskHash = diskHash(o.root, child.path)
		}
		merged.isNew = merged.diskHash == ""
	}
	delete(o.removed, key)
	o.staged[key] = &merged
	if o.parent != nil {
		if _, ok := o.base[key]; !ok {
			o.base[key] = childBase
		}
	}
}

// effectiveStaged is every staged file this overlay can see, by PathKey: its
// owners' first, its own on top. Copies: another tool call may stage the next
// version while the caller reads this one.
func (o *Overlay) effectiveStaged() map[string]stagedFile {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	parent := o.parent
	own := make(map[string]stagedFile, len(o.staged))
	for key, sf := range o.staged {
		own[key] = *sf
	}
	removed := make([]string, 0, len(o.removed))
	for key := range o.removed {
		removed = append(removed, key)
	}
	o.mu.RUnlock()
	if parent == nil {
		return own
	}
	out := parent.effectiveStaged()
	if out == nil {
		out = make(map[string]stagedFile, len(own))
	}
	for _, key := range removed {
		delete(out, key)
	}
	for key, sf := range own {
		out[key] = sf
	}
	return out
}

func diskHash(root, relSlash string) string {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relSlash)))
	if err != nil {
		return ""
	}
	return fsutil.ComputeSHA256(b)
}

type overlayKey struct{}

// WithOverlay attributes ctx to a task's layer: the filesystem tools called
// with it read and write there.
func WithOverlay(ctx context.Context, o *Overlay) context.Context {
	if o == nil {
		return ctx
	}
	return context.WithValue(ctx, overlayKey{}, o)
}

// OverlayFrom returns the layer ctx was attributed to, or nil.
func OverlayFrom(ctx context.Context) *Overlay {
	if ctx == nil {
		return nil
	}
	o, _ := ctx.Value(overlayKey{}).(*Overlay)
	return o
}

// At is the client for one call of a tool: it sees the workspace as the task
// behind ctx does, its layer in place of the turn's overlay, and collects what
// Boundaries tells. A client that is one already stays.
func (c *Client) At(ctx context.Context) *Client { return c.at(ctx) }

// at is At. The client is a few plain fields, so the copy shares everything
// else.
func (c *Client) at(ctx context.Context) *Client {
	if c == nil {
		return nil
	}
	o := OverlayFrom(ctx)
	if c.call != nil && (o == nil || o == c.Overlay) {
		return c
	}
	cp := *c
	if o != nil {
		cp.Overlay = o
	}
	if ctx == nil {
		ctx = context.Background()
	}
	op := &Operation{}
	cp.call = &call{ctx: context.WithValue(ctx, operationKey{}, op), op: op}
	return &cp
}
