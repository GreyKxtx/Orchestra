package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/agent"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// A session's pending edits are the files staged in its turn's overlay that
// the disk does not have (fs.Overlay.PendingOps). They wait for the user's
// word across messages, rewinds, restarts and failed turns; only
// session.apply_pending, session.discard_pending or a turn that writes the
// file itself settles one. The session keeps a copy of them for its snapshot,
// always taken from the overlay (Session.SyncPending).

// savePending records what is pending now in the session and its snapshot,
// when it changed.
func (c *Core) savePending(sess *coresession.Session) error {
	if c == nil || sess == nil {
		return nil
	}
	sess.Lock()
	defer sess.Unlock()
	if !sess.SyncPending() {
		return nil
	}
	return sess.Snapshot(c.workspaceRoot)
}

// keepPending is savePending for a turn, which goes on without it.
func (c *Core) keepPending(sess *coresession.Session) bool {
	err := c.savePending(sess)
	if err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s pending snapshot failed: %v\n", sess.ID, err)
	}
	return err == nil
}

// pendingView is pending as a client shows it: the ops, and each file's diff
// against the disk. The diff is taken against the disk as it is — an edit
// whose file changed since would otherwise fail the preview of every other —
// while the ops keep the version they were made against, which is what
// accepting them checks.
func (c *Core) pendingView(ctx context.Context, turn *tools.Turn, pending []ops.AnyOp) (wire.PendingOps, error) {
	view := wire.PendingOps{Ops: []map[string]any{}, Diff: []wire.FileDiff{}, TurnPaths: turn.TurnPaths()}
	if len(pending) == 0 {
		return view, nil
	}
	raw, err := json.Marshal(pending)
	if err != nil {
		return view, fmt.Errorf("pending ops: %w", err)
	}
	if err := json.Unmarshal(raw, &view.Ops); err != nil {
		return view, fmt.Errorf("pending ops: %w", err)
	}
	resp, err := c.tools.PreviewOps(ctx, pending)
	if err != nil {
		return view, fmt.Errorf("pending diff: %w", err)
	}
	for _, d := range resp.Diffs {
		view.Diff = append(view.Diff, wire.FileDiff{Path: d.Path, Before: d.Before, After: d.After})
	}
	return view, nil
}

// diskVersion is the hash of a workspace file as it is on disk.
func diskVersion(root, rel string) (hash string, exists bool) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", !os.IsNotExist(err)
	}
	return fsutil.ComputeSHA256(b), true
}

// changedUnder reports whether the file changed on disk since the pending
// edit was made: the edit cannot be accepted as it is.
func changedUnder(root string, op ops.AnyOp) bool {
	if op.WriteAtomic == nil {
		return false
	}
	hash, exists := diskVersion(root, op.WriteAtomic.Path)
	if op.WriteAtomic.Conditions.MustNotExist {
		return exists
	}
	return hash != op.WriteAtomic.Conditions.FileHash
}

// pendingNews keeps a client's review bar right through a turn. The agent
// reports what the turn itself staged, but the bar shows one list, and an
// event replaces it: an unapplied pending_ops goes out with everything that
// waits, the edits of earlier turns included. "Applied" takes the bar down,
// so what still waits is said again when the turn ends.
type pendingNews struct {
	c    *Core
	sess *coresession.Session
	turn *tools.Turn

	mu    sync.Mutex
	shown string // what the client's bar shows, as pendingKey has it
	said  bool   // an event of this turn put it there
}

func (c *Core) newPendingNews(sess *coresession.Session, turn *tools.Turn) *pendingNews {
	return &pendingNews{c: c, sess: sess, turn: turn, shown: pendingKey(turn.PendingOps())}
}

