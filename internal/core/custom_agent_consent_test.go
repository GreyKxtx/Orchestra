package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// oneCallLLM makes one tool call and keeps what it was offered and answered.
type oneCallLLM struct {
	tool, args string
	started    bool
	offered    map[string]bool
	result     string
}

func (l *oneCallLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *oneCallLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	for _, m := range req.Messages {
		if m.Role == llm.RoleTool {
			l.result = m.Content
		}
	}
	if l.started {
		return finalText("done"), nil
	}
	l.started, l.offered = true, map[string]bool{}
	for _, d := range req.Tools {
		l.offered[d.Function.Name] = true
	}
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
		ID: "c", Type: "function", Function: llm.ToolCallFunc{Name: l.tool, Arguments: llm.ToolArguments(l.args)},
	}}}}, nil
}

type commandAnswers struct {
	yes   bool
	asked int
}

func (a *commandAnswers) RequestPermission(context.Context, PermissionRequest) (PermissionResponse, error) {
	a.asked++
	return PermissionResponse{Approved: a.yes}, nil
}

// customAgentCall runs a turn of a custom agent with the listed tools, at an
// access level when one is given.
func customAgentCall(t *testing.T, listed []string, l *oneCallLLM, who *commandAnswers, set func(*config.ProjectConfig), level ...string) error {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled, cfg.LSP.AutoInstall = &off, "false"
	cfg.Agents = []config.AgentDefinition{{Name: "runner", SystemPrompt: "Run.", Tools: listed}}
	if set != nil {
		set(cfg)
	}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: l})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	params := SessionMessageParams{SessionID: startSession(t, c), Content: "run it", Mode: "runner", Apply: true}
	if who != nil {
		params.PermissionRequester = who
	}
	if len(level) > 0 {
		params.Access = level[0]
	}
	_, err = c.SessionMessage(context.Background(), params)
	return err
}

const echoRan = `{"command":"echo it-ran"}`

func TestCustomAgent_ThatListsBashAsksTheUser(t *testing.T) {
	for _, yes := range []bool{true, false} {
		who := &commandAnswers{yes: yes}
		l := &oneCallLLM{tool: "bash", args: echoRan}
		if err := customAgentCall(t, []string{"read", "bash", "git.commit"}, l, who, nil); err != nil {
			t.Fatal(err)
		}
		if who.asked != 1 || strings.Contains(l.result, `"stdout":"it-ran`) != yes {
			t.Errorf("yes=%v: asked %d: %s", yes, who.asked, l.result)
		}
		if !l.offered["bash"] || l.offered["git.commit"] {
			t.Errorf("offered %v", l.offered)
		}
	}
	l := &oneCallLLM{tool: "bash", args: echoRan}
	if err := customAgentCall(t, []string{"read", "bash"}, l, nil, nil); err != nil {
		t.Fatal(err)
	}
	if l.offered["bash"] || !strings.Contains(l.result, "bash ") || !strings.Contains(l.result, "--allow-exec") {
		t.Errorf("with nobody to ask: %s", l.result)
	}
}

func TestCustomAgent_TheProjectsConsentCoversWhatItLists(t *testing.T) {
	allowlist := func(cfg *config.ProjectConfig) { cfg.Exec.Allow = []string{"echo"} }
	rule := func(tool string) func(*config.ProjectConfig) {
		return func(cfg *config.ProjectConfig) {
			cfg.Permissions.Rules = []config.PermissionRule{{Tool: tool, Action: "allow"}}
		}
	}
	for name, row := range map[string]struct {
		listed     []string
		tool, args string
		set        func(*config.ProjectConfig)
		runs       bool
	}{
		"exec.allow":                       {[]string{"read", "bash"}, "bash", echoRan, allowlist, true},
		"a rule for bash":                  {[]string{"read", "bash"}, "bash", echoRan, rule("bash"), true},
		"a rule for webfetch":              {[]string{"read", "webfetch"}, "webfetch", `{"url":"http://127.0.0.1:1/"}`, rule("webfetch"), true},
		"exec.allow, bash not listed":      {[]string{"read"}, "bash", echoRan, allowlist, false},
		"a rule, bash not listed":          {[]string{"read"}, "bash", echoRan, rule("*"), false},
		"exec.allow is not for git.commit": {[]string{"read", "git.commit"}, "git.commit", `{"message":"m"}`, allowlist, false},
	} {
		l := &oneCallLLM{tool: row.tool, args: row.args}
		if err := customAgentCall(t, row.listed, l, nil, row.set); err != nil {
			t.Fatal(err)
		}
		if ran := !strings.Contains(l.result, `"status":"denied"`); ran != row.runs || l.offered[row.tool] != row.runs {
			t.Errorf("%s: offered %v: %s", name, l.offered[row.tool], l.result)
		}
	}
}

