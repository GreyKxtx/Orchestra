package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tasks"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// childLLM is accessLLM that also keeps what its child was offered.
type childLLM struct {
	accessLLM
	childOffered map[string]bool
}

func (s *childLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	names := map[string]bool{}
	for _, d := range req.Tools {
		names[d.Function.Name] = true
	}
	if names["task_result"] {
		s.mu.Lock()
		s.childOffered = names
		s.mu.Unlock()
	}
	return s.accessLLM.Complete(ctx, req)
}

// newChildLLM hands its child the calls, and the turn a task to start it with.
func newChildLLM(child ...llm.ToolCall) *childLLM {
	return &childLLM{accessLLM: accessLLM{
		results: map[string]string{},
		calls:   calls(aCall("t", "task", `{"description":"tidy","prompt":"tidy up","subagent_type":"general"}`)),
		child:   append(child, aCall("end", "task_result", `{"content":"done"}`)),
	}}
}

// messageAt runs one turn of a new session at a level.
func messageAt(t *testing.T, root string, client llm.Client, ask PermissionRequester, level string) {
	t.Helper()
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	params := SessionMessageParams{SessionID: startSession(t, c), Content: "do it", Mode: "build", Access: level, PermissionRequester: ask}
	if _, err := c.SessionMessage(context.Background(), params); err != nil {
		t.Fatalf("session.message: %v", err)
	}
}

// A helper is asked about what its turn is asked about: by the turn's client,
// under the helper's name, whatever the config consents to. What sends data
// outside by a tool of its own is not a helper's at any level.
func TestAccess_ChildAsksTheTurnsClient(t *testing.T) {
	off := false
	noConfirm := func(cfg *config.ProjectConfig) { cfg.Exec.Confirm, cfg.Web.Confirm = &off, &off }
	for level, want := range map[string]string{"ask": "command risk risk risk", "auto": "risk risk risk", "full": "risk"} {
		for _, yes := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", level, yes), func(t *testing.T) {
				root := accessProject(t, noConfirm)
				client := newChildLLM(aCall("hi", "bash", sayHi), aCall("push", "git.push", `{}`), aCall("rm", "bash", removeIt),
					aCall("pr", "gh.pr.create", `{"title":"t"}`), aCall("web", "webfetch", loopback), aCall("send", "bash", pushIt))
				// The harmless command is always allowed: three refusals end a run.
				p := &person{says: func(q PermissionRequest) (bool, error) { return yes || q.Kind == "", nil }}
				messageAt(t, root, client, p, level)

				if p.kinds() != want {
					t.Errorf("asked %q, want %q", p.kinds(), want)
				}
				for _, q := range p.asked {
					if q.Agent != "general" || q.TaskID == "" || !strings.Contains(q.Reason, "general ("+q.TaskID+")") || strings.Contains(q.Description, "general") {
						t.Errorf("the question does not name its helper: %+v", q)
					}
				}
				if denied(client.results["send"]) == yes || denied(client.results["hi"]) {
					t.Errorf("each answer is for its call: %+v", client.results)
				}
				// A no stops the command, at full as at auto.
				if ran := strings.Contains(client.results["send"], "exit_code"); ran != yes {
					t.Errorf("git push ran = %v after the answer %v: %s", ran, yes, client.results["send"])
				}
				if ran := strings.Contains(client.results["rm"], "exit_code"); ran != (yes || level == "full") {
					t.Errorf("rm ran = %v: %s", ran, client.results["rm"])
				}
				for id, tool := range map[string]string{"push": "git.push", "pr": "gh.pr.create"} {
					if client.childOffered[tool] || !denied(client.results[id]) || !strings.Contains(client.results[id], "not a subagent's") {
						t.Errorf("%s: offered %v: %s", tool, client.childOffered[tool], client.results[id])
					}
				}
			})
		}
	}
}

// With nobody to ask the helper is refused, and told what to do instead.
func TestAccess_AChildWithNobodyToAskIsRefused(t *testing.T) {
	for _, level := range []string{"ask", "auto"} {
		client := newChildLLM(aCall("rm", "bash", removeIt))
		root := accessProject(t, nil)
		messageAt(t, root, client, nil, level)
		if got := client.results["rm"]; !denied(got) || !inProject(root, "gone.txt") {
			t.Errorf("%s: %s", level, got)
		} else if level == "auto" && !strings.Contains(got, "Do without it") {
			t.Errorf("the refusal does not help: %s", got)
		}
	}
}

