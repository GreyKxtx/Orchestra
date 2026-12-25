package uimodel

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/cmdresult"
	"github.com/orchestra/orchestra/protocol/wire"
)

const (
	// InterruptedResult is the result of a call the turn ended without.
	InterruptedResult = wire.ResultInterrupted
	// UnfinishedCallResult is the result of a call the model began to write and
	// the turn went on without: an answer cut off or refused, then asked again.
	UnfinishedCallResult = "skipped: the call was not run"
	// StoppedNotice says the person stopped the turn.
	StoppedNotice = "the turn was stopped"
	// CutOffNotice begins what the agent says when an answer broke off on its
	// way and it asks for it again. The clients' recorder knows it too
	// (ui/vscode/src/shared/turnRecord.js).
	CutOffNotice = "LLM stream cut off mid-answer"

	// maxLiveOutputRunes bounds what a running command's row keeps of its
	// output: the tail, which is what a person watches.
	maxLiveOutputRunes = 32_000
)

// TurnRecorder folds the notifications of one turn into the rows its chat
// shows for it: the answer in the order it was made, and between its parts
// what the person said meanwhile. The core records a session's turns with it
// and the TUI draws the running one from it, so the two cannot differ.
//
// It does no I/O and reads no clock: the caller says when each thing happened.
// It is not safe for concurrent use.
type TurnRecorder struct {
	turnID      string
	mode, model string

	rows []Message
	// open: the last row is the answer's and takes what comes next.
	open bool
	// step counts the steps that ended. The events' own number does not do:
	// it begins again when the turn goes on in another mode.
	step      int
	startedAt time.Time // of the row that opens next
	usage     usageCount
	finished  bool
}

// usageCount is what the provider counted before the answer had a row.
type usageCount struct{ in, out, ctx int }

// NewTurnRecorder starts the record of a turn that began at startedAt.
func NewTurnRecorder(turnID string, startedAt time.Time) *TurnRecorder {
	return &TurnRecorder{turnID: turnID, startedAt: startedAt}
}

// SetAgent says which mode and model answer. What is already said keeps the
// ones it was said by.
func (r *TurnRecorder) SetAgent(mode, model string) {
	r.mode, r.model = mode, model
	if m := r.current(); m != nil && m.Mode == "" && m.Model == "" {
		m.Mode, m.Model = mode, model
	}
}

// Notify takes one notification as it goes out to the client. params is the
// wire type the core sends or the JSON it arrives as. It reports whether the
// notification is one the rows are made of.
func (r *TurnRecorder) Notify(at time.Time, method string, params any) bool {
	switch method {
	case wire.NotifyAgentEvent:
		var ev wire.AgentEvent
		return decodeParams(params, &ev) && r.Event(at, ev)
	case wire.NotifyExecOutputChunk:
		var chunk wire.ExecOutputChunk
		return decodeParams(params, &chunk) && r.ExecOutput(at, chunk)
	}
	return false
}

// decodeParams reads params into v: the wire value itself, or its JSON.
func decodeParams[T any](params any, v *T) bool {
	switch p := params.(type) {
	case T:
		*v = p
		return true
	case *T:
		if p == nil {
			return false
		}
		*v = *p
		return true
	case json.RawMessage:
		return json.Unmarshal(p, v) == nil
	}
	return false
}

// Event takes one agent/event. A subagent's are its own chat's, not this one's.
func (r *TurnRecorder) Event(at time.Time, ev wire.AgentEvent) bool {
	if r.finished || strings.EqualFold(ev.Scope, "child") {
		return false
	}
	switch ev.Type {
	case wire.EventReasoningDelta:
		if ev.Content != "" {
			r.segment(at, SegmentReasoning).Text += ev.Content
		}
	case wire.EventMessageDelta:
		if ev.Content != "" {
			r.segment(at, SegmentText).Text += ev.Content
		}
	case wire.EventToolCallStart:
		r.callStarted(at, ev)
	case wire.EventToolCallDelta:
		if tb := r.runningCall(ev.ToolCallID, ev.ToolCallName); tb != nil {
			tb.ArgsRaw += ev.ArgsDelta
		}
	case wire.EventToolCallCompleted:
		r.callCompleted(at, ev)
	case wire.EventStepDone:
		r.stepDone(at, ev.Content)
	case wire.EventRecoverableError:
		if strings.HasPrefix(ev.Content, CutOffNotice) {
			// Asked for again from its beginning: what came of it goes, as with
			// a refused one.
			r.stepDone(at, "invalid")
		}
		if kind, text := noticeOf(ev.Content); text != "" {
			r.notice(at, kind, text)
		}
	case wire.EventModeRoute:
		// Only a switch the person approved: where "agent" sent the turn is what
		// that mode is for.
		var moved wire.ModeRoute
		if ev.DecodeData(&moved) == nil && moved.From != "" && moved.From != "agent" && moved.To != "" {
			r.notice(at, SystemKindInfo, "mode: "+moved.From+" → "+moved.To)
		}
	case wire.EventProviderSwitched:
		// The clients read it back out of these words, as they do a mode's.
		var moved wire.ProviderSwitched
		if ev.DecodeData(&moved) == nil && moved.From != "" && moved.To != "" {
			r.notice(at, SystemKindInfo, "provider: "+moved.From+" → "+moved.To+" ("+moved.Reason+")")
		}
	case wire.EventTodosUpdated:
		var todos []TodoItem
		if json.Unmarshal([]byte(ev.Content), &todos) == nil && len(todos) > 0 {
			r.todos(at, todos)
		}
	case wire.EventStepUsage:
		var u wire.Usage
		if ev.DecodeData(&u) == nil {
			r.addUsage(u)
		}
	case wire.EventUserMessage:
		r.interjection(at, ev.Content)
	default:
		return false
	}
	return true
}

