package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
)

const push = `{"command":"git","args":["push"]}`

// A client in auto mode, or told "always", answers the ordinary questions of a
// tool itself. A risk question it has to show.
func TestAccess_RiskIsNotAnsweredByAuto(t *testing.T) {
	askRule := []config.PermissionRule{{Tool: "*", Action: "ask"}}
	cases := map[string]struct {
		opts        Options
		tool, input string
	}{
		"auto, bash":                {Options{AllowExec: true, Access: permission.AccessAuto}, "bash", push},
		"full, bash":                {Options{AllowExec: true, Access: permission.AccessFull}, "bash", push},
		"ask, bash":                 {Options{Access: permission.AccessAsk}, "bash", push},
		"full, git.push":            {Options{AllowExec: true, Access: permission.AccessFull}, "git.push", `{}`},
		"full, gh.pr.create":        {Options{AllowExec: true, Access: permission.AccessFull}, "gh.pr.create", `{"title":"t"}`},
		"auto, web":                 {Options{AllowExec: true, Access: permission.AccessAuto}, "websearch", `{"query":"q"}`},
		"a rule asks about bash":    {Options{AllowExec: true, Access: permission.AccessAuto, PermissionRules: askRule}, "bash", push},
		"a rule asks about sending": {Options{AllowExec: true, Access: permission.AccessFull, PermissionRules: askRule}, "git.push", `{}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := &autoClient{}
			tc.opts.PermissionRequester, tc.opts.Mode = client, ModeBuild
			got := runCalls(t, tc.opts, toolCall("c1", tc.tool, tc.input))["c1"]
			if !strings.Contains(got, `"status":"denied"`) {
				t.Errorf("the call ran without the person: %s", got)
			}
			if len(client.asked) != 1 || client.asked[0].Kind != "risk" || client.asked[0].Reason == "" {
				t.Errorf("asked %+v", client.asked)
			}
		})
	}
}

// Someone else's text, orchestra.gates and an MCP server's tools are asked
// about at every level as they are without one.
func TestAccess_NeverLoosens(t *testing.T) {
	levels := map[permission.Access]bool{permission.AccessAsk: false, permission.AccessAuto: true, permission.AccessFull: true}
	for level, exec := range levels {
		t.Run(string(level), func(t *testing.T) {
			no := &scriptedRequester{}
			got := runTainted(t, Options{Access: level, AllowExec: exec, PermissionRequester: no},
				toolCall("r1", mcpRead, `{}`), toolCall("hi", "bash", echo), toolCall("push", "bash", push), toolCall("w1", mcpWrite, `{}`))
			var kinds []string
			for _, q := range no.asked {
				kinds = append(kinds, q.Kind)
			}
			if strings.Join(kinds, " ") != "taint taint mcp.tool" {
				t.Errorf("asked %q", kinds)
			}
			for _, id := range []string{"hi", "push", "w1"} {
				if !strings.Contains(got[id], "denied") {
					t.Errorf("%s ran: %s", id, got[id])
				}
			}

			deny := []config.PermissionRule{{Tool: "bash", Action: "deny"}}
			yes := &scriptedRequester{approve: true}
			if got := runCalls(t, Options{Mode: ModeBuild, Access: level, AllowExec: exec, PermissionRequester: yes, PermissionRules: deny},
				toolCall("c", "bash", echo))["c"]; !strings.Contains(got, "denied") || len(yes.asked) != 0 {
				t.Errorf("a deny rule: asked %d, %s", len(yes.asked), got)
			}
			if !exec {
				return // git.push is not offered
			}
			gate := &declining{}
			got = runCalls(t, Options{Mode: ModeBuild, Access: level, AllowExec: exec, PermissionRequester: yes,
				HumanGates: map[string]bool{"git_push": true}, QuestionAsker: gate}, toolCall("c", "git.push", `{}`))
			if gate.asked != 1 || !strings.Contains(got["c"], "git_push") {
				t.Errorf("the gate on git.push: asked %d, %s", gate.asked, got["c"])
			}
		})
	}
}

// An allow rule is the user's yes to a command in a turn that read someone
// else's text. It still does not answer for sending something outside.
func TestAccess_ARuleAnswersForTheTextAndNotForTheRisk(t *testing.T) {
	no := &scriptedRequester{}
	got := runTainted(t, Options{Access: permission.AccessFull, AllowExec: true, PermissionRequester: no,
		PermissionRules: []config.PermissionRule{{Tool: "bash", Action: "allow"}}},
		toolCall("r1", mcpRead, `{}`), toolCall("hi", "bash", echo), toolCall("push", "bash", push))
	if strings.Contains(got["hi"], "denied") || !strings.Contains(got["push"], "denied") || len(no.asked) != 1 {
		t.Errorf("asked %+v: %+v", no.asked, got)
	}
}

// A mode that has no web tool or no shell is not given one by the question.
func TestAccess_AskingOffersNothingTheModeDoesNotHave(t *testing.T) {
	yes := &scriptedRequester{approve: true}
	for _, tool := range []struct{ name, input string }{{"webfetch", `{"url":"http://127.0.0.1:1/"}`}, {"bash", echo}} {
		got := runCalls(t, Options{Mode: ModePlan, Access: permission.AccessAsk, PermissionRequester: yes}, toolCall("c", tool.name, tool.input))["c"]
		if offered := offeredIn(t, Options{Mode: ModePlan, Access: permission.AccessAsk, PermissionRequester: yes}, tool.name); offered != !strings.Contains(got, "denied") {
			t.Errorf("%s: offered %v, answered %s", tool.name, offered, got)
		}
	}
}

func offeredIn(t *testing.T, opts Options, name string) bool {
	t.Helper()
	tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return (&Agent{opts: opts, tools: tr}).offersTool(name)
}

// The yes to a rule that asks is the yes to the call: bash was asked about a
// second time, and webfetch was refused for want of consent.
func TestAskRule_AsksOnce(t *testing.T) {
	rules := []config.PermissionRule{{Tool: "bash", Action: "ask"}, {Tool: "webfetch", Action: "ask"}}
	for _, level := range []permission.Access{"", permission.AccessAsk, permission.AccessAuto} {
		for tool, input := range map[string]string{"bash": push, "webfetch": `{"url":"http://127.0.0.1:1/"}`} {
			yes := &scriptedRequester{approve: true}
			got := runCalls(t, Options{Mode: ModeBuild, Access: level, AllowExec: level.Acts(), PermissionRequester: yes, PermissionRules: rules},
				toolCall("c", tool, input))["c"]
			if len(yes.asked) != 1 || strings.Contains(got, `"status":"denied"`) {
				t.Errorf("%s at %q: asked %d times, %s", tool, level, len(yes.asked), got)
			}
			no := &scriptedRequester{}
			got = runCalls(t, Options{Mode: ModeBuild, Access: level, AllowExec: level.Acts(), PermissionRequester: no, PermissionRules: rules},
				toolCall("c", tool, input))["c"]
			if len(no.asked) != 1 || !strings.Contains(got, `"status":"denied"`) {
				t.Errorf("%s at %q after a no: asked %d times, %s", tool, level, len(no.asked), got)
			}
		}
	}
}

// declining is a user who says no to every question.
type declining struct{ asked int }

func (d *declining) Ask(_ context.Context, qs []tools.QuestionItem) ([]string, error) {
	d.asked++
	return make([]string, len(qs)), nil
}

// A yes given after someone else's text is the person's yes to this very call:
// the level does not ask for it a second time.
func TestAccess_ATaintedTurnAsksOnce(t *testing.T) {
	for level, input := range map[permission.Access]string{
		permission.AccessAuto: `{"command":"rm -rf nothing-here"}`,
		permission.AccessFull: `{"command":"git push nowhere-at-all"}`,
	} {
		yes := &scriptedRequester{approve: true}
		got := runTainted(t, Options{Access: level, AllowExec: true, PermissionRequester: yes},
			toolCall("r1", mcpRead, `{}`), toolCall("c", "bash", input))
		if len(yes.asked) != 1 || yes.asked[0].Kind != "taint" {
			t.Errorf("%s: asked %+v", level, yes.asked)
		}
		if strings.Contains(got["c"], `"status":"denied"`) {
			t.Errorf("%s: refused after the yes: %s", level, got["c"])
		}
	}
}

// failing is a client that cannot be reached.
type failing struct{}

func (failing) RequestPermission(context.Context, PermissionRequest) (PermissionResponse, error) {
	return PermissionResponse{}, errors.New("no client")
}

// At ask every command is the person's to allow. With nobody to ask the exec
// allowlist, which decides without a level, does not take their place.
func TestAccess_TheAllowlistDoesNotAnswerAtAsk(t *testing.T) {
	for name, requester := range map[string]PermissionRequester{"nobody": nil, "unreachable": failing{}} {
		for _, level := range []permission.Access{permission.AccessAsk, ""} {
			got := runCalls(t, Options{Mode: ModeBuild, Access: level, ExecAllow: []string{"echo"}, PermissionRequester: requester},
				toolCall("c", "bash", echo))["c"]
			refused := strings.Contains(got, `"status":"denied"`)
			if refused != (level == permission.AccessAsk) || (refused && !strings.Contains(got, "no one to ask")) {
				t.Errorf("%s, level %q: %s", name, level, got)
			}
		}
	}
}

// Every tool toolspec leaves to the call's arguments is judged by them.
func TestAccess_EveryRiskByCallIsJudged(t *testing.T) {
	for _, s := range toolspec.All() {
		if s.Risk != toolspec.RiskByCall {
			continue
		}
		if _, why := callRisk(s.Name, []byte(`{"command":"echo hi"}`)); strings.Contains(why, "not known") {
			t.Errorf("%s: %s", s.Name, why)
		}
	}
}

// Only an MCP server's tool has a question of its own. Any other name toolspec
// does not know is asked about.
func TestAccess_ANameOutsideToolspecIsNotHarmless(t *testing.T) {
	if risk, _ := callRisk("mcp:fs:read_file", nil); risk != execpolicy.RiskNone {
		t.Errorf("an MCP tool: %v", risk)
	}
	for _, name := range []string{"fs.apply_ops", "no.such.tool", "mcp"} {
		if risk, why := callRisk(name, nil); risk != execpolicy.RiskChange || !strings.Contains(why, "not known") {
			t.Errorf("%s: %v (%s)", name, risk, why)
		}
	}
}

// A made-up name is answered as without a level, and nobody is asked about it.
func TestAccess_ANameThatIsNoToolIsNotAskedAbout(t *testing.T) {
	for _, level := range []permission.Access{permission.AccessAsk, permission.AccessAuto, permission.AccessFull} {
		yes := &scriptedRequester{approve: true}
		got := runCalls(t, Options{Mode: ModeBuild, Access: level, PermissionRequester: yes}, toolCall("c", "file.replace_everything", `{}`))["c"]
		if len(yes.asked) != 0 || !strings.Contains(got, "unknown tool") {
			t.Errorf("%s: asked %+v: %s", level, yes.asked, got)
		}
	}
}

// What bash started may be read and stopped at a level too, when bash could
// have been allowed: a rule is no consent there.
func TestAccess_BashOutputGoesWithBash(t *testing.T) {
	rule := []config.PermissionRule{{Tool: "bash", Action: "allow"}}
	for level, runs := range map[permission.Access]bool{permission.AccessAsk: false, permission.AccessAuto: true} {
		o := Options{Mode: ModeBuild, Access: level, AllowExec: level.Acts(), PermissionRules: rule}
		got := runCalls(t, o, toolCall("c", "bash.output", `{"bg_id":"none"}`))["c"]
		if ran := !strings.Contains(got, `"status":"denied"`); ran != runs {
			t.Errorf("%s: %s", level, got)
		}
	}
}
