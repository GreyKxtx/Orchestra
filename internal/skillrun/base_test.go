package skillrun

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// oneRequest finishes at once and keeps what it was asked.
type oneRequest struct{ req llm.CompleteRequest }

func (o *oneRequest) Plan(context.Context, string) (string, error) { return "{}", nil }

func (o *oneRequest) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	o.req = req
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "DONE"}}, nil
}

func (o *oneRequest) message(role llm.Role) string {
	for _, m := range o.req.Messages {
		if m.Role == role {
			return m.Content
		}
	}
	return ""
}

// task is the user turn without what the agent wraps around it.
func (o *oneRequest) task() string {
	_, rest, _ := strings.Cut(o.message(llm.RoleUser), "<user_query>\n")
	task, _, _ := strings.Cut(rest, "\n</user_query>")
	return task
}

func (o *oneRequest) tools() string {
	var out []string
	for _, d := range o.req.Tools {
		out = append(out, d.Function.Name)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func toolNames(defs []llm.ToolDef) string {
	return (&oneRequest{req: llm.CompleteRequest{Tools: defs}}).tools()
}

// A skill with base: build is the build agent with one more thing to mind: it
// keeps that agent's system prompt and tools, and the skill's text comes with
// the task. Without a base the text is the whole system prompt.
func TestRun_ASkillOnBuildKeepsItsPromptAndTools(t *testing.T) {
	run := func(s *skills.Skill, systemTxt string) *oneRequest {
		t.Helper()
		client := &oneRequest{}
		r, tr := newSkillRunner(t, client, func(c *Config) { c.Skills = []*skills.Skill{s} })
		if systemTxt != "" {
			if err := os.MkdirAll(filepath.Join(tr.WorkspaceRoot(), ".orchestra"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tr.WorkspaceRoot(), ".orchestra", "system.txt"), []byte(systemTxt), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.Run(context.Background(), s.Name, "fix a.go"); err != nil {
			t.Fatal(err)
		}
		return client
	}

	plain := run(&skills.Skill{Name: "plain", Body: "BE CAREFUL."}, "")
	if !strings.Contains(plain.message(llm.RoleSystem), "BE CAREFUL.") || plain.task() != "fix a.go" {
		t.Errorf("without a base:\n%s\n---\n%s", plain.message(llm.RoleSystem), plain.task())
	}
	if plain.tools() != toolNames(tools.ListToolsForChild()) {
		t.Errorf("without a base or tools a skill reads and does not write, got %s", plain.tools())
	}

	based := run(&skills.Skill{Name: "based", Base: skills.BaseBuild, Body: "BE CAREFUL."}, "")
	if system := based.message(llm.RoleSystem); strings.Contains(system, "BE CAREFUL.") || len(system) < 1000 {
		t.Errorf("the system prompt is not build's:\n%s", system)
	}
	if got := based.task(); got != "BE CAREFUL.\n\nfix a.go" {
		t.Errorf("user turn = %q", got)
	}
	if based.tools() != toolNames(tools.ListTools(tools.Capabilities{})) {
		t.Errorf("tools = %s, want build's", based.tools())
	}

	around := run(&skills.Skill{Name: "around", Base: skills.BaseBuild, Body: "Task: $ARGUMENTS\n\nBE CAREFUL.", Tools: []string{"read", "write"}}, "HOUSE RULES")
	if got := around.task(); got != "Task: fix a.go\n\nBE CAREFUL." {
		t.Errorf("user turn = %q, want the task where the body puts it, once", got)
	}
	if !strings.Contains(around.message(llm.RoleSystem), "HOUSE RULES") {
		t.Error(".orchestra/system.txt does not hold for a skill on build")
	}
	if around.tools() != "read write" {
		t.Errorf("tools = %s, want the ones it names", around.tools())
	}
}
