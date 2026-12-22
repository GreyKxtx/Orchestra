package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// step is one answer of a scripted model, streamed the way providers do.
type step struct {
	reasoning string
	text      string
	calls     []llm.ToolCall
	usage     *llm.TokenUsage
	err       error
	// hold: the model has said its text and says no more until the turn is
	// stopped or go is closed.
	hold *hold
}

type hold struct {
	reached chan struct{}
	release chan struct{}
	once    sync.Once
}

func newHold() *hold { return &hold{reached: make(chan struct{}), release: make(chan struct{})} }

func (h *hold) wait(t *testing.T) {
	t.Helper()
	select {
	case <-h.reached:
	case <-time.After(30 * time.Second):
		t.Fatal("the turn never got to the model's pause")
	}
}

// scriptedLLM answers with its steps in turn. pick, when set, chooses the
// script by what the turn was asked, so turns at once do not take each other's.
type scriptedLLM struct {
	mu    sync.Mutex
	steps []step
	named map[string][]step
}

func (s *scriptedLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *scriptedLLM) next(req llm.CompleteRequest) step {
	s.mu.Lock()
	defer s.mu.Unlock()
	var last string
	for _, m := range req.Messages {
		if m.Role == llm.RoleUser && strings.Contains(m.Content, "<user_query>") {
			last = m.Content
		}
	}
	for name, steps := range s.named {
		if strings.Contains(last, name) && len(steps) > 0 {
			s.named[name] = steps[1:]
			return steps[0]
		}
	}
	if len(s.steps) == 0 {
		return step{text: "nothing more to say"}
	}
	st := s.steps[0]
	s.steps = s.steps[1:]
	return st
}

func (s *scriptedLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	ch, err := s.CompleteStream(ctx, req)
	if err != nil {
		return nil, err
	}
	return llm.DrainStreamEvents(ch)
}

func (s *scriptedLLM) CompleteStream(ctx context.Context, req llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	st := s.next(req)
	if st.err != nil && st.text == "" {
		return nil, st.err
	}
	ch := make(chan llm.StreamEvent, 8)
	go func() {
		defer close(ch)
		if st.reasoning != "" {
			ch <- llm.StreamEvent{Kind: llm.StreamEventReasoningDelta, Content: st.reasoning}
		}
		if st.text != "" {
			ch <- llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: st.text}
		}
		if h := st.hold; h != nil {
			// The debouncer holds text back; an event of another kind lets it go.
			h.once.Do(func() { close(h.reached) })
			select {
			case <-h.release:
			case <-ctx.Done():
				err := st.err
				if err == nil {
					err = ctx.Err()
				}
				ch <- llm.StreamEvent{Kind: llm.StreamEventError, Err: err}
				return
			}
		}
		if st.err != nil {
			ch <- llm.StreamEvent{Kind: llm.StreamEventError, Err: st.err}
			return
		}
		for i, tc := range st.calls {
			ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: tc.ID, ToolCallName: tc.Function.Name, ToolCallIndex: i}
			ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallDelta, ToolCallID: tc.ID, ToolCallName: tc.Function.Name, ToolCallIndex: i, ArgsDelta: string(tc.Function.Arguments)}
		}
		ch <- llm.StreamEvent{Kind: llm.StreamEventDone, Response: &llm.CompleteResponse{
			Message: llm.Message{Role: llm.RoleAssistant, Content: st.text, ToolCalls: st.calls}, Usage: st.usage,
		}}
	}()
	return ch, nil
}

func calls(cs ...llm.ToolCall) []llm.ToolCall { return cs }

func aCall(id, name, args string) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.ToolCallFunc{Name: name, Arguments: llm.ToolArguments(args)}}
}

// events collects what the client of a turn is sent.
type events struct {
	mu  sync.Mutex
	all []wire.AgentEvent
}

func (e *events) on(method string, params any) {
	if ev, ok := params.(wire.AgentEvent); ok && method == wire.NotifyAgentEvent {
		e.mu.Lock()
		e.all = append(e.all, ev)
		e.mu.Unlock()
	}
}

func (e *events) list() []wire.AgentEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]wire.AgentEvent(nil), e.all...)
}

