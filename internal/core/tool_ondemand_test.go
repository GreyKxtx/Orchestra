package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// onDemandChat is a chat whose model has a window of so many tokens.
func onDemandChat(t *testing.T, window int, family string) (*Core, *turnScript) {
	t.Helper()
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LSP.AutoInstall = "false"
	cfg.LLM.PromptFamily = family
	cfg.LLM.ExtraBody = map[string]any{"num_ctx": window}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ORCHESTRA.md"), []byte("THE-RULE-OF-THE-PROJECT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := &turnScript{}
	c, err := New(root, Options{LLMClient: script})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.SessionStart(SessionStartParams{SessionID: "s"}); err != nil {
		t.Fatal(err)
	}
	return c, script
}

func sendOnDemand(t *testing.T, c *Core, mode string, onEvent func(string, any)) {
	t.Helper()
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{
		SessionID: "s", Content: "look at the memory", Mode: mode, Access: string(permission.AccessAsk),
		PermissionRequester: namedRequester{}, OnEvent: onEvent,
	}); err != nil {
		t.Fatal(err)
	}
}

func offers(req llm.CompleteRequest, name string) bool {
	return slices.ContainsFunc(req.Tools, func(d llm.ToolDef) bool { return d.Function.Name == name })
}

func surface(t *testing.T, req llm.CompleteRequest) string {
	t.Helper()
	raw, err := json.Marshal(req.Tools)
	if err != nil {
		t.Fatal(err)
	}
	return req.Messages[0].Content + string(raw)
}

func numbered(id string, resp *llm.CompleteResponse) scriptStep {
	resp.Message.ToolCalls[0].ID = id
	return scriptStep{resp: resp}
}

// A tool the request only names is asked for its schema and then used, in a
// real turn; what every request of the turn carries stays the same to the byte.
func TestToolOnDemand_LoadedAndUsedInATurn(t *testing.T) {
	for _, tc := range []struct{ mode, family, tool, args, param, want string }{
		{"build", "local", "memory_read", `{"layer":"orchestra"}`, "max_kb", "THE-RULE-OF-THE-PROJECT"},
		{"build", "gpt", "memory_read", `{"layer":"orchestra"}`, "max_kb", "THE-RULE-OF-THE-PROJECT"},
		{"ask", "local", "project_check", `{"limit":3}`, "criterion", `"findings"`},
	} {
		c, script := onDemandChat(t, 20_000, tc.family)
		script.then(
			numbered("c1", toolCall("tool_load", `{"name":"`+tc.tool+`"}`)),
			numbered("c2", toolCall("tool_load", `{"name":"`+tc.tool+`","args":`+tc.args+`}`)),
		)
		var called []string
		sendOnDemand(t, c, tc.mode, func(_ string, params any) {
			if ev, ok := params.(wire.AgentEvent); ok && ev.Type == wire.EventToolCallCompleted {
				called = append(called, ev.ToolCallName)
			}
		})
		if len(script.saw) != 3 {
			t.Fatalf("%v: %d requests, want 3", tc, len(script.saw))
		}
		first := script.saw[0]
		if offers(first, tc.tool) || !offers(first, "tool_load") || !strings.Contains(first.Messages[0].Content, "- "+tc.tool+" — ") {
			t.Errorf("%s in %s has to be named and not sent whole", tc.tool, tc.mode)
		}
		for i, req := range script.saw {
			if surface(t, req) != surface(t, first) {
				t.Errorf("%v: request %d has another prompt or other tools", tc, i+1)
			}
		}
		reply := func(id string) string {
			for _, m := range script.saw[2].Messages {
				if m.Role == llm.RoleTool && m.ToolCallID == id {
					return m.Content
				}
			}
			return ""
		}
		if got := reply("c1"); !strings.Contains(got, `"parameters"`) || !strings.Contains(got, tc.param) {
			t.Errorf("%v: tool_load answered %s", tc, got)
		}
		if got := reply("c2"); !strings.Contains(got, tc.want) {
			t.Errorf("%v: the loaded tool answered %s", tc, got)
		}
		var kept []string
		for _, m := range script.saw[2].Messages {
			for _, call := range m.ToolCalls {
				kept = append(kept, call.Function.Name+string(call.Function.Arguments))
			}
		}
		if want := []string{`tool_load{"name":"` + tc.tool + `"}`, tc.tool + tc.args}; !slices.Equal(kept, want) {
			t.Errorf("%v: the history has %q, want %q", tc, kept, want)
		}
		if got := strings.Join(called, " "); got != "tool_load "+tc.tool {
			t.Errorf("%v: the client heard of %q", tc, got)
		}
	}
}

// A window learned between two turns counts from the second one.
func TestToolOnDemand_AnotherWindowFromTheNextTurn(t *testing.T) {
	c, script := onDemandChat(t, 20_000, "local")
	setWindow := func(n int) {
		t.Helper()
		e, err := c.editConfig(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer e.done()
		e.cfg.LLM.ExtraBody = map[string]any{"num_ctx": n}
		if _, err := e.commit(false); err != nil {
			t.Fatal(err)
		}
	}
	script.then(numbered("c1", toolCall("todoread", `{}`)))
	script.between = func(n int) {
		if n == 0 {
			setWindow(200_000)
		}
	}
	sendOnDemand(t, c, "build", nil)
	if len(script.saw) != 2 || surface(t, script.saw[0]) != surface(t, script.saw[1]) || offers(script.saw[1], "memory_read") {
		t.Fatalf("%d requests; the surface changed in the middle of the turn", len(script.saw))
	}
	script.between = nil
	script.then()
	sendOnDemand(t, c, "build", nil)
	if now := script.saw[0]; !offers(now, "memory_read") || offers(now, "tool_load") {
		t.Error("the next turn does not have the tools of the new window")
	}
}
