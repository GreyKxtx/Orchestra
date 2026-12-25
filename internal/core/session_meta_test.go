package core

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/trajectory"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// listed is the chat's row in session.list.
func listed(t *testing.T, c *Core, sid string) wire.SessionMeta {
	t.Helper()
	res, err := c.SessionList(SessionListParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Sessions {
		if m.ID == sid {
			return m
		}
	}
	t.Fatalf("session.list has no %s: %+v", sid, res.Sessions)
	return wire.SessionMeta{}
}

// beginTurn starts a turn and returns what it ends with.
func beginTurn(c *Core, p SessionMessageParams) (cancel func(), done chan error) {
	ctx, cancel := context.WithCancel(context.Background())
	done = make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(ctx, p)
		done <- err
	}()
	return cancel, done
}

// deadPID is the id of a process that is gone.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

var lockPID = regexp.MustCompile(`"pid":\d+`)

// killed is a project as its core leaves it when it is killed now: a copy of
// what is on disk, with nobody alive behind the turn lock.
func killed(t *testing.T, root string) string {
	t.Helper()
	left := t.TempDir()
	pid := deadPID(t)
	for _, dir := range []string{"sessions", "runs"} {
		from := filepath.Join(root, ".orchestra", dir)
		to := filepath.Join(left, ".orchestra", dir)
		if err := os.MkdirAll(to, 0o755); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(from)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(from, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(e.Name(), ".turn.lock") {
				raw, _ := json.Marshal(pid)
				data = lockPID.ReplaceAll(data, append([]byte(`"pid":`), raw...))
			}
			if err := os.WriteFile(filepath.Join(to, e.Name()), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return left
}

// askOnHold is a client whose person thinks until the test says otherwise.
type askOnHold struct{ hold *hold }

func (a askOnHold) Ask(ctx context.Context, _ []tools.QuestionItem) ([]string, error) {
	a.hold.once.Do(func() { close(a.hold.reached) })
	select {
	case <-a.hold.release:
		return []string{"a"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a askOnHold) RequestPermission(ctx context.Context, _ PermissionRequest) (PermissionResponse, error) {
	_, err := a.Ask(ctx, nil)
	return PermissionResponse{Approved: err == nil}, err
}

func TestSessionList_SaysWhatEachChatIsDoing(t *testing.T) {
	model, person, consent := newHold(), newHold(), newHold()
	c, root := recordCore(t, &scriptedLLM{named: map[string][]step{
		"apples": {
			{text: "Asking.", calls: calls(aCall("c1", "question", `{"questions":[{"question":"which?","options":["a","b"]}]}`))},
			{text: "Thinking.", hold: model},
		},
		"pears": {{calls: calls(aCall("c2", "bash", `{"command":"echo pears"}`))}, {text: "done"}},
	}})
	quiet, apples, pears := startSession(t, c), startSession(t, c), startSession(t, c)
	ask(t, c, quiet, "one")

	_, applesDone := beginTurn(c, SessionMessageParams{SessionID: apples, Content: "apples", Mode: "build", QuestionAsker: askOnHold{person}})
	person.wait(t)
	if got := listed(t, c, apples).Status; got != wire.SessionWaiting {
		t.Errorf("while the person thinks: %q", got)
	}
	close(person.release)
	model.wait(t)
	if got := listed(t, c, apples).Status; got != wire.SessionRunning {
		t.Errorf("while the model thinks: %q", got)
	}
	crashed := killed(t, root)

	_, pearsDone := beginTurn(c, SessionMessageParams{SessionID: pears, Content: "pears", Mode: "build", PermissionRequester: askOnHold{consent}})
	consent.wait(t)
	if got := listed(t, c, pears).Status; got != wire.SessionWaiting {
		t.Errorf("while a permission is asked for: %q", got)
	}
	close(consent.release)
	close(model.release)
	for _, done := range []chan error{applesDone, pearsDone} {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for _, sid := range []string{quiet, apples, pears} {
		if got := listed(t, c, sid).Status; got != wire.SessionIdle {
			t.Errorf("after the turn: %q", got)
		}
	}

	next, _ := setupInitializedCore(t, crashed, &scriptedLLM{})
	if got := listed(t, next, apples).Status; got != wire.SessionInterrupted {
		t.Errorf("the turn its core did not finish: %q", got)
	}
	if got := listed(t, next, quiet).Status; got != wire.SessionIdle {
		t.Errorf("a chat that had nothing running: %q", got)
	}
	// Opening the chat clears the dead core's lock, not what happened.
	getSession(t, next, apples)
	if got := listed(t, next, apples).Status; got != wire.SessionInterrupted {
		t.Errorf("once the chat was opened: %q", got)
	}
	// The person went on without it.
	ask(t, next, apples, "never mind")
	if got := listed(t, next, apples).Status; got != wire.SessionIdle {
		t.Errorf("after the next message: %q", got)
	}
}

// The core dies while the model thinks about its first answer: no step, so no
// checkpoint. The event log has the turn's beginning.
func TestSessionList_InterruptedBeforeTheFirstStep(t *testing.T) {
	h := newHold()
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "hm", hold: h}}})
	sid := startSession(t, c)
	stop, done := beginTurn(c, SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
	h.wait(t)
	crashed := killed(t, root)
	stop()
	<-done
	if entries, _ := os.ReadDir(checkpoint.Dir(crashed)); len(entries) != 0 {
		t.Fatalf("setup: the turn has a checkpoint already: %v", entries)
	}
	next, _ := setupInitializedCore(t, crashed, &scriptedLLM{})
	if got := listed(t, next, sid).Status; got != wire.SessionInterrupted {
		t.Errorf("status %q", got)
	}
	// Stopped by the person, it is a turn that ended.
	if got := listed(t, c, sid).Status; got != wire.SessionIdle {
		t.Errorf("a stopped turn: %q", got)
	}
}

// A turn that is refused on its way to the model has ended, whatever core
// looks at it later: a project with no model picked refuses each one.
func TestSessionList_ARefusedTurnIsNotInterrupted(t *testing.T) {
	client := llm.NewClient(llm.LLMConfig{Provider: "openai", APIBase: "http://127.0.0.1:1/v1"})
	if !llm.HasNoModel(client) {
		t.Fatal("setup: the client has a model")
	}
	c, root := recordCore(t, client)
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"}); err == nil {
		t.Fatal("setup: the turn ran without a model")
	}
	if last, _, err := trajectory.LastTurn(root, sid); last == "" || err != nil {
		t.Fatalf("setup: the turn was not recorded: %v", err)
	}
	if got := listed(t, c, sid).Status; got != wire.SessionIdle {
		t.Errorf("status %q", got)
	}
}

func TestSessionList_AnotherProcessesTurnRuns(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{})
	sid := startSession(t, c)
	ask(t, c, sid, "one")
	heldByAnother(t, root, sid)
	if got := listed(t, c, sid).Status; got != wire.SessionRunning {
		t.Errorf("status %q", got)
	}
}

func TestSessionList_HasPending(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{named: map[string][]step{"edit a.txt": {
		{calls: calls(aCall("c1", "edit", `{"path":"a.txt","search":"alpha","replace":"beta"}`))},
		{text: "Edited."},
	}}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "edit a.txt", Mode: "build"}); err != nil {
		t.Fatal(err)
	}
	if !listed(t, c, sid).HasPending {
		t.Error("the edit waits, and the list does not say so")
	}
	if _, err := c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	if listed(t, c, sid).HasPending {
		t.Error("nothing waits any more, and the list says it does")
	}
}

