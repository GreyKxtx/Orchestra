package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol/wire"
)

// scriptStep is one answer of the scripted model, or its failure.
type scriptStep struct {
	resp *llm.CompleteResponse
	err  error
}

func say(resp *llm.CompleteResponse) scriptStep { return scriptStep{resp: resp} }

// turnScript answers the model's requests in order, across every turn of a
// test, and keeps what it was asked. Past its end it finishes the turn.
type turnScript struct {
	mu    sync.Mutex
	steps []scriptStep
	saw   []llm.CompleteRequest
	// between, when set, runs before the n-th answer of a turn (from 0).
	between func(n int)
}

func (s *turnScript) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *turnScript) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	s.mu.Lock()
	n, between := len(s.saw), s.between
	s.mu.Unlock()
	if between != nil {
		between(n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saw = append(s.saw, req)
	if len(s.steps) == 0 {
		return finalText("done"), nil
	}
	next := s.steps[0]
	s.steps = s.steps[1:]
	return next.resp, next.err
}

func (s *turnScript) then(steps ...scriptStep) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps = steps
	s.saw = nil
}

// asked is every user message of the last request the model got.
func (s *turnScript) asked() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.saw) == 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range s.saw[len(s.saw)-1].Messages {
		if m.Role == llm.RoleUser {
			b.WriteString(m.Content + "\n")
		}
	}
	return b.String()
}

// call is a tool call with its arguments encoded, newlines and all.
func call(name string, args map[string]string) scriptStep {
	raw, _ := json.Marshal(args)
	return say(toolCall(name, string(raw)))
}

func writeCall(path, content string) scriptStep {
	return call("write", map[string]string{"path": path, "content": content})
}

func editCall(path, search, replace string) scriptStep {
	return call("edit", map[string]string{"path": path, "search": search, "replace": replace})
}

// pendingRig is one workspace with a session whose model follows a script.
type pendingRig struct {
	t      *testing.T
	root   string
	script *turnScript
	c      *Core
	sid    string
	events []wire.PendingOps
}

func newPendingRig(t *testing.T, files map[string]string) *pendingRig {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LSP.AutoInstall = "false"
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	r := &pendingRig{t: t, root: root, script: &turnScript{}}
	for name, content := range files {
		r.put(name, content)
	}
	r.open()
	start, err := r.c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	r.sid = start.SessionID
	return r
}

func (r *pendingRig) open() {
	r.t.Helper()
	c, err := New(r.root, Options{LLMClient: r.script})
	if err != nil {
		r.t.Fatal(err)
	}
	r.c = c
	r.t.Cleanup(func() { _ = c.Close() })
}

// restart is the core's process ending and another one opening the project.
func (r *pendingRig) restart() {
	r.t.Helper()
	_ = r.c.Close()
	r.open()
}

func (r *pendingRig) put(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *pendingRig) send(params SessionMessageParams, steps ...scriptStep) (*SessionMessageResult, error) {
	r.t.Helper()
	r.script.then(steps...)
	r.events = nil
	params.SessionID = r.sid
	if params.Content == "" {
		params.Content = "go on"
	}
	params.Mode = "build"
	params.OnEvent = func(_ string, p any) {
		if ev, ok := p.(wire.AgentEvent); ok && ev.Type == wire.EventPendingOps {
			if data, ok := ev.Data.(wire.PendingOps); ok {
				r.events = append(r.events, data)
			}
		}
	}
	return r.c.SessionMessage(context.Background(), params)
}

func (r *pendingRig) message(params SessionMessageParams, steps ...scriptStep) *SessionMessageResult {
	r.t.Helper()
	res, err := r.send(params, steps...)
	if err != nil {
		r.t.Fatalf("session.message: %v", err)
	}
	return res
}

func (r *pendingRig) pending() map[string]ops.WriteAtomicOp {
	r.t.Helper()
	snap, err := sessionfile.Load(r.root, r.sid)
	if err != nil {
		r.t.Fatal(err)
	}
	out := map[string]ops.WriteAtomicOp{}
	for _, op := range snap.PendingOps {
		if op.WriteAtomic == nil {
			r.t.Fatalf("pending op of kind %q, want whole files", op.Op)
		}
		if _, twice := out[op.Path]; twice {
			r.t.Fatalf("%s is pending twice", op.Path)
		}
		out[op.Path] = *op.WriteAtomic
	}
	return out
}

