package agent

import (
	"fmt"
	"slices"
	"strings"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"

	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/playbooks"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/tools"

	"github.com/orchestra/orchestra/llm"
)

// P1 in audit ledger (Sprint 6).
func (a *Agent) buildToolDefs() []llm.ToolDef {
	a.toolDefsOnce.Do(func() {
		a.toolDefsCache = a.computeToolDefs()
	})
	return a.toolDefsCache
}

func (a *Agent) computeToolDefs() []llm.ToolDef {
	var base []llm.ToolDef
	if len(a.opts.CustomTools) > 0 {
		// CustomTools replaces the mode-derived base; ExtraTools / skills
		// are still appended below.
		base = append(base, a.opts.CustomTools...)
	} else {
		// Exec consent is static (--allow-exec, exec.allow) or per call: a
		// requester asks the user before each bash command, so bash is offered.
		// git.commit, git.push and the rest do not ask, and stay behind the
		// static consent.
		staticExec := a.opts.AllowExec || len(a.opts.ExecAllow) > 0
		caps := tools.Capabilities{
			// A preview turn in core refuses every command; offering bash
			// there only buys refusals until the breaker ends the turn.
			Exec:    (staticExec || a.opts.PermissionRequester != nil) && !a.tools.ExecRefusedByDryRunIn(a.runCtx),
			Web:     a.opts.AllowWeb || a.asksWeb(),
			Browser: a.opts.AllowBrowser,
		}
		hasSubtasks := a.opts.SubtaskRunner != nil
		hasQA := a.opts.QuestionAsker != nil
		switch {
		case a.opts.Mode != "":
			base = tools.ListToolsForMode(string(a.opts.Mode), caps, hasSubtasks, hasQA)
		case hasSubtasks:
			base = tools.ListToolsWithSubtasks(caps)
		default:
			base = tools.ListTools(caps)
		}
		// Under an access level exec.allow, a list of commands, unlocks none of
		// them either.
		if caps.Exec && (!staticExec || (a.opts.Access != "" && !a.opts.AllowExec)) {
			base = tools.StripRepoMutatingTools(base)
		}
	}
	if len(a.opts.ExtraTools) > 0 {
		extra := a.opts.ExtraTools
		// CustomTools is a list someone wrote for this agent, MCP included on
		// purpose; a built-in mode that only reads gets the read-only MCP tools.
		if len(a.opts.CustomTools) == 0 && !modeOffersWritingMCPTools(a.opts.Mode) {
			extra = withoutWritingMCPTools(extra)
		}
		base = append(base, extra...)
	}
	// task_result is how a CHILD reports back, and a main agent's task_result
	// is refused on purpose (see Options.IsChild). Modes that can run either
	// way — general above all — were advertising it to main runs too, and the
	// model does what the schema says: the first eval run of general mode
	// finished its work, called task_result, was refused, and had no way left
	// to end the turn. Offering a completion the runtime rejects is worse than
	// offering none.
	if !a.opts.IsChild {
		base = withoutTool(base, "task_result")
	}
	consent := a.opts.consent()
	base = slices.DeleteFunc(slices.Clone(base), func(d llm.ToolDef) bool { return consent.notForAChild(d.Function.Name) })
	// Every top-level mode can ask the user to become another (mode_switch.go).
	if a.offersModeSwitch() {
		base = append(base, tools.ToolModeSwitchFrom(string(a.currentMode())))
	}
	// A skill may change files, so a mode that only reads is not offered one.
	if a.opts.Mode != ModeOrchestra && !a.modeSpec().ReadOnly() && a.opts.SkillRunner != nil && len(a.opts.Skills) > 0 {
		names := make([]string, len(a.opts.Skills))
		for i, s := range a.opts.Skills {
			names[i] = s.Name
		}
		base = append(base, tools.ToolSkillInvoke(names))
	}
	if a.opts.Mode == ModePlan || strings.TrimSpace(a.opts.PlanPath) != "" {
		for i := range base {
			base[i].Function.Description = a.substitutePlanPath(base[i].Function.Description)
		}
	}
	// Fast profile: drop LSP / browser tools unless CustomTools already fixed the set.
	if strings.EqualFold(a.opts.Profile, ProfileFast) && len(a.opts.CustomTools) == 0 {
		base = filterFastProfileTools(base)
	}
	// Agency tools (send_message, agent_post, task_board) and the narrowed
	// subagent_type enum, when the runner reports the agency on.
	base = a.withAgencyTools(base)
	// Mode lists and ExtraTools can overlap (e.g. orchestra mode ships repo_map
	// and core's ExtraTools appends it again). Strict providers (Anthropic)
	// reject requests with duplicate tool names, so keep the first occurrence.
	base = dedupToolDefs(base)
	if a.opts.Mode == ModeOrchestra {
		base = tools.FilterOrchestraLeadTools(base)
		return base // already compacted by the Lead filter
	}
	// Parameter descriptions are NOT dropped for a small window, though the
	// argument for it was good: the prose is ~2.5 KB of the ~16 KB of schemas
	// build mode sends before the model has read anything, and the
	// type/enum/required beside it looked like it said the same thing.
	//
	// It does not. Measured over three rounds of a twelve-task suite against
	// a 9B model at a 25k window, dropping the descriptions took 24/36 to
	// 20/36, and the loss was not spread evenly: edit-in-large-file was the
	// one heavy task that passed every round, and it then failed every round,
	// each time with the model searching for text it had already replaced.
	// The guard against destructive whole-file writes fired 69 times in the
	// full-schema run and not once in the compact one — not because the model
	// had become careful, but because it no longer got as far as writing.
	//
	// tools.CompactSchemasForSmallContext is kept, and unused by the agent,
	// because the measurement is what makes this decision and a later model
	// or a tighter window could reverse it. Re-run the suite before wiring it
	// back in.
	return base
}

