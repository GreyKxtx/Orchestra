package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/guard"
	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/roles"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/patches"
)

// The tool list a mode offers is its boundary. It used to be advice only:
// the dispatcher ran any registered tool by name, so an explore child could
// call write and a plan-mode turn could stage production edits the moment the
// model named a tool it had not been given.

// offersTool reports whether name is in this agent's tool list for the step.
func (a *Agent) offersTool(name string) bool {
	for _, d := range a.buildToolDefs() {
		if d.Function.Name == name {
			return true
		}
	}
	return false
}

// offeredToolRefusal refuses a call to anything that would run and that this
// agent was not given: a tool, or an entry the runner keeps for the runtime. A
// name that is neither is left to tools.Call, whose "unknown tool" answer lists
// what exists.
func (a *Agent) offeredToolRefusal(name string) error {
	if name == "task_result" || (name == "mode_switch" && a.opts.modeSwitchesSpent) {
		// Its handler answers the not-offered case with a direction of its
		// own (finish with a final answer).
		return nil
	}
	// Without consent the consent gates answer, and say how to grant it (bash
	// may still ask the user); the tool list is checked once consent exists.
	// A rule or the user's yes does not give a mode a tool it lacks: here for
	// bash, which is not asked about then, in gateWebConsent for the web.
	if isWebTool(name) && !a.opts.AllowWeb && !a.asksWeb() {
		return nil
	}
	if name == "bash" && !a.opts.AllowExec && a.modeHasTool(name) &&
		(a.opts.Access == "" || a.opts.PermissionRequester == nil) {
		return nil
	}
	// What bash started in the background may be read and stopped.
	if name != "bash" && isBashTool(name) && a.modeHasTool("bash") && (a.opts.AllowExec || a.opts.consent().mayCome("bash")) {
		return nil
	}
	if !wouldRun(name) || a.offersTool(name) {
		return nil
	}
	return a.notOffered(name)
}

// wouldRun reports whether something answers to name, a tool or not.
func wouldRun(name string) bool {
	return tools.Dispatches(name) || tools.IsRegisteredTool(name) || IsAgencyTool(name) || isAgentInProcessTool(name) ||
		strings.HasPrefix(name, "mcp:") || strings.HasPrefix(name, "browser.")
}

