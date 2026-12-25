package core

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// RuntimeGetSystemPrompt returns the workspace system override text.
func (c *Core) RuntimeGetSystemPrompt(_ RuntimeGetSystemPromptParams) (*RuntimeGetSystemPromptResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	content := prompt.LoadSystemOverride(c.workspaceRoot)
	return &RuntimeGetSystemPromptResult{
		Content:      content,
		HasOverride:  content != "",
		PromptFamily: c.cfg.LLM.PromptFamily,
		Path:         prompt.SystemOverridePath(c.workspaceRoot),
	}, nil
}

// RuntimeSetSystemPrompt writes/clears .orchestra/system.txt and optional prompt_family.
func (c *Core) RuntimeSetSystemPrompt(ctx context.Context, params RuntimeSetSystemPromptParams) (*RuntimeSetSystemPromptResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	// The config's part is checked before the override file is touched: a
	// refused save changes neither.
	var e *configEdit
	persisted, family := false, c.cfg.LLM.PromptFamily
	if params.PromptFamily != nil {
		var err error
		if e, err = c.editConfig(ctx); err != nil {
			return nil, err
		}
		defer e.done()
		family = strings.TrimSpace(*params.PromptFamily)
		e.cfg.LLM.PromptFamily = family
		if err := e.check(persistDefaultTrue(params.Persist)); err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, "failed to persist prompt_family: "+err.Error(), nil)
		}
	}

	if params.Clear {
		if err := prompt.WriteSystemOverride(c.workspaceRoot, ""); err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, "clear system.txt: "+err.Error(), nil)
		}
	} else if params.Content != nil {
		if err := prompt.WriteSystemOverride(c.workspaceRoot, *params.Content); err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, "write system.txt: "+err.Error(), nil)
		}
	}

	if e != nil {
		var err error
		if persisted, err = e.commit(persistDefaultTrue(params.Persist)); err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, "failed to persist prompt_family: "+err.Error(), nil)
		}
	}

	content := prompt.LoadSystemOverride(c.workspaceRoot)
	return &RuntimeSetSystemPromptResult{
		HasOverride:  content != "",
		PromptFamily: family,
		Persisted:    persisted,
		Path:         prompt.SystemOverridePath(c.workspaceRoot),
	}, nil
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	RuntimeGetSystemPromptParams = wire.RuntimeGetSystemPromptParams
	RuntimeGetSystemPromptResult = wire.RuntimeGetSystemPromptResult
	RuntimeSetSystemPromptParams = wire.RuntimeSetSystemPromptParams
	RuntimeSetSystemPromptResult = wire.RuntimeSetSystemPromptResult
)
