package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/hooks"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// ── Session API ──────────────────────────────────────────────────────────────

// SessionStart creates or reopens a session and returns its canonical id.
func (c *Core) SessionStart(params SessionStartParams) (*SessionStartResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	id := strings.TrimSpace(params.SessionID)
	var s *coresession.Session
	var restored bool
	if id != "" {
		if !sessionfile.ValidID(id) {
			return nil, protocol.NewError(protocol.InvalidParams,
				"session_id may contain only letters, digits, '.', '_' and '-'", map[string]any{"session_id": id})
		}
		var err error
		s, err = c.sessions.LoadOrCreate(c.workspaceRoot, id)
		if err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": id})
		}
		s.Lock()
		restored = sessionLooksRestoredLocked(s)
		s.Unlock()
	} else {
		s = c.sessions.Create()
	}
	c.fireLifecycleHook(context.Background(), hooks.EventSessionStart, s.ID, map[string]any{
		"restored":       restored,
		"workspace_root": c.workspaceRoot,
	})
	c.housekeep()
	out := &SessionStartResult{SessionID: s.ID, Restored: restored}
	if restored {
		out.ResumableTurnID = c.resumableTurnOf(s.ID)
	}
	return out, nil
}

const (
	// housekeepEvery is the least time between two housekeeping passes.
	housekeepEvery = 10 * time.Minute
	// sessionIdleUnload is how long a session sits untouched in memory
	// before it is dropped to its snapshot.
	sessionIdleUnload = 30 * time.Minute
)

// housekeep bounds what a core holds and what the project keeps (DATA-11):
// idle sessions leave memory, and the snapshot store is pruned to
// retention.sessions / retention.session_max_age_days. It runs on
// session.start, at most every housekeepEvery; the sessions this core holds
// are never pruned, so a session just started is safe.
func (c *Core) housekeep() {
	c.houseMu.Lock()
	if time.Since(c.lastHouse) < housekeepEvery {
		c.houseMu.Unlock()
		return
	}
	c.lastHouse = time.Now()
	c.houseMu.Unlock()

	c.sessions.EvictIdle(sessionIdleUnload)
	keep, maxAge := config.DefaultRetentionSessions, time.Duration(0)
	if cfg := c.pinned().cfg; cfg != nil {
		keep = cfg.Retention.Sessions
		maxAge = time.Duration(cfg.Retention.SessionMaxAgeDays) * 24 * time.Hour
	}
	protect := map[string]bool{}
	for _, id := range c.sessions.IDs() {
		protect[id] = true
	}
	removed, err := sessionfile.Prune(c.workspaceRoot, keep, maxAge, protect)
	if err != nil {
		fmt.Fprintf(os.Stderr, "core: session retention: %v\n", err)
	} else if len(removed) > 0 {
		fmt.Fprintf(os.Stderr, "core: session retention removed %d old session(s)\n", len(removed))
	}
}

// sessionLooksRestoredLocked reports whether a loaded session carries any
// durable state worth a TUI SessionGet (history, UI, todos, or plan path).
// Caller must hold sess.Lock.
func sessionLooksRestoredLocked(s *coresession.Session) bool {
	if s == nil {
		return false
	}
	return len(s.History) > 0 || len(s.UIMessages()) > 0 || len(s.CopyTodos()) > 0 || s.PlanPath() != ""
}

type SessionGetResult struct {
	SessionID  string                  `json:"session_id"`
	Title      string                  `json:"title,omitempty"`
	Model      string                  `json:"model,omitempty"`
	UIMessages []sessionfile.UIMessage `json:"ui_messages"`
	Todos      []tools.TodoItem        `json:"todos,omitempty"`
	PlanPath   string                  `json:"plan_path,omitempty"`
	CostUSD    float64                 `json:"cost_usd,omitempty"`
	HistoryLen int                     `json:"history_len"`
	HasPending bool                    `json:"has_pending,omitempty"`
	// Pending is what HasPending names: the edits waiting for the user's word
	// and their diffs against the disk, in the shape of a pending_ops event,
	// so a reopened chat gets its review bar back.
	Pending  *wire.PendingOps `json:"pending,omitempty"`
	Restored bool             `json:"restored,omitempty"`
	// ExternalTurn is true while another core process (detached background
	// core) is still running a turn on this session. UIs should show a
	// neutral notice and poll session.get until it clears — the refreshed
	// history is picked up automatically.
	ExternalTurn bool `json:"external_turn,omitempty"`
	ExternalPID  int  `json:"external_pid,omitempty"`
	// Interrupted is true when a previous turn holder died mid-turn (stale
	// lock reclaimed). History is preserved up to the last persisted step.
	Interrupted bool `json:"interrupted,omitempty"`
	// RunningTurnID names the turn this core is running in the session: the
	// last rows of ui_messages are its answer so far, and its notifications
	// carry the same turn_id. An external turn is not this core's and has no
	// notifications here. (ProtocolVersion 27.)
	RunningTurnID string `json:"running_turn_id,omitempty"`
}

