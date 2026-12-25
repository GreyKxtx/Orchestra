package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

type idleLLM struct{}

func (idleLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (idleLLM) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	return nil, context.Canceled
}

// A call that lives on its connection's context makes the core busy, whether
// it belongs to a chat or not: ending the socket would end it.
func TestBusy_CountsTheLongCallsOfAConnection(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: idleLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })

	calls := map[string]func(context.Context){
		"agent.run": func(ctx context.Context) { _, _ = c.AgentRun(ctx, AgentRunParams{Query: "x"}) },
		"workflow.run": func(ctx context.Context) {
			_, _ = c.WorkflowRun(ctx, WorkflowRunParams{Name: "pipeline", Arguments: "x"})
		},
		"skill.invoke":  func(ctx context.Context) { _, _ = c.SkillInvoke(ctx, SkillInvokeParams{Name: "none", Arguments: "x"}) },
		"tool.call":     func(ctx context.Context) { _, _ = c.ToolCall(ctx, ToolCallParams{Name: "ls"}) },
		"index.rebuild": func(ctx context.Context) { _, _ = c.IndexRebuild(ctx, IndexRebuildParams{}) },
		"index.embed":   func(ctx context.Context) { _, _ = c.IndexEmbed(ctx, IndexEmbedParams{}) },
		"mcp.set_disabled": func(ctx context.Context) {
			_, _ = c.MCPSetDisabled(ctx, MCPSetDisabledParams{Name: "none", Disabled: true})
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if c.Busy() {
				t.Fatal("busy with nothing under way")
			}
			// Something exclusive holds the call where it starts.
			release, err := c.exclusively(t.Context(), "test")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); call(ctx) }()
			busy := false
			for deadline := time.Now().Add(3 * time.Second); !busy && time.Now().Before(deadline); {
				busy = c.Busy()
				time.Sleep(time.Millisecond)
			}
			cancel()
			release()
			<-done
			if !busy {
				t.Fatal("not counted")
			}
		})
	}
}

// A message is under way while its user_prompt_submit hook runs, before the
// chat is marked as working.
func TestBusy_CountsAMessageInItsPromptHook(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: idleLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	started, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	// Set on the published config: a project's hooks need a trusted workspace.
	t.Setenv("ORCH_CORE_HOOK_MODE", "slow")
	edit, err := c.newConfigEdit()
	if err != nil {
		t.Fatal(err)
	}
	edit.cfg.Hooks = config.HooksConfig{Enabled: true, TimeoutMS: 20000,
		UserPromptSubmit: config.HookList{{Command: []string{os.Args[0], "-test.run=TestCoreHookHelperProcess"}}}}
	edit.publish()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.SessionMessage(t.Context(), SessionMessageParams{SessionID: started.SessionID, Content: "x"})
	}()
	busy := false
	for deadline := time.Now().Add(2 * time.Second); !busy && time.Now().Before(deadline); {
		busy = c.Busy()
		time.Sleep(time.Millisecond)
	}
	<-done
	if !busy {
		t.Fatal("not counted")
	}
}
