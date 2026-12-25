package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

const smallWindow = 20_000

func namesOf(defs []llm.ToolDef) []string {
	var out []string
	for _, d := range defs {
		out = append(out, d.Function.Name)
	}
	return out
}

// Where the small form begins, and whom it is for.
func TestToolOnDemand_WhoGetsTheSmallForm(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts Options
		want bool
	}{
		{"small", Options{Mode: ModeBuild, ModelContextTokens: smallWindow}, true},
		{"the last small one", Options{Mode: ModeBuild, ModelContextTokens: tools.SmallContextTokens}, true},
		{"the first large one", Options{Mode: ModeBuild, ModelContextTokens: tools.SmallContextTokens + 1}, false},
		{"unknown", Options{Mode: ModeBuild}, false},
		{"a subagent", Options{Mode: ModeGeneral, ModelContextTokens: smallWindow, IsChild: true}, false},
		{"the Lead", Options{Mode: ModeOrchestra, ModelContextTokens: smallWindow}, false},
		{"a list of its own", Options{Mode: ModeBuild, ModelContextTokens: smallWindow, CustomTools: []llm.ToolDef{tools.ToolRepoMap(), tools.ToolTaskBoard()}}, false},
	} {
		ag, _ := newTestAgent(t, &callsLLM{results: map[string]string{}}, tc.opts)
		if got := ag.offersTool(toolLoad); got != tc.want {
			t.Errorf("%s: small form %v, want %v", tc.name, got, tc.want)
		}
	}
}

// What a chat needs at every step is sent whole.
func TestToolOnDemand_WhatIsAlwaysSent(t *testing.T) {
	for _, name := range []string{
		"ls", "read", "glob", "write", "edit", "fs.delete", "fs.rename", "ast_rename", "diff.preview",
		"grep", "symbols", "explore", "repo_map", "semantic_search", "bash", "bash.output", "bash.kill",
		"question", "todowrite", "plan_exit", "mode_switch", toolLoad, "task_result",
	} {
		if _, ok := toolspec.Lookup(name); !ok || toolspec.IsOnDemand(name) {
			t.Errorf("%s: known %v, on demand %v", name, ok, toolspec.IsOnDemand(name))
		}
	}
}

func resultsOf(t *testing.T, opts Options, calls ...llm.ToolCall) map[string]string {
	t.Helper()
	opts.ModelContextTokens = smallWindow
	return runCalls(t, opts, calls...)
}

func load(id, name, args string) llm.ToolCall {
	return toolCall(id, toolLoad, `{"name":"`+name+`","args":`+args+`}`)
}

// The ways a model writes such a call.
func TestToolOnDemand_HowItIsCalled(t *testing.T) {
	got := resultsOf(t, Options{Mode: ModeBuild},
		load("object", "todoread", `{}`),
		load("string", "memory_read", `"{\"layer\":\"orchestra\"}"`),
		load("wire name", "git_status", `{}`),
		toolCall("direct", "todoread", `{}`),
		toolCall("schema", toolLoad, `{"name":"memory_read","args":null}`),
		toolCall("itself", toolLoad, `{"name":"tool_load","args":{"name":"todoread"}}`),
		toolCall("nothing", toolLoad, `{"name":"no_such_tool"}`),
		load("sent whole", "read", `{"path":"a.txt"}`),
	)
	for id, want := range map[string]string{
		"object": "todos", "string": "layer", "direct": "todos", "schema": `"max_kb"`,
		"itself": "listed on demand", "nothing": "not in your tool list", "sent whole": "hello",
	} {
		if !strings.Contains(got[id], want) {
			t.Errorf("%s: no %q in %s", id, want, got[id])
		}
	}
	if strings.Contains(got["wire name"], "unknown tool") || strings.Contains(got["wire name"], "tool list") || got["wire name"] == "" {
		t.Errorf("git_status: %s", got["wire name"])
	}
}

// tool_load is no way around the mode's list, the rules or the person.
func TestToolOnDemand_TheGatesSeeTheToolItself(t *testing.T) {
	write := `{"path":"b.txt","content":"x"}`
	got := resultsOf(t, Options{Mode: ModeAsk}, load("w", "write", write), toolCall("s", toolLoad, `{"name":"write"}`))
	for _, id := range []string{"w", "s"} {
		if !strings.Contains(got[id], "not available in ask mode") {
			t.Errorf("%s: write in ask mode: %s", id, got[id])
		}
	}
	asker := &approvingAsker{answer: "2"}
	resultsOf(t, Options{Mode: ModeAsk, QuestionAsker: asker}, load("w", "write", write))
	if asker.asked != 1 {
		t.Errorf("the person was asked to switch the mode %d times, want once as for write itself", asker.asked)
	}

	deny := Options{Mode: ModeBuild, PermissionRules: []config.PermissionRule{{Tool: "memory_read", Action: "deny"}}}
	direct := resultsOf(t, deny, toolCall("m", "memory_read", `{"layer":"orchestra"}`))["m"]
	if loaded := resultsOf(t, deny, load("m", "memory_read", `{"layer":"orchestra"}`))["m"]; loaded != direct || !strings.Contains(loaded, "denied") {
		t.Errorf("under a rule that denies it: %s\nand directly: %s", loaded, direct)
	}

	page := `{"url":"http://127.0.0.1:1/"}`
	for name, ask := range map[string]bool{"with nobody to ask": false, "declined": true} {
		opts := Options{Mode: ModeBuild}
		req := &scriptedRequester{}
		if ask {
			opts.PermissionRequester, opts.Access = req, "ask"
		}
		got := resultsOf(t, opts, load("p", "webfetch", page))["p"]
		if !strings.Contains(got, "denied") {
			t.Errorf("webfetch %s: %s", name, got)
		}
		if ask && (len(req.asked) != 1 || req.asked[0].Tool != "webfetch") {
			t.Errorf("the person was asked %+v, want about webfetch", req.asked)
		}
	}
}

