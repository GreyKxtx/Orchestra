package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// The core records the conversation (protocol 27); the TUI shows it and keeps
// only what is its own.

// run executes a command and feeds what it returns back to the app, as the
// program does; it returns the messages it saw.
func run(a *App, cmd tea.Cmd) (seen []tea.Msg) {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			seen = append(seen, run(a, c)...)
		}
		return seen
	}
	if msg == nil {
		return nil
	}
	_, next := a.Update(msg)
	return append(append(seen, msg), run(a, next)...)
}

func ask(id, text string) sessionfile.UIMessage {
	return sessionfile.UIMessage{Role: "user", TurnID: id, Text: text}
}

func answer(id, text string, notices ...sessionfile.UINotice) sessionfile.UIMessage {
	return sessionfile.UIMessage{Role: "assistant", TurnID: id, Text: text, Notices: notices}
}

// openChat opens a chat the core has got of.
func openChat(t *testing.T, got *rpcclient.SessionGetResult) (*App, *fakeCore) {
	t.Helper()
	a, f := testCoreApp(t)
	f.sessionGetResult = got
	run(a, a.loadSession("sess-1"))
	if a.coreSessionID != "sess-1" {
		t.Fatalf("the chat is not open: %q", a.coreSessionID)
	}
	return a, f
}

func screen(a *App) string {
	a.session.Refresh()
	a.chat.SetSize(90, 200)
	a.chat.SetMessages(a.session.Messages)
	return strings.TrimSpace(stripANSIForTest(a.chat.View()))
}

func finishTurn(a *App, turnID, text string) tea.Cmd {
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, TurnID: turnID})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventMessageDelta, Step: 1, TurnID: turnID, Content: text})
	return a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventAgentRunCompleted})
}

func TestTurn_AnAnswerIsNotSavedByTheClient(t *testing.T) {
	a, f := startedTurnApp(t)
	execCmdTree(finishTurn(a, "t1", "ответ"))
	if len(f.uiSyncs) != 0 {
		t.Fatalf("a chat with nothing of the TUI's own was synced: %+v", f.uiSyncs)
	}

	// With a line of its own the core's rows go by name, for their place.
	run(a, a.submitUserMessage("ещё"))
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnMemory,
		Memory: &rpcclient.MemoryNotePayload{Outcome: "failed", Detail: "disk full"}})
	execCmdTree(finishTurn(a, "t2", "второй"))
	if len(f.uiSyncs) != 1 {
		t.Fatalf("syncs=%+v", f.uiSyncs)
	}
	s := f.uiSyncs[0]
	if s.SessionID != a.coreSessionID {
		t.Fatalf("synced into %q", s.SessionID)
	}
	var mine int
	for _, r := range s.Rows {
		switch {
		case r.TurnID == "":
			mine++
			if r.Role != "system" || !strings.Contains(r.Text, "disk full") {
				t.Errorf("a row of the TUI's own: %+v", r)
			}
		case r.Text != "" || len(r.Segments) > 0 || len(r.ToolBlocks) > 0:
			t.Errorf("the core's row was sent with its content: %+v", r)
		}
	}
	if mine != 1 || len(s.Rows) != 5 {
		t.Fatalf("rows=%+v", s.Rows)
	}
}

func TestOwnRows_ThatAreGoneAreTakenBack(t *testing.T) {
	a, f := openChat(t, &rpcclient.SessionGetResult{HistoryLen: 2, UIMessages: []sessionfile.UIMessage{
		ask("t1", "one"), answer("t1", "a1"), {Role: "diff", DiffFiles: []sessionfile.UIDiffFile{{Path: "a.go"}}},
	}})
	a.session.RemoveDiff()
	execCmdTree(a.syncOwnRowsCmd())
	if len(f.uiSyncs) != 1 {
		t.Fatal("the core still has the diff, and nobody told it")
	}
	execCmdTree(a.syncOwnRowsCmd())
	if len(f.uiSyncs) != 1 {
		t.Fatal("there was nothing more to say")
	}
}

