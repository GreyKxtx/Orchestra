package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/protocol"
)

// modelServer is an OpenAI-compatible endpoint: it notes the model each chat
// request asks for, keyed by the turn's words, holds the first request that
// says "hold" until the gate opens and answers it with an ls call, so that the
// held turn asks its model once more afterwards.
type modelServer struct {
	srv     *httptest.Server
	gate    chan struct{}
	waiting chan struct{}
	open    func()

	mu     sync.Mutex
	held   bool
	models map[string][]string
}

func newModelServer(t *testing.T) *modelServer {
	t.Helper()
	s := &modelServer{gate: make(chan struct{}), waiting: make(chan struct{}), models: map[string][]string{}}
	var once sync.Once
	s.open = func() { once.Do(func() { close(s.gate) }) }
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(func() {
		s.open()
		s.srv.Close()
	})
	return s
}

func (s *modelServer) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	_ = json.Unmarshal(body, &req)
	turn := "quick"
	if strings.Contains(string(body), "hold this turn") {
		turn = "held"
	}
	s.mu.Lock()
	s.models[turn] = append(s.models[turn], req.Model)
	first := turn == "held" && !s.held
	if first {
		s.held = true
	}
	s.mu.Unlock()

	msg := map[string]any{"role": "assistant", "content": `{"type":"final","final":{"patches":[]}}`}
	finish := "stop"
	if first {
		close(s.waiting)
		select {
		case <-s.gate:
		case <-r.Context().Done():
			return
		}
		finish = "tool_calls"
		msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
			"index": 0, "id": "c1", "type": "function",
			"function": map[string]any{"name": "ls", "arguments": `{"path":"."}`},
		}}}
	}
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": msg, "finish_reason": finish}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}})
}

func (s *modelServer) asked(turn string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.models[turn]...)
}

// newServedCore is a core whose client is its own, built from the config: the
// injected client of the other tests is never swapped by a model change.
func newServedCore(t *testing.T, s *modelServer) *Core {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LSP.AutoInstall = "false"
	cfg.AutoRouter.Enabled = &off
	cfg.Agent.AutoSummaryMemory = &off
	cfg.LLM.Provider = "vllm"
	cfg.LLM.APIBase = s.srv.URL + "/v1"
	cfg.LLM.APIKey = "k"
	cfg.LLM.Model = "first-model"
	cfg.LLM.ExtraBody = map[string]any{"num_ctx": 20000}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// soon runs call and fails the test when it is still waiting after the
// others would have given up: every caller below runs beside a turn that
// does not end until the test lets it.
func soon(t *testing.T, what string, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("%s waited for the running turn", what)
		return nil
	}
}

func startSession(t *testing.T, c *Core) string {
	t.Helper()
	res, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	return res.SessionID
}

// holdTurn starts a turn that waits in the model and returns once it does.
func holdTurn(t *testing.T, c *Core, s *modelServer) (done chan error) {
	t.Helper()
	id := startSession(t, c)
	done = make(chan error, 1)
	go func() {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: "hold this turn", Mode: "build", MaxSteps: 4})
		done <- err
	}()
	select {
	case <-s.waiting:
	case <-time.After(20 * time.Second):
		t.Fatal("the turn never reached the model")
	}
	return done
}

func ended(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the held turn: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the held turn never ended")
	}
}

