package skillrun

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

func say(text string) func() (*llm.CompleteResponse, error) {
	return func() (*llm.CompleteResponse, error) {
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: text}}, nil
	}
}

func stage(query string) workflow.StageCall {
	return workflow.StageCall{StageID: "write", Attempt: 1, Skill: "writer", Query: query}
}

// A stage writes into a layer of its own: a stage that succeeds commits it
// into the workflow's turn, a stage that fails leaves nothing for the next
// attempt to trip over (ARCH-7). What it did is in the outcome: its words,
// its steps and its edits.
func TestInvokeStage_AStagesEditsFollowItsOutcome(t *testing.T) {
	r, tr := newSkillRunner(t, &scriptLLM{steps: []func() (*llm.CompleteResponse, error){writeStep("a.txt", "hello\\n"), say("DONE")}})
	out, err := r.InvokeStage(context.Background(), stage("write a.txt"))
	if err != nil {
		t.Fatalf("InvokeStage: %v", err)
	}
	if out.Output != "DONE" || out.Steps != 2 || out.Incomplete {
		t.Errorf("outcome = %+v", out)
	}
	if len(out.Ops) != 1 || out.Ops[0].Path != "a.txt" {
		t.Errorf("ops = %+v, want the write of a.txt", out.Ops)
	}
	if got := tr.StagedFileContent(context.Background())["a.txt"]; got != "hello\n" {
		t.Fatalf("the turn does not carry the stage's edit: %q", got)
	}

	r, tr = newSkillRunner(t, &scriptLLM{steps: []func() (*llm.CompleteResponse, error){writeStep("b.txt", "half\\n"), failStep()}})
	if _, err := r.InvokeStage(context.Background(), stage("write b.txt")); err == nil {
		t.Fatal("a stage whose model refused succeeded")
	}
	if got, ok := tr.StagedFileContent(context.Background())["b.txt"]; ok {
		t.Fatalf("a failed stage's edit reached the turn: %q", got)
	}
}

// The patches of a stage's final answer are in its outcome, so a later stage
// can be told of them.
func TestInvokeStage_ReturnsThePatchesOfTheFinal(t *testing.T) {
	final := `{"type":"final","final":{"patches":[{"type":"file.write_atomic","path":"new.txt","content":"x\n","conditions":{"must_not_exist":true}}]}}`
	r, _ := newSkillRunner(t, &scriptLLM{steps: []func() (*llm.CompleteResponse, error){
		func() (*llm.CompleteResponse, error) {
			return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
				ID: "c1", Type: "function", Function: llm.ToolCallFunc{Name: "read", Arguments: llm.ToolArguments(`{"path":"new.txt"}`)},
			}}}}, nil
		},
		say(final),
	}})
	out, err := r.InvokeStage(context.Background(), stage("make new.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Patches) != 1 || out.Patches[0].Path != "new.txt" || len(out.Ops) != 1 {
		t.Errorf("patches = %+v, ops = %+v", out.Patches, out.Ops)
	}
	// Nothing was said: the envelope around the patches is not an answer.
	if out.Output != "" {
		t.Errorf("Output = %q", out.Output)
	}
}

// A stage stopped at its step limit has not finished: an error to the
// workflow, with what it had, and the outcome says why.
func TestInvokeStage_AnUnfinishedStageIsAnError(t *testing.T) {
	steps := func() *scriptLLM {
		return &scriptLLM{steps: []func() (*llm.CompleteResponse, error){
			writeStep("a.txt", "1\\n"), writeStep("b.txt", "2\\n"), writeStep("c.txt", "3\\n"), writeStep("d.txt", "4\\n"), writeStep("e.txt", "5\\n"),
		}}
	}
	call := stage("write six files")
	call.MaxSteps = 2 // the stage's own limit, under the project's 4
	r, tr := newSkillRunner(t, steps())
	out, err := r.InvokeStage(context.Background(), call)
	var incomplete *app.IncompleteError
	if !errors.As(err, &incomplete) || !strings.Contains(err.Error(), "step limit") || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("err = %v, want the limit and what was written", err)
	}
	if out == nil || !out.Incomplete || !strings.Contains(out.Reason, "after 2 steps") {
		t.Errorf("outcome = %+v, want it marked incomplete after 2 steps", out)
	}
	if got := tr.StagedFileContent(context.Background()); len(got) != 0 {
		t.Errorf("an unfinished stage's edits reached the turn: %v", got)
	}

	// Without a limit of its own a stage has the project's.
	r, _ = newSkillRunner(t, steps())
	if out, _ := r.InvokeStage(context.Background(), stage("write six files")); out == nil || !strings.Contains(out.Reason, "after 4 steps") {
		t.Errorf("outcome = %+v, want agent.max_steps to hold", out)
	}
}

