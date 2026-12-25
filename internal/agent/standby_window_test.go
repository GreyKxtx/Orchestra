package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// roomLLM is a model that refuses what does not fit its room and counts four
// bytes for a token. It lists the files for tools steps, then ends.
type roomLLM struct {
	window         int // what it says of itself; 0: nothing
	room           int // what it takes
	tools          int
	down           bool
	silentFrom     int // goes down at this step; 0: never
	steps          int
	refused        int
	compactions    int
	compactedAt    []int // the steps it had made by then
	longestTaken   int
	longestSummary int
}

func (m *roomLLM) ContextTokens() int                           { return m.window }
func (m *roomLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (m *roomLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if m.down || m.silentFrom > 0 && m.steps+1 >= m.silentFrom {
		m.down = true
		return nil, errors.New("failed to send stream request: dial tcp 127.0.0.1:1: connection refused")
	}
	n, compaction := 0, false
	for _, msg := range req.Messages {
		n += msg.TextLen() / 4
		compaction = compaction || msg.Role == llm.RoleSystem && strings.Contains(msg.Content, "Context Manager")
	}
	if n > m.room {
		m.refused++
		return nil, fmt.Errorf("request failed (status 400): This model's maximum context length is %d tokens. However, you requested 1024 output tokens and your prompt contains at least %d input tokens, for a total of at least %d tokens.", m.room, n, n+1024)
	}
	if compaction {
		m.compactions++
		m.longestSummary = max(m.longestSummary, n)
		m.compactedAt = append(m.compactedAt, m.steps)
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "A summary."}}, nil
	}
	m.steps++
	m.longestTaken = max(m.longestTaken, n)
	usage := &llm.TokenUsage{PromptTokens: n, CompletionTokens: 10, TotalTokens: n + 10}
	if m.steps <= m.tools {
		return &llm.CompleteResponse{Usage: usage, Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
			ID: fmt.Sprintf("c%d", m.steps), Type: "function",
			Function: llm.ToolCallFunc{Name: "ls", Arguments: llm.ToolArguments(fmt.Sprintf(`{"limit":%d}`, m.steps+1))},
		}}}}, nil
	}
	return &llm.CompleteResponse{Usage: usage, Message: llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}}, nil
}

func (m *roomLLM) CompleteStream(ctx context.Context, req llm.CompleteRequest) (<-chan llm.StreamEvent, error) {
	resp, err := m.Complete(ctx, req)
	if err != nil {
		return nil, err
	}
	ch := make(chan llm.StreamEvent, 1)
	ch <- llm.StreamEvent{Kind: llm.StreamEventDone, Response: resp}
	close(ch)
	return ch, nil
}

// runOnStandby runs a turn over history and returns the windows its client was
// told of, in order.
func runOnStandby(t *testing.T, client llm.Client, own int, history []llm.Message) []int {
	t.Helper()
	ag, windows := newOnStandby(t, client, own)
	if _, _, err := ag.Run(context.Background(), history, "list the files"); err != nil {
		t.Fatal(err)
	}
	return *windows
}

func newOnStandby(t *testing.T, client llm.Client, own int, set ...func(*Options)) (*Agent, *[]int) {
	t.Helper()
	runner, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	var windows []int
	opts := Options{
		MaxSteps: 8, MaxPromptBytes: 780 << 10, WindowlessPromptBytes: 128 << 10, CompactThresholdPct: 60, ModelContextTokens: own, CompletionMaxTokens: 1024,
		OnEvent: func(ev AgentEvent) {
			if ev.Stream.Kind != llm.StreamEventStepUsage && ev.Stream.Kind != llm.StreamEventContextEstimate {
				return
			}
			var u struct {
				Window int `json:"context_tokens"`
			}
			if err := json.Unmarshal([]byte(ev.Stream.Content), &u); err != nil {
				t.Error(err)
			}
			if n := len(windows); n == 0 || windows[n-1] != u.Window {
				windows = append(windows, u.Window)
			}
		},
	}
	for _, f := range set {
		f(&opts)
	}
	ag, err := New(client, v, runner, opts)
	if err != nil {
		t.Fatal(err)
	}
	return ag, &windows
}

// longReads is a chat that has read n files of a thousand tokens each.
func longReads(n int) []llm.Message {
	out := []llm.Message{{Role: llm.RoleUser, Content: "tell me"}}
	for i := range n {
		id := fmt.Sprintf("r%d", i)
		out = append(out, llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: id, Type: "function",
			Function: llm.ToolCallFunc{Name: "read", Arguments: llm.ToolArguments(fmt.Sprintf(`{"path":"f%d.txt"}`, i))}}}},
			llm.Message{Role: llm.RoleTool, ToolCallID: id, Content: strings.Repeat("word ", 800)})
	}
	return out
}

