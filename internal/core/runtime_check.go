package core

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

type (
	ProjectCheckParams  = wire.ProjectCheckParams
	ProjectAcceptParams = wire.ProjectAcceptParams
	ProjectAcceptResult = wire.ProjectAcceptResult
)

// ProjectCheckResult is the project's state. Available is false when there is
// no code graph to work it out from; Report is nil then, and when Last was
// asked for and there was no check yet.
type ProjectCheckResult struct {
	Available bool                 `json:"available"`
	Report    *projectcheck.Report `json:"report,omitempty"`
}

// ProjectCheck answers project.check. It runs nothing of the project and asks
// no model, so it needs neither consent nor trust.
func (c *Core) ProjectCheck(ctx context.Context, params ProjectCheckParams) (*ProjectCheckResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil || c.tools == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	res := &ProjectCheckResult{}
	rules := arch.Rules{Layers: c.cfg.Architecture.Layers}
	ok, err := c.tools.WithGraph(func(g *ckg.Orchestrator) (err error) {
		if params.Last {
			res.Report, err = projectcheck.Last(c.workspaceRoot)
			return err
		}
		res.Report, err = projectcheck.Run(ctx, projectcheck.Options{Graph: g, Root: c.workspaceRoot, Rules: rules})
		return err
	})
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	res.Available = ok
	return res, nil
}

// ProjectAccept answers project.accept.
func (c *Core) ProjectAccept(params ProjectAcceptParams) (*ProjectAcceptResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	id := strings.TrimSpace(params.ID)
	if id == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "id is required", nil)
	}
	if err := projectcheck.Accept(c.workspaceRoot, id, strings.TrimSpace(params.Reason)); err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return &ProjectAcceptResult{Accepted: true}, nil
}
