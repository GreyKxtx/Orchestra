package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
)

type slowWait struct{}

func (slowWait) Call(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
	permission.MarkWait(ctx)
	time.Sleep(60 * time.Millisecond)
	return json.RawMessage(`{"ok":true}`), nil
}

// The log keeps how long a call was open, also when the event leaves it out
// because part of it was the person's.
func TestToolLog_ACallThatWaitedKeepsItsTime(t *testing.T) {
	root, tr := projectWith(t, nil)
	tr.SetMCPCaller(slowWait{})
	log := runSteps(t, context.Background(), tr, Options{
		Mode:            ModeBuild,
		AgentLogger:     llm.NewLogger(root),
		PermissionRules: []config.PermissionRule{{Tool: "mcp:s:*", Action: "allow"}},
		ExtraTools:      []llm.ToolDef{{Type: "function", Function: llm.ToolFunctionDef{Name: "mcp:s:ask"}}},
	}, step(toolCall("a", "mcp:s:ask", `{}`)))
	if ms := log.one(t, llm.StreamEventToolCallCompleted, "a").Call.DurationMS; ms != nil {
		t.Errorf("the event says %d ms", *ms)
	}
	f, err := os.Open(filepath.Join(root, ".orchestra", "llm_log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	found := false
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e llm.LLMLogEntry
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Event == "tool_result" && e.ToolName == "mcp:s:ask" {
			found = true
			if e.DurationMS < 50 {
				t.Errorf("the log says %d ms", e.DurationMS)
			}
		}
	}
	if !found {
		t.Error("the call is not in the log")
	}
}
