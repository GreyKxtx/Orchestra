package core

import (
	"context"
	"reflect"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// WorkspaceTrustResult is the workspace's trust state (config.WorkspaceTrust)
// plus the warnings of restarting its MCP servers after a change.
type WorkspaceTrustResult struct {
	config.WorkspaceTrust
	Warnings []string `json:"warnings,omitempty"`
}

// WorkspaceTrustStatus serves workspace.trust_status: whether anything of the
// workspace is held back for want of trust, and what (app.TrustStatus).
func (c *Core) WorkspaceTrustStatus() (*WorkspaceTrustResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	st, err := app.TrustStatus(c.configFilePath())
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return &WorkspaceTrustResult{WorkspaceTrust: st}, nil
}

// WorkspaceTrust serves workspace.trust: it records (or, with revoke,
// forgets) the workspace's current settings as trusted and reloads the
// config, so its MCP servers, hooks and consent settings take effect — or
// stop — without restarting the core. A turn in flight is not interrupted:
// the call is refused until it ends.
func (c *Core) WorkspaceTrust(ctx context.Context, p WorkspaceTrustParams) (*WorkspaceTrustResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	defer c.working()()
	path := c.configFilePath()
	if !c.runMu.TryLock() {
		return nil, protocol.NewError(protocol.ExecFailed, "a turn is running; change workspace trust after it ends", nil)
	}
	defer c.runMu.Unlock()

	var err error
	if p.Revoke {
		err = config.UntrustWorkspace(path)
	} else {
		_, err = config.TrustWorkspace(path)
	}
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	fresh, err := config.Load(path)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "reload config: "+err.Error(), nil)
	}

	c.cfgMu.Lock()
	oldLLM := c.cfg.LLM
	c.cfg = fresh
	c.cfgMu.Unlock()
	warnings := c.ReplaceMCP(ctx, fresh.MCP)
	if !c.llmClientInjected && !reflect.DeepEqual(oldLLM, fresh.LLM) {
		c.setClient(llm.BuildClient(fresh.LLM, fresh.LLMRegistry(), c.newLLMLogger()))
	}
	c.publishSamplingTarget()
	c.refreshRecords()
	c.applyEmbedRuntime()
	c.noteConfigFiles()
	st, err := app.TrustStatus(path)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return &WorkspaceTrustResult{WorkspaceTrust: st, Warnings: warnings}, nil
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	WorkspaceTrustParams = wire.WorkspaceTrustParams
)
