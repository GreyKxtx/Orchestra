package fs

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/patch/resolver"
	"github.com/orchestra/orchestra/protocol"
)

// OverlayOptions configures a staging overlay.
type OverlayOptions struct {
	DryRun  bool
	ASTGate bool
}

// Overlay holds in-memory staged file state for dry-run mode.
type Overlay struct {
	root    string
	DryRun  bool
	ASTGate bool
	// commitsToDisk marks a run that stages only as a means to an end: write
	// and edit accumulate here and the agent commits each one to disk right
	// after the tool returns. Deletes and renames have nothing to stage — the
	// strict op format has no op for either — so they need to know whether the
	// run they are part of will land on disk at all.
	commitsToDisk bool
	// appliesAtEnd marks a run that writes all it staged once, when it is
	// over: its deletes and renames wait for that (removed.go).
	appliesAtEnd bool

	// staged is keyed by PathKey: one file has one entry, however the callers
	// spell it. The entry's path is the spelling it is written under.
	mu     sync.RWMutex
	staged map[string]*stagedFile

	// A task layer (layer.go) has the overlay it forked from as parent, and
	// base holds, per file it wrote (by PathKey), the parent's hash at the
	// first write: what its change was made against. Nil on a turn's overlay.
	parent *Overlay
	base   map[string]string
	state  layerState

	// removed holds, by PathKey, the files this overlay's agent deleted that
	// an owner or the disk still has, and removedDirs the directories it
	// deleted (removed.go).
	removed     map[string]removal
	removedDirs []string
}

type stagedFile struct {
	path     string
	content  string
	hash     string
	diskHash string
	isNew    bool
	// mode is the permissions a moved file keeps; 0 leaves them to the
	// applier.
	mode int
	// foreign marks a version the overlay's own agent did not write: a
	// child's, merged in. Replacing it whole takes its hash, as a file on disk
	// does.
	foreign bool
	// carried: staged by an earlier turn and not changed by this one
	// (carried.go).
	carried bool
	// waited: an earlier turn's edit of the file was waiting when this turn
	// began, whatever this one did to it since.
	waited bool
}

// NewOverlay creates a staging overlay for workspace root.
func NewOverlay(root string, opts OverlayOptions) *Overlay {
	return &Overlay{
		root:    root,
		DryRun:  opts.DryRun,
		ASTGate: opts.ASTGate,
		staged:  make(map[string]*stagedFile),
	}
}

// SetDryRun enables or disables staging mode. Disabling clears all staged state.
func (o *Overlay) SetDryRun(v bool) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.DryRun = v
	if !v {
		o.clearLocked()
	}
}

// SetCommitsToDisk records whether this run applies its changes. It is the
// same condition the agent uses to commit each staged write, and the only way
// delete and rename can tell a real run from a preview.
func (o *Overlay) SetCommitsToDisk(v bool) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.commitsToDisk = v
}

// CommitsToDisk reports whether this run applies its changes.
func (o *Overlay) CommitsToDisk() bool {
	if o == nil {
		return false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.commitsToDisk
}

// SetASTGate toggles tree-sitter syntax validation before staging.
func (o *Overlay) SetASTGate(v bool) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.ASTGate = v
	o.mu.Unlock()
}

func (o *Overlay) key(relSlash string) string { return PathKey(o.root, relSlash) }

// Spelling is relSlash as the project spells it: the way it is staged, here or
// in an owner, else the way it is on disk. Where case tells files apart it is
// relSlash.
func (o *Overlay) Spelling(relSlash string) string {
	if o == nil || !foldsCase(o.root) {
		return relSlash
	}
	key := o.key(relSlash)
	for l := o; l != nil; l = l.parent {
		l.mu.RLock()
		sf, ok := l.staged[key]
		l.mu.RUnlock()
		if ok {
			return sf.path
		}
	}
	return diskSpelling(o.root, relSlash)
}

// foreignStaged reports a staged version of relSlash that this overlay's agent
// did not write: a child's merged into it, or one its owner sees and it has
// not touched. To the agent that is a file that exists, not its own draft.
func (o *Overlay) foreignStaged(relSlash string) bool {
	if o == nil {
		return false
	}
	o.mu.RLock()
	sf, ok := o.staged[o.key(relSlash)]
	foreign := ok && sf.foreign
	_, removed := o.removed[o.key(relSlash)]
	parent := o.parent
	o.mu.RUnlock()
	if ok || removed {
		return foreign
	}
	_, _, staged := parent.stagedContent(relSlash)
	return staged
}

