// Package state — see aliases.go for shared chat types (internal/uimodel).
package state

import (
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/protocol/wire"
)

// Session is the TUI's picture of a chat. The conversation is the core's: the
// rows of the running turn come from the same recorder the core keeps them
// with (uimodel.TurnRecorder), those of a chat opened again from session.get.
// What is made here is the TUI's own rows among them — its notices, the diff
// under review — and what is folded and unfolded.
type Session struct {
	// Messages is the chat as it is drawn.
	Messages []Message

	// turn makes the rows of the running turn, Messages[turnAt : turnAt+turnLen];
	// nil when none runs.
	turn            *uimodel.TurnRecorder
	turnAt, turnLen int
	// turnRow is the turn's answer before it has said anything: when it began,
	// who answers.
	turnRow Message
	turnID  string // "" until the core has named the turn
	endedID string // the turn before, which may still have something to say
	stale   bool   // the recorder has rows Messages does not
}

// NewSession returns an empty chat.
func NewSession() *Session { return &Session{} }

// AppendMessage adds a row at the end of the chat.
func (s *Session) AppendMessage(m Message) {
	m.NormalizeSegments()
	s.Messages = append(s.Messages, m)
}

// AppendSystemNotice adds a line of the TUI's own at the end of the chat,
// unless it is there.
func (s *Session) AppendSystemNotice(kind SystemKind, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if n := len(s.Messages); n > 0 {
		prev := s.Messages[n-1]
		if prev.Role == RoleSystem && prev.SystemKind == kind && prev.Text == text {
			return
		}
	}
	s.AppendMessage(Message{Role: RoleSystem, SystemKind: kind, Text: text})
}

// BeginTurn opens the answer to what the chat ends with.
func (s *Session) BeginTurn(at time.Time, mode, model string) {
	s.EndTurn(at, nil, false)
	s.turnRow = Message{Role: RoleAssistant, Streaming: true, StartedAt: at, Mode: mode, Model: model}
	s.turnAt, s.turnLen = len(s.Messages), 0
	s.record("")
}

// record starts the turn's record, under the name the core gave it.
func (s *Session) record(id string) {
	s.turnID = id
	s.turn = uimodel.NewTurnRecorder(id, s.turnRow.StartedAt)
	s.turn.SetAgent(s.turnRow.Mode, s.turnRow.Model)
	s.stale = true
	s.Refresh()
}

// TurnStarted names the turn: its message is in the core's chat, and the
// answer will be. A turn stopped before it had a name may be heard of only now,
// so a second name is the right one.
func (s *Session) TurnStarted(id string) {
	if s.turn == nil || id == "" || id == s.turnID {
		return
	}
	for i := s.turnAt - 1; i >= 0; i-- {
		if m := &s.Messages[i]; m.Role == RoleUser {
			if m.TurnID == "" || m.TurnID == s.turnID {
				m.TurnID = id
			}
			break
		}
	}
	s.record(id)
}

// Answering reports whether a turn is running.
func (s *Session) Answering() bool { return s.turn != nil }

// SetTurnAgent says in which mode the turn goes on.
func (s *Session) SetTurnAgent(mode string) {
	if s.turn == nil {
		return
	}
	s.turnRow.Mode = mode
	s.turn.SetAgent(mode, s.turnRow.Model)
	s.stale = true
}

// Event takes one agent/event of the running turn. The rows follow with the
// next Refresh.
func (s *Session) Event(at time.Time, ev wire.AgentEvent) {
	if s.takes(ev.TurnID) && s.turn.Event(at, ev) {
		s.stale = true
	}
}

// ExecOutput takes what a command of the running turn printed.
func (s *Session) ExecOutput(at time.Time, chunk wire.ExecOutputChunk) {
	if s.takes(chunk.TurnID) && s.turn.ExecOutput(at, chunk) {
		s.stale = true
	}
}

// takes reports whether what turn id says is the running turn's: a stopped one
// goes on talking for a moment.
func (s *Session) takes(id string) bool {
	if s.turn == nil {
		return false
	}
	return id == "" || id == s.turnID || (s.turnID == "" && id != s.endedID)
}

// EndTurn ends the running turn: err is why it failed, cancelled that the
// person stopped it. It says false when the turn ran and left no answer.
func (s *Session) EndTurn(at time.Time, err error, cancelled bool) bool {
	if s.turn == nil {
		return true
	}
	s.turn.Finish(at, err, cancelled)
	s.stale = true
	s.turnRow.Streaming = false
	s.Refresh()
	said := s.turnLen > 0
	s.turn, s.endedID, s.turnID = nil, s.turnID, ""
	return said
}

// Refresh brings the running turn's rows up to date. Call it before drawing,
// not for every piece of a stream.
func (s *Session) Refresh() {
	if s.turn == nil || !s.stale {
		return
	}
	s.stale = false
	rows := s.turn.Rows()
	if n := len(rows); s.turnRow.Streaming && (n == 0 || !rows[n-1].Streaming) {
		rows = append(rows, s.turnRow)
	}
	shown := s.Messages[s.turnAt : s.turnAt+s.turnLen]
	for i := range rows {
		if i < len(shown) && shown[i].Role == rows[i].Role {
			rows[i].ToolsExpanded, rows[i].ReasoningExpanded = shown[i].ToolsExpanded, shown[i].ReasoningExpanded
		}
	}
	after := s.Messages[s.turnAt+s.turnLen:]
	all := make([]Message, 0, s.turnAt+len(rows)+len(after))
	s.Messages = append(append(append(all, s.Messages[:s.turnAt]...), rows...), after...)
	s.turnLen = len(rows)
}