// The client sees a stage as a child: child_started, then child_done.
func TestInvokeStage_AStageReportsAsAChild(t *testing.T) {
	var mu sync.Mutex
	var kinds []string
	r, _ := newSkillRunner(t, &scriptLLM{}, func(c *Config) {
		c.Events = app.ChildEvents{Notify: func(ev wire.AgentEvent) {
			mu.Lock()
			kinds = append(kinds, ev.Type+":"+ev.SubagentType+":"+ev.Status)
			mu.Unlock()
		}}
	})
	if _, err := r.InvokeStage(context.Background(), stage("say done")); err != nil {
		t.Fatal(err)
	}
	if len(kinds) != 2 || kinds[0] != "child_started:stage:writer:" || kinds[1] != "child_done:stage:writer:done" {
		t.Errorf("events = %v", kinds)
	}
}

// At a terminal the stream of a stage comes under the id the workflow gives it.
func TestInvokeStage_TheStreamNamesTheStage(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	r, _ := newSkillRunner(t, &scriptLLM{steps: []func() (*llm.CompleteResponse, error){writeStep("a.txt", "x\\n"), say("DONE")}}, func(c *Config) {
		c.OnStageEvent = func(stageID string, _ agent.AgentEvent) {
			mu.Lock()
			seen[stageID]++
			mu.Unlock()
		}
	})
	if _, err := r.InvokeStage(context.Background(), stage("write a.txt")); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen["write"] == 0 {
		t.Errorf("events by stage = %v", seen)
	}
}

// `skill:` in a workflow can only mean a skill, so one named like a built-in
// mode is fine there (docs/examples has a verifier); skill_invoke, where the
// two names meet, refuses it.
func TestInvokeStage_MayUseASkillNamedLikeAMode(t *testing.T) {
	r, _ := newSkillRunner(t, &scriptLLM{steps: []func() (*llm.CompleteResponse, error){say("## PLAN VERIFIED")}}, func(c *Config) {
		c.Skills = []*skills.Skill{{Name: "verifier", Body: "Verify the plan."}}
	})
	out, err := r.InvokeStage(context.Background(), workflow.StageCall{StageID: "check", Skill: "verifier", Query: "the plan"})
	if err != nil || out.Output != "## PLAN VERIFIED" {
		t.Fatalf("outcome = %+v, %v", out, err)
	}
	if _, err := r.InvokeSkill(context.Background(), "verifier", "the plan"); err == nil {
		t.Fatal("skill_invoke ran a skill that shadows a mode")
	}
}

func TestInvokeStage_AnUnknownSkillIsNamed(t *testing.T) {
	r, _ := newSkillRunner(t, &scriptLLM{})
	if _, err := r.InvokeStage(context.Background(), workflow.StageCall{StageID: "x", Skill: "nobody"}); err == nil || !strings.Contains(err.Error(), `unknown skill "nobody"`) {
		t.Fatalf("err = %v", err)
	}
}

// Every tool a skill names can be ruled out by the run's consent; the
// operator is told which flag brings them back.
func TestToolsOf_NamesTheConsentThatIsMissing(t *testing.T) {
	r, _ := newSkillRunner(t, &scriptLLM{}, func(c *Config) {
		c.Skills = []*skills.Skill{{Name: "writer", Body: "x", Tools: []string{"bash"}}}
	})
	if _, err := r.InvokeStage(context.Background(), stage("run it")); err == nil || !strings.Contains(err.Error(), "--allow-") {
		t.Fatalf("err = %v, want the flags", err)
	}
}

// noHooks is a HooksRunner that is only ever compared.
type noHooks struct{}

func (noHooks) RunPreTool(context.Context, string, json.RawMessage) agent.HookDecision {
	return agent.HookDecision{}
}
func (noHooks) RunPostTool(context.Context, string, json.RawMessage) {}
func (noHooks) RunLifecycle(context.Context, string, json.RawMessage) agent.HookDecision {
	return agent.HookDecision{}
}

type noUsage struct{}

func (noUsage) Record(string, string, int, int)              {}
func (noUsage) RecordCost(string, string, int, int, float64) {}

