package skillrun

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/llm"
)

// oneCallLLM makes one tool call and keeps what it was offered and answered.
type oneCallLLM struct {
	tool, args string
	offered    string
	result     string
}

func (l *oneCallLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *oneCallLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	for _, m := range req.Messages {
		if m.Role == llm.RoleTool {
			l.result = m.Content
			return finalStep("done")()
		}
	}
	l.offered = " " + toolNames(req.Tools) + " "
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
		ID: "c", Type: "function", Function: llm.ToolCallFunc{Name: l.tool, Arguments: llm.ToolArguments(l.args)},
	}}}}, nil
}

type answers struct {
	yes   bool
	asked int
}

func (a *answers) RequestPermission(context.Context, agent.PermissionRequest) (agent.PermissionResponse, error) {
	a.asked++
	return agent.PermissionResponse{Approved: a.yes}, nil
}

const sayRan = `{"command":"echo it-ran"}`

// callFrom runs a skill with the listed tools whose model makes one call, as a
// skill and as a workflow stage.
func callFrom(t *testing.T, listed []string, tool, args string, who *answers, set func(*Config), check func(t *testing.T, l *oneCallLLM)) {
	t.Helper()
	for _, door := range []string{"skill", "stage"} {
		t.Run(door, func(t *testing.T) {
			l := &oneCallLLM{tool: tool, args: args}
			r, _ := newSkillRunner(t, l, func(c *Config) {
				tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = tr.Close() })
				c.Runner = tr
				c.Skills = []*skills.Skill{{Name: "writer", Body: "x", Tools: listed}}
				if who != nil {
					who.asked = 0
					c.PermissionRequester = who
				}
				if set != nil {
					set(c)
				}
			})
			var err error
			if door == "skill" {
				_, err = r.InvokeSkill(context.Background(), "writer", "run it")
			} else {
				_, err = r.InvokeStage(context.Background(), workflow.StageCall{StageID: "s", Attempt: 1, Skill: "writer", Query: "run it"})
			}
			if err != nil {
				t.Fatal(err)
			}
			check(t, l)
		})
	}
}

func rules(tool string) func(*Config) {
	return func(c *Config) { c.Cfg.Permissions.Rules = []config.PermissionRule{{Tool: tool, Action: "allow"}} }
}

func refused(result string) bool {
	var out struct{ Status string }
	_ = json.Unmarshal([]byte(result), &out)
	return out.Status == "denied"
}

// A skill that lists bash asks the user about each command, as a build turn
// does, when the run has no consent of its own.
func TestASkillThatListsBashAsksTheUser(t *testing.T) {
	for _, yes := range []bool{true, false} {
		who := &answers{yes: yes}
		callFrom(t, []string{"read", "bash"}, "bash", sayRan, who, nil, func(t *testing.T, l *oneCallLLM) {
			if who.asked != 1 || strings.Contains(l.result, `"stdout":"it-ran`) != yes || refused(l.result) == yes {
				t.Errorf("yes=%v: asked %d: %s", yes, who.asked, l.result)
			}
			if !strings.Contains(l.offered, "bash") {
				t.Errorf("bash is not offered: %s", l.offered)
			}
		})
	}
}

// The user's yes is asked for commands. What does not ask stays off the list
// and says which consent it needs.
func TestASkillsToolWithoutConsentSaysWhatItNeeds(t *testing.T) {
	rows := []struct {
		tool, args, flag string
		who              *answers
	}{
		{"bash", sayRan, "--allow-exec", nil},
		{"git.commit", `{"message":"m"}`, "--allow-exec", &answers{yes: true}},
		{"webfetch", `{"url":"http://127.0.0.1:1/"}`, "--allow-web", &answers{yes: true}},
	}
	for _, row := range rows {
		callFrom(t, []string{"read", row.tool}, row.tool, row.args, row.who, nil, func(t *testing.T, l *oneCallLLM) {
			if !refused(l.result) || !strings.Contains(l.result, row.flag) || !strings.Contains(l.result, row.tool+" ") {
				t.Errorf("%s: %s", row.tool, l.result)
			}
			if row.who != nil && row.who.asked != 0 {
				t.Errorf("%s: asked %d", row.tool, row.who.asked)
			}
			if strings.Contains(l.offered, row.tool) {
				t.Errorf("%s is offered: %s", row.tool, l.offered)
			}
		})
	}
}

// An allow rule is consent for a tool the skill lists.
func TestAnAllowRuleCoversWhatTheSkillLists(t *testing.T) {
	callFrom(t, []string{"read", "bash"}, "bash", sayRan, nil, rules("bash"), func(t *testing.T, l *oneCallLLM) {
		if !strings.Contains(l.result, `"stdout":"it-ran`) || !strings.Contains(l.offered, "bash") {
			t.Errorf("offered %s: %s", l.offered, l.result)
		}
	})
	// Loopback: the fetcher refuses it, so nothing touches the network.
	callFrom(t, []string{"read", "webfetch"}, "webfetch", `{"url":"http://127.0.0.1:1/"}`, nil, rules("webfetch"), func(t *testing.T, l *oneCallLLM) {
		if refused(l.result) || !strings.Contains(l.offered, "webfetch") {
			t.Errorf("offered %s: %s", l.offered, l.result)
		}
	})
}

// Neither a rule nor a yes gives a skill a tool it does not list.
func TestASkillWithoutBashIsNotGivenIt(t *testing.T) {
	who := &answers{yes: true}
	for _, tool := range []string{"bash", "bash.output", "webfetch"} {
		callFrom(t, []string{"read"}, tool, `{"command":"echo it-ran","url":"http://127.0.0.1:1/","bg_id":"x"}`, who, rules("*"), func(t *testing.T, l *oneCallLLM) {
			if !refused(l.result) || !strings.Contains(l.result, "not in your tool list") || who.asked != 0 {
				t.Errorf("%s: asked %d: %s", tool, who.asked, l.result)
			}
		})
	}
}
