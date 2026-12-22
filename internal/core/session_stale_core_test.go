package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/ops"
)

// Two cores work on one project — the TUI's and the extension's, or a detached
// one that is finishing its turn — and each keeps the chats it opened in
// memory. A core that has not looked since used to write its old copy over what
// the other had saved.

// staleCore is a chat with one answered message that core b opened, and that
// core a went on with after that: b's copy lacks THE PAID ANSWER.
func staleCore(t *testing.T) (b *Core, root, sid string) {
	t.Helper()
	a, root := recordCore(t, &scriptedLLM{steps: []step{{text: "first answer"}, {text: "THE PAID ANSWER"}}})
	sid = startSession(t, a)
	ask(t, a, sid, "one")
	b, _ = setupInitializedCore(t, root, &scriptedLLM{})
	getSession(t, b, sid)
	ask(t, a, sid, "two")
	return b, root, sid
}

func ask(t *testing.T, c *Core, sid, content string) {
	t.Helper()
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: content, Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
}

func onDisk(t *testing.T, root, sid string) *sessionfile.Snapshot {
	t.Helper()
	snap, err := sessionfile.Load(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestStaleCore_UISyncKeepsTheOthersAnswer(t *testing.T) {
	b, root, sid := staleCore(t)
	history := len(onDisk(t, root, sid).History)
	notice := sessionfile.UIMessage{Role: "system", SystemKind: "info", Text: "a TUI notice"}
	if _, err := b.SessionUISync(SessionUISyncParams{SessionID: sid, UIMessages: []sessionfile.UIMessage{notice}}); err != nil {
		t.Fatal(err)
	}
	snap := onDisk(t, root, sid)
	got := shape(snap.UIMessages)
	for _, want := range []string{"THE PAID ANSWER", "a TUI notice"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in the chat:\n%s", want, got)
		}
	}
	if len(snap.History) != history {
		t.Errorf("history went from %d messages to %d", history, len(snap.History))
	}
}

func TestStaleCore_RewindCutsTheChatAsItIsNow(t *testing.T) {
	b, root, sid := staleCore(t)
	second := -1
	for i, m := range onDisk(t, root, sid).UIMessages {
		if m.Text == "two" {
			second = i
		}
	}
	if _, err := b.SessionRewind(SessionRewindParams{SessionID: sid, UIMessageIndex: second}); err != nil {
		t.Fatal(err)
	}
	if got := shape(onDisk(t, root, sid).UIMessages); !strings.Contains(got, "first answer") || !strings.Contains(got, "two") || strings.Contains(got, "THE PAID ANSWER") {
		t.Errorf("the chat after the rewind:\n%s", got)
	}
}

func TestStaleCore_ForkCopiesTheChatAsItIsNow(t *testing.T) {
	b, root, sid := staleCore(t)
	res, err := b.SessionFork(SessionForkParams{SessionID: sid, UIMessageIndex: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := shape(onDisk(t, root, res.SessionID).UIMessages); !strings.Contains(got, "first answer") {
		t.Errorf("the branch:\n%s", got)
	}
}

// The TUI accepts an edit of one chat with ops.apply, which then settles the
// pending edits of every chat its core holds.
func TestStaleCore_AcceptingInOneChatKeepsAnothers(t *testing.T) {
	a, root := recordCore(t, &scriptedLLM{named: map[string][]step{
		"edit a.txt": {
			{text: "Editing.", calls: calls(aCall("c1", "edit", `{"path":"a.txt","search":"alpha","replace":"beta"}`))},
			{text: "Edited."},
		},
		"and now?": {{text: "THE PAID ANSWER"}},
	}})
	sid := startSession(t, a)
	if _, err := a.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "edit a.txt", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
	b, _ := setupInitializedCore(t, root, &scriptedLLM{})
	if !getSession(t, b, sid).HasPending {
		t.Fatal("setup: the edit does not wait")
	}
	if res, err := a.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: sid}); err != nil || !res.Applied {
		t.Fatalf("%+v %v", res, err)
	}
	ask(t, a, sid, "and now?")

	op := ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: "other.txt", Content: "x\n", Conditions: ops.WriteAtomicConditions{MustNotExist: true}}
	if _, err := b.OpsApply(context.Background(), OpsApplyParams{Ops: []ops.AnyOp{{Op: op.Op, Path: op.Path, WriteAtomic: &op}}}); err != nil {
		t.Fatal(err)
	}
	if got := shape(onDisk(t, root, sid).UIMessages); !strings.Contains(got, "THE PAID ANSWER") {
		t.Errorf("the other chat after ops.apply:\n%s", got)
	}
}