// wantPending checks both what the session file says is pending and the
// content it would write.
func (r *pendingRig) wantPending(want map[string]string) {
	r.t.Helper()
	got := map[string]string{}
	for p, op := range r.pending() {
		got[p] = op.Content
	}
	if len(want) == 0 && len(got) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		r.t.Fatalf("pending = %v, want %v", got, want)
	}
}

func (r *pendingRig) wantDisk(name, want string) {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		r.t.Fatalf("%s: %v", name, err)
	}
	if string(data) != want {
		r.t.Fatalf("%s on disk = %q, want %q", name, data, want)
	}
}

func (r *pendingRig) wantNoFile(name string) {
	r.t.Helper()
	if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(name))); !os.IsNotExist(err) {
		r.t.Fatalf("%s is on disk (err=%v), want no such file", name, err)
	}
}

// A message sent before the previous turn's edits were accepted used to drop
// them: a plain question threw the work away without a word.
func TestPending_NextMessageKeepsUnacceptedEdits(t *testing.T) {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
	r.wantPending(map[string]string{"a.txt": "from a\n"})

	r.message(SessionMessageParams{Content: "what is this?"})
	r.wantPending(map[string]string{"a.txt": "from a\n"})
	if asked := r.script.asked(); !strings.Contains(asked, "<pending_edits>") || !strings.Contains(asked, "a.txt") {
		t.Fatalf("the model is not told that a.txt waits for the user:\n%s", asked)
	}

	r.message(SessionMessageParams{}, writeCall("b.txt", "from b\n"))
	r.wantPending(map[string]string{"a.txt": "from a\n", "b.txt": "from b\n"})
	r.wantNoFile("a.txt")
	r.wantNoFile("b.txt")
}

// The model works on top of the waiting edit, and the entry stays one file,
// checked against the version the first edit was made from.
func TestPending_NextTurnBuildsOnTheWaitingEdit(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\ntwo\n"})
	base := fsutil.ComputeSHA256([]byte("one\ntwo\n"))
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"))
	r.message(SessionMessageParams{}, editCall("a.txt", "two", "TWO"))
	r.wantPending(map[string]string{"a.txt": "ONE\nTWO\n"})
	if got := r.pending()["a.txt"].Conditions.FileHash; got != base {
		t.Fatalf("base hash = %q, want the hash of the version on disk %q", got, base)
	}
}

// A turn that applies writes what it changed; what waits for the user's word
// keeps waiting.
func TestPending_ApplyTurnWritesOnlyItsOwnFiles(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []scriptStep
	}{
		{"written by a tool", []scriptStep{writeCall("b.txt", "from b\n")}},
		{"written by final.patches", []scriptStep{say(&llm.CompleteResponse{Message: llm.Message{
			Role:    llm.RoleAssistant,
			Content: `{"type":"final","final":{"patches":[{"type":"file.write_atomic","path":"b.txt","content":"from b\n","conditions":{"must_not_exist":true}}]}}`,
		}})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newPendingRig(t, nil)
			r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
			res := r.message(SessionMessageParams{Apply: true}, tc.steps...)
			r.wantDisk("b.txt", "from b\n")
			r.wantNoFile("a.txt")
			r.wantPending(map[string]string{"a.txt": "from a\n"})
			for _, op := range res.Ops {
				if op.Path == "a.txt" {
					t.Fatalf("the turn claims a.txt as its own: %+v", res.Ops)
				}
			}
			// The client's bar goes down on "applied": the last word of the turn
			// has to be what still waits.
			if len(r.events) == 0 {
				t.Fatal("no pending_ops event")
			}
			last := r.events[len(r.events)-1]
			if last.Applied || len(last.Diff) != 1 || last.Diff[0].Path != "a.txt" {
				t.Fatalf("the last pending_ops event is %+v, want a.txt waiting", last)
			}
		})
	}
}

// A file changed on top of a waiting edit is written whole: the change was
// made to that version, and cannot be had without it.
func TestPending_ApplyTurnWritesAWaitingFileItChanged(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\ntwo\n", "c.txt": "c\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), editCall("c.txt", "c", "C"))
	r.message(SessionMessageParams{Apply: true}, editCall("a.txt", "two", "TWO"))
	r.wantDisk("a.txt", "ONE\nTWO\n")
	r.wantDisk("c.txt", "c\n")
	r.wantPending(map[string]string{"c.txt": "C\n"})
}

