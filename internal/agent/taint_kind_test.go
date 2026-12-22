package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// autoClient is a client in auto mode, or one whose user said "shell ·
// always": it answers the shell consent and a rule's question about a tool
// itself, and shows the user anything else — here a user who says no.
type autoClient struct{ asked []PermissionRequest }

func (r *autoClient) RequestPermission(_ context.Context, req PermissionRequest) (PermissionResponse, error) {
	r.asked = append(r.asked, req)
	return PermissionResponse{Approved: req.Kind == "" || req.Kind == "exec" || req.Kind == req.Tool}, nil
}

// The question a tainted turn asks had the kind of the ordinary shell consent,
// so a client in auto mode answered it and the page's command ran unseen.
func TestTaint_AutoModeDoesNotAnswerForTheUser(t *testing.T) {
	ask := func(tool string) []config.PermissionRule {
		return []config.PermissionRule{{Tool: tool, Pattern: "*", Action: "ask"}}
	}
	cases := map[string]struct {
		opts        Options
		tool, input string
	}{
		"bash on blanket consent":     {Options{AllowExec: true}, "bash", echo},
		"bash asked about each time":  {Options{}, "bash", echo},
		"bash on the allowlist":       {Options{ExecAllow: []string{"echo"}}, "bash", echo},
		"bash under a rule that asks": {Options{AllowExec: true, PermissionRules: ask("bash")}, "bash", echo},
		"push":                        {Options{AllowExec: true}, "git.push", `{}`},
		"push under a rule that asks": {Options{AllowExec: true, PermissionRules: ask("git.push")}, "git.push", `{}`},
		"pull request":                {Options{AllowExec: true}, "gh.pr.create", `{"title":"t"}`},
		"pull request under a rule":   {Options{AllowExec: true, PermissionRules: ask("gh.pr.create")}, "gh.pr.create", `{"title":"t"}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := &autoClient{}
			tc.opts.PermissionRequester = client
			got := runTainted(t, tc.opts, toolCall("r1", mcpRead, `{}`), toolCall("c1", tc.tool, tc.input))
			if !strings.Contains(got["c1"], "denied") {
				t.Errorf("the call ran without the user: %s", got["c1"])
			}
			if len(client.asked) != 1 {
				t.Fatalf("asked %d times, want once: %+v", len(client.asked), client.asked)
			}
			q := client.asked[0]
			if q.Kind != "taint" || q.Tool != tc.tool || !strings.Contains(q.Description, "untrusted text ("+mcpRead+")") || !strings.Contains(q.Reason, "untrusted text") {
				t.Errorf("the question does not say what it is: %+v", q)
			}
		})
	}
}

// Before anything untrusted is read the questions are the ordinary ones, and
// one yes is enough after.
func TestTaint_TheKindIsForTheTaintedTurnOnly(t *testing.T) {
	req := &scriptedRequester{approve: true}
	got := runTainted(t, Options{PermissionRequester: req},
		toolCall("b0", "bash", echo), toolCall("r1", mcpRead, `{}`), toolCall("b1", "bash", echo))
	if len(req.asked) != 2 || req.asked[0].Kind != "" || req.asked[1].Kind != "taint" {
		t.Fatalf("asked %+v", req.asked)
	}
	for _, id := range []string{"b0", "b1"} {
		if strings.Contains(got[id], "denied") || strings.Contains(got[id], "consent") {
			t.Errorf("%s did not run after the user's yes: %s", id, got[id])
		}
	}
}
