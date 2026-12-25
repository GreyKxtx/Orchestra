package core

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/hooks"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/skillrun"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/usage"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// --- skill.list ---

func (c *Core) SkillList(_ SkillListParams) (*SkillListResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	ss, err := skills.DiscoverCached(c.workspaceRoot)
	if err != nil {
		return nil, err
	}
	out := make([]SkillSummary, 0, len(ss))
	for _, s := range ss {
		out = append(out, SkillSummary{
			Name:              s.Name,
			Description:       s.Description,
			Tools:             s.Tools,
			Provider:          s.Provider,
			Model:             s.Model,
			CompletionMarkers: s.CompletionMarkers,
			Origin:            s.Origin,
		})
	}
	return &SkillListResult{Skills: out}, nil
}

// --- skill.invoke ---

type SkillInvokeParams struct {
	Name         string `json:"name"`
	Arguments    string `json:"arguments"`
	AllowExec    bool   `json:"allow_exec,omitempty"`
	AllowWeb     bool   `json:"allow_web,omitempty"`
	AllowBrowser bool   `json:"allow_browser,omitempty"`
	// Access is the level the skill runs at, as in session.message; it takes
	// the place of allow_exec and allow_web. Its edits stay a preview at any
	// level. (ProtocolVersion 29.)
	Access string `json:"access,omitempty"`

	// OnEvent receives streaming events from the child agent. Set
	// programmatically by the RPC handler.
	OnEvent func(method string, params any) `json:"-"`

	// PermissionRequester, if non-nil, gates exec.run interactively.
	PermissionRequester PermissionRequester `json:"-"`
}

func (c *Core) SkillInvoke(ctx context.Context, params SkillInvokeParams) (*SkillInvokeResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	defer c.working()()
	if strings.TrimSpace(params.Name) == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "skill name is empty", nil)
	}
	access, err := permission.ParseAccess(params.Access)
	if err != nil {
		return nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	leave, err := c.enterTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	c = c.pinned()
	// No argument is a normal way to run a command: a command file carries its
	// own instructions, and $ARGUMENTS is what the person typed after the name
	// — often nothing at all (.claude/commands/*.md is written that way).
	// Refusing an empty one made every such command fail before it started.

	ss, err := skills.DiscoverCached(c.workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("discover skills: %w", err)
	}
	s := skills.Find(ss, params.Name)
	if s == nil {
		return nil, protocol.NewError(protocol.NotFound,
			fmt.Sprintf("skill %q not found", params.Name), nil)
	}
	if err := c.cfg.CheckSkillNameFree(s.Name); err != nil {
		return nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	refs, err := skills.DiscoverRefs(c.workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("discover refs: %w", err)
	}

	// The same runner skill_invoke goes through inside a turn: one door, one
	// set of budgets, tools and rules. The client sees the skill as a child of
	// this call — its start, its stream, its end.
	spent := newAgentUsageTracker(c.cfg, "skill:"+s.Name)
	defer finalizeAgentUsage(spent, c.workspaceRoot)
	runner := c.skillRunner(ss, refs, skillRunnerOptions{
		AllowExec:           params.AllowExec,
		AllowWeb:            params.AllowWeb,
		AllowBrowser:        params.AllowBrowser,
		Access:              access,
		PermissionRequester: params.PermissionRequester,
		OnEvent:             params.OnEvent,
		Usage:               spent,
	})

	// skill.invoke is always a preview (it has no Apply parameter), on a
	// turn of its own.
	turn := c.tools.NewTurn(tools.TurnOptions{DryRun: true, Memory: memory.ConfigFrom(c.cfg.Memory), Settings: turnSettings(c.cfg)})
	defer turn.Close()
	ctx = tools.WithTurn(ctx, turn)

	res, err := runner.Run(ctx, params.Name, params.Arguments)
	if err != nil {
		return nil, err
	}
	out := &SkillInvokeResult{
		Skill:  params.Name,
		Steps:  res.Steps,
		Output: res.Text,
	}
	out.Marker = detectSkillMarker(out.Output, s.CompletionMarkers)
	return out, nil
}

// skillRunnerOptions is what a call that runs skills with no turn around them
// — skill.invoke, workflow.run — says about its run.
type skillRunnerOptions struct {
	AllowExec, AllowWeb, AllowBrowser bool
	// Access, when set, decides in place of AllowExec, AllowWeb and the
	// config's standing consent.
	Access permission.Access

	PermissionRequester PermissionRequester
	OnEvent             func(method string, params any)
	Usage               *usage.Tracker
}

// skillRunner is the runner of such a call. Its children are the project's
// like any turn's: they answer to its hooks, their tokens are counted, their
// tool calls are in llm_log.jsonl and their history is compacted by the cheap
// model when there is one. None of that held when each call filled in what it
// thought of.
func (c *Core) skillRunner(ss []*skills.Skill, refs map[string]string, o skillRunnerOptions) *skillrun.Runner {
	logger := llm.LoggerOf(c.llmClient)
	if logger == nil {
		logger = c.newLLMLogger()
	}
	allowExec := o.AllowExec
	if c.cfg.Exec.Confirm != nil && !*c.cfg.Exec.Confirm {
		allowExec = true
	}
	allowWeb := o.AllowWeb
	if o.Access != "" {
		allowExec, allowWeb = o.Access.Acts(), !o.Access.AsksWeb()
	}
	compaction, compactionTokens := c.compactionClientWithContext(logger)
	cfg := skillrun.Config{
		Cfg:                     c.cfg,
		Skills:                  ss,
		Refs:                    refs,
		Client:                  c.llmClient,
		FixedClient:             c.llmClientInjected,
		Validator:               c.validator,
		Runner:                  c.tools,
		AgentLogger:             logger,
		CompactionClient:        compaction,
		CompactionContextTokens: compactionTokens,
		AllowExec:               allowExec,
		AllowWeb:                allowWeb,
		AllowBrowser:            o.AllowBrowser,
		Access:                  o.Access,
		UsageTracker:            o.Usage,
		PermissionRequester:     convertPermissionRequester(o.PermissionRequester),
		Events:                  childEventsFor(o.OnEvent, EventEnvelope{TurnID: NewTurnID()}),
		Debug:                   c.debug,
	}
	if hr := hooks.New(c.cfg.Hooks, c.workspaceRoot); hr != nil {
		cfg.HooksRunner = hr
	}
	return skillrun.New(cfg)
}

// detectSkillMarker scans the output for any line equal to a known marker.
func detectSkillMarker(output string, markers []string) string {
	if len(markers) == 0 {
		return ""
	}
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		for _, m := range markers {
			if trimmed == m {
				return m
			}
		}
	}
	return ""
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	SkillInvokeResult = wire.SkillInvokeResult
	SkillListParams   = wire.SkillListParams
	SkillListResult   = wire.SkillListResult
	SkillSummary      = wire.SkillSummary
)