func recordCore(t *testing.T, client llm.Client) (*Core, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, _ := setupInitializedCore(t, root, client)
	return c, root
}

func getSession(t *testing.T, c *Core, sid string) *SessionGetResult {
	t.Helper()
	got, err := c.SessionGet(SessionGetParams{SessionID: sid})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// userRow is where the chat has the person's n-th message, counted from 0.
func userRow(t *testing.T, c *Core, sid string, n int) int {
	t.Helper()
	for i, m := range getSession(t, c, sid).UIMessages {
		if m.Role == "user" {
			if n == 0 {
				return i
			}
			n--
		}
	}
	t.Fatalf("the chat has no such message")
	return -1
}

// shape writes rows as lines a test can read: who speaks, and what is said in
// the order it is drawn.
func shape(rows []sessionfile.UIMessage) string {
	var b strings.Builder
	for _, m := range rows {
		b.WriteString(m.Role)
		if m.SystemKind != "" {
			b.WriteString("/" + m.SystemKind)
		}
		b.WriteString(":")
		if m.Role != "assistant" {
			b.WriteString(" " + m.Text)
		}
		for _, seg := range m.Segments {
			switch seg.Kind {
			case "tools":
				for _, tb := range seg.Tools {
					b.WriteString(" [" + tb.Name + " " + tb.Status + "]")
				}
			case "notice":
				b.WriteString(" (" + seg.NoticeKind + ": " + seg.Text + ")")
			case "todos":
				b.WriteString(" {todos}")
			default:
				b.WriteString(" " + seg.Kind + "=" + seg.Text)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

func wantShape(t *testing.T, rows []sessionfile.UIMessage, want string) {
	t.Helper()
	if got := shape(rows); got != strings.TrimLeft(want, "\n") {
		t.Fatalf("the chat is\n%swant\n%s", got, strings.TrimLeft(want, "\n"))
	}
}

// The defect this part is about: the core saved the question and left the
// answer to whichever client was watching. Here nobody is.
func TestSessionTurn_TheCoreKeepsTheAnswer(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{reasoning: "I should look.", text: "Let me read it.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`)), usage: &llm.TokenUsage{PromptTokens: 100, CompletionTokens: 7, TotalTokens: 107}},
		{text: "It says alpha.", usage: &llm.TokenUsage{PromptTokens: 150, CompletionTokens: 5, TotalTokens: 155}},
	}})
	sid := startSession(t, c)
	res, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "what is in a.txt?\nshortly", Mode: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	got := getSession(t, c, sid)
	wantShape(t, got.UIMessages, `
user: what is in a.txt?
shortly
assistant: reasoning=I should look. text=Let me read it. [read completed] text=It says alpha.
`)
	user, answer := got.UIMessages[0], got.UIMessages[1]
	if user.TurnID != res.TurnID || answer.TurnID != res.TurnID {
		t.Errorf("turn ids %q and %q, want the turn's %q", user.TurnID, answer.TurnID, res.TurnID)
	}
	if answer.Mode != "ask" || answer.Model == "" {
		t.Errorf("answered by %q in mode %q, want both said", answer.Model, answer.Mode)
	}
	if answer.TokensIn != 250 || answer.TokensOut != 12 {
		t.Errorf("tokens %d in, %d out, want 250 and 12", answer.TokensIn, answer.TokensOut)
	}
	if answer.Text != "Let me read it.\n\nIt says alpha." {
		t.Errorf("flat text %q: what is said before and after a call is two paragraphs", answer.Text)
	}
	if len(answer.ToolBlocks) != 1 || !strings.Contains(answer.ToolBlocks[0].ArgsRaw, "a.txt") {
		t.Errorf("tool blocks %+v", answer.ToolBlocks)
	}
	if got.Title != "what is in a.txt?" {
		t.Errorf("title %q, want the first line of the first message", got.Title)
	}
	if got.RunningTurnID != "" {
		t.Errorf("no turn is running, got %q", got.RunningTurnID)
	}

	// The same in another core, from the disk.
	disk, err := sessionfile.Load(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	if shape(disk.UIMessages) != shape(got.UIMessages) || disk.Title != got.Title {
		t.Errorf("on disk the chat %q is\n%s", disk.Title, shape(disk.UIMessages))
	}
}

// A client knows where its message went before the first word of the answer,
// and one that opens the chat meanwhile gets the answer so far.
func TestSessionTurn_IsReadableWhileItRuns(t *testing.T) {
	h := newHold()
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{text: "First answer."},
		{text: "Let me read it.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{text: "It says", hold: h},
	}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "hello", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	var evs events
	done := make(chan *SessionMessageResult, 1)
	go func() {
		res, _ := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "again", Mode: "ask", OnEvent: evs.on})
		done <- res
	}()
	h.wait(t)
	mid := getSession(t, c, sid)
	first := evs.list()[0]
	var started wire.TurnStarted
	if first.Type != wire.EventTurnStarted || first.DecodeData(&started) != nil {
		t.Fatalf("the first event is %+v, want turn_started", first)
	}
	if started.UIMessageIndex != 2 || mid.UIMessages[2].Text != "again" || started.TurnID != first.TurnID || first.SessionID != sid {
		t.Errorf("turn_started %+v of %+v, want the place of the message", started, first)
	}
	if mid.RunningTurnID != started.TurnID {
		t.Errorf("running turn %q, want %q", mid.RunningTurnID, started.TurnID)
	}
	if got := shape(mid.UIMessages[3:]); !strings.HasPrefix(got, "assistant: text=Let me read it. [read completed]") {
		t.Errorf("the answer so far: %s", got)
	}
	close(h.release)
	if res := <-done; res == nil || res.TurnID != started.TurnID {
		t.Fatalf("the turn ended with %+v", res)
	}
	wantShape(t, getSession(t, c, sid).UIMessages, `
user: hello
assistant: text=First answer.
user: again
assistant: text=Let me read it. [read completed] text=It says
`)
}

// However a turn ends, the chat keeps what was said and done, and why it ended.
func TestSessionTurn_AnEndedTurnSaysWhy(t *testing.T) {
	read := func(id string) step { return step{calls: calls(aCall(id, "read", `{"path":"a.txt"}`))} }
	for name, tc := range map[string]struct {
		steps []step
		stop  bool
		asker tools.QuestionAsker
		want  string
	}{
		"the model fails after two calls": {
			steps: []step{{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))}, read("c2"), {err: errors.New("the provider went away")}},
			want:  "user: go\nassistant: text=Reading. [read completed] [read completed] (error: ",
		},
		"the person stops it in the middle of a word": {
			steps: []step{read("c1"), {text: "It sa", hold: newHold()}},
			stop:  true,
			want:  "user: go\nassistant: [read completed] text=It sa (info: the turn was stopped)\n",
		},
		"it breaks as the person stops it": {
			steps: []step{{text: "It sa", hold: newHold(), err: errors.New("the provider went away")}},
			stop:  true,
			want:  "user: go\nassistant: text=It sa (error: ",
		},
		"a tool panics": {
			steps: []step{{text: "I will ask.", calls: calls(aCall("c1", "question", `{"questions":[{"question":"which?","options":["a","b"]}]}`))}},
			asker: panicAsker{},
			want:  "user: go\nassistant: text=I will ask. [question ",
		},
		"it fails before a word is said": {
			steps: []step{{err: errors.New("no such model")}},
			want:  "user: go\nassistant: (error: ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := &scriptedLLM{steps: tc.steps}
			c, root := recordCore(t, client)
			sid := startSession(t, c)
			if tc.stop {
				h := tc.steps[len(tc.steps)-1].hold
				go func() {
					<-h.reached
					_ = c.SessionCancel(SessionCancelParams{SessionID: sid})
				}()
			}
			_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "go", Mode: "build", QuestionAsker: tc.asker})
			if err == nil {
				t.Fatal("the turn was to fail")
			}
			got := getSession(t, c, sid)
			if s := shape(got.UIMessages); !strings.HasPrefix(s, tc.want) {
				t.Errorf("the chat is\n%swant it to begin\n%s", s, tc.want)
			}
			for _, m := range got.UIMessages {
				for _, tb := range m.ToolBlocks {
					if tb.Status == "running" {
						t.Errorf("%s is left running", tb.Name)
					}
				}
			}
			disk, err := sessionfile.Load(root, sid)
			if err != nil || shape(disk.UIMessages) != shape(got.UIMessages) {
				t.Errorf("on disk (%v):\n%s", err, shape(disk.UIMessages))
			}
		})
	}
}