func TestOwnRows_ThatWereNotKeptAreSaidSo(t *testing.T) {
	a, f := startedTurnApp(t)
	f.uiSyncErr = errors.New("disk full")
	a.session.AppendSystemNotice(state.SystemKindInfo, "note")
	run(a, a.syncOwnRowsCmd())
	if !strings.Contains(a.toastText, "disk full") {
		t.Fatalf("toast=%q", a.toastText)
	}
}

// A command is not a message to the model: it and its result are lines of the
// TUI's, which it saves.
func TestSkillCommand_IsKeptAsTheClientsOwn(t *testing.T) {
	a, f := testCoreApp(t)
	a.coreSessionID, a.currentSessionID = "sess-1", "sess-1"
	f.skillInvokeResult = &rpcclient.SkillInvokeResult{Skill: "review", Output: "looks fine", Steps: 1}
	run(a, a.submitUserMessage("/skill review foo.go"))
	if len(f.recordedSessionMessages()) != 0 {
		t.Fatal("the command went to the model")
	}
	if len(f.uiSyncs) == 0 {
		t.Fatal("nothing was saved")
	}
	rows := f.uiSyncs[len(f.uiSyncs)-1].Rows
	var text string
	for _, r := range rows {
		if r.Role != "system" {
			t.Errorf("row=%+v, want one of the client's own", r)
		}
		text += r.Text + "\n"
	}
	if !strings.Contains(text, "/skill review foo.go") || !strings.Contains(text, "looks fine") {
		t.Fatalf("saved:\n%s", text)
	}
}

// Why a turn stopped, the edits that wait and their files: a chat opened again
// shows what it showed.
func TestChatOpenedAgain_ShowsWhyItStoppedAndWhatWaits(t *testing.T) {
	a, f := openChat(t, &rpcclient.SessionGetResult{
		HistoryLen: 4,
		UIMessages: []sessionfile.UIMessage{
			ask("t1", "one"), answer("t1", "a1", sessionfile.UINotice{Kind: "error", Text: "no such model"}),
			ask("t2", "two"), answer("t2", "a2", sessionfile.UINotice{Kind: "info", Text: uimodel.StoppedNotice}),
		},
		Pending: &rpcclient.PendingOpsPayload{
			Ops:  []map[string]any{{"op": "file.write_atomic", "path": "a.go"}, {"op": "file.write_atomic", "path": "b.go"}},
			Diff: []rpcclient.FileDiff{{Path: "a.go", Before: "1", After: "2"}, {Path: "b.go", Before: "3", After: "4"}},
		},
		Todos: []rpcclient.TodoItem{{ID: "1", Content: "x", Status: "pending"}},
	})
	s := screen(a)
	for _, want := range []string{"no such model", "ход отменён", "a.go", "b.go"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is not on screen:\n%s", want, s)
		}
	}
	if !a.review.HasPendingOps() || a.session.PendingDiffReviewCount() != 2 {
		t.Fatalf("review=%v files=%d", a.review.PendingOps(), a.session.PendingDiffReviewCount())
	}
	if len(a.todos) != 1 {
		t.Errorf("todos=%+v", a.todos)
	}

	// The bar works: accepting writes them.
	execCmdTree(a.applyPendingDiffReviewCmd())
	if len(f.appliedOps) != 1 || len(f.appliedOps[0]) != 2 {
		t.Fatalf("applied=%+v", f.appliedOps)
	}
}

