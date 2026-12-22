package state_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/protocol/wire"
	"github.com/orchestra/orchestra/ui/tui/state"
)

var turnStart = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// asked is a chat whose question the core is answering under id ("" while the
// core has not named the turn).
func asked(id string) *state.Session {
	s := state.NewSession()
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "question"})
	s.BeginTurn(turnStart, "build", "m")
	s.TurnStarted(id)
	return s
}

func say(s *state.Session, turnID, text string) {
	s.Event(turnStart, wire.AgentEvent{Type: "message_delta", Step: 1, TurnID: turnID, Content: text})
}

func call(s *state.Session, turnID, id string) {
	s.Event(turnStart, wire.AgentEvent{Type: "tool_call_start", Step: 1, TurnID: turnID, ToolCallID: id, ToolCallName: "read"})
}

func roles(s *state.Session) string {
	var out []string
	for _, m := range s.Messages {
		out = append(out, string(m.Role))
	}
	return strings.Join(out, " ")
}

// The turn's rows are the recorder's: what they are made of is tested there
// (internal/uimodel) and against its fixture in ui/tui.
func TestSession_TheTurnsRowsFollowTheEvents(t *testing.T) {
	s := asked("t1")
	if m := s.Messages[1]; m.Role != state.RoleAssistant || !m.Streaming || m.Mode != "build" || m.Model != "m" || !m.StartedAt.Equal(turnStart) {
		t.Fatalf("a turn that has said nothing yet must be drawn as being answered: %+v", m)
	}
	if s.Messages[0].TurnID != "t1" {
		t.Fatal("the question is not known by the turn that answers it")
	}

	say(s, "t1", "hel")
	say(s, "t1", "lo")
	if s.Messages[1].Text != "" {
		t.Fatal("a piece of a stream must not build the rows anew: Refresh does, before drawing")
	}
	s.Refresh()
	if len(s.Messages) != 2 || s.Messages[1].Text != "hello" || !s.Messages[1].Streaming {
		t.Fatalf("messages=%+v", s.Messages)
	}
	call(s, "t1", "c1")
	if tb, ok := s.FindToolBlock("c1"); !ok || tb.Status != state.ToolBlockRunning {
		t.Fatalf("call=%+v ok=%v", tb, ok)
	}
	if !s.EndTurn(turnStart.Add(time.Second), nil, false) {
		t.Fatal("the turn left an answer")
	}
	m := s.Messages[1]
	if m.Streaming || m.TurnID != "t1" || m.Duration != time.Second {
		t.Fatalf("the ended turn's answer=%+v", m)
	}
}

func TestSession_ATurnThatSaidNothingLeavesNoAnswer(t *testing.T) {
	s := asked("t1")
	if s.EndTurn(turnStart, nil, false) {
		t.Fatal("EndTurn must say that nothing was answered")
	}
	if roles(s) != "user" {
		t.Fatalf("rows=%s", roles(s))
	}

	// Why it failed is something to say.
	s = asked("t2")
	if !s.EndTurn(turnStart, errors.New("no such model"), false) {
		t.Fatal("a failure is what the turn left")
	}
	if n := s.Messages[1].Notices; len(n) != 1 || !strings.Contains(n[0].Text, "no such model") {
		t.Fatalf("notices=%+v", n)
	}
}

// What the TUI adds while a turn runs stays below what the turn had said, and
// the turn goes on where it was.
func TestSession_RowsOfTheTUIStayBelowTheRunningTurn(t *testing.T) {
	s := asked("t1")
	say(s, "t1", "one")
	s.Refresh()
	s.AddDiffFiles([]state.DiffFile{{Path: "a.go"}})
	s.AppendSystemNotice(state.SystemKindInfo, "note")
	s.Event(turnStart, wire.AgentEvent{Type: "user_message", TurnID: "t1", Content: "wait"})
	s.Event(turnStart, wire.AgentEvent{Type: "message_delta", Step: 2, TurnID: "t1", Content: "two"})
	s.EndTurn(turnStart, nil, false)
	if got, want := roles(s), "user assistant system assistant diff system"; got != want {
		t.Fatalf("rows=%s, want %s", got, want)
	}
}

func TestSession_RemovingAnEarlierDiffKeepsTheTurnInPlace(t *testing.T) {
	s := state.NewSession()
	s.AddDiffFiles([]state.DiffFile{{Path: "old.go"}})
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "question"})
	s.BeginTurn(turnStart, "build", "m")
	s.TurnStarted("t1")
	say(s, "t1", "one")
	s.Refresh()
	s.RemoveDiff()
	say(s, "t1", " two")
	s.EndTurn(turnStart, nil, false)
	if roles(s) != "user assistant" || s.Messages[0].Text != "question" || s.Messages[1].Text != "one two" {
		t.Fatalf("messages=%+v", s.Messages)
	}
}

func TestSession_WhatIsUnfoldedStaysUnfolded(t *testing.T) {
	s := asked("t1")
	call(s, "t1", "c1")
	s.Refresh()
	s.Messages[1].ToolsExpanded, s.Messages[1].ReasoningExpanded = true, true
	call(s, "t1", "c2")
	s.EndTurn(turnStart, nil, false)
	if m := s.Messages[1]; !m.ToolsExpanded || !m.ReasoningExpanded || len(m.ToolBlocks) != 2 {
		t.Fatalf("answer=%+v", m)
	}
}

// Esc closes the call at once; the core stops the turn a moment later and says
// so. None of it is the next turn's.
func TestSession_AStoppedTurnDoesNotSpeakInTheNext(t *testing.T) {
	s := asked("t1")
	say(s, "t1", "one")
	s.EndTurn(turnStart, nil, true)
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "next"})
	s.BeginTurn(turnStart, "build", "m")
	say(s, "t1", " late") // the new turn has no name yet
	s.TurnStarted("t2")
	say(s, "t1", " later")
	say(s, "t2", "two")
	s.EndTurn(turnStart, nil, false)
	last := s.Messages[len(s.Messages)-1]
	if last.Text != "two" || last.TurnID != "t2" {
		t.Fatalf("answer=%+v", last)
	}
	for _, m := range s.Messages {
		if strings.Contains(m.Text, "late") {
			t.Fatalf("a stopped turn went on in %+v", m)
		}
	}

	// Nor is it drawn in a chat opened, or cleared, meanwhile.
	s = asked("t3")
	s.Clear()
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "fresh"})
	s.BeginTurn(turnStart, "build", "m")
	say(s, "t3", "stale")
	if s.EndTurn(turnStart, nil, false) {
		t.Fatalf("messages=%+v", s.Messages)
	}
}

func TestSession_EventsWithoutATurnDrawNothing(t *testing.T) {
	s := state.NewSession()
	say(s, "t1", "orphan")
	s.ExecOutput(turnStart, wire.ExecOutputChunk{Chunk: "x"})
	s.Refresh()
	if len(s.Messages) != 0 || s.Answering() {
		t.Fatalf("messages=%+v", s.Messages)
	}
}

func TestSession_AMessageOfTheTUIIsSaidOnce(t *testing.T) {
	s := state.NewSession()
	s.AppendSystemNotice(state.SystemKindInfo, "note")
	s.AppendSystemNotice(state.SystemKindInfo, " note\n")
	s.AppendSystemNotice(state.SystemKindInfo, "")
	s.AppendSystemNotice(state.SystemKindError, "note")
	if len(s.Messages) != 2 {
		t.Fatalf("messages=%+v", s.Messages)
	}
}
