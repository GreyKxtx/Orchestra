package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// A rule names a file. A model that spells the path another way — or returns
// the change in its final answer instead of a tool call — means the same file
// and gets the same answer.
func TestPermissionRules_AFileIsTheSameHoweverItIsSpelled(t *testing.T) {
	deny := []config.PermissionRule{
		{Tool: "write", Pattern: "config/*", Action: "deny"},
		{Tool: "write", Pattern: "docs/*", Action: "allow"},
		{Tool: "bash", Pattern: "rm *", Action: "deny"},
	}
	ag, tr := newTestAgent(t, &toolCallSequenceLLM{}, Options{AllowExec: true, PermissionRules: deny})
	verdict := func(name, input string) string {
		return ag.gatePermissionRules(context.Background(), &gateCall{name: name, input: json.RawMessage(input)}, nil)
	}
	abs, _ := json.Marshal(filepath.Join(tr.WorkspaceRoot(), "config", "prod.yml"))
	refused := map[string]string{
		`{"path":"config/prod.yml","content":""}`:         "write",
		`{"path":"./config/prod.yml","content":""}`:       "write",
		`{"path":"src/../config//prod.yml","content":""}`: "write",
		`{"path":" config/prod.yml ","content":""}`:       "write",
		`{"path":` + string(abs) + `,"content":""}`:       "write",
		`{"Path":"config/prod.yml","content":""}`:         "write",
		`{"Command":"rm -rf build"}`:                      "bash",
		`{"command":"ls","COMMAND":"rm -rf build"}`:       "bash",
	}
	if runtime.GOOS == "windows" {
		refused[`{"path":"Config/Prod.yml","content":""}`] = "write"
		refused[`{"path":"config\\prod.yml","content":""}`] = "write"
		refused[`{"path":"config./prod.yml","content":""}`] = "write"
	}
	for input, name := range refused {
		if verdict(name, input) == "" {
			t.Errorf("%s %s passed a rule that denies it", name, input)
		}
	}
	c := &gateCall{name: "write", input: json.RawMessage(`{"path":"docs/../config.yml","content":""}`)}
	ag.gatePermissionRules(context.Background(), c, nil)
	if c.userApproved {
		t.Error("an allow rule for docs/* covered a file outside docs")
	}
}

func TestPermissionRules_HoldForFinalPatches(t *testing.T) {
	for action, patch := range map[string]string{
		"deny": `{"type":"file.write_atomic","path":"config/new.yml","content":"x\n"}`,
		"ask":  `{"type":"file.write_atomic","path":"./config/new.yml","content":"x\n"}`,
	} {
		t.Run(action, func(t *testing.T) {
			llmClient := &toolCallSequenceLLM{responses: []*llm.CompleteResponse{
				{Message: llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[` + patch + `]}}`}},
				{Message: llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}},
			}}
			ag, tr := newTestAgent(t, llmClient, Options{Mode: ModeBuild, Apply: true,
				PermissionRules: []config.PermissionRule{{Tool: "write", Pattern: "config/*", Action: action}}})
			history, res, err := ag.Run(context.Background(), nil, "go")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(tr.WorkspaceRoot(), "config", "new.yml")); err == nil {
				t.Errorf("the final answer wrote a file the rules %s", action)
			}
			if len(res.Patches) != 0 {
				t.Errorf("patches went through: %+v", res.Patches)
			}
			var said string
			for _, m := range history {
				said += m.Content + "\n"
			}
			if !strings.Contains(said, "final.patches refused") {
				t.Error("the model was not told why")
			}
		})
	}
}
