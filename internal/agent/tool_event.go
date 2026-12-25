package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/agent/format"
	"github.com/orchestra/orchestra/internal/attachments"
	"github.com/orchestra/orchestra/internal/cmdresult"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

const toolCompletedPreviewMax = 256

// callReport is one call's way to the client: what is known of it so far,
// which its events carry.
type callReport struct {
	// ctx is the turn's: once it is cancelled, the person has stopped the turn.
	ctx      context.Context
	step     int
	id, name string
	info     CallInfo
}

// announceCall says a call's arguments are whole, before anything checks or
// runs it, and starts its report. The event carries the target and never the
// arguments: they can hold file text and secrets.
func (a *Agent) announceCall(ctx context.Context, step int, name, toolCallID string, input json.RawMessage) *callReport {
	r := &callReport{ctx: ctx, step: step, id: toolCallID, name: name}
	r.info.Target = a.toolTarget(ctx, name, input)
	a.emitCall(r, llm.StreamEvent{
		Kind:         llm.StreamEventToolCallReady,
		ToolCallName: name,
		ToolCallID:   toolCallID,
	})
	return r
}

func (a *Agent) emitCall(r *callReport, ev llm.StreamEvent) {
	if a.opts.OnEvent == nil {
		return
	}
	info := r.info
	_ = format.SafeRun("OnEvent "+string(ev.Kind), func() {
		a.opts.OnEvent(AgentEvent{Step: r.step, Stream: ev, Call: &info})
	})
}

// reportCallEnd sends the call's tool_call_completed: what came of it.
func (a *Agent) reportCallEnd(r *callReport, out []byte, callErr error) {
	if printed, cut := r.cutShort(out, callErr); cut {
		a.emitCall(r, llm.StreamEvent{
			Kind:         llm.StreamEventToolCallCompleted,
			ToolCallName: r.name,
			ToolCallID:   r.id,
			Content:      wire.Interrupted(printed),
		})
		return
	}
	a.emitCall(r, toolCallCompletedStreamEvent(r.name, r.id, out, callErr))
}

// cutShort reports whether the call ended because the run it belongs to was
// cancelled, and what its command had printed by then. For the turn's own call
// that is the person's stop. A subagent's run is also cancelled by task_cancel,
// a stale contract, the turn's budget or a waiter that gave up: its call did
// not fail either, and why the subagent ended is in its child_done. What had
// ended well before that keeps its result.
func (r *callReport) cutShort(out []byte, callErr error) (printed string, cut bool) {
	if r.ctx == nil || !errors.Is(r.ctx.Err(), context.Canceled) {
		return "", false
	}
	if callErr != nil {
		return "", true
	}
	var res struct {
		ExitCode int    `json:"exit_code"`
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		Error    string `json:"error"`
		Results  []struct {
			Status string `json:"status"`
		} `json:"results"`
	}
	if json.Unmarshal(out, &res) != nil {
		return "", false
	}
	if cmdresult.IsCommand(r.name) && res.ExitCode != 0 {
		// As the page shows a command's output: what went wrong first.
		printed = strings.TrimLeft(strings.TrimRight(res.Stderr, "\n")+"\n"+res.Stdout, "\n")
		return cmdresult.CutText(printed, cmdresult.EventLimit), true
	}
	// Tools that wait for others tell of a stop in their result.
	for _, r := range res.Results { // task_wait for several
		if r.Status == "cancelled" {
			return "", true
		}
	}
	return "", res.Error != ""
}

// reportCallSkipped tells the UI that a call it saw begin was not run, and why.
// "skipped: " is what every client reads that from, as "error: " is a failure.
func (a *Agent) reportCallSkipped(r *callReport, why string) {
	a.emitCall(r, llm.StreamEvent{
		Kind:         llm.StreamEventToolCallCompleted,
		ToolCallName: r.name,
		ToolCallID:   r.id,
		Content:      "skipped: " + why,
	})
}

// reportCallDenied tells the UI that a gate or a hook refused a call. Its row
// spins until the step is over otherwise.
func (a *Agent) reportCallDenied(r *callReport, reason string) {
	a.reportCallEnd(r, nil, errors.New("denied: "+reason))
}

// noDuration is the time of a call that waited for the person for a time
// nobody measured.
const noDuration = time.Duration(-1)

