package agent

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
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
		"grep", "symbols", "explore", "repo_map", "bash", "bash.output", "bash.kill",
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

// The tool's arguments beside name, where a small model puts them, are taken
// when they can be nothing else. Anything unclear is an error that shows the
// shape.
func TestToolOnDemand_ArgumentsBesideTheName(t *testing.T) {
	got := resultsOf(t, Options{Mode: ModeBuild, AllowExec: true},
		toolCall("taken", toolLoad, `{"name":"memory_read","layer":"orchestra"}`),
		toolCall("null args", toolLoad, `{"name":"memory_read","args":null,"layer":"orchestra","max_kb":4}`),
		toolCall("foreign", toolLoad, `{"name":"memory_read","layer":"orchestra","depth":2}`),
		toolCall("both", toolLoad, `{"name":"memory_read","args":{"layer":"orchestra"},"max_kb":2}`),
		// It has a name of its own, which nobody can tell from tool_load's.
		toolCall("own name", toolLoad, `{"name":"git.worktree.remove","force":true}`),
		toolCall("not offered", toolLoad, `{"name":"task_spawn","goal":"x"}`),
	)
	for _, id := range []string{"taken", "null args"} {
		if strings.Contains(got[id], "error") || strings.Contains(got[id], `"parameters"`) || !strings.Contains(got[id], "layer") {
			t.Errorf("%s: %s", id, got[id])
		}
	}
	for id, named := range map[string][2]string{
		"foreign": {"memory_read", "depth"}, "both": {"memory_read", "max_kb"}, "own name": {"git.worktree.remove", "force"},
	} {
		for _, want := range []string{`"status":"error"`, `tool_load {\"name\": \"` + named[0], `\"args\"`, named[1], "cannot stand beside name"} {
			if !strings.Contains(got[id], want) {
				t.Errorf("%s: no %s in %s", id, want, got[id])
			}
		}
	}
	if !strings.Contains(got["not offered"], "not available in build mode") {
		t.Errorf("not offered: %s", got["not offered"])
	}

	deny := Options{Mode: ModeBuild, PermissionRules: []config.PermissionRule{{Tool: "memory_read", Action: "deny"}}}
	if got := resultsOf(t, deny, toolCall("m", toolLoad, `{"name":"memory_read","layer":"orchestra"}`))["m"]; !strings.Contains(got, `"status":"denied"`) {
		t.Errorf("under a rule that denies it: %s", got)
	}
}

// stepsOf runs the calls one a step, and says how many were asked for before
// the turn ended and how it ended.
func stepsOf(t *testing.T, calls ...[2]string) (*scriptedToolLLM, error) {
	t.Helper()
	client := &scriptedToolLLM{results: map[string]string{}, calls: calls}
	ag, _ := newTestAgent(t, client, Options{Mode: ModeBuild, MaxToolErrorRepeats: 2, ModelContextTokens: smallWindow})
	_, _, err := ag.Run(context.Background(), nil, "look")
	return client, err
}

// A model that is stuck on tool_load ends its turn as one stuck on any tool.
func TestToolOnDemand_ALoopEnds(t *testing.T) {
	repeat := func(calls ...[2]string) (out [][2]string) {
		for range 10 {
			out = append(out, calls...)
		}
		return out
	}
	schema := func(name string) [2]string { return [2]string{toolLoad, `{"name":"` + name + `"}`} }
	for name, tc := range map[string]struct {
		calls [][2]string
		most  int
	}{
		"arguments that are not the tool's": {repeat([2]string{toolLoad, `{"name":"memory_read","depth":3}`}), 3},
		"the same schema":                   {repeat(schema("memory_read")), 6},
		"the same schema, spelled apart":    {repeat(schema("git.log"), [2]string{toolLoad, `{"name":"git_log","args":null}`}), 6},
	} {
		client, err := stepsOf(t, tc.calls...)
		if err == nil || client.step > tc.most {
			t.Errorf("%s: %d steps, want no more than %d; %v", name, client.step, tc.most, err)
		}
	}

	// Each schema is another one, so only the failures can end this turn.
	var alternating [][2]string
	for _, name := range []string{"memory_read", "memory_search", "git.log", "git.status", "git.diff"} {
		alternating = append(alternating, [2]string{"read", `{"path":"missing-` + name + `.txt"}`}, schema(name))
	}
	if client, err := stepsOf(t, alternating...); err == nil || client.step > 5 {
		t.Errorf("a failing call between schema requests: %d steps, want no more than 5; %v", client.step, err)
	}
}

// What is allowed: asking for several schemas, and for one again.
func TestToolOnDemand_ASchemaMayBeAskedForAgain(t *testing.T) {
	again := [2]string{toolLoad, `{"name":"git.log"}`}
	client, err := stepsOf(t, again, [2]string{toolLoad, `{"name":"git.diff"}`}, again)
	if err != nil || !strings.Contains(client.results["c3"], `"parameters"`) {
		t.Errorf("%v: %s", err, client.results["c3"])
	}

	// A call in the wrong shape is no repeat of them: it is told the shape.
	client, _ = stepsOf(t, again, again, again, [2]string{toolLoad, `{"name":"git.log","depth":3}`})
	if got := client.results["c4"]; !strings.Contains(got, `\"args\"`) {
		t.Errorf("after three schemas: %s", got)
	}
}