func setMeta(t *testing.T, c *Core, p wire.SessionSetMetaParams) wire.SessionMeta {
	t.Helper()
	res, err := c.SessionSetMeta(p)
	if err != nil {
		t.Fatal(err)
	}
	return res.Meta
}

func TestSetMeta_DoesNotTouchARunningTurn(t *testing.T) {
	h := newHold()
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "first"}, {text: "THE PAID ANSWER", hold: h}}})
	sid := startSession(t, c)
	ask(t, c, sid, "one")
	_, done := beginTurn(c, SessionMessageParams{SessionID: sid, Content: "two", Mode: "ask"})
	h.wait(t)
	before := onDisk(t, root, sid)
	name, yes := "a better name", true
	got := setMeta(t, c, wire.SessionSetMetaParams{SessionID: sid, Title: &name, Pinned: &yes})
	if got.Title != name || !got.Pinned || got.Archived || got.Status != wire.SessionRunning || got.ID != sid {
		t.Errorf("the answer: %+v", got)
	}
	if now := onDisk(t, root, sid); !now.UpdatedAt.Equal(before.UpdatedAt) || now.Title != name || !now.Pinned {
		t.Errorf("on disk during the turn: %+v, updated %v, was %v", now.Marks(), now.UpdatedAt, before.UpdatedAt)
	}
	if got := getSession(t, c, sid); got.Title != name || got.RunningTurnID == "" {
		t.Errorf("session.get during the turn: %q, turn %q", got.Title, got.RunningTurnID)
	}
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	after := onDisk(t, root, sid)
	if after.Title != name || !after.Pinned || !strings.Contains(shape(after.UIMessages), "THE PAID ANSWER") {
		t.Errorf("after the turn: %+v\n%s", after.Marks(), shape(after.UIMessages))
	}
	// And after the turn's save: neither its answer nor its time goes.
	no := false
	got = setMeta(t, c, wire.SessionSetMetaParams{SessionID: sid, Pinned: &no, Archived: &yes})
	now := onDisk(t, root, sid)
	if got.Pinned || !got.Archived || got.Title != name || !now.UpdatedAt.Equal(after.UpdatedAt) || !got.UpdatedAt.Equal(after.UpdatedAt) ||
		shape(now.UIMessages) != shape(after.UIMessages) || len(now.History) != len(after.History) {
		t.Errorf("after the second change: %+v, updated %v, was %v", got, now.UpdatedAt, after.UpdatedAt)
	}
}

