package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// waitForEvents blocks until at least n events have been delivered, or fails.
//
// Sleeping for "debounce + a bit" is what made these tests flaky: a 15ms
// margin over a 25ms timer is nothing on a loaded CI runner under -race, and
// the failure looked like a broken debouncer ("got []") rather than a slow
// machine. Polling with a deadline far larger than the timer keeps the
// assertion — the flush does happen, and it coalesces — while removing the
// dependence on how fast the machine is.
func waitForEvents(t *testing.T, mu *sync.Mutex, got *[]wire.AgentEvent, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		have := len(*got)
		mu.Unlock()
		if have >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d events arrived before the deadline; the debounced flush never fired", have, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestBuildAgentOnEvent_DebouncesMessageDelta(t *testing.T) {
	t.Setenv("ORCH_STREAM_DEBOUNCE_MS", "25")

	var mu sync.Mutex
	var got []wire.AgentEvent
	notify := func(_ string, params any) {
		mu.Lock()
		got = append(got, params.(wire.AgentEvent))
		mu.Unlock()
	}
	onEvent, _ := buildAgentOnEvent(notify, EventEnvelope{TurnID: "t1"})

	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: "hel"}})
	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: "lo"}})

	mu.Lock()
	n := len(got)
	mu.Unlock()
	if n != 0 {
		t.Fatalf("expected no immediate notify, got %d", n)
	}

	waitForEvents(t, &mu, &got, 1)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("got %d notifications, want 1 batched", len(got))
	}
	if got[0].Content != "hello" {
		t.Fatalf("content=%q", got[0].Content)
	}
}

func TestBuildAgentOnEvent_DebounceFlushesOnToolBoundary(t *testing.T) {
	t.Setenv("ORCH_STREAM_DEBOUNCE_MS", "500")

	var mu sync.Mutex
	var got []wire.AgentEvent
	onEvent, _ := buildAgentOnEvent(func(_ string, params any) {
		mu.Lock()
		got = append(got, params.(wire.AgentEvent))
		mu.Unlock()
	}, EventEnvelope{TurnID: "t1"})

	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: "x"}})
	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{
		Kind:         llm.StreamEventToolCallStart,
		ToolCallID:   "c1",
		ToolCallName: "read",
	}})

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("got %d notifications, want 2 (flushed delta + tool start)", len(got))
	}
	if got[0].Type != "message_delta" || got[0].Content != "x" {
		t.Fatalf("first=%+v", got[0])
	}
	if got[1].Type != "tool_call_start" {
		t.Fatalf("second=%+v", got[1])
	}
}

func TestBuildAgentOnEvent_DebounceSeparateReasoning(t *testing.T) {
	t.Setenv("ORCH_STREAM_DEBOUNCE_MS", "25")

	var mu sync.Mutex
	var got []wire.AgentEvent
	onEvent, _ := buildAgentOnEvent(func(_ string, params any) {
		mu.Lock()
		got = append(got, params.(wire.AgentEvent))
		mu.Unlock()
	}, EventEnvelope{TurnID: "t1"})

	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventReasoningDelta, Content: "a"}})
	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventReasoningDelta, Content: "b"}})

	// Nothing may be delivered before the timer fires: reasoning is debounced
	// on its own channel, not passed straight through.
	mu.Lock()
	immediate := len(got)
	mu.Unlock()
	if immediate != 0 {
		t.Fatalf("expected no immediate notify, got %d", immediate)
	}

	waitForEvents(t, &mu, &got, 1)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].Type != "reasoning_delta" || got[0].Content != "ab" {
		t.Fatalf("got %+v", got)
	}
}

// slowTextTurn is a turn whose text the debouncer's timer has taken and is
// still handing on: what it is written to first is slow. next runs meanwhile;
// slowTextTurn returns the chat's rows once both are done.
func slowTextTurn(t *testing.T, text string, next func(onEvent func(agent.AgentEvent), flush func(), rec *turnRecord)) string {
	t.Helper()
	t.Setenv("ORCH_STREAM_DEBOUNCE_MS", "5")
	sess := coresession.NewWithID("s")
	rec := newTurnRecord(sess, "t1")
	slow, taken, handed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	onEvent, flush := buildAgentOnEvent(func(method string, params any) {
		isText := params.(wire.AgentEvent).Type == wire.EventMessageDelta
		if isText {
			close(taken)
			<-slow
		}
		rec.tee(nil)(method, params)
		if isText {
			close(handed)
		}
	}, EventEnvelope{SessionID: "s", TurnID: "t1"})
	onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: text}})
	<-taken
	done := make(chan struct{})
	go func() { defer close(done); next(onEvent, flush, rec) }()
	select {
	case <-done: // it overtook the text
	case <-time.After(100 * time.Millisecond): // it waits for it
	}
	close(slow)
	<-done
	<-handed
	return shape(sess.UIMessages())
}

func TestDebounce_StoppedTurnKeepsTheTextTheTimerIsSending(t *testing.T) {
	got := slowTextTurn(t, "last words", func(_ func(agent.AgentEvent), flush func(), rec *turnRecord) {
		flush()
		rec.finish(context.Canceled, true)
	})
	if !strings.Contains(got, "last words") {
		t.Fatalf("the chat is\n%s", got)
	}
}

func TestDebounce_TextStaysBeforeTheCallThatFollowedIt(t *testing.T) {
	got := slowTextTurn(t, "Let me read it.", func(onEvent func(agent.AgentEvent), flush func(), rec *turnRecord) {
		onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: "c1", ToolCallName: "read"}})
	})
	text, call := strings.Index(got, "Let me read it."), strings.Index(got, "[read")
	if text < 0 || call < 0 || text > call {
		t.Fatalf("the chat is\n%s", got)
	}
}
