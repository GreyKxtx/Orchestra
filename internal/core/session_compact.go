package core

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/agent"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
)

// SessionCompact forces ModeCompaction on the session LLM history and persists
// the sticky checkpoint (UIMessages untouched). It rewrites the history, so for
// as long as it runs the session is busy, as with a turn: a message is refused,
// session.cancel stops it, and a cancelled or failed compaction leaves the
// history as it was.
func (c *Core) SessionCompact(ctx context.Context, params SessionCompactParams) (*SessionCompactResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	releaseTurnLock, err := c.claimSession(params.SessionID)
	if err != nil {
		return nil, err
	}
	defer releaseTurnLock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sess.Lock()
	if sess.IsBusy() {
		sess.Unlock()
		return nil, protocol.NewError(protocol.ExecFailed, "session is busy", map[string]any{"session_id": params.SessionID})
	}
	sess.SetCancel(cancel)
	hist := sess.CopyHistory()
	sess.Unlock()
	defer func() {
		sess.Lock()
		sess.ClearCancel()
		sess.Unlock()
	}()
	if len(hist) == 0 {
		return &SessionCompactResult{SessionID: params.SessionID}, nil
	}
	leave, err := c.enterTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	c = c.pinned()

	compacted, err := c.compactHistory(ctx, params.Query, hist)
	if err != nil {
		return nil, err
	}
	if err := saveCompacted(c.workspaceRoot, sess, compacted); err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "the compacted history was not saved: "+err.Error(), map[string]any{"session_id": params.SessionID})
	}
	return &SessionCompactResult{
		SessionID:  params.SessionID,
		BeforeMsgs: len(hist),
		AfterMsgs:  len(compacted),
	}, nil
}

// compactHistory has the compaction agent summarise hist.
func (c *Core) compactHistory(ctx context.Context, goal string, hist []llm.Message) ([]llm.Message, error) {
	launch, err := c.prepareAgentLaunch(ctx, agentLaunchSpec{
		Mode:   string(agent.ModeBuild),
		Apply:  false,
		Backup: true,
		Debug:  c.debug,
	})
	if err != nil {
		return nil, err
	}
	defer launch.Close()
	ag, err := agent.New(launch.Custom.llmClient, c.validator, c.tools, launch.Opts)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if goal = strings.TrimSpace(goal); goal == "" {
		goal = "Summarize the session so far"
	}
	compacted, err := ag.CompactNow(launch.RunContext(ctx), goal, hist)
	if err == nil {
		// Cancelled as the answer came: what the user asked for last wins.
		err = ctx.Err()
	}
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return compacted, nil
}

// saveCompacted installs the compacted history and writes it. A history that
// could not be written is not installed either: reported as compacted, it would
// come back whole with the next start of the core.
func saveCompacted(workspaceRoot string, sess *coresession.Session, compacted []llm.Message) error {
	sess.Lock()
	defer sess.Unlock()
	hist, starts := sess.CopyHistory(), sess.TurnStarts()
	applyCompactedHistory(sess, compacted)
	if err := sess.Snapshot(workspaceRoot); err != nil {
		sess.ReplaceHistory(hist)
		sess.SetTurnStarts(starts)
		return err
	}
	return nil
}

// applyCompactedHistory installs a compacted history and marks every recorded
// turn boundary unknown.
//
// Compaction rewrites history wholesale — internal/agent/compact.go replaces
// the array with a summary plus a verbatim tail — so every index recorded
// before it points into an array that no longer exists. Keeping them would
// make fork and rewind cut at a position that means nothing; marking them
// makes fork refuse honestly and rewind fall back to its pre-boundary
// behaviour.
//
// Marked rather than cleared, because TurnStarts is positional: entry k
// describes user turn k+1 and is reached by counting user messages in the UI
// projection, which /compact does not touch. Clearing left the array
// permanently shorter than that count, so every turn AFTER the compaction
// failed to resolve too and the session lost forking for good. The slots stay,
// the turns the compaction ran under refuse by name, and the next turn appends
// a real boundary that resolves. See sessionfile.TurnStartUnknown.
func applyCompactedHistory(sess *coresession.Session, compacted []llm.Message) {
	if sess == nil {
		return
	}
	sess.ReplaceHistory(compacted)
	sess.SetTurnStarts(sessionfile.MarkTurnStartsUnknown(sess.TurnStarts()))
}