// Two windows: one runs the turn, the person pins the chat in the other.
func TestSetMeta_UnderAnotherCoresTurn(t *testing.T) {
	h := newHold()
	a, root := recordCore(t, &scriptedLLM{steps: []step{{text: "THE PAID ANSWER", hold: h}}})
	sid := startSession(t, a)
	_, done := beginTurn(a, SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
	h.wait(t)
	heldByAnother(t, root, sid)
	b, _ := setupInitializedCore(t, root, &scriptedLLM{})
	name, yes := "a better name", true
	if got := setMeta(t, b, wire.SessionSetMetaParams{SessionID: sid, Title: &name, Pinned: &yes}); got.Status != wire.SessionRunning {
		t.Errorf("status %q", got.Status)
	}
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for who, c := range map[string]*Core{"the turn's core": a, "the other": b} {
		got := getSession(t, c, sid)
		if got.Title != name || !strings.Contains(shape(got.UIMessages), "THE PAID ANSWER") {
			t.Errorf("%s has %q\n%s", who, got.Title, shape(got.UIMessages))
		}
	}
	if got := onDisk(t, root, sid); got.Title != name || !got.Pinned {
		t.Errorf("on disk: %+v", got.Marks())
	}
}

func TestSetMeta_AChatNobodySavedYet(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "ok"}}})
	sid := startSession(t, c)
	name, yes := "named first", true
	if got := setMeta(t, c, wire.SessionSetMetaParams{SessionID: sid, Title: &name, Pinned: &yes}); got.Title != name || !got.Pinned {
		t.Errorf("the answer: %+v", got)
	}
	ask(t, c, sid, "hello")
	if got := onDisk(t, root, sid); got.Title != name || !got.Pinned {
		t.Errorf("after its first turn: %+v", got.Marks())
	}
}

