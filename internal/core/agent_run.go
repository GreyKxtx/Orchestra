package core

import (
	"context"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// AgentRun runs one agent turn outside any session.
//
// Its phases are agentRun's methods; those a turn of a session goes through as
// well are in turn_phases.go. Each phase that takes something is followed by
// the defer that gives it back: the launch with its children first, then the
// overlay they stage in, then the core's shared state.
func (c *Core) AgentRun(ctx context.Context, params AgentRunParams) (*AgentRunResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	defer c.working()()
	r := &agentRun{c: c.pinned(), params: params}
	if err := r.resolve(); err != nil {
		return nil, err
	}
	// The run has the config and the client of this moment to its end, and
	// what it uses of the core's shared state is not replaced under it.
	leave, err := r.c.enterTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer leave()
	r.c = r.c.pinned()
	r.begin()
	defer r.turn.Close()
	if err := r.prepare(ctx); err != nil {
		return nil, err
	}
	defer r.launch.Close()
	if err := r.run(ctx); err != nil {
		return nil, err
	}
	return r.result()
}

// agentRun is one agent.run on its way.
type agentRun struct {
	// c is pinned: the config and the client this run runs on.
	c      *Core
	params AgentRunParams
	turnInput

	id     string
	turn   *tools.Turn
	ck     *turnCheckpoint
	launch *agentLaunch
	res    *agent.Result
}

// resolve settles what the run is to do, before anything is spent on it.
func (r *agentRun) resolve() error {
	if err := r.resume(r.c, r.params.Resume, ""); err != nil {
		return err
	}
	if r.resumed != nil {
		r.params = r.recorded.applyTo(r.params)
	}
	p := &r.params
	if err := r.settle(r.c, "query", p.Query, p.Mode, p.Attachments, p.ApplyOutput, p.PatchPath, &p.Apply, &p.Backup); err != nil {
		return err
	}
	r.images = append(r.images, p.UserImages...)
	return nil
}

// begin gives the run its own turn — its staging overlay, its apply flag — and
// its checkpoint.
func (r *agentRun) begin() {
	c, p := r.c, r.params
	r.id = NewTurnID()
	if r.resumed != nil {
		r.id = r.resumed.RunID
	} else {
		checkpoint.Prune(c.workspaceRoot, checkpoint.MaxKeep-1)
	}
	r.turn = c.tools.NewTurn(tools.TurnOptions{DryRun: true, Apply: p.Apply, Memory: memory.ConfigFrom(c.cfg.Memory), Settings: turnSettings(c.cfg)})
	r.ck = newTurnCheckpoint(c.workspaceRoot, r.id, resumableParams{
		Query: r.query, Mode: p.Mode, Profile: p.Profile,
		Apply: r.startedWithApply(p.Apply), Backup: p.Backup, ApplyOutput: p.ApplyOutput,
		MaxSteps: p.MaxSteps, MaxInvalidRetries: p.MaxInvalidRetries, MaxPromptBytes: p.MaxPromptBytes,
		Tainted: r.recorded.Tainted,
	}, r.turn)
	if r.resumed != nil {
		r.ck.resumeFrom(r.resumed)
	}
}

// prepare readies the agent.
func (r *agentRun) prepare(ctx context.Context) error {
	p := r.params
	launch, err := r.c.prepareAgentLaunch(ctx, agentLaunchSpec{
		Mode:                p.Mode,
		Profile:             p.Profile,
		Query:               r.query,
		Apply:               p.Apply,
		Backup:              p.Backup,
		AllowExec:           p.AllowExec,
		AllowWeb:            p.AllowWeb,
		AllowBrowser:        p.AllowBrowser,
		Debug:               p.Debug || r.c.debug,
		MaxSteps:            p.MaxSteps,
		MaxInvalidRetries:   p.MaxInvalidRetries,
		MaxPromptBytes:      p.MaxPromptBytes,
		AutoSessionMemory:   false,
		UsageLabel:          "agent.run",
		RecordRun:           true,
		OnEvent:             p.OnEvent,
		OnAgentEvent:        p.OnAgentEvent,
		EventEnvelope:       EventEnvelope{TurnID: r.id},
		PermissionRequester: p.PermissionRequester,
		QuestionAsker:       p.QuestionAsker,
		Resumed:             leftUnfinished(r.resumed),
		Attachments:         p.Attachments,
		UserImages:          r.images,
		Multimodal:          len(r.images) > 0,
		OnGraphChange:       r.ck.graphChanged,
	})
	if err != nil {
		return err
	}
	r.launch = launch
	// The mode the router chose is the run's: a resumed run does not route
	// again.
	r.ck.setMode(launch.EffectiveMode)
	r.ck.setTasks(launch.TaskRunner)
	launch.Opts.OnStepHistory = r.ck.stepHistory
	launch.Opts.OnTaint = r.ck.readUntrusted
	return nil
}

// run is the agent's run, and what it spent put on record.
//
// Semantic dry-run pipeline: edit/write always go through the turn's staging +
// LSP. params.Apply controls commit-to-disk at end of turn, not per-tool live
// writes; apply:true also unlocks bash.
func (r *agentRun) run(ctx context.Context) error {
	ctx = r.launch.RunContext(tools.WithTurn(ctx, r.turn))
	var history []llm.Message
	if r.resumed != nil {
		history = restoreRun(ctx, r.resumed, r.turn, r.launch.TaskRunner)
	}
	r.ck.save()
	_, res, runErr, err := r.c.runLaunched(ctx, r.launch, r.ck, r.params.OnEvent, history, r.query, nil)
	if err != nil {
		return err
	}
	r.res = res
	r.launch.noteOutcome(res, runErr)
	r.ck.finish(runErr)
	if runErr != nil {
		return runErr
	}
	finalizeAgentUsage(r.launch.Usage, r.c.workspaceRoot)
	return nil
}

// result is the run's answer.
func (r *agentRun) result() (*AgentRunResult, error) {
	res, launch := r.res, r.launch
	out := &AgentRunResult{
		RunID:         r.id,
		Steps:         res.Steps,
		Applied:       res.Applied,
		Patches:       res.Patches,
		Ops:           res.Ops,
		ApplyResponse: res.ApplyResponse,
		SwitchToBuild: res.SwitchToMode == agent.ModeBuild,
		Todos:         res.Todos,
		PlanPath:      writtenPlanPath(r.c.workspaceRoot, launch.Opts.PlanPath),
		Usage:         usageSnapshotFrom(launch.Usage),
		EffectiveMode: launch.EffectiveMode,
		RoutedFrom:    launch.routedFrom(),
	}
	path, exported, err := r.exportPatch(r.c, r.params.PatchPath, res)
	if err != nil {
		return nil, err
	}
	if exported {
		out.PatchPath, out.Applied = path, false
	}
	return out, nil
}

// continueInSwitchedMode runs the rest of a turn in the mode the user switched
// it to (agent.ContinueInSwitchedMode). Each switch readies the launch for the
// new mode (switchTurnMode) and goes on the checkpoint, so that a resumed turn
// is in the mode it was in; the client hears it as a mode_route whose from is
// the mode the turn left.
func (c *Core) continueInSwitchedMode(
	ctx context.Context,
	launch *agentLaunch,
	ck *turnCheckpoint,
	notify func(method string, params any),
	history []llm.Message,
	res *agent.Result,
) ([]llm.Message, *agent.Result, error) {
	prepare := func(from, to agent.Mode, next *agent.Options) (llm.Client, error) {
		client, err := c.switchTurnMode(launch, to, next)
		if err != nil {
			return nil, err
		}
		ck.setMode(string(to))
		if notify != nil {
			notify(wire.NotifyAgentEvent, launch.EventEnvelope.stamp(wire.AgentEvent{
				Type: wire.EventModeRoute,
				Data: wire.ModeRoute{From: string(from), To: string(to), Reason: "the user approved the switch"},
			}, nil))
		}
		return client, nil
	}
	return agent.ContinueInSwitchedMode(ctx, launch.Custom.llmClient, c.validator, c.tools, launch.Opts, history, res, prepare)
}