// After a restart the waiting edits come back from the session's snapshot,
// with the version each was made against, and a turn builds on them.
func TestPending_ARestartedCoreCarriesTheEdits(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\ntwo\n"})
	base := fsutil.ComputeSHA256([]byte("one\ntwo\n"))
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), writeCall("n.txt", "new\n"))
	r.restart()
	r.message(SessionMessageParams{}, editCall("a.txt", "two", "TWO"))
	r.wantPending(map[string]string{"a.txt": "ONE\nTWO\n", "n.txt": "new\n"})
	got := r.pending()
	if got["a.txt"].Conditions.FileHash != base || got["a.txt"].Conditions.MustNotExist {
		t.Fatalf("a.txt is checked against %+v, want the version on disk", got["a.txt"].Conditions)
	}
	if !got["n.txt"].Conditions.MustNotExist {
		t.Fatalf("n.txt is a new file: %+v", got["n.txt"].Conditions)
	}
}

// However a turn ends, what it staged is pending: the breaker returns a
// result with no ops, and an error returns none at all.
func TestPending_ATurnThatEndsBadlyKeepsItsEdits(t *testing.T) {
	t.Run("circuit breaker", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
		steps := []scriptStep{writeCall("b.txt", "from b\n")}
		// Past the breaker's limit for any model: it depends on which one runs.
		for i := 0; i < 20; i++ {
			steps = append(steps, say(toolCall("no_such_tool", `{}`)))
		}
		res := r.message(SessionMessageParams{}, steps...)
		if res.StopReason != "blocked" {
			t.Fatalf("stop_reason = %q: the breaker did not stop the turn, the test proves nothing", res.StopReason)
		}
		r.wantPending(map[string]string{"a.txt": "from a\n", "b.txt": "from b\n"})
	})
	t.Run("error", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
		if _, err := r.send(SessionMessageParams{}, writeCall("b.txt", "from b\n"), scriptStep{err: errors.New("boom")}); err == nil {
			t.Fatal("the turn did not fail, the test proves nothing")
		}
		r.wantPending(map[string]string{"a.txt": "from a\n", "b.txt": "from b\n"})
	})
}

// Rewind cuts the chat, not the work: the edits still wait.
func TestPending_RewindKeepsTheEdits(t *testing.T) {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{Content: "first"}, writeCall("a.txt", "from a\n"))
	r.message(SessionMessageParams{Content: "second"})
	got, err := r.c.SessionGet(SessionGetParams{SessionID: r.sid})
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for i, m := range got.UIMessages {
		if m.Role == "user" && m.Text == "second" {
			at = i
		}
	}
	if _, err := r.c.SessionRewind(SessionRewindParams{SessionID: r.sid, UIMessageIndex: at}); err != nil {
		t.Fatalf("session.rewind: %v", err)
	}
	r.wantPending(map[string]string{"a.txt": "from a\n"})
}

// A discarded edit stays discarded, whatever is sent afterwards and whether
// or not the core was restarted.
func TestPending_DiscardedEditsDoNotComeBack(t *testing.T) {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"), writeCall("b.txt", "from b\n"))
	if _, err := r.c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: r.sid, Paths: []string{"a.txt"}}); err != nil {
		t.Fatal(err)
	}
	r.message(SessionMessageParams{Content: "and now?"})
	r.wantPending(map[string]string{"b.txt": "from b\n"})
	r.restart()
	r.message(SessionMessageParams{Content: "and now?"})
	r.wantPending(map[string]string{"b.txt": "from b\n"})
	if _, err := r.c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: r.sid}); err != nil {
		t.Fatal(err)
	}
	r.message(SessionMessageParams{Content: "and now?"})
	r.wantPending(nil)
	if asked := r.script.asked(); strings.Count(asked, "<pending_edits>") > 2 {
		t.Fatalf("a message with nothing pending still announces pending edits:\n%s", asked)
	}
}