// observe records the session's pending edits at a pending_ops event and
// returns the event the client gets.
func (n *pendingNews) observe(ev agent.AgentEvent) agent.AgentEvent {
	n.c.keepPending(n.sess)
	var payload struct {
		Applied bool `json:"applied"`
	}
	if err := json.Unmarshal([]byte(ev.Stream.Content), &payload); err != nil {
		return ev
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if payload.Applied {
		n.shown, n.said = pendingKey(nil), true
		return ev
	}
	pending := n.turn.PendingOps()
	if whole, ok := n.event(pending); ok {
		ev.Stream.Content = whole
	}
	n.shown, n.said = pendingKey(pending), true
	return ev
}

// closing is the event that sets the client's bar right at the end of the
// turn, when what it shows is not what waits.
func (n *pendingNews) closing() (agent.AgentEvent, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	pending := n.turn.PendingOps()
	key := pendingKey(pending)
	if key == n.shown && (n.said || len(pending) == 0) {
		return agent.AgentEvent{}, false
	}
	content, ok := n.event(pending)
	if !ok {
		return agent.AgentEvent{}, false
	}
	n.shown, n.said = key, true
	return agent.AgentEvent{Stream: llm.StreamEvent{Kind: llm.StreamEventPendingOps, Content: content}}, true
}

func (n *pendingNews) event(pending []ops.AnyOp) (string, bool) {
	view, err := n.c.pendingView(context.Background(), n.turn, pending)
	if err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s: %v\n", n.sess.ID, err)
		return "", false
	}
	raw, err := json.Marshal(view)
	return string(raw), err == nil
}

// pendingKey names a set of pending edits by its files and their content.
func pendingKey(pending []ops.AnyOp) string {
	var b strings.Builder
	for _, op := range pending {
		if op.WriteAtomic != nil {
			b.WriteString(op.Path + "\x00" + fsutil.ComputeSHA256([]byte(op.WriteAtomic.Content)) + "\x00")
		}
	}
	return b.String()
}

// pendingNoteOpen begins the note of pendingEditsNote.
const pendingNoteOpen = "<pending_edits>\n"

// maxPendingListed bounds the files <pending_edits> names.
const maxPendingListed = 40

// pendingEditsNote tells the model, as the turn begins, which edits of the
// earlier turns still wait for the user: it sees their staged versions in
// every tool, and without a word it would take them for what is on disk, or
// make them again. Empty when nothing waits.
func (c *Core) pendingEditsNote(turn *tools.Turn, apply bool) string {
	pending := turn.PendingOps()
	if len(pending) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(pendingNoteOpen + "When this message was sent, these edits from earlier in the chat were waiting for the user to accept or discard them. They are staged, not on disk:\n")
	drifted := false
	for i, op := range pending {
		if i == maxPendingListed {
			fmt.Fprintf(&b, "- … and %d more\n", len(pending)-i)
			break
		}
		b.WriteString("- " + op.Path)
		if changedUnder(c.workspaceRoot, op) {
			drifted = true
			b.WriteString(" (changed on disk since the edit was made)")
		}
		b.WriteString("\n")
	}
	b.WriteString("read, grep, edit and write already show and build on the staged versions: do not make these edits again.\n")
	switch {
	case apply:
		b.WriteString("Commands see the disk, without these edits. This turn writes to disk only the files you change yourself: changing one of the files above writes it whole, the waiting edit included, and the others stay waiting.\n")
	case turn.CommandsInShadow():
		b.WriteString("Commands run on a copy of the project that includes them.\n")
	}
	if drifted {
		b.WriteString("An edit whose file changed on disk since cannot be accepted as it is, and changing the file further does not help: tell the user to discard it, then make it again on the new version.\n")
	}
	b.WriteString("</pending_edits>")
	return b.String()
}

type SessionApplyPendingResult struct {
	Applied       bool                      `json:"applied"`
	ApplyResponse *tools.FSApplyOpsResponse `json:"apply_response,omitempty"`
	RemainingOps  []ops.AnyOp               `json:"remaining_ops,omitempty"`
}

type SessionDiscardPendingResult struct {
	Discarded    bool        `json:"discarded"`
	RemainingOps []ops.AnyOp `json:"remaining_ops,omitempty"`
}

// openPending finds the session and what waits in it, for the two calls that
// settle pending edits. The caller holds runMu shared.
func (c *Core) openPending(sessionID string) (*coresession.Session, *tools.Turn, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	// A turn in another process has these edits in its own overlay, and writes
	// back whatever is decided about them here.
	if held := coresession.HeldElsewhere(c.workspaceRoot, sessionID); held != nil {
		return nil, nil, c.sessionError(sessionID, held)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, sessionID)
	if err != nil {
		return nil, nil, c.sessionError(sessionID, err)
	}
	return sess, sess.Turn(c.tools), nil
}