// heldByAnother puts another live process's turn lock on the chat.
func heldByAnother(t *testing.T, root, sid string) {
	t.Helper()
	lock := fmt.Sprintf(`{"pid":%d,"started_at":%q}`, os.Getppid(), time.Now().UTC().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(root, ".orchestra", "sessions", sid+".turn.lock"), []byte(lock), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAnotherProcessesTurn_NothingIsWrittenUnderIt(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{named: map[string][]step{"edit a.txt": {
		{text: "Editing.", calls: calls(aCall("c1", "edit", `{"path":"a.txt","search":"alpha","replace":"beta"}`))},
		{text: "Edited."},
	}}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "edit a.txt", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, ".orchestra", "sessions", sid+".json")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(filepath.Join(root, "a.txt"))
	heldByAnother(t, root, sid)

	for name, call := range map[string]func() error{
		"ui_sync": func() error {
			_, err := c.SessionUISync(SessionUISyncParams{SessionID: sid, Title: "another name"})
			return err
		},
		"rewind": func() error {
			_, err := c.SessionRewind(SessionRewindParams{SessionID: sid})
			return err
		},
		"apply_pending": func() error {
			_, err := c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: sid})
			return err
		},
		"discard_pending": func() error {
			_, err := c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: sid})
			return err
		},
	} {
		if err := call(); err == nil || !strings.Contains(err.Error(), fmt.Sprint(os.Getppid())) {
			t.Errorf("%s: want an error that names the process, got %v", name, err)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("the chat's file was written under the other process's turn")
	}
	if now, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(now) != string(text) {
		t.Error("the edit was written under the other process's turn")
	}
	// What was refused is not left in memory either.
	got := getSession(t, c, sid)
	if got.Title == "another name" || !strings.Contains(shape(got.UIMessages), "Edited.") || !got.HasPending {
		t.Errorf("the chat now: %q, pending %v\n%s", got.Title, got.HasPending, shape(got.UIMessages))
	}
}

// The other process begins its turn after the call looked and before it saves.
// Nothing is discarded then: that turn has the edit and writes it back.
func TestSettlePending_ADiscardThatIsNotSavedIsAnError(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{named: map[string][]step{"edit a.txt": {
		{text: "Editing.", calls: calls(aCall("c1", "edit", `{"path":"a.txt","search":"alpha","replace":"beta"}`))},
		{text: "Edited."},
	}}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "edit a.txt", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
	sess, turn, err := c.openPending(sid)
	if err != nil {
		t.Fatal(err)
	}
	chosen := turn.PendingOps()
	heldByAnother(t, root, sid)
	if _, err := c.settlePending(sess, func(turn *tools.Turn) { turn.DropStaged(stillStaged(turn, chosen)) }); err == nil {
		t.Error("the edit still waits in the chat's file and the client is told that it is gone")
	}
	if !getSession(t, c, sid).HasPending {
		t.Error("the refused discard is left in memory")
	}
}

func TestRunningTurn_KeepsItsAnswerWhateverTheFileBecame(t *testing.T) {
	h := newHold()
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "THE PAID ANSWER", hold: h}}})
	sid := startSession(t, c)
	done := make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
		done <- err
	}()
	h.wait(t)
	// A core that knows nothing of revisions and turn locks.
	snap := onDisk(t, root, sid)
	snap.Title = "somebody else's"
	if err := sessionfile.Save(root, snap); err != nil {
		t.Fatal(err)
	}
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := shape(onDisk(t, root, sid).UIMessages); !strings.Contains(got, "THE PAID ANSWER") {
		t.Errorf("on disk:\n%s", got)
	}
}

// The core that finishes a turn saves it and lets go of the lock. A message
// sent in between saw the old chat, waited for nothing and began on it.
func TestSessionMessage_ReadsTheChatOnceTheTurnIsIts(t *testing.T) {
	model := &sawLLM{scriptedLLM: scriptedLLM{steps: []step{{text: "ok"}}}}
	b, root := recordCore(t, model)
	sid := startSession(t, b)
	ask(t, b, sid, "one")
	unlock, err := sessionfile.Lock(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := b.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "two", Mode: "ask"})
		done <- err
	}()
	time.Sleep(200 * time.Millisecond) // b is on its way to the turn lock
	snap := onDisk(t, root, sid)
	snap.Revision++
	snap.History = append(snap.History, llm.Message{Role: llm.RoleAssistant, Content: "SAID MEANWHILE"})
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".orchestra", "sessions", sid+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.said(), "SAID MEANWHILE") {
		t.Error("the turn began on the chat as it was before the other core's last save")
	}
}

// sawLLM keeps what the last request said.
type sawLLM struct {
	scriptedLLM
	last string
}

func (s *sawLLM) CompleteStream(ctx context.Context, req llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	raw, _ := json.Marshal(req.Messages)
	s.mu.Lock()
	s.last = string(raw)
	s.mu.Unlock()
	return s.scriptedLLM.CompleteStream(ctx, req)
}

func (s *sawLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	ch, err := s.CompleteStream(ctx, req)
	if err != nil {
		return nil, err
	}
	return llm.DrainStreamEvents(ch)
}

func (s *sawLLM) said() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}