// A turn cut off at its step limit says so when its edits were saved too.
func TestSessionTurn_AtTheStepLimitTheChatSaysSo(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{calls: calls(aCall("c1", "write", `{"path":"new.txt","content":"x\n"}`))},
		{calls: calls(aCall("c2", "read", `{"path":"a.txt"}`))},
	}})
	sid := startSession(t, c)
	res, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "go", Mode: "build", MaxSteps: 2})
	if err != nil || res.StopReason != "max_steps" || len(res.Ops) != 1 {
		t.Fatalf("result %+v, %v: want the limit reached with one edit", res, err)
	}
	if got := shape(getSession(t, c, sid).UIMessages); !strings.Contains(got, "(info: MAX_STEPS") {
		t.Errorf("the chat does not say why the turn stopped:\n%s", got)
	}
}

// The clients used to send the model back with the answer.
func TestSessionTurn_TheListOfChatsNamesTheModel(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{{text: "Hi."}}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "go", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	got := getSession(t, c, sid)
	if want := got.UIMessages[1].Model; want == "" || got.Model != want {
		t.Errorf("the session's model is %q, its answer's %q", got.Model, want)
	}
}

type panicAsker struct{}

func (panicAsker) Ask(context.Context, []tools.QuestionItem) ([]string, error) { panic("boom") }

