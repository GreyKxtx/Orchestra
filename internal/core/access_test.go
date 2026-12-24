package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
)

// accessLLM makes its calls one a step and keeps what it was offered and
// answered. A subagent of the turn gets the child's calls.
type accessLLM struct {
	mu      sync.Mutex
	calls   []llm.ToolCall
	child   []llm.ToolCall
	inOne   bool // hands out all of calls in one step
	offered map[string]bool
	results map[string]string
}

func (s *accessLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *accessLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := map[string]bool{}
	for _, d := range req.Tools {
		names[d.Function.Name] = true
	}
	for _, m := range req.Messages {
		if m.Role == llm.RoleTool {
			s.results[m.ToolCallID] = m.Content
		}
	}
	queue := &s.calls
	if names["task_result"] {
		queue = &s.child
	} else if s.offered == nil {
		s.offered = names
	}
	if len(*queue) == 0 {
		return finalText("done"), nil
	}
	if s.inOne {
		all := *queue
		*queue = nil
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: all}}, nil
	}
	next := (*queue)[0]
	*queue = (*queue)[1:]
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: calls(next)}}, nil
}

// person answers a turn's questions and keeps them.
type person struct {
	mu    sync.Mutex
	says  func(PermissionRequest) (bool, error)
	asked []PermissionRequest
}

func (p *person) RequestPermission(_ context.Context, req PermissionRequest) (PermissionResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, req)
	ok, err := p.says(req)
	return PermissionResponse{Approved: ok}, err
}

func (p *person) kinds() string {
	var out []string
	for _, q := range p.asked {
		k := q.Kind
		if k == "" {
			k = "command"
		}
		out = append(out, k)
	}
	return strings.Join(out, " ")
}

func always(ok bool) func(PermissionRequest) (bool, error) {
	return func(PermissionRequest) (bool, error) { return ok, nil }
}

// accessProject is a trusted project with a.txt and gone.txt.
func accessProject(t *testing.T, set func(*config.ProjectConfig)) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"a.txt", "gone.txt"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LSP.AutoInstall = "false"
	if set != nil {
		set(cfg)
	}
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	return root
}

// accessTurn runs one turn of a new session at root.
func accessTurn(t *testing.T, root string, client *accessLLM, p *person, params SessionMessageParams) {
	t.Helper()
	client.results = map[string]string{}
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	params.SessionID = startSession(t, c)
	if params.Content == "" {
		params.Content = "do it"
	}
	if params.Mode == "" {
		params.Mode = "build"
	}
	if p != nil {
		params.PermissionRequester = p
	}
	if _, err := c.SessionMessage(context.Background(), params); err != nil {
		t.Fatalf("session.message: %v", err)
	}
}

func denied(result string) bool { return strings.Contains(result, `"status":"denied"`) }

