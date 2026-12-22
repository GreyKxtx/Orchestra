package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

type coreSessionStartedMsg struct {
	// asked is the id session.start was given, "" for a new chat.
	asked     string
	sessionID string
	restored  bool
	// resumable names the turn the core did not finish, when there is one.
	resumable string
	// trust is the workspace's trust state (nil when the core did not say).
	trust *rpcclient.WorkspaceTrust
	got   *rpcclient.SessionGetResult // prefetched session.get (nil on error)
	err   error
}

// startCoreSessionTimeout bounds session.start + session.get: without it a
// hung core would leak the goroutine forever (the Cmd never returns).
const startCoreSessionTimeout = 30 * time.Second

// startCoreSession opens or creates the unified v2 session in core.
// When currentSessionID is set (reopen), the same id is passed so agent
// history and UI projection reload from one on-disk snapshot.
// SessionGet runs here too — inside the Cmd goroutine — so Update() never
// performs a blocking RPC round-trip (a slow core would freeze the UI).
func (a *App) startCoreSession() tea.Cmd {
	if a.rpc == nil {
		return nil
	}
	rpc := a.rpc
	sessionID := strings.TrimSpace(a.currentSessionID)
	a.startingSession = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), startCoreSessionTimeout)
		defer cancel()
		info, err := rpc.SessionStart(ctx, sessionID)
		if err != nil {
			return coreSessionStartedMsg{asked: sessionID, err: err}
		}
		got, gErr := rpc.SessionGet(ctx, info.SessionID)
		if gErr != nil {
			got = nil
		}
		// Best-effort: a core that cannot say leaves the chat without the
		// notice, not without the session.
		trust, tErr := rpc.WorkspaceTrustStatus(ctx)
		if tErr != nil {
			trust = nil
		}
		return coreSessionStartedMsg{asked: sessionID, sessionID: info.SessionID, restored: info.Restored, resumable: info.ResumableTurnID, trust: trust, got: got}
	}
}

func (a *App) handleCoreSessionStarted(m coreSessionStartedMsg) {
	if m.asked != strings.TrimSpace(a.currentSessionID) {
		return // another chat was opened meanwhile
	}
	a.startingSession = false
	if m.err != nil {
		a.session.AppendMessage(state.Message{
			Role: state.RoleSystem,
			Text: "[error] session.start: " + m.err.Error(),
		})
		a.chat.SetMessages(a.session.Messages)
		return
	}
	a.coreSessionID = m.sessionID
	a.currentSessionID = m.sessionID
	a.resumableTurnID = m.resumable
	defer func() {
		// Said after the chat is back, so they are the last thing on screen.
		if m.trust.Untrusted() {
			a.remind(trustNotice(m.trust))
		}
		if a.resumableTurnID != "" {
			a.remind("предыдущий ход был прерван: core завершился, не закончив его. /resume — продолжить с checkpoint'а")
		}
	}()
	got := m.got
	if got == nil {
		return
	}
	a.showChat(got)

	// Cross-process turn state (resilience follow-up): a detached background
	// core may still be finishing a paid turn, or the previous holder died.
	if got.ExternalTurn {
		a.remind("Предыдущий ход этой сессии ещё завершается в фоновом процессе — новый ход будет отклонён, пока он не закончит. Переоткройте сессию позже, чтобы увидеть результат.")
	} else if got.Interrupted {
		a.remind("Предыдущий ход был прерван (процесс завершился аварийно). История сохранена до последнего выполненного шага.")
	}

	// Surface whether agent LLM history actually came back. UI scrollback can
	// look full while history_len=0 (failed turns used to skip ReplaceHistory).
	if m.restored || got.HistoryLen > 0 || len(got.UIMessages) > 0 || len(a.session.Messages) > 0 {
		switch {
		case got.HistoryLen > 0:
			a.showToast(fmt.Sprintf("session · history %d msgs", got.HistoryLen))
		case len(a.session.Messages) > 0:
			a.showToast("session · UI only (agent history empty)")
			a.remind("LLM-история сессии пуста — модель не помнит прошлые tool results. Продолжение начнёт исследование заново.")
		}
	}
}

