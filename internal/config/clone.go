package config

import "maps"

// Clone is a copy that can be changed and saved while others read c: the
// running core publishes its config to the turns and never writes into a
// published one (internal/core, configEdit).
//
// Every map and slice the settings RPCs write through is copied, and what
// MoveKeysToEnvFile and Save keep on the config with them. The rest — the
// parsed routing table, hooks, permission rules, token sources — is only ever
// replaced whole, so both copies may point at it.
func (c *ProjectConfig) Clone() *ProjectConfig {
	if c == nil {
		return nil
	}
	out := *c
	out.ExcludeDirs = append([]string(nil), c.ExcludeDirs...)
	out.LLM = cloneLLM(c.LLM)
	if c.Providers != nil {
		out.Providers = make(map[string]LLMConfig, len(c.Providers))
		for name, p := range c.Providers {
			out.Providers[name] = cloneLLM(p)
		}
	}
	out.Agents = append([]AgentDefinition(nil), c.Agents...)
	out.MCP.Servers = append([]MCPServerConfig(nil), c.MCP.Servers...)
	out.Orchestra.Tiers = append([]OrchestraTier(nil), c.Orchestra.Tiers...)
	out.Architecture.Layers = append([]string(nil), c.Architecture.Layers...)
	out.Architecture.Deny = append([]BoundaryRule(nil), c.Architecture.Deny...)
	out.envRefs = maps.Clone(c.envRefs)
	out.ownEndpoint, out.extraHeld = maps.Clone(c.ownEndpoint), maps.Clone(c.extraHeld)
	return &out
}

// cloneLLM copies the two maps llm.ApplyDiscoveredLimits writes a model's
// window into.
func cloneLLM(c LLMConfig) LLMConfig {
	c.ExtraBody = maps.Clone(c.ExtraBody)
	c.ModelPresets = maps.Clone(c.ModelPresets)
	return c
}
