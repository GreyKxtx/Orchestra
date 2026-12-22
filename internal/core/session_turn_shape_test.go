package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/trajectory"
	"github.com/orchestra/orchestra/llm"
)

// What session.message does around the agent's run, written down before the
// method was split into its phases: the order it ends in, whose cancellation
// reaches what, what is left after a refusal, and the answer's fields.

// funcLLM answers with a function, one request at a time.
type funcLLM struct {
	mu    sync.Mutex
	calls int
	fn    func(ctx context.Context, call int, req llm.CompleteRequest) (*llm.CompleteResponse, error)
}

func (f *funcLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (f *funcLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	f.mu.Unlock()
	return f.fn(ctx, n, req)
}

func lastText(req llm.CompleteRequest) string { return req.Messages[len(req.Messages)-1].Content }

// A turn ends from the inside out: its children, its log and its trace are
// closed, its overlay settled and the core's shared state released before the
// session reads as idle; the other processes hear of it last. The test takes
// the session's lock during the turn's last model call — the memory note — so
// the turn stops at the point where it would become idle.
func TestSessionMessage_EndsFromTheInsideOut(t *testing.T) {
	var c *Core
	var sess *coresession.Session
	held := make(chan struct{})
	client := &funcLLM{fn: func(_ context.Context, n int, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
		switch {
		case strings.Contains(lastText(req), "Summarize the completed work"):
			sess.Lock()
			close(held)
			return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "note"}}, nil
		case n == 1:
			return toolCall("write", `{"path":"a.txt","content":"hello\n"}`), nil
		}
		return finalText("done"), nil
	}}
	c, _ = setupInitializedCore(t, t.TempDir(), client)
	id := startSession(t, c)
	var err error
	if sess, err = c.sessions.Get(id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: "write it", Mode: "build", Apply: true})
		done <- err
	}()
	select {
	case <-held:
	case err := <-done:
		t.Fatalf("the turn ended without its memory note: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the turn never came to its memory note")
	}

	deadline := time.Now().Add(20 * time.Second)
	for c.turns.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if c.turns.Load() != 0 {
		t.Error("the turn waits for its session with the core's shared state still held")
	}
	if !sess.IsBusy() {
		t.Error("the session is idle before the turn has ended")
	}
	events, _, rerr := trajectory.Read(c.workspaceRoot, id)
	if rerr != nil || len(events) == 0 || events[len(events)-1].Type != trajectory.TypeTurnEnd {
		t.Errorf("the log does not end with the turn's end by the time the shared state is free: %d events, %v", len(events), rerr)
	}
	if info, _ := coresession.CheckTurnLock(c.workspaceRoot, id); info == nil {
		t.Error("another process may begin a turn while this one is ending")
	}
	sess.Unlock()
	if err := settled(t, "the turn", done); err != nil {
		t.Fatal(err)
	}
	sess.Lock()
	busy := sess.IsBusy()
	sess.Unlock()
	if busy {
		t.Error("the session is busy after its turn")
	}
	if info, _ := coresession.CheckTurnLock(c.workspaceRoot, id); info != nil {
		t.Error("the turn left its lock behind")
	}
}

// session.cancel stops the turn, not the preparation of it: the router's call
// has the request's context, and the turn it chose then ends as cancelled.
func TestSessionMessage_CancelReachesTheRunNotTheRouter(t *testing.T) {
	routing, cancelled := make(chan struct{}), make(chan struct{})
	client := &funcLLM{fn: func(ctx context.Context, n int, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
		if n == 1 {
			close(routing)
			<-cancelled
			if err := ctx.Err(); err != nil {
				t.Errorf("the router's call was cancelled: %v", err)
			}
			return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: `{"mode":"build","confidence":0.9,"reason":"edits"}`}}, nil
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return finalText("done"), nil
	}}
	c, _ := setupInitializedCore(t, t.TempDir(), client)
	id := startSession(t, c)
	done := make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: "change it", Mode: "agent"})
		done <- err
	}()
	<-routing
	if err := c.SessionCancel(SessionCancelParams{SessionID: id}); err != nil {
		t.Fatal(err)
	}
	close(cancelled)
	if err := settled(t, "the cancelled turn", done); err == nil {
		t.Fatal("the cancelled turn succeeded")
	}
}