// showChat makes the chat what the core has of it: the conversation, the TUI's
// own rows where they were, and the edits that still wait under review. Rows
// the TUI has and the core does not — it was started again under an open chat —
// keep their place.
func (a *App) showChat(got *rpcclient.SessionGetResult) {
	if rows := got.UIMessages; len(rows) > 0 {
		mine, own := ownRows(a.session.Messages)
		switch {
		case own && a.session.HasQuestion():
			rows = sessionfile.MergeClientRows(rows, mine)
		case own: // said while the chat was being opened
			rows = append(rows[:len(rows):len(rows)], mine...)
		}
		a.session.SetMessages(stateMessagesFromUI(rows))
		a.showWelcome = false
		a.chat.SetForceWelcome(false)
	}
	_, a.ownRowsKept = ownRows(a.session.Messages)
	a.setTodos(got.Todos)
	if got.CostUSD > 0 {
		a.chrome.sessionCostUSD = got.CostUSD
	}
	a.chat.SyncExpandFromMessages(a.session.Messages)
	a.syncDiffStateFromSession()
	a.review.ClearPending()
	if p := got.Pending; p != nil && len(p.Ops) > 0 {
		a.showPending(p)
	}
	a.syncDiffReviewCursor()
	a.syncActionBar()
	a.restorePromptTokensFromSession()
	a.chat.SetMessages(a.session.Messages)
	a.layout()
	a.updateStatusHints()
}

// remind says something about the state the chat is opened in, unless the chat
// has been saying it since its last message: each opening would add a line.
func (a *App) remind(text string) {
	for i := len(a.session.Messages) - 1; i >= 0; i-- {
		m := a.session.Messages[i]
		if m.Role == state.RoleUser || m.Role == state.RoleAssistant {
			break
		}
		if m.Role == state.RoleSystem && m.Text == text {
			return
		}
	}
	a.session.AppendSystemNotice(state.SystemKindInfo, text)
	a.chat.SetMessages(a.session.Messages)
}

// syncOwnRowsCmd has the core keep what is the TUI's own in the chat: its
// notices, the diff under review, what is unfolded. The conversation the core
// records itself.
func (a *App) syncOwnRowsCmd() tea.Cmd {
	rpc, id := a.rpc, a.coreSessionID
	if rpc == nil || id == "" {
		return nil
	}
	rows, own := ownRows(a.session.Messages)
	if !own && !a.ownRowsKept {
		return nil
	}
	a.ownRowsKept = own
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := rpc.SessionUISync(ctx, id, rows); err != nil {
			return ownRowsLostMsg{err: err}
		}
		return nil
	}
}

// ownRowsLostMsg: the core did not keep the TUI's own rows.
type ownRowsLostMsg struct{ err error }

// loadSession opens a chat: the core has it, its history and what waits in it.
func (a *App) loadSession(id string) tea.Cmd {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	if a.turn.ShowBusySpinner() {
		a.showToast("дождитесь конца хода")
		return nil
	}
	a.currentSessionID = id
	a.coreSessionID = ""
	a.resumableTurnID = ""
	a.session = state.NewSession()
	if a.subagents != nil {
		a.subagents.Reset()
	}
	if len(a.msgQueue) > 0 && a.inputEmpty() {
		a.input.SetValue(strings.Join(a.msgQueue, "\n\n")) // written for the chat one leaves
	}
	a.msgQueue = nil
	a.resetReview()
	a.setTodos(nil)
	a.chat.SyncExpandFromMessages(nil)
	a.chat.SetSubagents(nil)
	a.chat.SetMessages(nil)
	a.showWelcome = false
	a.chat.SetForceWelcome(false)
	a.updateStatusHints()
	if a.rpc == nil {
		a.showToast("core ещё не запущен — чат откроется вместе с ним")
		return nil
	}
	a.showToast("открываю чат…")
	return a.startCoreSession()
}

// restorePromptTokensFromSession sets the status-bar token counter from the
// last assistant turn. Prefer PromptCtx (last per-step prompt size). TokensIn
// is a turn total (sum of steps) and is only used as a fallback when it cannot
// exceed the configured context limit (typical single-step turns).
func (a *App) restorePromptTokensFromSession() {
	limit := a.contextLimit()
	for i := len(a.session.Messages) - 1; i >= 0; i-- {
		m := a.session.Messages[i]
		if m.Role != state.RoleAssistant {
			continue
		}
		switch {
		case m.PromptCtx > 0:
			a.chrome.promptTokensUsed = m.PromptCtx
		case m.TokensIn > 0 && (limit <= 0 || m.TokensIn <= limit):
			a.chrome.promptTokensUsed = m.TokensIn
		default:
			continue
		}
		a.chrome.livePromptTokens = 0
		a.syncStatusBar()
		return
	}
}

