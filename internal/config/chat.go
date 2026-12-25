package config

import (
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// The config of one chat that has a model of its own.
//
// Its llm: is the chat's, so whatever is worked out from llm: -- the window,
// the prompt's budget, the prices, the client -- is worked out for the chat's
// model. A model that the config names somewhere else (agents, tiers, roles,
// skills, the fast one) is still the project's to say: Project gives the config
// to look it up in.

// ForChat is a copy of c for a chat to put its own model into. The limits that
// were found for the project's model are in it only when the chat has the same
// one. It is neither published nor saved.
func (c *ProjectConfig) ForChat(sameModel bool) *ProjectConfig {
	out := c.Clone()
	out.project, out.own = c.Project(), nil
	if sameModel {
		return out
	}
	if s := c.limited; s != nil {
		s.restore(&out.LLM)
	}
	out.limited = nil
	return out
}

// Project is the project's own config: c itself unless c is a chat's.
func (c *ProjectConfig) Project() *ProjectConfig {
	if c == nil || c.project == nil {
		return c
	}
	return c.project
}

// statedLimits is what the files said where the limits of a model were put.
type statedLimits struct {
	model string

	numCtx    any // nil: nothing
	maxTokens int
	preset    int64

	window, clamped int // what stands there instead
}

// ApplyLimits puts the window of llm's model into llm, as
// llm.ApplyDiscoveredLimits does, and remembers what stood there: a limit of
// this model says nothing of another one.
func (c *ProjectConfig) ApplyLimits(lim llmpkg.ModelLimits) (changed bool) {
	was := &statedLimits{
		model:     strings.TrimSpace(c.LLM.Model),
		numCtx:    c.LLM.ExtraBody["num_ctx"],
		maxTokens: c.LLM.MaxTokens,
		preset:    c.LLM.ModelPresets[strings.TrimSpace(c.LLM.Model)].NumCtx,
	}
	if c.limited != nil { // applied before, from the catalogue or for the model before this one
		before := LLMConfig{Model: c.LLM.Model, MaxTokens: c.LLM.MaxTokens, ExtraBody: map[string]any{"num_ctx": was.numCtx},
			ModelPresets: map[string]llmpkg.ModelPreset{was.model: {NumCtx: was.preset}}}
		c.limited.restore(&before)
		was.numCtx, was.maxTokens, was.preset = before.ExtraBody["num_ctx"], before.MaxTokens, before.ModelPresets[was.model].NumCtx
	}
	changed = llmpkg.ApplyDiscoveredLimits(&c.LLM, lim)
	was.window, was.clamped = lim.ContextTokens, c.LLM.MaxTokens
	if n, ok := c.LLM.ExtraBody["num_ctx"].(int); ok {
		was.window = n
	}
	c.limited = was
	return changed
}

// restore undoes in l what ApplyLimits did, except where somebody has said
// something else since. l's maps are its own.
func (s *statedLimits) restore(l *LLMConfig) {
	if n, ok := l.ExtraBody["num_ctx"].(int); ok && n == s.window {
		if l.ExtraBody["num_ctx"] = s.numCtx; s.numCtx == nil {
			delete(l.ExtraBody, "num_ctx")
		}
	}
	if l.MaxTokens == s.clamped {
		l.MaxTokens = s.maxTokens
	}
	if p, ok := l.ModelPresets[s.model]; ok && p.NumCtx == int64(s.window) {
		if p.NumCtx = s.preset; p == (llmpkg.ModelPreset{}) {
			delete(l.ModelPresets, s.model)
		} else {
			l.ModelPresets[s.model] = p
		}
	}
}
