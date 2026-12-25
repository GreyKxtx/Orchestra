package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
)

// turnInput is what agent.run and session.message settle alike before anything
// is spent on a turn: whether it goes on from a checkpoint, what the model is
// asked, where the edits go.
type turnInput struct {
	resumed     *checkpoint.Checkpoint // nil for a new turn
	recorded    resumableParams        // the resumed turn as its checkpoint has it
	images      []llm.ContentPart
	query       string
	applyOutput string
}

// resume loads the checkpoint ref names; an empty ref is a new turn. sessionID
// is whose turn it has to be. A resumed turn is the one its checkpoint
// recorded: its message, mode and limits. What it may do is the request's to
// say, and the record can only hold it back (checkpoint.go).
func (in *turnInput) resume(c *Core, ref, sessionID string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	cp, err := c.loadResumable(ref, sessionID)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(cp.Params, &in.recorded); err != nil {
		return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: %v", cp.RunID, err), nil)
	}
	if source := taintOfOlder(cp); source != "" {
		in.recorded.Tainted = source
	}
	in.resumed = cp
	return nil
}

// startedWithApply is the apply a checkpoint records: what the run was started
// with. A resume that does not write holds back itself, not the ones after it.
func (in *turnInput) startedWithApply(now bool) bool {
	if in.resumed != nil {
		return in.recorded.Apply
	}
	return now
}

// settle checks the request and reads its attachments. what is the name of the
// text's field in it. apply and backup follow apply_output.
func (in *turnInput) settle(c *Core, what, text, mode string, atts []MessageAttachment, applyOutput, patchPath string, apply, backup *bool) (err error) {
	if strings.TrimSpace(text) == "" && len(atts) == 0 {
		return protocol.NewError(protocol.InvalidLLMOutput, what+" is empty", nil)
	}
	if err := validateTurnInput(text, atts); err != nil {
		return err
	}
	if err := c.validateTurnMode(mode); err != nil {
		return err
	}
	if in.images, err = loadAttachmentImages(c.cfg, c.workspaceRoot, atts); err != nil {
		return err
	}
	if in.resumed != nil {
		in.query = in.recorded.Query
	} else {
		in.query = resolveTurnQuery(text, atts, c.cfg != nil && c.cfg.LLM.Multimodal)
		in.query = enrichQueryWithImageHints(in.query, atts)
	}
	if in.applyOutput, err = resolveApplyOutput(c.cfg, applyOutput, apply, backup); err != nil {
		return err
	}
	return c.checkPatchExport(in.applyOutput, patchPath)
}

// exportPatch writes the turn's edits as a patch file when that is where they
// go.
func (in *turnInput) exportPatch(c *Core, patchPath string, res *agent.Result) (path string, exported bool, err error) {
	if in.applyOutput != config.ApplyOutputPatch {
		return "", false, nil
	}
	path, err = c.writeAgentPatch(patchPath, res)
	if err != nil {
		return "", false, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return path, true, nil
}

// runLaunched runs the prepared agent, and after it the run in another mode the
// user may have approved at its end; between, when set, is called where the
// first one ends. err is only that it could not begin; how it ended is runErr.
func (c *Core) runLaunched(
	ctx context.Context,
	launch *agentLaunch,
	ck *turnCheckpoint,
	notify func(method string, params any),
	history []llm.Message,
	query string,
	between func(),
) (out []llm.Message, res *agent.Result, runErr, err error) {
	ag, err := agent.New(launch.Custom.llmClient, c.validator, c.tools, launch.Opts)
	if err != nil {
		return nil, nil, nil, err
	}
	launch.refusedResume = false
	out, res, runErr = ag.Run(ctx, history, query)
	if between != nil {
		between()
	}
	if runErr == nil {
		out, res, runErr = c.continueInSwitchedMode(ctx, launch, ck, notify, out, res)
	}
	// The last words of a turn that was stopped are said by now, not a moment
	// after it ended.
	launch.prep.flushEvents()
	return out, res, runErr, nil
}

// routedFrom is the mode the router was asked to choose from, when it did.
func (l *agentLaunch) routedFrom() string {
	if strings.EqualFold(l.RequestedMode, string(agent.ModeAgent)) && l.EffectiveMode != "" {
		return string(agent.ModeAgent)
	}
	return ""
}
