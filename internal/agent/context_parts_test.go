package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/agent/working"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

func toolStep(id, name, args, result string) []llm.Message {
	return []llm.Message{
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
			ID: id, Type: "function",
			Function: llm.ToolCallFunc{Name: name, Arguments: llm.ToolArguments(args)},
		}}},
		{Role: llm.RoleTool, ToolCallID: id, Content: result},
	}
}

// partsAgent is an agent in a project with the files given, by path, and a
// home directory of its own.
func partsAgent(t *testing.T, files map[string]string) *Agent {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return &Agent{tools: tr, opts: Options{Mode: ModeBuild}, working: working.New("q")}
}

func tokensByPart(cats []ctxCategory) map[string]int {
	out := map[string]int{}
	for _, c := range cats {
		out[c.Key] += c.Tokens
	}
	return out
}

// What fills the context is named, and naming it changes no total: the parts
// add up to what the one conversation row and the one rules row said.
func TestContextParts_SumIsTheSame(t *testing.T) {
	a := partsAgent(t, map[string]string{
		"ORCHESTRA.md":               strings.Repeat("Use tabs. ", 60),
		".orchestra/memory/agent.md": "\n---\n*2026-01-01T00:00:00Z*\n\n" + strings.Repeat("the build is slow. ", 40) + "\n",
	})
	history := []llm.Message{{Role: llm.RoleUser, Content: strings.Repeat("please look ", 100)}}
	history = append(history, toolStep("1", "read", `{"path":"main.go"}`, strings.Repeat("package main\n", 300))...)
	history = append(history, toolStep("2", "bash", `{"command":"go test ./..."}`, strings.Repeat("ok pkg\n", 200))...)
	history = append(history, llm.Message{Role: llm.RoleAssistant, Content: strings.Repeat("it works ", 50)})

	cats := a.contextBreakdown(history)
	got := tokensByPart(cats)
	for _, gone := range []string{"rules", "conversation"} {
		if _, there := got[gone]; there {
			t.Errorf("there is still a %s row", gone)
		}
	}
	for _, key := range []string{"project_doc", "memory", "files", "commands", "messages"} {
		if got[key] <= 0 {
			t.Errorf("%s has %d tokens: %+v", key, got[key], cats)
		}
	}
	for _, key := range []string{"web", "summary"} {
		if _, there := got[key]; there {
			t.Errorf("there is a %s row for nothing", key)
		}
	}
	bpt := a.bytesPerToken()
	near := func(what string, sum, before, parts int) {
		if diff := before - sum; diff < 0 || diff > parts {
			t.Errorf("%s: the parts have %d tokens, the one row had %d", what, sum, before)
		}
	}
	near("history", got["files"]+got["commands"]+got["messages"], historyBytes(history)/bpt, 3)
	near("memory", got["project_doc"]+got["memory"], len(a.turnSystemPromptParts().memory)/bpt, 2)
	if got["files"] < 3900/bpt || got["commands"] < 1400/bpt || got["files"] <= got["commands"] {
		t.Errorf("a part does not hold its tool's result: %+v", cats)
	}
}