func (o *Overlay) stageFile(ctx context.Context, c *Client, relSlash, content, hash string) (unchecked, err error) {
	return o.stageVersion(ctx, c, relSlash, content, hash, false)
}

// stageVersion stages content that has no syntax error; unchecked is
// syntaxFault's.
func (o *Overlay) stageVersion(ctx context.Context, c *Client, relSlash, content, hash string, foreign bool) (unchecked, err error) {
	if o == nil {
		return nil, nil
	}
	if o.ASTGate {
		if unchecked, err = syntaxFault(ctx, o.Spelling(relSlash), content); err != nil {
			return nil, err
		}
	}
	o.stageChange(c, relSlash, content, hash, foreign, nil)
	return unchecked, nil
}

// stageChange stages content as a change to the version from names by its hash,
// "" for no file; nil is the version of this moment.
func (o *Overlay) stageChange(c *Client, relSlash, content, hash string, foreign bool, from *string) {
	relSlash = o.Spelling(relSlash)
	o.mu.Lock()
	o.stageFileLocked(relSlash, content, hash, foreign, from)
	o.mu.Unlock()
	if c != nil && c.Hooks.OnStageSync != nil {
		c.Hooks.OnStageSync(relSlash, content)
	}
}

func (o *Overlay) stageFileLocked(relSlash, content, hash string, foreign bool, from *string) {
	key := o.key(relSlash)
	delete(o.removed, key)
	if sf, ok := o.staged[key]; ok {
		sf.content = content
		sf.hash = hash
		sf.foreign = foreign
		sf.carried = false
		return
	}
	if o.parent != nil {
		if _, ok := o.base[key]; !ok {
			if o.base[key] = o.parent.currentHash(relSlash); from != nil {
				o.base[key] = *from
			}
		}
	}
	absPath := filepath.Join(o.root, filepath.FromSlash(relSlash))
	diskBytes, err := os.ReadFile(absPath)
	isNew := os.IsNotExist(err)
	diskHash := ""
	if err == nil {
		diskHash = fsutil.ComputeSHA256(diskBytes)
	}
	if from != nil {
		diskHash, isNew = *from, *from == ""
	}
	o.staged[key] = &stagedFile{
		path:     relSlash,
		content:  content,
		hash:     hash,
		diskHash: diskHash,
		isNew:    isNew,
		foreign:  foreign,
	}
}

func (o *Overlay) fileExistsOnDisk(relSlash string) bool {
	if o.gone(relSlash) {
		return false
	}
	absPath := filepath.Join(o.root, filepath.FromSlash(relSlash))
	_, err := os.Stat(absPath)
	return err == nil
}

func (o *Overlay) mergeStagedFilesIntoList(files []FSFileMeta, listPath string, includeHash bool, limit int) []FSFileMeta {
	if o == nil || !o.DryRun {
		return files
	}
	files = o.hideRemoved(files)
	staged := o.effectiveStaged()
	if len(staged) == 0 {
		return files
	}

	prefix := filepath.ToSlash(strings.TrimSpace(listPath))
	if prefix == "" || prefix == "." {
		prefix = ""
	} else {
		prefix = o.key(strings.TrimSuffix(prefix, "/") + "/")
	}

	byPath := make(map[string]int, len(files))
	for i, f := range files {
		byPath[o.key(f.Path)] = i
	}

	for key, sf := range staged {
		if prefix != "" && !strings.HasPrefix(key, prefix) {
			continue
		}
		if idx, ok := byPath[key]; ok {
			files[idx].Size = int64(len(sf.content))
			if includeHash {
				files[idx].FileHash = sf.hash
			}
			continue
		}
		meta := FSFileMeta{Path: sf.path, Size: int64(len(sf.content))}
		if includeHash {
			meta.FileHash = sf.hash
		}
		files = append(files, meta)
		if limit > 0 && len(files) >= limit {
			break
		}
	}
	return files
}

func (o *Overlay) mergeStagedFilesIntoGlob(files []FSFileMeta, pattern string, includeHash bool, limit int) []FSFileMeta {
	if o == nil || !o.DryRun {
		return files
	}
	files = o.hideRemoved(files)
	staged := o.effectiveStaged()
	if len(staged) == 0 {
		return files
	}

	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[o.key(f.Path)] = true
	}

	for key, sf := range staged {
		if seen[key] || !matchGlobPath(pattern, sf.path) {
			continue
		}
		meta := FSFileMeta{Path: sf.path, Size: int64(len(sf.content))}
		if includeHash {
			meta.FileHash = sf.hash
		}
		files = append(files, meta)
		if limit > 0 && len(files) >= limit {
			break
		}
	}
	return files
}