func TestSetMeta_Refuses(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{})
	sid := startSession(t, c)
	blank := "  "
	for name, p := range map[string]wire.SessionSetMetaParams{
		"no session":      {},
		"unknown session": {SessionID: "nobody"},
		"a path":          {SessionID: "../nobody"},
		"a blank title":   {SessionID: sid, Title: &blank},
	} {
		if _, err := c.SessionSetMeta(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// session.ui_sync is how clients before v29 rename a chat. It is the same
// name: whichever call came last has it.
func TestUISync_RenamesTheSameTitle(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "ok"}}})
	sid := startSession(t, c)
	ask(t, c, sid, "one")
	name, yes := "by set_meta", true
	setMeta(t, c, wire.SessionSetMetaParams{SessionID: sid, Title: &name, Pinned: &yes})
	if _, err := c.SessionUISync(SessionUISyncParams{SessionID: sid, Title: "by ui_sync"}); err != nil {
		t.Fatal(err)
	}
	if got := onDisk(t, root, sid); got.Title != "by ui_sync" || !got.Pinned {
		t.Errorf("after ui_sync: %+v", got.Marks())
	}
	name = "by set_meta again"
	setMeta(t, c, wire.SessionSetMetaParams{SessionID: sid, Title: &name})
	if _, err := c.SessionUISync(SessionUISyncParams{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	if got := getSession(t, c, sid).Title; got != name || onDisk(t, root, sid).Title != name {
		t.Errorf("a sync without a title made it %q", got)
	}
}

// A turn of a core older than turn_id leaves nothing to judge by.
func TestSessionList_OldChatIsIdle(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{})
	if err := sessionfile.Save(root, &sessionfile.Snapshot{ID: "old", UIMessages: []sessionfile.UIMessage{{Role: "user", Text: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, c, "old").Status; got != wire.SessionIdle {
		t.Errorf("status %q", got)
	}
}

func TestPlanExit_SaysItIsAPlan(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{named: map[string][]step{
		"the plan": {{calls: calls(aCall("c1", "plan_exit", `{}`))}, {text: "ok"}},
		// The kind is the core's to say, not the model's.
		"apples": {{calls: calls(aCall("c2", "question", `{"questions":[{"question":"which?","options":["a","b"],"kind":"plan"}]}`))}, {text: "ok"}},
	}})
	h := NewRPCHandler(c)
	var asked []map[string]any
	h.SetRequester(func(_ context.Context, method string, params, result any) error {
		if method == wire.RequestQuestionAsk {
			raw, _ := json.Marshal(params)
			var got map[string]any
			_ = json.Unmarshal(raw, &got)
			asked = append(asked, got)
			return json.Unmarshal([]byte(`{"answers":["no"]}`), result)
		}
		return json.Unmarshal([]byte(`{"approved":true}`), result)
	})
	for _, m := range []struct{ text, mode string }{{"the plan", "plan"}, {"apples", "build"}} {
		p, _ := json.Marshal(SessionMessageParams{SessionID: startSession(t, c), Content: m.text, Mode: m.mode})
		if _, err := h.Handle(context.Background(), wire.MethodSessionMessage, p); err != nil {
			t.Fatalf("%s: %v", m.text, err)
		}
	}
	if len(asked) != 2 {
		t.Fatalf("asked %d times: %v", len(asked), asked)
	}
	if asked[0]["kind"] != wire.QuestionPlan {
		t.Errorf("plan_exit asks as %v", asked[0])
	}
	if kind, there := asked[1]["kind"]; there {
		t.Errorf("an ordinary question has kind %v", kind)
	}
}

func TestSetMeta_KeepsItsPlaceInTheList(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{{text: "a"}, {text: "b"}}})
	first, second := startSession(t, c), startSession(t, c)
	ask(t, c, first, "one")
	time.Sleep(20 * time.Millisecond)
	ask(t, c, second, "two")
	yes := true
	setMeta(t, c, wire.SessionSetMetaParams{SessionID: first, Pinned: &yes})
	res, err := c.SessionList(SessionListParams{})
	if err != nil || len(res.Sessions) != 2 || res.Sessions[0].ID != second {
		t.Fatalf("%+v %v", res, err)
	}
}

