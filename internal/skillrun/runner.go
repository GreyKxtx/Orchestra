// Package skillrun runs file-based skills as synchronous child agents. It is
// the only code that does: skill_invoke, the RPC skill.invoke and every stage
// of a workflow (a stage is a skill) come through Runner, so a skill gets the
// same tools, model, budgets, rules, hooks and accounting whichever door it
// was called through.
package skillrun

import (
	"context"
	"fmt"
	"strings"
	"sync"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// Config is what a Runner runs skills with.
//
// Required: Cfg, Skills, Client, Validator, Runner. The rest is optional.
type Config struct {
	Cfg    *config.ProjectConfig
	Skills []*skills.Skill
	Refs   map[string]string

	// Client runs a skill that names no provider or model of its own.
	Client llm.Client
	// FixedClient keeps every skill on Client, whatever provider or model it
	// names: the client a test injected.
	FixedClient bool
	// ProviderLabel and ModelLabel name what Client is when it is not the
	// project's llm: — a turn on the orchestra planner. Empty is the
	// project's. A skill with a provider or model of its own goes by that.
	ProviderLabel, ModelLabel string
	Validator                 *schema.Validator
	Runner                    *tools.Runner

	AgentLogger *llm.Logger
	// MaxPromptBytes is the prompt ceiling the turn's caller set, which holds
	// for its skills too; 0 leaves the config's.
	MaxPromptBytes int

	// CompactionClient is the cheap model a child's history is compacted with
	// (llm.router.fast_provider / providers.fast). Nil: with its own model.
	CompactionClient        llm.Client
	CompactionContextTokens int

	AllowExec    bool
	AllowWeb     bool
	AllowBrowser bool
	// Access is the access level of the turn the skills run in.
	Access permission.Access

	// HooksRunner runs the project's tool hooks around the child's calls.
	HooksRunner agent.HooksRunner
	// UsageTracker counts what the child spends.
	UsageTracker agent.UsageRecorder
	// PermissionRequester, if non-nil, puts a child's exec.run to the user.
	PermissionRequester agent.PermissionRequester
	// Events is where a child's lifecycle and stream go.
	Events app.ChildEvents
	// OnStageEvent, if non-nil, receives a workflow stage's stream instead of
	// Events.Stream, under the stage's id: at a terminal the stages are told
	// apart by the names the workflow gives them, not by their skills.
	OnStageEvent func(stageID string, ev agent.AgentEvent)
	Debug        bool
}

// defaultMaxSteps bounds a child nobody else bounds: neither the stage nor
// agent.max_steps.
const defaultMaxSteps = 24

// Runner implements agent.SkillRunner and workflow.StageInvoker.
type Runner struct {
	c Config

	// read is the first untrusted source a stage of the workflow read: the
	// stages after it go on from its work.
	mu   sync.Mutex
	read string
}

// New builds a Runner.
func New(c Config) *Runner { return &Runner{c: c} }

// Specs converts discovered skills into agent.SkillSpec metadata.
func Specs(ss []*skills.Skill) []agent.SkillSpec {
	out := make([]agent.SkillSpec, len(ss))
	for i, s := range ss {
		out[i] = agent.SkillSpec{Name: s.Name, Description: s.Description}
	}
	return out
}

// Outcome is what a skill's child produced.
type Outcome struct {
	// Text is the child's answer: its task_result, else its closing words.
	Text string
	// Report is the answer as a parent agent reads it: the task_result as
	// it is, else the files the child touched with its closing words.
	Report string
	Steps  int
}

// InvokeSkill runs the named skill as a child agent and returns what a parent
// agent reads back from skill_invoke.
func (r *Runner) InvokeSkill(ctx context.Context, name, task string) (string, error) {
	out, err := r.Run(ctx, name, task)
	if err != nil {
		return "", err
	}
	return out.Report, nil
}

// Run runs the named skill as a child agent and returns what it answered.
func (r *Runner) Run(ctx context.Context, name, task string) (*Outcome, error) {
	s := skills.Find(r.c.Skills, name)
	if s == nil {
		return nil, fmt.Errorf("unknown skill %q", name)
	}
	if r.c.Cfg != nil {
		if err := r.c.Cfg.CheckSkillNameFree(s.Name); err != nil {
			return nil, err
		}
	}
	out, err := r.runChild(ctx, s, childCall{
		kind: "skill:" + s.Name, task: task,
		tainted: agent.SpawnerTaint(ctx),
		onTaint: func(source string) { agent.ReportTaint(ctx, source) },
	})
	if err != nil {
		return nil, err
	}
	text := out.Text()
	report := text
	if out.Result == nil || out.Result.SubtaskResult == "" {
		// A skill's child usually works through edit/write and closes with
		// prose, not with task.result and not with final.patches. Reporting
		// only the patch count then told the parent "completed with 0
		// patch(es)" about a child that had just changed the file — and the
		// parent, told that nothing happened, invoked the skill again. Seen
		// live with the 27B on skill_does_the_work: retryLimit went 3 → 13 →
		// 53 → … → 218453 in eight calls, each one correct on its own. So the
		// parent gets what the child did: the files it touched and its
		// closing words.
		digest := 0
		if r.c.Cfg != nil {
			digest = r.c.Cfg.Agent.ResolvedToolDigestBytes()
		}
		report = skillReport(s.Name, task, out, digest)
	}
	return &Outcome{Text: text, Report: report, Steps: out.Steps()}, nil
}

// childCall is what one call asks of a skill, whichever door it came through.
type childCall struct {
	// kind names the child in its events and in the request log.
	kind string
	task string
	// maxSteps is the call's own step limit; 0 leaves the project's.
	maxSteps int
	onEvent  func(agent.AgentEvent)
	// tainted is the untrusted source its caller had read, and onTaint hears of
	// what the child reads itself. Both hold at an access level.
	tainted string
	onTaint func(source string)
}

// runChild runs s as a child agent, on a layer of its own that commits when
// the child succeeds. The outcome says what the child managed even when err is
// set; it is nil when none was started.
func (r *Runner) runChild(ctx context.Context, s *skills.Skill, call childCall) (*app.ChildOutcome, error) {
	systemPrompt, goal, err := r.promptOf(s, call.task)
	if err != nil {
		return nil, fmt.Errorf("skill %q: %w", s.Name, err)
	}
	childTools, withheld, err := r.toolsOf(s)
	if err != nil {
		return nil, fmt.Errorf("skill %q: %w", s.Name, err)
	}
	m, err := r.modelOf(s)
	if err != nil {
		return nil, fmt.Errorf("skill %q: %w", s.Name, err)
	}

	opts := r.options(m, func(o *agent.Options) {
		if call.maxSteps > 0 {
			o.MaxSteps = call.maxSteps
		}
		o.CustomTools, o.WithheldTools = childTools, withheld
		o.SystemPromptOverride = systemPrompt
		o.OnEvent = call.onEvent
		if r.c.Access != "" {
			o.Tainted, o.OnTaint = call.tainted, call.onTaint
		}
	})

	out, err := app.RunChild(ctx, app.ChildRun{
		Client:    m.client,
		Validator: r.c.Validator,
		Tools:     r.c.Runner,
		Options:   opts,
		Goal:      goal,
		Kind:      call.kind,
		Events:    r.c.Events,
	})
	if err != nil {
		return out, fmt.Errorf("skill %q: %w", s.Name, err)
	}
	return out, nil
}

// promptOf is what s's child is told: the skill's body as the system prompt
// and the task as the user turn. A skill on the build agent keeps that agent's
// own system prompt (system is empty) and brings its body with the task.
//
// An empty task is a normal way to run a command — its body carries the
// instructions — but the agent still needs a user turn to answer, so it gets
// one that says what was asked.
func (r *Runner) promptOf(s *skills.Skill, task string) (system, goal string, err error) {
	body, err := skills.ExpandRefs(s.Body, r.c.Refs)
	if err != nil {
		return "", "", err
	}
	goal = strings.TrimSpace(task)
	if s.Base != skills.BaseBuild {
		if goal == "" {
			goal = "Run the /" + s.Name + " command."
		}
		return strings.ReplaceAll(body, "$ARGUMENTS", task), goal, nil
	}
	if !strings.Contains(body, "$ARGUMENTS") {
		body = strings.TrimSpace(body) + "\n\n$ARGUMENTS"
	}
	return "", strings.TrimSpace(strings.ReplaceAll(body, "$ARGUMENTS", goal)), nil
}

// toolsOf is the tool list of s's child: what the skill names, as far as the
// run's consent goes or may still come, and what that leaves out. One that
// names none has build's list when it is based on build — nil, which the agent
// fills in — and else the read-only list every child without one gets.
func (r *Runner) toolsOf(s *skills.Skill) (defs []llm.ToolDef, withheld []string, err error) {
	if len(s.Tools) == 0 {
		if s.Base == skills.BaseBuild {
			return nil, nil, nil
		}
		return tools.ListToolsForChild(), nil, nil
	}
	for _, t := range s.Tools {
		if !config.ValidAgentTool(t) {
			return nil, nil, fmt.Errorf("invalid tool name %q", t)
		}
	}
	c := r.c
	consent := agent.Consent{Access: c.Access, Asks: c.PermissionRequester != nil, Rules: app.SettingsFrom(c.Cfg).PermissionRules, Child: true}
	defs, withheld, err = agent.ListedTools(s.Tools, tools.Capabilities{
		Exec:    c.AllowExec,
		Web:     c.AllowWeb,
		Browser: c.AllowBrowser,
	}, consent)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve tools: %w", err)
	}
	// When policy removes every tool a skill asked for (a skill whose only
	// tools are bash and git.commit, run without --allow-exec), a child with
	// no way to act burns its retries and ends with an opaque error. The
	// operator gets the cause instead.
	if len(defs) == 0 && c.Access != "" {
		return nil, nil, fmt.Errorf("this turn allows none of its tools. %s", consent.Missing(withheld))
	}
	if len(defs) == 0 {
		return nil, nil, fmt.Errorf("every tool in `tools: %v` is disabled by current policy "+
			"(allow_exec=%v allow_web=%v allow_browser=%v) — re-run with the appropriate --allow-* flag or drop the gated tools from the skill",
			s.Tools, c.AllowExec, c.AllowWeb, c.AllowBrowser)
	}
	return defs, withheld, nil
}

