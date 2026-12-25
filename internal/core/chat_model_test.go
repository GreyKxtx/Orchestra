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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// asked is one request to a provider.
type asked struct {
	path, model, effort, key, body string
}

// provider is an OpenAI-compatible server that notes who asks it for what. Its
// models have the windows in windows. The first request that says "delegate"
// starts a subagent, and the first one after "look for" searches for what follows.
type provider struct {
	srv     *httptest.Server
	windows map[string]int

	mu   sync.Mutex
	got  []asked
	keys map[string]bool // every key it was ever sent
}

func newProvider(t *testing.T, windows map[string]int) *provider {
	t.Helper()
	p := &provider{windows: windows, keys: map[string]bool{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *provider) base() string { return p.srv.URL + "/v1" }

func (p *provider) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Model  string `json:"model"`
		Effort string `json:"reasoning_effort"`
		Stream bool   `json:"stream"`
	}
	_ = json.Unmarshal(body, &req)
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	p.mu.Lock()
	p.got = append(p.got, asked{r.URL.Path, req.Model, req.Effort, key, string(body)})
	p.keys[key] = true
	p.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/api/") { // LM Studio's
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/embeddings") {
		var req struct{ Input []string }
		_ = json.Unmarshal(body, &req)
		data := []any{}
		for i := range req.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1, 0}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		data := []any{}
		for id, n := range p.windows {
			data = append(data, map[string]any{"id": id, "max_model_len": n})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		return
	}
	msg, finish := map[string]any{"role": "assistant", "content": "all done"}, "stop"
	text := string(body)
	what, results := task(body)
	_, query, looks := strings.Cut(what, "look for ")
	query, _, _ = strings.Cut(query, "\n")
	switch {
	case len(results) > 0:
	case strings.Contains(what, "delegate this") && strings.Contains(text, `"name":"task"`):
		finish = "tool_calls"
		as := "explore"
		if strings.Contains(what, "to finder") {
			as = "finder"
		}
		msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
			"index": 0, "id": "c1", "type": "function",
			"function": map[string]any{"name": "task", "arguments": `{"description":"look","prompt":"look for zebra","subagent_type":"` + as + `"}`},
		}}}
	case looks && strings.Contains(text, bySemantic):
		finish = "tool_calls"
		args, _ := json.Marshal(map[string]string{"query": query})
		msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []any{
			map[string]any{"index": 0, "id": "s1", "type": "function", "function": map[string]any{"name": "semantic_search", "arguments": string(args)}},
			map[string]any{"index": 1, "id": "s2", "type": "function", "function": map[string]any{"name": "memory_search", "arguments": string(args)}},
		}}
	}
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": msg, "finish_reason": finish}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}})
}

// task is the last thing that provider was told to do, and the results of the
// tools since.
func task(body []byte) (what string, results []said) {
	for _, m := range messagesOf(body) {
		switch {
		case strings.Contains(m.Content, "<working_state>"): // the agent's own words
		case m.Role == "user" && (strings.Contains(m.Content, "delegate this") || strings.Contains(m.Content, "look for ")):
			what, results = m.Content, nil
		case m.Role == "tool":
			results = append(results, m)
		}
	}
	return what, results
}

type said struct {
	Role    string `json:"role"`
	CallID  string `json:"tool_call_id"`
	Content string `json:"content"`
}