// ExecOutput takes a piece of a running command's output. The call's result
// replaces it all when the command ends.
func (r *TurnRecorder) ExecOutput(_ time.Time, chunk wire.ExecOutputChunk) bool {
	if r.finished || chunk.Chunk == "" || strings.EqualFold(chunk.Scope, "child") {
		return false
	}
	var running *ToolBlock
	r.eachCall(func(tb *ToolBlock) bool {
		if tb.Status == ToolBlockRunning && chunk.ToolCallID != "" && tb.ID == chunk.ToolCallID {
			running = tb
			return false
		}
		return true
	})
	// Without a name, or for a call the model gave none, the step's command.
	named := running != nil
	r.eachCall(func(tb *ToolBlock) bool {
		if named {
			return false
		}
		if tb.Status != ToolBlockRunning || tb.step != chunk.Step {
			return true
		}
		if running == nil {
			running = tb
		}
		// Calls of one step run side by side; the output is a command's.
		if cmdresult.IsCommand(strings.ToLower(tb.Name)) {
			running = tb
			return false
		}
		return true
	})
	if running == nil {
		return false
	}
	out := running.Result + chunk.Chunk
	if len(out) > maxLiveOutputRunes {
		if runes := []rune(out); len(runes) > maxLiveOutputRunes {
			out = "…" + string(runes[len(runes)-maxLiveOutputRunes:])
		}
	}
	running.Result = out
	return true
}

// Finish ends the record: err is why the turn failed, cancelled that the
// person stopped it. What was still running did not get to end. The turn's
// last words are why it stopped short, when it did.
// It says false when the record had ended before.
func (r *TurnRecorder) Finish(at time.Time, err error, cancelled bool) bool {
	if r.finished {
		return false
	}
	r.eachCall(func(tb *ToolBlock) bool {
		if tb.Status == ToolBlockRunning {
			InterruptCall(tb)
		}
		return true
	})
	switch {
	case cancelled:
		r.notice(at, SystemKindInfo, StoppedNotice)
	case err != nil:
		text := strings.TrimSpace(err.Error())
		if text == "" {
			text = "the turn failed"
		}
		r.notice(at, SystemKindError, text)
	}
	r.closeRow(at)
	r.finished = true
	return true
}

// InterruptCall marks a call that will not end. What its command had printed
// stays, as much of it as a chat keeps of any command's output.
func InterruptCall(tb *ToolBlock) {
	tb.Status = ToolBlockFailed
	if cmdresult.IsCommand(strings.ToLower(tb.Name)) {
		tb.Result = cmdresult.CutText(tb.Result, cmdresult.StoredLimit)
	}
	tb.Result = wire.Interrupted(tb.Result)
}

// Rows returns the turn's rows after the message that began it, in the order
// of the chat. An answer that has said and done nothing yet is no row. The
// result shares nothing the recorder will change.
func (r *TurnRecorder) Rows() []Message {
	out := make([]Message, 0, len(r.rows))
	for i := range r.rows {
		m := r.rows[i]
		if m.Role == RoleAssistant {
			if !m.HasVisibleContent() {
				continue
			}
			m.Segments = append([]Segment(nil), m.Segments...)
			for si := range m.Segments {
				seg := &m.Segments[si]
				seg.Tools = append([]ToolBlock(nil), seg.Tools...)
				seg.Todos = append([]TodoItem(nil), seg.Todos...)
			}
			m.SyncProjections()
			m.Streaming = r.open && i == len(r.rows)-1
		}
		out = append(out, m)
	}
	return out
}

// current is the row the answer goes on in; nil when the next thing opens one.
func (r *TurnRecorder) current() *Message {
	if !r.open {
		return nil
	}
	return &r.rows[len(r.rows)-1]
}

