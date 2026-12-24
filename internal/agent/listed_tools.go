package agent

import (
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/guard"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

// Consent is where a call the run has no consent for may still get one. At an
// access level that is the user alone.
type Consent struct {
	Access    permission.Access
	Asks      bool                    // there is a user to ask about bash
	ExecAllow []string                // commands that need no asking
	Rules     []config.PermissionRule // allow rules, for bash and the web tools
	Child     bool                    // a subagent, a skill or a stage
}

func (o Options) consent() Consent {
	return Consent{Access: o.Access, Asks: o.PermissionRequester != nil, ExecAllow: o.ExecAllow, Rules: o.PermissionRules, Child: o.IsChild}
}

// notForAChild: at an access level git.push and gh.pr.create stay with the
// agent the person talks to. A child's bash can still do the same, and is
// asked about it.
func (c Consent) notForAChild(name string) bool {
	spec, _ := toolspec.Lookup(name)
	return c.Child && c.Access != "" && spec.Risk == toolspec.RiskSends
}

// ListedTools resolves the list a skill or an agents: entry was written with.
// A tool stays when the run has its consent (caps), or when a call of it can
// still get one, as in a build turn. The rest is withheld: given to
// Options.WithheldTools, it lets a refusal say which consent is missing.
func ListedTools(names []string, caps tools.Capabilities, c Consent) (defs []llm.ToolDef, withheld []string, err error) {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if !c.notForAChild(name) && (caps.Allows(name) || c.mayCome(name)) {
			kept = append(kept, name)
		} else {
			withheld = append(withheld, name)
		}
	}
	defs, err = tools.ResolveToolNamesWithPolicy(kept, tools.Capabilities{Exec: true, Web: true, Browser: true})
	return defs, withheld, err
}

// mayCome reports whether a call of a tool the run has no consent for may still
// be let through: every bash command is put to the user, the allowlist or the
// rules, and a web call to the rules. At an access level the user is asked about
// all but the git tools that write, which wait for a level that acts.
func (c Consent) mayCome(name string) bool {
	if c.Access != "" {
		spec, _ := toolspec.Lookup(name)
		return c.Asks && (spec.Group == toolspec.GroupExec || spec.Group == toolspec.GroupWeb)
	}
	switch {
	case isBashTool(name):
		return c.Asks || len(c.ExecAllow) > 0 || guard.HasAllowRule(c.Rules, "bash")
	case isWebTool(name):
		return guard.HasAllowRule(c.Rules, name)
	}
	return false
}

func isBashTool(name string) bool {
	return name == "bash" || name == "bash.output" || name == "bash.kill"
}

// Missing says of each tool which consent it lacks.
func (c Consent) Missing(names []string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s needs %s", name, c.neededFor(name))
	}
	return strings.Join(parts, "; ")
}

func (c Consent) neededFor(name string) string {
	if c.notForAChild(name) {
		return "the turn's own agent: a skill or a subagent does not send anything outside with it"
	}
	spec, _ := toolspec.Lookup(name)
	if c.Access != "" && spec.Consent() != toolspec.GroupBrowser {
		if spec.Group == toolspec.GroupRepoMutating {
			return fmt.Sprintf("a turn that acts by itself, which this access level (%s) does not", c.Access)
		}
		return fmt.Sprintf("the user's yes at this turn's access level (%s), and there is no one to ask", c.Access)
	}
	switch spec.Consent() {
	case toolspec.GroupExec:
		return "consent to run commands (--allow-exec, or exec.confirm: false)"
	case toolspec.GroupWeb:
		return "consent to use the web (--allow-web, or web.confirm: false)"
	case toolspec.GroupBrowser:
		return "consent to use the browser (--allow-browser)"
	}
	return "the user's consent"
}