// The core is killed in the middle of a turn: what its last snapshot had is
// what the next one shows, and nothing in it is still running.
func TestSessionTurn_AfterTheCoreIsKilled(t *testing.T) {
	h := newHold()
	root := resumeWorkspace(t)
	c1, err := New(root, Options{LLMClient: &scriptedLLM{steps: []step{
		{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{text: "", calls: calls(aCall("c2", "todowrite", `{"todos":[{"id":"1","content":"look","status":"completed"}]}`))},
		{text: "Now", hold: h},
	}}})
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
	h.wait(t)
	path := filepath.Join(root, ".orchestra", "sessions", sid+".json")
	atCrash, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	<-done
	_ = c1.Close()
	// What the process still wrote on its way out a killed one does not write.
	// The last thing it saved was a call in progress.
	var file map[string]any
	if err := json.Unmarshal(atCrash, &file); err != nil {
		t.Fatal(err)
	}
	rows := file["ui_messages"].([]any)
	last := rows[len(rows)-1].(map[string]any)
	if last["role"] != "assistant" {
		t.Fatalf("the snapshots of a running turn have its answer so far, got %v", last)
	}
	segs := last["segments"].([]any)
	last["segments"] = append(segs, map[string]any{"kind": "tools", "tools": []any{map[string]any{"id": "c9", "name": "bash", "status": "running"}}})
	atCrash, _ = json.Marshal(file)
	if err := os.WriteFile(path, atCrash, 0o600); err != nil {
		t.Fatal(err)
	}

	const lastWords = `{"type":"final","final":{"patches":[]}}`
	c2, err := New(root, Options{LLMClient: &scriptedLLM{steps: []step{
		{calls: calls(aCall("c3", "edit", `{"path":"a.txt","search":"a0","replace":"a1"}`))}, {text: lastWords},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	got := getSession(t, c2, sid)
	if s := shape(got.UIMessages); !strings.HasPrefix(s, "user: change a.txt\nassistant: text=Reading. [read completed]") || !strings.Contains(s, "{todos}") || !strings.HasSuffix(s, "[bash failed]\n") {
		t.Fatalf("after the crash the chat is\n%s", s)
	}
	if got.RunningTurnID != "" {
		t.Errorf("nobody runs %q", got.RunningTurnID)
	}

	// Going on: the answer from before stays, the rest comes under the line
	// that says so.
	if _, err := c2.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last"}); err != nil {
		t.Fatal(err)
	}
	s := shape(getSession(t, c2, sid).UIMessages)
	if !strings.HasPrefix(s, "user: change a.txt\nassistant: text=Reading.") || !strings.HasSuffix(s, "system/info: the turn was resumed from its checkpoint\nassistant: [edit completed] text="+lastWords+"\n") || strings.Count(s, "assistant:") != 2 {
		t.Errorf("after the resume the chat is\n%s", s)
	}
}

// Turns of two sessions at once, while a third is only looked at: each answer
// is in its own chat.
func TestSessionTurn_TwoSessionsAtOnce(t *testing.T) {
	ha, hb := newHold(), newHold()
	c, _ := recordCore(t, &scriptedLLM{named: map[string][]step{
		"apples": {{text: "About apples.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))}, {text: "Apples it is", hold: ha}},
		"pears":  {{text: "About pears", hold: hb}},
	}})
	a, b := startSession(t, c), startSession(t, c)
	var wg sync.WaitGroup
	for sid, text := range map[string]string{a: "apples", b: "pears"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: text, Mode: "ask"}); err != nil {
				t.Errorf("%s: %v", text, err)
			}
		}()
	}
	ha.wait(t)
	hb.wait(t)
	if ga, gb := getSession(t, c, a), getSession(t, c, b); ga.RunningTurnID == "" || gb.RunningTurnID == "" || ga.RunningTurnID == gb.RunningTurnID {
		t.Errorf("running turns %q and %q", ga.RunningTurnID, gb.RunningTurnID)
	}
	close(ha.release)
	close(hb.release)
	wg.Wait()
	wantShape(t, getSession(t, c, a).UIMessages, "user: apples\nassistant: text=About apples. [read completed] text=Apples it is\n")
	wantShape(t, getSession(t, c, b).UIMessages, "user: pears\nassistant: text=About pears\n")
}

// A message said while the turn works is in the chat where the model got it.
func TestSessionTurn_KeepsWhatThePersonSaidMeanwhile(t *testing.T) {
	h := newHold()
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{text: "Reading", hold: h, calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{text: "Shortly: alpha."},
	}})
	sid := startSession(t, c)
	done := make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "read a.txt", Mode: "ask"})
		done <- err
	}()
	h.wait(t)
	if res, err := c.SessionInterject(wire.SessionInterjectParams{SessionID: sid, Content: "be brief"}); err != nil || !res.Accepted {
		t.Fatalf("interject: %+v %v", res, err)
	}
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	wantShape(t, getSession(t, c, sid).UIMessages, `
user: read a.txt
assistant: text=Reading [read completed]
system/interjection: be brief
assistant: text=Shortly: alpha.
`)
}

