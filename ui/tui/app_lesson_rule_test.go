package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/protocol/jsonrpc"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/view"
)

func TestShowRuleSuggestion_OpensModalWithLessonRuleKind(t *testing.T) {
	a := testChromeApp(t)
	sug := &rpcclient.RuleSuggestion{Dept: "engineering", File: "src/App.jsx", Count: 3, Text: "3x StaleContent on src/App.jsx"}

	a.showRuleSuggestion(sug)

	if a.permModal == nil || a.permModal.Kind != "lesson_rule" {
		t.Fatalf("permModal = %+v, want a lesson_rule modal", a.permModal)
	}
	if a.ruleSuggestion != sug {
		t.Error("ruleSuggestion must be recorded for the response to answer with")
	}
}

// A rule suggestion is low-urgency: if an exec/lsp permission is already
// pending, it must not steal the modal slot — it fires again next time.
func TestShowRuleSuggestion_SkipsWhenAnotherModalIsShowing(t *testing.T) {
	a := testChromeApp(t)
	a.permModal = view.NewPermissionModal("bash", "go test", "")

	a.showRuleSuggestion(&rpcclient.RuleSuggestion{File: "src/App.jsx"})

	if a.ruleSuggestion != nil {
		t.Error("must not record a suggestion it isn't going to show")
	}
	if a.permModal.Kind == "lesson_rule" {
		t.Fatal("must not overwrite an already-showing permission modal")
	}
}

func TestRespondRuleSuggestion_AcceptSendsRPCAndClearsModal(t *testing.T) {
	a, f := testCoreApp(t)
	sug := &rpcclient.RuleSuggestion{Dept: "engineering", File: "src/App.jsx", Verify: "StaleContent", RuleLine: "read first", Text: "3x on src/App.jsx"}
	a.showRuleSuggestion(sug)

	cmd := a.respondRuleSuggestion(true)
	if a.permModal != nil || a.ruleSuggestion != nil {
		t.Fatal("modal and pending suggestion must be cleared immediately")
	}
	execCmdTree(cmd)

	answers := f.ruleSuggestionAnswers
	if len(answers) != 1 || !answers[0].Accept {
		t.Fatalf("answers = %+v, want one Accept=true", answers)
	}
	if answers[0].Sug.File != "src/App.jsx" || answers[0].Sug.RuleLine != "read first" {
		t.Errorf("answer did not carry the suggestion through: %+v", answers[0].Sug)
	}
}

func TestRespondRuleSuggestion_DeclineSendsRPCAndClearsModal(t *testing.T) {
	a, f := testCoreApp(t)
	a.showRuleSuggestion(&rpcclient.RuleSuggestion{Dept: "engineering", File: "src/App.jsx"})

	execCmdTree(a.respondRuleSuggestion(false))

	answers := f.ruleSuggestionAnswers
	if len(answers) != 1 || answers[0].Accept {
		t.Fatalf("answers = %+v, want one Accept=false", answers)
	}
}

func TestRespondRuleSuggestion_NoSuggestionIsANoop(t *testing.T) {
	a, f := testCoreApp(t)
	if cmd := a.respondRuleSuggestion(true); cmd != nil {
		execCmdTree(cmd)
	}
	if len(f.ruleSuggestionAnswers) != 0 {
		t.Errorf("must not call the RPC with no pending suggestion, got %+v", f.ruleSuggestionAnswers)
	}
}

// answerRule answers a suggestion and hands the core's reply to the app. Until
// the reply nothing may be said of the rule.
func answerRule(t *testing.T, accept bool, coreErr error) (toast, notice string) {
	t.Helper()
	a, f := testCoreApp(t)
	f.ruleSuggestionErr = coreErr
	a.showRuleSuggestion(&rpcclient.RuleSuggestion{File: "src/App.jsx", RuleLine: "read first"})
	before := len(a.session.Messages)

	cmd := a.respondRuleSuggestion(accept)
	if a.toastText != "" || len(a.session.Messages) != before {
		t.Fatalf("said before the core answered: %q, %+v", a.toastText, a.session.Messages[before:])
	}
	a.Update(cmd())
	for _, m := range a.session.Messages[before:] {
		notice += m.Text
	}
	return a.toastText, notice
}

func TestRuleAnswer_AddedIsSaidOnceTheCoreAnswered(t *testing.T) {
	// The answer names no file: the rule may be in AGENTS.md or another.
	if toast, notice := answerRule(t, true, nil); toast != "правило добавлено" || notice != "" {
		t.Errorf("toast %q, notice %q", toast, notice)
	}
	if toast, notice := answerRule(t, false, nil); toast != "пропущено" || notice != "" {
		t.Errorf("declined: toast %q, notice %q", toast, notice)
	}
}

func TestRuleAnswer_AFullTopicIsShownInTheCoresWords(t *testing.T) {
	const sentence = `the rule does not fit into "Code rules": with it the topic takes 412 tokens of 400.`
	toast, notice := answerRule(t, true, fmt.Errorf("call: %w", &jsonrpc.RPCError{
		Code: -32602, Message: sentence, Data: map[string]any{"topic": "rules", "tokens": 412, "limit": 400},
	}))
	if toast != "" || notice != "правило не добавлено: "+sentence {
		t.Errorf("toast %q, notice %q", toast, notice)
	}
}

// What the core fails on inside is said with its cause, not as "Internal error".
func TestRuleAnswer_AnInternalFailureNamesItsCause(t *testing.T) {
	_, notice := answerRule(t, true, &jsonrpc.RPCError{
		Code: -32603, Message: "Internal error", Data: map[string]any{"error": "no space left"},
	})
	if notice != "правило не добавлено: no space left" {
		t.Errorf("notice %q", notice)
	}
}

// With no answer the rule may have been written or not.
func TestRuleAnswer_ALostConnectionIsNotAnAnswer(t *testing.T) {
	toast, notice := answerRule(t, true, errors.New("connection closed"))
	if toast != "" || !strings.Contains(notice, "неизвестно, добавлено ли правило") || !strings.Contains(notice, "connection closed") {
		t.Errorf("toast %q, notice %q", toast, notice)
	}
	if _, notice := answerRule(t, false, errors.New("connection closed")); !strings.Contains(notice, "connection closed") || strings.Contains(notice, "добавлено") {
		t.Errorf("declined: notice %q", notice)
	}
}

func TestRuleAnswer_WithoutACoreNothingIsSaidToBeAdded(t *testing.T) {
	a := testChromeApp(t)
	a.rpc = nil
	a.showRuleSuggestion(&rpcclient.RuleSuggestion{File: "src/App.jsx", RuleLine: "read first"})
	before := len(a.session.Messages)
	if cmd := a.respondRuleSuggestion(true); cmd != nil {
		a.Update(cmd())
	}
	if a.toastText != "" || len(a.session.Messages) != before+1 || !strings.Contains(a.session.Messages[before].Text, "правило не добавлено") {
		t.Errorf("toast %q, messages %+v", a.toastText, a.session.Messages[before:])
	}
}