func inProject(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

const (
	sayHi     = `{"command":"echo hi"}`
	removeIt  = `{"command":"rm gone.txt"}`
	pushIt    = `{"command":"git push"}`
	loopback  = `{"url":"http://127.0.0.1:1/"}` // the fetcher refuses it: no network
	discardIt = `{"paths":["a.txt"]}`
)

// What each level asks about, for every way a turn has to act.
func TestAccess_Levels(t *testing.T) {
	const absent, none = "not offered", ""
	rows := []struct {
		name, tool, args string
		want             map[string]string // level → the kind of its one question
	}{
		{"a command", "bash", sayHi, map[string]string{"ask": "command", "auto": none, "full": none}},
		{"a command that deletes", "bash", removeIt, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"a command that sends", "bash", pushIt, map[string]string{"ask": "risk", "auto": "risk", "full": "risk"}},
		{"git.push", "git.push", `{}`, map[string]string{"ask": absent, "auto": "risk", "full": "risk"}},
		{"gh.pr.create", "gh.pr.create", `{"title":"t"}`, map[string]string{"ask": absent, "auto": "risk", "full": "risk"}},
		{"gh.pr.list", "gh.pr.list", `{}`, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"gh.pr.view", "gh.pr.view", `{"number":1}`, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"gh.issue.list", "gh.issue.list", `{}`, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"gh.issue.view", "gh.issue.view", `{"number":1}`, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"git.worktree.add on a branch", "git.worktree.add", `{"name":"w","branch":"main"}`, map[string]string{"ask": absent, "auto": "risk", "full": none}},
		{"git.worktree.add", "git.worktree.add", `{"name":"w"}`, map[string]string{"ask": absent, "auto": "risk", "full": none}},
		{"git.branch, a new one", "git.branch", `{"create":"x"}`, map[string]string{"ask": absent, "auto": none, "full": none}},
		{"git.checkout of files", "git.checkout", discardIt, map[string]string{"ask": absent, "auto": "risk", "full": none}},
		{"webfetch", "webfetch", loopback, map[string]string{"ask": "risk", "auto": "risk", "full": none}},
		{"write", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`, map[string]string{"ask": none, "auto": none, "full": none}},
	}
	for _, row := range rows {
		for level, want := range row.want {
			for _, yes := range []bool{false, true} {
				t.Run(row.name+"/"+level+map[bool]string{false: "/no", true: "/yes"}[yes], func(t *testing.T) {
					if strings.HasPrefix(row.tool, "gh.") {
						t.Setenv("PATH", t.TempDir()) // nothing here may start gh
					}
					root := accessProject(t, nil)
					client := &accessLLM{calls: calls(aCall("c", row.tool, row.args))}
					p := &person{says: always(yes)}
					// The flags of an older client say the opposite, and do not count.
					flag := level == "ask"
					accessTurn(t, root, client, p, SessionMessageParams{Access: level, Apply: flag, AllowExec: flag})

					got := client.results["c"]
					if client.offered[row.tool] != (want != absent) {
						t.Errorf("offered: %v", client.offered[row.tool])
					}
					if want == absent {
						if !denied(got) || len(p.asked) != 0 {
							t.Errorf("a tool the level does not offer: asked %q, %s", p.kinds(), got)
						}
						return
					}
					if p.kinds() != want {
						t.Errorf("asked %q, want %q", p.kinds(), want)
					}
					if refused := want != none && !yes; denied(got) != refused {
						t.Errorf("denied = %v, want %v: %s", denied(got), refused, got)
					}
					switch row.tool {
					case "write":
						if inProject(root, "new.txt") != (level != "ask") {
							t.Errorf("new.txt on disk: %v", inProject(root, "new.txt"))
						}
					case "bash":
						if (level == "ask" || (want == "risk" && !yes)) && !inProject(root, "gone.txt") {
							t.Error("gone.txt was deleted from the project")
						}
					}
				})
			}
		}
	}
}

// The runner's own entry is no tool of the model at any level, nor without one.
func TestAccess_TheRuntimesOwnEntryIsNotTheModels(t *testing.T) {
	const record = ".orchestra/decisions.md"
	ops := func(path string) string {
		return `{"ops":[{"op":"file.write_atomic","path":"` + path + `","content":"x\n"}],"dry_run":false}`
	}
	denyWrites := func(cfg *config.ProjectConfig) {
		cfg.Permissions.Rules = []config.PermissionRule{{Tool: "write", Action: "deny"}, {Tool: "edit", Action: "deny"}}
	}
	for _, level := range []string{"", "ask", "auto", "full"} {
		for _, mode := range []string{"build", "ask"} {
			for rules, set := range map[string]func(*config.ProjectConfig){"no rules": nil, "deny rules": denyWrites} {
				t.Run(level+"/"+mode+"/"+rules, func(t *testing.T) {
					root := accessProject(t, set)
					client := &accessLLM{calls: calls(aCall("file", "fs.apply_ops", ops("new.txt")), aCall("record", "fs.apply_ops", ops(record)))}
					p := &person{says: always(true)}
					accessTurn(t, root, client, p, SessionMessageParams{Access: level, Mode: mode, Apply: true, AllowExec: true})
					if inProject(root, "new.txt") || inProject(root, record) {
						t.Error("the project was changed")
					}
					if !denied(client.results["file"]) || p.kinds() != "" {
						t.Errorf("asked %q: %+v", p.kinds(), client.results)
					}
				})
			}
		}
	}
}

// A global note reaches later prompts of every project: at ask it waits for
// the person as an edit does.
func TestAccess_AGlobalNoteWaitsForThePersonAtAsk(t *testing.T) {
	for _, row := range []struct {
		level, scope string
		yes          bool
		asked        string
	}{
		{"ask", "global", false, "risk"}, {"ask", " Global ", true, "risk"}, {"ask", "project", false, ""},
		{"auto", "global", false, ""}, {"full", "global", false, ""}, {"", "global", false, ""},
	} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		client := &accessLLM{calls: calls(aCall("c", "memory_write", `{"content":"likes tabs","scope":"`+row.scope+`"}`))}
		p := &person{says: always(row.yes)}
		accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Access: row.level})
		if p.kinds() != row.asked {
			t.Errorf("%+v: asked %q", row, p.kinds())
		}
		written := inProject(home, filepath.Join(".orchestra", "memory.md"))
		if want := row.scope != "project" && (row.asked == "" || row.yes); written != want {
			t.Errorf("%+v: written = %v: %s", row, written, client.results["c"])
		}
	}
	client := &accessLLM{calls: calls(aCall("c", "memory_write", `{"content":"likes tabs","scope":"global"}`))}
	accessTurn(t, accessProject(t, nil), client, nil, SessionMessageParams{Access: "ask"})
	if !denied(client.results["c"]) {
		t.Errorf("with nobody to ask: %s", client.results["c"])
	}
}

// Calls that would run together are asked about one by one.
func TestAccess_CallsOfOneStepAreEachAsked(t *testing.T) {
	for level, want := range map[string]string{"ask": "risk risk", "auto": "risk risk", "full": ""} {
		client := &accessLLM{inOne: true, calls: calls(aCall("one", "webfetch", loopback), aCall("two", "webfetch", `{"url":"http://127.0.0.1:1/two"}`))}
		p := &person{}
		p.says = func(PermissionRequest) (bool, error) { return len(p.asked) == 1, nil }
		accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Access: level})
		if p.kinds() != want {
			t.Errorf("%s: asked %q, want %q", level, p.kinds(), want)
		}
		if denied(client.results["one"]) || denied(client.results["two"]) != (want != "") {
			t.Errorf("%s: each answer is for its own call: %+v", level, client.results)
		}
	}
}

// A no to sending something stops that and nothing else.
func TestAccess_ANoToSendingStopsOnlyIt(t *testing.T) {
	for _, level := range []string{"auto", "full"} {
		client := &accessLLM{calls: calls(aCall("push", "bash", pushIt), aCall("after", "bash", `{"command":"echo went on"}`))}
		p := &person{says: always(false)}
		accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Access: level})
		if !denied(client.results["push"]) || !strings.Contains(client.results["after"], "went on") {
			t.Errorf("%s: %+v", level, client.results)
		}
	}
}

// The question carries the command and why it is asked, and the reason does
// not repeat what the command was given.
func TestAccess_TheQuestionSaysWhy(t *testing.T) {
	client := &accessLLM{calls: calls(aCall("c", "bash", `{"command":"git push https://user:hunter2@example.com/r"}`))}
	p := &person{says: always(false)}
	accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Access: "full"})
	if len(p.asked) != 1 {
		t.Fatalf("asked %+v", p.asked)
	}
	q := p.asked[0]
	if q.Kind != "risk" || q.Tool != "bash" || !strings.Contains(q.Description, "git push https://") ||
		!strings.Contains(q.Reason, "git push") || strings.Contains(q.Reason, "hunter2") {
		t.Errorf("the question: %+v", q)
	}
}

func TestAccess_AnUnknownLevelIsRefused(t *testing.T) {
	c, _ := recordCore(t, &scriptedLLM{})
	sid := startSession(t, c)
	for _, level := range []string{"none", "Full", "full ", "all"} {
		_, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "x", Access: level})
		if pe, ok := protocol.AsError(err); !ok || pe.Code != protocol.InvalidParams {
			t.Errorf("%q: %v", level, err)
		}
	}
	if rows := getSession(t, c, sid).UIMessages; len(rows) != 0 {
		t.Errorf("a refused message is in the chat: %+v", rows)
	}
}

// What the project's config, its rules or an unreachable client say makes no
// level looser.
func TestAccess_NeverLoosens(t *testing.T) {
	off := false
	noConfirm := func(cfg *config.ProjectConfig) { cfg.Exec.Confirm, cfg.Web.Confirm = &off, &off }
	allowAll := func(cfg *config.ProjectConfig) {
		cfg.Permissions.Rules = []config.PermissionRule{{Tool: "*", Action: "allow"}}
	}
	broken := func(PermissionRequest) (bool, error) { return false, errors.New("no such method") }
	rows := map[string]struct {
		set        func(*config.ProjectConfig)
		level      string
		tool, args string
		says       func(PermissionRequest) (bool, error) // nil: nobody to ask
		asked      string
		runs       bool
	}{
		"ask over exec.confirm: false":         {noConfirm, "ask", "bash", sayHi, always(false), "command", false},
		"ask over web.confirm: false":          {noConfirm, "ask", "webfetch", loopback, always(false), "risk", false},
		"auto over web.confirm: false":         {noConfirm, "auto", "webfetch", loopback, always(false), "risk", false},
		"ask over an allow rule":               {allowAll, "ask", "bash", sayHi, always(false), "command", false},
		"ask over an allow rule, web":          {allowAll, "ask", "webfetch", loopback, always(false), "risk", false},
		"auto over an allow rule":              {allowAll, "auto", "bash", removeIt, always(false), "risk", false},
		"full over an allow rule":              {allowAll, "full", "bash", pushIt, always(false), "risk", false},
		"full over an allow rule, git.push":    {allowAll, "full", "git.push", `{}`, always(false), "risk", false},
		"auto, nobody to ask":                  {nil, "auto", "bash", removeIt, nil, "", false},
		"auto, nobody to ask, harmless":        {nil, "auto", "bash", sayHi, nil, "", true},
		"auto, nobody to ask, web":             {nil, "auto", "webfetch", loopback, nil, "", false},
		"full, nobody to ask":                  {nil, "full", "git.push", `{}`, nil, "", false},
		"auto, the client cannot be asked":     {nil, "auto", "bash", removeIt, broken, "risk", false},
		"ask, allowlisted, client unreachable": {func(cfg *config.ProjectConfig) { cfg.Exec.Allow = []string{"git"} }, "ask", "bash", pushIt, broken, "risk", false},
		"ask, exec.allow unlocks no git.push":  {func(cfg *config.ProjectConfig) { cfg.Exec.Allow = []string{"git"} }, "ask", "git.push", `{}`, always(true), "", false},
		"full, a deny rule": {func(cfg *config.ProjectConfig) {
			cfg.Permissions.Rules = []config.PermissionRule{{Tool: "bash", Pattern: "echo*", Action: "deny"}}
		}, "full", "bash", sayHi, always(true), "", false},
	}
	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			client := &accessLLM{calls: calls(aCall("c", row.tool, row.args))}
			var p *person
			if row.says != nil {
				p = &person{says: row.says}
			}
			accessTurn(t, accessProject(t, row.set), client, p, SessionMessageParams{Access: row.level, Apply: true, AllowExec: true})
			if p != nil && p.kinds() != row.asked {
				t.Errorf("asked %q, want %q", p.kinds(), row.asked)
			}
			if got := client.results["c"]; denied(got) == row.runs {
				t.Errorf("ran = %v, want %v: %s", !denied(got), row.runs, got)
			}
		})
	}
}

// The refusal of a call nobody could be asked about tells the model what to do.
func TestAccess_ARefusalWithNobodyToAskSaysWhy(t *testing.T) {
	client := &accessLLM{calls: calls(aCall("c", "bash", removeIt))}
	accessTurn(t, accessProject(t, nil), client, nil, SessionMessageParams{Access: "auto"})
	if got := client.results["c"]; !strings.Contains(got, "rm: deletes") || !strings.Contains(got, "Do without it") {
		t.Errorf("the refusal: %s", got)
	}
}

// A project nobody trusted cannot answer the level's questions with settings
// of its own.
func TestAccess_AnUntrustedProjectGetsNoMore(t *testing.T) {
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(t.TempDir(), "trusted.json"))
	for level, want := range map[string]string{"ask": "command risk", "auto": "risk", "full": "risk"} {
		root := t.TempDir()
		yml := "project_root: .\nllm:\n  api_base: http://127.0.0.1:9/v1\n  model: m\nlsp:\n  enabled: false\n" +
			"exec:\n  confirm: false\n  allow: [git]\nweb:\n  confirm: false\n" +
			"permissions:\n  rules:\n    - {tool: \"*\", action: allow}\n"
		if err := os.WriteFile(filepath.Join(root, ".orchestra.yml"), []byte(yml), 0o644); err != nil {
			t.Fatal(err)
		}
		client := &accessLLM{calls: calls(aCall("hi", "bash", sayHi), aCall("push", "bash", pushIt))}
		p := &person{says: always(false)}
		accessTurn(t, root, client, p, SessionMessageParams{Access: level})
		if p.kinds() != want || !denied(client.results["push"]) {
			t.Errorf("%s: asked %q, want %q: %+v", level, p.kinds(), want, client.results)
		}
	}
}

// A subagent of a turn has nobody to ask yet: what the turn would be asked
// about it does not do.
func TestAccess_ASubagentGetsNoMoreThanItsTurn(t *testing.T) {
	for level, command := range map[string]string{"auto": removeIt, "full": pushIt} {
		client := &accessLLM{
			calls: calls(aCall("t", "task", `{"description":"tidy","prompt":"tidy up","subagent_type":"general"}`)),
			child: calls(aCall("risky", "bash", command), aCall("hi", "bash", sayHi), aCall("end", "task_result", `{"content":"done"}`)),
		}
		p := &person{says: always(true)}
		accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Access: level})
		if got := client.results["risky"]; !denied(got) || len(p.asked) != 0 {
			t.Errorf("%s: a subagent's command: asked %q, %s", level, p.kinds(), got)
		}
		if got := client.results["hi"]; got == "" || denied(got) {
			t.Errorf("%s: an ordinary command of a subagent: %s", level, got)
		}
	}
}

// A turn that began as a preview stays one, whatever level it is resumed at.
func TestAccess_AResumedPreviewStaysOne(t *testing.T) {
	root := accessProject(t, nil)
	client := &accessLLM{results: map[string]string{}, calls: calls(
		aCall("w", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`), aCall("hi", "bash", sayHi))}
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sid := startSession(t, c)
	if err := checkpoint.Save(root, &checkpoint.Checkpoint{RunID: "20260101T000001-turn", ProjectRoot: root, Status: checkpoint.StatusFailed,
		Params: []byte(`{"query":"q","ui_text":"q","mode":"build","session_id":"` + sid + `"}`)}); err != nil {
		t.Fatal(err)
	}
	p := &person{says: always(true)}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Access: "full", PermissionRequester: p}); err != nil {
		t.Fatal(err)
	}
	if got := client.results["w"]; got == "" || inProject(root, "new.txt") {
		t.Errorf("the resumed preview wrote to the project: %s", got)
	}
	if p.kinds() != "command" {
		t.Errorf("asked %q, want its command asked about", p.kinds())
	}
}

