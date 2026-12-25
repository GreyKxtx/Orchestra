package tools

import (
	"context"
	"os"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/tools/exec"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/protocol"
)

func (r *Runner) ExecRun(ctx context.Context, req ExecRunRequest) (*ExecRunResponse, error) {
	if r == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "runner is nil", nil)
	}
	if err := r.execBlockedInDryRun(ctx, req.Command); err != nil {
		return nil, err
	}
	req.Env = r.CommandEnv()
	if t := r.TurnAt(ctx); r.commandsInShadow(ctx, t) {
		return r.execInShadow(ctx, t, req)
	}
	r.TurnAt(ctx).CommandOnDisk()
	return exec.Run(ctx, r.workspaceRoot, r.execTimeout, r.execOutputLimit, req)
}

// execInShadow runs a preview turn's command in its shadow workspace: the
// shadow carries the staged edits before the command runs, and what the
// command wrote is staged after it (shadowWorkspace).
func (r *Runner) execInShadow(ctx context.Context, t *Turn, req ExecRunRequest) (*ExecRunResponse, error) {
	sh, err := r.shadowReady(ctx, t, req.Command)
	if err != nil {
		return nil, err
	}
	req.Env = r.ShadowCommandEnv(ctx)
	resp, err := exec.Run(ctx, sh.Root(), r.execTimeout, r.execOutputLimit, req)
	if _, note := sh.collect(ctx, r.overlayAt(ctx), r.fsTools.At(ctx)); note != "" && resp != nil {
		if resp.Stderr != "" && !strings.HasSuffix(resp.Stderr, "\n") {
			resp.Stderr += "\n"
		}
		resp.Stderr += "[orchestra] preview: " + note + "\n"
	}
	return resp, err
}

// shadowReady is the turn's shadow with the staged edits of the agent
// behind ctx written in, or the refusal a command gets when there can be
// none.
func (r *Runner) shadowReady(ctx context.Context, t *Turn, command string) (*shadowWorkspace, error) {
	sh, err := r.readyShadow(ctx)
	if ctx.Err() != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "the command was stopped before it ran: "+ctx.Err().Error(), map[string]any{"command": command})
	}
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed,
			"commands cannot run in this preview: "+err.Error()+". "+
				"Answer without running commands, or tell the user that running it needs a turn with changes applied",
			map[string]any{"command": command})
	}
	return sh, nil
}

// CommandEnv is the environment of a command the model runs, and of the checks
// on what it did: the core's own without secrets, except the ones
// exec.env_passthrough names.
func (r *Runner) CommandEnv() []string {
	return execpolicy.ScrubEnv(os.Environ(), r.execEnvPassthrough)
}

// ShadowCommandEnv is CommandEnv for a command that runs in a shadow: without
// what would lead git from there to a real repository. The shadow is the one of
// the agent behind ctx, as it was last brought up to date (VerificationRoot).
func (r *Runner) ShadowCommandEnv(ctx context.Context) []string {
	if sh := r.shadowOf(r.overlayAt(ctx)); sh != nil {
		sh.mu.Lock()
		defer sh.mu.Unlock()
		if sh.env != nil {
			return slices.Clone(sh.env)
		}
	}
	return execpolicy.WithoutGitRepository(r.CommandEnv())
}

// execBlockedInDryRun is the one "no side effects in a dry-run preview" check
// for every way a command can start. It used to live inline in ExecRun only,
// so run_in_background=true ran any command the same preview refused.
func (r *Runner) execBlockedInDryRun(ctx context.Context, command string) error {
	if r.ExecRefusedByDryRunIn(ctx) {
		// Read by the model, which can neither press keys nor change how the
		// turn was started — so it says what to do instead.
		return protocol.NewError(protocol.ExecFailed,
			"commands cannot run in this turn: it is a dry-run preview that changes nothing (apply is off). "+
				"Answer without running commands, or tell the user that running it needs a turn with changes applied",
			map[string]any{"command": command})
	}
	return nil
}

// ExecRefusedByDryRun reports whether every command is refused on the
// default turn: a dry-run preview on a Runner that blocks exec there (core),
// not unlocked by apply.
func (r *Runner) ExecRefusedByDryRun() bool {
	if r == nil {
		return false
	}
	return r.turn.ExecRefused()
}

// ExecRefusedByDryRunIn is ExecRefusedByDryRun for the turn behind ctx. The
// agent uses it to leave bash out of a turn that could never run it.
func (r *Runner) ExecRefusedByDryRunIn(ctx context.Context) bool {
	if r == nil {
		return false
	}
	return r.TurnAt(ctx).ExecRefused()
}

func (r *Runner) ExecBashBackground(ctx context.Context, req ExecRunRequest) (*ExecBashBackgroundResponse, error) {
	if r == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "runner is nil", nil)
	}
	if err := r.execBlockedInDryRun(ctx, req.Command); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Command) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "command is empty", nil)
	}
	root, env, onDisk := r.workspaceRoot, r.CommandEnv(), true
	if t := r.TurnAt(ctx); r.commandsInShadow(ctx, t) {
		// A background command of a preview runs in the shadow too; what it
		// writes there is staged by the turn's next foreground command.
		sh, err := r.shadowReady(ctx, t, req.Command)
		if err != nil {
			return nil, err
		}
		root, env, onDisk = sh.Root(), r.ShadowCommandEnv(ctx), false
	} else {
		t.CommandOnDisk()
	}
	absDir := root
	if w := strings.TrimSpace(req.Workdir); w != "" {
		p, _, err := toolpath.ResolveWorkspacePath(root, w)
		if err != nil {
			return nil, err
		}
		absDir = p
	}
	if st, err := os.Stat(absDir); err != nil || !st.IsDir() {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "workdir does not exist", map[string]any{
			"workdir": req.Workdir,
		})
	}
	return r.bg.SpawnBackground(ctx, exec.BashBackgroundRequest{
		Command:   req.Command,
		Args:      req.Args,
		Workdir:   absDir,
		TimeoutMS: req.TimeoutMS,
		Env:       env,
		OnDisk:    onDisk,
	})
}

func (r *Runner) ExecBashOutput(_ context.Context, req ExecBashOutputRequest) (*ExecBashOutputResponse, error) {
	if r == nil || r.bg == nil {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "no background processes registered", nil)
	}
	return r.bg.BashOutput(req)
}

func (r *Runner) ExecBashKill(_ context.Context, req ExecBashKillRequest) (*ExecBashKillResponse, error) {
	if r == nil || r.bg == nil {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "no background processes registered", nil)
	}
	return r.bg.BashKill(req)
}

func (r *Runner) closeBg() {
	if r.bg != nil {
		r.bg.StopAll()
	}
}