// The event log and the checkpoint each say how a turn ended; either may be
// missing.
func TestTurnUnfinished(t *testing.T) {
	const running, failed, done = checkpoint.StatusRunning, checkpoint.StatusFailed, checkpoint.StatusDone
	for name, tc := range map[string]struct {
		checkpoint, of string   // its status, and the session it names
		log            []string // boundaries: "+t" began, "-t" ended
		want           bool
	}{
		"nothing is known":                  {},
		"no log, died":                      {checkpoint: running, of: "s", want: true},
		"no log, stopped or failed":         {checkpoint: failed, of: "s"},
		"no log, done":                      {checkpoint: done, of: "s"},
		"the parent's turn, in a branch":    {checkpoint: running, of: "parent"},
		"no checkpoint, died":               {log: []string{"+t"}, want: true},
		"no checkpoint, ended":              {log: []string{"+t", "-t"}},
		"died as it was resumed":            {checkpoint: running, of: "s", log: []string{"+t", "+t"}, want: true},
		"died between its two last records": {checkpoint: done, of: "s", log: []string{"+t"}},
		"refused with a checkpoint":         {checkpoint: running, of: "s", log: []string{"+t", "-t"}},
		"a log that stopped before it":      {checkpoint: running, of: "s", log: []string{"+older", "-older"}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if tc.checkpoint != "" {
				params, _ := json.Marshal(resumableParams{SessionID: tc.of})
				if err := checkpoint.Save(root, &checkpoint.Checkpoint{RunID: "t", Status: tc.checkpoint, Params: params}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.log != nil {
				w, err := trajectory.NewWriter(root, "s")
				if err != nil {
					t.Fatal(err)
				}
				for _, b := range tc.log {
					typ := trajectory.TypeTurnStart
					if b[0] == '-' {
						typ = trajectory.TypeTurnEnd
					}
					if err := w.Append(typ, map[string]any{"turn_id": b[1:]}); err != nil {
						t.Fatal(err)
					}
				}
				_ = w.Close()
			}
			if got := turnUnfinished(root, sessionfile.Meta{ID: "s", LastTurnID: "t"}); got != tc.want {
				t.Errorf("unfinished = %v, want %v", got, tc.want)
			}
		})
	}
}

// Another process deleted a chat this core still holds: naming it does not
// bring it back.
func TestSetMeta_ADeletedChatStaysDeleted(t *testing.T) {
	a, root := recordCore(t, &scriptedLLM{steps: []step{{text: "ok"}}})
	sid := startSession(t, a)
	ask(t, a, sid, "one")
	b, _ := setupInitializedCore(t, root, &scriptedLLM{})
	getSession(t, b, sid)
	if err := a.SessionClose(context.Background(), SessionCloseParams{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	yes := true
	if _, err := b.SessionSetMeta(wire.SessionSetMetaParams{SessionID: sid, Pinned: &yes}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("error %v", err)
	}
	if _, err := sessionfile.Load(root, sid); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the chat is on disk again: %v", err)
	}
}

// A resume that is refused leaves the turn as its dead core did: unfinished,
// and still there to resume.
func TestSessionList_ARefusedResumeIsStillInterrupted(t *testing.T) {
	h := newHold()
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{text: "hm", hold: h},
	}})
	sid := startSession(t, c)
	stop, done := beginTurn(c, SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
	h.wait(t)
	crashed := killed(t, root)
	stop()
	<-done

	next, _ := setupInitializedCore(t, crashed, llm.NewClient(llm.LLMConfig{Provider: "openai", APIBase: "http://127.0.0.1:1/v1"}))
	if got := listed(t, next, sid).Status; got != wire.SessionInterrupted {
		t.Fatalf("setup: status %q", got)
	}
	if _, err := next.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last"}); err == nil || !strings.Contains(err.Error(), "no model") {
		t.Fatalf("setup: the resume was not refused for want of a model: %v", err)
	}
	if got := listed(t, next, sid).Status; got != wire.SessionInterrupted {
		t.Errorf("after the refusal: %q", got)
	}
	if next.resumableTurnOf(sid) == "" {
		t.Error("the turn cannot be resumed any more")
	}
}

