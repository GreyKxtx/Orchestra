package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

func truncatingLoop(t *testing.T, client llm.Client) (*turnLoop, *lifecycleRecorder) {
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
	rec := &lifecycleRecorder{}
	a, err := New(client, v, runner, Options{MaxPromptBytes: 50 * 1024, CompactThresholdPct: 60, HooksRunner: rec})
	if err != nil {
		t.Fatal(err)
	}
	return a.newTurnLoop(context.Background(), "hello"), rec
}

// A hook that archives the transcript hears of a truncation before the history
// is gone, and the turn knows its history array was rewritten.
func TestCompact_TruncationWithoutASummaryTellsTheHookAndMarksTheRewrite(t *testing.T) {
	client := &pressureLLM{summary: "summary placeholder"}
	loop, rec := truncatingLoop(t, client)
	history := []llm.Message{asked("hello")}
	history = append(history, toolStepOf("big-a", 30_000)...)
	history = append(history, toolStepOf("big-b", 30_000)...)

	out, err := loop.compact(history)
	if err != nil {
		t.Fatal(err)
	}
	if client.compacted != 0 || historyBytes(out) >= historyBytes(history) {
		t.Fatalf("want a truncation and no summary: %d summaries, %d bytes", client.compacted, historyBytes(out))
	}
	if len(rec.events) != 1 || rec.events[0] != "pre_compact" {
		t.Fatalf("want one pre_compact, got %v", rec.events)
	}
	if want := fmt.Sprintf(`"messages":%d`, len(history)); !strings.Contains(rec.payloads[0], want) {
		t.Errorf("the hook should hear of the history as it was (%s), got %s", want, rec.payloads[0])
	}
	if !loop.historyRewritten {
		t.Error("the history is not marked rewritten")
	}
}

// The summary that failed has told the hook already.
func TestCompact_TruncationAfterAFailedSummaryTellsTheHookOnce(t *testing.T) {
	client := &failsOnce{}
	loop, rec := truncatingLoop(t, client)
	history := []llm.Message{asked("hello")}
	for i := range 28 {
		history = append(history, toolStepOf(fmt.Sprint("old-", i), 2000)...)
	}

	out, err := loop.compact(history)
	if err != nil {
		t.Fatal(err)
	}
	if client.asked != 1 || historyBytes(out) >= historyBytes(history) {
		t.Fatalf("want one failed summary and a truncation: asked %d, %d bytes", client.asked, historyBytes(out))
	}
	if len(rec.events) != 1 {
		t.Fatalf("want one pre_compact, got %v", rec.events)
	}
}

// With nothing to drop there is nothing to tell.
func TestTruncate_NothingToDropTellsNobody(t *testing.T) {
	for name, history := range map[string][]llm.Message{
		"within the limit":    append([]llm.Message{asked("hello")}, toolStepOf("a", 2000)...),
		"too short to be cut": {asked("hello"), {Role: llm.RoleAssistant, Content: strings.Repeat("a", 60_000)}},
	} {
		t.Run(name, func(t *testing.T) {
			loop, rec := truncatingLoop(t, &pressureLLM{})
			out := loop.truncate(history)
			if historyBytes(out) != historyBytes(history) {
				t.Fatalf("something was dropped: %d bytes", historyBytes(out))
			}
			if len(rec.events) != 0 || loop.historyRewritten {
				t.Errorf("events %v, rewritten %v", rec.events, loop.historyRewritten)
			}
		})
	}
}