// An agent left with none of the tools it lists had the mode's own instead,
// write and edit among them.
func TestCustomAgent_LeftWithoutToolsDoesNotStart(t *testing.T) {
	l := &oneCallLLM{tool: "read", args: `{"path":"a.txt"}`}
	err := customAgentCall(t, []string{"bash", "webfetch"}, l, nil, nil)
	if err == nil || l.started {
		t.Fatalf("it started with %v", l.offered)
	}
	for _, want := range []string{"runner", "bash", "--allow-exec", "webfetch", "--allow-web"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %q: %v", want, err)
		}
	}
	l = &oneCallLLM{tool: "bash", args: echoRan}
	if err := customAgentCall(t, []string{"bash"}, l, &commandAnswers{yes: true}, nil); err != nil || !strings.Contains(l.result, `"stdout":"it-ran`) {
		t.Errorf("with somebody to ask: %v, %s", err, l.result)
	}
}

// At an access level the person answers for what the agent lists: a rule or a
// list in the config does not, and a yes gives it nothing it does not list.
func TestCustomAgent_AtEachLevel(t *testing.T) {
	consents := func(cfg *config.ProjectConfig) {
		cfg.Exec.Allow = []string{"echo"}
		cfg.Permissions.Rules = []config.PermissionRule{{Tool: "*", Action: "allow"}}
	}
	fetch := `{"url":"http://127.0.0.1:1/"}` // the fetcher refuses it: no network
	for _, row := range []struct {
		level, listed, tool, args string
		asked                     int  // when there is somebody
		alone                     bool // runs with nobody to ask
	}{
		{"ask", "bash", "bash", echoRan, 1, false},
		{"auto", "bash", "bash", echoRan, 0, true},
		{"full", "bash", "bash", echoRan, 0, true},
		{"auto", "bash", "bash", `{"command":"rm a.txt"}`, 1, false},
		{"ask", "webfetch", "webfetch", fetch, 1, false},
		{"auto", "webfetch", "webfetch", fetch, 1, false},
		{"full", "webfetch", "webfetch", fetch, 0, true},
	} {
		for _, who := range []*commandAnswers{{yes: true}, {yes: false}, nil} {
			l := &oneCallLLM{tool: row.tool, args: row.args}
			if err := customAgentCall(t, []string{"read", row.listed}, l, who, consents, row.level); err != nil {
				t.Fatal(err)
			}
			runs := row.alone
			if who != nil {
				runs = row.asked == 0 || who.yes
				if who.asked != row.asked {
					t.Errorf("%s: %s: asked %d", row.level, row.args, who.asked)
				}
			}
			if ran := !denied(l.result); ran != runs {
				t.Errorf("%s: %s with %+v: %s", row.level, row.args, who, l.result)
			}
			if strings.Contains(l.result, "--allow-") || !runs && who == nil && !strings.Contains(l.result, "access level ("+row.level+")") {
				t.Errorf("%s: the refusal names no way to allow it: %s", row.level, l.result)
			}
		}
	}
	for _, level := range []string{"ask", "auto", "full"} {
		for _, tool := range []string{"bash", "bash.output", "webfetch"} {
			who := &commandAnswers{yes: true}
			l := &oneCallLLM{tool: tool, args: `{"command":"echo it-ran","bg_id":"x","url":"http://127.0.0.1:1/"}`}
			if err := customAgentCall(t, []string{"read"}, l, who, consents, level); err != nil {
				t.Fatal(err)
			}
			if !denied(l.result) || who.asked != 0 {
				t.Errorf("%s: %s is not listed: asked %d: %s", level, tool, who.asked, l.result)
			}
		}
	}
}

func TestCustomAgent_LeftWithoutToolsAtAskDoesNotStart(t *testing.T) {
	allow := func(cfg *config.ProjectConfig) { cfg.Exec.Allow = []string{"echo"} }
	l := &oneCallLLM{tool: "bash", args: echoRan}
	err := customAgentCall(t, []string{"bash"}, l, nil, allow, "ask")
	if err == nil || l.started {
		t.Fatalf("it started with %v", l.offered)
	}
	if !strings.Contains(err.Error(), "bash needs") || !strings.Contains(err.Error(), "access level (ask)") || strings.Contains(err.Error(), "--allow-") {
		t.Errorf("%v", err)
	}
	if err := customAgentCall(t, []string{"bash"}, l, &commandAnswers{yes: true}, nil, "ask"); err != nil || !strings.Contains(l.result, `"stdout":"it-ran`) {
		t.Errorf("with somebody to ask: %v, %s", err, l.result)
	}
}
