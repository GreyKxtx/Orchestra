package core

import (
	"context"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// wideLLM is a model with a 1M-token window.
type wideLLM struct{ blockingLLM }

func (*wideLLM) ContextTokens() int { return 1_000_000 }

var _ llm.Client = (*wideLLM)(nil)

// max_prompt_bytes of agent.run / session.message is the caller's maximum: the
// turn's window does not lift it, for the turn or for its subagents.
func TestPrepareAgentLaunch_MaxPromptBytesIsACeiling(t *testing.T) {
	c, _ := setupInitializedCore(t, t.TempDir(), &wideLLM{})
	launch := func(maxPromptBytes int) *agentLaunch {
		l, err := c.prepareAgentLaunch(context.Background(), agentLaunchSpec{
			Mode: "build", Query: "q", MaxPromptBytes: maxPromptBytes,
		})
		if err != nil {
			t.Fatalf("launch: %v", err)
		}
		t.Cleanup(l.Close)
		return l
	}
	if got := launch(40_000).Opts.MaxPromptBytes; got != 40_000 {
		t.Fatalf("MaxPromptBytes = %d, want the caller's 40000", got)
	}
	if got := launch(0).Opts.MaxPromptBytes; got <= 1_000_000 {
		t.Fatalf("MaxPromptBytes = %d: with nothing asked for, the budget fills the model's window", got)
	}
}
