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

	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/trajectory"
	"github.com/orchestra/orchestra/llm"
)

// A session's history has one writer at a time: a turn, a compaction, or the
// deletion of the chat. These are the tests of what happens when the second
// comes while the first is at work.

// stallLLM answers a compaction request with a summary and any other with a
// final. The first request whose text has the word stalls until the gate
// opens; one that is cancelled takes slowStop to come back, as a client in the
// middle of a stream does.
type stallLLM struct {
	word     string
	slowStop time.Duration
	gate     chan struct{}
	waiting  chan struct{}

	mu      sync.Mutex
	stalled bool
}

func newStallLLM(word string) *stallLLM {
	return &stallLLM{word: word, gate: make(chan struct{}), waiting: make(chan struct{})}
}

func (g *stallLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (g *stallLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	last := req.Messages[len(req.Messages)-1].Content
	g.mu.Lock()
	stall := !g.stalled && strings.Contains(last, g.word)
	g.stalled = g.stalled || stall
	g.mu.Unlock()
	if stall {
		close(g.waiting)
		select {
		case <-g.gate:
		case <-ctx.Done():
			time.Sleep(g.slowStop)
			return nil, ctx.Err()
		}
	}
	if strings.Contains(last, compactionWords) {
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "the short of it"}}, nil
	}
	return finalText("done"), nil
}

const compactionWords = "Conversation history to compress"

// newTalkedCore is a core with a session that has said enough to be compacted.
func newTalkedCore(t *testing.T, client llm.Client) (h *RPCHandler, id string) {
	t.Helper()
	_, h = setupInitializedCore(t, t.TempDir(), client)
	id = startSession(t, h.core)
	sess, err := h.core.sessions.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	sess.Lock()
	defer sess.Unlock()
	for i := 0; i < 40; i++ {
		sess.AppendHistory([]llm.Message{
			{Role: llm.RoleUser, Content: "question " + strings.Repeat("x", 4000)},
			{Role: llm.RoleAssistant, Content: "answer " + strings.Repeat("y", 4000)},
		})
	}
	if err := sess.Snapshot(h.core.workspaceRoot); err != nil {
		t.Fatal(err)
	}
	return h, id
}

func rpc(h *RPCHandler, method string, params any) (any, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return h.Handle(context.Background(), method, raw)
}

func historyOf(t *testing.T, h *RPCHandler, id string) []llm.Message {
	t.Helper()
	res, err := rpc(h, "session.history", SessionHistoryParams{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return res.(*SessionHistoryResult).Messages
}

// begin runs an RPC in the background and waits until the model holds it.
func begin(t *testing.T, g *stallLLM, h *RPCHandler, method string, params any) chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := rpc(h, method, params)
		done <- err
	}()
	select {
	case <-g.waiting:
	case err := <-done:
		t.Fatalf("%s ended before it reached the model: %v", method, err)
	case <-time.After(20 * time.Second):
		t.Fatalf("%s never reached the model", method)
	}
	return done
}

func settled(t *testing.T, what string, done chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("%s never ended", what)
		return nil
	}
}

