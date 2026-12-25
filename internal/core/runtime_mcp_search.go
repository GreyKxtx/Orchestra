package core

import (
	"context"
	"errors"

	"github.com/orchestra/orchestra/internal/mcpregistry"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// searchRegistry asks the public registry; a test puts its own in the place.
var searchRegistry = new(mcpregistry.Client).Search

// MCPSearch looks for servers in the public registry. It reads nothing of the
// project and starts nothing, so it needs no trust: adding does.
func (c *Core) MCPSearch(ctx context.Context, params MCPSearchParams) (*MCPSearchResult, error) {
	found, err := searchRegistry(ctx, params.Query)
	var problem mcpregistry.Problem
	switch {
	case errors.As(err, &problem):
		return &MCPSearchResult{Servers: []wire.MCPRegistryServer{}, Problem: string(problem)}, nil
	case errors.Is(err, mcpregistry.ErrQuery):
		return nil, protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	case err != nil:
		return nil, err
	}
	out := &MCPSearchResult{Servers: make([]wire.MCPRegistryServer, 0, len(found.Servers)), More: found.More}
	for _, s := range found.Servers {
		v := wire.MCPRegistryServer{
			ID: s.ID, Name: s.Name, Title: s.Title, Description: s.Description, Publisher: s.Publisher, Version: s.Version, Homepage: s.Homepage,
			Command: s.Command, URL: s.URL, Bearer: s.Bearer, Optional: s.Optional, Blocked: s.Blocked,
		}
		for _, one := range s.Env {
			v.Env = append(v.Env, wire.MCPRegistryVariable{Name: one.Name, Value: one.Value, Secret: one.Secret})
		}
		out.Servers = append(out.Servers, v)
	}
	return out, nil
}

type (
	MCPSearchParams = wire.MCPSearchParams
	MCPSearchResult = wire.MCPSearchResult
)