// dedupToolDefs removes tools with duplicate names, keeping first occurrences.
func dedupToolDefs(in []llm.ToolDef) []llm.ToolDef {
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, t := range in {
		if seen[t.Function.Name] {
			continue
		}
		seen[t.Function.Name] = true
		out = append(out, t)
	}
	return out
}

func filterFastProfileTools(in []llm.ToolDef) []llm.ToolDef {
	out := make([]llm.ToolDef, 0, len(in))
	for _, t := range in {
		name := t.Function.Name
		if strings.HasPrefix(name, "lsp.") || strings.HasPrefix(name, "browser.") {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (a *Agent) effectivePlanPath() string {
	if p := strings.TrimSpace(a.opts.PlanPath); p != "" {
		return plan.NormalizeRelPath(p)
	}
	return plan.NormalizeRelPath(".orchestra/plan.md")
}

func (a *Agent) substitutePlanPath(s string) string {
	return strings.ReplaceAll(s, "{{PLAN_PATH}}", a.effectivePlanPath())
}

// buildSystemPrompt assembles the system message handed to the LLM each
// step. The pipeline has five distinct stages  -  the first that fires
// becomes the *base*, the rest *append* on top:
//
//  1. BASE candidate: promptpkg.BuildSystemPromptForMode(Mode, PromptFamily)
//     -  the built-in prompt for the agent's mode.
//  2. BASE override: Options.SystemPromptOverride
//     -  when a custom agent declares a system_prompt in .orchestra.yml,
//     it REPLACES the mode default.
//  3. BASE override (highest precedence): .orchestra/system.txt in the
//     workspace root, loaded via promptpkg.LoadSystemOverride. If this
//     file exists it REPLACES whatever was selected above, including the
//     custom-agent prompt  -  file-system wins over config.
//  4. APPEND: the project document (ORCHESTRA.md or its fallback), then the
//     memory (the person's rules + .orchestra/memory/*.md +
//     ~/.orchestra/memory.md + optional session layer) via internal/memory.
//  5. APPEND: <available_tools> catalog from live tool defs (names + short desc).
//  6. APPEND: the <available_skills> block (when a SkillRunner is wired).
//
// M10 in architecture audit: this used to live as five ad-hoc if-checks
// inline in nextStep. The replace-vs-append asymmetry (1/2/3 replace,
// 4/5/6 append) was implicit and easy to mis-order on edit. Moving it to
// a method documents the contract and centralises the order so a new
// prompt source can be added in one place.
// systemPromptParts holds the system prompt split by origin so the context
// popover can show a per-category token breakdown. Concatenation order in
// buildSystemPrompt: base + memory + catalog + skills.
type systemPromptParts struct {
	base    string // mode prompt / override
	memory  string // the project document and the injected memory
	catalog string // live tool catalog block
	skills  string // <available_skills> advertisement
	agents  string // <available_agents> advertisement (agency on)

	// projectDoc is how many bytes of memory are instructions: the user's, the
	// project's and those of the folders the query names. The rest is notes,
	// lessons and playbooks.
	projectDoc int

	// lessonsDept is the department whose episodic lessons memory carries;
	// withLessons says the mode gets them at all. The department follows the
	// files the turn works on, which change mid-turn: see lessonsUpdate.
	lessonsDept string
	withLessons bool
}

// turnSystemPromptParts returns the current Run's system prompt, built on its
// first step and kept for the rest of it (DATA-2).
//
// It used to be rebuilt on every step, re-reading project and session memory
// and lessons. A memory_write mid-turn — the model's own, or the session
// auto-note after an explore — changed the system message, and a provider's
// prompt cache matches a prefix: every later step missed, re-paid the whole
// transcript and, on Anthropic, a cache write on top. What changes mid-turn
// reaches the model some other way: what it wrote is in its history, and a
// change of department brings that department's lessons in the volatile
// tail after the history (lessonsUpdate).
func (a *Agent) turnSystemPromptParts() systemPromptParts {
	if a.turnPrompt == nil {
		p := a.buildSystemPromptParts()
		a.turnPrompt = &p
	}
	return *a.turnPrompt
}

// lessonsUpdate returns the lessons of the department the turn's files now
// point at, when that is not the department the system prompt was built with.
func (a *Agent) lessonsUpdate() string {
	p := a.turnSystemPromptParts()
	if !p.withLessons {
		return ""
	}
	dept := lessons.InferDeptFromFiles(a.working.ActiveFiles())
	if dept == p.lessonsDept {
		return ""
	}
	return lessons.FormatInject(a.tools.WorkspaceRoot(), dept)
}

// carriesMemory reports whether the agent's request opens with the project
// document and the memory. A worker needs only its WorkOrder: it gets the
// document with the first file it reads.
func (a *Agent) carriesMemory() bool {
	return !a.opts.SkipMemoryInject && a.opts.Mode != ModeWorker
}

// injectedMemory is the turn's memory and project document, read once: what is
// recorded as given (beginTurn) is what the prompt has.
func (a *Agent) injectedMemory() memory.Injected {
	if a.turnMemory == nil {
		cfg := a.opts.Memory
		cfg.Normalize()
		if a.opts.Mode == ModeOrchestra {
			cfg.Lead = true
			cfg.InjectKB = min(cfg.InjectKB, 2) // the rest via memory_read
		}
		in := memory.NewStore(a.tools.WorkspaceRoot(), a.opts.SessionID, cfg).Inject(cfg.InjectBytes())
		a.turnMemory = &in
	}
	return *a.turnMemory
}

func (a *Agent) buildSystemPromptParts() systemPromptParts {
	var p systemPromptParts
	// 1+2+3: base  -  first non-empty replacement wins (.orchestra/system.txt
	// > Options.SystemPromptOverride > mode default).
	p.base = promptpkg.BuildSystemPromptForMode(string(a.opts.Mode), a.opts.PromptFamily)
	if a.opts.SystemPromptOverride != "" {
		p.base = a.opts.SystemPromptOverride
	}
	// A per-mode file (.orchestra/system.<mode>.txt) overrides any mode.
	// The blanket .orchestra/system.txt does not reach child-only modes:
	// worker/verifier/product/documentation prompts carry the contract their
	// parent depends on (WorkOrder input, task_result output, scoped writes),
	// and an override written for build mode used to replace it silently.
	root := a.tools.WorkspaceRoot()
	if fs := promptpkg.LoadModeSystemOverride(root, string(a.opts.Mode)); fs != "" {
		p.base = fs
	} else if !IsChildOnlyMode(a.opts.Mode) {
		if fs := promptpkg.LoadSystemOverride(root); fs != "" {
			p.base = fs
		}
	}
	// Spotlighting (SEC-8): what <untrusted> means, for an agent that can
	// be handed some.
	if a.readsUntrusted() {
		p.base += "\n\n" + untrustedNotice
	}
	// 4: project memory (tiered, config-driven).
	if a.carriesMemory() {
		injected := a.injectedMemory()
		p.memory, p.projectDoc = injected.Block, injected.InstructionBytes
		// The document first: it changes less often than the notes, and a
		// provider's cache matches a prefix.
		if doc := injected.ProjectDoc; doc != "" {
			if p.memory != "" {
				doc += "\n\n"
			}
			p.memory = doc + p.memory
			p.projectDoc += len(doc)
		}
		a.opts.AgentLogger.LogMemoryInject(injected.Detail)
	}
	// 4a-pre: rules of the directories this turn's query points at. In the
	// system prompt rather than the step-1 user prompt (where ckgContext goes)
	// because these are rules for the whole turn, not context for one step.
	if !a.opts.SkipMemoryInject && a.queryInstructions != "" {
		before := len(p.memory)
		if p.memory != "" {
			p.memory += "\n\n"
		}
		p.memory += a.queryInstructions
		p.projectDoc += len(p.memory) - before
	}
	// 4a: top-level single-agent modes replay their own episodic lessons.
	// Without this the loop is half-built: recordTurnLesson writes what went
	// wrong and nobody ever reads it back, so build mode repeats the same
	// StaleContent or diagnostic every session. Workers and other child-only
	// modes are handed dept lessons by their spawner instead, and Orchestra
	// Lead gets the cross-dept catalog below.
	if !IsChildOnlyMode(a.opts.Mode) && a.opts.Mode != ModeOrchestra && !a.opts.SkipMemoryInject {
		dept := lessons.InferDeptFromFiles(a.working.ActiveFiles())
		p.withLessons, p.lessonsDept = true, dept
		if s := lessons.FormatInject(a.tools.WorkspaceRoot(), dept); s != "" {
			if p.memory != "" {
				p.memory += "\n\n" + s
			} else {
				p.memory = s
			}
		}
	}
	// 4b: Lead learning stack — capped so lessons+playbooks stay ≤ ~2000 tokens.
	// Dept Leads / workers get dept-scoped inject at spawn, not the full catalog.
	if a.opts.Mode == ModeOrchestra {
		root := a.tools.WorkspaceRoot()
		var extra strings.Builder
		if s := lessons.FormatLeadInject(root); s != "" {
			extra.WriteString(s)
		}
		if s := playbooks.FormatLeadPlaybooksInject(root, ""); s != "" {
			if extra.Len() > 0 {
				extra.WriteString("\n\n")
			}
			extra.WriteString(s)
		}
		if extra.Len() > 0 {
			clipped := clipLeadLearning(extra.String(), leadLearningMaxBytes)
			if p.memory != "" {
				p.memory += "\n\n" + clipped
			} else {
				p.memory = clipped
			}
		}
	}
	// 5: live tool catalog — a plain-text restatement of tools[] for models
	// that under-use the schema. It is not free: for build mode the block is
	// ~5 KB, 2.5× the base prompt itself, on top of ~32 KB of schemas already
	// on the wire. Families with reliable tool-calling (Anthropic, GPT, Gemini,
	// Kimi) get the schemas only; local/unknown models keep the catalog.
	// Orchestra Lead is excluded regardless — its 14-tool schema is small and
	// its prompt already enumerates the delegation surface.
	if a.opts.Mode != ModeOrchestra && needsToolCatalog(a.opts.PromptFamily) {
		p.catalog = agenthistory.FormatToolsCatalog(a.buildToolDefs())
	}
	// 6: skills advertisement.
	if a.opts.Mode != ModeOrchestra {
		p.skills = a.skillsAdvertisement()
	}
	// 7: who this agent is in the agency and whom it can reach.
	p.agents = a.agencyAdvertisement()
	return p
}

// turnSystemPrompt is buildSystemPrompt built once per Run: what each step
// sends (see turnSystemPromptParts).
func (a *Agent) turnSystemPrompt() string {
	return a.assembleSystemPrompt(a.turnSystemPromptParts())
}

func (a *Agent) assembleSystemPrompt(p systemPromptParts) string {
	prompt := p.base
	if p.memory != "" {
		prompt += "\n\n" + p.memory
	}
	prompt += p.catalog
	prompt += p.skills
	prompt += p.agents
	// Always substitute: architecture.txt carries {{PLAN_PATH}} too, and mode
	// architecture with no explicit PlanPath used to ship the raw placeholder
	// to the model while its reminder showed the resolved path.
	// effectivePlanPath falls back to .orchestra/plan.md, so this is safe for
	// prompts that never mention the placeholder.
	prompt = a.substitutePlanPath(prompt)
	return prompt
}

// skillsAdvertisement returns a system-prompt block describing the
// skills available to the model. Empty when no skills are configured
// or no SkillRunner is wired.
func (a *Agent) skillsAdvertisement() string {
	if a.opts.SkillRunner == nil || len(a.opts.Skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n<available_skills>\n")
	b.WriteString("You can invoke a skill via the skill_invoke tool when a subtask matches one. Pass {skill: <name>, task: <description>}; the result is returned synchronously.\n")
	for _, s := range a.opts.Skills {
		fmt.Fprintf(&b, "- %s  -  %s\n", s.Name, s.Description)
	}
	b.WriteString("</available_skills>")
	return b.String()
}

// leadLearningMaxBytes caps <dept_lessons_all> + <dept_playbooks> (~2000 tokens at 4 B/tok).
const leadLearningMaxBytes = 8000

func clipLeadLearning(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := s[:maxBytes]
	if i := strings.LastIndex(cut, "\n"); i > maxBytes/2 {
		cut = cut[:i]
	}
	return cut + "\n...(truncated; use memory_read layer=lessons)"
}

// familiesWithReliableToolCalling do not need the <available_tools> restatement
// of the tool schemas: they call tools from tools[] dependably.
var familiesWithReliableToolCalling = map[string]bool{
	"anthropic": true,
	"gpt":       true,
	"gemini":    true,
	"kimi":      true,
}

// needsToolCatalog reports whether the model family needs the plain-text tool
// catalog in the system prompt. Unknown/empty family keeps it: an unrecognised
// model is more likely to be a local one that ignores tools[] than a frontier
// model, and a redundant catalog costs tokens while a missing one costs the run.
func needsToolCatalog(family string) bool {
	return !familiesWithReliableToolCalling[promptpkg.NormalizePromptFamily(family)]
}

// withoutTool drops one tool from a schema by name, preserving order.
func withoutTool(defs []llm.ToolDef, name string) []llm.ToolDef {
	out := defs[:0:0]
	for _, def := range defs {
		if def.Function.Name == name {
			continue
		}
		out = append(out, def)
	}
	return out
}
