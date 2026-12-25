package config

import (
	"maps"
	"slices"
)

// Clone is a copy that can be changed and saved while others read c: the
// running core publishes its config to the turns and never writes into a
// published one (internal/core, configEdit).
//
// Every map and slice the settings RPCs write through is copied, and what
// MoveKeysToEnvFile and Save keep on the config with them, and the lists the
// tools' runner and the turns hold (internal/core, runnerSettings). The rest — the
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
	out.LSP.Servers = slices.Clone(c.LSP.Servers)
	for i, s := range out.LSP.Servers {
		s.Extensions, s.Command = slices.Clone(s.Extensions), slices.Clone(s.Command)
		s.Env, s.InitOptions = maps.Clone(s.Env), maps.Clone(s.InitOptions)
		out.LSP.Servers[i] = s
	}
	out.Exec.EnvPassthrough = slices.Clone(c.Exec.EnvPassthrough)
	out.Architecture.Layers = slices.Clone(c.Architecture.Layers)
	out.envRefs = maps.Clone(c.envRefs)
	return &out
}

// cloneLLM copies the two maps llm.ApplyDiscoveredLimits writes a model's
// window into.
func cloneLLM(c LLMConfig) LLMConfig {
	c.ExtraBody = maps.Clone(c.ExtraBody)
	c.ModelPresets = maps.Clone(c.ModelPresets)
	return c
}
