package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
)

// sessionResumeLLM plays a session turn: it stages an edit to a.txt, then —
// while hang is set — never answers, as a model does when its core is killed
// under it; resumed, it finishes.
type sessionResumeLLM struct {
	mu    sync.Mutex
	hang  bool
	hung  chan struct{}
	once  sync.Once
	calls int
	saw   []string
}

func (s *sessionResumeLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *sessionResumeLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	steps := 0
	var said strings.Builder
	for _, m := range req.Messages {
		if m.Role == llm.RoleAssistant {
			steps++
		}
		if m.Role == llm.RoleUser {
			said.WriteString(m.Content)
			said.WriteString("\n")
		}
	}
	s.mu.Lock()
	s.calls++
	s.saw = append(s.saw, said.String())
	hang := s.hang
	s.mu.Unlock()
	if steps == 0 {
		return toolCall("edit", `{"path":"a.txt","search":"a0","replace":"a1"}`), nil
	}
	if hang {
		s.once.Do(func() { close(s.hung) })
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return finalText("a.txt changed"), nil
}

func awaitSessionCrashPoint(t *testing.T, root, sessionID string, client *sessionResumeLLM) (string, []byte) {
	t.Helper()
	select {
	case <-client.hung:
	case <-time.After(20 * time.Second):
		t.Fatal("the model never reached the crash point")
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		cp, err := checkpoint.LatestWhere(root, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == sessionID })
		if err == nil && len(cp.History) >= 2 && len(cp.Staged) == 1 {
			if data, err := os.ReadFile(checkpoint.Path(root, cp.RunID)); err == nil {
				return cp.RunID, data
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the session's checkpoint never showed the staged edit")
	return "", nil
}

// A session's turn is checkpointed like agent.run's, and session.message
// {resume} goes on from it in a new core (phase 4.6): the staged edit comes
// back, the model is told, the chat keeps one question, and the turn ends
// with the edit.
func TestSessionMessage_ResumesATurnItsCoreDidNotFinish(t *testing.T) {
	root := resumeWorkspace(t)
	first := &sessionResumeLLM{hang: true, hung: make(chan struct{})}
	c1, err := New(root, Options{LLMClient: first})
	if err != nil {
		t.Fatal(err)
	}
	start, err := c1.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	sid := start.SessionID
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c1.SessionMessage(ctx, SessionMessageParams{SessionID: sid, Content: "change a.txt", Mode: "build"})
		done <- err
	}()
	turnID, atCrash := awaitSessionCrashPoint(t, root, sid, first)
	// The process dies here; what it would still have done is undone.
	cancel()
	<-done
	c1.Close()
	if err := os.WriteFile(checkpoint.Path(root, turnID), atCrash, 0o600); err != nil {
		t.Fatal(err)
	}

	second := &sessionResumeLLM{hung: make(chan struct{})}
	c2, err := New(root, Options{LLMClient: second})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	reopened, err := c2.SessionStart(SessionStartParams{SessionID: sid})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.ResumableTurnID != turnID {
		t.Fatalf("session.start names the turn to resume: %q, want %q", reopened.ResumableTurnID, turnID)
	}
	if _, err := c2.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", AllowExec: false}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	res, err := c2.SessionGet(SessionGetParams{SessionID: sid})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.saw) == 0 || !strings.Contains(second.saw[0], "<resume_notice>") || !strings.Contains(second.saw[0], "staged edits restored: 1") {
		t.Fatalf("the model is told the turn was resumed with its edit: %q", second.saw)
	}
	users := 0
	for _, m := range res.UIMessages {
		if m.Role == "user" {
			users++
		}
	}
	if users != 1 {
		t.Fatalf("the chat keeps one question: %d user messages", users)
	}
	sess, err := c2.sessions.GetOrLoad(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	pending := false
	for _, op := range sess.CopyPending() {
		if op.Path == "a.txt" && op.WriteAtomic != nil && op.WriteAtomic.Content == "a1\n" {
			pending = true
		}
	}
	if !res.HasPending || !pending {
		t.Fatalf("the turn ends with the restored edit pending: %v %+v", res.HasPending, sess.CopyPending())
	}
	cp, err := checkpoint.Load(root, turnID)
	if err != nil || cp.Status != checkpoint.StatusDone || cp.Resumes != 1 {
		t.Fatalf("the checkpoint says the turn finished after one resume: %+v %v", cp, err)
	}
	if again, err := c2.SessionStart(SessionStartParams{SessionID: sid}); err != nil || again.ResumableTurnID != "" {
		t.Fatalf("nothing left to resume: %+v %v", again, err)
	}
	if _, err := c2.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: turnID}); err == nil {
		t.Fatal("a finished turn cannot be resumed")
	}
}

