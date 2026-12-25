package session

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/ops"
)

// Session holds a persistent multi-turn conversation for one user.
type Session struct {
	ID           string
	History      []llm.Message
	CreatedAt    time.Time
	LastActivity time.Time

	mu         sync.Mutex
	cancelFn   context.CancelFunc // non-nil while a turn or a compaction is running
	idle       chan struct{}      // closed when it ends
	turnID     string             // the running turn's, "" between turns and while a compaction runs
	closing    bool               // the session is being deleted: nothing begins, nothing is saved
	pendingOps []ops.AnyOp        // edits waiting for the user: what the turn's overlay holds and the disk does not
	restage    bool               // pendingOps were set from outside the overlay, which Turn rebuilds from them
	todos      []tools.TodoItem   // model's working checklist, persisted across turns
	planPath   string             // per-session plan markdown path (relative)

	// UI projection (v2 unified session schema).
	marks      sessionfile.Marks // title, pinned, archived, task
	model      string
	choice     sessionfile.ModelChoice // the chat's own model
	uiMessages []sessionfile.UIMessage
	// turnRows is the running turn's part of uiMessages, while it is recorded:
	// what the turn has said when that changed since the last call. Whatever
	// reads uiMessages, or changes some of them, calls takeTurnRows first.
	turnRows    func() (rows []sessionfile.UIMessage, changed bool)
	turnRowsOf  string // the turn's id
	turnRowSkip int    // its rows from before it was resumed
	profile     string
	applyOutput string
	costUSD     float64

	// turnStarts[k] is the index into History at which the (k+1)-th user
	// turn's agent output begins — the only link between the UI projection
	// and the LLM history, since the user's prompt is never appended to
	// History. Appended by SessionMessage when a turn *starts*, truncated by
	// rewind, and marked sessionfile.TurnStartUnknown — never removed — when
	// a rewrite invalidates it. See sessionfile.Snapshot.TurnStarts.
	turnStarts []int

	// Fork lineage, carried so a branch's own saves do not drop it.
	parentID        string
	forkedFromIndex int

	// asking counts the questions to the person that the session's turn waits on.
	asking atomic.Int32

	// switched are the fallbacks that answered in the last turn, by the provider
	// each stands in for. Not under mu: a turn that ends does not wait for it.
	switched atomic.Pointer[map[string]string]
	// heldTold: the chat was told that a helper is not asked for want of trust.
	heldTold atomic.Bool

	// turn is the session's own turn state — its staging overlay and flags
	// — made on first use by Turn. Every session used to stage into the
	// core's one overlay (ARCH-5).
	turn *tools.Turn

	// settling serialises session.apply_pending and session.discard_pending:
	// two at once would both take the same edit.
	settling sync.Mutex

	// interjections is the running turn's buffer of messages the user sent
	// while it worked (session.interject); nil between turns.
	interjections *Interjections

	// synced is the version of the snapshot this in-memory state was last one
	// with: read from it or written to it. A file with another stamp was
	// written by another core process.
	synced sessionfile.Stamp
	// refused: the last Snapshot was, and what it was to keep must not come in
	// with a later one. The next look at the session reads it from disk.
	refused bool
	// heldBack: a turn had something to save while the session was closing.
	heldBack bool
	// pendingUnsaved: pendingOps changed and no snapshot has them yet.
	pendingUnsaved bool
	// used is when somebody last asked the manager for the session. LastActivity
	// is the chat's: that of one just opened can be months ago.
	used time.Time
}

// New creates a new session with a sortable TUI-compatible ID.
func New() *Session {
	return NewWithID(sessionfile.NewID())
}

// NewWithID creates a session with the given canonical id.
func NewWithID(id string) *Session {
	now := time.Now()
	return &Session{
		ID:           strings.TrimSpace(id),
		History:      make([]llm.Message, 0, 16),
		CreatedAt:    now,
		LastActivity: now,
		uiMessages:   make([]sessionfile.UIMessage, 0, 8),
	}
}

// Lock acquires the session mutex. Must be paired with Unlock.
func (s *Session) Lock() { s.mu.Lock() }

// Unlock releases the session mutex.
func (s *Session) Unlock() { s.mu.Unlock() }

// IsBusy reports whether a turn or a compaction is at work on the session, or
// it is being deleted. Must be called with lock held.
func (s *Session) IsBusy() bool { return s.cancelFn != nil || s.closing }

// SetCancel makes the session busy: fn is what Cancel calls. Must be called
// with lock held.
func (s *Session) SetCancel(fn context.CancelFunc) {
	s.cancelFn = fn
	s.idle = make(chan struct{})
}

// IsWorking reports whether a turn or a compaction is at work on the session.
// Must be called with lock held.
func (s *Session) IsWorking() bool { return s.cancelFn != nil }