// SessionDiscardPending drops pending edits without writing to disk: all of
// them, or with Paths only those files, so a reviewer can throw away one bad
// edit without losing the good ones.
func (c *Core) SessionDiscardPending(ctx context.Context, params SessionDiscardPendingParams) (*SessionDiscardPendingResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	release, err := c.shareRun(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	sess, turn, err := c.openPending(params.SessionID)
	if err != nil {
		return nil, err
	}
	sess.LockSettling()
	defer sess.UnlockSettling()

	pending := turn.PendingOps()
	if len(pending) == 0 {
		return &SessionDiscardPendingResult{}, nil
	}
	chosen, err := selectPending(c.workspaceRoot, pending, params.Paths)
	if err != nil {
		return nil, err
	}
	left, err := c.settlePending(sess, func(turn *tools.Turn) {
		turn.DropStaged(stillStaged(turn, chosen))
	})
	if err != nil {
		return nil, err
	}
	return &SessionDiscardPendingResult{Discarded: true, RemainingOps: left}, nil
}

// SessionApplyPending writes pending edits to disk: all of them, or with
// Paths only those files. They are written together or not at all — one that
// was made against a version the disk no longer has refuses the call, and
// every edit stays pending.
func (c *Core) SessionApplyPending(ctx context.Context, params SessionApplyPendingParams) (*SessionApplyPendingResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	release, err := c.shareRun(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	sess, turn, err := c.openPending(params.SessionID)
	if err != nil {
		return nil, err
	}
	sess.LockSettling()
	defer sess.UnlockSettling()

	pending := turn.PendingOps()
	if len(pending) == 0 {
		return &SessionApplyPendingResult{Applied: false}, nil
	}
	chosen, err := selectPending(c.workspaceRoot, pending, params.Paths)
	if err != nil {
		return nil, err
	}
	resp, err := c.tools.FSApplyStagedOps(tools.WithTurn(ctx, turn), tools.FSApplyOpsRequest{
		Ops:    chosen,
		Backup: params.Backup,
	})
	if err != nil {
		return nil, c.acceptError(chosen, err)
	}
	left, err := c.settlePending(sess, func(turn *tools.Turn) {
		for _, op := range chosen {
			turn.Overlay().SettleWritten(op.Path, fsutil.ComputeSHA256([]byte(op.WriteAtomic.Content)))
		}
	})
	if err != nil {
		// The files are written, which is what was asked for. An edit the disk
		// has does not wait, whatever the chat's file says.
		fmt.Fprintf(os.Stderr, "core: session %s pending snapshot failed: %v\n", sess.ID, err)
	}
	return &SessionApplyPendingResult{Applied: true, ApplyResponse: resp, RemainingOps: left}, nil
}

// settlePending takes what the user settled off the pending edits, saves what
// is left and returns it. The chat reloads the review bar from the session
// file: cleared only in memory, the applied edits came back as pending — and
// could not be applied again, a created file being there now.
//
// settle is run again on the newer version when another core saved the chat
// meanwhile.
func (c *Core) settlePending(sess *coresession.Session, settle func(*tools.Turn)) ([]ops.AnyOp, error) {
	err := c.updateSession(sess.ID, func(now *coresession.Session) error {
		sess = now
		settle(now.Turn(c.tools))
		return c.savePending(now)
	})
	sess.Lock()
	defer sess.Unlock()
	return sess.CopyPending(), err
}

// stillStaged is the files of chosen the turn holds as they were chosen. A
// version made since is another edit, which nobody has decided about.
func stillStaged(turn *tools.Turn, chosen []ops.AnyOp) []string {
	now := make(map[string]string, len(chosen))
	for _, op := range turn.PendingOps() {
		now[op.Path] = op.WriteAtomic.Content
	}
	var out []string
	for _, op := range chosen {
		if content, ok := now[op.Path]; ok && content == op.WriteAtomic.Content {
			out = append(out, op.Path)
		}
	}
	return out
}

// settleApplied updates every session after ops.apply wrote to disk: a client
// that accepts edits that way (the TUI) leaves the session's own record of
// them behind.
func (c *Core) settleApplied() {
	for _, id := range c.sessions.IDs() {
		held, err := c.sessions.Get(id)
		if err != nil {
			continue
		}
		held.Lock()
		waits := held.HasPending()
		held.Unlock()
		if !waits {
			continue
		}
		err = c.sessions.Update(c.workspaceRoot, id, func(sess *coresession.Session) error {
			sess.Lock()
			// A running turn drops what is settled when it ends.
			busy := sess.IsBusy()
			sess.Unlock()
			if !busy {
				sess.Turn(c.tools).DropSettled()
			}
			return c.savePending(sess)
		})
		// The turn another process runs there takes stock when it ends.
		var active *coresession.TurnActiveError
		if err != nil && !errors.As(err, &active) {
			fmt.Fprintf(os.Stderr, "core: session %s pending snapshot failed: %v\n", id, err)
		}
	}
}

// acceptError says which files changed on disk since their edits were made.
// Accepting used to check the version it had just read, so it overwrote
// whatever the user had written in between.
func (c *Core) acceptError(chosen []ops.AnyOp, err error) error {
	pe, ok := protocol.AsError(err)
	if !ok {
		return protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if pe.Code != protocol.StaleContent && pe.Code != protocol.AlreadyExists {
		return pe
	}
	var changed []string
	for _, op := range chosen {
		if changedUnder(c.workspaceRoot, op) {
			changed = append(changed, op.Path)
		}
	}
	if len(changed) == 0 {
		return pe
	}
	return protocol.NewError(protocol.StaleContent,
		strings.Join(changed, ", ")+" changed on disk since this edit was made. Nothing was written and the edits still wait: discard this one and ask for it again to have it made on the new version.",
		map[string]any{"path": changed[0], "paths": changed})
}

func opPaths(in []ops.AnyOp) []string {
	out := make([]string, 0, len(in))
	for _, op := range in {
		out = append(out, op.Path)
	}
	return out
}

// selectPending is the pending edits paths names; all of them when paths is
// empty. Every path must name exactly one: a path that names none, or a bare
// name several files share, refuses the call before anything is settled.
// Comparing base names used to settle every index.html of the project when
// the user decided about one.
func selectPending(root string, pending []ops.AnyOp, paths []string) ([]ops.AnyOp, error) {
	if len(paths) == 0 {
		return pending, nil
	}
	chosen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		p, err := findPending(root, pending, raw)
		if err != nil {
			return nil, err
		}
		chosen[p] = true
	}
	out := make([]ops.AnyOp, 0, len(chosen))
	for _, op := range pending {
		if chosen[op.Path] {
			out = append(out, op)
		}
	}
	return out, nil
}

// findPending is the pending file raw names: a workspace-relative path, an
// absolute one inside the workspace, or the end of a path when only one
// pending file ends that way and raw is not itself a file of the workspace.
func findPending(root string, pending []ops.AnyOp, raw string) (string, error) {
	unknown := func() error {
		return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("%q is not among the pending edits", raw),
			map[string]any{"path": raw, "pending": opPaths(pending)})
	}
	if strings.TrimSpace(raw) == "" {
		return "", unknown()
	}
	rel := path.Clean(filepath.ToSlash(strings.TrimSpace(raw)))
	if filepath.IsAbs(strings.TrimSpace(raw)) {
		_, inside, err := toolpath.ResolveWorkspacePath(root, raw)
		if err != nil {
			return "", err
		}
		rel = inside
	}
	for _, op := range pending {
		if op.Path == rel {
			return op.Path, nil
		}
	}
	for _, op := range pending {
		if sameFileName(root, op.Path, rel) {
			return op.Path, nil
		}
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
		return "", unknown()
	}
	var ends []string
	for _, op := range pending {
		if strings.HasSuffix(foldPath(op.Path), "/"+foldPath(rel)) {
			ends = append(ends, op.Path)
		}
	}
	switch len(ends) {
	case 0:
		return "", unknown()
	case 1:
		return ends[0], nil
	}
	return "", protocol.NewError(protocol.InvalidParams,
		fmt.Sprintf("%q could be any of %s: give the path from the workspace root", raw, strings.Join(ends, ", ")),
		map[string]any{"path": raw, "candidates": ends})
}

// sameFileName reports whether two workspace paths that differ only in case
// are one file here: always on Windows, elsewhere when the disk says so.
func sameFileName(root, a, b string) bool {
	if !strings.EqualFold(a, b) {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	x, errX := os.Stat(filepath.Join(root, filepath.FromSlash(a)))
	y, errY := os.Stat(filepath.Join(root, filepath.FromSlash(b)))
	return errX == nil && errY == nil && os.SameFile(x, y)
}

func foldPath(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}