// The same refusal of a turn that had ended leaves it ended: a turn/start left
// open made the chat read as interrupted once the checkpoint was pruned.
func TestSessionList_ARefusedResumeOfAnEndedTurnIsNot(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{err: errors.New("the model is gone")},
	}})
	sid := startSession(t, c)
	_, done := beginTurn(c, SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
	if err := <-done; err == nil {
		t.Fatal("setup: the turn did not fail")
	}
	cp, err := checkpoint.Latest(root)
	if err != nil || cp.Status != checkpoint.StatusFailed {
		t.Fatalf("setup: checkpoint %+v, %v", cp, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	next, _ := setupInitializedCore(t, root, llm.NewClient(llm.LLMConfig{Provider: "openai", APIBase: "http://127.0.0.1:1/v1"}))
	if _, err := next.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last"}); err == nil || !strings.Contains(err.Error(), "no model") {
		t.Fatalf("setup: the resume was not refused for want of a model: %v", err)
	}
	// What a project that has run fifty turns since has done to it.
	if err := os.Remove(checkpoint.Path(root, cp.RunID)); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, next, sid).Status; got != wire.SessionIdle {
		t.Errorf("after the refusal: %q", got)
	}
}

// declineOnHold says no to an install once the test lets it.
type declineOnHold struct{ askOnHold }

func (d declineOnHold) RequestPermission(ctx context.Context, _ PermissionRequest) (PermissionResponse, error) {
	_, err := d.Ask(ctx, nil)
	return PermissionResponse{}, err
}

// The offer to install a language server is made in the background: the turn
// does not wait for the answer.
func TestSessionList_TheInstallOfferIsNotTheTurnsWait(t *testing.T) {
	// A Go project on a computer without a Go language server.
	home := t.TempDir()
	t.Setenv("ORCHESTRA_LSP_AUTO_INSTALL", "ask")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, person := newHold(), newHold()
	c, err := New(root, Options{Config: config.DefaultConfig(root), LLMClient: &scriptedLLM{steps: []step{{text: "hm", hold: h}}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	sid := startSession(t, c)
	_, done := beginTurn(c, SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask", PermissionRequester: declineOnHold{askOnHold{person}}})
	person.wait(t)
	h.wait(t)
	if got := listed(t, c, sid).Status; got != wire.SessionRunning {
		t.Errorf("while the offer waits and the model works: %q", got)
	}
	close(person.release)
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A launch that is closed before its agent began ends a new turn, and leaves a
// resumed one unfinished.
func TestLaunchClose_LeavesARefusedResumeOpen(t *testing.T) {
	for _, refused := range []bool{false, true} {
		root := t.TempDir()
		w, err := trajectory.NewWriter(root, "s")
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Append(trajectory.TypeTurnStart, map[string]any{"turn_id": "t"}); err != nil {
			t.Fatal(err)
		}
		(&agentLaunch{Trajectory: w, EventEnvelope: EventEnvelope{TurnID: "t"}, refusedResume: refused}).Close()
		if _, ended, err := trajectory.LastTurn(root, "s"); err != nil || ended == refused {
			t.Errorf("refused resume %v: ended %v, %v", refused, ended, err)
		}
	}
}