func (r *TurnRecorder) row(at time.Time) *Message {
	if m := r.current(); m != nil {
		return m
	}
	started := r.startedAt
	if started.IsZero() {
		started = at
	}
	r.startedAt = time.Time{}
	r.rows = append(r.rows, Message{
		Role: RoleAssistant, TurnID: r.turnID, StartedAt: started,
		Mode: r.mode, Model: r.model,
		TokensIn: r.usage.in, TokensOut: r.usage.out, PromptCtx: r.usage.ctx,
	})
	r.usage = usageCount{}
	r.open = true
	return r.current()
}

// closeRow ends the row the answer goes on in.
func (r *TurnRecorder) closeRow(at time.Time) {
	m := r.current()
	if m == nil {
		return
	}
	r.open = false
	if !m.HasVisibleContent() {
		// What it cost is still the turn's.
		r.usage = usageCount{in: m.TokensIn, out: m.TokensOut, ctx: m.PromptCtx}
		r.startedAt = m.StartedAt
		r.rows = r.rows[:len(r.rows)-1]
		return
	}
	if d := at.Sub(m.StartedAt); d > 0 {
		m.Duration = d
	}
}

// segment is the part of the answer that takes more of kind: the last one, or
// a new one. Text goes on only within its step.
func (r *TurnRecorder) segment(at time.Time, kind SegmentKind) *Segment {
	m := r.row(at)
	if n := len(m.Segments); n > 0 {
		if last := &m.Segments[n-1]; last.Kind == kind && (kind == SegmentTools || last.step == r.step) {
			return last
		}
	}
	m.Segments = append(m.Segments, Segment{Kind: kind, step: r.step})
	return &m.Segments[len(m.Segments)-1]
}

// eachCall visits the turn's calls from the newest until f returns false.
func (r *TurnRecorder) eachCall(f func(*ToolBlock) bool) {
	for ri := len(r.rows) - 1; ri >= 0; ri-- {
		segs := r.rows[ri].Segments
		for si := len(segs) - 1; si >= 0; si-- {
			for ti := len(segs[si].Tools) - 1; ti >= 0; ti-- {
				if !f(&segs[si].Tools[ti]) {
					return
				}
			}
		}
	}
}

// runningCall finds the call an event is about. Some models stream their calls
// without an id and the agent names them only when it runs them: such a call
// is the oldest running one without an id, of that name when there is one.
func (r *TurnRecorder) runningCall(id, name string) *ToolBlock {
	var byID, byName, unnamed *ToolBlock
	r.eachCall(func(tb *ToolBlock) bool {
		if tb.Status != ToolBlockRunning {
			return true
		}
		if id != "" && tb.ID == id {
			byID = tb
			return false
		}
		if tb.ID == "" {
			unnamed = tb
			if tb.Name == name {
				byName = tb
			}
		}
		return true
	})
	switch {
	case byID != nil:
		return byID
	case byName != nil:
		return byName
	}
	return unnamed
}

func (r *TurnRecorder) callStarted(at time.Time, ev wire.AgentEvent) {
	if ev.ToolCallID != "" {
		if tb := r.runningCall(ev.ToolCallID, ""); tb != nil && tb.ID == ev.ToolCallID {
			return // announced twice
		}
	}
	seg := r.segment(at, SegmentTools)
	seg.Tools = append(seg.Tools, ToolBlock{
		ID: ev.ToolCallID, Name: callName(ev), Status: ToolBlockRunning, StartedAt: at, step: ev.Step,
	})
}

// callCompleted ends a call with its result. A call nobody saw start — an
// answer that did not come as a stream — is shown too.
func (r *TurnRecorder) callCompleted(at time.Time, ev wire.AgentEvent) {
	tb := r.runningCall(ev.ToolCallID, ev.ToolCallName)
	if tb == nil {
		seg := r.segment(at, SegmentTools)
		seg.Tools = append(seg.Tools, ToolBlock{ID: ev.ToolCallID, Name: callName(ev), step: ev.Step})
		tb = &seg.Tools[len(seg.Tools)-1]
	}
	if tb.ID == "" {
		tb.ID = ev.ToolCallID
	}
	tb.Status = CallStatus(ev.Content)
	tb.Result = keptResult(tb.Name, ev.Content)
	tb.Diagnostics = nil
	for _, d := range ev.Diagnostics {
		tb.Diagnostics = append(tb.Diagnostics, ToolDiagnostic(d))
	}
	tb.Attachments = nil
	for _, a := range ev.Attachments {
		tb.Attachments = append(tb.Attachments, ToolAttachment(a))
	}
	// The tool's own time as the core measured it. From start to end would count
	// the wait for the person, and what no figure came with has no honest one.
	tb.Duration = 0
	if ev.DurationMS != nil {
		tb.Duration = time.Duration(*ev.DurationMS) * time.Millisecond
	}
}