// HasQuestion reports whether the person has said anything in the chat.
func (s *Session) HasQuestion() bool {
	for i := range s.Messages {
		if s.Messages[i].Role == RoleUser {
			return true
		}
	}
	return false
}

// FindToolBlock looks up a call of the running turn by its id.
func (s *Session) FindToolBlock(id string) (ToolBlock, bool) {
	s.Refresh()
	for i := s.turnAt + s.turnLen - 1; i >= s.turnAt && i < len(s.Messages); i-- {
		m := &s.Messages[i]
		if si, ti := m.FindToolBlockLoc(id); si >= 0 {
			return m.Segments[si].Tools[ti], true
		}
	}
	return ToolBlock{}, false
}

// AddDiffFiles appends a collapsible diff message.
func (s *Session) AddDiffFiles(files []DiffFile) {
	if len(files) == 0 {
		return
	}
	cp := append([]DiffFile(nil), files...)
	s.Messages = append(s.Messages, Message{Role: RoleDiff, DiffFiles: cp})
}

// ToggleLastDiff expands/collapses the most recent diff message.
func (s *Session) ToggleLastDiff() bool {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Role == RoleDiff && len(s.Messages[i].DiffFiles) > 0 {
			s.Messages[i].DiffExpanded = !s.Messages[i].DiffExpanded
			return true
		}
	}
	return false
}

// RemoveDiff removes the last diff message from history.
func (s *Session) RemoveDiff() {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Role == RoleDiff {
			s.Messages = append(s.Messages[:i], s.Messages[i+1:]...)
			if s.turn != nil && i < s.turnAt {
				s.turnAt--
			}
			return
		}
	}
}

// Clear removes all messages and forgets the running turn.
func (s *Session) Clear() {
	ended := s.endedID
	if s.turnID != "" {
		ended = s.turnID
	}
	*s = Session{endedID: ended}
}

// SetMessages makes msgs the chat. What a turn still says is not drawn in it.
func (s *Session) SetMessages(msgs []Message) {
	s.Clear()
	for _, m := range msgs {
		m.Streaming = false
		s.AppendMessage(m)
	}
}

// HasDiff reports whether there is a diff message in history.
func (s *Session) HasDiff() bool {
	for _, m := range s.Messages {
		if m.Role == RoleDiff {
			return true
		}
	}
	return false
}

// LastDiffIndex returns the index of the newest RoleDiff message, or -1.
func (s *Session) LastDiffIndex() int {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Role == RoleDiff && len(s.Messages[i].DiffFiles) > 0 {
			return i
		}
	}
	return -1
}

// LastDiffExpanded reports whether the newest diff message is expanded.
func (s *Session) LastDiffExpanded() bool {
	i := s.LastDiffIndex()
	if i < 0 {
		return false
	}
	return s.Messages[i].DiffExpanded
}

// ExpandLastDiff expands the newest diff message.
func (s *Session) ExpandLastDiff() { s.foldLastDiff(false) }

// FoldLastDiff leaves of the newest diff message its list of files.
func (s *Session) FoldLastDiff() { s.foldLastDiff(true) }

func (s *Session) foldLastDiff(folded bool) {
	if i := s.LastDiffIndex(); i >= 0 {
		s.Messages[i].DiffExpanded = !folded
	}
}

// DiffFileCount returns the number of files in the newest diff message.
func (s *Session) DiffFileCount() int {
	i := s.LastDiffIndex()
	if i < 0 {
		return 0
	}
	return len(s.Messages[i].DiffFiles)
}

// SetDiffFileReviewStatus updates review status for one file in the last diff.
func (s *Session) SetDiffFileReviewStatus(fileIdx int, status string) bool {
	i := s.LastDiffIndex()
	if i < 0 || fileIdx < 0 || fileIdx >= len(s.Messages[i].DiffFiles) {
		return false
	}
	s.Messages[i].DiffFiles[fileIdx].ReviewStatus = status
	return true
}

// PendingDiffReviewCount counts files not yet accepted or rejected.
func (s *Session) PendingDiffReviewCount() int {
	i := s.LastDiffIndex()
	if i < 0 {
		return 0
	}
	n := 0
	for _, df := range s.Messages[i].DiffFiles {
		if df.ReviewStatus != DiffReviewAccepted && df.ReviewStatus != DiffReviewRejected {
			n++
		}
	}
	return n
}

// AcceptAllDiffFiles marks every file in the last diff as accepted.
func (s *Session) AcceptAllDiffFiles() {
	i := s.LastDiffIndex()
	if i < 0 {
		return
	}
	for j := range s.Messages[i].DiffFiles {
		if s.Messages[i].DiffFiles[j].ReviewStatus != DiffReviewRejected {
			s.Messages[i].DiffFiles[j].ReviewStatus = DiffReviewAccepted
		}
	}
}
