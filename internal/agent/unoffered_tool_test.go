package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/roles"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

func applyOps(path string) string {
	return `{"ops":[{"op":"file.write_atomic","path":"` + path + `","content":"x\n"}],"dry_run":false}`
}

// What the runner dispatches for its own use is no tool of the model: naming
// it changes nothing, whatever the turn may do and however it is spelled.
func TestUnofferedRuntimeEntryChangesNothing(t *testing.T) {
	const record = ".orchestra/decisions.md"
	read := []llm.ToolDef{}
	for _, d := range tools.ListTools(tools.Capabilities{}) {
		if d.Function.Name == "read" {
			read = append(read, d)
		}
	}
	rows := map[string]Options{
		"build":                   {Mode: ModeBuild},
		"build, apply":            {Mode: ModeBuild, Apply: true, AllowExec: true, AllowWeb: true, AllowBrowser: true},
		"no mode":                 {},
		"the read-only mode":      {Mode: ModeAsk},
		"plan":                    {Mode: ModePlan},
		"a child":                 {Mode: ModeExplore, IsChild: true},
		"a skill or custom agent": {Mode: ModeBuild, CustomTools: read},
		"deny rules": {Mode: ModeBuild, PermissionRules: []config.PermissionRule{
			{Tool: "write", Action: "deny"}, {Tool: "edit", Action: "deny"}}},
		"an allow rule": {Mode: ModeBuild, PermissionRules: []config.PermissionRule{{Tool: "*", Action: "allow"}}},
	}
	for name, opts := range rows {
		t.Run(name, func(t *testing.T) {
			v, err := schema.NewValidator()
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			tr, err := tools.NewRunner(root, tools.RunnerOptions{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tr.Close() })
			client := &callsLLM{calls: []llm.ToolCall{
				toolCall("plain", "fs.apply_ops", applyOps("one.txt")),
				toolCall("spelled", " FS.Apply_Ops\n", applyOps("two.txt")),
				toolCall("record", "fs.apply_ops", applyOps(record)),
			}, results: map[string]string{}}
			opts.MaxSteps, opts.MaxDeniedToolRepeats = 4, 10
			opts.PermissionRequester = &scriptedRequester{approve: true}
			ag, err := New(client, v, tr, opts)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := ag.Run(context.Background(), nil, "look"); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"one.txt", "two.txt", record} {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err == nil {
					t.Errorf("%s was written", f)
				}
			}
			if got := client.results["plain"]; !strings.Contains(got, "not in your tool list") {
				t.Errorf("the answer: %s", got)
			}
		})
	}
}

// Two such calls beside each other, and beside reads, are refused one by one.
func TestUnofferedRuntimeEntryInOneStepWithReads(t *testing.T) {
	got := runCalls(t, Options{Mode: ModeBuild},
		toolCall("r1", "read", `{"path":"a.txt"}`), toolCall("w", "fs.apply_ops", applyOps("a.txt")), toolCall("r2", "read", `{"path":"b.txt"}`))
	if !strings.Contains(got["w"], "not in your tool list") || !strings.Contains(got["r1"], "hello") || !strings.Contains(got["r2"], "hello") {
		t.Errorf("%+v", got)
	}
}

// With every consent given, an agent runs exactly the tools on its list.
func TestEveryToolOutsideTheListIsRefused(t *testing.T) {
	names := []string{"fs.apply_ops"}
	for _, s := range toolspec.All() {
		if s.Name != "task_result" && s.Name != "mode_switch" { // their handlers answer
			names = append(names, s.Name)
		}
	}
	allow := []config.PermissionRule{{Tool: "*", Action: "allow"}}
	for _, spec := range roles.All() {
		if spec.Kind == roles.Internal {
			continue
		}
		for consent, opts := range map[string]Options{
			"every consent": {AllowExec: true, AllowWeb: true, AllowBrowser: true},
			"no consent":    {ExecAllow: []string{"echo"}, PermissionRules: allow, PermissionRequester: &scriptedRequester{approve: true}},
		} {
			opts.Mode = Mode(spec.Name)
			ag, _ := newTestAgent(t, &callsLLM{results: map[string]string{}}, opts)
			may := map[string]bool{}
			for _, d := range tools.ListToolsForMode(spec.Name, tools.Capabilities{Exec: true, Web: true, Browser: true}, true, true) {
				may[d.Function.Name] = true
			}
			for _, name := range names {
				if ag.offersTool(name) {
					if err := ag.offeredToolRefusal(name); err != nil {
						t.Errorf("%s, %s: %s is on the list and refused: %v", spec.Name, consent, name, err)
					}
					continue
				}
				// A tool the mode has waits for consent only, which the rule gives.
				if !opts.AllowExec && may[name] && (name == "bash" || isWebTool(name)) {
					continue
				}
				if ag.runToolGates(context.Background(), ag.newGateCall(name, []byte(`{}`)), nil) == "" {
					t.Errorf("%s, %s: %s is not on the list and passes the gates", spec.Name, consent, name)
				}
			}
		}
	}
}

// Nobody is asked to approve a command in a mode without bash.
func TestAModeWithoutBashDoesNotAskForIt(t *testing.T) {
	yes := &scriptedRequester{approve: true}
	got := runCalls(t, Options{Mode: ModeExplore, PermissionRequester: yes}, toolCall("c", "bash", `{"command":"echo ran"}`))["c"]
	if len(yes.asked) != 0 || !strings.Contains(got, "not in your tool list") {
		t.Errorf("asked %+v: %s", yes.asked, got)
	}
}

// A name that exists nowhere is still answered with what does.
func TestANameThatIsNoToolStaysUnknown(t *testing.T) {
	got := runCalls(t, Options{Mode: ModeBuild}, toolCall("c", "file.replace_everything", `{}`))["c"]
	if !strings.Contains(got, "unknown tool") {
		t.Errorf("%s", got)
	}
}

// A turn that may start a command in the background may read and stop it.
func TestBashOutputAndKillGoWithBash(t *testing.T) {
	allow := func(tool string) []config.PermissionRule {
		return []config.PermissionRule{{Tool: tool, Action: "allow"}}
	}
	var bash []llm.ToolDef
	for _, d := range tools.ListTools(tools.Capabilities{Exec: true}) {
		if d.Function.Name == "bash" {
			bash = append(bash, d)
		}
	}
	for name, row := range map[string]struct {
		opts Options
		runs bool
	}{
		"a rule for bash":           {Options{Mode: ModeBuild, PermissionRules: allow("bash")}, true},
		"a list with bash":          {Options{Mode: ModeBuild, AllowExec: true, CustomTools: bash}, true},
		"no consent":                {Options{Mode: ModeBuild}, false},
		"a rule for something else": {Options{Mode: ModeBuild, PermissionRules: allow("webfetch")}, false},
		"a mode without bash":       {Options{Mode: ModeExplore, PermissionRules: allow("bash")}, false},
	} {
		for _, tool := range []string{"bash.output", "bash.kill"} {
			got := runCalls(t, row.opts, toolCall("c", tool, `{"bg_id":"none"}`))["c"]
			if ran := !strings.Contains(got, `"status":"denied"`); ran != row.runs {
				t.Errorf("%s: %s: %s", name, tool, got)
			}
		}
	}
}
