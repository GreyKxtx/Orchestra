package uimodel

import "time"

// ToolBlockStatus describes the lifecycle stage of a tool call.
type ToolBlockStatus string

const (
	ToolBlockRunning   ToolBlockStatus = "running"
	ToolBlockCompleted ToolBlockStatus = "completed"
	ToolBlockFailed    ToolBlockStatus = "failed"
	ToolBlockSkipped   ToolBlockStatus = "skipped"
)

// ToolBlock represents one tool call inside an assistant message.
type ToolBlock struct {
	ID          string
	Name        string
	ArgsPreview string
	ArgsRaw     string
	Status      ToolBlockStatus
	Result      string
	Diagnostics []ToolDiagnostic
	// Attachments are the pictures the call left in the project.
	Attachments []ToolAttachment
	Expanded    bool
	StartedAt   time.Time
	Duration    time.Duration

	// step is the turn's step that made the call, for a TurnRecorder: a
	// command's output names its step, not its call.
	step int
}

// ToolAttachment is a file a call left in the project.
type ToolAttachment struct {
	Path string `json:"path"`
	MIME string `json:"mime"`
}

// ToolDiagnostic is one LSP diagnostic attached to a write/edit tool result.
type ToolDiagnostic struct {
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col"`
	EndLine   int    `json:"end_line,omitempty"`
	EndCol    int    `json:"end_col,omitempty"`
	Severity  string `json:"severity"`
	Source    string `json:"source,omitempty"`
	Message   string `json:"message"`
}
