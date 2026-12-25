package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

const passedName = "ORCHESTRA_TEST_TOKEN"

// TestPassedVariableHelper is the command the turns below run: the test binary
// saying what it has of the variable.
func TestPassedVariableHelper(t *testing.T) {
	if os.Getenv("ORCHESTRA_PASSED_HELPER") != "" {
		os.Stdout.WriteString("passed=[" + os.Getenv(passedName) + "]")
	}
}

// overlapLLM plays the turns WORK-A, WORK-B and WORK-C, which run commands
// while the settings change beside them, and A's subagent.
type overlapLLM struct {
	mu     sync.Mutex
	steps  map[string]int
	passed map[string][]bool        // by who ran the command: the variable was there
	at     map[string]chan struct{} // closed when the model is asked for that step
	open   map[string]chan struct{} // the step waits for it
}

func newOverlapLLM() *overlapLLM {
	l := &overlapLLM{steps: map[string]int{}, passed: map[string][]bool{}, at: map[string]chan struct{}{}, open: map[string]chan struct{}{}}
	for _, step := range []string{"WORK-A1", "WORK-B2"} {
		l.at[step], l.open[step] = make(chan struct{}), make(chan struct{})
	}
	return l
}

func (l *overlapLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *overlapLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	all, last := "", ""
	for _, m := range req.Messages {
		if m.Role == llm.RoleUser {
			all += m.Content
		}
		if m.Role == llm.RoleTool {
			last = m.Content
		}
	}
	who := ""
	for _, w := range []string{"WORK-A", "WORK-B", "WORK-C", "HELPER-A"} {
		if strings.Contains(all, w) {
			who = w
		}
	}
	l.mu.Lock()
	l.steps[who]++
	step := l.steps[who]
	if i := strings.Index(last, "passed=["); i >= 0 && len(l.passed[who]) < step-1 {
		l.passed[who] = append(l.passed[who], !strings.HasPrefix(last[i:], "passed=[]"))
	}
	name := who + string(rune('0'+step))
	at, open := l.at[name], l.open[name]
	l.mu.Unlock()
	if at != nil {
		close(at)
		select {
		case <-open:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	command := toolCall("bash", `{"command":`+jsonString(os.Args[0])+`,"args":["-test.run=TestPassedVariableHelper$","-test.count=1","-test.timeout=`+string(rune('0'+step))+`m"]}`)
	switch {
	case step == 1, name == "WORK-B2":
		return command, nil
	case name == "HELPER-A2":
		return toolCall("task_result", `{"content":"done"}`), nil
	case name == "WORK-A2":
		return toolCall("task_spawn", `{"goal":"HELPER-A","prompt":"HELPER-A","subagent_type":"general"}`), nil
	case name == "WORK-A3":
		ids, _ := json.Marshal([]string{taskID.FindString(last)})
		return toolCall("task_wait", `{"task_ids":`+string(ids)+`}`), nil
	}
	return finalText("done"), nil
}

func (l *overlapLLM) wait(t *testing.T, step string) {
	t.Helper()
	select {
	case <-l.at[step]:
	case <-time.After(60 * time.Second):
		t.Fatalf("%s was never reached", step)
	}
}

func (l *overlapLLM) check(t *testing.T, who string, want ...bool) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	got := l.passed[who]
	if len(got) != len(want) {
		t.Errorf("%s ran %d commands, want %d", who, len(got), len(want))
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s, command %d: the variable was passed: %v, want %v", who, i+1, got[i], want[i])
		}
	}
}

func changeConfig(t *testing.T, c *Core, change func(cfg *config.ProjectConfig)) {
	t.Helper()
	e, err := c.editConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer e.done()
	change(e.cfg)
	if _, err := e.commit(false); err != nil {
		t.Fatal(err)
	}
}

// Chats run at once: a turn started beside another has the new settings of the
// tools, and the running one keeps its own, its subagents' commands with it.
func TestTurnSettings_OverlappingTurnsEachHaveTheirOwn(t *testing.T) {
	isolateHome(t)
	t.Setenv("ORCHESTRA_PASSED_HELPER", "1")
	t.Setenv(passedName, "secret")
	root := accessProject(t, func(cfg *config.ProjectConfig) { cfg.Exec.EnvPassthrough = []string{passedName} })
	if _, err := config.TrustWorkspace(filepath.Join(root, ".orchestra.yml")); err != nil {
		t.Fatal(err)
	}
	model := newOverlapLLM()
	c, err := New(root, Options{LLMClient: model})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	turn := func(words string) chan error {
		start, err := c.SessionStart(SessionStartParams{})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: start.SessionID, Content: words, Mode: "build", Access: "full"})
			done <- err
		}()
		return done
	}
	end := func(done chan error) {
		t.Helper()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	pass := func(names ...string) {
		t.Helper()
		changeConfig(t, c, func(cfg *config.ProjectConfig) { cfg.Exec.EnvPassthrough = names })
		// A call without a turn has what is in effect now.
		if got := c.tools.Settings().ExecEnvPassthrough; len(got) != len(names) {
			t.Errorf("without a turn: %q, want %q", got, names)
		}
		if c.runnerStale() {
			t.Error("a change that is in effect is said to wait")
		}
	}

	a := turn("WORK-A")
	model.wait(t, "WORK-A1")
	pass()
	b := turn("WORK-B")
	model.wait(t, "WORK-B2")
	close(model.open["WORK-A1"])
	end(a)
	model.check(t, "WORK-A", true)
	model.check(t, "HELPER-A", true)

	pass(passedName)
	end(turn("WORK-C"))
	model.check(t, "WORK-C", true)
	close(model.open["WORK-B2"])
	end(b)
	model.check(t, "WORK-B", false, false)
}

