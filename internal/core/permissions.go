package core

import (
	"context"

	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/protocol/wire"
)

// PermissionRequester / PermissionRequest / PermissionResponse are
// aliases of internal/permission so external callers that referenced
// core.PermissionRequester before H6 (architecture audit) continue to
// compile. New code should depend on internal/permission directly.
type (
	PermissionRequester = permission.Requester
	PermissionRequest   = permission.Request
	PermissionResponse  = permission.Response
)

// rpcPermissionRequester routes a PermissionRequest through the
// server-initiated request function the RPC handler injects.
// Concurrent callers are serialized (FIFO) so shell + lsp.install
// consent never race on the wire / TUI modal.
type rpcPermissionRequester struct {
	requestFn func(ctx context.Context, method string, params any, result any) error
	queue     askQueue
}

func (r *rpcPermissionRequester) RequestPermission(ctx context.Context, req permission.Request) (permission.Response, error) {
	if err := r.queue.enter(ctx); err != nil {
		return permission.Response{Approved: false}, err
	}
	defer r.queue.leave()
	var resp permission.Response
	if r.requestFn == nil {
		return permission.Response{Approved: false}, nil
	}
	env := askedBy(ctx)
	params := wire.PermissionRequest{
		Tool: req.Tool, Description: req.Description, Reason: req.Reason, Kind: req.Kind,
		SessionID: env.SessionID, TurnID: env.TurnID,
		Agent: req.Agent, TaskID: req.TaskID,
	}
	if err := r.requestFn(ctx, wire.RequestPermission, params, &resp); err != nil {
		return permission.Response{Approved: false}, err
	}
	return resp, nil
}

type askedByKey struct{}

// withAsker says whose turn runs under ctx. A connection serves many chats at
// once, and its questions go through what they share: the ctx of the call is
// what knows which chat asks.
func withAsker(ctx context.Context, env EventEnvelope) context.Context {
	return context.WithValue(ctx, askedByKey{}, env)
}

// askedBy is the turn that asks; zero when none does.
func askedBy(ctx context.Context) EventEnvelope {
	env, _ := ctx.Value(askedByKey{}).(EventEnvelope)
	return env
}

// turnRequester asks for one turn, under whatever ctx it is asked: a language
// server is started under a ctx of its own.
type turnRequester struct {
	permission.Requester
	env EventEnvelope
}

func (r turnRequester) RequestPermission(ctx context.Context, req permission.Request) (permission.Response, error) {
	return r.Requester.RequestPermission(withAsker(ctx, r.env), req)
}
