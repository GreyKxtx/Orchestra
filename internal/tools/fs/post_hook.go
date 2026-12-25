package fs

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// post_tool hooks over a file a tool has written.
//
// Such a hook works on the disk, so it runs once the edit is there. The agent
// that commits its edits as it goes runs it after each commit. An edit that
// reaches the disk later — a task's, which waits in its layer and then in the
// turn's overlay, or one whose commit was refused — owes its hook: the staged
// file remembers the tool that wrote it last, takes that along when the layer
// commits or the file moves, and loses it with the edit. Whoever writes the
// staged files to the disk then runs the hooks (TakeOwedHooks), one for a file.

// OwedHook is a file that was written to the disk and the tool whose post_tool
// hook has not run over it.
type OwedHook struct{ Path, Tool string }

// OweHook puts the hook of the tool that has just staged path off until the
// edit is on the disk. False when the edit is not staged or its turn writes
// nothing: the hook is due now.
func (c *Client) OweHook(ctx context.Context, path, tool string) bool {
	c = c.at(ctx)
	o := c.Overlay
	turn := o.turnOverlay()
	if turn == nil || !c.isDryRun() || !turn.CommitsToDisk() && !turn.AppliesAtEnd() {
		return false
	}
	_, rel, err := resolveWorkspacePath(c.Root, path)
	if err != nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	sf, ok := o.staged[o.key(rel)]
	if ok {
		sf.owes = tool
	}
	return ok
}

// TakeOwedHooks is called when the staged files of the agent behind ctx are on
// the disk, and returns those whose hook is owed, by path. It unstages them and
// whatever else the disk has as staged: a file the hooks change would come back
// as an edit that waits.
func (c *Client) TakeOwedHooks(ctx context.Context) []OwedHook {
	o := c.at(ctx).Overlay
	if o == nil {
		return nil
	}
	var out []OwedHook
	o.mu.Lock()
	for key, sf := range o.staged {
		if sf.owes != "" && !sf.carried {
			out = append(out, OwedHook{Path: sf.path, Tool: sf.owes})
			delete(o.staged, key)
		}
	}
	o.mu.Unlock()
	if len(out) > 0 {
		o.DropSettled()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// HookOver is called before a post_tool hook runs for the tool that wrote
// path, and the returned function after it: what the hook makes of that very
// file, a formatter's work above all, is the turn's own. It is so only when the
// disk held what the turn had written there; what the hook does to other files,
// and what somebody had written to this one before the hook, is not.
//
// The limit: a write of somebody else while the hook runs cannot be told from
// the hook's, and is taken for the turn's. When it was another chat's, both
// turns say that it is theirs.
func (c *Client) HookOver(ctx context.Context, path string) (ran func()) {
	turn := c.at(ctx).Overlay.turnOverlay()
	if turn == nil || !turn.files.running() {
		return func() {}
	}
	_, path, err := resolveWorkspacePath(c.Root, path)
	if err != nil {
		return func() {}
	}
	path = turn.Spelling(path)
	noted, _ := turn.ownPath(path)
	written, ok := turn.files.writtenAt(noted)
	if !ok {
		return func() {} // the turn has not written it: nothing to compare
	}
	f := touched{key: turn.key(path), path: path, noted: noted}
	was := turn.onDisk(f, nil)
	if !sameState(written, was) {
		return func() {}
	}
	return func() {
		is := turn.onDisk(f, nil)
		if sameState(was, is) {
			return
		}
		turn.mu.RLock()
		defer turn.mu.RUnlock()
		_, staged := turn.stagedStateLocked(f.key)
		turn.files.reworked(noted, was, is, staged)
	}
}

// writtenAt is the version of the file the turn was the last to write to the
// disk; false when it wrote none.
func (t *turnFiles) writtenAt(key string) (fileState, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.byKey[key]
	if f == nil || f.written == nil || !f.written.exists {
		return fileState{}, false
	}
	return *f.written, true
}

// reworked notes that what the turn had written to the disk, was, is now is.
// staged: an edit lies over it, and stays what the turn left.
func (t *turnFiles) reworked(key string, was, is fileState, staged bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.byKey[key]
	if f == nil || f.written == nil || !sameState(*f.written, was) {
		return
	}
	after := is
	if staged {
		after = f.after
	}
	t.setLocked(f, after, &is)
}

// HookedText is what a hook left of a file a tool had written.
type HookedText struct {
	Gone bool // the hook removed the file
	// Text is the whole file. It is not here (Held false) when the hook made the
	// file much larger than it was.
	Text string
	Held bool
	Hash string
	Size int64
}

// AfterHook looks at path after its hook ran; written is the text the hook
// found. False when the hook left it as it was, or it cannot be read.
func (c *Client) AfterHook(path, written string) (HookedText, bool) {
	abs, _, err := resolveWorkspacePath(c.Root, path)
	if err != nil {
		return HookedText{}, false
	}
	info, err := os.Stat(abs)
	if os.IsNotExist(err) {
		return HookedText{Gone: true}, true
	}
	if err != nil || !info.Mode().IsRegular() {
		return HookedText{}, false
	}
	if info.Size() > int64(len(written))+turnFileMaxBytes {
		return HookedText{Hash: hashOf(abs), Size: info.Size()}, true
	}
	b, err := os.ReadFile(abs)
	if err != nil || string(b) == written {
		return HookedText{}, false
	}
	return HookedText{Text: string(b), Held: true, Hash: fsutil.ComputeSHA256(b), Size: int64(len(b))}, true
}

// AnswerAfterHook is what a write or an edit of path says of the text its hook
// left; before is the file's text before the edit.
func (c *Client) AnswerAfterHook(ctx context.Context, path, before string, left HookedText) *FSEditResponse {
	c = c.at(ctx)
	_, rel, err := resolveWorkspacePath(c.Root, path)
	if err != nil {
		rel = filepath.ToSlash(path)
	}
	resp := &FSEditResponse{Path: rel, FileHash: left.Hash}
	if !left.Held {
		return resp
	}
	if c.Hooks.Diagnose != nil {
		resp.Diagnostics, resp.DiagnosticsPending = c.Hooks.Diagnose(ctx, rel, left.Text)
	}
	resp.Diagnostics = append(resp.Diagnostics, c.extraDiagnostics(left.Text)...)
	resp.Applied, resp.ChangedRegion = describeChange(rel, before, left.Text)
	return resp
}