// The calls of one response run and are refused through tool_load as they are
// directly: the reads side by side, the twin once, the refusals up to the cap.
func TestToolOnDemand_ABatchIsTheSameBothWays(t *testing.T) {
	batches := map[string]struct {
		name, args string
		opts       Options
		parallel   bool
	}{
		"reads": {"lsp.hover", `{"path":"a.txt","line":1,"column":1}`, Options{Mode: ModeBuild}, true},
		"denied reads": {"git.log", `{}`, Options{Mode: ModeBuild,
			PermissionRules: []config.PermissionRule{{Tool: "git.log", Action: "deny"}}}, true},
		"denied": {"memory_read", `{"layer":"orchestra"}`, Options{Mode: ModeBuild,
			PermissionRules: []config.PermissionRule{{Tool: "memory_read", Action: "deny"}}}, false},
	}
	for name, tc := range batches {
		for _, n := range []int{2, 4} { // 4 refusals are over the cap of 2
			run := func(call func(id string) llm.ToolCall) (map[string]string, string) {
				var calls []llm.ToolCall
				for i := range n {
					calls = append(calls, call(string(rune('a'+i))))
				}
				client := &callsLLM{calls: calls, results: map[string]string{}}
				opts := tc.opts
				opts.MaxSteps, opts.ModelContextTokens = 4, smallWindow
				ag, _ := newTestAgent(t, client, opts)
				step := &Step{Type: StepToolCall}
				for _, c := range calls {
					step.Tools = append(step.Tools, ToolCall{ID: c.ID, Name: c.Function.Name, Input: c.Function.Arguments.Raw()})
				}
				ag.unwrapStep(step)
				if got := allParallelSafeCalls(step.Tools, ag.buildToolDefs()); got != tc.parallel {
					t.Fatalf("%s: side by side %v, want %v", name, got, tc.parallel)
				}
				hist, _, err := ag.Run(context.Background(), nil, "look")
				ended := ""
				if err != nil {
					ended = err.Error()
				}
				replies := map[string]string{}
				for _, m := range hist {
					if m.Role == llm.RoleTool {
						replies[m.ToolCallID] = m.Content
					}
				}
				return replies, ended
			}
			direct, end := run(func(id string) llm.ToolCall { return toolCall(id, tc.name, tc.args) })
			loaded, endLoaded := run(func(id string) llm.ToolCall { return load(id, tc.name, tc.args) })
			if !maps.Equal(direct, loaded) || end != endLoaded || len(direct) == 0 {
				t.Errorf("%s, %d calls:\ndirectly %q %v\nloaded   %q %v", name, n, end, direct, endLoaded, loaded)
			}
			if over := n > 2 && name != "reads"; (end != "") != over {
				t.Errorf("%s, %d calls: the turn ended with %q", name, n, end)
			}
		}
	}
}

// The hint to memory_read is for those who have it.
func TestMemoryHint_OnlyWithTheTool(t *testing.T) {
	for mode, want := range map[Mode]bool{ModeBuild: true, ModeAsk: false} {
		for _, window := range []int{0, smallWindow} {
			ag, tr := newTestAgent(t, &callsLLM{results: map[string]string{}}, Options{Mode: mode, ModelContextTokens: window})
			if err := os.WriteFile(filepath.Join(tr.WorkspaceRoot(), "ORCHESTRA.md"), []byte("THE-RULE\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			got := ag.turnSystemPrompt()
			if !strings.Contains(got, "THE-RULE") || strings.Contains(got, "<memory_hint>") != want || ag.offersTool("memory_read") != want {
				t.Errorf("%s, window %d: the hint is there %v, want %v", mode, window, !want, want)
			}
		}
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

// streamedLoad streams one call, then ends.
type streamedLoad struct {
	name, args string
	n          int
}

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
	ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallStart, ToolCallID: "c", ToolCallName: s.name}
	ch <- llm.StreamEvent{Kind: llm.StreamEventToolCallDelta, ToolCallID: "c", ToolCallName: s.name, ArgsDelta: s.args}
	ch <- llm.StreamEvent{Kind: llm.StreamEventDone, Response: toolCallResponse("c", s.name, s.args)}
	return ch, nil
}

// The client never sees the wrapper: a row that began as tool_load would keep
// that name in the clients that take it from the first event.
func TestToolOnDemand_TheClientSeesTheTool(t *testing.T) {
	for _, tc := range []struct{ name, args, tool string }{
		{toolLoad, `{"name":"todoread","args":{}}`, "todoread"},
		// Written directly, by the name a wire would give it.
		{"git_status", `{}`, "git.status"},
		{"todo.read", `{}`, "todoread"},
	} {
		var heard []string
		ag, _ := newTestAgent(t, &streamedLoad{name: tc.name, args: tc.args}, Options{Mode: ModeBuild, MaxSteps: 4, ModelContextTokens: smallWindow, OnEvent: func(ev AgentEvent) {
			switch ev.Stream.Kind {
			case llm.StreamEventToolCallStart, llm.StreamEventToolCallDelta, llm.StreamEventToolCallReady, llm.StreamEventToolCallCompleted:
				heard = append(heard, string(ev.Stream.Kind)+" "+ev.Stream.ToolCallName+" "+ev.Stream.ToolCallID+ev.Stream.ArgsDelta)
			}
		}})
		if _, _, err := ag.Run(context.Background(), nil, "look"); err != nil {
			t.Fatal(err)
		}
		want := strings.ReplaceAll("tool_call_start X c|tool_call_delta X c{}|tool_call_ready X c|tool_call_completed X c", "X", tc.tool)
		if got := strings.Join(heard, "|"); got != want {
			t.Errorf("%s: heard %s\nwant  %s", tc.name, got, want)
		}
	}
}
