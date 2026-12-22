package core

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// AgentsListResult lists custom agents and built-in mode names.
type AgentsListResult struct {
	Agents         []config.AgentDefinition `json:"agents"`
	BuiltInModes   []string                 `json:"built_in_modes"`
	AvailableTools []string                 `json:"available_tools"`
}

// AgentsList returns custom agents from the published config. It takes no part
// in runMu, so it responds instantly during a long agent turn (an RPC-side
// timeout here looked like "rpc timeout after 15000ms: agents.list" in the
// extension).
func (c *Core) AgentsList(_ AgentsListParams) (*AgentsListResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	agents := append([]config.AgentDefinition(nil), c.cfg.Agents...)
	return &AgentsListResult{
		Agents:         agents,
		BuiltInModes:   config.BuiltInModeNames(),
		AvailableTools: config.ValidAgentToolNames(),
	}, nil
}

// AgentsUpsertParams adds or replaces a custom agent.
type AgentsUpsertParams struct {
	Agent   config.AgentDefinition `json:"agent"`
	Persist *bool                  `json:"persist,omitempty"`
}

// AgentsUpsertResult is returned after save.
type AgentsUpsertResult struct {
	Agents    []config.AgentDefinition `json:"agents"`
	Persisted bool                     `json:"persisted"`
}

// AgentsDeleteResult is returned after delete.
type AgentsDeleteResult struct {
	Agents    []config.AgentDefinition `json:"agents"`
	Persisted bool                     `json:"persisted"`
}

// AgentsUpsert validates and saves a custom agent definition.
func (c *Core) AgentsUpsert(ctx context.Context, params AgentsUpsertParams) (*AgentsUpsertResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	agent := params.Agent
	agent.Name = strings.TrimSpace(agent.Name)
	if agent.Name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "agent.name is required", nil)
	}
	if config.IsBuiltInMode(agent.Name) {
		return nil, protocol.NewError(protocol.InvalidParams, "agent.name collides with a built-in mode", map[string]any{
			"name": agent.Name,
		})
	}

	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()

	found := false
	for i := range e.cfg.Agents {
		if e.cfg.Agents[i].Name == agent.Name {
			e.cfg.Agents[i] = agent
			found = true
			break
		}
	}
	if !found {
		e.cfg.Agents = append(e.cfg.Agents, agent)
	}
	if err := e.cfg.ValidateAgentsOnly(); err != nil {
		return nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	persisted, err := e.saveOrDrop(persistDefaultTrue(params.Persist))
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist agents: "+err.Error(), nil)
	}
	return &AgentsUpsertResult{
		Agents:    append([]config.AgentDefinition(nil), e.cfg.Agents...),
		Persisted: persisted,
	}, nil
}

// AgentsDelete removes a custom agent.
func (c *Core) AgentsDelete(ctx context.Context, params AgentsDeleteParams) (*AgentsDeleteResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "name is required", nil)
	}
	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()

	next := make([]config.AgentDefinition, 0, len(e.cfg.Agents))
	found := false
	for _, a := range e.cfg.Agents {
		if a.Name == name {
			found = true
			continue
		}
		next = append(next, a)
	}
	if !found {
		return nil, protocol.NewError(protocol.InvalidParams, "agent not found", map[string]any{"name": name})
	}
	e.cfg.Agents = next
	persisted, err := e.saveOrDrop(persistDefaultTrue(params.Persist))
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist agents: "+err.Error(), nil)
	}
	return &AgentsDeleteResult{
		Agents:    append([]config.AgentDefinition(nil), e.cfg.Agents...),
		Persisted: persisted,
	}, nil
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	AgentsDeleteParams = wire.AgentsDeleteParams
	AgentsListParams   = wire.AgentsListParams
)