// Changing the model in one chat waited for every running turn to end, and
// while it waited no chat could start one: a writer queued on runMu holds
// back the readers behind it. The change is made at once, the running turn
// finishes on the model it started with, and the next turn has the new one.
func TestSettings_ModelChangesWhileATurnRuns(t *testing.T) {
	s := newModelServer(t)
	c := newServedCore(t, s)
	done := holdTurn(t, c, s)

	if err := soon(t, "runtime.set_model", func() error {
		res, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "second-model"})
		if err == nil && res.Model != "second-model" {
			err = fmt.Errorf("answered with model %q", res.Model)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	quick := startSession(t, c)
	if err := soon(t, "another chat's message", func() error {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: quick, Content: "answer now", Mode: "build", MaxSteps: 2})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.open()
	ended(t, done)

	if got := s.asked("quick"); len(got) != 1 || got[0] != "second-model" {
		t.Errorf("the turn after the change asked %v, want second-model", got)
	}
	got := s.asked("held")
	if len(got) != 2 {
		t.Fatalf("the held turn asked its model %d times (%v), want 2", len(got), got)
	}
	for _, m := range got {
		if m != "first-model" {
			t.Errorf("the running turn asked %v; it must finish on the model it started with", got)
			break
		}
	}
	saved, err := config.Load(filepath.Join(c.workspaceRoot, ".orchestra.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if saved.LLM.Model != "second-model" {
		t.Errorf("the file keeps model %q", saved.LLM.Model)
	}
}

// The other settings of the panels answer at once too, whatever is running,
// and none of them reaches into the config the turn reads: -race is the judge.
func TestSettings_SaveWhileATurnRuns(t *testing.T) {
	s := newModelServer(t)
	c := newServedCore(t, s)
	done := holdTurn(t, c, s)
	ctx := context.Background()

	family, maxTokens, topK := "qwen", 2048, 3
	for _, call := range []struct {
		name string
		do   func() error
	}{
		{"runtime.configure_llm", func() error {
			_, err := c.RuntimeConfigureLLM(ctx, RuntimeConfigureLLMParams{Provider: "vllm", MaxTokens: &maxTokens})
			return err
		}},
		{"runtime.configure_orchestra", func() error {
			_, err := c.RuntimeConfigureOrchestra(context.Background(), RuntimeConfigureOrchestraParams{
				Roles: []RuntimeOrchestraRole{{Key: "planner", Provider: "vllm", Model: "planner-model"}, {Key: "embed", Provider: "vllm", Model: "embed-model"}},
			})
			return err
		}},
		{"runtime.set_system_prompt", func() error {
			_, err := c.RuntimeSetSystemPrompt(context.Background(), RuntimeSetSystemPromptParams{PromptFamily: &family})
			return err
		}},
		{"agents.upsert", func() error {
			_, err := c.AgentsUpsert(context.Background(), AgentsUpsertParams{Agent: config.AgentDefinition{Name: "reviewer", SystemPrompt: "review"}})
			return err
		}},
		{"agents.delete", func() error {
			_, err := c.AgentsDelete(context.Background(), AgentsDeleteParams{Name: "reviewer"})
			return err
		}},
		{"index.configure", func() error {
			_, err := c.IndexConfigure(context.Background(), IndexConfigureParams{ExcludeDirs: []string{"vendor"}, SemanticAutoExploreTopK: &topK})
			return err
		}},
		{"index.rebuild", func() error {
			_, err := c.IndexRebuild(ctx, IndexRebuildParams{})
			return err
		}},
	} {
		if err := soon(t, call.name, call.do); err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
	}
	// What reads the settings reads them beside the writers.
	_ = c.Health()
	if got, err := c.RuntimeGetLLM(RuntimeGetLLMParams{}); err != nil || got.PromptFamily != "qwen" || got.MaxTokens != 2048 {
		t.Errorf("runtime.get_llm after the changes: %+v, %v", got, err)
	}
	if got, err := c.IndexStatus(IndexStatusParams{}); err != nil || len(got.ExcludeDirs) != 1 || got.ExcludeDirs[0] != "vendor" {
		t.Errorf("index.status after the changes: %+v, %v", got, err)
	}
	s.open()
	ended(t, done)
}

// A turn holds the MCP servers it calls, so changing them is refused while one
// runs — at once and saying why, not after waiting for it — and works after.
func TestSettings_MCPChangeIsRefusedWhileATurnRuns(t *testing.T) {
	s := newModelServer(t)
	c := newServedCore(t, s)
	done := holdTurn(t, c, s)
	ctx := context.Background()
	upsert := func() error {
		_, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: MCPServerParams{Name: "docs", Command: []string{"true"}, Disabled: true}})
		return err
	}

	err := soon(t, "mcp.upsert", upsert)
	var pe *protocol.Error
	if !errors.As(err, &pe) || pe.Code != protocol.ExecFailed || !strings.Contains(pe.Message, "a turn is running") {
		t.Fatalf("mcp.upsert during a turn: %v, want a refusal that says a turn is running", err)
	}
	// The refusal leaves nothing queued behind it: other chats go on.
	quick := startSession(t, c)
	if err := soon(t, "another chat's message", func() error {
		_, err := c.SessionMessage(ctx, SessionMessageParams{SessionID: quick, Content: "answer now", Mode: "build", MaxSteps: 2})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.open()
	ended(t, done)
	if err := soon(t, "mcp.upsert after the turn", upsert); err != nil {
		t.Fatalf("mcp.upsert after the turn: %v", err)
	}
	if got, err := c.MCPList(MCPListParams{}); err != nil || len(got.Servers) != 1 {
		t.Fatalf("mcp.list: %+v, %v", got, err)
	}
}

// A message sent while the MCP servers are being replaced waits for them, but
// not past its own cancellation.
func TestSettings_AMessageWaitingForAChangeHeedsCancel(t *testing.T) {
	c := newChatCore(t, &fixedLLM{})
	id := startSession(t, c)
	c.runMu.Lock()
	defer c.runMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	err := soon(t, "session.message", func() error {
		_, err := c.SessionMessage(ctx, SessionMessageParams{SessionID: id, Content: "hello", Mode: "build"})
		return err
	})
	if err == nil {
		t.Fatal("a cancelled message succeeded")
	}
}

// Settings changed at the same time all survive: each writer copies the
// config the one before it published.
func TestSettings_ConcurrentWritersKeepEachOthersChanges(t *testing.T) {
	c := newChatCore(t, &fixedLLM{})
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n*2)
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := c.AgentsUpsert(context.Background(), AgentsUpsertParams{Agent: config.AgentDefinition{Name: fmt.Sprintf("agent-%d", i), SystemPrompt: "x"}})
			errs <- err
		}()
		go func() {
			defer wg.Done()
			_, _ = c.AgentsList(AgentsListParams{})
			_, _ = c.RuntimeGetOrchestra(RuntimeGetOrchestraParams{})
			errs <- nil
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.AgentsList(AgentsListParams{})
	if err != nil || len(got.Agents) != n {
		t.Fatalf("%d agents are left of %d, %v", len(got.Agents), n, err)
	}
}

// After a model change the turns still leave their model calls in the trace:
// the rebuilt client used to log past the exporter.
func TestTelemetry_ModelCallsAreTracedAfterAModelChange(t *testing.T) {
	sink := newOTLPSink(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", sink.srv.URL)
	t.Setenv("OTEL_SDK_DISABLED", "")
	s := newModelServer(t)
	c := newServedCore(t, s)
	ctx := context.Background()
	turn := func() {
		t.Helper()
		id := startSession(t, c)
		if _, err := c.SessionMessage(ctx, SessionMessageParams{SessionID: id, Content: "answer now", Mode: "build", MaxSteps: 2}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.RuntimeSetModel(ctx, RuntimeSetModelParams{Model: "second-model"}); err != nil {
		t.Fatal(err)
	}
	turn()
	if _, err := c.RuntimeConfigureLLM(ctx, RuntimeConfigureLLMParams{Model: "third-model"}); err != nil {
		t.Fatal(err)
	}
	turn()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"second-model", "third-model"} {
		if len(sink.named("chat "+model)) == 0 {
			t.Errorf("no chat span for %s: the trace shows a turn that never asked a model", model)
		}
	}
}

// A running turn keeps an edit of .orchestra.yml by another program from being
// reloaded. A setting saved from here in that window writes the whole config:
// it goes on top of the file as it is now, not over it.
func TestSettings_SavingDuringATurnKeepsAnotherProgramsEdit(t *testing.T) {
	s := newModelServer(t)
	c := newServedCore(t, s)
	path := filepath.Join(c.workspaceRoot, ".orchestra.yml")
	done := holdTurn(t, c, s)

	editOutside(t, path, func(cfg *config.ProjectConfig) { cfg.Agent.MaxSteps = 77 })
	if err := soon(t, "runtime.set_model", func() error {
		_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Model: "second-model"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.open()
	ended(t, done)

	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Agent.MaxSteps != 77 || saved.LLM.Model != "second-model" {
		t.Fatalf("the file has max_steps %d and model %q; want 77 and second-model", saved.Agent.MaxSteps, saved.LLM.Model)
	}
	if got := c.pinned().cfg.Agent.MaxSteps; got != 77 {
		t.Fatalf("the core goes on with max_steps %d, want the file's 77", got)
	}
}

// The provider a model is chosen from is the one the file has now, not the one
// this core knew: its old address and key used to go back over the new ones,
// and a provider added meanwhile was unknown.
func TestSettings_AModelIsTakenFromTheProviderAsTheFileHasIt(t *testing.T) {
	for _, want := range []struct{ provider, base, key string }{
		{"house", "/new", "new-key"},
		{"added", "/added", "added-key"},
	} {
		t.Run(want.provider, func(t *testing.T) {
			s := newModelServer(t)
			c := newServedCore(t, s)
			if _, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{Provider: "house", APIBase: s.srv.URL + "/old", APIKey: "old-key"}); err != nil {
				t.Fatal(err)
			}
			done := holdTurn(t, c, s)
			editOutside(t, filepath.Join(c.workspaceRoot, ".orchestra.yml"), func(cfg *config.ProjectConfig) {
				p := cfg.Providers[want.provider]
				p.Provider, p.APIBase, p.APIKey = want.provider, s.srv.URL+want.base, want.key
				cfg.Providers[want.provider] = p
			})
			if err := soon(t, "runtime.set_model", func() error {
				_, err := c.RuntimeSetModel(context.Background(), RuntimeSetModelParams{Provider: want.provider, Model: "m"})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			cfg := c.pinned().cfg
			if got := cfg.LLM; got.APIBase != s.srv.URL+want.base || got.APIKey != want.key {
				t.Errorf("the model runs on %s with %q, want %s with %q", got.APIBase, got.APIKey, s.srv.URL+want.base, want.key)
			}
			if got := cfg.Providers[want.provider]; got.APIBase != s.srv.URL+want.base || got.APIKey != want.key {
				t.Errorf("the provider's entry went back to %s with %q", got.APIBase, got.APIKey)
			}
			s.open()
			ended(t, done)
		})
	}
}

// Everything that shows settings may be asked for while one is being saved.
// Meant for the race detector.
func TestSettings_ReadersBesideAWriter(t *testing.T) {
	c := newChatCore(t, &fixedLLM{})
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, read := range []func(){
		func() { _, _ = c.RuntimeListProviders(context.Background(), RuntimeListProvidersParams{}) },
		func() { _, _ = c.RuntimeGetLLM(RuntimeGetLLMParams{}) },
		func() { _, _ = c.RuntimeGetOrchestra(RuntimeGetOrchestraParams{}) },
		func() { _, _ = c.RuntimeGetSystemPrompt(RuntimeGetSystemPromptParams{}) },
		func() { _, _ = c.AgentsList(AgentsListParams{}) },
		func() { _, _ = c.MCPList(MCPListParams{}) },
		func() { _, _ = c.IndexStatus(IndexStatusParams{}) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				read()
				// Without the pause the readers open one file forty thousand
				// times, and go test then checks each opening for its cache.
				select {
				case <-stop:
					return
				case <-time.After(time.Millisecond):
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		if _, err := c.RuntimeConfigureLLM(context.Background(), RuntimeConfigureLLMParams{Provider: "house", APIBase: "http://127.0.0.1:1/v1", APIKey: fmt.Sprintf("key-%d", i)}); err != nil {
			t.Error(err)
			break
		}
	}
	close(stop)
	wg.Wait()
}

// A model another program chose during a turn is the next turn's, also when a
// setting that has nothing to do with it was saved from here in between: that
// save takes the file as read, and nothing reloads it afterwards.
func TestSettings_ASaveTakesTheModelAnotherProgramChose(t *testing.T) {
	s := newModelServer(t)
	c := newServedCore(t, s)
	done := holdTurn(t, c, s)
	editOutside(t, filepath.Join(c.workspaceRoot, ".orchestra.yml"), func(cfg *config.ProjectConfig) { cfg.LLM.Model = "outside-model" })
	if err := soon(t, "agents.upsert", func() error {
		_, err := c.AgentsUpsert(context.Background(), AgentsUpsertParams{Agent: config.AgentDefinition{Name: "scribe", SystemPrompt: "x"}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.open()
	ended(t, done)

	c.RefreshConfigIfChanged()
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: startSession(t, c), Content: "go on", Mode: "build", MaxSteps: 2}); err != nil {
		t.Fatal(err)
	}
	asked := s.asked("quick")
	if len(asked) == 0 || asked[len(asked)-1] != "outside-model" {
		t.Fatalf("the next turn asked %v, want outside-model", asked)
	}
}

// editOutside changes .orchestra.yml as another program would, at a time the
// core has not seen.
func editOutside(t *testing.T, path string, change func(cfg *config.ProjectConfig)) {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	change(cfg)
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
}