// The mode the person let the agent switch to answers in the same turn.
func TestSessionTurn_KeepsBothHalvesOfASwitchedTurn(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{text: "This needs a plan.", calls: calls(aCall("c1", "mode_switch", `{"mode":"plan","reason":"think first"}`))},
		{text: "Here is the plan.", calls: calls(aCall("c2", "todowrite", `{"todos":[{"id":"1","content":"write it","status":"completed"}]}`))},
		{text: "Planned."},
	}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "plan it", Mode: "ask", QuestionAsker: yesAsker{}}); err != nil {
		t.Log(err) // how a plan turn ends is not the point here
	}
	s := shape(getSession(t, c, sid).UIMessages)
	if !strings.HasPrefix(s, "user: plan it\nassistant: text=This needs a plan. [mode_switch completed]") || !strings.Contains(s, "text=Here is the plan. [todowrite completed]") || strings.Count(s, "assistant:") != 1 {
		t.Errorf("the chat is\n%s", s)
	}
}

// A rewind keeps the message it goes back to and nothing of its answer; a
// branch from it takes what came before.
func TestSessionTurn_RewindAndFork(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{text: "One."},
		{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))}, {text: "Two."},
		{text: "Two, better."},
	}})
	sid := startSession(t, c)
	say := func(text string) {
		t.Helper()
		if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: text, Mode: "ask"}); err != nil {
			t.Fatal(err)
		}
	}
	say("first")
	say("second")
	fork, err := c.SessionFork(SessionForkParams{SessionID: sid, UIMessageIndex: 2})
	if err != nil {
		t.Fatal(err)
	}
	wantShape(t, getSession(t, c, fork.SessionID).UIMessages, "user: first\nassistant: text=One.\n")
	if _, err := c.SessionRewind(SessionRewindParams{SessionID: sid, UIMessageIndex: 2}); err != nil {
		t.Fatal(err)
	}
	say("second, please")
	wantShape(t, getSession(t, c, sid).UIMessages, `
user: first
assistant: text=One.
user: second
user: second, please
assistant: text=Two, better.
`)
}

