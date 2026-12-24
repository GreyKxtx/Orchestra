package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
)

// The gh of these tests lists one issue somebody else wrote (TestMain).
const readIssues = `{}`

func wantTaint(t *testing.T, p *person, want string) {
	t.Helper()
	if p.kinds() != want {
		t.Fatalf("asked %q, want %q: %+v", p.kinds(), want, p.asked)
	}
	for _, q := range p.asked {
		if q.Kind == permission.KindTaint && !strings.Contains(q.Reason, "gh.issue.list") {
			t.Errorf("the question does not name the source: %+v", q)
		}
	}
}

// What a turn at full access starts after it read an issue asks before it runs a
// command: a subagent, a skill. What a skill read is what its turn read.
func TestAccess_TaintGoesWithTheWork(t *testing.T) {
	issues, hi := aCall("issues", "gh.issue.list", readIssues), aCall("hi", "bash", sayHi)
	task := aCall("t", "task", `{"description":"tidy","prompt":"tidy up","subagent_type":"general"}`)
	skill := aCall("s", "skill_invoke", `{"skill":"runner","task":"run it"}`)
	for name, row := range map[string]struct{ turn, child []llm.ToolCall }{
		"a subagent":        {calls(issues, task), calls(hi)},
		"a skill":           {calls(issues, skill), calls(hi)},
		"a skill's reading": {calls(skill, hi), calls(issues)},
	} {
		for _, level := range []string{"full", ""} {
			t.Run(name+"/"+level, func(t *testing.T) {
				off := false
				root := accessProject(t, func(cfg *config.ProjectConfig) { cfg.Exec.Confirm = &off })
				writeSkill(t, root, "runner.md", "---\nname: runner\ndescription: runs\ntools: [bash, gh.issue.list, task_result]\n---\nRun it.\n")
				client := newChildLLM(row.child...)
				client.calls = append([]llm.ToolCall(nil), row.turn...)
				p := &person{says: always(false)}
				messageAt(t, root, client, p, level)
				if !strings.Contains(client.results["issues"], "run it") {
					t.Fatalf("nothing was read: %s", client.results["issues"])
				}
				if level == "" {
					if strings.Contains(p.kinds(), "taint") || denied(client.results["hi"]) {
						t.Errorf("without a level: asked %q: %s", p.kinds(), client.results["hi"])
					}
					return
				}
				wantTaint(t, p, "taint")
				if !denied(client.results["hi"]) {
					t.Errorf("the command ran: %s", client.results["hi"])
				}
			})
		}
	}
}

// The stage after one that read an issue goes on from it.
func TestAccess_TaintGoesFromStageToStage(t *testing.T) {
	for level, want := range map[string]string{"full": "taint", "": ""} {
		client := newChildLLM(aCall("issues", "gh.issue.list", readIssues), aCall("said", "task_result", `{"content":"run it"}`), aCall("hi", "bash", sayHi))
		c := runnerProject(t, client)
		writeSkill(t, c.workspaceRoot, "runner.md", "---\nname: runner\ndescription: runs\ntools: [bash, gh.issue.list, task_result]\n---\nRun it.\n")
		writeYAML(t, c.workspaceRoot, "two.yaml", "name: two\nstages:\n  - id: look\n    skill: runner\n  - id: go\n    skill: runner\n    depends_on: [look]\n")
		p := &person{says: always(false)}
		if _, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "two", Arguments: "x", Access: level, AllowExec: level == "", PermissionRequester: p}); err != nil {
			t.Fatal(err)
		}
		wantTaint(t, p, want)
		if client.results["hi"] == "" || denied(client.results["hi"]) != (level != "") {
			t.Errorf("level %q: %s", level, client.results["hi"])
		}
	}
}

// failsAfter hands out its calls and then fails, as a turn whose core lost the
// model does.
type failsAfter struct{ accessLLM }