// BeginAsk says that the session's turn waits for the person from now until
// answered is called. The lock is not needed.
func (s *Session) BeginAsk() (answered func()) {
	s.asking.Add(1)
	return func() { s.asking.Add(-1) }
}

// IsAsking reports whether the session's turn waits for the person.
func (s *Session) IsAsking() bool { return s.asking.Load() > 0 }

// SetRunningTurn names the turn SetCancel made the session busy with. Must be
// called with lock held.
func (s *Session) SetRunningTurn(id string) { s.turnID = id }

// RunningTurn is the id of the turn this process runs in the session, "" when
// there is none. Must be called with lock held.
func (s *Session) RunningTurn() string { return s.turnID }

// ClearCancel ends what SetCancel began. Must be called with lock held.
func (s *Session) ClearCancel() {
	s.cancelFn = nil
	s.turnID = ""
	if s.idle != nil {
		close(s.idle)
		s.idle = nil
	}
}

// BeginClose starts the session's deletion: the work under way is told to
// stop, no other begins, and nothing is written to the snapshot any more — a
// turn that ends after its chat was deleted used to write it back. The channel
// closes when the session is idle. EndClose takes it back.
func (s *Session) BeginClose() (idle <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closing = true
	if s.cancelFn == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	s.cancelFn()
	return s.idle
}

// EndClose gives up a deletion that could not be carried out. What was kept
// from the snapshot meanwhile is written now: a turn's answer in any case, a
// change of another kind if nobody else wrote the chat since.
func (s *Session) EndClose(workspaceRoot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closing = false
	answer := s.heldBack
	s.heldBack = false
	err := s.save(workspaceRoot, answer || s.cancelFn != nil)
	if s.refused {
		return nil
	}
	return err
}

// Cancel cancels the currently running turn (no-op if idle).
// Keeps cancelFn non-nil until ClearCancel so IsBusy stays true while the
// turn is still unwinding (and still holding core.runMu). Clearing it here
// let a second session.message pass the busy check and deadlock on runMu.
func (s *Session) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelFn != nil {
		s.cancelFn()
	}
}

// AppendHistory appends messages and updates LastActivity. Must be called with lock held.
func (s *Session) AppendHistory(msgs []llm.Message) {
	s.History = append(s.History, msgs...)
	s.LastActivity = time.Now()
}

// ReplaceHistory replaces the full LLM history (e.g. after compaction rewrite).
// Must be called with lock held. UIMessages are intentionally untouched.
func (s *Session) ReplaceHistory(msgs []llm.Message) {
	if msgs == nil {
		s.History = make([]llm.Message, 0, 16)
	} else {
		out := make([]llm.Message, len(msgs))
		copy(out, msgs)
		s.History = out
	}
	s.LastActivity = time.Now()
}

// CopyHistory returns a shallow copy of the current history. Must be called with lock held.
func (s *Session) CopyHistory() []llm.Message {
	out := make([]llm.Message, len(s.History))
	copy(out, s.History)
	return out
}

// SetPending replaces the pending edits from outside the session's turn: the
// next Turn rebuilds the overlay from them. Must be called with lock held.
func (s *Session) SetPending(pending []ops.AnyOp) {
	s.pendingOps = pending
	s.restage = true
}

// SyncPending makes the pending edits what the turn's overlay says they are.
// The overlay is the one record of them while the session has a turn: an
// event or a result describes the moment it was made, and storing one could
// bring back an edit the user settled since. Reports whether there is
// anything to save: a change now, or one no snapshot has yet. Must be called
// with lock held.
func (s *Session) SyncPending() bool {
	if s.turn == nil || s.restage {
		return false
	}
	now := s.turn.PendingOps()
	if !samePending(s.pendingOps, now) {
		s.pendingUnsaved = true
	}
	s.pendingOps = now
	return s.pendingUnsaved
}

// samePending reports whether a and b would write the same files the same
// way. Both are sorted by path once they come from an overlay.
func samePending(a, b []ops.AnyOp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i].WriteAtomic, b[i].WriteAtomic
		if x == nil || y == nil || x.Path != y.Path || x.Content != y.Content || x.Conditions != y.Conditions {
			return false
		}
	}
	return true
}

// LockSettling is held while the user's word on pending edits is carried out.
func (s *Session) LockSettling() { s.settling.Lock() }

// UnlockSettling is the counterpart of LockSettling.
func (s *Session) UnlockSettling() { s.settling.Unlock() }

// CopyPending returns a shallow copy of pending ops without clearing. Must be called with lock held.
func (s *Session) CopyPending() []ops.AnyOp {
	if len(s.pendingOps) == 0 {
		return nil
	}
	out := make([]ops.AnyOp, len(s.pendingOps))
	copy(out, s.pendingOps)
	return out
}

