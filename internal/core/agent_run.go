package core

import (
	"context"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// continueInSwitchedMode runs the rest of a turn in the mode the user switched
// it to (agent.ContinueInSwitchedMode). Each switch readies the launch for the
// new mode (switchTurnMode) and goes on the checkpoint, so that a resumed turn
// is in the mode it was in; the client hears it as a mode_route whose from is
// the mode the turn left.
func (c *Core) continueInSwitchedMode(
	ctx context.Context,
	launch *agentLaunch,
	ck *turnCheckpoint,
	notify func(method string, params any),
	history []llm.Message,
	res *agent.Result,
) ([]llm.Message, *agent.Result, error) {
	prepare := func(from, to agent.Mode, next *agent.Options) (llm.Client, error) {
		client, err := c.switchTurnMode(launch, to, next)
		if err != nil {
			return nil, err
		}
		ck.setMode(string(to))
		if notify != nil {
			notify(wire.NotifyAgentEvent, launch.EventEnvelope.stamp(wire.AgentEvent{
				Type: wire.EventModeRoute,
				Data: wire.ModeRoute{From: string(from), To: string(to), Reason: "the user approved the switch"},
			}, nil))
		}
		return client, nil
	}
	return agent.ContinueInSwitchedMode(ctx, launch.Custom.llmClient, c.validator, c.tools, launch.Opts, history, res, prepare)
}
