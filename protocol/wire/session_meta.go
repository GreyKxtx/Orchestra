package wire

import "time"

// A row of the chat list, and what a person says about a chat.

// SessionMeta.Status: what the chat is doing.
const (
	SessionIdle = "idle"
	// SessionRunning: a turn or a compaction is at work on it, in this core or
	// in another process.
	SessionRunning = "running"
	// SessionWaiting: its turn waits for the person's answer to a question or a
	// permission request.
	SessionWaiting = "waiting"
	// SessionInterrupted: the core that ran its last turn died before the turn
	// ended. A turn that was stopped or failed is idle.
	SessionInterrupted = "interrupted"
)

// SessionMeta is a chat without its conversation.
type SessionMeta struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Model     string    `json:"model,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	MsgCount  int       `json:"msg_count"`
	// Pinned and Archived are the person's (session.set_meta); retention keeps
	// such a chat. (ProtocolVersion 29, as the fields below.)
	Pinned   bool `json:"pinned"`
	Archived bool `json:"archived"`
	// Status is one of idle, running, waiting, interrupted.
	Status string `json:"status"`
	// HasPending: edits of the chat wait to be accepted.
	HasPending bool `json:"has_pending"`
}

type SessionListParams struct{}

type SessionListResult struct {
	Sessions []SessionMeta `json:"sessions"`
}

// SessionSetMetaParams changes the fields it has and leaves the others. It
// may be sent while a turn runs. (ProtocolVersion 29.)
type SessionSetMetaParams struct {
	SessionID string  `json:"session_id"`
	Title     *string `json:"title,omitempty"`
	Pinned    *bool   `json:"pinned,omitempty"`
	Archived  *bool   `json:"archived,omitempty"`
}

type SessionSetMetaResult struct {
	Meta SessionMeta `json:"meta"`
}
