package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// repeatLLM sends the same step of calls again and again, each call under an
// id of its own.
type repeatLLM struct {
	step []struct{ name, args string }
	sent []string
}

func (r *repeatLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (r *repeatLLM) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	msg := llm.Message{Role: llm.RoleAssistant}
	for _, c := range r.step {
		id := fmt.Sprintf("%s-%d", c.name, len(r.sent)+1)
		r.sent = append(r.sent, id)
		msg.ToolCalls = append(msg.ToolCalls, toolCall(id, c.name, c.args))
	}
	return &llm.CompleteResponse{Message: msg}, nil
}

// A call stopped as a repeat ends for the UI like any other, and says it was
// not run. A repeated write ended as "[dedup blocked]", which no client reads
// as a refusal, so the chat drew one more change to the file; a repeated read
// never ended at all, and its row spun until the step was over.
func TestAgent_ARepeatedCallEndsAsSkipped(t *testing.T) {
	type call = struct{ name, args string }
	for name, step := range map[string][]call{
		"write":       {{"write", `{"path":"new.txt","content":"x\n"}`}},
		"read":        {{"read", `{"path":"a.txt"}`}},
		"reads batch": {{"read", `{"path":"a.txt"}`}, {"glob", `{"pattern":"*.txt"}`}},
		"twins":       {{"read", `{"path":"a.txt"}`}, {"read", `{"path":"a.txt"}`}},
	} {
		t.Run(name, func(t *testing.T) {
			ec := &eventCollector{}
			client := &repeatLLM{step: step}
			ag, _ := newTestAgent(t, client, Options{Mode: ModeBuild, OnEvent: ec.Collect})
			_, _, _ = ag.Run(context.Background(), nil, "go") // ends on the breaker

			ends := map[string][]string{}
			for _, ev := range ec.ByKind(llm.StreamEventToolCallCompleted) {
				ends[ev.Stream.ToolCallID] = append(ends[ev.Stream.ToolCallID], ev.Stream.Content)
			}
			skipped := 0
			for _, id := range client.sent {
				if len(ends[id]) != 1 {
					t.Errorf("call %s ended %d times: %q", id, len(ends[id]), ends[id])
					continue
				}
				if strings.HasPrefix(ends[id][0], "skipped: ") {
					skipped++
				}
			}
			if skipped == 0 {
				t.Errorf("no repeat was reported as skipped: %q", ends)
			}
			if last := client.sent[len(client.sent)-1]; !strings.HasPrefix(strings.Join(ends[last], ""), "skipped: ") {
				t.Errorf("the call that ended the turn reads %q, want it skipped", ends[last])
			}
		})
	}
}

// A gate that refuses a call inside a batch told the model and nobody else.
func TestAgent_ACallRefusedInABatchEnds(t *testing.T) {
	ec := &eventCollector{}
	runCalls(t, Options{
		Mode:            ModeBuild,
		OnEvent:         ec.Collect,
		PermissionRules: []config.PermissionRule{{Tool: "read", Pattern: "a.txt", Action: "deny"}},
	}, toolCall("r1", "read", `{"path":"a.txt"}`), toolCall("r2", "read", `{"path":"b.txt"}`))

	ends := map[string][]string{}
	for _, ev := range ec.ByKind(llm.StreamEventToolCallCompleted) {
		ends[ev.Stream.ToolCallID] = append(ends[ev.Stream.ToolCallID], ev.Stream.Content)
	}
	if len(ends["r1"]) != 1 || !strings.HasPrefix(ends["r1"][0], "error: denied") {
		t.Errorf("the refused call reads %q, want the denial, once", ends["r1"])
	}
	if len(ends["r2"]) != 1 || strings.HasPrefix(ends["r2"][0], "error: ") {
		t.Errorf("the call beside it reads %q, want its result, once", ends["r2"])
	}
}
