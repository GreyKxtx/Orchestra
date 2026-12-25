package tools

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/diskrun"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/patch/ops"
)

// Turn is the state of one turn: its staging overlay, whether it previews
// or applies its edits, whether commands may run, and the session whose
// memory it writes. Tools reach it through the context the turn runs with
// (WithTurn); a call whose context carries none uses the runner's default
// turn — the CLI's direct path, tool.call, and tests that never start one.
//
// This used to be fields of the one Runner a core owns, so every turn of
// every session took one mutex for its whole length and two sessions could
// not run at once; a second session's turn also wiped the first one's staged
// edits (ARCH-5). A core now gives every session a turn of its own, and
// agent.run, workflow.run and skill.invoke each get a fresh one.
type Turn struct {
	r       *Runner
	overlay *fs.Overlay

	mu                     sync.RWMutex
	dryRun                 bool
	allowExecDespiteDryRun bool
	sessionID              string
	memoryCfg              memory.Config
	deptLessonWrites       int
	mayEmbed               func(config.EmbedConfig) bool
	// What Changes says beside the files.
	commandsOnDisk, resumed bool
	began                   time.Time // zero while no turn runs
}

// TurnOptions says how a turn runs.
type TurnOptions struct {
	// DryRun stages write and edit in the turn's overlay instead of writing
	// to disk. Every core turn does; the CLI's `apply --apply` does not.
	DryRun bool
	// Apply: the turn commits its edits — the agent writes each staged edit
	// to disk once the tool returns, delete and rename act — and commands
	// may run even in a core that refuses them in a preview.
	Apply bool
	// AtEnd, with Apply: nothing reaches the disk before the run is over and
	// Runner.ApplyStaged writes it, deletes and renames with it.
	AtEnd bool
	// SessionID names the session whose memory the turn's notes go to.
	SessionID string
	// Memory configures that memory. The zero value keeps the runner's.
	Memory memory.Config
}

type turnKey struct{}

// WithTurn attributes ctx to t: tools called with it stage, read and write
// in t's overlay, and t's flags gate them.
func WithTurn(ctx context.Context, t *Turn) context.Context {
	if t == nil {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = diskrun.WithMark(context.WithValue(ctx, turnKey{}, t), t.CommandOnDisk)
	return fs.WithOverlay(ctx, t.overlay)
}

// TurnFrom returns the turn ctx runs in, or nil.
func TurnFrom(ctx context.Context) *Turn {
	if ctx == nil {
		return nil
	}
	t, _ := ctx.Value(turnKey{}).(*Turn)
	return t
}

// NewTurn starts a turn of its own on r: a fresh overlay and its own flags.
// Close it when it is over.
func (r *Runner) NewTurn(opts TurnOptions) *Turn {
	overlay := fs.NewOverlay(r.workspaceRoot, fs.OverlayOptions{DryRun: opts.DryRun, ASTGate: r.astGate})
	overlay.RecordFiles(r.excludeDirs)
	t := newTurn(r, overlay, opts)
	t.began = time.Now()
	r.turnsMu.Lock()
	r.turns[t] = struct{}{}
	r.turnsMu.Unlock()
	return t
}

func newTurn(r *Runner, overlay *fs.Overlay, opts TurnOptions) *Turn {
	cfg := opts.Memory
	if cfg == (memory.Config{}) {
		cfg = memory.DefaultConfig()
		if r != nil && r.turn != nil {
			cfg = r.turn.MemoryConfig()
		}
	}
	cfg.Normalize()
	overlay.SetCommitsToDisk(opts.Apply && !opts.AtEnd)
	overlay.SetAppliesAtEnd(opts.Apply && opts.AtEnd)
	return &Turn{
		r: r, overlay: overlay,
		dryRun: opts.DryRun, allowExecDespiteDryRun: opts.Apply,
		sessionID: opts.SessionID, memoryCfg: cfg,
	}
}

// TurnAt returns the turn the call behind ctx runs in: ctx's, else the
// runner's default turn.
func (r *Runner) TurnAt(ctx context.Context) *Turn {
	if t := TurnFrom(ctx); t != nil {
		return t
	}
	if r == nil {
		return nil
	}
	return r.turn
}

// liveTurns is the default turn and every open turn started with NewTurn.
func (r *Runner) liveTurns() []*Turn {
	if r == nil {
		return nil
	}
	r.turnsMu.Lock()
	defer r.turnsMu.Unlock()
	out := make([]*Turn, 0, len(r.turns)+1)
	if r.turn != nil {
		out = append(out, r.turn)
	}
	for t := range r.turns {
		out = append(out, t)
	}
	return out
}

// Begin readies a session's turn for one message: the edits the user has not
// settled yet are carried into it — the model works on top of them, and only
// what it changes becomes the turn's own (fs.Overlay.CarryStaged) — and the
// apply flag and the memory context are set for this one. mayEmbed says whether
// a service may be sent the message's words to embed (Runner.embedFor), nil for
// yes; it stays until the next Begin, for what still runs after End. End puts
// the flags back once the message is answered.
func (t *Turn) Begin(apply bool, sessionID string, cfg memory.Config, mayEmbed func(config.EmbedConfig) bool) {
	if t == nil {
		return
	}
	t.overlay.CarryStaged()
	cfg.Normalize()
	t.mu.Lock()
	t.allowExecDespiteDryRun = apply
	t.sessionID = sessionID
	t.memoryCfg = cfg
	t.mayEmbed = mayEmbed
	t.deptLessonWrites = 0
	t.commandsOnDisk, t.resumed, t.began = false, false, time.Now()
	t.mu.Unlock()
	t.overlay.SetCommitsToDisk(apply)
}

// End is the counterpart of Begin: the turn previews again until the next
// message says otherwise. The staged edits the disk does not have stay for
// session.apply_pending; what the turn wrote is settled. What it changed
// (Changes) is released.
func (t *Turn) End() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.allowExecDespiteDryRun = false
	t.commandsOnDisk, t.resumed, t.began = false, false, time.Time{}
	t.mu.Unlock()
	t.overlay.SetCommitsToDisk(false)
	t.overlay.StopFiles()
	t.overlay.DropSettled()
}