func TestContextParts_WhereAnEntryIsCounted(t *testing.T) {
	const body = "0123456789"
	for name, want := range map[string]string{
		"read": "files", "fs.read": "files", "write": "files", "edit": "files", "grep": "files", "explore": "files",
		"lsp.references": "files", "fs.rename": "files",
		"bash": "commands", "exec.run": "commands", "bash.output": "commands", "git.status": "commands",
		"git.commit": "commands", "gh.pr.view": "commands", "git.worktree.list": "commands",
		"webfetch": "web", "websearch": "web", "browser.snapshot": "web",
		"todowrite": "messages", "task": "messages", "memory_read": "messages", "mcp:Server:tool": "messages", "unheard_of": "messages",
	} {
		hist := toolStep("c", name, `{}`, body)
		if got := historyPartBytes(hist); got[want] != historyBytes(hist) {
			t.Errorf("%s: %v, want all of it in %s", name, got, want)
		}
	}

	one := func(m llm.Message, want string) {
		t.Helper()
		if got := historyPartBytes([]llm.Message{m}); got[want] != historyBytes([]llm.Message{m}) {
			t.Errorf("%+v: %v, want %s", m, got, want)
		}
	}
	one(llm.Message{Role: llm.RoleUser, Content: checkpointHeader + "\n\nGoal: x"}, "summary")
	one(llm.Message{Role: llm.RoleUser, Content: agenthistory.GapMarkerPrefix + " 3 earlier step(s)]"}, "summary")
	one(llm.Message{Role: llm.RoleUser, Parts: []llm.ContentPart{
		{Kind: llm.PartText, Text: screenshotNote}, {Kind: llm.PartImage},
	}}, "web")
	one(llm.Message{Role: llm.RoleTool, ToolCallID: "lost", Content: body}, "messages")

	// One message with text and calls of two parts, and an id used again.
	mixed := llm.Message{Role: llm.RoleAssistant, Content: "both at once", ToolCalls: []llm.ToolCall{
		{ID: "1", Function: llm.ToolCallFunc{Name: "read", Arguments: llm.ToolArguments(`{"path":"a"}`)}},
		{ID: "2", Function: llm.ToolCallFunc{Name: "bash", Arguments: llm.ToolArguments(`{"command":"ls"}`)}},
	}}
	hist := append([]llm.Message{mixed}, toolStep("1", "webfetch", `{"url":"u"}`, body)...)
	got := historyPartBytes(hist)
	sum := 0
	for _, part := range []string{"files", "commands", "messages", "web"} {
		if got[part] <= 0 {
			t.Errorf("nothing in %s: %v", part, got)
		}
		sum += got[part]
	}
	if sum != historyBytes(hist) {
		t.Errorf("the parts have %d bytes of %d", sum, historyBytes(hist))
	}
}

// A project with instructions and no notes has no memory row, and the other
// way round.
func TestContextParts_InstructionsAndNotesApart(t *testing.T) {
	note := "\n---\n*2026-01-01T00:00:00Z*\n\n" + strings.Repeat("a fact. ", 40) + "\n"
	for _, tc := range []struct {
		name        string
		files       map[string]string
		query       string
		doc, memory bool
	}{
		{"neither", nil, "", false, false},
		{"instructions", map[string]string{"ORCHESTRA.md": strings.Repeat("rule. ", 60)}, "", true, false},
		{"notes", map[string]string{".orchestra/memory/agent.md": note}, "", false, true},
		{"instructions of a folder", nil, strings.Repeat("folder rule. ", 20), true, false},
		{"both kinds of instructions", map[string]string{"ORCHESTRA.md": strings.Repeat("rule. ", 60)}, strings.Repeat("folder rule. ", 20), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := partsAgent(t, tc.files)
			a.queryInstructions = tc.query
			got := tokensByPart(a.contextBreakdown(nil))
			if _, there := got["project_doc"]; there != tc.doc {
				t.Errorf("project_doc: %v, want %v: %v", there, tc.doc, got)
			}
			if _, there := got["memory"]; there != tc.memory {
				t.Errorf("memory: %v, want %v: %v", there, tc.memory, got)
			}
		})
	}
}

func TestContextParts_InTheEvent(t *testing.T) {
	a := partsAgent(t, nil)
	var events []AgentEvent
	a.opts.OnEvent = func(e AgentEvent) { events = append(events, e) }
	a.emitPromptContextEstimate(1, append(toolStep("1", "read", `{"path":"a"}`, strings.Repeat("x", 400)),
		llm.Message{Role: llm.RoleAssistant, Content: "it is x"}))
	if len(events) != 1 {
		t.Fatalf("%d events", len(events))
	}
	var payload struct {
		PromptTokens int           `json:"prompt_tokens"`
		Breakdown    []ctxCategory `json:"breakdown"`
	}
	if err := json.Unmarshal([]byte(events[0].Stream.Content), &payload); err != nil {
		t.Fatal(err)
	}
	got, sum := tokensByPart(payload.Breakdown), 0
	for _, n := range got {
		sum += n
	}
	if got["files"] < 100 || sum > payload.PromptTokens {
		t.Errorf("%+v", payload)
	}
	if last := payload.Breakdown[len(payload.Breakdown)-1]; last.Key != "messages" {
		t.Errorf("the last row is %q", last.Key)
	}
	if _, there := tokensByPart(a.contextBreakdown(nil))["messages"]; there {
		t.Error("there is a messages row before anything is said")
	}
}
