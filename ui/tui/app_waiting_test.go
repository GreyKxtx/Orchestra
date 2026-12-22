package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
)

func oneTurnChat() *rpcclient.SessionGetResult {
	return &rpcclient.SessionGetResult{HistoryLen: 2, UIMessages: []sessionfile.UIMessage{ask("t1", "one"), answer("t1", "a1")}}
}

// The core is started again after a change of provider, model or MCP server. A
// message sent meanwhile was answered "echo: …" and gone when the core was up.
func TestSubmit_WhileTheCoreStartsTheMessageWaits(t *testing.T) {
	a, f := openChat(t, oneTurnChat())
	a.cfg.Binary = "orchestra"
	_ = a.respawnRPCCmd() // not run: it would start a process
	run(a, a.submitUserMessage("do not lose me"))
	run(a, a.submitUserMessage("nor me"))
	if got := screen(a); strings.Contains(got, "echo:") {
		t.Fatalf("answered without a core:\n%s", got)
	}
	a.rpc = f // rpcSpawnedMsg
	run(a, a.startCoreSession())
	if len(f.sessionMessages) != 1 || f.sessionMessages[0].Query != "do not lose me" || f.sessionMessages[0].SessionID != "sess-1" {
		t.Fatalf("sent: %+v", f.sessionMessages)
	}
	if !slices.Equal(a.msgQueue, []string{"nor me"}) || !strings.Contains(screen(a), "do not lose me") {
		t.Fatalf("queue %v, screen:\n%s", a.msgQueue, screen(a))
	}
}

func TestSubmit_ACoreThatDoesNotStartGivesTheMessageBack(t *testing.T) {
	a, _ := openChat(t, oneTurnChat())
	a.cfg.Binary = "orchestra"
	_ = a.respawnRPCCmd()
	run(a, a.submitUserMessage("first"))
	a.Update(rpcSpawnedMsg{err: errors.New("no such file")})
	if got := a.input.Value(); got != "first" || len(a.msgQueue) != 0 {
		t.Fatalf("input %q, queue %v", got, a.msgQueue)
	}
	// And one sent after it is not kept for a start nobody has asked for.
	a.input.Reset()
	run(a, a.submitUserMessage("second"))
	if got := a.input.Value(); got != "second" || len(a.msgQueue) != 0 {
		t.Fatalf("input %q, queue %v", got, a.msgQueue)
	}
}

func TestSubmit_AChatThatDoesNotOpenGivesTheMessageBack(t *testing.T) {
	a, _ := openChat(t, oneTurnChat())
	_ = a.startCoreSession()
	run(a, a.submitUserMessage("first"))
	a.input.SetValue("being typed")
	a.Update(coreSessionStartedMsg{asked: "sess-1", err: errors.New("session store is locked")})
	if got := a.input.Value(); got != "first\n\nbeing typed" || len(a.msgQueue) != 0 {
		t.Fatalf("input %q, queue %v", got, a.msgQueue)
	}
}

// The chat a rewind leaves took the place of the one on screen, and with it of
// the turn that had begun meanwhile.
func TestRewind_WhatIsSentMeanwhileGoesAfterIt(t *testing.T) {
	for _, refused := range []error{nil, errors.New("session is busy")} {
		a, f := openChat(t, &rpcclient.SessionGetResult{HistoryLen: 4, UIMessages: []sessionfile.UIMessage{
			ask("t1", "one"), answer("t1", "a1"), ask("t2", "two"), answer("t2", "a2"),
		}})
		f.afterRewind = oneTurnChat()
		rewind := a.rewindToCheckpointCmd(a.rewindCheckpoints()[1])
		result := rewind().(sessionRewindResultMsg) // the core has done it; the App has not heard
		result.err = refused
		run(a, a.submitUserMessage("three"))
		run(a, a.submitUserMessage("four"))
		if len(f.sessionMessages) != 0 {
			t.Fatalf("sent into a chat that is being cut: %+v", f.sessionMessages)
		}
		_, cmd := a.Update(result)
		run(a, cmd)
		if len(f.sessionMessages) != 1 || f.sessionMessages[0].Query != "three" || !slices.Equal(a.msgQueue, []string{"four"}) {
			t.Fatalf("refused %v: sent %+v, queue %v", refused, f.sessionMessages, a.msgQueue)
		}
		a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, SessionID: "sess-1", TurnID: "t3"})
		a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventMessageDelta, SessionID: "sess-1", TurnID: "t3", Step: 1, Content: "the answer"})
		if got := screen(a); !strings.Contains(got, "three") || !strings.Contains(got, "the answer") {
			t.Fatalf("refused %v: the turn is not on screen:\n%s", refused, got)
		}
	}
}

func TestResume_WaitsForARewind(t *testing.T) {
	a, f := openChat(t, oneTurnChat())
	a.resumableTurnID = "t1"
	_ = a.rewindToCheckpointCmd(a.rewindCheckpoints()[0])
	run(a, a.cmdResumeTurn())
	if len(f.sessionMessages) != 0 || a.resumableTurnID != "t1" {
		t.Fatalf("resumed in a chat that is being cut: %+v", f.sessionMessages)
	}
}

// A stopped turn's last word is the edits it leaves. Another chat may be on its
// way by then, one the core has not opened yet.
func TestEvents_OfAnotherChatWhileOneIsOpened(t *testing.T) {
	left := rpcclient.Event{Kind: rpcclient.EventPendingOps, SessionID: "sess-1", TurnID: "t1", PendingOps: &rpcclient.PendingOpsPayload{
		Ops:  []map[string]any{{"op": "file.write_atomic", "path": "other.go"}},
		Diff: []rpcclient.FileDiff{{Path: "other.go", Before: "a", After: "b"}},
	}}
	a, _ := openChat(t, oneTurnChat())
	open := a.loadSession("sess-2")
	a.handleRPCEvent(left)
	run(a, open)
	if a.session.HasDiff() || a.review.HasPendingOps() {
		t.Error("the edits of sess-1 are in sess-2")
	}

	a, _ = openChat(t, oneTurnChat())
	_ = a.executePaletteCmd("/clear") // a new chat has no name yet
	a.handleRPCEvent(left)
	if a.session.HasDiff() || a.review.HasPendingOps() {
		t.Error("the edits of sess-1 are in the new chat")
	}
}

// Stop before the core has named the turn, and the next message at once.
func TestTurnStarted_OfAStoppedTurnDoesNotNameTheNext(t *testing.T) {
	a, _ := openChat(t, &rpcclient.SessionGetResult{})
	a.submitUserMessage("first")
	a.turnCancelled = true
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventError, Err: "context canceled"})
	a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventAgentRunCompleted})
	a.submitUserMessage("second")
	for _, turn := range []string{"t1", "t2"} {
		a.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, SessionID: "sess-1", TurnID: turn})
	}
	var names []string
	for _, m := range a.session.Messages {
		if m.Role == state.RoleUser {
			names = append(names, m.Text+"="+m.TurnID)
		}
	}
	if !slices.Equal(names, []string{"first=", "second=t2"}) {
		t.Fatalf("a rewind goes to another message: %v", names)
	}
}