// keptResult is what a row keeps of a call's result: of a command's output
// less than the event carries, since the chat holds every one of them.
func keptResult(name, content string) string {
	if cmdresult.IsCommand(name) {
		if printed, ok := strings.CutSuffix(content, "\n["+InterruptedResult+"]"); ok {
			return wire.Interrupted(cmdresult.CutText(printed, cmdresult.StoredLimit))
		}
		if kept, ok := cmdresult.Cut([]byte(content), cmdresult.StoredLimit); ok {
			return kept
		}
	}
	return content
}

func callName(ev wire.AgentEvent) string {
	if ev.ToolCallName == "" {
		return "tool"
	}
	return ev.ToolCallName
}

// CallStatus reads how a call ended from its result, which is where the agent
// puts it.
func CallStatus(result string) ToolBlockStatus {
	switch {
	case strings.HasPrefix(result, "error: "), result == InterruptedResult, strings.HasSuffix(result, "\n["+InterruptedResult+"]"):
		return ToolBlockFailed
	case strings.HasPrefix(result, "skipped: "):
		return ToolBlockSkipped
	}
	return ToolBlockCompleted
}

// stepDone ends a step. An invalid one is asked again: its text is taken back.
// A call of the step that has no result by now was never run.
func (r *TurnRecorder) stepDone(at time.Time, how string) {
	if m := r.current(); m != nil && how == "invalid" {
		kept := m.Segments[:0]
		for _, seg := range m.Segments {
			if seg.Kind != SegmentText || seg.step != r.step {
				kept = append(kept, seg)
			}
		}
		m.Segments = kept
	}
	if how != "final" {
		r.eachCall(func(tb *ToolBlock) bool {
			if tb.Status == ToolBlockRunning {
				tb.Status, tb.Result = ToolBlockSkipped, UnfinishedCallResult
			}
			return true
		})
	}
	r.step++
}

// notice puts a line about the turn where it happened, once.
func (r *TurnRecorder) notice(at time.Time, kind SystemKind, text string) {
	m := r.row(at)
	for _, seg := range m.Segments {
		if seg.Kind == SegmentNotice && seg.NoticeKind == kind && seg.Text == text {
			return
		}
	}
	m.Segments = append(m.Segments, Segment{Kind: SegmentNotice, Text: text, NoticeKind: kind, step: r.step})
}

// noticeOf reads a recoverable_error: what kind of news it is, and its text as
// the core said it — a client puts it in the person's language. "" is news to
// nobody: an empty answer the agent simply asked for again.
func noticeOf(content string) (SystemKind, string) {
	text := strings.TrimSpace(content)
	if text == "" || strings.Contains(text, "Model returned an empty response") {
		return "", ""
	}
	for _, housekeeping := range []string{"CONTEXT_PRESSURE", "CONTEXT_COMPACTED", "MAX_STEPS", "контекст переполнен", "the turn was stopped"} {
		if strings.HasPrefix(text, housekeeping) {
			return SystemKindInfo, text
		}
	}
	return SystemKindRetry, text
}

// todos keeps the answer's one checklist current.
func (r *TurnRecorder) todos(at time.Time, items []TodoItem) {
	m := r.row(at)
	for i := range m.Segments {
		if m.Segments[i].Kind == SegmentTodos {
			m.Segments[i].Todos = items
			return
		}
	}
	m.Segments = append(m.Segments, Segment{Kind: SegmentTodos, Todos: items, step: r.step})
}

// addUsage adds what the provider counted for one model call. An estimate is
// not spend.
func (r *TurnRecorder) addUsage(u wire.Usage) {
	if strings.EqualFold(u.Source, "estimate") {
		return
	}
	m := r.current()
	if m == nil {
		r.usage.add(u)
		return
	}
	c := usageCount{in: m.TokensIn, out: m.TokensOut, ctx: m.PromptCtx}
	c.add(u)
	m.TokensIn, m.TokensOut, m.PromptCtx = c.in, c.out, c.ctx
}

func (c *usageCount) add(u wire.Usage) {
	c.in += u.PromptTokens
	c.out += u.CompletionTokens
	if u.PromptTokens > 0 {
		c.ctx = u.PromptTokens
	}
}

// interjection puts what the person said where the model got it: under the
// answer so far. The rest of the answer is a new row below it.
func (r *TurnRecorder) interjection(at time.Time, text string) {
	r.closeRow(at)
	r.startedAt = at
	r.rows = append(r.rows, Message{Role: RoleSystem, SystemKind: SystemKindInterjection, Text: text, TurnID: r.turnID})
}