// A waiting edit whose file changed on disk cannot be accepted as it is, but
// it is no reason for an unrelated turn to fail, or to lose the edit.
func TestPending_ADriftedFileDoesNotBreakTheNextTurn(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"))
	r.put("a.txt", "changed by hand\n")
	r.message(SessionMessageParams{}, writeCall("b.txt", "from b\n"))
	r.wantPending(map[string]string{"a.txt": "ONE\n", "b.txt": "from b\n"})
	if asked := r.script.asked(); !strings.Contains(asked, "changed on disk since") {
		t.Fatalf("the model is not told that a.txt changed under the edit:\n%s", asked)
	}
	// The preview still reaches the client, both files in it.
	last := r.events[len(r.events)-1]
	if last.Applied || len(last.Diff) != 2 || len(last.Ops) != 2 {
		t.Fatalf("the last pending_ops event is %+v, want both files", last)
	}
	r.message(SessionMessageParams{Apply: true}, writeCall("d.txt", "from d\n"))
	r.wantDisk("d.txt", "from d\n")
	r.wantDisk("a.txt", "changed by hand\n")
	r.wantPending(map[string]string{"a.txt": "ONE\n", "b.txt": "from b\n"})
}

// Deleting or renaming a file that has an edit waiting settles or moves the
// edit: left as it was, accepting it later would bring the file back.
func TestPending_DeleteAndRenameTakeTheWaitingEditAlong(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"), editCall("b.txt", "two", "TWO"), writeCall("n.txt", "new\n"))
	r.message(SessionMessageParams{Apply: true},
		say(toolCall("fs.delete", `{"path":"a.txt"}`)),
		say(toolCall("fs.rename", `{"path":"b.txt","new_path":"moved.txt"}`)),
		say(toolCall("fs.delete", `{"path":"n.txt"}`)))
	r.wantNoFile("a.txt")
	r.wantDisk("moved.txt", "two\n")
	r.wantPending(map[string]string{"moved.txt": "TWO\n"})
	if _, err := r.c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: r.sid}); err != nil {
		t.Fatalf("apply_pending: %v", err)
	}
	r.wantDisk("moved.txt", "TWO\n")
	r.wantNoFile("b.txt")
}

// What an apply turn wrote is settled: it neither stays pending nor comes
// back when the user edits the file afterwards.
func TestPending_WhatATurnWroteIsNotPending(t *testing.T) {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{Apply: true}, writeCall("a.txt", "from a\n"))
	r.wantPending(nil)
	r.put("a.txt", "edited by hand\n")
	r.message(SessionMessageParams{Content: "and now?"})
	r.wantPending(nil)
}

// A reopened chat gets the bar back: what waits, with its diffs.
func TestSessionGet_ReturnsWhatIsPending(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"))
	r.restart()
	got, err := r.c.SessionGet(SessionGetParams{SessionID: r.sid})
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasPending || got.Pending == nil || len(got.Pending.Ops) != 1 || len(got.Pending.Diff) != 1 {
		t.Fatalf("session.get pending = %v %+v, want one file with its diff", got.HasPending, got.Pending)
	}
	if d := got.Pending.Diff[0]; d.Path != "a.txt" || d.Before != "one\n" || d.After != "ONE\n" {
		t.Fatalf("diff = %+v", d)
	}
}

// A resumed turn takes the staged edits from the session, where the user may
// have settled some since the crash, and from its checkpoint only which of
// them were its own.
func TestPending_AResumedTurnRespectsWhatTheUserSettled(t *testing.T) {
	boom := scriptStep{err: errors.New("boom")}
	t.Run("a waiting edit is not written by a resumed turn that applies", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
		if _, err := r.send(SessionMessageParams{Apply: true}, writeCall("b.txt", "from b\n"), boom); err == nil {
			t.Fatal("the turn did not fail, the test proves nothing")
		}
		r.restart()
		r.message(SessionMessageParams{Resume: "last", Apply: true}, writeCall("c.txt", "from c\n"))
		r.wantDisk("b.txt", "from b\n")
		r.wantDisk("c.txt", "from c\n")
		r.wantNoFile("a.txt")
		r.wantPending(map[string]string{"a.txt": "from a\n"})
	})
	t.Run("a discarded edit does not come back with the turn that made it", func(t *testing.T) {
		r := newPendingRig(t, nil)
		r.message(SessionMessageParams{}, writeCall("a.txt", "from a\n"))
		if _, err := r.send(SessionMessageParams{}, writeCall("b.txt", "from b\n"), writeCall("d.txt", "from d\n"), boom); err == nil {
			t.Fatal("the turn did not fail, the test proves nothing")
		}
		r.wantPending(map[string]string{"a.txt": "from a\n", "b.txt": "from b\n", "d.txt": "from d\n"})
		if _, err := r.discard("b.txt"); err != nil {
			t.Fatal(err)
		}
		res := r.message(SessionMessageParams{Resume: "last"}, writeCall("c.txt", "from c\n"))
		r.wantPending(map[string]string{"a.txt": "from a\n", "c.txt": "from c\n", "d.txt": "from d\n"})
		// What the turn staged before it stopped is still its own.
		if len(res.Ops) != 2 {
			t.Fatalf("the resumed turn reports %d ops, want c.txt and d.txt", len(res.Ops))
		}
	})
}