// Opening a chat does not write to it, and what is said about its state is not
// said twice.
func TestChatOpenedAgain_DoesNotRepeatItsReminders(t *testing.T) {
	got := &rpcclient.SessionGetResult{HistoryLen: 2, Interrupted: true,
		UIMessages: []sessionfile.UIMessage{ask("t1", "one"), answer("t1", "a1")}}
	a, f := openChat(t, got)
	if len(f.uiSyncs) != 0 {
		t.Fatalf("opening a chat wrote to it: %+v", f.uiSyncs)
	}
	count := func() (n int) {
		for _, m := range a.session.Messages {
			if strings.Contains(m.Text, "был прерван") {
				n++
			}
		}
		return n
	}
	if count() != 1 {
		t.Fatalf("reminders=%d", count())
	}
	execCmdTree(a.syncOwnRowsCmd())
	got.UIMessages = sessionfile.MergeClientRows(got.UIMessages, f.uiSyncs[0].Rows)
	run(a, a.loadSession("sess-1"))
	if count() != 1 {
		t.Fatalf("reminders=%d after opening it again", count())
	}
}

// The core was started again under an open chat: the TUI's rows it has not
// been told of keep their place.
func TestCoreStartedAgain_KeepsTheClientsRows(t *testing.T) {
	a, f := openChat(t, &rpcclient.SessionGetResult{HistoryLen: 2,
		UIMessages: []sessionfile.UIMessage{ask("t1", "one"), answer("t1", "a1")}})
	a.session.AppendSystemNotice(state.SystemKindInfo, "note")
	f.sessionGetResult = &rpcclient.SessionGetResult{HistoryLen: 4, UIMessages: []sessionfile.UIMessage{
		ask("t1", "one"), answer("t1", "a1"), ask("t2", "two"), answer("t2", "a2"),
	}}
	run(a, a.startCoreSession())
	var got []string
	for _, m := range a.session.Messages {
		got = append(got, m.Text)
	}
	if s := strings.Join(got, "|"); s != "one|a1|note|two|a2" {
		t.Fatalf("chat=%s", s)
	}
}

func TestChatOpenedMeanwhile_TheOlderAnswerIsDropped(t *testing.T) {
	a, f := testCoreApp(t)
	f.sessionGetResult = &rpcclient.SessionGetResult{UIMessages: []sessionfile.UIMessage{ask("t1", "first")}}
	first := a.loadSession("sess-1")()
	f.sessionGetResult = &rpcclient.SessionGetResult{UIMessages: []sessionfile.UIMessage{ask("t1", "second")}}
	second := a.loadSession("sess-2")()
	a.Update(second)
	a.Update(first)
	if a.coreSessionID != "sess-2" || a.session.Messages[0].Text != "second" {
		t.Fatalf("open=%q messages=%+v", a.coreSessionID, a.session.Messages)
	}
}

func TestMessageTypedBeforeTheChatIsOpen_Waits(t *testing.T) {
	a, f := testCoreApp(t)
	f.sessionGetResult = &rpcclient.SessionGetResult{HistoryLen: 2,
		UIMessages: []sessionfile.UIMessage{ask("t1", "one"), answer("t1", "a1")}}
	opening := a.loadSession("sess-1")
	run(a, a.submitUserMessage("скорее"))
	if n := len(f.recordedSessionMessages()); n != 0 {
		t.Fatalf("%d messages went to a chat that is not open", n)
	}
	run(a, opening)
	msgs := f.recordedSessionMessages()
	if len(msgs) != 1 || msgs[0].Query != "скорее" || msgs[0].SessionID != "sess-1" {
		t.Fatalf("sent=%+v", msgs)
	}
	var questions []string
	for _, m := range a.session.Messages {
		if m.Role == state.RoleUser {
			questions = append(questions, m.Text)
		}
	}
	if strings.Join(questions, "|") != "one|скорее" {
		t.Fatalf("questions=%v", questions)
	}
}

func TestAnotherChatsEvents_AreNotDrawnInThisOne(t *testing.T) {
	a, _ := startedTurnApp(t)
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventMessageDelta, SessionID: "other", Step: 1, Content: "чужое"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventPendingOps, SessionID: "other",
		PendingOps: &rpcclient.PendingOpsPayload{Ops: []map[string]any{{"op": "file.write_atomic", "path": "x.go"}}}})
	if strings.Contains(screen(a), "чужое") || a.review.PendingReview() {
		t.Fatal("another chat's turn is drawn here")
	}
}