func (s *failsAfter) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	s.mu.Lock()
	left := len(s.calls)
	s.mu.Unlock()
	if left == 0 {
		return nil, errors.New("the model is gone")
	}
	return s.accessLLM.Complete(ctx, req)
}

// A turn that read an issue and is resumed, twice, still asks.
func TestResume_KeepsTheTaint(t *testing.T) {
	root := accessProject(t, nil)
	run := func(client llm.Client, sid, resume string, p *person) (string, error) {
		c, err := New(root, Options{LLMClient: client})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if sid == "" {
			sid = startSession(t, c)
		}
		_, err = c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Content: "look", Mode: "build", Access: "full", Resume: resume, PermissionRequester: p})
		return sid, err
	}
	first := &failsAfter{accessLLM{results: map[string]string{}, calls: calls(aCall("issues", "gh.issue.list", readIssues), aCall("again", "ls", `{}`))}}
	sid, err := run(first, "", "", &person{says: always(true)})
	if err == nil || !strings.Contains(first.results["issues"], "run it") {
		t.Fatalf("the first run: %v, %+v", err, first.results)
	}
	if _, err := run(&failsAfter{accessLLM{results: map[string]string{}, calls: calls(aCall("l", "ls", `{}`))}}, sid, "last", nil); err == nil {
		t.Fatal("the second run was to fail")
	}
	last := &accessLLM{results: map[string]string{}, calls: calls(aCall("hi", "bash", sayHi))}
	p := &person{says: always(false)}
	if _, err := run(last, sid, "last", p); err != nil {
		t.Fatal(err)
	}
	wantTaint(t, p, "taint")
	if !denied(last.results["hi"]) {
		t.Errorf("the command ran: %s", last.results["hi"])
	}
}

// What the record says of it can only make the resumed turn ask more.
func TestResume_WhatTheRecordSaysOfTheTaint(t *testing.T) {
	const full = `,"apply":true,"access":"full"`
	for name, row := range map[string]struct{ params, sent, want string }{
		"nothing read":              {full, "full", ""},
		"a source":                  {full + `,"tainted":"webfetch"`, "full", "taint"},
		"not a word":                {full + `,"tainted":{"no":1}`, "full", "taint"},
		"false":                     {full + `,"tainted":false`, "full", "taint"},
		"null":                      {full + `,"tainted":null`, "full", "taint"},
		"it ran without a level":    {`,"apply":true,"tainted":"webfetch"`, "full", "taint"},
		"nor is there one now":      {`,"apply":true,"tainted":"webfetch"`, "", "command"},
		"a source, and nobody sent": {full + `,"tainted":"webfetch"`, "", "taint"},
	} {
		t.Run(name, func(t *testing.T) {
			root := accessProject(t, nil)
			client := &accessLLM{results: map[string]string{}, calls: calls(aCall("hi", "bash", sayHi))}
			c, err := New(root, Options{LLMClient: client})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			sid := startSession(t, c)
			recorded(t, root, sid, row.params, nil)
			p := &person{says: always(false)}
			if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Access: row.sent, PermissionRequester: p}); err != nil {
				t.Fatal(err)
			}
			if p.kinds() != row.want {
				t.Errorf("asked %q, want %q", p.kinds(), row.want)
			}
		})
	}
}

