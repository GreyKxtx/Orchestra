package agent

import (
	"context"
	"strings"
	"testing"

	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// runForPressure runs one turn with the settings of a new project whose
// model's window is not known (limits.context_kb 50, compaction at 60%) and
// says how often the client was warned and the history summarised.
func runForPressure(t *testing.T, history []llm.Message, steps []*llm.CompleteResponse, with ...func(*Options)) (warned, compacted int) {
	t.Helper()
	dir := t.TempDir()
	runner, err := tools.NewRunner(dir, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	client := &stepLLM{steps: steps}
	opts := Options{
		MaxSteps:            6,
		MaxPromptBytes:      50 * 1024,
		CompactThresholdPct: 60,
		OnEvent: func(ev AgentEvent) {
			if ev.Stream.Kind == llm.StreamEventRecoverableError && ev.Stream.Content == "CONTEXT_PRESSURE" {
				warned++
			}
		},
	}
	for _, set := range with {
		set(&opts)
	}
	ag, err := New(client, v, runner, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ag.Run(context.Background(), history, "hello"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return warned, client.compactionCalls
}

func lsCall(id string) *llm.CompleteResponse {
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
		ID: id, Type: "function",
		Function: llm.ToolCallFunc{Name: "ls", Arguments: llm.ToolArguments([]byte(`{}`))},
	}}}}
}

func TestRun_NoContextWarningWithNothingToShorten(t *testing.T) {
	query := llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("hello")}
	cases := []struct {
		name    string
		history []llm.Message
		steps   []*llm.CompleteResponse
	}{
		{name: "the first message of a one-shot run"},
		{name: "the first message of a chat", history: []llm.Message{query}},
		{name: "the first message and a small tool step", history: []llm.Message{query}, steps: []*llm.CompleteResponse{lsCall("a")}},
		{name: "a checkpoint and a small tail", history: []llm.Message{
			{Role: llm.RoleUser, Content: checkpointHeader + "\n\nGoal: x\n\n" + strings.Repeat("s", 3000)},
			{Role: llm.RoleAssistant, Content: "done"},
			query,
		}},
		{name: "a short second message", history: []llm.Message{
			{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("hi")},
			{Role: llm.RoleAssistant, Content: strings.Repeat("a", 2000)},
			query,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warned, compacted := runForPressure(t, tc.history, tc.steps)
			if warned != 0 || compacted != 0 {
				t.Fatalf("warned %d times, compacted %d times; want neither", warned, compacted)
			}
		})
	}
}

func TestRun_ARealApproachWarnsOnceAndCompacts(t *testing.T) {
	var history []llm.Message
	for i := range 10 {
		id := "old-" + string(rune('a'+i))
		history = append(history,
			llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("next")},
			llm.Message{Role: llm.RoleAssistant, ToolCalls: lsCall(id).Message.ToolCalls},
			llm.Message{Role: llm.RoleTool, ToolCallID: id, Content: strings.Repeat("a", 2000)})
	}
	history = append(history, llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("hello")})
	warned, compacted := runForPressure(t, history, []*llm.CompleteResponse{lsCall("a")})
	if warned != 1 || compacted != 1 {
		t.Fatalf("warned %d times, compacted %d times; want once each", warned, compacted)
	}
}

// A chat without tool calls cannot be summarised (the summary's tail takes all
// but its first message), but near a window that is known it is still warned of.
func TestRun_ANearKnownWindowIsWarnedOfWhenNothingCanBeShortened(t *testing.T) {
	var history []llm.Message
	for range 10 {
		history = append(history,
			llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("next")},
			llm.Message{Role: llm.RoleAssistant, Content: strings.Repeat("a", 2000)})
	}
	history = append(history, llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock("hello")})
	warned, compacted := runForPressure(t, history, nil, func(o *Options) {
		o.MaxPromptBytes = 80 * 1024
		o.ModelContextTokens = 20_000
		o.CompletionMaxTokens = 4096
	})
	if warned != 1 || compacted != 0 {
		t.Fatalf("warned %d times, compacted %d times; want a warning and no compaction", warned, compacted)
	}
}
