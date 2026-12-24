package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/execshell"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

// The access level (permission.Access) is the person's word about what a turn
// does by itself. What it leaves to them is asked with kind "risk", and their
// answer alone counts, for that one call: a permission rule, the exec
// allowlist, a consent in the config or a client's auto mode is no answer.

// levelAsks says why the turn's level puts this call to the person, "" when it
// does not. An ordinary command at AccessAsk is not here: gateExecConsent asks
// about it as it does without a level.
func (a *Agent) levelAsks(name string, input json.RawMessage) string {
	if a.opts.Access == "" {
		return ""
	}
	risk, why := callRisk(name, input)
	if !a.opts.Access.AsksAbout(risk) {
		return ""
	}
	if why == "" {
		why = name + ": may change more than it shows"
	}
	return why
}

// callRisk is execpolicy's judgement of a call: of a command, and of the tools
// that do what a command could.
func callRisk(name string, input json.RawMessage) (execpolicy.Risk, string) {
	switch {
	case name == "bash":
		cmd, args := execCommandFromInput(input)
		return execpolicy.RiskIn(execshell.Default(), cmd, args)
	case toolspec.Sends(name):
		return execpolicy.RiskSend, name + ": sends data outside"
	case isWebTool(name):
		return execpolicy.RiskChange, name + ": uses the network"
	}
	if args := gitToolArgs(name, input); args != nil {
		return execpolicy.RiskIn(execshell.Default(), "git", args)
	}
	return execpolicy.RiskNone, ""
}

// gitToolArgs is what a git tool that can lose work hands to git, as far as
// its risk depends on it; nil for any other tool.
func gitToolArgs(name string, input json.RawMessage) []string {
	var in struct {
		Delete, Create, Ref string
		NewBranch           string `json:"new_branch"`
		Paths               []string
	}
	_ = json.Unmarshal(input, &in)
	switch name {
	case "git.branch":
		if in.Delete != "" {
			return []string{"branch", "-d", in.Delete}
		}
	case "git.checkout":
		args := []string{"checkout"}
		if in.NewBranch != "" {
			args = append(args, "-b", in.NewBranch)
		}
		if in.Ref != "" {
			args = append(args, in.Ref)
		}
		if len(in.Paths) > 0 {
			args = append(append(args, "--"), in.Paths...)
		}
		return args
	case "git.worktree.remove":
		return []string{"worktree", "remove"}
	case "git.worktree.prune":
		return []string{"worktree", "prune"}
	}
	return nil
}

// asksWeb: web calls are offered and put to the person one by one.
func (a *Agent) asksWeb() bool {
	return a.opts.Access.AsksWeb() && a.opts.PermissionRequester != nil
}

// gateRisk puts to the person what the turn's level leaves to them, unless
// they have answered for this call already.
func (a *Agent) gateRisk(ctx context.Context, c *gateCall, _ []llm.Message) string {
	why := a.levelAsks(c.name, c.input)
	if why == "" || c.answered {
		return ""
	}
	if !c.unreachable {
		approved, err := a.requestInteractivePermission(ctx, c.name, c.input)
		if err == nil && approved {
			c.answered, c.userApproved = true, true
			return ""
		}
		if err == nil {
			return fmt.Sprintf("%s denied by the user (%s); do not retry it. Go on without it and say in your answer what is left to do", c.name, why)
		}
	}
	return a.levelUnanswered(c.name, why)
}

// levelUnanswered refuses a call the level asks about when nobody can be asked.
func (a *Agent) levelUnanswered(name, why string) string {
	return fmt.Sprintf("%s was not run (%s): at this turn's access level (%s) the user has to approve it, and this run has no one to ask. Do without it and report what you would have run", name, why, a.opts.Access)
}

// asLevelQuestion makes a question about a call the level leaves to the person
// a risk question, whichever gate asks it: a rule's question about bash has the
// kind of the ordinary shell consent, which a client may answer by itself.
func (a *Agent) asLevelQuestion(req PermissionRequest, input json.RawMessage) PermissionRequest {
	if why := a.levelAsks(req.Tool, input); why != "" {
		req.Kind, req.Reason = permission.KindRisk, why
	}
	return req
}
