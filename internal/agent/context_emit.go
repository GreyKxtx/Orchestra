package agent

import (
	"encoding/json"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/digest"
	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
)

// ctxCategory is one row of the context-usage breakdown shown in client
// popovers (VS Code context ring, TUI ctx bar). Tokens are estimates derived
// from byte sizes with the same bytes-per-token factor as the total.
type ctxCategory struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Tokens int    `json:"tokens"`
}

// contextBreakdownFixed returns the per-category sizes of everything that is
// constant for the agent's lifetime: system prompt, project instructions,
// memory, tool definitions (catalog block + JSON schemas) and the skills block.
func (a *Agent) contextBreakdownFixed() []ctxCategory {
	a.ctxBreakdownOnce.Do(func() {
		bpt := a.bytesPerToken()
		if bpt <= 0 {
			bpt = DefaultBytesPerContextToken
		}
		parts := a.turnSystemPromptParts()
		toolBytes := len(parts.catalog)
		if b, err := json.Marshal(a.buildToolDefs()); err == nil {
			toolBytes += len(b)
		}
		cats := []ctxCategory{
			{Key: "system", Label: "System prompt", Tokens: len(parts.base) / bpt},
			{Key: "tools", Label: "Tool definitions", Tokens: toolBytes / bpt},
		}
		if parts.projectDoc > 0 {
			cats = append(cats, ctxCategory{Key: "project_doc", Label: "Project instructions", Tokens: parts.projectDoc / bpt})
		}
		if notes := len(parts.memory) - parts.projectDoc; notes > 0 {
			cats = append(cats, ctxCategory{Key: "memory", Label: "Memory", Tokens: notes / bpt})
		}
		if len(parts.skills) > 0 {
			cats = append(cats, ctxCategory{Key: "skills", Label: "Skills", Tokens: len(parts.skills) / bpt})
		}
		if len(parts.agents) > 0 {
			cats = append(cats, ctxCategory{Key: "agents", Label: "Agents", Tokens: len(parts.agents) / bpt})
		}
		a.ctxBreakdownFixed = cats
	})
	return a.ctxBreakdownFixed
}

// The parts of the history. ctxMessages is what remains: the talk itself, the
// agent's notes to the model, and tools that belong to no other part.
const (
	ctxFiles    = "files"
	ctxCommands = "commands"
	ctxWeb      = "web"
	ctxSummary  = "summary"
	ctxMessages = "messages"
)

// historyParts is the order and the names the parts are shown in.
var historyParts = []ctxCategory{
	{Key: ctxFiles, Label: "Files"},
	{Key: ctxCommands, Label: "Commands"},
	{Key: ctxWeb, Label: "Web"},
	{Key: ctxSummary, Label: "Summary"},
	{Key: ctxMessages, Label: "Messages"},
}

// fileTools read, search or change the project's files.
var fileTools = map[string]bool{
	"ls": true, "read": true, "glob": true, "write": true, "edit": true,
	"fs.delete": true, "fs.rename": true, "ast_rename": true, "diff.preview": true,
	"grep": true, "symbols": true, "explore": true, "repo_map": true,
	"project_check": true, "semantic_search": true,
	"lsp.definition": true, "lsp.references": true, "lsp.hover": true,
	"lsp.diagnostics": true, "lsp.rename": true,
}

// toolPart is the part a tool's calls and results are counted in.
func toolPart(name string) string {
	name = digest.NormalizeToolName(name)
	if fileTools[name] {
		return ctxFiles
	}
	spec, _ := toolspec.Lookup(name)
	switch {
	case spec.Group == toolspec.GroupWeb, spec.Group == toolspec.GroupBrowser:
		return ctxWeb
	case spec.Group == toolspec.GroupExec, spec.Group == toolspec.GroupRepoMutating,
		strings.HasPrefix(name, "git."):
		return ctxCommands
	}
	return ctxMessages
}

// screenshotNote opens the user message that carries a browser.screenshot: no
// provider takes an image in a tool's result.
const screenshotNote = "Screenshot returned by browser.screenshot:"

// historyPartBytes splits historyBytes(history) by what the bytes are; the
// parts add up to it exactly.
func historyPartBytes(history []llm.Message) map[string]int {
	parts := map[string]int{}
	// Ids are read in order: a provider may use one again in a later step.
	calls := map[string]string{}
	for _, m := range history {
		size := agenthistory.EstimateMessageSize(m)
		for _, tc := range m.ToolCalls {
			part := toolPart(tc.Function.Name)
			calls[tc.ID] = part
			call := agenthistory.EstimateMessageSize(llm.Message{ToolCalls: []llm.ToolCall{tc}})
			parts[part] += call
			size -= call
		}
		part := ctxMessages
		switch {
		case m.Role == llm.RoleTool && calls[m.ToolCallID] != "":
			part = calls[m.ToolCallID]
		case m.Role == llm.RoleUser && (strings.HasPrefix(m.Content, checkpointHeader) ||
			strings.HasPrefix(m.Content, agenthistory.GapMarkerPrefix)):
			part = ctxSummary
		case m.Role == llm.RoleUser && len(m.Parts) > 0 && m.Parts[0].Text == screenshotNote:
			part = ctxWeb
		}
		parts[part] += size
	}
	return parts
}

// contextBreakdown appends the parts of the live history to the fixed
// categories. A part that is not there has no row; the messages always do, for
// a client gives them what the real prompt holds beyond the estimate.
func (a *Agent) contextBreakdown(history []llm.Message) []ctxCategory {
	bpt := a.bytesPerToken()
	if bpt <= 0 {
		bpt = DefaultBytesPerContextToken
	}
	fixed := a.contextBreakdownFixed()
	out := make([]ctxCategory, 0, len(fixed)+len(historyParts))
	out = append(out, fixed...)
	bytes := historyPartBytes(history)
	for _, part := range historyParts {
		if bytes[part.Key] > 0 || part.Key == ctxMessages {
			part.Tokens = bytes[part.Key] / bpt
			out = append(out, part)
		}
	}
	return out
}

func (a *Agent) emitPromptContextEstimate(step int, history []llm.Message) {
	if a.opts.OnEvent == nil {
		return
	}
	breakdown := a.contextBreakdown(history)
	est := estimatePromptTokensWithFactor(history, a.opts.MaxPromptBytes, a.bytesPerToken())
	// The category sum is a lower bound on the real prompt; keep the total
	// consistent with the breakdown so the bar never overflows its segments.
	sum := 0
	for _, c := range breakdown {
		sum += c.Tokens
	}
	if sum > est {
		est = sum
	}
	// Prefer last real usage as a floor — history only grows within a turn,
	// and a fresh Agent after reopen has lastPromptTokens=0 until usage returns.
	if a.lastPromptTokens > est {
		est = a.lastPromptTokens
	}
	if est <= 0 {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"prompt_tokens":  est,
		"source":         "estimate",
		"breakdown":      breakdown,
		"context_tokens": a.opts.ModelContextTokens,
	})
	a.opts.OnEvent(AgentEvent{Step: step, Stream: llm.StreamEvent{
		Kind:    llm.StreamEventContextEstimate,
		Content: string(payload),
	}})
}