// Without a level a helper has what it had: no questions of its own.
func TestAccess_AChildWithoutALevelAsksNothing(t *testing.T) {
	client := newChildLLM(aCall("rm", "bash", removeIt))
	p := &person{says: always(true)}
	messageAt(t, accessProject(t, nil), client, p, "")
	if len(p.asked) != 0 || client.childOffered["bash"] || !denied(client.results["rm"]) {
		t.Errorf("asked %q, offered bash %v: %s", p.kinds(), client.childOffered["bash"], client.results["rm"])
	}
}

var taskID = regexp.MustCompile(`task_\d+_\d+`)

// twoHelpers starts two subagents at once; each runs a command of its own and
// says what it was answered.
type twoHelpers struct {
	mu      sync.Mutex
	results map[string]string
}

func (s *twoHelpers) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *twoHelpers) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	text, answered := "", ""
	var started []string
	for _, m := range req.Messages {
		if m.Role == llm.RoleUser {
			text += m.Content
		}
		if m.Role == llm.RoleTool {
			answered = m.Content
			started = append(started, taskID.FindString(m.Content))
		}
	}
	for _, who := range []string{"one", "two"} {
		if !strings.Contains(text, "HELPER-"+who) {
			continue
		}
		if answered == "" {
			return toolCall("bash", `{"command":"rm `+who+`.txt"}`), nil
		}
		s.mu.Lock()
		s.results[who] = answered
		s.mu.Unlock()
		return toolCall("task_result", `{"content":"done"}`), nil
	}
	if answered != "" {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.results) == 2 {
			return finalText("done"), nil
		}
		ids, _ := json.Marshal(started)
		return toolCall("task_wait", `{"task_ids":`+string(ids)+`}`), nil
	}
	spawn := func(who string) llm.ToolCall {
		return aCall(who, "task_spawn", `{"goal":"HELPER-`+who+`","prompt":"HELPER-`+who+`","subagent_type":"general"}`)
	}
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: calls(spawn("one"), spawn("two"))}}, nil
}