// childModel is what a skill's child runs on.
type childModel struct {
	client llm.Client
	// endpoint is the config section the client was built from.
	endpoint llm.LLMConfig
	// provider and name are what its tokens are recorded under.
	provider, name string
	// own: the skill named the provider or the model itself.
	own bool
}

// modelOf is the turn's model, or the one s names.
func (r *Runner) modelOf(s *skills.Skill) (childModel, error) {
	c := r.c
	m := childModel{client: c.Client, own: s.Provider != "" || s.Model != ""}
	if c.Cfg != nil {
		m.endpoint = c.Cfg.LLM
	}
	switch {
	case !m.own:
		m.provider, m.name = c.ProviderLabel, c.ModelLabel
	case c.FixedClient:
		if c.Cfg != nil && s.Provider != "" {
			if p, ok := c.Cfg.Project().FindProvider(s.Provider); ok {
				m.endpoint = p
			}
		}
	case c.Cfg == nil:
		return m, fmt.Errorf("it names a provider or model, but there is no project config to find it in")
	default:
		// A client of its own, with the standby and router its config asks
		// for. The logger is set while it is built: the turn's client is
		// shared with whatever runs beside this child, and is never touched.
		by := config.ByProject
		if s.Origin == skills.OriginUser || strings.HasPrefix(s.Origin, skills.OriginPack) {
			by = config.ByPerson
		}
		named, err := app.ModelFor(c.Cfg, c.Client, app.Named{Provider: s.Provider, Model: s.Model, By: by}, c.AgentLogger)
		if err != nil {
			return m, err
		}
		m.client, m.endpoint = named.Client, named.LLM
		if named.Held { // as a skill that names none
			m.own = false
			m.provider, m.name = c.ProviderLabel, c.ModelLabel
		}
	}
	if m.own {
		m.provider, m.name = s.Provider, s.Model
	}
	if m.name == "" {
		m.name = m.endpoint.Model
	}
	if m.provider == "" {
		m.provider = m.endpoint.Provider
	}
	if m.provider == "" {
		m.provider = "openai"
	}
	return m, nil
}

