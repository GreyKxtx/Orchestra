package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/llm"
)

type boundaryLLM struct {
	answers []llm.Message
	last    []llm.Message
}

func (b *boundaryLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (b *boundaryLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	b.last = req.Messages
	m := llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}
	if len(b.answers) > 0 {
		m, b.answers = b.answers[0], b.answers[1:]
	}
	return &llm.CompleteResponse{Message: m}, nil
}

// The refusal reaches the model with what it says, by a tool and by a final;
// and so does the word that nothing could be judged.
func TestBoundaryRefusalReachesTheModel(t *testing.T) {
	const text = "import { k } from '../secret/k';\n"
	args, _ := json.Marshal(map[string]any{"path": "ui/a.ts", "content": text, "must_not_exist": true})
	patch, _ := json.Marshal(map[string]any{"type": "final", "final": map[string]any{"patches": []any{
		map[string]any{"type": "file.write_atomic", "path": "ui/b.ts", "content": text, "conditions": map[string]any{"must_not_exist": true}}}}})
	final := llm.Message{Role: llm.RoleAssistant, Content: string(patch)}
	write := llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "w", Type: "function", Function: llm.ToolCallFunc{Name: "write", Arguments: args}}}}

	for _, judged := range []bool{true, false} {
		client := &boundaryLLM{answers: []llm.Message{write, final}}
		ag, tr := newTestAgent(t, client, Options{Mode: ModeBuild})
		tr.SetDryRun(true)
		tr.SetArchitecture(arch.Rules{Deny: []arch.Boundary{{From: "ui", To: "secret", Why: "keys stay"}}}, !judged)
		k := filepath.Join(tr.WorkspaceRoot(), "secret", "k.ts")
		if err := os.MkdirAll(filepath.Dir(k), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(k, []byte("export const k = 1;\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if judged {
			if err := tr.RebuildCKG(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		history, res, err := ag.Run(context.Background(), nil, "do it")
		if err != nil {
			t.Fatal(err)
		}
		if !judged {
			last := history[len(history)-1].Content
			if res.ApplyResponse == nil || !strings.Contains(res.ApplyResponse.Boundaries, "ui/b.ts") || !strings.Contains(last, "boundaries not checked in ui/b.ts") {
				t.Errorf("response %+v, last word %q", res.ApplyResponse, last)
			}
			continue
		}
		var byTool, byFinal string
		for _, m := range client.last {
			if m.Role == llm.RoleTool {
				byTool = m.Content
			}
			if strings.HasPrefix(m.Content, "final.patches refused") {
				byFinal = m.Content
			}
		}
		for rel, said := range map[string]string{"ui/a.ts:1": byTool, "ui/b.ts:1": byFinal} {
			for _, want := range []string{rel, "secret/k.ts", "keys stay", "propose to the person"} {
				if !strings.Contains(said, want) {
					t.Errorf("%q does not say %q", said, want)
				}
			}
			if strings.Contains(said, "Re-read") {
				t.Errorf("sent to read the file again: %q", said)
			}
		}
		if staged := tr.StagedOps(context.Background()); len(staged) != 0 {
			t.Errorf("staged: %+v", staged)
		}
	}
}
