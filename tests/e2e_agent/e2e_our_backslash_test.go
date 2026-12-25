package e2e_agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// answersLLM gives its answers in order and keeps what each request answers the
// last one with.
type answersLLM struct {
	answers []llm.Message
	last    []string
}

func (s *answersLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *answersLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	n := len(s.last)
	at := len(req.Messages) - 1
	for strings.HasPrefix(req.Messages[at].Content, "<working_state>") {
		at--
	}
	s.last = append(s.last, req.Messages[at].Content)
	return &llm.CompleteResponse{Message: s.answers[min(n, len(s.answers)-1)]}, nil
}

// A model copies the backslash into the search of an edit, then into one of
// final.patches. Each answer says what is wrong, and the edit without it goes through.
func TestSearchWithOurBackslash_E2E(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "page.html")
	if err := os.WriteFile(path, []byte("<div>\n</div>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	final := func(search string) llm.Message {
		return llm.Message{Role: llm.RoleAssistant, Content: `{"patches":[{"type":"file.search_replace","path":"page.html","search":"` + search + `","replace":"<p></p>"}]}`}
	}
	client := &answersLLM{answers: []llm.Message{
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "e", Type: "function", Function: llm.ToolCallFunc{
			Name: "edit", Arguments: llm.ToolArguments(`{"path":"page.html","search":"<\\/div>","replace":"<p></p>"}`)}}}},
		final(`<\\/div>`),
		final(`</div>`),
	}}
	ag, err := agent.New(client, v, tr, agent.Options{Mode: agent.ModeBuild, MaxSteps: 6, Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ag.Run(context.Background(), nil, "put a paragraph into page.html"); err != nil {
		t.Fatal(err)
	}
	if len(client.last) != 3 {
		t.Fatalf("%d requests: %q", len(client.last), client.last)
	}
	for i, way := range []string{"edit", "final.patches"} {
		if !strings.Contains(client.last[i+1], "without the backslash that this program adds") {
			t.Errorf("the answer to %s: %s", way, client.last[i+1])
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "<div>\n<p></p>\n" {
		t.Errorf("the file: %q", got)
	}
}
