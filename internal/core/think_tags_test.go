package core

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
)

func TestSplitThinking(t *testing.T) {
	for _, tc := range []struct {
		name          string
		chunks        []string
		thought, text string
	}{
		{"in one piece", []string{"<think>analyzing</think>final answer"}, "analyzing", "final answer"},
		{"tags across pieces", []string{"\n<th", "ink>cot ", "stream</thin", "k> aft", "er"}, "cot stream", "\n after"},
		{"no tag at all", []string{"a < b", " and <thinner"}, "", "a < b and <thinner"},
		{"the answer talks about the tag", []string{"Use the ", "<think>", " tag"}, "", "Use the <think> tag"},
		{"a thought that never ends", []string{"<think>still ", "going</thi"}, "still going</thi", ""},
		{"what looked like a tag was none", []string{"<thi"}, "", "<thi"},
		{"two thoughts before the answer", []string{"<think>a</think>\n<think>b</think>c"}, "ab", "\nc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var thought, text strings.Builder
			var kinds []llm.StreamEventKind
			sink := splitThinking(func(ev agent.AgentEvent) {
				switch ev.Stream.Kind {
				case llm.StreamEventReasoningDelta:
					thought.WriteString(ev.Stream.Content)
				case llm.StreamEventMessageDelta:
					text.WriteString(ev.Stream.Content)
				default:
					kinds = append(kinds, ev.Stream.Kind)
				}
			})
			for _, c := range tc.chunks {
				sink(agent.AgentEvent{Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: c}})
			}
			sink(agent.AgentEvent{Stream: llm.StreamEvent{Kind: llm.StreamEventDone}})
			if thought.String() != tc.thought || text.String() != tc.text {
				t.Errorf("thought %q, text %q; want %q, %q", thought.String(), text.String(), tc.thought, tc.text)
			}
			if len(kinds) != 1 {
				t.Errorf("other events = %v", kinds)
			}
			// The next call starts anew.
			sink(agent.AgentEvent{Stream: llm.StreamEvent{Kind: llm.StreamEventMessageDelta, Content: "<think>x</think>y"}})
			if !strings.HasSuffix(thought.String(), "x") || !strings.HasSuffix(text.String(), "y") {
				t.Errorf("after the end: thought %q, text %q", thought.String(), text.String())
			}
		})
	}
}
