package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

type sessionRewindResultMsg struct {
	session string
	label   string
	// got is the chat as the rewind left it.
	got *rpcclient.SessionGetResult
	err error
}

// question names a message of the person's in the core's chat, whose rows are
// not numbered as the TUI's are: each has rows of its own the other lacks.
type question struct {
	turnID string
	nth    int // among the person's messages; for one from before turns had names
	text   string
}

// questionAt is the message in row i of the chat; ok is false when it is not one.
func (a *App) questionAt(i int) (q question, ok bool) {
	msgs := a.session.Messages
	if i < 0 || i >= len(msgs) || msgs[i].Role != state.RoleUser {
		return question{}, false
	}
	q = question{turnID: msgs[i].TurnID, text: msgs[i].Text}
	for _, m := range msgs[:i] {
		if m.Role == state.RoleUser {
			q.nth++
		}
	}
	return q, true
}

// find is the message's index in the core's rows.
func (q question) find(rows []sessionfile.UIMessage) (int, error) {
	n := 0
	for i, r := range rows {
		if r.Role != string(state.RoleUser) {
			continue
		}
		if q.turnID != "" && r.TurnID == q.turnID {
			return i, nil
		}
		if q.turnID == "" && n == q.nth && strings.TrimSpace(r.Text) == strings.TrimSpace(q.text) {
			return i, nil
		}
		n++
	}
	return 0, errors.New("этого сообщения нет в чате, который хранит core")
}

// indexInCore asks the core for its rows and finds the message in them.
func (q question) indexInCore(ctx context.Context, rpc coreClient, sid string) (int, error) {
	got, err := rpc.SessionGet(ctx, sid)
	if err != nil {
		return 0, err
	}
	return q.find(got.UIMessages)
}

func (a *App) openRewindDialog() {
	if a.turn.ShowBusySpinner() {
		a.showToast("дождитесь конца хода")
		return
	}
	a.showWelcome = false
	a.chat.SetForceWelcome(false)
	items := a.rewindCheckpoints()
	if len(items) == 0 {
		a.showToast("нет user-сообщений для rewind")
		return
	}
	a.pushDialog(view.NewRewindDialog(items))
}

func (a *App) rewindCheckpoints() []view.RewindCheckpoint {
	var out []view.RewindCheckpoint
	for i, m := range a.session.Messages {
		if m.Role != state.RoleUser {
			continue
		}
		label := strings.TrimSpace(m.Text)
		if label == "" {
			label = "(пустое сообщение)"
		}
		cp := view.RewindCheckpoint{
			MsgIndex: i,
			Label:    label,
		}
		if !m.StartedAt.IsZero() {
			cp.At = m.StartedAt
		}
		if len([]rune(cp.Label)) > 60 {
			cp.Label = string([]rune(cp.Label)[:59]) + "…"
		}
		out = append(out, cp)
	}
	return out
}

func (a *App) handleRewindSelect(cp view.RewindCheckpoint) tea.Cmd {
	if a.turn.ShowBusySpinner() {
		a.showToast("дождитесь конца хода")
		return nil
	}
	return a.rewindToCheckpointCmd(cp)
}

// rewindToCheckpointCmd takes the chat back to a message. The core does it, and
// the chat then shows what the core has left: one that was only cut here would
// be whole again the next time it is opened.
func (a *App) rewindToCheckpointCmd(cp view.RewindCheckpoint) tea.Cmd {
	q, ok := a.questionAt(cp.MsgIndex)
	if !ok {
		a.showToast("некорректный checkpoint")
		return nil
	}
	if a.rpc == nil || a.coreSessionID == "" {
		a.showToast("rewind требует активную сессию ядра")
		return nil
	}
	if a.rewinding() {
		a.showToast("чат уже возвращается к другому сообщению")
		return nil
	}
	label := strings.TrimSpace(cp.Label)
	sid, rpc := a.coreSessionID, a.rpc
	a.rewindingSession = sid
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out := sessionRewindResultMsg{session: sid, label: label}
		var idx int
		if idx, out.err = q.indexInCore(ctx, rpc, sid); out.err != nil {
			return out
		}
		if _, out.err = rpc.SessionRewind(ctx, sid, idx); out.err != nil {
			return out
		}
		out.got, out.err = rpc.SessionGet(ctx, sid)
		return out
	}
}

// resetReview takes the diff under review off the screen.
func (a *App) resetReview() {
	a.lastCommitDiff = nil
	a.review.Reset()
	a.syncDiffReviewCursor()
	a.syncActionBar()
}

func (a *App) handleSessionRewindResult(m sessionRewindResultMsg) tea.Cmd {
	if m.session == a.rewindingSession {
		a.rewindingSession = ""
	}
	if m.session != a.coreSessionID {
		return nil
	}
	if m.err != nil {
		a.session.AppendSystemNotice(state.SystemKindError, "rewind: "+m.err.Error())
		a.chat.SetMessages(a.session.Messages)
		return a.startNextQueuedTurn()
	}
	a.session.Clear()
	a.resetReview()
	// The edits that wait are not taken back with the messages about them.
	a.showChat(m.got)
	a.showToast("rewind · " + m.label)
	return a.startNextQueuedTurn()
}

type sessionForkResultMsg struct {
	label string
	id    string
	err   error
}

func (a *App) openForkDialog() {
	if a.turn.ShowBusySpinner() {
		a.showToast("дождитесь конца хода")
		return
	}
	if a.rpc == nil || a.coreSessionID == "" {
		a.showToast("fork требует активную сессию ядра")
		return
	}
	a.showWelcome = false
	a.chat.SetForceWelcome(false)
	items := a.rewindCheckpoints()
	// The first user message cannot be a fork point: the branch would be empty.
	if len(items) > 0 {
		items = items[1:]
	}
	if len(items) == 0 {
		a.showToast("нет точек для ветки")
		return
	}
	a.pushDialog(view.NewForkDialog(items))
}

// forkAtCheckpointCmd branches the session at cp without touching the current
// one — the difference from rewind, which truncates in place.
func (a *App) forkAtCheckpointCmd(cp view.RewindCheckpoint) tea.Cmd {
	if a.turn.ShowBusySpinner() {
		a.showToast("дождитесь конца хода")
		return nil
	}
	if a.rpc == nil || a.coreSessionID == "" {
		a.showToast("fork требует активную сессию ядра")
		return nil
	}
	q, ok := a.questionAt(cp.MsgIndex)
	if !ok || q.nth == 0 {
		a.showToast("некорректная точка ветки")
		return nil
	}

	label := strings.TrimSpace(cp.Label)
	sid := a.coreSessionID
	rpc := a.rpc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		idx, err := q.indexInCore(ctx, rpc, sid)
		if err != nil {
			return sessionForkResultMsg{label: label, err: err}
		}
		res, err := rpc.SessionFork(ctx, sid, idx)
		if err != nil {
			return sessionForkResultMsg{label: label, err: err}
		}
		return sessionForkResultMsg{label: label, id: res.SessionID}
	}
}

func (a *App) handleSessionForkResult(m sessionForkResultMsg) tea.Cmd {
	if m.err != nil {
		a.session.AppendSystemNotice(state.SystemKindError, "fork: "+m.err.Error())
		a.chat.SetMessages(a.session.Messages)
		return nil
	}
	a.showToast("ветка · " + m.label)
	// Switching in is the point of "try step N differently": the parent stays
	// on disk and is reachable from /sessions.
	return a.loadSession(m.id)
}