// A session resumes its own turns only; agent.run's runs are not a session's.
func TestSessionMessage_ResumesOnlyItsOwnTurns(t *testing.T) {
	root := resumeWorkspace(t)
	c, err := New(root, Options{LLMClient: &sessionResumeLLM{hung: make(chan struct{})}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := checkpoint.Save(root, &checkpoint.Checkpoint{RunID: "20260101T000000-run", ProjectRoot: root, Status: checkpoint.StatusFailed, Params: []byte(`{"query":"q"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := checkpoint.Save(root, &checkpoint.Checkpoint{RunID: "20260101T000001-other", ProjectRoot: root, Status: checkpoint.StatusFailed, Params: []byte(`{"query":"q","session_id":"other"}`)}); err != nil {
		t.Fatal(err)
	}
	start, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: start.SessionID, Resume: "last"}); err == nil || !strings.Contains(err.Error(), "no checkpoint") {
		t.Fatalf("another session's turn and a run are not this session's: %v", err)
	}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: start.SessionID, Resume: "20260101T000000-run"}); err == nil || !strings.Contains(err.Error(), "agent.run") {
		t.Fatalf("a run is named as one: %v", err)
	}
	if _, err := c.AgentRun(context.Background(), AgentRunParams{Resume: "20260101T000001-other"}); err == nil || !strings.Contains(err.Error(), "belongs to session") {
		t.Fatalf("agent.run does not resume a session's turn: %v", err)
	}
	_ = filepath.Join
}

// Where a dead turn's edits are taken from. Its session has them since every
// checkpoint is preceded by saving them there, and what the person discarded
// after the crash stays discarded. A checkpoint that does not say so is from
// before that, or the save failed: then only it has the edits.
func TestSessionMessage_ResumeTakesTheEditsFromWhereTheyAre(t *testing.T) {
	for name, tc := range map[string]struct {
		marked bool
		want   bool
	}{
		"only the checkpoint has them":    {marked: false, want: true},
		"the person discarded them since": {marked: true, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			root := resumeWorkspace(t)
			first := &sessionResumeLLM{hang: true, hung: make(chan struct{})}
			c1, err := New(root, Options{LLMClient: first})
			if err != nil {
				t.Fatal(err)
			}
			sid := startSession(t, c1)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				_, err := c1.SessionMessage(ctx, SessionMessageParams{SessionID: sid, Content: "change a.txt", Mode: "build"})
				done <- err
			}()
			turnID, atCrash := awaitSessionCrashPoint(t, root, sid, first)
			cancel()
			<-done
			c1.Close()

			var cp map[string]any
			if err := json.Unmarshal(atCrash, &cp); err != nil {
				t.Fatal(err)
			}
			if tc.marked && cp["staged_in_session"] != true {
				t.Error("the checkpoint does not say that the session has its edits")
			}
			if !tc.marked {
				delete(cp, "staged_in_session")
			}
			if atCrash, err = json.Marshal(cp); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(checkpoint.Path(root, turnID), atCrash, 0o600); err != nil {
				t.Fatal(err)
			}
			snap := onDisk(t, root, sid)
			snap.PendingOps = nil
			if err := sessionfile.Save(root, snap); err != nil {
				t.Fatal(err)
			}

			c2, err := New(root, Options{LLMClient: &sessionResumeLLM{hung: make(chan struct{})}})
			if err != nil {
				t.Fatal(err)
			}
			defer c2.Close()
			if _, err := c2.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last"}); err != nil {
				t.Fatal(err)
			}
			if got := getSession(t, c2, sid); got.HasPending != tc.want {
				t.Errorf("edits wait: %v, want %v", got.HasPending, tc.want)
			}
		})
	}
}

// failingFirstStepLLM answers, except while fail is set.
type failingFirstStepLLM struct {
	fail bool
	saw  []llm.Message
}

func (s *failingFirstStepLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *failingFirstStepLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if s.fail {
		return nil, errors.New("request failed (status 402): insufficient credits")
	}
	s.saw = append([]llm.Message(nil), req.Messages...)
	return finalText("the port is 8080"), nil
}

// A turn that failed before its first step was done goes on with the
// conversation it began in, once, and the session keeps it.
func TestSessionMessage_ResumeOfAFailedFirstStepKeepsTheConversation(t *testing.T) {
	root := resumeWorkspace(t)
	client := &failingFirstStepLLM{}
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	send := func(p SessionMessageParams) error {
		p.SessionID, p.Mode = start.SessionID, "build"
		_, err := c.SessionMessage(context.Background(), p)
		return err
	}
	if err := send(SessionMessageParams{Content: "which port do we use"}); err != nil {
		t.Fatal(err)
	}
	client.fail = true
	if err := send(SessionMessageParams{Content: "change that port"}); err == nil {
		t.Fatal("the turn was to fail")
	}
	client.fail = false
	if err := send(SessionMessageParams{Resume: "last"}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	count := func(msgs []llm.Message, text string) (n int) {
		for _, m := range msgs {
			if strings.Contains(m.Content, "<user_query>") || m.Role == llm.RoleAssistant {
				n += strings.Count(m.Content, text)
			}
		}
		return n
	}
	sess, err := c.sessions.GetOrLoad(root, start.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"which port do we use", "change that port"} {
		if n := count(client.saw, text); n != 1 {
			t.Errorf("the resumed turn's model sees %q %d times, want once", text, n)
		}
		if n := count(sess.CopyHistory(), text); n != 1 {
			t.Errorf("the session's history has %q %d times, want once", text, n)
		}
	}
	if n := count(client.saw, "the port is 8080"); n != 1 {
		t.Errorf("the resumed turn's model sees the earlier answer %d times, want once", n)
	}
}

// A checkpoint of a core that saved none of the conversation with a turn that
// failed before its first step was done. Going on with it as it is would write
// an empty history over the session's.
func TestSessionMessage_ResumeOfACheckpointWithoutHistory(t *testing.T) {
	for _, tc := range []struct {
		name string
		// between is said after the turn that failed, before it is resumed.
		between string
		// note is what the turn was told of edits that waited when it began.
		note    bool
		refused bool
	}{
		{name: "the session still ends where the turn began"},
		{name: "the turn began with edits waiting", note: true},
		{name: "the chat has gone on since", between: "which host", refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := resumeWorkspace(t)
			client := &failingFirstStepLLM{}
			c, err := New(root, Options{LLMClient: client})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			start, err := c.SessionStart(SessionStartParams{})
			if err != nil {
				t.Fatal(err)
			}
			send := func(p SessionMessageParams) error {
				p.SessionID, p.Mode = start.SessionID, "build"
				_, err := c.SessionMessage(context.Background(), p)
				return err
			}
			if err := send(SessionMessageParams{Content: "which port do we use"}); err != nil {
				t.Fatal(err)
			}
			client.fail = true
			if err := send(SessionMessageParams{Content: "change that port"}); err == nil {
				t.Fatal("the turn was to fail")
			}
			client.fail = false
			cp, err := checkpoint.LatestWhere(root, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == start.SessionID })
			if err != nil {
				t.Fatal(err)
			}
			cp.History = nil
			if err := checkpoint.Save(root, cp); err != nil {
				t.Fatal(err)
			}
			if tc.between != "" {
				if err := send(SessionMessageParams{Content: tc.between}); err != nil {
					t.Fatal(err)
				}
			}
			sess, err := c.sessions.GetOrLoad(root, start.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.note {
				sess.AppendHistory([]llm.Message{{Role: llm.RoleUser, Content: pendingNoteOpen + "- a.txt\n</pending_edits>"}})
			}
			before := sess.CopyHistory()

			err = send(SessionMessageParams{Resume: cp.RunID})
			said := func(msgs []llm.Message, text string) (n int) {
				for _, m := range msgs {
					n += strings.Count(m.Content, "<user_query>\n"+text)
				}
				return n
			}
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), "nothing to resume") {
					t.Fatalf("resume says %v, want a refusal with its reason", err)
				}
				if got := sess.CopyHistory(); len(got) != len(before) {
					t.Fatalf("the refused resume changed the session's history: %d messages, had %d", len(got), len(before))
				}
				if sess.IsBusy() {
					t.Fatal("the refused resume left the session busy")
				}
				return
			}
			if err != nil {
				t.Fatalf("resume: %v", err)
			}
			for _, text := range []string{"which port do we use", "change that port"} {
				if n := said(client.saw, text); n != 1 {
					t.Errorf("the model sees %q %d times, want once", text, n)
				}
				if n := said(sess.CopyHistory(), text); n != 1 {
					t.Errorf("the session's history has %q %d times, want once", text, n)
				}
			}
		})
	}
}

// firstStepHangs is a model that never answers its first call: its core dies
// under it before the turn has done a step.
type firstStepHangs struct{ called chan struct{} }

func (s *firstStepHangs) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *firstStepHangs) Complete(ctx context.Context, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
	close(s.called)
	<-ctx.Done()
	return nil, ctx.Err()
}

// A turn can go on from its message when its core died before the first answer.
func TestSessionMessage_IsResumableBeforeItsFirstStep(t *testing.T) {
	root := resumeWorkspace(t)
	model := &firstStepHangs{called: make(chan struct{})}
	c, err := New(root, Options{LLMClient: model})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.SessionMessage(ctx, SessionMessageParams{SessionID: start.SessionID, Content: "change a.txt", Mode: "build"})
	}()
	defer func() { cancel(); <-done }()
	select {
	case <-model.called:
	case <-time.After(20 * time.Second):
		t.Fatal("the model was never asked")
	}
	cp, err := checkpoint.LatestWhere(root, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == start.SessionID })
	if err != nil {
		t.Fatalf("the turn cannot be resumed: %v", err)
	}
	if n := len(cp.History); n == 0 || !strings.Contains(cp.History[0].Content, "change a.txt") {
		t.Fatalf("its checkpoint has %d messages and not the one that opened it", n)
	}
	if cp.Status != checkpoint.StatusRunning {
		t.Fatalf("status %q, want running", cp.Status)
	}
}

// What a failed turn is answered with says whether it can go on.
func TestSessionMessage_FailureSaysWhetherTheTurnCanGoOn(t *testing.T) {
	root := resumeWorkspace(t)
	client := &failingFirstStepLLM{fail: true}
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	h := NewRPCHandler(c)
	c.initialized = true
	send := func(p SessionMessageParams) map[string]any {
		t.Helper()
		p.SessionID = start.SessionID
		raw, _ := json.Marshal(p)
		_, err := h.Handle(context.Background(), "session.message", raw)
		var re *jsonrpc.RPCError
		if !errors.As(err, &re) {
			return nil
		}
		data, _ := re.Data.(map[string]any)
		return data
	}
	data := send(SessionMessageParams{Content: "change a.txt", Mode: "build"})
	if data["can_resume"] != true || !strings.Contains(fmt.Sprint(data["error"]), "insufficient credits") {
		t.Fatalf("a turn with a checkpoint: %v", data)
	}
	// A turn that never began has nothing to go on from, and says nothing of it.
	if data := send(SessionMessageParams{Resume: "20200101T000000Z-none"}); data["can_resume"] != nil {
		t.Fatalf("a refused resume: %v", data)
	}
	// Its checkpoint cannot be written: a folder stands in its place.
	dir := filepath.Dir(checkpoint.Path(root, "x"))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if data := send(SessionMessageParams{Content: "again", Mode: "build"}); data["can_resume"] != false {
		t.Fatalf("a turn without a checkpoint: %v", data)
	}
}