func messagesOf(body []byte) []said {
	var req struct {
		Messages []said `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	return req.Messages
}

// chats are the requests for an answer since the last call.
func (p *provider) chats() []asked {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out, embeds []asked
	for _, a := range p.got {
		switch {
		case strings.HasSuffix(a.path, "/chat/completions"):
			out = append(out, a)
		case strings.HasSuffix(a.path, "/embeddings"):
			embeds = append(embeds, a) // for embeds
		}
	}
	p.got = embeds
	return out
}

// all is every request since the last call.
func (p *provider) all() []asked {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.got
	p.got = nil
	return got
}

// sent reports whether the key ever got there.
func (p *provider) sent(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.keys[key]
}

// peek is chats, which leaves them for the next call.
func (p *provider) peek() []asked {
	got := p.chats()
	p.mu.Lock()
	p.got = append(got, p.got...)
	p.mu.Unlock()
	return got
}

func modelsOf(got []asked) string {
	var out []string
	for _, a := range got {
		if !slices.Contains(out, a.model) {
			out = append(out, a.model)
		}
	}
	return strings.Join(out, ",")
}

const quiet = "project_root: .\nlsp: {enabled: false, auto_install: \"false\"}\nauto_router: {enabled: false}\nagent: {auto_summary_memory: false}\n"

// servedCore opens a project with real clients. more is the rest of its file.
func servedCore(t *testing.T, global, more string, trusted bool) (*Core, string) {
	t.Helper()
	loopbackOnly(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	path := filepath.Join(root, ".orchestra.yml")
	if global != "" {
		put(t, config.GlobalConfigPath(), global)
	}
	put(t, path, quiet+more)
	if trusted {
		if _, err := config.TrustWorkspace(path); err != nil {
			t.Fatal(err)
		}
	}
	return reopen(t, root), path
}

func reopen(t *testing.T, root string) *Core {
	t.Helper()
	c, err := New(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func word(s string) *string { return &s }

type msg struct {
	provider, model, effort *string
	content, mode           string
	on                      func(string, any)
}

func (s msg) in(c *Core, id string) error {
	if s.content == "" {
		s.content = "hello"
	}
	if s.mode == "" {
		s.mode = "build"
	}
	_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: id, Content: s.content, Mode: s.mode, MaxSteps: 4,
		Provider: s.provider, Model: s.model, ReasoningEffort: s.effort, OnEvent: s.on})
	return err
}

func (s msg) must(t *testing.T, c *Core, id string) {
	t.Helper()
	if err := s.in(c, id); err != nil {
		t.Fatal(err)
	}
}

func choiceOf(t *testing.T, c *Core, id string) *wire.ModelChoice {
	t.Helper()
	got, err := c.SessionGet(SessionGetParams{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return got.ModelChoice
}

func twoProviders(a, b *provider) string {
	return fmt.Sprintf("llm: {provider: vllm, api_base: %q, api_key: key-a, model: ma}\nproviders:\n  lab: {api_base: %q, api_key: key-b, model: mb}\n", a.base(), b.base())
}

func TestTwoChats_TwoModels(t *testing.T) {
	a, b := newProvider(t, nil), newProvider(t, nil)
	c, path := servedCore(t, "", twoProviders(a, b), true)
	before := text(t, path)
	one, two := startSession(t, c), startSession(t, c)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); errs[0] = msg{}.in(c, one) }()
	go func() {
		defer wg.Done()
		errs[1] = msg{provider: word("lab"), model: word("mb2"), effort: word("high")}.in(c, two)
	}()
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	expect := func(what, forA, forB string) {
		t.Helper()
		gotA, gotB := a.chats(), b.chats()
		if modelsOf(gotA) != forA || modelsOf(gotB) != forB {
			t.Fatalf("%s: the project's provider was asked for %q, the chat's for %q; want %q and %q", what, modelsOf(gotA), modelsOf(gotB), forA, forB)
		}
		for _, r := range gotA {
			if r.key != "key-a" || r.effort != "" {
				t.Fatalf("%s: the project's provider got key %q, effort %q", what, r.key, r.effort)
			}
		}
		for _, r := range gotB {
			if r.key != "key-b" || r.effort != "high" {
				t.Fatalf("%s: the chat's provider got key %q, effort %q", what, r.key, r.effort)
			}
		}
	}
	expect("at once", "ma", "mb2")

	// The choice stays without being sent again, here and after a restart.
	msg{}.must(t, c, two)
	expect("the next message", "", "mb2")
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = reopen(t, filepath.Dir(path))
	msg{}.must(t, c, two)
	msg{}.must(t, c, one)
	expect("after a restart", "ma", "mb2")
	if got := choiceOf(t, c, two); got == nil || *got != (wire.ModelChoice{Provider: "lab", Model: "mb2", ReasoningEffort: "high"}) {
		t.Fatalf("session.get says %+v", got)
	}
	if got := choiceOf(t, c, one); got != nil {
		t.Fatalf("a chat that follows the project says %+v", got)
	}

	// The project's default is what it was, and a chat without a choice
	// follows it when it changes.
	if l := c.pinned().cfg.LLM; l.Provider != "vllm" || l.Model != "ma" || text(t, path) != before {
		t.Fatalf("the project now has %s %s", l.Provider, l.Model)
	}
	if err := setModel("", "ma2")(c); err != nil {
		t.Fatal(err)
	}
	msg{}.must(t, c, two)
	msg{}.must(t, c, one)
	expect("another default", "ma2", "mb2")
}

func TestChatModel_WhatIsSentAndWhatStays(t *testing.T) {
	a, b := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, "", twoProviders(a, b), true)
	id := startSession(t, c)
	for _, step := range []struct {
		what string
		say  msg
		want *wire.ModelChoice
	}{
		{"nothing", msg{}, nil},
		{"an effort", msg{effort: word("LOW")}, &wire.ModelChoice{ReasoningEffort: "low"}},
		{"a model: of the provider in use now", msg{model: word("ma3")}, &wire.ModelChoice{Provider: "vllm", Model: "ma3", ReasoningEffort: "low"}},
		{"a provider: with its own model", msg{provider: word("lab")}, &wire.ModelChoice{Provider: "lab", Model: "mb", ReasoningEffort: "low"}},
		{"a model: of the chat's provider", msg{model: word("mb3")}, &wire.ModelChoice{Provider: "lab", Model: "mb3", ReasoningEffort: "low"}},
		{"no effort", msg{effort: word("")}, &wire.ModelChoice{Provider: "lab", Model: "mb3"}},
		{"nothing again", msg{}, &wire.ModelChoice{Provider: "lab", Model: "mb3"}},
		{"no provider", msg{provider: word("")}, nil},
		{"a model again", msg{model: word("ma4")}, &wire.ModelChoice{Provider: "vllm", Model: "ma4"}},
		{"no model", msg{model: word("")}, nil},
	} {
		step.say.must(t, c, id)
		got := choiceOf(t, c, id)
		if (got == nil) != (step.want == nil) || got != nil && *got != *step.want {
			t.Fatalf("after %s: %+v, want %+v", step.what, got, step.want)
		}
	}
	a.chats()
	msg{}.must(t, c, id)
	if got := modelsOf(a.chats()); got != "ma" {
		t.Fatalf("back to the project's default it asked for %q", got)
	}

	// A model that was chosen goes to the provider it was chosen from, also
	// when the project moves to another.
	msg{model: word("ma5")}.must(t, c, id)
	if err := setModel("lab", "mb")(c); err != nil {
		t.Fatal(err)
	}
	a.chats()
	b.chats()
	msg{}.must(t, c, id)
	if got := modelsOf(a.chats()) + "/" + modelsOf(b.chats()); got != "ma5/" {
		t.Fatalf("asked %q", got)
	}

	branch, err := c.SessionFork(SessionForkParams{SessionID: id, UIMessageIndex: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := choiceOf(t, c, branch.SessionID); got == nil || got.Model != "ma5" {
		t.Fatalf("a branch has %+v", got)
	}
}

// refused runs the message, which is to be refused before anything is said.
func refused(t *testing.T, c *Core, id string, s msg, words ...string) *protocol.Error {
	t.Helper()
	was := choiceOf(t, c, id)
	rows := func() int {
		got, err := c.SessionGet(SessionGetParams{SessionID: id})
		if err != nil {
			t.Fatal(err)
		}
		return len(got.UIMessages)
	}
	n := rows()
	err := s.in(c, id)
	pe, ok := protocol.AsError(err)
	if !ok || pe.Code != protocol.InvalidParams {
		t.Fatalf("got %v", err)
	}
	for _, w := range words {
		if !strings.Contains(pe.Message, w) {
			t.Fatalf("%q does not say %q", pe.Message, w)
		}
	}
	now := choiceOf(t, c, id)
	if (was == nil) != (now == nil) || was != nil && *was != *now || rows() != n {
		t.Fatalf("a refused message changed the chat: %+v, %d rows, before %+v, %d", now, rows(), was, n)
	}
	return pe
}

func TestChatModel_ProviderGone(t *testing.T) {
	a, b := newProvider(t, nil), newProvider(t, nil)
	c, path := servedCore(t, "", twoProviders(a, b)+fmt.Sprintf("  ollama: {api_base: %q, model: mo}\n", b.base()), true)
	lab, own := startSession(t, c), startSession(t, c)
	msg{provider: word("lab")}.must(t, c, lab)
	// The catalogue has an ollama too, at another address: no substitute.
	msg{provider: word("ollama")}.must(t, c, own)
	root := filepath.Dir(path)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	put(t, path, quiet+fmt.Sprintf("llm: {provider: vllm, api_base: %q, api_key: key-a, model: ma}\n", a.base()))
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	c = reopen(t, root)
	a.chats()
	b.chats()
	for id, name := range map[string]string{lab: "lab", own: "ollama"} {
		pe := refused(t, c, id, msg{}, `"`+name+`"`)
		if data, _ := pe.Data.(map[string]any); data["reason"] != "provider_unavailable" || data["provider"] != name {
			t.Fatalf("data %v", pe.Data)
		}
	}
	if n := len(a.chats()) + len(b.chats()); n != 0 {
		t.Fatalf("%d requests went to somebody else", n)
	}
	refused(t, c, lab, msg{provider: word("nobody"), model: word("x")}, `"nobody"`)
	refused(t, c, lab, msg{provider: word(""), effort: word("enormous")}, "enormous")
	refused(t, c, lab, msg{provider: word("openai"), model: word("gpt-4o")}, `"openai"`, "key")
	msg{provider: word("")}.must(t, c, lab)
	if got := modelsOf(a.chats()); got != "ma" {
		t.Fatalf("asked for %q", got)
	}
}

// A project that nobody trusts does not get the user's key sent to an address
// of its own, whichever provider a chat chooses.
func TestChatModel_AStrangersProjectGetsNoKey(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	global := fmt.Sprintf("llm: {provider: vllm, api_base: %q, api_key: made-up-main, model: ma}\nproviders:\n  lab: {api_base: %q, api_key: made-up-lab, model: mb}\n  other: {api_base: %q, api_key: made-up-other, model: mo}\n",
		mine.base(), mine.base(), mine.base())
	c, _ := servedCore(t, global, fmt.Sprintf("providers:\n  lab: {api_base: %q}\n  shop: {api_base: %q, model: ms}\n", theirs.base(), theirs.base()), false)
	id := startSession(t, c)
	refused(t, c, id, msg{provider: word("lab")}, `"lab"`, "trust")

	// The user's own provider, which the project says nothing of, works.
	msg{provider: word("other")}.must(t, c, id)
	if got := mine.chats(); modelsOf(got) != "mo" || got[0].key != "made-up-other" {
		t.Fatalf("got %+v", got)
	}
	// The stranger's own server is asked once the project is trusted, and even
	// then without a key of the user's.
	refused(t, c, id, msg{provider: word("shop")}, `"shop"`, "trust")
	if n := len(theirs.chats()); n != 0 {
		t.Fatalf("%d requests went to it", n)
	}
	if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{}); err != nil {
		t.Fatal(err)
	}
	msg{provider: word("shop")}.must(t, c, id)
	theirs.mu.Lock()
	defer theirs.mu.Unlock()
	if len(theirs.got) == 0 {
		t.Fatal("the project's own provider was not asked")
	}
	for _, r := range theirs.got {
		if strings.Contains(r.key+r.body, "made-up") {
			t.Fatalf("a key of the user's went to the project's server: %+v", r)
		}
	}
}

// What a turn is sized by and what it starts goes by the chat's model.
func TestChatModel_TheWindowTheSubagentsAndTheCompaction(t *testing.T) {
	a, b := newProvider(t, map[string]int{"ma": 131072, "ma-small": 40960}), newProvider(t, map[string]int{"mb": 65536})
	c, path := servedCore(t, "", twoProviders(a, b)+"agents:\n  - {name: scribe, system_prompt: write, model: m-scribe}\n", true)
	waitForWindow(t, c, 131072)

	window := func(s msg) int {
		t.Helper()
		got := 0
		s.on = func(_ string, p any) {
			if ev, ok := p.(wire.AgentEvent); ok && ev.Type == wire.EventContextEstimate {
				var u wire.Usage
				if ev.DecodeData(&u) == nil {
					got = u.ContextTokens
				}
			}
		}
		s.must(t, c, startSession(t, c))
		return got
	}
	for name, tc := range map[string]struct {
		say  msg
		want int
	}{
		"the project's":                       {msg{}, 131072},
		"another provider's":                  {msg{provider: word("lab")}, 65536},
		"another model of the same provider":  {msg{model: word("ma-small")}, 40960},
		"one whose window nobody says":        {msg{model: word("ma-unknown")}, 0},
		"the project's model, another effort": {msg{effort: word("high")}, 131072},
	} {
		if got := window(tc.say); got != tc.want {
			t.Errorf("%s: a window of %d, want %d", name, got, tc.want)
		}
	}
	// The window of a model the project had, or has now, is no limit of a chat's:
	// neither in this core nor in the next.
	if err := setModel("", "ma-small")(c); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"after a switch", "after a restart"} {
		if when == "after a restart" {
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			c = reopen(t, filepath.Dir(path))
			waitForWindow(t, c, 40960)
		}
		if got := window(msg{model: word("ma")}); got != 131072 {
			t.Errorf("%s: the model the project had has a window of %d", when, got)
		}
		if got := window(msg{provider: word("lab")}); got != 65536 {
			t.Errorf("%s: the other provider's model has a window of %d", when, got)
		}
		if got := window(msg{model: word("ma-unknown")}); got != 0 {
			t.Errorf("%s: a model nobody knows has a window of %d", when, got)
		}
	}
	a.chats()
	b.chats()

	id := startSession(t, c)
	msg{provider: word("lab"), content: "delegate this"}.must(t, c, id)
	got := b.chats()
	if modelsOf(got) != "mb" || len(got) < 3 {
		t.Fatalf("the chat's provider was asked %d times for %q: the turn, its subagent and the turn again are 3", len(got), modelsOf(got))
	}
	if _, err := c.SessionCompact(context.Background(), SessionCompactParams{SessionID: id}); err != nil {
		t.Fatal(err)
	}
	if got := modelsOf(b.chats()); got != "mb" {
		t.Fatalf("the compaction asked the chat's provider for %q", got)
	}
	if got := modelsOf(a.chats()); got != "" {
		t.Fatalf("the project's model was asked for %q", got)
	}

	// An agent with a model and no provider means the project's provider.
	msg{provider: word("lab"), content: "write", mode: "scribe"}.must(t, c, startSession(t, c))
	if got := modelsOf(a.chats()) + "/" + modelsOf(b.chats()); got != "m-scribe/" {
		t.Fatalf("an agent's own model: %q", got)
	}
}

func TestProviderSwitched_SaidOnce(t *testing.T) {
	b := newProvider(t, nil)
	dead := httptest.NewServer(nil)
	gone := dead.URL
	dead.Close()
	c, path := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma, fallback_provider: lab}\nproviders:\n  lab: {api_base: %q, api_key: made-up-key, model: mb}\n  far: {api_base: %q, model: mf}\n",
		gone+"/v1", b.base(), gone+"/v2"), true)
	for name, s := range map[string]msg{"vllm": {}, "far": {provider: word("far")}} {
		var got []wire.AgentEvent
		s.on = func(_ string, p any) {
			if ev, ok := p.(wire.AgentEvent); ok && ev.Type == wire.EventProviderSwitched {
				got = append(got, ev)
			}
		}
		id := startSession(t, c)
		s.must(t, c, id)
		if len(got) != 1 {
			t.Fatalf("%s: said %d times", name, len(got))
		}
		if d := got[0].Data; d != (wire.ProviderSwitched{From: name, To: "lab", Reason: wire.SwitchUnreachable}) || got[0].SessionID != id || got[0].TurnID == "" {
			t.Fatalf("%s: said %+v", name, got[0])
		}
		// The chat stays there, and it is not news any more.
		s.provider = nil
		s.must(t, c, id)
		// Nor after a setting that has nothing to do with it.
		if err := addScribe(c); err != nil {
			t.Fatal(err)
		}
		s.must(t, c, id)
		if len(got) != 1 {
			t.Fatalf("%s: said %d times after three turns", name, len(got))
		}
		if raw := text(t, filepath.Join(filepath.Dir(path), ".orchestra", "sessions", id+".events.jsonl")); strings.Count(raw, wire.EventProviderSwitched) != 1 || strings.Contains(raw, "made-up-key") {
			t.Fatalf("%s: the event log has it %d times", name, strings.Count(raw, wire.EventProviderSwitched))
		}
	}
	if modelsOf(b.chats()) != "mb" {
		t.Fatal("the standby was not asked")
	}
}

func TestModels_UnknownFieldsAreAbsent(t *testing.T) {
	a := newProvider(t, map[string]int{"gpt-4o": 0, "known": 4096})
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", a.base()), true)
	res, err := c.RuntimeListModels(context.Background(), RuntimeListModelsParams{})
	if err != nil {
		t.Fatal(err)
	}
	probe := true
	all, err := c.RuntimeListProviders(context.Background(), RuntimeListProvidersParams{Probe: &probe, ProbeKey: "vllm"})
	if err != nil {
		t.Fatal(err)
	}
	lists := [][]RuntimeModelEntry{res.Models}
	for _, p := range all.Providers {
		if p.Key == "vllm" {
			lists = append(lists, p.Models)
		}
	}
	want := map[string]string{"gpt-4o": `{"id":"gpt-4o","local":true}`, "known": `{"id":"known","context_tokens":4096,"local":true}`}
	for _, models := range lists {
		if len(models) != 2 {
			t.Fatalf("got %+v", models)
		}
		for _, m := range models {
			if raw, _ := json.Marshal(m); string(raw) != want[m.ID] {
				t.Errorf("got %s, want %s", raw, want[m.ID])
			}
		}
	}
}

// An older session file has no choice, and one without a choice says nothing
// of it.
func TestChatModel_NotInTheFileOfAChatWithoutOne(t *testing.T) {
	a := newProvider(t, nil)
	c, path := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\n", a.base()), true)
	id := startSession(t, c)
	msg{}.must(t, c, id)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), ".orchestra", "sessions", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "model_choice") {
		t.Fatal("the file has a choice nobody made")
	}
}

// waitForWindow waits until the project's client has its model's window.
func waitForWindow(t *testing.T, c *Core, want int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		c.applyDiscoveredModelLimits()
		if int(c.pinned().cfg.EffectiveNumCtx()) == want {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the window is %d", c.pinned().cfg.EffectiveNumCtx())
		}
	}
}
