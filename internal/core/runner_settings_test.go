package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// lsLLM asks for ls in the first step of a turn and ends it in the next. The
// first request of all waits for the gate.
type lsLLM struct {
	gate, waiting chan struct{}
	once          sync.Once
	mu            sync.Mutex
	seen          map[string][]llm.CompleteRequest // by the turn's words
}

func newLsLLM() *lsLLM {
	return &lsLLM{gate: make(chan struct{}), waiting: make(chan struct{}), seen: map[string][]llm.CompleteRequest{}}
}

func (l *lsLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	all, _ := json.Marshal(req.Messages)
	turn := "next"
	if strings.Contains(string(all), "running turn") {
		turn = "running"
	}
	l.mu.Lock()
	l.seen[turn] = append(l.seen[turn], req)
	step := len(l.seen[turn])
	l.mu.Unlock()
	if turn == "running" && step == 1 {
		l.once.Do(func() { close(l.waiting) })
		select {
		case <-l.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	msg := llm.Message{Role: llm.RoleAssistant, Content: `{"type":"final","final":{"patches":[]}}`}
	if step == 1 {
		msg = llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
			ID: "c1", Type: "function", Function: llm.ToolCallFunc{Name: "ls", Arguments: llm.ToolArguments(`{"path":"."}`)},
		}}}
	}
	return &llm.CompleteResponse{Message: msg}, nil
}

func (l *lsLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

// text is everything the model was sent in the turn's n-th step; "": there was
// no such step.
func (l *lsLLM) text(turn string, n int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.seen[turn]) < n {
		return ""
	}
	var out strings.Builder
	for _, m := range l.seen[turn][n-1].Messages {
		out.WriteString(m.Content + "\n")
	}
	return out.String()
}

// duringATurn changes the settings while a turn is running, lets it end, and
// runs another one. between is asked before the first one ends.
func duringATurn(t *testing.T, root string, change func(cfg *config.ProjectConfig), between func(c *Core)) (*lsLLM, *Core) {
	t.Helper()
	model := newLsLLM()
	c, h := setupInitializedCore(t, root, model)
	message := func(words string) error {
		p, _ := json.Marshal(SessionStartParams{})
		res, err := h.Handle(context.Background(), "session.start", p)
		if err != nil {
			return err
		}
		p, _ = json.Marshal(SessionMessageParams{SessionID: res.(*SessionStartResult).SessionID, Content: words})
		_, err = h.Handle(context.Background(), "session.message", p)
		return err
	}
	done := make(chan error, 1)
	go func() { done <- message("the running turn") }()
	select {
	case <-model.waiting:
	case err := <-done:
		t.Fatalf("the turn ended early: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the turn never reached the model")
	}
	e, err := c.editConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	change(e.cfg)
	_, err = e.commit(false)
	e.done()
	if err != nil {
		t.Fatal(err)
	}
	if between != nil {
		between(c)
	}
	close(model.gate)
	if err := <-done; err != nil {
		t.Fatalf("the running turn: %v", err)
	}
	if err := message("the turn after it"); err != nil && model.text("next", 1) == "" {
		t.Fatalf("the next turn: %v", err)
	}
	return model, c
}