// ran records a call that the runtime ran to its end, well or not: how long
// the tool itself took (noDuration leaves it out, as it does for a tool that
// waits on others), and what a successful one left to tell. ctx is the
// call's: a command of a stopped turn has no code of its own.
func (a *Agent) ran(ctx context.Context, r *callReport, took time.Duration, out []byte, callErr error) {
	if took >= 0 {
		ms := took.Milliseconds()
		r.info.DurationMS = &ms
	}
	if callErr != nil {
		return
	}
	switch r.name {
	case "write", "edit":
		r.info.Target = linesFromResult(r.info.Target, out)
	case "bash":
		var res struct {
			ExitCode *int `json:"exit_code"`
		}
		// Negative is a process ended by a signal, not one that ended.
		if ctx.Err() == nil && json.Unmarshal(out, &res) == nil && res.ExitCode != nil && *res.ExitCode >= 0 {
			r.info.ExitCode = res.ExitCode
		}
	case "browser.screenshot":
		r.info.Attachments = a.keepShot(out)
	}
}

// keepShot keeps a browser screenshot in the project, so that the chat can
// show it. The model's result is not touched, and a picture that cannot be
// kept does not fail the call.
func (a *Agent) keepShot(out []byte) []wire.EventAttachment {
	var res struct {
		Image string `json:"image"`
	}
	if json.Unmarshal(out, &res) != nil {
		return nil
	}
	data, ok := attachments.DecodeImage(res.Image)
	if !ok {
		return nil
	}
	rel, mime, err := attachments.SaveShot(a.tools.WorkspaceRoot(), data)
	if err != nil {
		a.logf("browser screenshot not kept: %v", err)
		return nil
	}
	return []wire.EventAttachment{{Path: rel, MIME: mime}}
}

// clockedAsker is the asker with the clock of the work that asks stopped.
type clockedAsker struct{ tools.QuestionAsker }

func (a clockedAsker) Ask(ctx context.Context, questions []tools.QuestionItem) ([]string, error) {
	defer permission.Asking(ctx)()
	return a.QuestionAsker.Ask(ctx, questions)
}

// consentClock counts the time a running tool spends waiting for the person,
// whom it can ask by itself: a language server to install. Such a question can
// come under a context of its own, and is still the call's: it stops the clock
// of the call's agent, and goes when the call does.
type consentClock struct {
	permission.Requester
	call   context.Context
	waited atomic.Int64
}

func (c *consentClock) RequestPermission(ctx context.Context, req permission.Request) (permission.Response, error) {
	start := time.Now()
	defer func() { c.waited.Add(int64(time.Since(start))) }()
	defer permission.Asking(c.call)()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(c.call, cancel)()
	return c.Requester.RequestPermission(ctx, req)
}

// timed runs one tool call and says how long the tool itself took.
func timed(ctx context.Context, call func(context.Context) ([]byte, error)) ([]byte, time.Duration, error) {
	var clock *consentClock
	if r := permission.RequesterFrom(ctx); r != nil {
		clock = &consentClock{Requester: r, call: ctx}
		ctx = permission.WithRequester(ctx, clock)
	}
	ctx, unmeasured := permission.WithWaitMark(ctx)
	start := time.Now()
	out, err := call(ctx)
	took := time.Since(start)
	if clock != nil {
		took -= time.Duration(clock.waited.Load())
	}
	if unmeasured.Load() {
		took = noDuration
	}
	return out, took, err
}

const (
	skippedDuplicate = "the same call with the same arguments has already run"
	skippedRepeat    = "the same call with the same arguments was made too many times"
	skippedTwin      = "the same call with the same arguments ran in this step"
)

// toolCallCompletedStreamEvent builds the UI-facing tool_call_completed event.
func toolCallCompletedStreamEvent(name, toolCallID string, out []byte, callErr error) llm.StreamEvent {
	ev := llm.StreamEvent{
		Kind:         llm.StreamEventToolCallCompleted,
		ToolCallName: name,
		ToolCallID:   toolCallID,
	}
	if callErr != nil {
		ev.Content = toolCompletedPreview("error: " + callErr.Error())
		return ev
	}
	ev.Content = toolCompletedPreview(string(out))
	if cmdresult.IsCommand(name) {
		if result, ok := cmdresult.Cut(out, cmdresult.EventLimit); ok {
			ev.Content = result
		}
	}
	if name == "write" || name == "edit" {
		ev.Diagnostics = format.ExtractDiagnosticsJSON(out)
	}
	return ev
}

// toolCompletedPreview is the start of a result, cut between two letters. A
// command's result goes whole or cut in the middle instead (internal/cmdresult).
func toolCompletedPreview(s string) string {
	if len(s) <= toolCompletedPreviewMax {
		return s
	}
	cut := toolCompletedPreviewMax
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "...(truncated)"
}