// SessionGet returns the unified v2 session view for TUI reopen.
func (c *Core) SessionGet(params SessionGetParams) (*SessionGetResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	// Pick up snapshots written by a detached background core since we
	// last loaded this session.
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)

	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}

	// Turn-lock state: is another process still finishing a turn here?
	externalTurn := false
	externalPID := 0
	interrupted := false
	if info, stale := coresession.CheckTurnLock(c.workspaceRoot, params.SessionID); info != nil {
		switch {
		case stale:
			// Holder died mid-turn. History is intact up to the last
			// persisted step (mid-turn snapshots); reclaim the lock.
			coresession.ClearStaleTurnLock(c.workspaceRoot, params.SessionID)
			interrupted = true
		case info.PID != os.Getpid():
			externalTurn = true
			externalPID = info.PID
		}
	}

	turn := sess.Turn(c.tools)
	pending := turn.PendingOps()
	var pendingView *wire.PendingOps
	if len(pending) > 0 {
		view, err := c.pendingView(context.Background(), turn, pending)
		if err != nil {
			// The flag still says that something waits.
			fmt.Fprintf(os.Stderr, "core: session %s: %v\n", sess.ID, err)
		} else {
			pendingView = &view
		}
	}

	sess.Lock()
	defer sess.Unlock()
	// Nobody runs a turn here: a call the chat still shows as running is one
	// whose core died with it.
	if !externalTurn && !sess.IsBusy() {
		sess.InterruptUnfinishedCalls()
	}
	ui := withToolArgs(sess.UIMessages(), sess.History)
	return &SessionGetResult{
		SessionID:    sess.ID,
		Title:        sess.Title(),
		Model:        sess.Model(),
		UIMessages:   ui,
		Todos:        sess.CopyTodos(),
		PlanPath:     sess.PlanPath(),
		CostUSD:      sess.CostUSD(),
		HistoryLen:   len(sess.History),
		HasPending:   len(pending) > 0,
		Pending:      pendingView,
		Restored:     sessionLooksRestoredLocked(sess),
		ExternalTurn: externalTurn,
		ExternalPID:  externalPID,
		Interrupted:  interrupted,

		RunningTurnID: sess.RunningTurn(),
	}, nil
}

// withToolArgs fills a tool block saved without its arguments from the
// call of the same id in the history. A Claude turn's argument deltas named
// no call until 2026-10 and both hosts dropped them, so its blocks were saved
// bare: a reopened chat showed every subagent as "agent · Task". ui is a copy
// of the session's messages; the blocks it changes are copied too.
func withToolArgs(ui []sessionfile.UIMessage, history []llm.Message) []sessionfile.UIMessage {
	args := map[string]string{}
	for _, m := range history {
		for _, tc := range m.ToolCalls {
			if raw := tc.Function.Arguments.Raw(); tc.ID != "" && len(raw) > 0 {
				args[tc.ID] = string(raw)
			}
		}
	}
	if len(args) == 0 {
		return ui
	}
	fill := func(blocks []sessionfile.UIToolBlock) []sessionfile.UIToolBlock {
		var out []sessionfile.UIToolBlock
		for i, b := range blocks {
			a, ok := args[b.ID]
			if !ok || b.ID == "" || b.ArgsRaw != "" || b.ArgsPreview != "" {
				continue
			}
			if out == nil {
				out = append([]sessionfile.UIToolBlock(nil), blocks...)
			}
			out[i].ArgsRaw = a
		}
		if out == nil {
			return blocks
		}
		return out
	}
	for i := range ui {
		ui[i].ToolBlocks = fill(ui[i].ToolBlocks)
		if len(ui[i].Segments) == 0 {
			continue
		}
		segs := append([]sessionfile.UISegment(nil), ui[i].Segments...)
		for j := range segs {
			segs[j].Tools = fill(segs[j].Tools)
		}
		ui[i].Segments = segs
	}
	return ui
}

type SessionListResult struct {
	Sessions []sessionfile.Meta `json:"sessions"`
}

// SessionList returns session picker metadata from on-disk v2 snapshots.
func (c *Core) SessionList(_ SessionListParams) (*SessionListResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	metas, err := sessionfile.ListMeta(c.workspaceRoot)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if metas == nil {
		metas = []sessionfile.Meta{}
	}
	return &SessionListResult{Sessions: metas}, nil
}

type SessionUISyncParams struct {
	SessionID  string                  `json:"session_id"`
	Title      string                  `json:"title,omitempty"`
	Model      string                  `json:"model,omitempty"`
	UIMessages []sessionfile.UIMessage `json:"ui_messages"`
	CostUSD    float64                 `json:"cost_usd,omitempty"`
}