func (o *Overlay) stagedContent(relSlash string) (content, hash string, ok bool) {
	if o == nil {
		return "", "", false
	}
	o.mu.RLock()
	sf, ok := o.staged[o.key(relSlash)]
	_, removed := o.removed[o.key(relSlash)]
	parent := o.parent
	if ok {
		content, hash = sf.content, sf.hash
	}
	o.mu.RUnlock()
	if ok || removed {
		return content, hash, ok
	}
	// A task layer sees what its owner sees, live.
	return parent.stagedContent(relSlash)
}

// EffectiveContent returns staged content for relPath when present.
func (o *Overlay) EffectiveContent(relPath string) (string, bool) {
	relPath = filepath.ToSlash(relPath)
	content, _, ok := o.stagedContent(relPath)
	return content, ok
}

// ListStagedPaths returns sorted forward-slash paths in the overlay.
func (o *Overlay) ListStagedPaths() []string {
	staged := o.effectiveStaged()
	if len(staged) == 0 {
		return nil
	}
	out := make([]string, 0, len(staged))
	for _, sf := range staged {
		out = append(out, sf.path)
	}
	sort.Strings(out)
	return out
}

func (o *Overlay) currentHash(relSlash string) string {
	if _, hash, ok := o.stagedContent(relSlash); ok {
		return hash
	}
	b, err := o.readDisk(relSlash)
	if err != nil {
		return ""
	}
	return fsutil.ComputeSHA256(b)
}

