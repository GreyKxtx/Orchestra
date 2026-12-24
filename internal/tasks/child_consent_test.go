package tasks

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// A subagent has nobody to ask. An allow rule still covers the bash its role or
// its agents: entry names; without one the refusal says which consent is
// missing, and a list without bash gets it from no rule.
func TestChild_AnAllowRuleCoversItsOwnToolsOnly(t *testing.T) {
	allow := []config.PermissionRule{{Tool: "bash", Action: "allow"}}
	for name, row := range map[string]struct {
		who   string
		rules []config.PermissionRule
		runs  bool
		says  string
	}{
		"listed, a rule":     {"runner", allow, true, ""},
		"listed, no rule":    {"runner", nil, false, "--allow-exec"},
		"a role, a rule":     {"debug", allow, true, ""},
		"not listed, a rule": {"reader", allow, false, "not in your tool list"},
	} {
		t.Run(name, func(t *testing.T) {
			m := &scriptLLM{}
			m.reply = func(req llm.CompleteRequest) llm.Message {
				if steps(req) == 0 {
					return callTool("bash", map[string]string{"command": "echo it-ran"})
				}
				return finish("done")
			}
			r, _ := newAgencyRunner(t, m, ChildAgentConfig{
				Agency:   agencyOn(),
				Settings: &app.Settings{PermissionRules: row.rules},
				Agents:   []AgentProfile{{Name: "runner", Tools: []string{"read", "bash"}}, {Name: "reader", Tools: []string{"read"}}},
			})
			r.toolRunner.SetDryRun(false)
			spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "RUN-GOAL", SubagentType: row.who})
			reqs := m.requests("RUN-GOAL")
			var result string
			for _, msg := range reqs[len(reqs)-1].Messages {
				if msg.Role == llm.RoleTool {
					result += msg.Content
				}
			}
			if denied := strings.Contains(result, `"status":"denied"`); denied == row.runs || !strings.Contains(result, row.says) {
				t.Errorf("%s", result)
			}
		})
	}
}
