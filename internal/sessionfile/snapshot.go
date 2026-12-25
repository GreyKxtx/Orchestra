package sessionfile

import (
	"time"

	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/ops"
)

// TodoItem mirrors tools.TodoItem for disk schema without importing tools/.
type TodoItem struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Status  string `json:"status"`
}

// Snapshot is the canonical session file shape stored at
// .orchestra/sessions/<id>.json (v3: chronological ui_messages.segments).
type Snapshot struct {
	Version   int       `json:"version"`
	ID        string    `json:"id"`
	Title     string    `json:"title,omitempty"`
	Model     string    `json:"model,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Revision counts the saves of the file. With UpdatedAt it is the version's
	// Stamp, which is read without the conversation: both stay above History.
	// Additive: a version of Orchestra that does not know it drops it.
	Revision int64 `json:"revision,omitempty"`
	// Pinned, Archived and BacklogID, with Title, are the chat's Marks.
	// MarksRevision counts their changes: a save by a copy that is behind takes
	// the file's. BacklogID is a task of the project, "ORC-12". Above History too,
	// since every save reads them from the file.
	Pinned        bool          `json:"pinned,omitempty"`
	Archived      bool          `json:"archived,omitempty"`
	MarksRevision int64         `json:"marks_revision,omitempty"`
	BacklogID     string        `json:"backlog_id,omitempty"`
	History       []llm.Message `json:"history"`
	PendingOps    []ops.AnyOp   `json:"pending_ops,omitempty"`
	Todos         []TodoItem    `json:"todos,omitempty"`
	PlanPath      string        `json:"plan_path,omitempty"`
	UIMessages    []UIMessage   `json:"ui_messages"`
	// ModelChoice is the model the person chose for this chat, nil for a chat
	// on the project's. Model above is only what a client last showed.
	ModelChoice *ModelChoice `json:"model_choice,omitempty"`
	Profile     string       `json:"profile,omitempty"`
	ApplyOutput string       `json:"apply_output,omitempty"`
	CostUSD     float64      `json:"cost_usd,omitempty"` // session spend (paid providers)
	// MsgCount supports legacy list UIs; equals len(UIMessages) when unset.
	MsgCount int `json:"msg_count,omitempty"`
	// ParentID and ForkedFromIndex record where a forked session branched from.
	// Additive with omitempty on purpose: a field an older binary does not
	// know is simply ignored by json.Unmarshal, so adding one costs nothing.
	//
	// Note on the version guards in internal/core/session/persist.go: they are
	// unreachable. ParseSnapshot always routes through normalizeSnapshot, which
	// sets Version to this binary's own before returning, so a loaded snapshot
	// can never disagree with it. An earlier version of this comment described
	// those guards as a working safety net and discouraged schema changes on
	// that basis; they were removed rather than left looking load-bearing.
	ParentID        string `json:"parent_id,omitempty"`
	ForkedFromIndex int    `json:"forked_from_index,omitempty"`
	// TurnStarts[k] is the index into History at which the (k+1)-th user
	// turn's agent output begins. It exists because History and UIMessages
	// cannot be mapped onto each other any other way: the agent builds a
	// fresh `system + user + history` slice per request
	// (internal/agent/agent_step.go:52-68), so the user's prompt is never
	// appended to History, while the agent does inject synthetic role=user
	// messages mid-run (LSP hints, retries, image carriers). Counting user
	// messages in History therefore maps onto nothing the UI can see.
	//
	// For a session recorded from its first turn, TurnStarts[0] == 0. The
	// field is absent on sessions written before it existed, and fork refuses
	// rather than guess wherever it has no entry.
	//
	// The array is POSITIONAL and every writer must keep it that way: exactly
	// one slot per user turn, because that is how fork and rewind reach into
	// it (they count user messages in UIMessages). A turn whose History was
	// rewritten underneath it — /compact, or a turn interrupted after the
	// agent compacted mid-run — keeps its slot and carries TurnStartUnknown
	// rather than being removed; removing it would shift every later turn and
	// silently break the mapping for the rest of the session.
	//
	// Additive with omitempty for the same reason as ParentID above — the
	// schema stays at version 4. Sessions written by earlier builds carry
	// shorter, sentinel-free arrays and keep working: they refuse for the
	// turns they have no entry for.
	TurnStarts []int `json:"turn_starts,omitempty"`
}

// ModelChoice is a chat's own model. An empty field follows the project.
type ModelChoice struct {
	// Provider is the name the config knows it by. It is empty with a Model
	// only where the project's own llm: has no name.
	Provider        string `json:"provider,omitempty"`
	Model           string `json:"model,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	// OwnAddress: the config had an address of its own for the provider. Should
	// that go, the built-in address of the same name is another server.
	OwnAddress bool `json:"own_address,omitempty"`
	// Address stands for the address the choice was made for, or the one the
	// person has given the provider since (config.AddressMark).
	Address string `json:"address,omitempty"`
}

// Meta is list-picker metadata without loading full history/ui_messages.
type Meta struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Model     string    `json:"model,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	MsgCount  int       `json:"msg_count"`
	Pinned    bool      `json:"pinned,omitempty"`
	Archived  bool      `json:"archived,omitempty"`
	// BacklogID is the project's task the chat belongs to, "" for none.
	BacklogID string `json:"backlog_id,omitempty"`
	// HasPending: the file has edits that wait for the user.
	HasPending bool `json:"has_pending,omitempty"`
	// LastTurnID is the turn of the chat's last user message, "" when no core
	// recorded one with it.
	LastTurnID string `json:"-"`
}

func metaOf(snap *Snapshot) Meta {
	m := Meta{
		ID:         snap.ID,
		Title:      snap.Title,
		Model:      snap.Model,
		CreatedAt:  snap.CreatedAt,
		UpdatedAt:  snap.UpdatedAt,
		MsgCount:   snap.MsgCount,
		Pinned:     snap.Pinned,
		Archived:   snap.Archived,
		BacklogID:  snap.BacklogID,
		HasPending: len(snap.PendingOps) > 0,
	}
	for i := len(snap.UIMessages) - 1; i >= 0; i-- {
		if snap.UIMessages[i].Role == "user" {
			m.LastTurnID = snap.UIMessages[i].TurnID
			break
		}
	}
	return m
}