// HasPending reports whether there are pending ops. Must be called with lock held.
func (s *Session) HasPending() bool {
	return len(s.pendingOps) > 0
}

// CopyTodos returns a shallow copy of the current todo list. Must be called with lock held.
func (s *Session) CopyTodos() []tools.TodoItem {
	if len(s.todos) == 0 {
		return nil
	}
	out := make([]tools.TodoItem, len(s.todos))
	copy(out, s.todos)
	return out
}

// SetTodos replaces the todo list. Must be called with lock held.
func (s *Session) SetTodos(items []tools.TodoItem) {
	s.todos = items
}

// PlanPath returns the session plan file path (relative). Empty until first plan-mode turn.
func (s *Session) PlanPath() string {
	return s.planPath
}

// SetPlanPath stores the canonical plan markdown path for this session.
func (s *Session) SetPlanPath(path string) {
	s.planPath = strings.TrimSpace(path)
}

// Title returns the persisted chat title (UI projection).
func (s *Session) Title() string { return s.marks.Title }

// SetTitle names a chat that has no name yet, after its first message. What a
// person says goes through ChangeMarks. Must be called with lock held.
func (s *Session) SetTitle(title string) { s.marks.Title = strings.TrimSpace(title) }

// BacklogID is the project's task the chat belongs to, "" for none. The person
// sets it through ChangeMarks.
func (s *Session) BacklogID() string { return s.marks.BacklogID }

// Model returns the last-used model name for this session.
func (s *Session) Model() string { return s.model }

// SetModel updates the model field.
func (s *Session) SetModel(model string) { s.model = strings.TrimSpace(model) }

// ModelChoice is the model the person chose for this chat; the zero one follows
// the project's. Must be called with lock held.
func (s *Session) ModelChoice() sessionfile.ModelChoice { return s.choice }

// SetModelChoice replaces it. Must be called with lock held.
func (s *Session) SetModelChoice(c sessionfile.ModelChoice) { s.choice = c }

// Switched is the provider that answered in the chat's last turn in the place of
// from, "" when from did. The chat was told of it.
func (s *Session) Switched(from string) string {
	if by := s.switched.Load(); by != nil {
		return (*by)[from]
	}
	return ""
}

// SetSwitched replaces them all, at the end of a turn. by is the session's from
// then on.
func (s *Session) SetSwitched(by map[string]string) { s.switched.Store(&by) }

// FirstHeld reports, once, that the chat is to be told that a helper is not
// asked for want of trust.
func (s *Session) FirstHeld() bool { return s.heldTold.CompareAndSwap(false, true) }

// UIMessages returns a copy of the UI chat projection, a running turn's answer
// so far included. Must be called with lock held.
func (s *Session) UIMessages() []sessionfile.UIMessage {
	s.takeTurnRows()
	if len(s.uiMessages) == 0 {
		return nil
	}
	out := make([]sessionfile.UIMessage, len(s.uiMessages))
	copy(out, s.uiMessages)
	return out
}

// AppendUIMessage appends one UI projection message.
func (s *Session) AppendUIMessage(msg sessionfile.UIMessage) {
	s.takeTurnRows()
	s.uiMessages = append(s.uiMessages, msg)
}

// SetUIMessages replaces the UI chat projection. What a running turn has said
// since msgs were read is not taken here: it goes over them at the next look.
func (s *Session) SetUIMessages(msgs []sessionfile.UIMessage) {
	if len(msgs) == 0 {
		s.uiMessages = nil
		return
	}
	s.uiMessages = append([]sessionfile.UIMessage(nil), msgs...)
}

// FollowTurn has the chat show the running turn: rows is asked for what the turn
// has said whenever the chat is looked at, and says whether that changed since.
// It is called with the session locked, so it must not lock it. Must be called
// with lock held, the message that began the turn being in place.
func (s *Session) FollowTurn(turnID string, rows func() ([]sessionfile.UIMessage, bool)) {
	s.turnRows, s.turnRowsOf = rows, turnID
	s.turnRowSkip = 0
	for _, m := range s.uiMessages {
		if m.TurnID == turnID && m.Role != "user" {
			s.turnRowSkip++
		}
	}
}

// UnfollowTurn ends what FollowTurn began; what the turn has said stays. Must be
// called with lock held.
func (s *Session) UnfollowTurn() {
	s.takeTurnRows()
	s.turnRows, s.turnRowsOf, s.turnRowSkip = nil, "", 0
}

func (s *Session) takeTurnRows() {
	if s.turnRows == nil {
		return
	}
	if rows, changed := s.turnRows(); changed {
		s.setTurnRows(s.turnRowsOf, s.turnRowSkip, rows)
	}
}