// What a skill's child runs with, whichever door it came through. Two copies
// of this used to disagree: one had 12 steps by default and no hooks, usage
// or compaction model, the other gave a skill on a model of its own the
// project's prompt family and its name on the bill.
func TestOptions_AreTheProjects(t *testing.T) {
	compaction := &scriptLLM{}
	fast := llm.LLMConfig{Provider: "local", APIBase: "http://127.0.0.1:1/v1", Model: "qwen-small"}
	build := func(s *skills.Skill, set func(*Config)) agent.Options {
		t.Helper()
		r, _ := newSkillRunner(t, &scriptLLM{}, func(c *Config) {
			c.Cfg.Agent.MaxSteps = 0
			c.Cfg.LLM.Provider, c.Cfg.LLM.Model = "anthropic", "claude-opus-5-6"
			c.Cfg.LLM.PromptFamily = "gpt" // chosen by name, against the model's own
			c.Cfg.LLM.ResponseFormatType = "json_object"
			c.Cfg.LLM.TimeoutS = 300
			c.Cfg.Providers = map[string]llm.LLMConfig{"fast": fast}
			c.Cfg.Permissions.Rules = []config.PermissionRule{{}}
			c.CompactionClient, c.CompactionContextTokens = compaction, 9000
			c.HooksRunner, c.UsageTracker = noHooks{}, noUsage{}
			if set != nil {
				set(c)
			}
		})
		m, err := r.modelOf(s)
		if err != nil {
			t.Fatal(err)
		}
		return r.options(m, func(*agent.Options) {})
	}

	o := build(&skills.Skill{Name: "plain"}, nil)
	if o.MaxSteps != 24 {
		t.Errorf("MaxSteps = %d, want 24 when nobody says", o.MaxSteps)
	}
	if o.HooksRunner == nil || o.UsageTracker == nil || o.CompactionClient != llm.Client(compaction) || o.CompactionContextTokens != 9000 {
		t.Errorf("hooks, usage or the compaction model did not reach the child: %+v", o)
	}
	if o.LLMStepTimeout.Seconds() != 300 || len(o.PermissionRules) != 1 || !o.IsChild {
		t.Errorf("timeout %v, %d rule(s), child %v", o.LLMStepTimeout, len(o.PermissionRules), o.IsChild)
	}
	if o.PromptFamily != "gpt" || o.ProviderLabel != "anthropic" || o.ModelLabel != "claude-opus-5-6" {
		t.Errorf("family %q on %s/%s, want the project's", o.PromptFamily, o.ProviderLabel, o.ModelLabel)
	}
	if o.ResponseFormat == nil || o.ResponseFormat.Type != "json_object" {
		t.Errorf("ResponseFormat = %+v, want llm.response_format_type", o.ResponseFormat)
	}

	o = build(&skills.Skill{Name: "cheap", Provider: "fast"}, nil)
	if o.PromptFamily != "local" || o.ProviderLabel != "fast" || o.ModelLabel != "qwen-small" || o.ResponseFormat != nil {
		t.Errorf("a skill on its own provider: family %q, %s/%s, format %+v", o.PromptFamily, o.ProviderLabel, o.ModelLabel, o.ResponseFormat)
	}

	o = build(&skills.Skill{Name: "named", Model: "gemini-3-pro"}, nil)
	if o.PromptFamily != "gemini" || o.ProviderLabel != "anthropic" || o.ModelLabel != "gemini-3-pro" {
		t.Errorf("a skill on its own model: family %q, %s/%s", o.PromptFamily, o.ProviderLabel, o.ModelLabel)
	}

	// A turn on another client than llm: names it.
	o = build(&skills.Skill{Name: "plain"}, func(c *Config) { c.ProviderLabel, c.ModelLabel = "planner", "gemini-3-pro" })
	if o.PromptFamily != "gemini" || o.ProviderLabel != "planner" || o.ModelLabel != "gemini-3-pro" {
		t.Errorf("a skill of a turn on the planner: family %q, %s/%s", o.PromptFamily, o.ProviderLabel, o.ModelLabel)
	}
}

// A client injected by a test answers for every skill, so no test reaches the
// network because a skill names a model.
func TestModelOf_AFixedClientAnswersForEverySkill(t *testing.T) {
	client := &scriptLLM{}
	r, _ := newSkillRunner(t, client, func(c *Config) { c.FixedClient = true })
	m, err := r.modelOf(&skills.Skill{Name: "x", Model: "gemini-3-pro"})
	if err != nil || m.client != llm.Client(client) || m.name != "gemini-3-pro" {
		t.Errorf("model = %+v, %v", m, err)
	}

	r.c.FixedClient, r.c.Cfg = false, nil
	if _, err := r.modelOf(&skills.Skill{Name: "x", Model: "gemini-3-pro"}); err == nil {
		t.Error("a model with no config to find it in was accepted")
	}
}

// In a chat with a model of its own a skill's provider is still the project's.
func TestModelOf_AFixedClientInAChatWithItsOwnModel(t *testing.T) {
	r, _ := newSkillRunner(t, &scriptLLM{}, func(c *Config) {
		c.Cfg.LLM = llm.LLMConfig{Provider: "vllm", APIBase: "http://127.0.0.1:1/v1", APIKey: "made-up", Model: "ma"}
		c.Cfg.Providers = map[string]llm.LLMConfig{"vllm": {Model: "ma"}}
		c.Cfg = c.Cfg.ForChat(false)
		c.Cfg.LLM = llm.LLMConfig{Provider: "lab", APIBase: "http://127.0.0.1:2/v1", Model: "mb"}
		c.FixedClient = true
	})
	m, err := r.modelOf(&skills.Skill{Name: "x", Provider: "vllm"})
	if err != nil || m.endpoint.APIBase != "http://127.0.0.1:1/v1" || m.endpoint.APIKey != "made-up" {
		t.Errorf("model = %+v, %v", m, err)
	}
}