func TestWhileATurnRuns_TheChatIsNotLeft(t *testing.T) {
	a, _ := startedTurnApp(t)
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventMessageDelta, Step: 1, Content: "ответ"})
	if cmd := a.loadSession("sess-2"); cmd != nil || a.currentSessionID != "sess-1" {
		t.Fatal("another chat was opened over a running turn")
	}
	if cmd := a.executePaletteCmd("/clear"); cmd != nil || a.currentSessionID != "sess-1" {
		t.Fatal("/clear left a running turn")
	}
	if !strings.Contains(screen(a), "ответ") {
		t.Fatal("the running turn's answer is gone")
	}
}

func TestTurnWithoutAnswer_SaysSo(t *testing.T) {
	a, _ := startedTurnApp(t)
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, TurnID: "t1"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventAgentRunCompleted})
	if !strings.Contains(screen(a), "Модель не вернула текст") {
		t.Fatalf("an empty answer is not explained:\n%s", screen(a))
	}
}

// The step limit is said once: by the core in the answer, or by the TUI for an
// older core.
func TestStepLimit_IsSaidOnce(t *testing.T) {
	a, _ := startedTurnApp(t)
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, TurnID: "t1"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventRecoverableError, TurnID: "t1",
		Content: "MAX_STEPS - history saved, continue with a new message"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnTodos, StopReason: "max_steps"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventAgentRunCompleted})
	if n := strings.Count(screen(a), "Лимит шагов"); n != 1 {
		t.Fatalf("said %d times:\n%s", n, screen(a))
	}
}

// Under Auto a turn writes its own files; what waited from before still waits
// (docs/PROTOCOL.md, pending_ops).
func TestAuto_WhatWaitedBeforeTheTurnStaysInTheBar(t *testing.T) {
	a, f := openChat(t, &rpcclient.SessionGetResult{
		HistoryLen: 2,
		UIMessages: []sessionfile.UIMessage{ask("t1", "one"), answer("t1", "a1")},
		Pending: &rpcclient.PendingOpsPayload{
			Ops:  []map[string]any{{"op": "file.write_atomic", "path": "waits.go"}},
			Diff: []rpcclient.FileDiff{{Path: "waits.go", Before: "1", After: "2"}},
		},
	})
	execCmdTree(a.submitUserMessage("дальше"))
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, TurnID: "t2"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventPendingOps, TurnID: "t2",
		PendingOps: &rpcclient.PendingOpsPayload{
			Applied: true,
			Ops:     []map[string]any{{"op": "file.write_atomic", "path": "written.go"}},
			Diff:    []rpcclient.FileDiff{{Path: "written.go", Before: "a", After: "b"}},
		}})
	if a.review.PendingReview() {
		t.Fatal("what is on disk is offered for review")
	}
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventPendingOps, TurnID: "t2",
		PendingOps: &rpcclient.PendingOpsPayload{
			Ops:  []map[string]any{{"op": "file.write_atomic", "path": "waits.go"}},
			Diff: []rpcclient.FileDiff{{Path: "waits.go", Before: "1", After: "2"}},
		}})
	execCmdTree(finishTurn(a, "t2", "готово"))

	if len(f.appliedOps) != 0 {
		t.Fatalf("the TUI wrote what waits: %+v", f.appliedOps)
	}
	ops := a.review.PendingOps()
	if !a.review.PendingReview() || len(ops) != 1 || ops[0]["path"] != "waits.go" {
		t.Fatalf("waiting=%+v", ops)
	}
	var diffs []string
	for _, m := range a.session.Messages {
		if m.Role == state.RoleDiff {
			for _, d := range m.DiffFiles {
				diffs = append(diffs, d.Path)
			}
		}
	}
	if strings.Join(diffs, " ") != "written.go waits.go" {
		t.Fatalf("diffs=%v", diffs)
	}

	// Accepting is about the waiting one alone.
	execCmdTree(a.applyPendingDiffReviewCmd())
	if len(f.appliedOps) != 1 || len(f.appliedOps[0]) != 1 || f.appliedOps[0][0]["path"] != "waits.go" {
		t.Fatalf("applied=%+v", f.appliedOps)
	}
}