// The TUI accepts through ops.apply: the session hears of it, so the edit does
// not wait for somebody to touch the file and then claim it again.
func TestPending_OpsApplySettlesTheSession(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "one\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "one", "ONE"))
	r.c.initMu.Lock()
	r.c.initialized = true
	r.c.initMu.Unlock()
	wa := r.pending()["a.txt"]
	if _, err := r.c.OpsApply(context.Background(), OpsApplyParams{Ops: []ops.AnyOp{{Op: wa.Op, Path: wa.Path, WriteAtomic: &wa}}}); err != nil {
		t.Fatal(err)
	}
	r.wantDisk("a.txt", "ONE\n")
	r.wantPending(nil)
	r.put("a.txt", "edited by hand\n")
	r.message(SessionMessageParams{Content: "and now?"})
	r.wantPending(nil)
}

// Auto access is switched on while an edit still waits from before: the next
// turn's news says which of the edits are its own, and only those are a
// client's to accept without asking.
func TestPending_SaysWhichEditsAreTheTurns(t *testing.T) {
	r := newPendingRig(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"})
	r.message(SessionMessageParams{}, editCall("a.txt", "a", "A"), editCall("c.txt", "c", "C"))
	if last := r.events[len(r.events)-1]; !reflect.DeepEqual(last.TurnPaths, []string{"a.txt", "c.txt"}) {
		t.Fatalf("the first turn's own: %q", last.TurnPaths)
	}
	r.message(SessionMessageParams{}, editCall("b.txt", "b", "B"), editCall("c.txt", "C", "C more"))
	last := r.events[len(r.events)-1]
	if len(last.Ops) != 3 || !reflect.DeepEqual(last.TurnPaths, []string{"b.txt"}) {
		t.Fatalf("of %d waiting edits the turn's own are %q, want b.txt: c.txt has the first turn's edit in it", len(last.Ops), last.TurnPaths)
	}
	got, err := r.c.SessionGet(SessionGetParams{SessionID: r.sid})
	if err != nil || !reflect.DeepEqual(got.Pending.TurnPaths, []string{"b.txt"}) {
		t.Fatalf("session.get: %+v %v", got.Pending, err)
	}
	// A client accepts them by name, and the rest goes on waiting.
	if _, err := r.c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: r.sid, Paths: last.TurnPaths}); err != nil {
		t.Fatal(err)
	}
	if left := r.pending(); len(left) != 2 {
		t.Fatalf("still waiting: %v", left)
	}

	// A turn that changes nothing has nothing of its own, and says so.
	r.message(SessionMessageParams{})
	for _, ev := range r.events {
		if ev.TurnPaths == nil || len(ev.TurnPaths) != 0 {
			t.Errorf("own of a turn that changed nothing: %#v", ev.TurnPaths)
		}
	}
	r.restart()
	got, err = r.c.SessionGet(SessionGetParams{SessionID: r.sid})
	if err != nil || got.Pending == nil || got.Pending.TurnPaths == nil || len(got.Pending.TurnPaths) != 0 {
		t.Fatalf("after a restart nothing is a turn's own: %+v %v", got.Pending, err)
	}
}

// An edit waits in a folder that is a link to the records by the time the user
// accepts it: it is not written, and goes on waiting.
func TestPending_AFolderThatBecameARecordsPlace(t *testing.T) {
	r := newPendingRig(t, nil)
	r.message(SessionMessageParams{}, writeCall("foo/ORC-9.md", "forged\n"))
	tasks := filepath.Join(r.root, ".orchestra", "tasks")
	if err := os.MkdirAll(tasks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tasks, filepath.Join(r.root, "foo")); err != nil {
		t.Skipf("symlinks need a privilege here: %v", err)
	}
	_, err := r.c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: r.sid})
	if err == nil || !strings.Contains(err.Error(), "foo/ORC-9.md") {
		t.Errorf("want a refusal that names the file, got %v", err)
	}
	r.wantNoFile(".orchestra/tasks/ORC-9.md")
	r.wantPending(map[string]string{"foo/ORC-9.md": "forged\n"})
}