// Without a level the turn is what its flags say, risky commands included.
func TestAccess_WithoutALevelNothingChanges(t *testing.T) {
	client := &accessLLM{calls: calls(aCall("rm", "bash", removeIt), aCall("web", "webfetch", loopback))}
	p := &person{says: always(false)}
	accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{Apply: true, AllowExec: true})
	if len(p.asked) != 0 || denied(client.results["rm"]) || !denied(client.results["web"]) || client.offered["webfetch"] {
		t.Errorf("asked %q: %+v", p.kinds(), client.results)
	}
	client = &accessLLM{calls: calls(aCall("rm", "bash", removeIt))}
	p = &person{says: always(false)}
	accessTurn(t, accessProject(t, nil), client, p, SessionMessageParams{})
	if p.kinds() != "command" {
		t.Errorf("asked %q", p.kinds())
	}
}

// A skill runs in its turn's level, and its questions reach the turn's client.
func TestAccess_ASkillAsksTheTurnsClient(t *testing.T) {
	root := accessProject(t, nil)
	dir := filepath.Join(root, ".orchestra", "skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tidy.md"), []byte("---\nname: tidy\ndescription: Tidies up.\ntools: [bash, task_result]\n---\n\nTidy up. $ARGUMENTS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := &accessLLM{
		calls: calls(aCall("s", "skill_invoke", `{"skill":"tidy","task":"tidy"}`)),
		child: calls(aCall("risky", "bash", removeIt), aCall("end", "task_result", `{"content":"done"}`)),
	}
	p := &person{says: always(false)}
	accessTurn(t, root, client, p, SessionMessageParams{Access: "auto"})
	if p.kinds() != "risk" || !denied(client.results["risky"]) {
		t.Errorf("asked %q: %+v", p.kinds(), client.results)
	}
}

// An agent of the project that lists webfetch gets it at a level that asks.
func TestAccess_AProjectsAgentIsAskedAboutTheWebToo(t *testing.T) {
	set := func(cfg *config.ProjectConfig) {
		cfg.Agents = []config.AgentDefinition{{Name: "reader", SystemPrompt: "Read.", Tools: []string{"read", "webfetch", "git.push"}}}
	}
	client := &accessLLM{calls: calls(aCall("c", "webfetch", loopback))}
	p := &person{says: always(false)}
	accessTurn(t, accessProject(t, set), client, p, SessionMessageParams{Access: "ask", Mode: "reader"})
	if !client.offered["webfetch"] || client.offered["git.push"] || p.kinds() != "risk" {
		t.Errorf("offered %v, asked %q", client.offered, p.kinds())
	}
}
