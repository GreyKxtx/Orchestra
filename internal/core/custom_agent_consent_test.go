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

// customAgentCall runs a turn of a custom agent with the listed tools.
func customAgentCall(t *testing.T, listed []string, l *oneCallLLM, who *commandAnswers, set func(*config.ProjectConfig)) error {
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