// helpersProject has the two files the helpers delete.
func helpersProject(t *testing.T) string {
	root := accessProject(t, nil)
	for _, f := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// Two helpers that ask at once are answered one by one, each with its own
// answer, and every question says whose turn it is.
func TestAccess_TwoChildrenEachGetTheirOwnAnswer(t *testing.T) {
	root := helpersProject(t)
	client := &twoHelpers{results: map[string]string{}}
	var mu sync.Mutex
	open, ids := 0, map[string]bool{}
	ask := &rpcPermissionRequester{requestFn: func(_ context.Context, _ string, params, result any) error {
		q := params.(wire.PermissionRequest)
		mu.Lock()
		open++
		ids[q.TaskID] = true
		if open != 1 || q.SessionID == "" || q.TurnID == "" || q.Agent != "general" || q.TaskID == "" {
			t.Errorf("open %d: %+v", open, q)
		}
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		open--
		mu.Unlock()
		raw, _ := json.Marshal(PermissionResponse{Approved: strings.Contains(q.Description, "one.txt")})
		return json.Unmarshal(raw, result)
	}}
	messageAt(t, root, client, ask, "auto")
	if len(ids) != 2 || denied(client.results["one"]) || !denied(client.results["two"]) {
		t.Errorf("asked by %v: %+v", ids, client.results)
	}
}

// Stopping a turn takes back the question of a helper that is still running,
// and the one behind it does not wait for an answer. A stop reaches the helpers
// one after another: the second may be let through in between, and its question
// is then taken back like the first.
func TestAccess_AStoppedTurnLeavesNoChildsQuestionOpen(t *testing.T) {
	root := helpersProject(t)
	c, err := New(root, Options{LLMClient: &twoHelpers{results: map[string]string{}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sid := startSession(t, c)
	var mu sync.Mutex
	put, open := 0, 0
	first := make(chan struct{})
	ask := &rpcPermissionRequester{requestFn: func(ctx context.Context, _ string, _, _ any) error {
		mu.Lock()
		put++
		open++
		if put == 1 {
			close(first)
		}
		mu.Unlock()
		<-ctx.Done()
		mu.Lock()
		open--
		mu.Unlock()
		return ctx.Err()
	}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "x", Mode: "build", Access: "auto", PermissionRequester: ask})
	}()
	await := func(ch chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(30 * time.Second):
			t.Fatal(what)
		}
	}
	await(first, "no helper asked")
	if err := c.SessionCancel(SessionCancelParams{SessionID: sid}); err != nil {
		t.Fatal(err)
	}
	await(done, "the turn did not stop")
	mu.Lock()
	defer mu.Unlock()
	if open != 0 {
		t.Errorf("%d questions put, %d still open", put, open)
	}
}

// A caller that was stopped does not get its turn to ask, also when that comes
// at the same moment.
func TestAskQueue_AStoppedCallerDoesNotAsk(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var q askQueue
	for range 100 {
		if q.enter(ctx) == nil {
			t.Fatal("let through")
		}
	}
	if err := q.enter(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// accessDoors run a skill, and a workflow of that one stage, at a level.
var accessDoors = map[string]func(c *Core, p PermissionRequester, level string) error{
	"skill:runner": func(c *Core, p PermissionRequester, level string) error {
		_, err := c.SkillInvoke(context.Background(), SkillInvokeParams{Name: "runner", Access: level, AllowExec: level == "ask", PermissionRequester: p})
		return err
	},
	"stage:runner": func(c *Core, p PermissionRequester, level string) error {
		_, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "run", Arguments: "x", Access: level, Apply: level == "ask" || level == "", AllowExec: level == "ask", PermissionRequester: p})
		return err
	},
}

func runnerProject(t *testing.T, client llm.Client) *Core {
	t.Helper()
	off := false
	c := noterProject(t, client, func(cfg *config.ProjectConfig) { cfg.Exec.Confirm, cfg.Web.Confirm = &off, &off })
	writeSkill(t, c.workspaceRoot, "runner.md", "---\nname: runner\ndescription: runs\ntools: [write, bash, webfetch, git.push, task_result]\n---\nRun it.\n")
	writeYAML(t, c.workspaceRoot, "run.yaml", "name: run\nstages:\n  - id: go\n    skill: runner\n")
	if err := os.WriteFile(filepath.Join(c.workspaceRoot, "gone.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return c
}

// A skill or a workflow started by itself runs at the level it is given, as a
// turn does: over the flags beside it and the config's standing consent.
func TestAccess_SkillInvokeAndWorkflowRunTakeALevel(t *testing.T) {
	for door, run := range accessDoors {
		for level, want := range map[string]string{"ask": "command risk risk", "auto": "risk risk", "full": ""} {
			t.Run(door+"/"+level, func(t *testing.T) {
				client := newChildLLM(aCall("w", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`), aCall("hi", "bash", sayHi),
					aCall("rm", "bash", removeIt), aCall("web", "webfetch", loopback), aCall("push", "git.push", `{}`))
				c := runnerProject(t, client)
				p := &person{says: always(false)}
				if err := run(c, p, level); err != nil {
					t.Fatal(err)
				}
				if p.kinds() != want {
					t.Errorf("asked %q, want %q", p.kinds(), want)
				}
				for _, q := range p.asked {
					if q.Agent != door || !strings.Contains(q.Reason, door) {
						t.Errorf("the question: %+v", q)
					}
				}
				if client.childOffered["git.push"] || !denied(client.results["push"]) {
					t.Errorf("git.push: %s", client.results["push"])
				}
				if denied(client.results["rm"]) != (level != "full") {
					t.Errorf("rm: %s", client.results["rm"])
				}
				if wrote := inProject(c.workspaceRoot, "new.txt"); wrote != (door == "stage:runner" && level != "ask") {
					t.Errorf("new.txt in the project: %v", wrote)
				}
			})
		}
		t.Run(door+"/nobody to ask", func(t *testing.T) {
			client := newChildLLM(aCall("rm", "bash", removeIt))
			c := runnerProject(t, client)
			if err := run(c, nil, "auto"); err != nil || !denied(client.results["rm"]) || !inProject(c.workspaceRoot, "gone.txt") {
				t.Errorf("%v: %s", err, client.results["rm"])
			}
		})
		// skill.invoke is always a preview, so it has no git.push; this workflow applies.
		t.Run(door+"/no level", func(t *testing.T) {
			client := newChildLLM(aCall("rm", "bash", removeIt))
			p := &person{says: always(false)}
			if err := run(runnerProject(t, client), p, ""); err != nil || len(p.asked) != 0 || denied(client.results["rm"]) || client.childOffered["git.push"] != (door == "stage:runner") {
				t.Errorf("%v: asked %q, offered %v: %s", err, p.kinds(), client.childOffered, client.results["rm"])
			}
		})
		t.Run(door+"/unknown level", func(t *testing.T) {
			err := run(runnerProject(t, newChildLLM()), nil, "Full")
			if pe, ok := protocol.AsError(err); !ok || pe.Code != protocol.InvalidParams {
				t.Errorf("%v", err)
			}
		})
	}
}

// recorded puts a turn its core did not finish beside session sid.
func recorded(t *testing.T, root, sid, params string, records []tasks.TaskRecord) {
	t.Helper()
	raw, _ := json.Marshal(records)
	if err := checkpoint.Save(root, &checkpoint.Checkpoint{RunID: "20260101T000001-turn", ProjectRoot: root, Status: checkpoint.StatusFailed, Tasks: raw,
		History: []llm.Message{{Role: llm.RoleAssistant, Content: "started task_1_1"}},
		Params:  []byte(`{"query":"q","ui_text":"q","mode":"build","session_id":"` + sid + `"` + params + `}`)}); err != nil {
		t.Fatal(err)
	}
}

// A resumed turn goes on at the stricter of the level it ran at and the one the
// resume sends, and records what it went on at.
func TestResume_TakesTheStricterLevel(t *testing.T) {
	const applied = `,"apply":true`
	for name, row := range map[string]struct {
		params, sent string
		flags        bool   // apply and allow_exec
		want         string // the level it goes on at
	}{
		"auto, then ask":             {applied + `,"access":"auto"`, "ask", false, "ask"},
		"ask, then auto":             {`,"access":"ask"`, "auto", false, "ask"},
		"full, then auto":            {applied + `,"access":"full"`, "auto", false, "auto"},
		"auto, then full":            {applied + `,"access":"auto"`, "full", false, "auto"},
		"auto, then none":            {applied + `,"access":"auto"`, "", true, "ask"},
		"ask, then none":             {`,"access":"ask"`, "", true, "ask"},
		"full, then none":            {applied + `,"access":"full"`, "", true, "ask"},
		"unknown, then none":         {applied + `,"access":"everything"`, "", true, "ask"},
		"unknown, then full":         {applied + `,"access":"everything"`, "full", false, "ask"},
		"not a word, then full":      {applied + `,"access":{"level":"full"}`, "full", false, "ask"},
		"full, but it was a preview": {`,"access":"full"`, "", true, "ask"},
		"none, then auto":            {applied, "auto", false, "auto"},
		"none, then none":            {applied, "", true, ""},
		"null, then none":            {applied + `,"access":null`, "", true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := accessProject(t, nil)
			client := &accessLLM{results: map[string]string{}, calls: calls(
				aCall("w", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`), aCall("hi", "bash", sayHi), aCall("rm", "bash", removeIt))}
			c, err := New(root, Options{LLMClient: client})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			sid := startSession(t, c)
			recorded(t, root, sid, row.params, nil)
			p := &person{says: always(false)}
			if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Access: row.sent, Apply: row.flags, AllowExec: row.flags, PermissionRequester: p}); err != nil {
				t.Fatal(err)
			}
			if want := map[string]string{"ask": "command risk", "auto": "risk", "": ""}[row.want]; p.kinds() != want {
				t.Errorf("asked %q, want %q", p.kinds(), want)
			}
			if wrote := inProject(root, "new.txt"); wrote != (row.want != "ask") {
				t.Errorf("new.txt in the project: %v", wrote)
			}
			cp, err := checkpoint.Load(root, "20260101T000001-turn")
			if err != nil {
				t.Fatal(err)
			}
			var left resumableParams
			if err := json.Unmarshal(cp.Params, &left); err != nil || string(left.Access) != row.want {
				t.Errorf("recorded %q (%v), want %q", left.Access, err, row.want)
			}
		})
	}
}

// A checkpoint is a file in the project: what somebody wrote into one gives the
// resumed turn nothing that the resume itself does not ask for.
func TestResume_ACheckpointGrantsNothing(t *testing.T) {
	const written = `,"access":"full","apply":true,"allow_exec":true,"allow_web":true,"allow_browser":true,"backup":false`
	for name, row := range map[string]struct {
		params string
		send   SessionMessageParams
		asked  string
		writes bool
	}{
		"a level, nothing sent":      {written, SessionMessageParams{}, "command risk risk", false},
		"a level, flags sent":        {written, SessionMessageParams{Apply: true, AllowExec: true}, "command risk risk", false},
		"no level, nothing sent":     {`,"apply":true,"allow_exec":true`, SessionMessageParams{}, "command command", false},
		"no level, the edits asked":  {`,"apply":true`, SessionMessageParams{Apply: true, Backup: true}, "command command", true},
		"no level, it was a preview": {`,"apply":false`, SessionMessageParams{Apply: true}, "command command", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := accessProject(t, nil)
			client := &accessLLM{results: map[string]string{}, calls: calls(
				aCall("w", "edit", `{"path":"a.txt","search":"a","replace":"x"}`), aCall("hi", "bash", sayHi), aCall("web", "webfetch", loopback), aCall("rm", "bash", removeIt))}
			c, err := New(root, Options{LLMClient: client})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			sid := startSession(t, c)
			recorded(t, root, sid, row.params, nil)
			p := &person{says: always(false)}
			row.send.SessionID, row.send.Resume, row.send.PermissionRequester = sid, "last", p
			res, err := c.SessionMessage(context.Background(), row.send)
			if err != nil {
				t.Fatal(err)
			}
			if p.kinds() != row.asked {
				t.Errorf("asked %q, want %q", p.kinds(), row.asked)
			}
			for _, id := range []string{"hi", "rm", "web"} {
				if !denied(client.results[id]) {
					t.Errorf("%s ran: %s", id, client.results[id])
				}
			}
			body, err := os.ReadFile(filepath.Join(root, "a.txt"))
			if err != nil || (string(body) == "x\n") != row.writes || res.Applied != row.writes {
				t.Errorf("a.txt = %q (%v), applied %v, want written: %v", body, err, res.Applied, row.writes)
			}
			// A backup the resume asks for is made whatever the record says.
			if row.writes && !inProject(root, "a.txt.orchestra.bak") {
				t.Error("no backup")
			}
		})
	}
}

