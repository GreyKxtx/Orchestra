package tui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/protocol/jsonrpc"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// showRuleSuggestion opens the lesson-rule modal for a repeated anti-pattern,
// unless another permission modal is already showing — a rule suggestion is
// low-urgency compared to a pending exec/lsp consent, and it will fire again
// on the next occurrence if skipped this turn.
func (a *App) showRuleSuggestion(sug *rpcclient.RuleSuggestion) {
	if sug == nil || a.permModal != nil {
		return
	}
	a.ruleSuggestion = sug
	a.permModal = view.NewPermissionModal("", sug.Text, "lesson_rule")
	a.layout()
}

// ruleAnsweredMsg is what became of the person's answer to a rule suggestion.
type ruleAnsweredMsg struct {
	accept bool
	err    error
}

// respondRuleSuggestion answers the current lesson-rule modal and clears it.
// What became of the rule is said when the core has answered.
func (a *App) respondRuleSuggestion(accept bool) tea.Cmd {
	sug := a.ruleSuggestion
	a.ruleSuggestion = nil
	a.permModal = nil
	a.layout()
	if sug == nil {
		return nil
	}
	if a.rpc == nil {
		a.ruleNotice(ruleNotSaved(accept) + ": нет связи с ядром")
		return nil
	}
	rpc := a.rpc
	s := *sug
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return ruleAnsweredMsg{accept: accept, err: rpc.RespondRuleSuggestion(ctx, accept, s)}
	}
}

// handleRuleAnswered says what the core answered. A failure goes to the chat: a
// toast is gone before a sentence is read. The core's answer does not name the
// file the rule went into, so neither does this.
func (a *App) handleRuleAnswered(m ruleAnsweredMsg) {
	var refused *jsonrpc.RPCError
	switch {
	case m.err == nil && m.accept:
		a.showToast("правило добавлено")
	case m.err == nil:
		a.showToast("пропущено")
	case errors.As(m.err, &refused):
		a.ruleNotice(ruleNotSaved(m.accept) + ": " + rpcclient.FailureText(m.err))
	case m.accept:
		// It may have been written before the connection was lost.
		a.ruleNotice("ядро не ответило, неизвестно, добавлено ли правило: " + m.err.Error())
	default:
		a.ruleNotice("ядро не ответило на отказ от правила: " + m.err.Error())
	}
}

func ruleNotSaved(accept bool) string {
	if accept {
		return "правило не добавлено"
	}
	return "отказ от правила не записан"
}

func (a *App) ruleNotice(text string) {
	a.session.AppendSystemNotice(state.SystemKindError, text)
	a.chat.SetMessages(a.session.Messages)
}
