package core

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/checkpoint"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/trajectory"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// The list of chats: what each is doing, and what the person says about it.

// SessionList returns the project's chats without their conversations, the one
// last changed first.
func (c *Core) SessionList(_ SessionListParams) (*SessionListResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	metas, err := sessionfile.ListMeta(c.workspaceRoot)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	out := &SessionListResult{Sessions: make([]wire.SessionMeta, 0, len(metas))}
	for _, m := range metas {
		out.Sessions = append(out.Sessions, c.sessionRow(m))
	}
	return out, nil
}

// SessionSetMeta names, pins or archives a chat. It works while a turn runs,
// in this core or in another: see Session.ChangeMarks.
func (c *Core) SessionSetMeta(params SessionSetMetaParams) (*SessionSetMetaResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	id := strings.TrimSpace(params.SessionID)
	if !sessionfile.ValidID(id) {
		return nil, protocol.NewError(protocol.InvalidParams, "session_id is not a session's id", map[string]any{"session_id": id})
	}
	var title string
	if params.Title != nil {
		if title = strings.TrimSpace(*params.Title); title == "" {
			return nil, protocol.NewError(protocol.InvalidParams, "title is empty", map[string]any{"session_id": id})
		}
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, id)
	if err != nil {
		return nil, c.sessionError(id, err)
	}
	sess.Lock()
	meta, err := sess.ChangeMarks(c.workspaceRoot, func(m *sessionfile.Marks) {
		if params.Title != nil {
			m.Title = title
		}
		if params.Pinned != nil {
			m.Pinned = *params.Pinned
		}
		if params.Archived != nil {
			m.Archived = *params.Archived
		}
	})
	sess.Unlock()
	if err != nil {
		return nil, c.sessionError(id, err)
	}
	return &SessionSetMetaResult{Meta: c.sessionRow(meta)}, nil
}

// sessionRow is m as a client gets it. m was read before the session is asked
// what it is doing, so a turn that ended in between has said on disk that it
// did.
func (c *Core) sessionRow(m sessionfile.Meta) wire.SessionMeta {
	if sess, err := c.sessions.Get(m.ID); err == nil {
		sess.Lock()
		working := sess.IsWorking()
		sess.Unlock()
		switch {
		case working && sess.IsAsking():
			return rowOf(m, wire.SessionWaiting)
		case working:
			return rowOf(m, wire.SessionRunning)
		}
	}
	return rowOf(m, statusOnDisk(c.workspaceRoot, m))
}

// EachSessionOnDisk calls fn with the row of every chat of a project that has
// no core here, the one written last first, until ctx is done. What a chat is
// doing comes from what other processes left on disk, which does not say
// whether a turn waits for the person: such a turn is running.
func EachSessionOnDisk(ctx context.Context, workspaceRoot string, fn func(wire.SessionMeta)) error {
	return sessionfile.EachMeta(ctx, workspaceRoot, func(m sessionfile.Meta) {
		fn(rowOf(m, statusOnDisk(workspaceRoot, m)))
	})
}

func rowOf(m sessionfile.Meta, status string) wire.SessionMeta {
	return wire.SessionMeta{
		ID:         m.ID,
		Title:      m.Title,
		Model:      m.Model,
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
		MsgCount:   m.MsgCount,
		Pinned:     m.Pinned,
		Archived:   m.Archived,
		Status:     status,
		HasPending: m.HasPending,
	}
}

// statusOnDisk is what the files say about a chat this core has no turn in.
func statusOnDisk(workspaceRoot string, m sessionfile.Meta) string {
	if lock, stale := coresession.CheckTurnLock(workspaceRoot, m.ID); lock != nil && !stale {
		return wire.SessionRunning
	}
	if turnUnfinished(workspaceRoot, m) {
		return wire.SessionInterrupted
	}
	return wire.SessionIdle
}

// turnUnfinished reports whether the turn of the chat's last message, which
// nobody is running, never ended. Only the last one counts: the person who
// sent another message, or rewound the chat, went on without it.
//
// A turn that ends, however it does — stopped and failed ones too — marks its
// checkpoint and writes its end to the event log; one whose core was killed
// does neither. The checkpoint comes with the first step and the oldest are
// removed, so for a turn without one the log alone says. The turn lock is no
// evidence: a compaction takes it as well, and session.get clears a dead one.
func turnUnfinished(workspaceRoot string, m sessionfile.Meta) bool {
	if m.LastTurnID == "" {
		return false
	}
	cp, err := checkpoint.LoadHead(workspaceRoot, m.LastTurnID)
	// A branch has its parent's turns, and nothing of its own to finish.
	known := err == nil && sessionOf(cp) == m.ID
	if known && cp.Status != checkpoint.StatusRunning {
		return false
	}
	last, ended, err := trajectory.LastTurn(workspaceRoot, m.ID)
	if err == nil && last == m.LastTurnID {
		return !ended
	}
	return known
}

// countedAsker and countedRequester have the session know that its turn waits
// for the person, whoever the client is. Waiting for another chat's dialog to
// close is waiting for the person too.
type countedAsker struct {
	tools.QuestionAsker
	sess *coresession.Session
}

func (a countedAsker) Ask(ctx context.Context, questions []tools.QuestionItem) ([]string, error) {
	defer a.sess.BeginAsk()()
	return a.QuestionAsker.Ask(ctx, questions)
}

type countedRequester struct {
	PermissionRequester
	sess *coresession.Session
}

func (r countedRequester) RequestPermission(ctx context.Context, req PermissionRequest) (PermissionResponse, error) {
	defer r.sess.BeginAsk()()
	return r.PermissionRequester.RequestPermission(ctx, req)
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	SessionListParams    = wire.SessionListParams
	SessionListResult    = wire.SessionListResult
	SessionSetMetaParams = wire.SessionSetMetaParams
	SessionSetMetaResult = wire.SessionSetMetaResult
)