// The limits, the rules, the hooks and the memory a turn began with are its
// own to its end; the next one has the new ones.
func TestSettingsPinnedPerTurn(t *testing.T) {
	const fact = "deploys go through staging"
	for name, tc := range map[string]struct {
		change func(cfg *config.ProjectConfig)
		// is reports the new setting in what the model was sent.
		is func(l *lsLLM, turn string) bool
	}{
		"rules": {
			func(cfg *config.ProjectConfig) {
				cfg.Permissions.Rules = []config.PermissionRule{{Tool: "ls", Action: "deny"}}
			},
			func(l *lsLLM, turn string) bool { return !strings.Contains(l.text(turn, 2), "marker.txt") },
		},
		"hooks": {
			func(cfg *config.ProjectConfig) {
				cfg.Hooks = config.HooksConfig{Enabled: true, TimeoutMS: 20000, PreTool: config.HookList{{Command: []string{"orchestra-test-no-such-hook"}}}}
			},
			func(l *lsLLM, turn string) bool { return !strings.Contains(l.text(turn, 2), "marker.txt") },
		},
		"limits": {
			func(cfg *config.ProjectConfig) { cfg.Agent.MaxSteps = 1 },
			func(l *lsLLM, turn string) bool { return l.text(turn, 2) == "" },
		},
		"memory": {
			func(cfg *config.ProjectConfig) { cfg.Memory.Mode = "lazy" },
			func(l *lsLLM, turn string) bool { return !strings.Contains(l.text(turn, 2), fact) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolateHome(t)
			root := t.TempDir()
			for file, text := range map[string]string{
				"marker.txt":                 "x",
				".orchestra/memory/agent.md": "\n---\n" + fact + "\n",
			} {
				path := filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			model, _ := duringATurn(t, root, tc.change, nil)
			if tc.is(model, "running") {
				t.Errorf("the running turn got the new setting:\n%s", model.text("running", 2))
			}
			if !tc.is(model, "next") {
				t.Errorf("the next turn did not get it:\n%s", model.text("next", 2))
			}
		})
	}
}

// The servers and the browser are there once for all turns. What a turn has of
// its own is in turn_settings_test.go.
func TestRunnerSettings_ServersReachTheNextTurnNotTheRunningOne(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	on := true
	var before tools.RunnerSettings
	_, c := duringATurn(t, root, func(cfg *config.ProjectConfig) {
		cfg.Exec.TimeoutS = 77
		cfg.Web.Search.Provider = "brave"
		cfg.LSP.Enabled = &on
		cfg.LSP.Servers = []config.LSPServerConfig{{Language: "zz", Extensions: []string{".zz"}, Command: []string{"orchestra-test-no-such-server"}}}
	}, func(c *Core) {
		before = c.tools.Settings()
		if !c.runnerStale() {
			t.Error("the change is not said to wait")
		}
	})
	if len(before.LSP.Servers) != 0 {
		t.Errorf("the running turn's servers were changed: %+v", before)
	}
	after := c.tools.Settings()
	if after.ExecTimeout != 77*time.Second || after.WebSearch.Provider != "brave" || len(after.LSP.Servers) != 1 {
		t.Errorf("the next turn's tools have the old settings: %+v", after)
	}
	if c.runnerStale() || c.tools.LSPStatus() == "off" {
		t.Errorf("stale %v, servers %s", c.runnerStale(), c.tools.LSPStatus())
	}
}

// fullConfig has every setting of the tools at a value that is not the default.
func fullConfig(root string) *config.ProjectConfig {
	cfg := config.DefaultConfig(root)
	shadow := false
	cfg.Exec.TimeoutS, cfg.Exec.OutputLimitKB, cfg.Exec.EnvPassthrough, cfg.Exec.Shadow = 41, 42, []string{"SOME_TOKEN"}, &shadow
	cfg.Web.FetchTimeoutS, cfg.Web.MaxContentBytes = 43, 4400
	cfg.Web.Search = config.WebSearchConfig{Provider: "brave", MaxResults: 4}
	cfg.LSP = config.LSPConfig{AutoInstall: "false", DiagnosticsTimeoutMS: 45, Servers: []config.LSPServerConfig{{
		Language: "zz", Extensions: []string{".zz"}, Command: []string{"orchestra-test-no-such-server"},
	}}}
	cfg.Browser = config.BrowserConfig{TimeoutMS: 46, ViewportWidth: 470, ViewportHeight: 480, AllowEval: true}
	cfg.Architecture.Layers = []string{"a -> b"}
	return cfg
}

// A core started with the settings and one that was given them have the same.
func TestRunnerSettings_AtStartEqualReconfigured(t *testing.T) {
	isolateHome(t)
	want := runnerSettings(fullConfig(t.TempDir()))
	plain := runnerSettings(config.DefaultConfig(t.TempDir()))
	w, p := reflect.ValueOf(want), reflect.ValueOf(plain)
	for i := range w.NumField() {
		if reflect.DeepEqual(w.Field(i).Interface(), p.Field(i).Interface()) {
			t.Errorf("%s is not covered here, or not taken from the config", w.Type().Field(i).Name)
		}
	}

	started, err := newToolsRunner(fullConfig(t.TempDir()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = started.Close() })
	c, _ := setupInitializedCore(t, t.TempDir(), &fixedLLM{})
	e, err := c.editConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	root := e.cfg.ProjectRoot
	*e.cfg = *fullConfig(root)
	_, err = e.commit(false)
	// With no turn running it is in effect once the change is over.
	e.done()
	if err != nil {
		t.Fatal(err)
	}
	if got := c.tools.Settings(); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(started.Settings(), want) {
		t.Errorf("reconfigured %+v\nstarted      %+v\nwant         %+v", got, started.Settings(), want)
	}
	if c.tools.LSPStatus() != started.LSPStatus() || c.tools.LSPStatus() == "off" {
		t.Errorf("servers: reconfigured %s, started %s", c.tools.LSPStatus(), started.LSPStatus())
	}
}

// What another program wrote into the file reaches the tools as well.
func TestRunnerSettings_ReachTheToolsFromTheFile(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	c, _ := setupInitializedCore(t, root, &fixedLLM{})
	path := filepath.Join(root, ".orchestra.yml")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Exec.TimeoutS = 78
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	c.RefreshConfigIfChanged()
	if got := c.tools.Settings().ExecTimeout; got != 78*time.Second {
		t.Errorf("the tools have %v", got)
	}
}

func TestWorkspaceTrust_ReachesTheLanguageServers(t *testing.T) {
	isolateHome(t)
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(t.TempDir(), "trusted.json"))
	t.Setenv("ORCHESTRA_LSP_AUTO_INSTALL", "false")
	root := t.TempDir()
	const cfg = `project_root: .
llm:
  api_base: http://127.0.0.1:9/v1
  model: m
lsp:
  servers:
    - language: zz
      extensions: [".zz"]
      command: ["orchestra-test-no-such-server"]
      env: {ZZ_FLAGS: "-x"}
      init_options: {deep: true}
`
	for name, text := range map[string]string{".orchestra.yml": cfg, "a.zz": "x"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New(root, Options{LLMClient: &fixedLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	// The server is configured when a request gets as far as starting it.
	hasServer := func() bool {
		_, err := c.tools.LSPDiagnostics(context.Background(), tools.LSPDiagnosticsRequest{Path: "a.zz"})
		return err == nil || !strings.Contains(err.Error(), "configured")
	}
	// What a server is started with is as much the machine's as its command.
	hasOptions := func() bool {
		for _, s := range c.tools.Settings().LSP.Servers {
			if len(s.Env) != 0 || len(s.InitOptions) != 0 {
				return true
			}
		}
		return false
	}
	if hasServer() || hasOptions() {
		t.Fatal("an untrusted project brought its server")
	}
	for _, revoke := range []bool{false, true} {
		if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{Revoke: revoke}); err != nil {
			t.Fatal(err)
		}
		if hasServer() == revoke || hasOptions() == revoke {
			t.Errorf("revoke %v: the server is there: %v, its environment and options: %v", revoke, hasServer(), hasOptions())
		}
	}
}