// A compaction rewrites what the model remembers, not what the person read.
func TestSessionTurn_SurvivesACompaction(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte(strings.Repeat("alpha beta gamma\n", 600)), 0o644); err != nil {
		t.Fatal(err)
	}
	c := setupRewriteCore(t, root, &scriptedLLM{steps: []step{
		{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))},
		{text: "Read once."}, {text: "Read twice."}, {text: "Read thrice."},
	}}, 10)
	sid := startSession(t, c)
	seedPriorTurn(t, c, root, sid, 12, 2000)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "read a.txt", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	s := shape(getSession(t, c, sid).UIMessages)
	if !strings.HasPrefix(s, "user: read a.txt\nassistant: ") || !strings.Contains(s, "Read") || strings.Count(s, "\n") != 2 {
		t.Errorf("the chat is\n%s", s)
	}
}

// A tool result of megabytes does not go into the chat's file.
func TestSessionTurn_AHugeToolResult(t *testing.T) {
	c, root := recordCore(t, &scriptedLLM{steps: []step{
		{text: "Reading.", calls: calls(aCall("c1", "read", `{"path":"big.txt"}`))},
		{text: "It is big."},
	}})
	if err := os.WriteFile(filepath.Join(root, "big.txt"), []byte(strings.Repeat("0123456789abcde\n", 5<<20/16)), 0o644); err != nil {
		t.Fatal(err)
	}
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "read big.txt", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	got := getSession(t, c, sid)
	if s := shape(got.UIMessages); !strings.HasPrefix(s, "user: read big.txt\nassistant: text=Reading. [read ") || strings.Count(s, "\n") != 2 {
		t.Errorf("the chat is\n%s", s)
	}
	if n := len(got.UIMessages[1].ToolBlocks[0].Result); n > 4096 {
		t.Errorf("the row keeps %d bytes of the result", n)
	}
	if info, err := os.Stat(filepath.Join(root, ".orchestra", "sessions", sid+".json")); err != nil || info.Size() > 1<<20 {
		t.Errorf("the session file: %v %v", info, err)
	}
}

// What an old client sends after a turn — its own picture of the whole chat —
// changes nothing of what the core has, mid-turn or after.
func TestSessionTurn_AnOldClientsSyncAddsNothing(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{{text: "One.", calls: calls(aCall("c1", "read", `{"path":"a.txt"}`))}, {text: "Two."}}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "go", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	before := getSession(t, c, sid)
	if _, err := c.SessionUISync(SessionUISyncParams{SessionID: sid, Title: "go", UIMessages: []sessionfile.UIMessage{
		{Role: "user", Text: "go"},
		{Role: "assistant", Text: "One.\n\nTwo.", ToolBlocks: []sessionfile.UIToolBlock{{ID: "c1", Name: "read", Status: "completed"}}},
	}}); err != nil {
		t.Fatal(err)
	}
	after := getSession(t, c, sid)
	if shape(after.UIMessages) != shape(before.UIMessages) {
		t.Errorf("after the sync the chat is\n%s", shape(after.UIMessages))
	}
}

// An event of the turn used to make all rows of the turn again and put them
// into the session, however long the turn was already.
func TestTurnRecord_AnEventCostsTheSameInALongTurn(t *testing.T) {
	cost := func(calls int) float64 {
		sess := coresession.NewWithID("s")
		sess.Lock()
		rec := newTurnRecord(sess, "t1")
		sess.Unlock()
		notify := rec.tee(nil)
		for i := range calls {
			id := fmt.Sprintf("c%d", i)
			notify(wire.NotifyAgentEvent, wire.AgentEvent{Step: i, Type: wire.EventToolCallStart, ToolCallID: id, ToolCallName: "read"})
			notify(wire.NotifyAgentEvent, wire.AgentEvent{Step: i, Type: wire.EventToolCallCompleted, ToolCallID: id, ToolCallName: "read", Content: "ok"})
		}
		notify(wire.NotifyAgentEvent, wire.AgentEvent{Step: calls, Type: wire.EventToolCallStart, ToolCallID: "last", ToolCallName: "write"})
		return testing.AllocsPerRun(20, func() {
			notify(wire.NotifyAgentEvent, wire.AgentEvent{Step: calls, Type: wire.EventToolCallDelta, ToolCallID: "last", ToolCallName: "write", ArgsDelta: "x"})
		})
	}
	short, long := cost(5), cost(300)
	if long > short+5 {
		t.Errorf("a piece of an argument takes %.0f allocations after 5 calls and %.0f after 300", short, long)
	}
}