// options is what a child on m runs with: the project's budgets, breakers,
// step timeout, permission rules and history settings, as every other child
// gets them, and what the run gives all its skills. set adds the skill's own.
func (r *Runner) options(m childModel, set func(*agent.Options)) agent.Options {
	c := r.c
	settings := app.SettingsFrom(c.Cfg)
	settings.CapPromptBytes(c.MaxPromptBytes)
	settings.Access = c.Access
	return app.ChildOptions(&settings, func(o *agent.Options) {
		if o.MaxSteps <= 0 {
			o.MaxSteps = defaultMaxSteps
		}
		// On the project's model the project's prompt family holds, which
		// llm.prompt_family may have chosen by name; a child on another model
		// follows that one.
		if c.Cfg != nil && !m.own && m.name == c.Cfg.LLM.Model {
			o.PromptFamily = settings.PromptFamily
		}
		o.ProviderLabel, o.ModelLabel = m.provider, m.name
		o.ResponseFormat = agent.ResolveResponseFormat(m.endpoint, m.provider, agent.ResponseFormatToolAgent)
		o.CompactionClient = c.CompactionClient
		o.CompactionContextTokens = c.CompactionContextTokens
		o.AllowExec = c.AllowExec
		o.AllowWeb = c.AllowWeb
		o.AllowBrowser = c.AllowBrowser
		o.AgentLogger = c.AgentLogger
		o.HooksRunner = c.HooksRunner
		o.UsageTracker = c.UsageTracker
		o.PermissionRequester = c.PermissionRequester
		o.Debug = c.Debug
		agent.ApplyHistoryConfig(o, c.Cfg)
		// SubtaskRunner and SkillRunner stay nil: a skill starts no agents of
		// its own, and a workflow's order is the workflow's.
		set(o)
	})
}

// skillReport is what the parent reads back from skill_invoke when the child
// did not answer through task.result: the same structured summary a task
// child gets (goal, findings, files touched), with the child's own closing
// text — or, failing that, its patch count — as the result line.
func skillReport(name, task string, out *app.ChildOutcome, digestBudget int) string {
	closing := app.ClosingText(out.History)
	if closing == "" && out.Result != nil && len(out.Result.Patches) > 0 {
		closing = fmt.Sprintf("completed with %d patch(es)", len(out.Result.Patches))
	}
	if closing == "" {
		closing = "completed; see the files touched above"
	}
	return agenthistory.FormatSubagentResult("skill:"+name, task, out.History, closing, digestBudget)
}
