package core

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// --- workflow.list ---

func (c *Core) WorkflowList(_ WorkflowListParams) (*WorkflowListResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	ws, err := workflow.Discover(c.workspaceRoot)
	if err != nil {
		return nil, err
	}
	out := make([]WorkflowSummary, 0, len(ws))
	for _, w := range ws {
		ids := make([]string, len(w.Stages))
		for i, s := range w.Stages {
			ids[i] = s.ID
		}
		out = append(out, WorkflowSummary{
			Name:        w.Name,
			Description: w.Description,
			Stages:      ids,
			Source:      w.Source,
		})
	}
	return &WorkflowListResult{Workflows: out}, nil
}

// --- workflow.run ---

type WorkflowRunParams struct {
	Name         string `json:"name"`
	Arguments    string `json:"arguments"`
	Apply        bool   `json:"apply,omitempty"`
	AllowExec    bool   `json:"allow_exec,omitempty"`
	AllowWeb     bool   `json:"allow_web,omitempty"`
	AllowBrowser bool   `json:"allow_browser,omitempty"`

	// OnEvent receives streaming events. Set programmatically by the RPC
	// handler; not serialised. Events:
	//   "workflow/stage_start" {name, stage_id, attempt}
	//   "workflow/stage_done"  {name, stage_id, attempt, marker, action, output_kb}
	OnEvent func(method string, params any) `json:"-"`

	// PermissionRequester, if non-nil, gates exec.run interactively. Set
	// programmatically by the RPC handler.
	PermissionRequester PermissionRequester `json:"-"`
}

func (c *Core) WorkflowRun(ctx context.Context, params WorkflowRunParams) (*WorkflowRunResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.Name) == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "workflow name is empty", nil)
	}
	if strings.TrimSpace(params.Arguments) == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "workflow arguments are empty", nil)
	}
	leave, err := c.enterTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	c = c.pinned()

	w, discoveredSkills, discoveredRefs, err := c.loadWorkflow(params.Name)
	if err != nil {
		return nil, err
	}

	// A stage is a child of the workflow: the client sees it start, its
	// stream, and its end, beside the workflow's own stage events.
	spent := newAgentUsageTracker(c.cfg, "workflow:"+w.Name)
	defer finalizeAgentUsage(spent, c.workspaceRoot)
	inv := c.skillRunner(discoveredSkills, discoveredRefs, skillRunnerOptions{
		AllowExec:           params.AllowExec,
		AllowWeb:            params.AllowWeb,
		AllowBrowser:        params.AllowBrowser,
		PermissionRequester: params.PermissionRequester,
		OnEvent:             params.OnEvent,
		Usage:               spent,
	})

	// The workflow's own turn: its stages stage there, and params.Apply
	// decides whether what they staged is written once the last one is done.
	turn := c.tools.NewTurn(tools.TurnOptions{DryRun: true, Apply: params.Apply, Memory: memory.ConfigFrom(c.cfg.Memory)})
	defer turn.Close()
	ctx = tools.WithTurn(ctx, turn)

	markersFor := func(skillName string) []string {
		s := skills.Find(discoveredSkills, skillName)
		if s == nil {
			return nil
		}
		return s.CompletionMarkers
	}

	emit := params.OnEvent
	if emit == nil {
		emit = func(string, any) {}
	}

	opts := workflow.RunOptions{
		Arguments: params.Arguments,
		OnStageStart: func(stageID string, attempt int) {
			emit("workflow/stage_start", map[string]any{
				"name":     w.Name,
				"stage_id": stageID,
				"attempt":  attempt,
			})
		},
		OnStageDone: func(stageID string, attempt int, output, marker, nextAction string) {
			emit("workflow/stage_done", map[string]any{
				"name":      w.Name,
				"stage_id":  stageID,
				"attempt":   attempt,
				"marker":    marker,
				"action":    nextAction,
				"output_kb": (len(output) + 1023) / 1024,
			})
		},
	}

	start := time.Now()
	res, runErr := workflow.Run(ctx, w, inv, markersFor, opts)
	elapsed := time.Since(start)

	out := workflowResult(w.Name, res, elapsed)
	if runErr != nil {
		return out, runErr
	}
	if params.Apply {
		if err := c.applyStaged(ctx); err != nil {
			return out, fmt.Errorf("workflow %q: apply: %w", w.Name, err)
		}
	}
	return out, nil
}

// applyStaged writes what the turn behind ctx has staged, with backups. An
// agent that applies does this itself with its final answer; a workflow's
// stages only ever stage, so the workflow does it for them, once.
func (c *Core) applyStaged(ctx context.Context) error {
	staged := c.tools.StagedOps(ctx)
	if len(staged) == 0 {
		return nil
	}
	_, err := c.tools.FSApplyOps(ctx, tools.FSApplyOpsRequest{Ops: staged, Backup: true})
	return err
}

// loadWorkflow finds the workflow and what its stages run on, and refuses one
// whose stages do not add up before any of them starts.
func (c *Core) loadWorkflow(name string) (*workflow.Workflow, []*skills.Skill, map[string]string, error) {
	ws, err := workflow.Discover(c.workspaceRoot)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("discover workflows: %w", err)
	}
	w := workflow.Find(ws, name)
	if w == nil {
		return nil, nil, nil, protocol.NewError(protocol.NotFound,
			fmt.Sprintf("workflow %q not found", name), nil)
	}

	discoveredSkills, err := skills.DiscoverCached(c.workspaceRoot)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("discover skills: %w", err)
	}
	discoveredRefs, err := skills.DiscoverRefs(c.workspaceRoot)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("discover refs: %w", err)
	}
	for _, stage := range w.Stages {
		if skills.Find(discoveredSkills, stage.Skill) == nil {
			return nil, nil, nil, protocol.NewError(protocol.NotFound,
				fmt.Sprintf("workflow %q: stage %q references unknown skill %q", w.Name, stage.ID, stage.Skill), nil)
		}
	}
	if err := workflow.ValidateAgainstSkills(w, func(name string) []string {
		if s := skills.Find(discoveredSkills, name); s != nil {
			return s.CompletionMarkers
		}
		return nil
	}); err != nil {
		return nil, nil, nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	return w, discoveredSkills, discoveredRefs, nil
}

func workflowResult(name string, res *workflow.RunResult, elapsed time.Duration) *WorkflowRunResult {
	out := &WorkflowRunResult{
		Name:       name,
		Outputs:    map[string]string{},
		DurationMS: elapsed.Milliseconds(),
	}
	if res != nil {
		out.Outputs = res.Outputs
		out.FinalStage = res.FinalStage
		out.FailureReason = res.FailureReason
		out.Stages = make([]StageRecord, len(res.StagesExecuted))
		for i, s := range res.StagesExecuted {
			out.Stages[i] = StageRecord{
				StageID:  s.StageID,
				Attempt:  s.Attempt,
				Marker:   s.Marker,
				Action:   s.Action,
				OutputKB: s.OutputKB,
			}
		}
	}
	return out
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	StageRecord        = wire.StageRecord
	WorkflowListParams = wire.WorkflowListParams
	WorkflowListResult = wire.WorkflowListResult
	WorkflowRunResult  = wire.WorkflowRunResult
	WorkflowSummary    = wire.WorkflowSummary
)