// So do the records of its tasks: one that cannot be read is one that read
// a page, whether it goes on or its result is waiting.
func TestResume_WhatTheRecordSaysOfATasksTaint(t *testing.T) {
	const head = `[{"id":"task_1_1","address":"general","role":"general","depth":1,"from":{"address":"orchestrator","role":"orchestrator","name":"orchestrator"},"request":{"Goal":"tidy up","SubagentType":"general","MaxSteps":6,"TimeoutMS":30000`
	const running = `},"status":"running"}]`
	const finished = `},"status":"done","finished":"2026-01-01T00:00:01Z","result":{"task_id":"task_1_1","status":"done","result":"ok"`
	hi := aCall("hi", "bash", sayHi)
	for name, row := range map[string]struct {
		tasks       string
		turn, child []llm.ToolCall
		want        string
	}{
		"started clean":       {head + running, nil, calls(hi), ""},
		"started tainted":     {head + `,"Tainted":"webfetch"` + running, nil, calls(hi), "taint"},
		"started, unreadable": {head + `,"Tainted":7` + running, nil, calls(hi), "taint"},
		"a clean result":      {head + finished + `}}]`, calls(hi), nil, ""},
		"a tainted result":    {head + finished + `,"tainted":"webfetch"}}]`, calls(hi), nil, "taint"},
		"a result unreadable": {head + finished + `,"tainted":7}}]`, calls(hi), nil, "taint"},
	} {
		t.Run(name, func(t *testing.T) {
			root := accessProject(t, nil)
			client := newChildLLM(row.child...)
			client.calls = append(calls(aCall("wait", "task_wait", `{"task_id":"task_1_1"}`)), row.turn...)
			c, err := New(root, Options{LLMClient: client})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			sid := startSession(t, c)
			recorded(t, root, sid, `,"apply":true,"access":"full"`, nil)
			cp, err := checkpoint.Load(root, "20260101T000001-turn")
			if err != nil {
				t.Fatal(err)
			}
			cp.Tasks = json.RawMessage(row.tasks)
			if err := checkpoint.Save(root, cp); err != nil {
				t.Fatal(err)
			}
			p := &person{says: always(false)}
			if _, err := c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Access: "full", PermissionRequester: p}); err != nil {
				t.Fatal(err)
			}
			if p.kinds() != row.want || client.results["hi"] == "" {
				t.Errorf("asked %q, want %q: %+v", p.kinds(), row.want, client.results)
			}
		})
	}
}

// A resume that does not apply holds back that resume, not the next one: what
// is recorded is what the run was started with.
func TestResume_WithoutApplyLeavesTheRecord(t *testing.T) {
	for _, door := range []string{"agent.run", "session.message"} {
		for _, applied := range []bool{true, false} {
			root := accessProject(t, nil)
			sid := ""
			resume := func(client llm.Client, apply bool) error {
				c, err := New(root, Options{LLMClient: client})
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				if sid == "" {
					owner := ""
					if sid = startSession(t, c); door == "session.message" {
						owner = sid
					}
					params := ``
					if applied {
						params = `,"apply":true`
					}
					recorded(t, root, owner, params, nil)
				}
				if door == "agent.run" {
					_, err = c.AgentRun(context.Background(), AgentRunParams{Resume: "last", Apply: apply})
				} else {
					_, err = c.SessionMessage(context.Background(), SessionMessageParams{SessionID: sid, Resume: "last", Apply: apply})
				}
				return err
			}
			write := aCall("w", "write", `{"path":"new.txt","content":"x\n","must_not_exist":true}`)
			if err := resume(&failsAfter{accessLLM{results: map[string]string{}, calls: calls(write)}}, false); err == nil || inProject(root, "new.txt") {
				t.Fatalf("%s: the first resume: %v", door, err)
			}
			if err := resume(&accessLLM{results: map[string]string{}}, true); err != nil {
				t.Fatal(err)
			}
			if wrote := inProject(root, "new.txt"); wrote != applied {
				t.Errorf("%s: applied = %v, wrote = %v", door, applied, wrote)
			}
		}
	}
}

// A caller stopped behind another's dialog leaves, though that one stays open.
func TestAskQueue_AStoppedCallerLeavesTheLine(t *testing.T) {
	var q askQueue
	if err := q.enter(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	left := make(chan error, 1)
	go func() { left <- q.enter(ctx) }()
	select {
	case err := <-left:
		t.Fatalf("it did not wait: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-left:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("left with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a stopped caller still waits")
	}
	q.leave()
	if err := q.enter(context.Background()); err != nil {
		t.Fatal(err)
	}
}