// A message sent while /compact was summarising ran beside it, and the summary
// of the older history then replaced everything the turn had added.
func TestSessionCompact_NoTurnRunsBesideIt(t *testing.T) {
	g := newStallLLM(compactionWords)
	h, id := newTalkedCore(t, g)
	before := len(historyOf(t, h, id))
	done := begin(t, g, h, "session.compact", SessionCompactParams{SessionID: id})

	_, err := rpc(h, "session.message", SessionMessageParams{SessionID: id, Content: "remember this", Mode: "build"})
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Errorf("a message during the compaction: %v, want a busy session", err)
	}
	if _, stale := coresession.CheckTurnLock(h.core.workspaceRoot, id); stale {
		t.Error("the compaction's lock is stale")
	}
	if info, _ := coresession.CheckTurnLock(h.core.workspaceRoot, id); info == nil {
		t.Error("another core of this project sees no work on the session during the compaction")
	}
	close(g.gate)
	if err := settled(t, "session.compact", done); err != nil {
		t.Fatal(err)
	}
	after := historyOf(t, h, id)
	if len(after) > before || !strings.Contains(after[0].Content, "the short of it") {
		t.Fatalf("%d messages after the compaction, %d before", len(after), before)
	}
	// And the session is free again.
	if _, err := rpc(h, "session.message", SessionMessageParams{SessionID: id, Content: "remember this", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
	said := false
	for _, m := range historyOf(t, h, id) {
		said = said || strings.Contains(m.Content, "remember this")
	}
	if !said {
		t.Fatal("the message after the compaction is not in the history")
	}
}

// session.cancel had nothing to cancel: the session was not busy.
func TestSessionCompact_CanBeCancelled(t *testing.T) {
	g := newStallLLM(compactionWords)
	h, id := newTalkedCore(t, g)
	before := len(historyOf(t, h, id))
	done := begin(t, g, h, "session.compact", SessionCompactParams{SessionID: id})
	if _, err := rpc(h, "session.cancel", SessionCancelParams{SessionID: id}); err != nil {
		t.Fatal(err)
	}
	if err := settled(t, "the cancelled compaction", done); err == nil {
		t.Fatal("a cancelled compaction reported success")
	}
	if got := len(historyOf(t, h, id)); got != before {
		t.Fatalf("%d messages after a cancelled compaction, want the %d there were", got, before)
	}
	if _, err := rpc(h, "session.message", SessionMessageParams{SessionID: id, Content: "go on", Mode: "build"}); err != nil {
		t.Fatalf("the session is stuck after a cancelled compaction: %v", err)
	}
}

// A turn another process is finishing on this session will write its history
// when it ends, over whatever was compacted meanwhile.
func TestSessionCompact_RefusedWhileAnotherProcessWorksOnTheSession(t *testing.T) {
	h, id := newTalkedCore(t, newStallLLM("nothing stalls"))
	holdElsewhere(t, h, id)
	before := len(historyOf(t, h, id))
	if _, err := rpc(h, "session.compact", SessionCompactParams{SessionID: id}); err == nil {
		t.Fatal("compacted a session another process is working on")
	}
	if got := len(historyOf(t, h, id)); got != before {
		t.Fatalf("%d messages, want %d", got, before)
	}
}

// holdElsewhere makes the session's turn lock another live process's.
func holdElsewhere(t *testing.T, h *RPCHandler, id string) {
	t.Helper()
	data, _ := json.Marshal(coresession.TurnLockInfo{PID: os.Getppid(), StartedAt: time.Now().UTC()})
	p := filepath.Join(h.core.workspaceRoot, ".orchestra", "sessions", id+".turn.lock")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A compaction that could not be saved was reported as done; the old history
// came back with the next start of the core.
func TestSessionCompact_SaysWhenItCannotSave(t *testing.T) {
	h, id := newTalkedCore(t, newStallLLM("nothing stalls"))
	before := len(historyOf(t, h, id))
	snapshot := filepath.Join(h.core.workspaceRoot, ".orchestra", "sessions", id+".json")
	if err := os.Remove(snapshot); err != nil {
		t.Fatal(err)
	}
	// Nothing can be renamed over a directory with something in it.
	if err := os.MkdirAll(filepath.Join(snapshot, "in-the-way"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := rpc(h, "session.compact", SessionCompactParams{SessionID: id}); err == nil {
		t.Fatal("a compaction that was not saved was reported as done")
	}
	if got := len(historyOf(t, h, id)); got != before {
		t.Fatalf("the failed compaction left %d messages, want the %d there were", got, before)
	}
}

func sessionFiles(t *testing.T, h *RPCHandler, id string) []string {
	t.Helper()
	var left []string
	for _, p := range []string{
		filepath.Join(h.core.workspaceRoot, ".orchestra", "sessions", id+".json"),
		trajectory.Path(h.core.workspaceRoot, id),
		filepath.Join(h.core.workspaceRoot, ".orchestra", "sessions", id+".turn.lock"),
		filepath.Join(h.core.workspaceRoot, ".orchestra", "memory", "sessions", id+".md"),
		filepath.Join(h.core.workspaceRoot, ".orchestra", "memory", "sessions", id+".turns.md"),
	} {
		if _, err := os.Stat(p); err == nil {
			left = append(left, filepath.Base(p))
		}
	}
	return left
}

// Deleting a chat in the middle of its turn: the turn was told to stop but not
// waited for, and as it ended it wrote the chat back (or, on Windows, its open
// log made the deletion fail).
func TestSessionClose_ADeletedChatStaysDeleted(t *testing.T) {
	g := newStallLLM("hold")
	g.slowStop = 300 * time.Millisecond
	_, h := setupInitializedCore(t, t.TempDir(), g)
	id := startSession(t, h.core)
	done := begin(t, g, h, "session.message", SessionMessageParams{SessionID: id, Content: "hold this", Mode: "build"})

	if _, err := rpc(h, "session.close", SessionCloseParams{SessionID: id}); err != nil {
		t.Fatalf("session.close: %v", err)
	}
	if err := settled(t, "the cancelled turn", done); err == nil {
		t.Fatal("the turn of a deleted chat succeeded")
	}
	if left := sessionFiles(t, h, id); len(left) != 0 {
		t.Fatalf("the deleted chat is back: %v", left)
	}
	if _, err := rpc(h, "session.get", SessionGetParams{SessionID: id}); err == nil {
		t.Fatal("session.get finds the deleted chat")
	}
}

// A turn that does not stop keeps its chat: the deletion says so, nothing is
// lost, and the next attempt succeeds.
func TestSessionClose_ATurnThatWillNotStopKeepsTheChat(t *testing.T) {
	wait := sessionCloseWait
	sessionCloseWait = 50 * time.Millisecond
	t.Cleanup(func() { sessionCloseWait = wait })
	g := newStallLLM("hold")
	g.slowStop = 1500 * time.Millisecond
	_, h := setupInitializedCore(t, t.TempDir(), g)
	id := startSession(t, h.core)
	done := begin(t, g, h, "session.message", SessionMessageParams{SessionID: id, Content: "hold this", Mode: "build"})

	if _, err := rpc(h, "session.close", SessionCloseParams{SessionID: id}); err == nil {
		t.Fatal("session.close reported success with the turn still running")
	}
	_ = settled(t, "the cancelled turn", done)
	snap, err := sessionfile.Load(h.core.workspaceRoot, id)
	if err != nil {
		t.Fatalf("the chat that could not be deleted is not whole: %v", err)
	}
	if len(snap.UIMessages) == 0 || len(snap.History) == 0 {
		t.Fatalf("the chat lost its last turn: %d UI messages, %d in the history", len(snap.UIMessages), len(snap.History))
	}
	if _, err := rpc(h, "session.close", SessionCloseParams{SessionID: id}); err != nil {
		t.Fatalf("the second session.close: %v", err)
	}
	if left := sessionFiles(t, h, id); len(left) != 0 {
		t.Fatalf("left after the deletion: %v", left)
	}
}

// The turn of a chat may be finishing in another process, which cannot be
// stopped from here and writes the chat back when it ends.
func TestSessionClose_RefusedWhileAnotherProcessWorksOnTheSession(t *testing.T) {
	h, id := newTalkedCore(t, newStallLLM("nothing stalls"))
	holdElsewhere(t, h, id)
	if _, err := rpc(h, "session.close", SessionCloseParams{SessionID: id}); err == nil {
		t.Fatal("deleted a chat another process is working on")
	}
	if _, err := rpc(h, "session.get", SessionGetParams{SessionID: id}); err != nil {
		t.Fatalf("the chat is gone: %v", err)
	}
}