// currentContent returns what relSlash holds right now — staged content in a
// dry run, otherwise what is on disk. ok is false when the file does not
// exist either way.
func (o *Overlay) currentContent(_ *Client, relSlash string) (string, bool) {
	if content, _, ok := o.stagedContent(relSlash); ok {
		return content, true
	}
	b, err := o.readDisk(relSlash)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func (o *Overlay) StagedContent(relSlash string) (content, hash string, ok bool) {
	return o.stagedContent(relSlash)
}

// CurrentHash returns sha256 of relSlash from overlay (if staged) or disk.
func (o *Overlay) CurrentHash(relSlash string) string {
	return o.currentHash(relSlash)
}

// StagedOps returns write_atomic ops for the files staged in this turn; the
// carried ones are the user's to settle (PendingOps).
func (o *Overlay) StagedOps() []ops.AnyOp {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	if len(o.staged) == 0 {
		return nil
	}
	out := make([]ops.AnyOp, 0, len(o.staged))
	for _, sf := range o.staged {
		if sf.carried {
			continue
		}
		out = append(out, sf.op())
	}
	return out
}

func (o *Overlay) stagedOpForPath(relSlash string) (ops.AnyOp, bool) {
	if o == nil {
		return ops.AnyOp{}, false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	sf, ok := o.staged[o.key(relSlash)]
	if !ok {
		return ops.AnyOp{}, false
	}
	return sf.op(), true
}

func (o *Overlay) unstagePath(relSlash string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	delete(o.staged, o.key(relSlash))
	o.mu.Unlock()
}

// UnstagePath removes relSlash from the overlay (exported for post-apply cleanup).
func (o *Overlay) UnstagePath(relSlash string) {
	o.unstagePath(relSlash)
}

// StagedFileContent returns path→content snapshot of the overlay — for a task
// layer, everything it sees staged: its owners' files with its own on top.
func (o *Overlay) StagedFileContent() map[string]string {
	staged := o.effectiveStaged()
	if len(staged) == 0 {
		return nil
	}
	out := make(map[string]string, len(staged))
	for _, sf := range staged {
		out[sf.path] = sf.content
	}
	return out
}

// ApplyPatchesToStaged applies external patches to the overlay. unchecked has a
// line for each file whose syntax could not be checked, with the reason.
func (o *Overlay) ApplyPatchesToStaged(ctx context.Context, c *Client, patchList []patches.Patch) (unchecked []string, err error) {
	why := map[string]error{} // by path, of its last version
	err = o.applyPatchesToStaged(ctx, c, patchList, why)
	for _, rel := range slices.Sorted(maps.Keys(why)) {
		unchecked = append(unchecked, fmt.Sprintf("syntax not checked: %v", why[rel]))
	}
	return unchecked, err
}

func (o *Overlay) applyPatchesToStaged(ctx context.Context, c *Client, patchList []patches.Patch, unchecked map[string]error) error {
	if o == nil {
		return fmt.Errorf("overlay is nil")
	}
	for _, p := range patchList {
		if strings.TrimSpace(p.Path) == "" {
			return protocol.NewError(protocol.InvalidLLMOutput, "patch path is empty", nil)
		}
		_, relSlash, err := resolveForWrite(o.root, p.Path)
		if err != nil {
			return err
		}

		var currentContent []byte
		exists := false
		if content, _, ok := o.stagedContent(relSlash); ok {
			currentContent = []byte(content)
			exists = true
		} else {
			b, err := o.readDisk(relSlash)
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("read %s: %w", relSlash, err)
			}
			currentContent = b
			exists = err == nil
		}

		if p.FileHash != "" {
			current := o.currentHash(relSlash)
			if current != "" && current != p.FileHash {
				return protocol.NewError(protocol.StaleContent, relSlash+" changed since the version this patch's file_hash names — read it again and patch the new version", map[string]any{
					"path":     relSlash,
					"expected": p.FileHash,
					"actual":   current,
				})
			}
		}

		var newContent []byte
		switch p.Type {
		case patches.TypeFileSearchReplace:
			newContent, err = resolver.ApplySearchReplace(currentContent, p.Search, p.Replace)
			err = hintOurBackslash(err, relSlash, p.Search, func(search string) bool {
				_, err := resolver.ApplySearchReplace(currentContent, search, p.Replace)
				return err == nil
			})
		case patches.TypeFileUnifiedDiff:
			newContent, err = resolver.ApplyUnifiedDiff(currentContent, p.Diff)
		case patches.TypeFileWriteAtomic:
			if reason := writeAtomicPatchRefusal(p, string(currentContent)); reason != "" {
				return protocol.NewError(protocol.InvalidLLMOutput, reason, map[string]any{"path": relSlash})
			}
			if p.Conditions != nil {
				if p.Conditions.MustNotExist && (o.fileExistsOnDisk(relSlash) || o.foreignStaged(relSlash)) {
					return protocol.NewError(protocol.AlreadyExists, relSlash+" already exists — to replace it pass the file_hash read returns instead of must_not_exist, or change part of it with file.search_replace", map[string]any{"path": relSlash})
				}
				if p.Conditions.FileHash != "" {
					current := o.currentHash(relSlash)
					if current != "" && current != p.Conditions.FileHash {
						return protocol.NewError(protocol.StaleContent, relSlash+" changed since the version this write's file_hash names — read it again and pass the new file_hash", map[string]any{
							"path":     relSlash,
							"expected": p.Conditions.FileHash,
							"actual":   current,
						})
					}
				}
			}
			// The same fit write gives: a whole file in the final is still
			// a file in this project.
			newContent = []byte(fitLineEndings(o.root, relSlash, p.Content, string(currentContent), exists))
		default:
			return protocol.NewError(protocol.InvalidLLMOutput, "unsupported patch type", map[string]any{"type": p.Type})
		}
		if err != nil {
			return err
		}

		newHash := fsutil.ComputeSHA256(newContent)
		foreign := p.Type != patches.TypeFileWriteAtomic && o.foreignStaged(relSlash)
		why, err := o.stageVersion(ctx, c, relSlash, string(newContent), newHash, foreign)
		if err != nil {
			return err
		}
		delete(unchecked, relSlash)
		if why != nil {
			unchecked[relSlash] = why
		}
	}
	return nil
}

// ClearStaged removes all staged changes.
func (o *Overlay) ClearStaged() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.clearLocked()
}

func (o *Overlay) clearLocked() {
	o.staged = make(map[string]*stagedFile)
	o.removed, o.removedDirs = nil, nil
}

// HasStagedChanges reports whether any files are staged.
func (o *Overlay) HasStagedChanges() bool {
	if o == nil {
		return false
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return len(o.staged) > 0
}

// CommitStagedPath writes one staged file to disk and removes it from the overlay.
func (c *Client) CommitStagedPath(ctx context.Context, path string, backup bool) (*FSApplyOpsResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}
	if c.Overlay == nil || !c.isDryRun() {
		return nil, nil
	}
	_, relSlash, err := resolveWorkspacePath(c.Root, path)
	if err != nil {
		return nil, err
	}
	op, ok := c.Overlay.stagedOpForPath(relSlash)
	if !ok {
		return nil, nil
	}
	resp, err := c.ApplyOps(ctx, FSApplyOpsRequest{
		Ops:    []ops.AnyOp{op},
		DryRun: false,
		Backup: backup,
	})
	if err != nil {
		return nil, err
	}
	c.Overlay.unstagePath(relSlash)
	return resp, nil
}

