package agent

import (
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/guard"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

// Consent is where a call the run has no consent for may still get one.
type Consent struct {
	Asks      bool                    // there is a user to ask about bash
	ExecAllow []string                // commands that need no asking
	Rules     []config.PermissionRule // allow rules, for bash and the web tools
}

func (o Options) consent() Consent {
	return Consent{Asks: o.PermissionRequester != nil, ExecAllow: o.ExecAllow, Rules: o.PermissionRules}
}

// ListedTools resolves the list a skill or an agents: entry was written with.
// A tool stays when the run has its consent (caps), or when a call of it can
// still get one, as in a build turn. The rest is withheld: given to
// Options.WithheldTools, it lets a refusal say which consent is missing.
func ListedTools(names []string, caps tools.Capabilities, c Consent) (defs []llm.ToolDef, withheld []string, err error) {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if caps.Allows(name) || c.mayCome(name) {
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
// rules, and a web call to the rules.
func (c Consent) mayCome(name string) bool {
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

// MissingConsent says of each tool which consent it lacks.
func MissingConsent(names []string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s needs %s", name, consentFor(name))
	}
	return strings.Join(parts, "; ")
}

func consentFor(name string) string {
	spec, _ := toolspec.Lookup(name)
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