// setTurnRows makes rows what the chat shows after the message that began the
// turn. The turn's first skip rows stay — a resumed turn's, from before — and
// so does every row between them that is not the turn's, a client's notice. New
// rows join at the end.
func (s *Session) setTurnRows(turnID string, skip int, rows []sessionfile.UIMessage) {
	kept := s.uiMessages[:0]
	k := -skip
	for _, m := range s.uiMessages {
		if m.TurnID != turnID || m.Role == "user" {
			kept = append(kept, m)
			continue
		}
		switch {
		case k < 0:
			kept = append(kept, m)
		case k < len(rows):
			// What the person unfolded meanwhile stays unfolded.
			kept = append(kept, sessionfile.KeepView(rows[k], m))
		}
		k++
	}
	if k = max(k, 0); k < len(rows) {
		kept = append(kept, rows[k:]...)
	}
	s.uiMessages = kept
}

// InterruptUnfinishedCalls marks the calls still running in the chat's rows:
// nobody is at work on them any more. Must be called with lock held, by one
// who knows that no turn holds the session, here or in another process.
func (s *Session) InterruptUnfinishedCalls() bool {
	s.takeTurnRows()
	changed := false
	for i, m := range s.uiMessages {
		if m.Role == "assistant" {
			var did bool
			if s.uiMessages[i], did = uimodel.InterruptCalls(m); did {
				changed = true
			}
		}
	}
	return changed
}

// TurnStarts returns a copy of the recorded turn boundaries: entry k is the
// History index at which the (k+1)-th user turn's agent output begins.
// Must be called with lock held when read alongside History.
func (s *Session) TurnStarts() []int {
	if len(s.turnStarts) == 0 {
		return nil
	}
	out := make([]int, len(s.turnStarts))
	copy(out, s.turnStarts)
	return out
}

// AppendTurnStart records that a new user turn's output begins at index i.
// Called when a turn *starts*, not when it ends: mid-turn snapshots replace
// History with partial-turn content, so a turn-end computation would be wrong
// whenever one of those fired. Must be called with lock held.
func (s *Session) AppendTurnStart(i int) {
	s.turnStarts = append(s.turnStarts, i)
}

// SetTurnStarts replaces the recorded boundaries.
//
// A history rewrite must pass an array of the SAME length with the invalidated
// entries set to sessionfile.TurnStartUnknown (see
// sessionfile.MarkTurnStartsUnknown), not a shorter one and not nil: the array
// is positional against the UI's user turns, and shortening it disables the
// lookup for every turn that follows, forever. Passing nil is for the callers
// that genuinely have no turns left — rewinding to before the first one.
// Must be called with lock held.
func (s *Session) SetTurnStarts(starts []int) {
	if len(starts) == 0 {
		s.turnStarts = nil
		return
	}
	s.turnStarts = append([]int(nil), starts...)
}

// Profile returns the last profile used in this session.
func (s *Session) Profile() string { return s.profile }

// SetProfile stores the profile name.
func (s *Session) SetProfile(p string) { s.profile = strings.TrimSpace(p) }

// ApplyOutput returns disk|patch preference for this session.
func (s *Session) ApplyOutput() string { return s.applyOutput }

// SetApplyOutput stores apply output mode.
func (s *Session) SetApplyOutput(v string) { s.applyOutput = strings.TrimSpace(v) }

// CostUSD returns accumulated session spend (paid providers).
func (s *Session) CostUSD() float64 { return s.costUSD }

// SetCostUSD replaces accumulated session spend.
func (s *Session) SetCostUSD(v float64) {
	if v < 0 {
		v = 0
	}
	s.costUSD = v
}

// Turn is the session's own turn on r: its staging overlay and its flags,
// made on first use with the pending edits staged in it — after a restart or
// an idle eviction they exist only in the snapshot. Not to be called with the
// session locked.
func (s *Session) Turn(r *tools.Runner) *tools.Turn {
	if s == nil || r == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == nil {
		s.turn = r.NewTurn(tools.TurnOptions{DryRun: true, SessionID: s.ID})
		s.restage = true
	}
	if s.restage {
		s.restage = false
		for _, op := range s.turn.RestorePending(s.pendingOps) {
			fmt.Fprintf(os.Stderr, "core: session %s: the pending %s of %s cannot be restored and is dropped\n", s.ID, op.Op, op.Path)
		}
	}
	return s.turn
}

// CloseTurn drops the session's turn with its staged edits; the pending edits
// live on in the snapshot and are staged again by the next Turn. Not to be
// called with the session locked.
func (s *Session) CloseTurn() {
	if s == nil {
		return
	}
	s.mu.Lock()
	t := s.turn
	s.turn = nil
	s.mu.Unlock()
	t.Close()
}