// writeAtomicPatchRefusal states why a whole-file patch must not be applied,
// or "" when it is safe.
//
// The staging path used to apply write_atomic as `newContent = p.Content` with
// no check at all, while the resolver path (resolveWriteAtomic) required a
// safety condition and ran the destructive-write guard. A model that declared
// file.write_atomic and filled in the search/replace fields therefore handed
// over an EMPTY Content, and the final apply wrote that empty string over the
// file — after the edit/write tools had already put the right content on disk.
//
// That is the eval task two_files, failing about one run in four:
//
//	{"path":"util.go","type":"file.write_atomic",
//	 "search":"","replace":"package main\n\nfunc Double(n int) int {…"}
//
//	disk_commit util.go        55   ← the tool wrote it correctly
//	disk_commit final:util.go   0   ← the final apply emptied it
//
// Both files ended at zero bytes and the run reported success. The model was
// wrong to send that patch; nothing should have carried the mistake through to
// erasing a file.
func writeAtomicPatchRefusal(p patches.Patch, current string) string {
	// A patch whose declared type disagrees with the fields it carries. Naming
	// the contradiction is what lets the model fix it; "empty content" alone
	// would send it looking in the wrong place.
	if p.Content == "" && (p.Search != "" || p.Replace != "") {
		return "patch declares type file.write_atomic but carries search/replace and no content — " +
			"use type file.search_replace for a partial edit, or put the complete new file in content"
	}
	if reason := resolver.DestructiveWriteReason(current, p.Content); reason != "" {
		return "refusing to write " + p.Path + ": " + reason
	}
	return ""
}

// StagedSnapshot is one staged file as a checkpoint keeps it: the content,
// and the disk version it was made against, which the final apply checks.
type StagedSnapshot struct {
	Path     string
	Content  string
	DiskHash string
	IsNew    bool
	// Carried: an earlier turn's edit this one has not touched (carried.go).
	Carried bool
	// Waited: an earlier turn's edit is in it, touched by this one or not.
	Waited bool
}

// SnapshotStaged returns the overlay's own staged files, sorted by path — not
// its tasks' layers: an uncommitted layer dies with its task.
func (o *Overlay) SnapshotStaged() []StagedSnapshot {
	if o == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	out := make([]StagedSnapshot, 0, len(o.staged))
	for _, sf := range o.staged {
		out = append(out, StagedSnapshot{Path: sf.path, Content: sf.content, DiskHash: sf.diskHash, IsNew: sf.isNew, Carried: sf.carried, Waited: sf.waited})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// RestoreStaged stages files as a checkpoint recorded them. Each keeps the
// disk version it was made against: a file changed on disk since then fails
// the final apply as stale, as it would have in the run that staged it. Whose
// version each was is not recorded, so none counts as the agent's own draft:
// replacing one whole takes a read first.
func (o *Overlay) RestoreStaged(files []StagedSnapshot) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, f := range files {
		o.staged[o.key(f.Path)] = &stagedFile{
			path:     f.Path,
			foreign:  true,
			content:  f.Content,
			hash:     fsutil.ComputeSHA256([]byte(f.Content)),
			diskHash: f.DiskHash,
			isNew:    f.IsNew,
			carried:  f.Carried,
			waited:   f.Carried || f.Waited,
		}
	}
}

// StageFromCommand stages content a command wrote in a preview's shadow
// workspace, as write would: the staged hash is the content's. A command that
// touched another agent's file (a formatter) does not make it this agent's
// draft. read is the hash of the version the command found, "" for none: the
// change was made to that one, whatever the file has become since. unchecked
// says why the syntax could not be checked. When ctx has ended it is not, and
// the content is staged all the same: the command did its work.
func (o *Overlay) StageFromCommand(ctx context.Context, c *Client, relSlash, content, read string) (unchecked, err error) {
	if o == nil {
		return nil, fmt.Errorf("overlay is nil")
	}
	if _, _, err := resolveForWrite(o.root, relSlash); err != nil {
		return nil, err
	}
	if o.ASTGate {
		if unchecked, err = syntaxFault(ctx, o.Spelling(relSlash), content); err != nil {
			if ctx.Err() == nil {
				return nil, err
			}
			if content != "" && ckg.SitterLanguageFor(strings.ToLower(filepath.Ext(relSlash))) != nil {
				unchecked = fmt.Errorf("%s: %w", relSlash, ctx.Err())
			}
		}
	}
	o.stageChange(c, relSlash, content, fsutil.ComputeSHA256([]byte(content)), o.foreignStaged(relSlash), &read)
	return unchecked, nil
}
