package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	if a.opts.Access == "" || !(wouldRun(name) || a.offersTool(name)) {
		return "" // a name nothing answers to is not worth a question
	}
	if !a.opts.Access.Acts() && name == "memory_write" && notesForEveryProject(input) {
		return "memory_write: the note goes into the prompts of all your projects"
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

// notesForEveryProject: the note goes to the user's global memory. Every later
// prompt carries it, so at AccessAsk it waits for the person as an edit does.
func notesForEveryProject(input json.RawMessage) bool {
	var in struct {
		Scope string `json:"scope"`
	}
	_ = json.Unmarshal(input, &in)
	return strings.EqualFold(strings.TrimSpace(in.Scope), "global")
}

// callRisk is execpolicy's judgement of a call: of a command, and of the tools
// that do what a command could.
func callRisk(name string, input json.RawMessage) (execpolicy.Risk, string) {
	spec, builtin := toolspec.Lookup(name)
	if !builtin && strings.HasPrefix(name, "mcp:") {
		return execpolicy.RiskNone, "" // it has a question of its own
	}
	switch spec.Risk {
	case toolspec.RiskNone, toolspec.RiskOwnConsent:
		return execpolicy.RiskNone, ""
	case toolspec.RiskSends:
		return execpolicy.RiskSend, name + ": sends data outside"
	case toolspec.RiskNetwork:
		return execpolicy.RiskChange, name + ": uses the network"
	case toolspec.RiskByCall:
		if name == "bash" {
			cmd, args := execCommandFromInput(input)
			return execpolicy.RiskIn(execshell.Default(), cmd, args)
		}
		if args := gitToolArgs(name, input); args != nil {
			return execpolicy.RiskIn(execshell.Default(), "git", args)
		}
	}
	return execpolicy.RiskChange, name + ": what it may do is not known"
}

// gitToolArgs is what a git tool hands to git, as far as its risk depends on
// it; nil for a tool it does not know.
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
		return []string{"branch"}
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
	case "git.worktree.add":
		// -B with or without a branch named: the default one may exist too, left
		// by a worktree of that name.
		return []string{"worktree", "add", "-B"}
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