// What is refused before the turn begins leaves the chat alone; a turn that
// could not be launched keeps the user's message, which had begun it, and why
// nothing came of it. Either way the session is free.
func TestSessionMessage_ARefusalLeavesTheSessionFree(t *testing.T) {
	c := newChatCore(t, &funcLLM{fn: func(context.Context, int, llm.CompleteRequest) (*llm.CompleteResponse, error) {
		return finalText("done"), nil
	}})
	id := startSession(t, c)
	sess, err := c.sessions.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		params   SessionMessageParams
		messages int
	}{
		{"nothing said", SessionMessageParams{Mode: "build"}, 0},
		{"no such mode", SessionMessageParams{Content: "hello", Mode: "no-such-mode"}, 0},
		{"no such output", SessionMessageParams{Content: "hello", Mode: "build", ApplyOutput: "paper"}, 0},
		{"a patch and a write", SessionMessageParams{Content: "hello", Mode: "build", ApplyOutput: "patch", Apply: true}, 0},
		{"no such profile", SessionMessageParams{Content: "hello", Mode: "build", Profile: "no-such-profile"}, 2},
	} {
		tc.params.SessionID = id
		if _, err := c.SessionMessage(context.Background(), tc.params); err == nil {
			t.Fatalf("%s: accepted", tc.name)
		}
		sess.Lock()
		ui, busy := len(sess.UIMessages()), sess.IsBusy()
		sess.Unlock()
		if ui != tc.messages || busy {
			t.Errorf("%s: %d messages in the chat, want %d; busy %v", tc.name, ui, tc.messages, busy)
		}
		if info, _ := coresession.CheckTurnLock(c.workspaceRoot, id); info != nil {
			t.Errorf("%s: the turn lock is left", tc.name)
		}
	}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: "hello", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
}

// The answer of a turn: the routed mode, the cost of the session so far, why
// it stopped, and in patch mode the patch instead of the write.
func TestSessionMessage_Answer(t *testing.T) {
	usage := func(r *llm.CompleteResponse) *llm.CompleteResponse {
		r.Usage = &llm.TokenUsage{PromptTokens: 1_000_000, TotalTokens: 1_000_000}
		return r
	}
	priced := func(cfg *config.ProjectConfig) {
		cfg.LLM.Provider, cfg.LLM.Model = "vllm", "m"
		cfg.Pricing = config.PricingConfig{"vllm": {"m": {InputPer1M: 2}}}
	}
	message := func(t *testing.T, c *Core, id string, p SessionMessageParams) *SessionMessageResult {
		t.Helper()
		p.SessionID = id
		res, err := c.SessionMessage(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	t.Run("routed and priced", func(t *testing.T) {
		c := newChatCore(t, &funcLLM{fn: func(_ context.Context, _ int, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
			if len(req.Tools) == 0 {
				return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: `{"mode":"build","confidence":0.9,"reason":"edits"}`}}, nil
			}
			return usage(finalText("done")), nil
		}}, priced)
		id := startSession(t, c)
		first := message(t, c, id, SessionMessageParams{Content: "change it", Mode: "agent"})
		if first.RoutedFrom != "agent" || first.EffectiveMode != "build" || first.StopReason != "completed" || first.TurnID == "" {
			t.Fatalf("answer: %+v", first)
		}
		second := message(t, c, id, SessionMessageParams{Content: "again", Mode: "build"})
		if second.RoutedFrom != "" {
			t.Fatalf("a turn nobody routed says it was, from %q", second.RoutedFrom)
		}
		one, two := first.Usage.CostUSD, second.Usage.CostUSD
		if one <= 0 || two <= 0 || first.SessionCostUSD != one || second.SessionCostUSD != one+two {
			t.Fatalf("the turns cost %v and %v; the session %v, then %v", one, two, first.SessionCostUSD, second.SessionCostUSD)
		}
	})

	t.Run("out of steps", func(t *testing.T) {
		c := newChatCore(t, &funcLLM{fn: func(_ context.Context, n int, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
			args, _ := json.Marshal(map[string]any{"path": ".", "limit": n + 1})
			return toolCall("ls", string(args)), nil
		}})
		res := message(t, c, startSession(t, c), SessionMessageParams{Content: "look around", Mode: "build", MaxSteps: 2})
		if res.StopReason != "max_steps" || !res.MaxStepsExceeded {
			t.Fatalf("stop reason %q, exceeded %v", res.StopReason, res.MaxStepsExceeded)
		}
	})

	t.Run("as a patch", func(t *testing.T) {
		c := newChatCore(t, &funcLLM{fn: func(_ context.Context, n int, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
			if n == 1 {
				return toolCall("write", `{"path":"a.txt","content":"hello\n"}`), nil
			}
			return finalText("done"), nil
		}})
		res := message(t, c, startSession(t, c), SessionMessageParams{Content: "write it", Mode: "build", ApplyOutput: "patch"})
		if res.PatchPath == "" || res.Applied {
			t.Fatalf("patch %q, applied %v", res.PatchPath, res.Applied)
		}
		if data, err := os.ReadFile(res.PatchPath); err != nil || !strings.Contains(string(data), "+hello") {
			t.Fatalf("the patch: %q, %v", data, err)
		}
		if _, err := os.Stat(filepath.Join(c.workspaceRoot, "a.txt")); err == nil {
			t.Fatal("a turn that answers with a patch wrote the file")
		}
	})
}
