package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/digest"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

// A chat with a small model pays for every schema in every request, and most
// of them are for tools it calls once a week. In the small form those
// (toolspec.Spec.OnDemand) stand in <available_tools> by name, and tool_load
// gives the schema of one or runs it.
//
// tools[] itself never changes during a turn: a list that grew with each
// loaded tool would break the provider's prompt cache from its first byte. So
// a loaded tool is called through tool_load too, which also suits a server
// that lets the model write only the names it was sent. The call is taken out
// of the wrapper before anything looks at it: gates, consent, rules, logs and
// history see the tool itself.

const toolLoad = "tool_load"

// smallWindow reports whether this is a chat with a small model. An unknown
// window (0) is not small, as for the circuit breaker. It is answered once: a
// provider that rejects a request may teach the turn another window, and the
// turn keeps the form it began in.
func (a *Agent) smallWindow() bool {
	a.smallOnce.Do(func() {
		n := a.opts.ModelContextTokens
		a.small = n > 0 && n <= tools.SmallContextTokens && !a.opts.IsChild && a.opts.Mode != ModeOrchestra
	})
	return a.small
}

// withToolLoad adds tool_load to a list that has something to load. A list
// somebody wrote for the agent is sent as it is.
func (a *Agent) withToolLoad(defs []llm.ToolDef) []llm.ToolDef {
	if !a.smallWindow() || len(a.opts.CustomTools) > 0 || !slices.ContainsFunc(defs, onDemand) {
		return defs
	}
	return append(defs, tools.ToolLoad())
}

func onDemand(d llm.ToolDef) bool { return toolspec.IsOnDemand(d.Function.Name) }

// sentToolDefs are the tools whose schemas go into a request; buildToolDefs is
// everything the agent may call.
func (a *Agent) sentToolDefs() []llm.ToolDef {
	sent, _ := a.splitToolDefs()
	return sent
}

func (a *Agent) splitToolDefs() (sent, byName []llm.ToolDef) {
	all := a.buildToolDefs()
	if !a.offersTool(toolLoad) {
		return all, nil
	}
	for _, d := range all {
		if onDemand(d) {
			byName = append(byName, d)
		} else {
			sent = append(sent, d)
		}
	}
	return sent, byName
}

// loadTarget is the tool a name given to tool_load means. A model that was
// sent mcp and git names with "_" for the wire writes them so here.
func (a *Agent) loadTarget(name string) string {
	name = digest.NormalizeToolName(name)
	if a.offersTool(name) {
		return name
	}
	for _, d := range a.buildToolDefs() {
		if onDemand(d) && strings.ReplaceAll(d.Function.Name, ".", "_") == name {
			return d.Function.Name
		}
	}
	return name
}

type toolLoadRequest struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// throughLoad returns the call a tool_load with args stands for. ok is false
// for every other call. A tool the mode does not offer is unwrapped as well:
// the gates know what to say about it.
func (a *Agent) throughLoad(name string, input json.RawMessage) (target string, args json.RawMessage, ok bool) {
	if digest.NormalizeToolName(name) != toolLoad || !a.offersTool(toolLoad) {
		return "", nil, false
	}
	var req toolLoadRequest
	if json.Unmarshal(input, &req) != nil {
		return "", nil, false
	}
	args = bytes.TrimSpace(req.Args)
	// Small models write an object as a string of JSON.
	var quoted string
	if len(args) > 0 && args[0] == '"' && json.Unmarshal(args, &quoted) == nil {
		args = bytes.TrimSpace([]byte(quoted))
	}
	if len(args) == 0 || string(args) == "null" {
		return "", nil, false
	}
	target = a.loadTarget(req.Name)
	if target == "" || target == toolLoad {
		return "", nil, false
	}
	return target, args, true
}

// unwrapResponse takes the calls made through tool_load out of it. The client
// is told of each only now, under the name it has: while the model was still
// writing, the name was inside the arguments (streamStepOnce held them back).
func (a *Agent) unwrapResponse(resp *llm.CompleteResponse, step int, streamed bool) {
	if resp == nil || !a.offersTool(toolLoad) {
		return
	}
	for i := range resp.Message.ToolCalls {
		tc := &resp.Message.ToolCalls[i]
		if digest.NormalizeToolName(tc.Function.Name) != toolLoad {
			if name := a.loadTarget(tc.Function.Name); toolspec.IsOnDemand(name) {
				tc.Function.Name = name
			}
			continue
		}
		if name, args, ok := a.throughLoad(tc.Function.Name, tc.Function.Arguments.Raw()); ok {
			tc.Function.Name, tc.Function.Arguments = name, llm.ToolArguments(args)
		}
		if streamed && a.opts.OnEvent != nil {
			ev := llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: tc.ID, ToolCallIndex: i, ToolCallName: tc.Function.Name}
			a.opts.OnEvent(AgentEvent{Step: step, Stream: ev})
			ev.Kind, ev.ArgsDelta = llm.StreamEventToolCallDelta, string(tc.Function.Arguments.Raw())
			a.opts.OnEvent(AgentEvent{Step: step, Stream: ev})
		}
	}
}

// unwrapStep does the same for calls the model wrote as text.
func (a *Agent) unwrapStep(step *Step) {
	if step == nil {
		return
	}
	unwrap := func(tc *ToolCall) {
		if name, args, ok := a.throughLoad(tc.Name, tc.Input); ok {
			tc.Name, tc.Input = name, args
		}
	}
	if step.Tool != nil {
		unwrap(step.Tool)
	}
	for i := range step.Tools {
		unwrap(&step.Tools[i])
	}
}

// runToolLoad is tool_load without args: what the tool is and what it takes.
func (a *Agent) runToolLoad(_ context.Context, c inProcessCall) inProcessOutcome {
	var req toolLoadRequest
	if err := json.Unmarshal(c.input, &req); err != nil {
		return inProcessOutcome{err: fmt.Errorf("tool_load: invalid input: %w", err)}
	}
	name := a.loadTarget(req.Name)
	if name == "" || name == toolLoad {
		return inProcessOutcome{err: fmt.Errorf("tool_load: name one of the tools listed on demand in <available_tools>")}
	}
	for _, d := range a.buildToolDefs() {
		if d.Function.Name != name {
			continue
		}
		out, err := json.Marshal(struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
			Call        string          `json:"call"`
		}{name, d.Function.Description, d.Function.Parameters,
			fmt.Sprintf(`tool_load {"name": %q, "args": {…}}`, name)})
		return outcome(out, err)
	}
	if err := a.offeredToolRefusal(name); err != nil {
		return inProcessOutcome{err: err}
	}
	return inProcessOutcome{err: a.notOffered(name)}
}
