package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
)

// mcpWaits marks a call during which its server asked the person something.
// The hooks run on the MCP client's goroutine, with nothing of the call's
// context, so the host counts what each server asks and the call compares.
type mcpWaits struct {
	next tools.MCPCaller
	host *mcpHost
}

// mcpCaller is what the tool runner calls the MCP servers through.
func (c *Core) mcpCaller(next tools.MCPCaller) tools.MCPCaller {
	return mcpWaits{next: next, host: c.mcpHost}
}

func (m mcpWaits) Call(ctx context.Context, name string, input json.RawMessage) (json.RawMessage, error) {
	_, rest, _ := strings.Cut(name, ":")
	server, _, _ := strings.Cut(rest, ":")
	ended := m.host.calling(ctx, server)
	out, err := m.next.Call(ctx, name, input)
	if ended(err) {
		permission.MarkWait(ctx)
	}
	return out, err
}

// ReadOnly passes on what the server says of the tool, for Turn.Changes.
func (m mcpWaits) ReadOnly(name string) bool {
	ro, ok := m.next.(interface{ ReadOnly(string) bool })
	return ok && ro.ReadOnly(name)
}

// mcpPrompt is a question of a server's before the person.
type mcpPrompt struct {
	cancel context.CancelFunc
	// forCall: a call was in flight when it was asked. Which one the server
	// asks for, the protocol does not say.
	forCall bool
}

// mcpInFlight is a call a server is at work on.
type mcpInFlight struct {
	ctx context.Context
	// answered lets the clock of the call's agent run on, one for each question
	// that stopped it.
	answered map[*mcpPrompt]func()
}

// calling records a call to server until ended is called with the call's error,
// which reports whether the person was asked meanwhile. A question already open counts too: it may
// have held the call up.
func (h *mcpHost) calling(ctx context.Context, server string) (ended func(error) (asked bool)) {
	if h == nil {
		return func(error) bool { return false }
	}
	call := &mcpInFlight{ctx: ctx, answered: map[*mcpPrompt]func(){}}
	h.mu.Lock()
	defer h.mu.Unlock()
	before, open := h.asked[server], len(h.open[server])
	if h.calls == nil {
		h.calls = map[string]map[*mcpInFlight]struct{}{}
	}
	if h.calls[server] == nil {
		h.calls[server] = map[*mcpInFlight]struct{}{}
	}
	h.calls[server][call] = struct{}{}
	for p := range h.open[server] {
		call.answered[p] = permission.Asking(ctx)
	}
	return func(err error) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.calls[server], call)
		for _, answered := range call.answered {
			answered()
		}
		// The last call was stopped, by its caller or by the server's own time
		// limit: nobody waits for what was asked during it.
		stopped := ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		if stopped && len(h.calls[server]) == 0 {
			for p := range h.open[server] {
				if p.forCall {
					p.cancel()
				}
			}
		}
		return open > 0 || h.asked[server] != before
	}
}

// prompting records that server's question is before the person, until done is
// called. The question is asked under the returned context.
func (h *mcpHost) prompting(ctx context.Context, server string) (_ context.Context, done func()) {
	ctx, cancel := context.WithCancel(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.asked == nil {
		h.asked, h.open = map[string]int{}, map[string]map[*mcpPrompt]struct{}{}
	}
	if h.open[server] == nil {
		h.open[server] = map[*mcpPrompt]struct{}{}
	}
	p := &mcpPrompt{cancel: cancel, forCall: len(h.calls[server]) > 0}
	h.asked[server]++
	h.open[server][p] = struct{}{}
	for call := range h.calls[server] {
		call.answered[p] = permission.Asking(call.ctx)
	}
	return ctx, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		cancel()
		delete(h.open[server], p)
		for call := range h.calls[server] {
			if answered := call.answered[p]; answered != nil {
				answered()
				delete(call.answered, p)
			}
		}
	}
}