// openSessionsDialog lists project sessions (.orchestra/sessions) for pick/delete.
func (a *App) openSessionsDialog() {
	metas, err := sessionfile.ListMeta(a.cfg.WorkspaceRoot)
	if err != nil || len(metas) == 0 {
		a.showToast("no sessions in this project")
		return
	}
	a.dialogStack = append(a.dialogStack, view.NewSessionsDialog(metas))
}

// sessionsMatchingQuery returns the metadata of sessions whose message text
// contains query, preserving ListMeta's most-recently-updated-first order.
func (a *App) sessionsMatchingQuery(query string) ([]sessionfile.Meta, error) {
	hits, err := sessionfile.Search(a.cfg.WorkspaceRoot, sessionfile.SearchOptions{
		Query:       query,
		Insensitive: true, // typing a filter in a picker is not a case-sensitive act
	})
	if err != nil {
		return nil, err
	}
	// Build the metas straight from the hits. Search already parsed every
	// session file to produce them, groups its hits by session, and orders the
	// groups by UpdatedAt descending — the same order sessionfile.ListMeta uses.
	// Calling ListMeta afterwards parsed all of them a second time to learn what
	// the hits already carry.
	//
	// A Hit carries every field the picker draws — id, title, update time,
	// message count and model — so a filtered row is indistinguishable from an
	// unfiltered one. The dialog omits the last two when they are unset
	// (view/dialog_sessions.go:155-160), which is how their absence used to go
	// unnoticed: the rows simply lost two columns.
	out := make([]sessionfile.Meta, 0, len(hits))
	seen := make(map[string]bool, len(hits))
	for _, h := range hits {
		if seen[h.SessionID] {
			continue
		}
		seen[h.SessionID] = true
		out = append(out, sessionfile.Meta{
			ID:        h.SessionID,
			Title:     h.Title,
			UpdatedAt: h.UpdatedAt,
			MsgCount:  h.MsgCount,
			Model:     h.Model,
		})
	}
	return out, nil
}

// openSessionsDialogFiltered opens the session picker seeded with only the
// sessions whose text matches query. The dialog itself is unchanged — it
// already accepts a prepared list, and its own fuzzy filter over titles keeps
// working on top of the narrowed set.
func (a *App) openSessionsDialogFiltered(query string) {
	metas, err := a.sessionsMatchingQuery(query)
	if err != nil {
		a.showToast("поиск по сессиям: " + err.Error())
		return
	}
	if len(metas) == 0 {
		a.showToast("ничего не найдено: " + query)
		return
	}
	a.dialogStack = append(a.dialogStack, view.NewSessionsDialog(metas))
}

// trustNotice is what the chat says about a workspace whose own settings
// the core leaves out until it is trusted (docs/security.md).
func trustNotice(t *rpcclient.WorkspaceTrust) string {
	return "рабочая область не доверена: её настройки, влияющие на машину, не применяются — " +
		strings.Join(t.Ignored, ", ") +
		". Если проект ваш, /trust применит их (или `orchestra trust` в терминале); /trust revoke забудет доверие."
}

// workspaceTrustMsg is the answer to /trust.
type workspaceTrustMsg struct {
	revoke bool
	res    *rpcclient.WorkspaceTrust
	err    error
}

// cmdWorkspaceTrust is /trust and /trust revoke: the core records (or
// forgets) the workspace's settings as trusted and reloads its config.
func (a *App) cmdWorkspaceTrust(revoke bool) tea.Cmd {
	if a.rpc == nil {
		return nil
	}
	rpc := a.rpc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), startCoreSessionTimeout)
		defer cancel()
		res, err := rpc.WorkspaceTrust(ctx, revoke)
		return workspaceTrustMsg{revoke: revoke, res: res, err: err}
	}
}

// handleWorkspaceTrust says what /trust did.
func (a *App) handleWorkspaceTrust(m workspaceTrustMsg) {
	var msg state.Message
	switch {
	case m.err != nil:
		msg = state.Message{Role: state.RoleSystem, SystemKind: state.SystemKindError, Text: "[error] workspace.trust: " + m.err.Error()}
	case m.revoke:
		msg = state.Message{Role: state.RoleSystem, SystemKind: state.SystemKindInfo, Text: "доверие к рабочей области снято: её настройки, влияющие на машину, больше не применяются"}
	default:
		text := "рабочая область доверена: её настройки применены"
		if m.res != nil && len(m.res.Warnings) > 0 {
			text += "; " + strings.Join(m.res.Warnings, "; ")
		}
		msg = state.Message{Role: state.RoleSystem, SystemKind: state.SystemKindInfo, Text: text}
	}
	a.session.AppendMessage(msg)
	a.chat.SetMessages(a.session.Messages)
}