// twoTurns is a chat with rows of the TUI's own, which the core does not have
// (or numbers otherwise): an index into one is not an index into the other.
func twoTurns(t *testing.T) (*App, *fakeCore) {
	a, f := openChat(t, &rpcclient.SessionGetResult{HistoryLen: 4, UIMessages: []sessionfile.UIMessage{
		ask("t1", "same words"), answer("t1", "a1"), ask("t2", "same words"), answer("t2", "a2"),
	}})
	msgs := append([]state.Message{{Role: state.RoleSystem, Text: "note"}}, a.session.Messages...)
	a.session.SetMessages(msgs)
	return a, f
}

func TestRewind_FindsTheMessageInTheCoresChat(t *testing.T) {
	a, f := twoTurns(t)
	f.afterRewind = &rpcclient.SessionGetResult{HistoryLen: 2, UIMessages: []sessionfile.UIMessage{
		ask("t1", "same words"), answer("t1", "a1"),
	}}
	cp := a.rewindCheckpoints()[1]
	_, cmd := a.handleRewindDialog(view.RewindDialogMsg{Checkpoint: cp})
	if len(a.session.Messages) != 5 {
		t.Fatal("the chat was cut before the core did it")
	}
	run(a, cmd)
	if len(f.rewinds) != 1 || f.rewinds[0] != 2 {
		t.Fatalf("session.rewind got %v, want row 2", f.rewinds)
	}
	if n := len(a.session.Messages); n != 2 || a.session.Messages[1].Text != "a1" {
		t.Fatalf("chat=%+v", a.session.Messages)
	}
}

func TestRewind_TheCoreRefused(t *testing.T) {
	a, f := twoTurns(t)
	f.rewindErr = errors.New("session is busy")
	run(a, a.rewindToCheckpointCmd(a.rewindCheckpoints()[1]))
	if len(a.session.Messages) != 6 || !strings.Contains(screen(a), "session is busy") {
		t.Fatalf("a refused rewind must leave the chat whole and say why:\n%s", screen(a))
	}
}

func TestFork_FindsTheMessageInTheCoresChat(t *testing.T) {
	a, f := twoTurns(t)
	if cmd := a.forkAtCheckpointCmd(a.rewindCheckpoints()[0]); cmd != nil {
		t.Fatal("a branch before the first message is an empty chat")
	}
	run(a, a.forkAtCheckpointCmd(a.rewindCheckpoints()[1]))
	if f.forkedSessionID != "sess-1" || f.forkedIndex != 2 {
		t.Fatalf("fork of %q at %d, want row 2", f.forkedSessionID, f.forkedIndex)
	}
	if a.currentSessionID != "forked-session-id" {
		t.Fatalf("open=%q", a.currentSessionID)
	}
}

// A chat from before turns had names is found by its place among the messages.
func TestQuestionFind_WithoutATurnID(t *testing.T) {
	rows := []sessionfile.UIMessage{{Role: "user", Text: "x"}, {Role: "assistant"}, {Role: "user", Text: " x "}, {Role: "user", Text: "y"}}
	if i, err := (question{nth: 1, text: "x"}).find(rows); err != nil || i != 2 {
		t.Fatalf("row=%d err=%v", i, err)
	}
	if _, err := (question{nth: 2, text: "x"}).find(rows); err == nil {
		t.Fatal("another message was taken for it")
	}
	if _, err := (question{turnID: "t9", nth: 0, text: "x"}).find(rows); err == nil {
		t.Fatal("a message the core does not have was found")
	}
}