// Close ends a turn started with NewTurn: its staged edits are dropped and
// their documents closed in the language servers.
func (t *Turn) Close() {
	if t == nil || t.r == nil {
		return
	}
	t.r.turnsMu.Lock()
	delete(t.r.turns, t)
	t.r.turnsMu.Unlock()
	t.overlay.StopFiles()
	t.ClearStaged()
	t.r.closeShadowOf(t.overlay)
}

// Overlay is the turn's staging overlay.
func (t *Turn) Overlay() *fs.Overlay {
	if t == nil {
		return nil
	}
	return t.overlay
}

// DryRun reports whether the turn stages its edits.
func (t *Turn) DryRun() bool {
	if t == nil {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.dryRun
}

// SetDryRun switches staging on or off; off drops the staged edits.
func (t *Turn) SetDryRun(v bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.dryRun = v
	t.mu.Unlock()
	t.overlay.SetDryRun(v)
}

// SetAllowExecDespiteDryRun lets commands run while file tools stay in the
// staging overlay.
func (t *Turn) SetAllowExecDespiteDryRun(v bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.allowExecDespiteDryRun = v
	t.mu.Unlock()
}

// SetCommitsToDisk records whether the turn applies its changes, which is
// how delete and rename tell a real run from a preview.
func (t *Turn) SetCommitsToDisk(v bool) {
	if t == nil {
		return
	}
	t.overlay.SetCommitsToDisk(v)
}

// ExecRefused reports whether every command is refused in this turn: a
// preview on a runner that blocks commands there (the core), not unlocked by
// apply, with no shadow to run them in.
func (t *Turn) ExecRefused() bool {
	if t == nil || t.r == nil {
		return false
	}
	return t.previewBlocksCommands() && !t.r.shadowExec
}

// CommandsInShadow reports whether this turn's commands run in a shadow of
// the workspace: a preview the runner would otherwise refuse them in.
func (t *Turn) CommandsInShadow() bool {
	if t == nil || t.r == nil {
		return false
	}
	return t.previewBlocksCommands() && t.r.shadowExec
}

// RepoChangesRefused reports whether the tools that change the repository are
// refused in this turn: a preview on a runner that blocks commands there. A
// shadow does not change that, since it holds no repository.
func (t *Turn) RepoChangesRefused() bool {
	return t != nil && t.r != nil && t.previewBlocksCommands()
}

func (t *Turn) previewBlocksCommands() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.dryRun && t.r.blockExecInDryRun && !t.allowExecDespiteDryRun
}

