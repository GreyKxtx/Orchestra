package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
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

// directName is the tool a call written without tool_load means: one that was
// named and not sent has no wire name for the client to translate back.
func (a *Agent) directName(name string) string {
	if a.offersTool(toolLoad) {
		if target := a.loadTarget(name); toolspec.IsOnDemand(target) {
			return target
		}
	}
	return name
}

type toolLoadRequest struct {
	Name string
	// Args is empty when the call has none.
	Args json.RawMessage
	// Beside holds the fields that are neither name nor args: a small model
	// writes the tool's arguments there.
	Beside map[string]json.RawMessage
}

func parseToolLoad(input json.RawMessage) (toolLoadRequest, error) {
	var req toolLoadRequest
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(input, &fields); err != nil {
		return req, err
	}
	for key, raw := range fields {
		switch {
		case strings.EqualFold(key, "name"):
			if err := json.Unmarshal(raw, &req.Name); err != nil {
				return req, fmt.Errorf("name: %w", err)
			}
		case strings.EqualFold(key, "args"):
			req.Args = bytes.TrimSpace(raw)
			// Small models write an object as a string of JSON.
			var quoted string
			if json.Unmarshal(req.Args, &quoted) == nil {
				req.Args = bytes.TrimSpace([]byte(quoted))
			}
			if string(req.Args) == "null" {
				req.Args = nil
			}
		default:
			if req.Beside == nil {
				req.Beside = map[string]json.RawMessage{}
			}
			req.Beside[key] = raw
		}
	}
	return req, nil
}

// besideAsArgs returns the fields beside name as the arguments of target, when
// there are no others and the tool takes every one of them. A tool with a name
// or args of its own cannot be called so: that one would be lost.
func (a *Agent) besideAsArgs(target string, req toolLoadRequest) (json.RawMessage, bool) {
	if len(req.Args) > 0 {
		return nil, false
	}
	takes := a.argNames(target)
	if slices.Contains(takes, "name") || slices.Contains(takes, "args") {
		return nil, false
	}
	for key := range req.Beside {
		if !slices.Contains(takes, key) {
			return nil, false
		}
	}
	args, err := json.Marshal(req.Beside)
	return args, err == nil
}

// argNames are the arguments of an offered tool, sorted.
func (a *Agent) argNames(tool string) []string {
	for _, d := range a.buildToolDefs() {
		if d.Function.Name == tool {
			var schema argSchema
			_ = json.Unmarshal(d.Function.Parameters, &schema)
			return slices.Sorted(maps.Keys(schema.Properties))
		}
	}
	return nil
}

// loadShape shows how a tool is called through tool_load.
func loadShape(name string) string {
	return fmt.Sprintf(`tool_load {"name": %q, "args": {…}}`, name)
}

// loadKey is what two requests for the same schema have in common. A call with
// fields beside name is not one of them.
func (a *Agent) loadKey(input json.RawMessage) json.RawMessage {
	req, err := parseToolLoad(input)
	if err != nil || len(req.Beside) > 0 {
		return input
	}
	key, err := json.Marshal(map[string]string{"name": a.loadTarget(req.Name)})
	if err != nil {
		return input
	}
	return key
}

// throughLoad returns the call a tool_load with args stands for. ok is false
// for every other call. A tool the mode does not offer is unwrapped as well:
// the gates know what to say about it.
func (a *Agent) throughLoad(name string, input json.RawMessage) (target string, args json.RawMessage, ok bool) {
	if digest.NormalizeToolName(name) != toolLoad || !a.offersTool(toolLoad) {
		return "", nil, false
	}
	req, err := parseToolLoad(input)
	if err != nil || (len(req.Args) == 0 && len(req.Beside) == 0) {
		return "", nil, false
	}
	target = a.loadTarget(req.Name)
	if target == "" || target == toolLoad {
		return "", nil, false
	}
	if len(req.Beside) > 0 {
		args, ok = a.besideAsArgs(target, req)
		return target, args, ok
	}
	return target, req.Args, true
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
			tc.Function.Name = a.directName(tc.Function.Name)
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

// runToolLoad is tool_load without args: what the tool is and what it takes. A
// call with fields it could not place (throughLoad) is told the shape: answered
// with the schema, a model that meant to run the tool would ask forever.
func (a *Agent) runToolLoad(_ context.Context, c inProcessCall) inProcessOutcome {
	req, err := parseToolLoad(c.input)
	if err != nil {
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
		if len(req.Beside) > 0 {
			return inProcessOutcome{err: a.misplacedArgs(name, req)}
		}
		out, err := json.Marshal(struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
			Call        string          `json:"call"`
		}{name, d.Function.Description, d.Function.Parameters, loadShape(name)})
		return outcome(out, err)
	}
	if err := a.offeredToolRefusal(name); err != nil {
		return inProcessOutcome{err: err}
	}
	return inProcessOutcome{err: a.notOffered(name)}
}

func (a *Agent) misplacedArgs(name string, req toolLoadRequest) error {
	takes := "no arguments"
	if names := a.argNames(name); len(names) > 0 {
		takes = strings.Join(names, ", ")
	}
	return fmt.Errorf("tool_load: %s cannot stand beside name; every argument of the tool goes inside args: %s. %s takes: %s",
		strings.Join(slices.Sorted(maps.Keys(req.Beside)), ", "), loadShape(name), name, takes)
}