// A call written as text is one too.
func TestToolOnDemand_ACallWrittenAsText(t *testing.T) {
	ag, _ := newTestAgent(t, &callsLLM{results: map[string]string{}}, Options{Mode: ModeBuild, ModelContextTokens: smallWindow})
	step := &Step{Type: StepToolCall, Tool: &ToolCall{Name: toolLoad, Input: json.RawMessage(`{"name":"git.log","args":{"limit":3}}`)}}
	ag.unwrapStep(step)
	if step.Tool.Name != "git.log" || string(step.Tool.Input) != `{"limit":3}` {
		t.Errorf("%s %s", step.Tool.Name, step.Tool.Input)
	}
}

// overflowOnce refuses the second request, naming another window.
type overflowOnce struct {
	saw []llm.CompleteRequest
}

func (o *overflowOnce) Plan(context.Context, string) (string, error) { return "{}", nil }

func (o *overflowOnce) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	o.saw = append(o.saw, req)
	switch len(o.saw) {
	case 1:
		return toolCallResponse("r", "read", `{"path":"a.txt"}`), nil
	case 2:
		return nil, errors.New("LLM API error (status 400): This model's maximum context length is 18000 tokens. However, your request has 90000 input tokens. Please reduce the length of the input messages.")
	}
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "done"}}, nil
}

// The provider tells the running turn that its window is small: the turn keeps
// the tools and the prompt it began with.
func TestToolOnDemand_TheFormHoldsForTheTurn(t *testing.T) {
	client := &overflowOnce{}
	ag, _ := newTestAgent(t, client, Options{Mode: ModeBuild, MaxSteps: 6, ModelContextTokens: 200_000})
	if _, _, err := ag.Run(context.Background(), nil, "read a.txt"); err != nil {
		t.Logf("the turn ended with %v", err)
	}
	if ag.opts.ModelContextTokens != 18_000 {
		t.Fatalf("setup: the window is %d, the refusal was not read", ag.opts.ModelContextTokens)
	}
	for i, req := range client.saw {
		if len(req.Tools) == 0 { // the summary of the history
			continue
		}
		if !slices.Equal(namesOf(req.Tools), namesOf(client.saw[0].Tools)) || req.Messages[0].Content != client.saw[0].Messages[0].Content {
			t.Errorf("request %d has other tools or another prompt", i+1)
		}
	}
}

// streamedLoad streams one call through tool_load, then ends.
type streamedLoad struct{ n int }

func (*streamedLoad) Plan(context.Context, string) (string, error) { return "{}", nil }
func (*streamedLoad) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	return nil, errors.New("not streamed")
}

func (s *streamedLoad) CompleteStream(context.Context, llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	s.n++
	ch := make(chan llm.StreamEvent, 8)
	defer close(ch)
	if s.n > 1 {
		ch <- llm.StreamEvent{Kind: llm.StreamEventDone, Response: &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "done"}}}
		return ch, nil
	}
	const args = `{"name":"todoread","args":{}}`
	ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: "c", ToolCallName: toolLoad}
	ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallDelta, ToolCallID: "c", ToolCallName: toolLoad, ArgsDelta: args}
	ch <- llm.StreamEvent{Kind: llm.StreamEventDone, Response: toolCallResponse("c", toolLoad, args)}
	return ch, nil
}

// The client never sees the wrapper: a row that began as tool_load would keep
// that name in the clients that take it from the first event.
func TestToolOnDemand_TheClientSeesTheTool(t *testing.T) {
	var heard []string
	ag, _ := newTestAgent(t, &streamedLoad{}, Options{Mode: ModeBuild, MaxSteps: 4, ModelContextTokens: smallWindow, OnEvent: func(ev AgentEvent) {
		switch ev.Stream.Kind {
		case llm.StreamEventToolCallStart, llm.StreamEventToolCallDelta, llm.StreamEventToolCallReady, llm.StreamEventToolCallCompleted:
			heard = append(heard, string(ev.Stream.Kind)+" "+ev.Stream.ToolCallName+" "+ev.Stream.ToolCallID+ev.Stream.ArgsDelta)
		}
	}})
	if _, _, err := ag.Run(context.Background(), nil, "look"); err != nil {
		t.Fatal(err)
	}
	want := "tool_call_start todoread c|tool_call_delta todoread c{}|tool_call_ready todoread c|tool_call_completed todoread c"
	if got := strings.Join(heard, "|"); got != want {
		t.Errorf("heard %s\nwant  %s", got, want)
	}
}