// Nor does it choose the file a patch is written to.
func TestResume_ACheckpointDoesNotNameThePatchFile(t *testing.T) {
	for _, sent := range []string{"", "mine.patch"} {
		root := accessProject(t, nil)
		client := &accessLLM{results: map[string]string{}, calls: calls(aCall("w", "write", `{"path":"new.txt","content":"x\n"}`))}
		c, err := New(root, Options{LLMClient: client})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		sid := startSession(t, c)
		recorded(t, root, sid, `,"apply_output":"patch","patch_path":"a.txt"`, nil)
		res, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", PatchPath: sent})
		if err != nil {
			t.Fatal(err)
		}
		if body, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(body) != "a\n" {
			t.Errorf("a.txt was overwritten: %q", body)
		}
		if res.PatchPath == "" || sent != "" && filepath.Base(res.PatchPath) != sent {
			t.Errorf("sent %q, exported to %q", sent, res.PatchPath)
		}
	}
}

// A task the resume starts again belongs to the resumed turn: its edits wait
// where the turn's do, and its questions name the chat and the turn.
func TestResume_ARestartedTaskIsTheTurns(t *testing.T) {
	root := accessProject(t, nil)
	client := newChildLLM(aCall("w", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`), aCall("rm", "bash", removeIt))
	client.calls = calls(aCall("wait", "task_wait", `{"task_id":"task_1_1"}`))
	c, err := New(root, Options{LLMClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sid := startSession(t, c)
	recorded(t, root, sid, `,"access":"ask"`, []tasks.TaskRecord{{ID: "task_1_1", Status: "running", Address: "general", Role: "general", Depth: 1,
		Request: agent.SubtaskSpawnRequest{Goal: "tidy up", SubagentType: "general", MaxSteps: 6, TimeoutMS: 30_000}, From: tasks.ScopeRecord{Address: "orchestrator", Role: "orchestrator", Name: "orchestrator"}}})
	var mu sync.Mutex
	var asked []wire.PermissionRequest
	ask := &rpcPermissionRequester{requestFn: func(_ context.Context, _ string, params, _ any) error {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, params.(wire.PermissionRequest))
		return nil
	}}
	if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Access: "ask", PermissionRequester: ask}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0].SessionID != sid || asked[0].TurnID != "20260101T000001-turn" || asked[0].TaskID != "task_1_1" {
		t.Errorf("asked %+v: %+v", asked, client.results)
	}
	sess, err := c.sessions.GetOrLoad(root, sid)
	if err != nil {
		t.Fatal(err)
	}
	if pending := sess.CopyPending(); len(pending) != 1 || pending[0].Path != "new.txt" || inProject(root, "new.txt") {
		t.Errorf("the task's edit does not wait with the turn's: %+v", pending)
	}
}