// Only what is there once for all turns waits for them: a server, the browser.
func TestTurnSettings_OnlyServersAndBrowserWait(t *testing.T) {
	isolateHome(t)
	server := []config.LSPServerConfig{{Language: "zz", Extensions: []string{".zz"}, Command: []string{"orchestra-test-no-such-server"}}}
	for name, tc := range map[string]struct {
		change func(cfg *config.ProjectConfig)
		waits  bool
	}{
		"command time":    {func(cfg *config.ProjectConfig) { cfg.Exec.TimeoutS = 77 }, false},
		"web search":      {func(cfg *config.ProjectConfig) { cfg.Web.Search.Provider = "brave" }, false},
		"layers":          {func(cfg *config.ProjectConfig) { cfg.Architecture.Layers = []string{"a -> b"} }, false},
		"browser scripts": {func(cfg *config.ProjectConfig) { cfg.Browser.AllowEval = !cfg.Browser.AllowEval }, false},
		"browser window":  {func(cfg *config.ProjectConfig) { cfg.Browser.ViewportWidth = 777 }, true},
		"servers":         {func(cfg *config.ProjectConfig) { cfg.LSP.Servers = server }, true},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := setupInitializedCore(t, t.TempDir(), &fixedLLM{})
			release, err := c.shareRun(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			was := *c.pinned().cfg
			changeConfig(t, c, tc.change)
			if got := c.runnerStale(); got != tc.waits {
				t.Errorf("waits: %v, want %v", got, tc.waits)
			}
			// Put back before anything was replaced, nothing waits.
			changeConfig(t, c, func(cfg *config.ProjectConfig) { *cfg = was })
			if c.runnerStale() {
				t.Error("nothing differs and something is said to wait")
			}
			changeConfig(t, c, tc.change)
			release()
			c.flushIndexRuntime()
			if c.runnerStale() {
				t.Error("it still waits with nothing running")
			}
		})
	}
}

// midRunLLM changes the settings in the first step and reads the turn's.
type midRunLLM struct {
	change func()
	once   sync.Once
	got    []time.Duration
}

func (l *midRunLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *midRunLLM) Complete(ctx context.Context, _ llm.CompleteRequest) (*llm.CompleteResponse, error) {
	l.once.Do(l.change)
	l.got = append(l.got, tools.TurnFrom(ctx).Settings().ExecTimeout)
	return finalText("done"), nil
}

// The runs without a session have settings of their own too.
func TestTurnSettings_RunsWithoutASessionKeepTheirs(t *testing.T) {
	for name, run := range map[string]func(c *Core) error{
		"agent.run": func(c *Core) error {
			_, err := c.AgentRun(context.Background(), AgentRunParams{Query: "x"})
			return err
		},
		"skill.invoke": func(c *Core) error {
			_, err := c.SkillInvoke(context.Background(), SkillInvokeParams{Name: "plain", Arguments: "x"})
			return err
		},
		"workflow.run": func(c *Core) error {
			_, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "one", Arguments: "x"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolateHome(t)
			root := t.TempDir()
			writeSkill(t, root, "plain.md", "---\nname: plain\ndescription: x\n---\nDo it.\n")
			writeYAML(t, root, "one.yaml", "name: one\nstages:\n  - id: s\n    skill: plain\n    input: \"{prompt}\"\n")
			model := &midRunLLM{}
			c, _ := setupInitializedCore(t, root, model)
			was := c.tools.Settings().ExecTimeout
			model.change = func() { changeConfig(t, c, func(cfg *config.ProjectConfig) { cfg.Exec.TimeoutS = 77 }) }
			err := run(c)
			if len(model.got) == 0 || model.got[0] != was || c.tools.Settings().ExecTimeout != 77*time.Second {
				t.Errorf("the run had %v, want %v; the runner has %v (%v)", model.got, was, c.tools.Settings().ExecTimeout, err)
			}
		})
	}
}
