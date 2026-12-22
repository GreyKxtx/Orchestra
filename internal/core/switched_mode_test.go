package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// The half of a turn that runs after an approved mode switch gets what a turn
// launched in that mode gets: for orchestra the planner's client, its labels
// and window, and an agency to delegate through.
func TestSwitchTurnMode_ToOrchestraBringsThePlannerAndTheAgency(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	cfg.ProjectRoot = root
	cfg.LLM.Model = "qwen2.5-coder-7b"
	cfg.Providers = map[string]config.LLMConfig{
		"anthropic": {Provider: "anthropic", APIBase: "https://api.anthropic.com", APIKey: "sk-test", Model: "claude-sonnet-5-5"},
	}
	cfg.Orchestra.Planner.Provider = "anthropic"
	cfg.Orchestra.Planner.Model = "claude-opus-5-5"
	c := &Core{cfg: cfg, workspaceRoot: root, llmClient: llm.BuildClient(cfg.LLM, cfg.LLMRegistry(), nil)}

	p := c.newTurnPrep(agentLaunchSpec{Mode: string(agent.ModeAsk), SessionID: "s1"}, "")
	p.effectiveMode = string(agent.ModeAsk)
	if err := c.resolveTurnAgent(p); err != nil {
		t.Fatal(err)
	}
	c.newTurnTaskRunner(p)
	opts, err := c.turnOptions(p)
	if err != nil {
		t.Fatal(err)
	}
	launch := &agentLaunch{Opts: opts, Custom: p.custom, TaskRunner: p.taskRunner, Usage: p.usage, prep: p}
	usage, before := p.usage, p.taskRunner.AgencyInfo().Enabled

	next := opts
	next.OnEvent = func(agent.AgentEvent) {} // the session wraps it after the launch
	client, err := c.switchTurnMode(launch, agent.ModeOrchestra, &next)
	if err != nil {
		t.Fatal(err)
	}
	if client == nil || client == launch.Custom.llmClient {
		t.Error("the orchestra half runs on the turn's old client, not the planner's")
	}
	if next.ModelLabel != "claude-opus-5-5" || next.ProviderLabel != "anthropic" {
		t.Errorf("the half is labelled %s/%s, want the planner", next.ProviderLabel, next.ModelLabel)
	}
	if next.ModelContextTokens != llm.ContextTokensOf(client) || next.ModelContextTokens == opts.ModelContextTokens {
		t.Errorf("window = %d, want the planner's %d", next.ModelContextTokens, llm.ContextTokensOf(client))
	}
	ar, ok := next.SubtaskRunner.(agent.AgencyRunner)
	if !ok || !ar.AgencyInfo().Enabled || before {
		t.Errorf("agency before = %v, after = %v; want it to come with orchestra", before, ok && ar.AgencyInfo().Enabled)
	}
	if next.PlanPath != plan.SessionRelPath("s1") || launch.Opts.PlanPath != next.PlanPath {
		t.Errorf("plan path = %q (launch: %q), want the session's", next.PlanPath, launch.Opts.PlanPath)
	}
	if next.OnEvent == nil || next.UsageTracker != opts.UsageTracker || p.usage != usage {
		t.Error("the callbacks and the usage of the turn must go on")
	}

	// And back: nothing of the planner stays behind, but the plan does.
	next = opts
	client, err = c.switchTurnMode(launch, agent.ModeBuild, &next)
	if err != nil {
		t.Fatal(err)
	}
	if client != launch.Custom.llmClient || next.ModelLabel != "qwen2.5-coder-7b" {
		t.Errorf("build runs as %s, want the project's model", next.ModelLabel)
	}
	if next.PlanPath != plan.SessionRelPath("s1") {
		t.Errorf("the turn's plan is lost: %q", next.PlanPath)
	}
}

// switchThenDieLLM asks to switch, works in the new mode, and dies.
type switchThenDieLLM struct {
	calls int
	err   error
	plan  string // the plan file the plan half was told of
}

func (s *switchThenDieLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *switchThenDieLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	s.calls++
	switch s.calls {
	case 1:
		return toolCall("mode_switch", `{"mode":"plan","reason":"think first"}`), nil
	case 2:
		for _, m := range req.Messages {
			if i := strings.Index(m.Content, ".orchestra/plan"); i >= 0 {
				s.plan = strings.TrimRight(strings.FieldsFunc(m.Content[i:], func(r rune) bool { return strings.ContainsRune(" \n`\"'),;", r) })[0], ".")
				break
			}
		}
		return toolCall("todowrite", `{"todos":[{"id":"1","content":"write the plan","status":"in_progress"}]}`), nil
	}
	return nil, s.err
}

type yesAsker struct{}

func (yesAsker) Ask(_ context.Context, qs []tools.QuestionItem) ([]string, error) {
	return []string{qs[0].Options[0]}, nil
}

// An error after the switch used to put the session back to where the switch
// was, and its checkpoint kept the mode the turn had left.
func TestSessionMessage_AnErrorAfterAModeSwitchKeepsTheTurn(t *testing.T) {
	root := t.TempDir()
	client := &switchThenDieLLM{err: errors.New("the provider went away")}
	c, _ := setupInitializedCore(t, root, client)
	start, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SessionMessage(context.Background(), SessionMessageParams{
		SessionID: start.SessionID, Content: "plan the work", Mode: "ask", QuestionAsker: yesAsker{},
	})
	if err == nil || !strings.Contains(err.Error(), "went away") {
		t.Fatalf("err = %v, want the provider's", err)
	}
	sess, err := c.sessions.Get(start.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	sess.Lock()
	hist, todos, planPath, starts := sess.CopyHistory(), sess.CopyTodos(), sess.PlanPath(), sess.TurnStarts()
	sess.Unlock()
	raw, _ := json.Marshal(hist)
	if !strings.Contains(string(raw), "write the plan") {
		t.Errorf("the session's history ends at the switch: %s", raw)
	}
	if len(todos) != 1 {
		t.Errorf("todos = %+v, want the plan half's", todos)
	}
	if want := plan.SessionRelPath(start.SessionID); planPath != want || client.plan != want {
		t.Errorf("plan file: session %q, prompt %q, want %q", planPath, client.plan, want)
	}
	for _, s := range starts {
		if s < 0 {
			t.Errorf("turn starts = %v: nothing rewrote the history, so the session must stay forkable", starts)
		}
	}
	cp, err := checkpoint.LatestWhere(root, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == start.SessionID })
	if err != nil {
		t.Fatal(err)
	}
	var rp resumableParams
	if err := json.Unmarshal(cp.Params, &rp); err != nil {
		t.Fatal(err)
	}
	if rp.Mode != "plan" {
		t.Errorf("a resume goes back to %s mode, want plan", rp.Mode)
	}
}
