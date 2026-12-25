package wire

// The session methods: session.start … session.close.

type SessionForkParams struct {
	SessionID      string `json:"session_id"`
	UIMessageIndex int    `json:"ui_message_index"` // exclusive; must point at role=user
}

type SessionForkResult struct {
	SessionID       string `json:"session_id"` // the new branch
	ParentID        string `json:"parent_id"`
	UIMessages      int    `json:"ui_messages"`
	HistoryMessages int    `json:"history_messages"`
}

type SessionRewindParams struct {
	SessionID      string `json:"session_id"`
	UIMessageIndex int    `json:"ui_message_index"` // inclusive; must point at role=user
}

type SessionRewindResult struct {
	SessionID       string `json:"session_id"`
	UIMessages      int    `json:"ui_messages"`
	HistoryMessages int    `json:"history_messages"`
}

type SessionStartParams struct {
	// SessionID optionally reopens an existing on-disk session (v2 snapshot).
	// When empty, core allocates a new sortable id.
	SessionID string `json:"session_id,omitempty"`
}

type SessionStartResult struct {
	SessionID string `json:"session_id"`
	Restored  bool   `json:"restored,omitempty"`
	// ResumableTurnID names the session's most recent turn its core did not
	// finish — a crash, a kill — which session.message{resume} continues.
	// Empty when there is none. (ProtocolVersion 25.)
	ResumableTurnID string `json:"resumable_turn_id,omitempty"`
}

type SessionGetParams struct {
	SessionID string `json:"session_id"`
}

type SessionUISyncResult struct {
	SessionID string `json:"session_id"`
	Saved     bool   `json:"saved"`
}

type SessionApplyPendingParams struct {
	SessionID string   `json:"session_id"`
	Backup    bool     `json:"backup,omitempty"`
	Paths     []string `json:"paths,omitempty"` // optional: apply only ops whose path matches one of these (workspace-relative)
}

type SessionDiscardPendingParams struct {
	SessionID string   `json:"session_id"`
	Paths     []string `json:"paths,omitempty"` // optional: discard only ops whose path matches one of these (workspace-relative)
}

type SessionHistoryParams struct {
	SessionID string `json:"session_id"`
}

// ModelChoice is a chat's own model, in the answer of session.get. An absent
// field follows the project's llm:. (ProtocolVersion 29.)
type ModelChoice struct {
	Provider        string `json:"provider,omitempty"`
	Model           string `json:"model,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

type SessionCompactParams struct {
	SessionID string `json:"session_id"`
	Query     string `json:"query,omitempty"` // optional goal hint for the summary
}

type SessionCompactResult struct {
	SessionID   string `json:"session_id"`
	BeforeMsgs  int    `json:"before_msgs"`
	AfterMsgs   int    `json:"after_msgs"`
	BeforeBytes int    `json:"before_bytes,omitempty"`
	AfterBytes  int    `json:"after_bytes,omitempty"`
}

type SessionCancelParams struct {
	SessionID string `json:"session_id"`
}

// SessionInterjectParams hands a message to the session's running turn: the
// model takes it at its next step instead of the turn being cancelled and
// started over. (ProtocolVersion 26.)
type SessionInterjectParams struct {
	SessionID string `json:"session_id"`
	Content   string `json:"content"`
}

// SessionInterjectResult says whether the running turn took the message.
// Accepted is false when no turn is running or the running one is past its
// last step: the client then sends the message as the next turn. ID comes
// back on the user_message event when the model receives the message.
type SessionInterjectResult struct {
	Accepted bool   `json:"accepted"`
	ID       string `json:"id,omitempty"`
}

type SessionCloseParams struct {
	SessionID string `json:"session_id"`
}

type SessionSearchParams struct {
	Query       string `json:"query"`
	Insensitive bool   `json:"insensitive,omitempty"`
	IncludeAll  bool   `json:"include_all,omitempty"`
	Limit       int    `json:"limit,omitempty"`
}

// SessionTrajectoryParams selects the session whose log to read.
type SessionTrajectoryParams struct {
	SessionID string `json:"session_id"`
	// TurnID, when set, asks for that turn's events only; an unknown one has
	// none. (ProtocolVersion 29.)
	TurnID string `json:"turn_id,omitempty"`
}
