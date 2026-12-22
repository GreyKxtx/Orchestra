package agent

import (
	"errors"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/agent/format"
	"github.com/orchestra/orchestra/llm"
)

const toolCompletedPreviewMax = 256

// reportCallSkipped tells the UI that a call it saw begin was not run, and why.
// "skipped: " is what every client reads that from, as "error: " is a failure.
func (a *Agent) reportCallSkipped(step int, name, toolCallID, why string) {
	a.reportCallEnd(step, llm.StreamEvent{
		Kind:         llm.StreamEventToolCallCompleted,
		ToolCallName: name,
		ToolCallID:   toolCallID,
		Content:      "skipped: " + why,
	})
}

// reportCallDenied tells the UI that a gate or a hook refused a call. Its row
// spins until the step is over otherwise.
func (a *Agent) reportCallDenied(step int, name, toolCallID, reason string) {
	a.reportCallEnd(step, toolCallCompletedStreamEvent(name, toolCallID, nil, errors.New("denied: "+reason)))
}

func (a *Agent) reportCallEnd(step int, ev llm.StreamEvent) {
	if a.opts.OnEvent == nil {
		return
	}
	_ = format.SafeRun("OnEvent ToolCallCompleted", func() {
		a.opts.OnEvent(AgentEvent{Step: step, Stream: ev})
	})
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
	if name == "write" || name == "edit" {
		ev.Diagnostics = format.ExtractDiagnosticsJSON(out)
	}
	return ev
}

// toolCompletedPreview is the start of a result, cut between two letters.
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