// shadow is the shadow workspace of the turn's own overlay (see
// Runner.shadowFor).
func (t *Turn) shadow(ctx context.Context) (*shadowWorkspace, error) {
	return t.r.shadowFor(ctx, t.overlay)
}

// SessionID is the session whose memory the turn writes.
func (t *Turn) SessionID() string {
	if t == nil {
		return ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.sessionID
}

// MemoryConfig is the memory configuration the turn's notes follow.
func (t *Turn) MemoryConfig() memory.Config {
	if t == nil {
		return memory.DefaultConfig()
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.memoryCfg
}

// embedGate is what Begin was given for the embedding service.
func (t *Turn) embedGate() func(config.EmbedConfig) bool {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.mayEmbed
}

// SetMemoryContext names the session and the memory configuration.
func (t *Turn) SetMemoryContext(sessionID string, cfg memory.Config) {
	if t == nil {
		return
	}
	cfg.Normalize()
	t.mu.Lock()
	t.sessionID = sessionID
	t.memoryCfg = cfg
	t.mu.Unlock()
}

// ListStagedPaths is every path staged in the turn's overlay.
func (t *Turn) ListStagedPaths() []string {
	if t == nil || t.overlay == nil {
		return nil
	}
	return t.overlay.ListStagedPaths()
}

// HasStagedChanges reports whether anything is staged.
func (t *Turn) HasStagedChanges() bool {
	if t == nil || t.overlay == nil {
		return false
	}
	return t.overlay.HasStagedChanges()
}

// EffectiveContent is the staged content of relPath, when there is one.
func (t *Turn) EffectiveContent(relPath string) (string, bool) {
	if t == nil || t.overlay == nil {
		return "", false
	}
	return t.overlay.EffectiveContent(relPath)
}

// UnstagePath removes one path from the overlay after it was committed.
func (t *Turn) UnstagePath(relSlash string) {
	if t == nil || t.overlay == nil || relSlash == "" {
		return
	}
	t.overlay.UnstagePath(relSlash)
}

// PendingOps is what the turn's overlay holds and the disk does not: the
// edits waiting for the user, one whole-file op per file, sorted by path.
func (t *Turn) PendingOps() []ops.AnyOp {
	if t == nil || t.overlay == nil {
		return nil
	}
	return t.overlay.PendingOps()
}

// DropSettled unstages what the disk already holds as staged.
func (t *Turn) DropSettled() {
	if t == nil || t.overlay == nil {
		return
	}
	t.overlay.DropSettled()
}

// DropStaged unstages the named files and gives them back to the language
// servers as the disk has them.
func (t *Turn) DropStaged(paths []string) {
	if t == nil || t.overlay == nil {
		return
	}
	for _, p := range paths {
		t.overlay.DropStaged(p)
	}
	t.closeDocuments(paths)
}

// RestorePending stages the edits a session recorded as pending. The language
// servers are not told here: they are sent a document before the next request
// about it, and starting one for a chat that was only opened is not worth it.
// An op that does not carry the whole file cannot be staged and is returned:
// no session has recorded one since edits are staged.
func (t *Turn) RestorePending(pending []ops.AnyOp) (skipped []ops.AnyOp) {
	if t == nil || t.overlay == nil {
		return nil
	}
	t.overlay.ClearStaged()
	files := make([]fs.StagedSnapshot, 0, len(pending))
	for _, op := range pending {
		if op.WriteAtomic == nil {
			skipped = append(skipped, op)
			continue
		}
		files = append(files, fs.StagedSnapshot{
			Path:     op.WriteAtomic.Path,
			Content:  op.WriteAtomic.Content,
			DiskHash: op.WriteAtomic.Conditions.FileHash,
			IsNew:    op.WriteAtomic.Conditions.MustNotExist,
			Carried:  true,
		})
	}
	t.overlay.RestoreStaged(files)
	return skipped
}

// TurnPaths names the pending files that hold nothing but this turn's work
// (fs.Overlay.TurnPaths).
func (t *Turn) TurnPaths() []string {
	if t == nil {
		return []string{}
	}
	return t.overlay.TurnPaths()
}

// StagedSnapshot is the turn's staged files, for a checkpoint.
func (t *Turn) StagedSnapshot() []fs.StagedSnapshot {
	if t == nil || t.overlay == nil {
		return nil
	}
	return t.overlay.SnapshotStaged()
}

// RestoreStaged stages a checkpoint's files and shows them to the language
// servers, as staging them in the run did.
func (t *Turn) RestoreStaged(files []fs.StagedSnapshot) {
	if t == nil || t.overlay == nil {
		return
	}
	t.overlay.RestoreStaged(files)
	if t.r == nil || t.r.lspManager == nil || t.r.lspManager.IsEmpty() {
		return
	}
	for _, f := range files {
		_ = t.r.lspManager.SyncStaged(context.Background(), f.Path, f.Content)
	}
}

// ClearStaged drops the turn's staged edits and closes their documents in
// the language servers: they were opened with the staged content, and a
// server that kept them would answer from a draft that no longer exists
// (DATA-8). The file is what the disk says again.
func (t *Turn) ClearStaged() {
	if t == nil || t.overlay == nil {
		return
	}
	paths := t.overlay.ListStagedPaths()
	t.overlay.ClearStaged()
	t.closeDocuments(paths)
}

func (t *Turn) closeDocuments(paths []string) {
	if len(paths) == 0 || t.r == nil || t.r.lspManager == nil || t.r.lspManager.IsEmpty() {
		return
	}
	ctx := context.Background()
	for _, p := range paths {
		t.r.lspManager.DidClose(ctx, p)
	}
}

const maxDeptLessonWritesPerRun = 3

// resetDeptLessonBudget clears the per-run cap on memory_write dept scopes.
func (t *Turn) resetDeptLessonBudget() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.deptLessonWrites = 0
	t.mu.Unlock()
}

func (t *Turn) consumeDeptLessonWrite() error {
	if t == nil {
		return fmt.Errorf("turn is nil")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.deptLessonWrites >= maxDeptLessonWritesPerRun {
		return fmt.Errorf("dept lesson budget exhausted (max %d memory_write calls with dept scope per agent run)", maxDeptLessonWritesPerRun)
	}
	t.deptLessonWrites++
	return nil
}

// TurnFile is a file a turn changed (fs.TurnFile).
type TurnFile = fs.TurnFile

// TurnChanges is what one turn did to the files of the project.
type TurnChanges struct {
	// Files are the ones its tools changed and left changed, by path, tasks'
	// edits that were merged into the turn among them. Folders under .orchestra
	// are not looked at, and an excluded one that was deleted or moved whole is
	// left out.
	Files []TurnFile
	// CommandsOnDisk: something the program cannot look into ran on the
	// workspace itself — a command, git with the repository's hooks, a tool of an
	// MCP server, a hook of the project, a check of a worker's work outside the
	// shadow — and may have changed files that are not in Files. A command left
	// running counts in every turn it lives in, whichever chat started it.
	CommandsOnDisk bool
	// Resumed: the turn goes on from one its core never finished. What that one
	// had written to the disk already is not in Files, unless this one changed the
	// file again: then it is there with Known false, as is every file whose former
	// text only the disk could tell.
	Resumed bool
}

// Changes is what the turn has changed so far, from memory. It is the turn's
// while it runs: End and Close release it, so take it before them. A turn
// started with NewTurn or Begin has one; the runner's default turn never ends,
// and remembers no files.
func (t *Turn) Changes() TurnChanges {
	if t == nil {
		return TurnChanges{}
	}
	files := t.overlay.TurnFiles()
	t.mu.RLock()
	defer t.mu.RUnlock()
	onDisk := t.commandsOnDisk || !t.began.IsZero() && t.r != nil && t.r.bg.RanSince(t.began)
	return TurnChanges{Files: files, CommandsOnDisk: onDisk, Resumed: t.resumed}
}

// MarkResumed says that the turn goes on from one its core never finished.
// After Begin, which starts anew, and before the turn changes anything.
func (t *Turn) MarkResumed() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.resumed = true
	t.mu.Unlock()
	t.overlay.ResumeFiles()
}

// CommandOnDisk notes that something is about to run that may change any file
// of the workspace: a command, a hook, a check of a worker's work.
func (t *Turn) CommandOnDisk() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.commandsOnDisk = true
	t.mu.Unlock()
}
