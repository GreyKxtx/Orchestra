package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// pressureLLM lists one folder after another for four steps and answers on the
// fifth, saying it counted count tokens of prompt each time.
type pressureLLM struct {
	count      int // 0: the provider counts nothing
	summary    string
	summaryErr error

	steps, warned, compacted int
}

func (l *pressureLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *pressureLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	for _, m := range req.Messages {
		if m.Role == llm.RoleSystem && strings.Contains(m.Content, "Context Manager") {
			l.compacted++
			return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: l.summary}}, l.summaryErr
		}
	}
	l.steps++
	res := &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}}
	if l.steps < 5 {
		res = lsCall("new-" + string(rune('a'+l.steps)))
		res.Message.ToolCalls[0].Function.Arguments = llm.ToolArguments(`{"path":"d` + string(rune('0'+l.steps)) + `"}`)
	}
	if l.count > 0 {
		// The count is that of the history the run came with: a compaction
		// brings it down.
		count := l.count
		if l.compacted > 0 {
			count = 1000
		}
		res.Usage = &llm.TokenUsage{PromptTokens: count, CompletionTokens: 5}
	}
	return res, nil
}

func pressureRun(t *testing.T, client *pressureLLM, window int, history []llm.Message) []llm.Message {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"d1", "d2", "d3", "d4"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runner, err := tools.NewRunner(dir, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		MaxSteps:            8,
		MaxPromptBytes:      50 * 1024,
		CompactThresholdPct: 60,
		ModelContextTokens:  window,
		CompletionMaxTokens: 4096,
		OnEvent: func(ev AgentEvent) {
			if ev.Stream.Kind == llm.StreamEventRecoverableError && ev.Stream.Content == "CONTEXT_PRESSURE" {
				client.warned++
			}
		},
	}
	ag, err := New(client, v, runner, opts)
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := ag.Run(context.Background(), history, "hello")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if client.steps != 5 {
		t.Fatalf("the turn took %d steps", client.steps)
	}
	return out
}

func asked(q string) llm.Message {
	return llm.Message{Role: llm.RoleUser, Content: promptpkg.UserQueryBlock(q)}
}

func toolStepOf(id string, size int) []llm.Message {
	return []llm.Message{
		{Role: llm.RoleAssistant, ToolCalls: lsCall(id).Message.ToolCalls},
		{Role: llm.RoleTool, ToolCallID: id, Content: strings.Repeat("a", size)},
	}
}

// smallHistory is about 1 KB; oldHistory 21 KB of earlier tool steps, which a
// summary can replace; recentHistory 40 KB in this turn's own two, which it
// cannot.
func smallHistory() []llm.Message {
	return []llm.Message{asked("before"), {Role: llm.RoleAssistant, Content: strings.Repeat("a", 500)}, asked("hello")}
}

func oldHistory() []llm.Message {
	var h []llm.Message
	for i := range 10 {
		h = append(h, asked("next"))
		h = append(h, toolStepOf("old-"+string(rune('a'+i)), 2000)...)
	}
	return append(h, asked("hello"))
}

func recentHistory() []llm.Message {
	h := []llm.Message{asked("hello")}
	h = append(h, toolStepOf("big-a", 20_000)...)
	return append(h, toolStepOf("big-b", 20_000)...)
}

// The contract of contextTight, over five steps of a turn. With old steps the
// history is summarised at once, and again at the fifth step, when four new
// ones have pushed three old ones out of the tail compaction keeps.
func TestRun_ContextPressureTable(t *testing.T) {
	const window = 20_000
	budget := llm.PromptBudgetTokens(window, 4096)
	const (
		absent = 0
		near   = 70
		over   = 120
	)
	for _, tc := range []struct {
		window        int
		count         int // the provider's, in percent of the known window's budget
		history       string
		warn, compact int
	}{
		{0, absent, "small", 0, 0},
		{0, near, "small", 0, 0},
		{0, over, "small", 0, 0},
		{0, absent, "old", 1, 2},
		{0, near, "old", 1, 2},
		{0, over, "old", 1, 2},
		{0, absent, "recent", 1, 0},
		{0, near, "recent", 1, 0},
		{0, over, "recent", 1, 0},
		{window, absent, "small", 0, 0},
		{window, near, "small", 1, 0},
		{window, over, "small", 1, 0},
		{window, absent, "old", 1, 2},
		{window, near, "old", 1, 2},
		{window, over, "old", 1, 2},
		{window, absent, "recent", 1, 0},
		{window, near, "recent", 1, 0},
		{window, over, "recent", 1, 0},
	} {
		known := "unknown"
		if tc.window > 0 {
			known = "known"
		}
		counted := map[int]string{absent: "absent", near: "near", over: "over"}[tc.count]
		t.Run(known+" window, count "+counted+", "+tc.history+" history", func(t *testing.T) {
			history := map[string]func() []llm.Message{"small": smallHistory, "old": oldHistory, "recent": recentHistory}[tc.history]()
			client := &pressureLLM{count: budget * tc.count / 100, summary: "summary placeholder"}
			pressureRun(t, client, tc.window, history)
			if client.warned != tc.warn || client.compacted != tc.compact {
				t.Errorf("warned %d times, compacted %d; want %d and %d", client.warned, client.compacted, tc.warn, tc.compact)
			}
		})
	}
}

// A summary that did not shrink the history, or did not come, is not asked for
// again at the next step.
func TestRun_ACompactionThatDidNotConvergeIsNotRepeated(t *testing.T) {
	for name, client := range map[string]*pressureLLM{
		"too long": {summary: strings.Repeat("s", 100_000)},
		"failed":   {summaryErr: errors.New("summariser broke")},
		"empty":    {},
	} {
		t.Run(name, func(t *testing.T) {
			pressureRun(t, client, 0, oldHistory())
			if client.compacted != 1 {
				t.Errorf("compacted %d times", client.compacted)
			}
		})
	}
}

// Over MaxPromptBytes with nothing a summary could replace, the history is
// truncated and no model is asked.
func TestRun_OverTheByteLimitWithNothingToShortenTruncatesWithoutASummary(t *testing.T) {
	history := []llm.Message{asked("hello")}
	history = append(history, toolStepOf("big-a", 30_000)...)
	history = append(history, toolStepOf("big-b", 30_000)...)
	client := &pressureLLM{summary: "summary placeholder"}
	out := pressureRun(t, client, 0, history)
	if client.compacted != 0 {
		t.Errorf("compacted %d times", client.compacted)
	}
	if n := historyBytes(out); n > 50*1024 {
		t.Errorf("the history is still %d bytes", n)
	}
}

// What did not converge is tried again once there is much more to give up.
func TestSummaryWorthAsking(t *testing.T) {
	a := &Agent{}
	a.opts.MaxPromptBytes = 50 * 1024
	a.compactionStuckAt = 10_000
	if a.worthAsking(10_000+compactableMinBytes-1, true) {
		t.Error("asked again with little new")
	}
	if !a.worthAsking(10_000+compactableMinBytes, true) {
		t.Error("not asked again with much new")
	}
	a.compactionStuckAt = 0
	if !a.worthAsking(100, true) || a.worthAsking(100, false) || !a.worthAsking(compactableMinBytes, false) {
		t.Error("a little is worth asking for when the pressure is measured, not when estimated")
	}
}