// From the switch on the turn is counted against the window of the model that
// answers, whatever is known of it.
func TestStandby_TheTurnIsCountedByItsWindow(t *testing.T) {
	for name, standby := range map[string]int{"smaller": 32768, "larger": 400000, "unknown": 0} {
		t.Run(name, func(t *testing.T) {
			own := &roomLLM{window: 200000, room: 200000, tools: 9, silentFrom: 2}
			spare := &roomLLM{window: standby, room: 400000, tools: 1}
			client := llm.NewFallbackClient(own, "own", spare, "spare")
			if got, want := runOnStandby(t, client, 200000, nil), []int{200000, standby}; !slices.Equal(got, want) {
				t.Errorf("a turn that moves: windows %v, want %v", got, want)
			}
			// The next turn begins there.
			spare.steps = 0
			if got, want := runOnStandby(t, client, 200000, nil), []int{standby}; !slices.Equal(got, want) {
				t.Errorf("the turn after it: windows %v, want %v", got, want)
			}
		})
	}
}

// A chat that fitted the provider's window is compacted for the fallback's: when
// it is refused as too long, and before the next step when it only just went in.
func TestStandby_CompactsByItsWindow(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		own := &roomLLM{window: 200000, down: true}
		spare := &roomLLM{room: 32768, tools: 1}
		runOnStandby(t, llm.NewFallbackClient(own, "own", spare, "spare"), 200000, longReads(60))
		// Once each: the step, and a summary it has room for.
		if spare.refused != 1 || spare.compactions != 1 || spare.steps != 2 {
			t.Errorf("refused %d, compacted %d, %d steps", spare.refused, spare.compactions, spare.steps)
		}
	})
	t.Run("nearly full", func(t *testing.T) {
		own := &roomLLM{window: 200000, down: true}
		spare := &roomLLM{window: 40000, room: 40000, tools: 2}
		runOnStandby(t, llm.NewFallbackClient(own, "own", spare, "spare"), 200000, longReads(26))
		if spare.refused != 0 || !slices.Equal(spare.compactedAt, []int{1}) {
			t.Errorf("refused %d, compacted after the steps %v, longest prompt %d", spare.refused, spare.compactedAt, spare.longestTaken)
		}
	})
	t.Run("a compaction meets the outage", func(t *testing.T) {
		own := &roomLLM{window: 200000, down: true}
		spare := &roomLLM{window: 40000, room: 40000}
		ag, _ := newOnStandby(t, llm.NewFallbackClient(own, "own", spare, "spare"), 200000)
		history := longReads(180)
		compacted, err := ag.CompactNow(context.Background(), "tell me", history)
		if err != nil {
			t.Fatal(err)
		}
		if spare.refused != 1 || spare.compactions != 1 || historyBytes(compacted) > historyBytes(history)/2 {
			t.Errorf("refused %d, compacted %d times, %d bytes left of %d", spare.refused, spare.compactions, historyBytes(compacted), historyBytes(history))
		}
	})
}

// A percent that nobody chose goes with the window; one that somebody did stays.
func TestStandby_TheThresholdNobodyChose(t *testing.T) {
	for _, tc := range []struct {
		window, chosen, want int
	}{{16384, 0, 60}, {64000, 0, 75}, {200000, 0, 85}, {0, 0, 60}, {16384, 80, 80}} {
		own := &roomLLM{window: 200000, room: 200000}
		client := llm.NewFallbackClient(own, "own", &roomLLM{window: tc.window, room: 200000}, "spare")
		ag, _ := newOnStandby(t, client, 200000, func(o *Options) {
			o.CompactThresholdPct, o.CompactThresholdAuto = 85, tc.chosen == 0
			if tc.chosen > 0 {
				o.CompactThresholdPct = tc.chosen
			}
		})
		if ag.followSwitch() {
			t.Fatal("the provider still answers")
		}
		own.down = true
		if _, _, err := ag.Run(context.Background(), nil, "hello"); err != nil {
			t.Fatal(err)
		}
		if got := ag.opts.CompactThresholdPct; got != tc.want {
			t.Errorf("a window of %d, chosen %d: compacts at %d%%, want %d%%", tc.window, tc.chosen, got, tc.want)
		}
	}
}

// session.compact in a chat that runs on the fallback already.
func TestStandby_CompactNowIsMadeForIt(t *testing.T) {
	spare := &roomLLM{room: 400000}
	client := llm.NewFallbackClient(&roomLLM{window: 200000, down: true}, "own", spare, "spare")
	if _, err := client.Complete(context.Background(), llm.CompleteRequest{}); err != nil {
		t.Fatal(err)
	}
	ag, _ := newOnStandby(t, client, 200000)
	compacted, err := ag.CompactNow(context.Background(), "tell me", longReads(180))
	if err != nil {
		t.Fatal(err)
	}
	// Nobody knows its window, so the budget is the one for such a model. The
	// instructions come beside it.
	budget := ag.opts.WindowlessPromptBytes + 8<<10
	if spare.longestSummary*4 > budget || historyBytes(compacted) > budget {
		t.Errorf("asked with %d bytes, %d left, for a budget of %d", spare.longestSummary*4, historyBytes(compacted), budget)
	}
}