// Nothing of the turn but its words comes for minutes: no step ends, so no
// other snapshot is made.
func TestTurnRecord_AKilledCoreLeavesTheAnswerSoFar(t *testing.T) {
	defer func(d time.Duration) { recordSaveEvery = d }(recordSaveEvery)
	recordSaveEvery = 20 * time.Millisecond
	h := newHold()
	c, root := recordCore(t, &scriptedLLM{steps: []step{{text: "half of the answer", hold: h}}})
	sid := startSession(t, c)
	done := make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "one", Mode: "ask"})
		done <- err
	}()
	h.wait(t)
	deadline := time.Now().Add(20 * time.Second)
	saved := func() bool {
		snap, err := sessionfile.Load(root, sid)
		return err == nil && strings.Contains(shape(snap.UIMessages), "half of the answer")
	}
	for !saved() {
		if time.Now().After(deadline) {
			t.Error("the file of the chat has nothing of the answer the model is giving")
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(h.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// Everybody who looks at the chat while the turn goes on sees it up to its last
// event, and nobody waits for anybody for good.
func TestTurnRecord_ReadAndSavedWhileItIsWritten(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{})
	sid := startSession(t, c)
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, sid)
	if err != nil {
		t.Fatal(err)
	}
	sess.Lock()
	sess.SetCancel(func() {})
	sess.SetRunningTurn("t1")
	rec := newTurnRecord(sess, "t1")
	sess.Unlock()
	onEvent, flush := buildAgentOnEvent(rec.tee(nil), EventEnvelope{SessionID: sid, TurnID: "t1"})

	const words = 300
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for _, look := range []func(){
		func() { getSession(t, c, sid) },
		func() {
			if _, err := c.SessionUISync(SessionUISyncParams{SessionID: sid, UIMessages: []sessionfile.UIMessage{{Role: "system", SystemKind: "info", Text: "a note"}}}); err != nil {
				t.Error(err)
			}
		},
		func() { c.saveRunning(sess, "t1") },
	} {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				look()
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	for i := range words {
		onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: fmt.Sprintf("w%d ", i)}})
		if i%50 == 0 {
			onEvent(agent.AgentEvent{Step: 1, Stream: llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: fmt.Sprint(i), ToolCallName: "read"}})
			if got := shape(getSession(t, c, sid).UIMessages); !strings.Contains(got, fmt.Sprintf("w%d", i)) {
				t.Errorf("w%d is said and session.get does not have it", i)
			}
		}
	}
	flush()
	rec.finish(nil, false)
	close(stop)
	readers.Wait()
	sess.Lock()
	sess.ClearCancel()
	got := shape(sess.UIMessages())
	sess.Unlock()
	for _, want := range []string{fmt.Sprintf("w%d", words-1), "a note"} {
		if strings.Count(got, want) != 1 {
			t.Errorf("%q is there %d times:\n%s", want, strings.Count(got, want), got)
		}
	}
}

// The agent's own words for an answer that broke off are what the record and
// the clients know it by (uimodel.CutOffNotice).
func TestSessionTurn_AnAnswerCutOffIsNotInTheChatTwice(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{steps: []step{
		{text: "The file is", err: io.ErrUnexpectedEOF},
		{text: "The file is empty."},
	}})
	sid := startSession(t, c)
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "what is in it?", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	got := shape(getSession(t, c, sid).UIMessages)
	if !strings.Contains(got, uimodel.CutOffNotice) || strings.Count(got, "The file is") != 1 {
		t.Fatalf("the chat is\n%s", got)
	}
}
