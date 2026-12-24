package core

import (
	"context"
	"encoding/json"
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
	before, open := m.host.prompts(server)
	out, err := m.next.Call(ctx, name, input)
	// A prompt still open when the call began may have held it up too.
	if after, _ := m.host.prompts(server); open > 0 || after != before {
		permission.MarkWait(ctx)
	}
	return out, err
}

// prompting records that server's question is before the person, until the
// returned func is called.
func (h *mcpHost) prompting(server string) (done func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.asked == nil {
		h.asked, h.open = map[string]int{}, map[string]int{}
	}
	h.asked[server]++
	h.open[server]++
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.open[server]--
	}
}

// prompts is how often server has asked the person, and how many of its
// questions are unanswered.
func (h *mcpHost) prompts(server string) (asked, open int) {
	if h == nil {
		return 0, 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.asked[server], h.open[server]
}
