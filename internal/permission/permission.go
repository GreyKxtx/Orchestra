// Package permission carries the shared shape of an interactive consent
// request between the agent loop and the core RPC handler.
//
// Previously the same Requester / Request / Response trio was declared
// twice — once in internal/core (the RPC side) and again in internal/
// agent (so the agent could be called without depending on core). An
// agentRequesterAdapter bridged them, copying values field-for-field.
// Moving the types here lets both sides depend on one declaration and
// removes the adapter altogether (H6 in architecture audit).
package permission

import (
	"context"
	"strings"
)

// Requester asks the connected client (TUI / IDE / agent harness) for
// interactive consent before running a sensitive tool (e.g. exec.run /
// bash). Implementations live in core for the JSON-RPC client-callback
// path and in tests for fixtures; the agent only consumes the interface.
type Requester interface {
	RequestPermission(ctx context.Context, req Request) (Response, error)
}

// Request describes the tool action requiring consent.
type Request struct {
	Tool        string `json:"tool"`
	Description string `json:"description"`
	Reason      string `json:"reason,omitempty"`
	// Kind says what is asked, and with it who may answer: "" and "exec" are
	// the shell consent, which a client's auto mode or "always" may answer;
	// "taint" (KindTaint) and "risk" (KindRisk) never; "lsp.install", "lesson_rule" and "mcp.*" are
	// flows of their own. A permission rule that asks about another tool
	// sends the tool's name.
	Kind string `json:"kind,omitempty"`
}

// KindTaint asks about a call that acts for the user — bash, git.push,
// gh.pr.create — in a turn that has read text a third party wrote. The person
// answers this one call: no auto mode, "always" or shell switch answers for
// them, nor does the answer count for the next call.
const KindTaint = "taint"

// KindRisk asks about a call the turn's access level does not let through by
// itself: it deletes, installs, uses the network or sends something outside.
// Reason says which. As with KindTaint the person answers this one call.
const KindRisk = "risk"

// PersonOnly reports whether only the person may answer a question of this
// kind, and only for the call it is about.
func PersonOnly(kind string) bool {
	return strings.EqualFold(kind, KindTaint) || strings.EqualFold(kind, KindRisk)
}

// Response is the client's consent decision.
type Response struct {
	Approved bool   `json:"approved"`
	Reason   string `json:"reason,omitempty"`
	// Always means "remember for this session / persist auto policy".
	// For kind=lsp.install, TUI maps this to lsp.auto_install=true.
	Always bool `json:"always,omitempty"`
}