// SessionUISync persists the TUI chat projection into the unified v2 snapshot.
func (c *Core) SessionUISync(params SessionUISyncParams) (*SessionUISyncResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Lock()
	if strings.TrimSpace(params.Title) != "" {
		sess.SetTitle(params.Title)
	}
	if strings.TrimSpace(params.Model) != "" {
		sess.SetModel(params.Model)
	}
	// The conversation is the core's: a client that sends its picture of it
	// adds its own rows and changes nothing else.
	if params.UIMessages != nil {
		sess.SetUIMessages(sessionfile.MergeClientRows(sess.UIMessages(), params.UIMessages))
	}
	// What the turns cost the core has counted itself; a client's number is for
	// a session it never saw spend.
	if params.CostUSD > 0 && sess.CostUSD() == 0 {
		sess.SetCostUSD(params.CostUSD)
	}
	sess.LastActivity = time.Now()
	snapErr := sess.Snapshot(c.workspaceRoot)
	sess.Unlock()
	if snapErr != nil {
		return nil, protocol.NewError(protocol.ExecFailed, snapErr.Error(), map[string]any{"session_id": params.SessionID})
	}
	return &SessionUISyncResult{SessionID: params.SessionID, Saved: true}, nil
}

type SessionHistoryResult struct {
	SessionID string        `json:"session_id"`
	Messages  []llm.Message `json:"messages"`
}

// SessionHistory returns the accumulated history for a session.
func (c *Core) SessionHistory(params SessionHistoryParams) (*SessionHistoryResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Lock()
	msgs := sess.CopyHistory()
	sess.Unlock()
	return &SessionHistoryResult{SessionID: params.SessionID, Messages: msgs}, nil
}

// sessionCloseWait is how long a deletion waits for the session's turn to stop.
// A cancelled model call or tool ends in moments; this is for one that does not
// heed its context.
var sessionCloseWait = 10 * time.Second

// SessionClose stops whatever is running on the session and removes it. It
// waits for the turn to end first: ending, a turn writes its history, and until
// then it holds the event log open. When the turn does not stop, or the files
// cannot be removed, the session stays as it was and the caller may retry.
func (c *Core) SessionClose(ctx context.Context, params SessionCloseParams) error {
	if c == nil {
		return protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	// A turn in another process cannot be stopped from here, and it writes the
	// session back when it ends.
	if held, stale := coresession.CheckTurnLock(c.workspaceRoot, params.SessionID); held != nil && !stale && held.PID != os.Getpid() {
		return sessionHeldError(params.SessionID, held.PID)
	}
	fail := func(err error) error {
		return protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess, sessErr := c.sessions.Get(params.SessionID)
	if sessErr == nil {
		if err := waitIdle(ctx, sess.BeginClose()); err != nil {
			return fail(keepSession(c.workspaceRoot, sess, err))
		}
	}

	// Disk first, and only drop in-memory state if it succeeded. The reverse
	// order removes the session from memory, discovers it cannot remove it
	// from disk, and the session the caller was told was deleted resurrects on
	// the next restart. Failing before anything is destroyed leaves the
	// session whole and the error truthful.
	if err := coresession.DeleteSnapshot(c.workspaceRoot, params.SessionID); err != nil {
		if sessErr == nil {
			err = keepSession(c.workspaceRoot, sess, err)
		}
		return fail(err)
	}

	if sessErr == nil {
		c.sessions.Delete(params.SessionID)
	}
	// Session memory (turn digests, session notes) is useless without the
	// session — deleting it here keeps .orchestra/memory/sessions/ from
	// accumulating orphan files. filepath.Base guards against path escape
	// via a crafted session_id.
	if sid := filepath.Base(strings.TrimSpace(params.SessionID)); sid != "" && sid != "." && sid != string(filepath.Separator) {
		memDir := filepath.Join(c.workspaceRoot, ".orchestra", "memory", "sessions")
		_ = os.Remove(filepath.Join(memDir, sid+".md"))
		_ = os.Remove(filepath.Join(memDir, sid+".turns.md"))
	}
	return nil
}

// waitIdle waits for the session's work to end.
func waitIdle(ctx context.Context, idle <-chan struct{}) error {
	timeout := time.NewTimer(sessionCloseWait)
	defer timeout.Stop()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timeout.C:
		return errors.New("the session's turn was told to stop and has not yet; try again in a moment")
	}
}

// keepSession takes a deletion back; the answer is why.
func keepSession(workspaceRoot string, sess *coresession.Session, why error) error {
	if err := sess.EndClose(workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s snapshot failed: %v\n", sess.ID, err)
	}
	return why
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	SessionApplyPendingParams   = wire.SessionApplyPendingParams
	SessionCancelParams         = wire.SessionCancelParams
	SessionCloseParams          = wire.SessionCloseParams
	SessionCompactParams        = wire.SessionCompactParams
	SessionCompactResult        = wire.SessionCompactResult
	SessionDiscardPendingParams = wire.SessionDiscardPendingParams
	SessionGetParams            = wire.SessionGetParams
	SessionHistoryParams        = wire.SessionHistoryParams
	SessionListParams           = wire.SessionListParams
	SessionStartParams          = wire.SessionStartParams
	SessionStartResult          = wire.SessionStartResult
	SessionUISyncResult         = wire.SessionUISyncResult
)