func (a *Agent) notOffered(name string) error {
	if a.opts.consent().notForAChild(name) {
		return fmt.Errorf("%s is not a subagent's to call: it sends data outside. Go on without it and say in your answer what is left to send", name)
	}
	if slices.Contains(a.opts.WithheldTools, name) {
		return fmt.Errorf("%s was left off your tool list: %s, and this run does not have it. Go on without it and tell the user", name, a.opts.consent().Missing([]string{name}))
	}
	if a.listsTool(name) {
		// A preview leaves it out for the turn, not the mode for good.
		if err := a.tools.RepoToolRefusal(a.runCtx, name, nil); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s is not available in %s mode — it is not in your tool list; use one of the tools you were given", name, a.modeLabel())
}

// modeHasTool reports whether the agent would be offered name with every
// consent given. A list written for this agent is all it has, with what was
// withheld from it.
func (a *Agent) modeHasTool(name string) bool {
	if a.offersTool(name) || slices.Contains(a.opts.WithheldTools, name) {
		return true
	}
	if len(a.opts.CustomTools) > 0 {
		return false
	}
	all := tools.Capabilities{Exec: true, Web: true, Browser: true}
	for _, d := range tools.ListToolsForMode(string(a.currentMode()), all, true, true) {
		if d.Function.Name == name {
			return true
		}
	}
	return false
}

// listsTool reports whether the mode, or the list written for this agent, has
// name, offered in this turn or not.
func (a *Agent) listsTool(name string) bool {
	return a.modeHasTool(name) ||
		slices.ContainsFunc(a.opts.CustomTools, func(d llm.ToolDef) bool { return d.Function.Name == name })
}

func (a *Agent) modeLabel() string {
	if a.opts.Mode == "" {
		return string(ModeBuild)
	}
	return string(a.opts.Mode)
}

// leadWritablePath is the write scope of the planning modes (plan,
// orchestra, architecture), shared by write/edit and final.patches.
func (a *Agent) leadWritablePath(path string) bool {
	switch a.modeSpec().Write {
	case roles.WriteOrchestraLead:
		// Plans, playbook overlays, and the contract artifact the
		// orchestrator owns (NFR.md).
		return plan.IsOrchestraLeadWritablePath(path, a.effectivePlanPath()) ||
			contract.OwnedBy(path, contract.OwnerOrchestrator)
	case roles.WriteDeptLead:
		// Dept Lead surface (spec §6.1): plans + L2 playbook + specs, and
		// the contract artifacts its department owns (spec §5.3): without
		// them no role could write the contract at all (ORC-5).
		return !a.leadsTo(path, plan.IsConventionsPath) &&
			(plan.IsDeptLeadWritablePath(path, a.effectivePlanPath()) ||
				contract.OwnedBy(path, deptType(a.opts.Dept)))
	default:
		return plan.IsWritablePath(path, a.effectivePlanPath())
	}
}

// finalPatchApproval asks of a final patch what write and edit ask of a lead's
// playbooks: the user's word in decisions.md for what goes beyond them.
func (a *Agent) finalPatchApproval(p patches.Patch) error {
	name, input := "edit", map[string]string{"path": p.Path}
	switch p.Type {
	case patches.TypeFileWriteAtomic:
		name, input["content"] = "write", p.Content
	case patches.TypeFileUnifiedDiff:
		var added []string
		for line := range strings.Lines(p.Diff) {
			if text, ok := strings.CutPrefix(line, "+"); ok && !strings.HasPrefix(line, "+++ ") {
				added = append(added, strings.TrimRight(text, "\r\n"))
			}
		}
		input["new_string"] = strings.Join(added, "\n")
	default:
		input["new_string"] = p.Replace
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	if err := a.checkDeptPlaybookNarrowing(raw); err != nil {
		return err
	}
	return a.checkLocalPlaybookOverlayGate(name, raw)
}

// finalPatchRefusal applies to a final.patches entry the rules a write to the
// same path would meet. The final answer used to be a way around all of them:
// a worker scoped to a.go returned a patch for another file, an explore or
// scout child with no write tool at all returned one, and both were staged
// and flushed with the turn.
func (a *Agent) finalPatchRefusal(path string) error {
	if !a.offersTool("write") && !a.offersTool("edit") {
		return fmt.Errorf("%s mode does not change files; report what should change in your answer instead of returning patches", a.modeLabel())
	}
	if err := a.runtimeOwnedRefusal(path, plan.IsRuntimeOwnedPath); err != nil {
		return err
	}
	spec := a.modeSpec()
	switch spec.Write {
	case roles.WritePlan, roles.WriteOrchestraLead, roles.WriteDeptLead:
		if !a.leadWritablePath(path) {
			return fmt.Errorf("%s mode: %s is outside the files this mode may write", a.modeLabel(), path)
		}
	case roles.WriteNone:
		return fmt.Errorf("%s mode is read-only", a.modeLabel())
	}
	input, _ := json.Marshal(map[string]string{"path": path})
	for _, check := range []func(string, json.RawMessage) error{
		a.checkWorkerEditScope, a.checkProductEditScope, a.checkDocsEditScope,
	} {
		if err := check("write", input); err != nil {
			return err
		}
	}
	return nil
}

// finalPatchRuleRefusal applies the permission rules for write and edit to a
// final.patches entry. A rule that asks asks per call, which the final answer
// is not: the change has to come as one.
func (a *Agent) finalPatchRuleRefusal(p patches.Patch) error {
	tool := "edit"
	if p.Type == patches.TypeFileWriteAtomic {
		tool = "write"
	}
	input, _ := json.Marshal(map[string]string{"path": p.Path})
	act, _ := guard.Decide(a.tools.WorkspaceRoot(), a.opts.PermissionRules, tool, input)
	switch act {
	case "deny":
		return fmt.Errorf("%s: the permission rules deny %s on this file", p.Path, tool)
	case "ask":
		return fmt.Errorf("%s: the permission rules ask the user before %s on this file. Call the %s tool for it", p.Path, tool, tool)
	}
	return nil
}

// readOnlyChildren reports whether this agent promised the user not to change
// files — plan, architecture and ask at the top level — so what it delegates
// must not change them either. A Dept Lead (architecture as a child) hands out
// WorkOrders by design; its reach is governed by agency.flows instead.
func (a *Agent) readOnlyChildren() bool {
	return !a.opts.IsChild && a.modeSpec().ReadOnlyChildren
}

// ReadOnlyRole reports whether a child of this role leaves files alone.
func ReadOnlyRole(role string) bool {
	spec, ok := roles.Lookup(role)
	return ok && spec.ReadOnly()
}
