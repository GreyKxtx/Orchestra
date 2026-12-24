package tasks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// person answers what the children of a turn ask and keeps the questions.
type person struct {
	mu    sync.Mutex
	says  func(permission.Request) (bool, error)
	asked []permission.Request
}

func (p *person) RequestPermission(_ context.Context, req permission.Request) (permission.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, req)
	ok, err := p.says(req)
	return permission.Response{Approved: ok}, err
}

func says(ok bool, err error) func(permission.Request) (bool, error) {
	return func(permission.Request) (bool, error) { return ok, err }
}

func atLevel(access permission.Access, who agent.PermissionRequester) ChildAgentConfig {
	return ChildAgentConfig{
		Settings:            &app.Settings{Access: access},
		Caps:                tools.Capabilities{Exec: access.Acts(), Web: !access.AsksWeb()},
		PermissionRequester: who,
	}
}

// A check the model wrote is put to the person when the turn's level leaves its
// command to them, and without a yes it has not run: neither passed nor failed.
func TestAcceptanceCheck_RiskyCommandNeedsAYes(t *testing.T) {
	broken := errors.New("no such method")
	for name, row := range map[string]struct {
		access permission.Access
		cmd    string
		who    *person
		kind   string
		asked  int
		runs   bool
	}{
		"auto, a yes":                {permission.AccessAuto, "rmdir gone", &person{says: says(true, nil)}, permission.KindRisk, 1, true},
		"auto, a no":                 {permission.AccessAuto, "rmdir gone", &person{says: says(false, nil)}, permission.KindRisk, 1, false},
		"auto, unreachable":          {permission.AccessAuto, "rmdir gone", &person{says: says(false, broken)}, permission.KindRisk, 1, false},
		"auto, nobody":               {permission.AccessAuto, "rmdir gone", nil, "", 0, false},
		"auto, an ordinary command":  {permission.AccessAuto, "mkdir ran", &person{says: says(false, nil)}, "", 0, true},
		"ask, an ordinary one, yes":  {permission.AccessAsk, "mkdir ran", &person{says: says(true, nil)}, "", 1, true},
		"ask, an ordinary one, no":   {permission.AccessAsk, "mkdir ran", &person{says: says(false, nil)}, "", 1, false},
		"full, a command that sends": {permission.AccessFull, "git push nowhere", &person{says: says(false, nil)}, permission.KindRisk, 1, false},
		"an empty one":               {permission.AccessAsk, "  ", &person{says: says(true, nil)}, "", 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			var who agent.PermissionRequester
			if row.who != nil {
				who = row.who
			}
			r, root := newAgencyRunner(t, &scriptLLM{}, atLevel(row.access, who))
			r.toolRunner.SetDryRun(false)
			if err := os.Mkdir(filepath.Join(root, "gone"), 0o755); err != nil {
				t.Fatal(err)
			}
			ctx := llm.WithTrace(context.Background(), llm.Trace{TaskID: "task_7"})
			got := r.runAcceptanceChecksAt(ctx, []AcceptanceCheck{{Cmd: row.cmd}})
			if len(got) != 1 || got[0].Skip == row.runs || got[0].OK != row.runs && row.asked > 0 {
				t.Fatalf("the check: %+v", got)
			}
			_, gone := os.Stat(filepath.Join(root, "gone"))
			_, ran := os.Stat(filepath.Join(root, "ran"))
			if touched := gone != nil || ran == nil; touched != row.runs {
				t.Errorf("ran = %v, want %v", touched, row.runs)
			}
			if !row.runs && strings.TrimSpace(row.cmd) != "" && (!got[0].NotApproved || !strings.HasPrefix(got[0].Detail, "not run: ")) {
				t.Errorf("it does not say it did not run: %+v", got[0])
			}
			if row.who == nil {
				return
			}
			if len(row.who.asked) != row.asked {
				t.Fatalf("asked %+v", row.who.asked)
			}
			for _, q := range row.who.asked {
				if q.Kind != row.kind || q.Description != row.cmd || q.TaskID != "task_7" || q.Agent != "worker" ||
					!strings.Contains(q.Reason, "acceptance check") {
					t.Errorf("the question: %+v", q)
				}
			}
		})
	}
}

// The permission rules hold for a check as for the same command in bash.
func TestAcceptanceCheck_MeetsThePermissionRules(t *testing.T) {
	for name, row := range map[string]struct {
		access permission.Access
		action string
		yes    bool
		asked  int
		runs   bool
	}{
		"full, denied":         {permission.AccessFull, "deny", true, 0, false},
		"ask, denied":          {permission.AccessAsk, "deny", true, 0, false},
		"auto, a rule asks":    {permission.AccessAuto, "ask", false, 1, false},
		"auto, asked, a yes":   {permission.AccessAuto, "ask", true, 1, true},
		"ask, asked once":      {permission.AccessAsk, "ask", true, 1, true},
		"ask, a rule allows":   {permission.AccessAsk, "allow", false, 1, false},
		"without a level, not": {"", "deny", true, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			p := &person{says: says(row.yes, nil)}
			cfg := atLevel(row.access, p)
			cfg.Caps.Exec = row.access != permission.AccessAsk
			cfg.Settings.PermissionRules = []config.PermissionRule{{Tool: "bash", Pattern: "mkdir*", Action: row.action}}
			r, root := newAgencyRunner(t, &scriptLLM{}, cfg)
			r.toolRunner.SetDryRun(false)
			got := r.runAcceptanceChecksAt(context.Background(), []AcceptanceCheck{{Cmd: "mkdir ran"}})
			_, err := os.Stat(filepath.Join(root, "ran"))
			if (err == nil) != row.runs || len(p.asked) != row.asked || got[0].NotApproved == row.runs {
				t.Errorf("ran = %v, asked %+v: %+v", err == nil, p.asked, got)
			}
			if row.action == "deny" && !row.runs && !strings.Contains(got[0].Detail, "permissions.rules") {
				t.Errorf("it does not name the rule: %+v", got[0])
			}
		})
	}
}

// A preview that runs no commands does not ask about one first.
func TestAcceptanceCheck_WhatCannotRunIsNotAskedAbout(t *testing.T) {
	p := &person{says: says(true, nil)}
	r, _ := newAgencyRunner(t, &scriptLLM{}, atLevel(permission.AccessAsk, p))
	got := r.runAcceptanceChecksAt(context.Background(), []AcceptanceCheck{{Cmd: "rm x"}})
	if len(p.asked) != 0 || len(got) != 1 || !got[0].Skip {
		t.Errorf("asked %+v: %+v", p.asked, got)
	}
}

// The lead hears that a check did not run, in the whole result and in the line
// its history keeps of it; and what was refused is not asked about again when
// the worker is sent back to fix something else.
func TestAcceptanceCheck_TheLeadHearsWhatDidNotRun(t *testing.T) {
	m := &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
		switch steps(req) {
		case 0:
			return callTool("read", map[string]string{"path": "a.txt"})
		case 1:
			return callTool("edit", map[string]string{"path": "a.txt", "search": "a0", "replace": "a1"})
		}
		return finish(`{"status":"success","path":"a.txt"}`)
	}}
	p := &person{says: says(false, nil)}
	r, root := newAgencyRunner(t, m, atLevel(permission.AccessAuto, p))
	r.toolRunner.SetDryRun(false)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const order = `{"task_id":"w1","intent":"change a.txt","target_files":["a.txt"],"acceptance_checks":["rm a.txt"]}`
	res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: order, SubagentType: "worker"})
	if res.Status != "done" || !strings.Contains(res.Result, `"not_approved":true`) || !strings.Contains(res.Result, "not run: ") {
		t.Fatalf("what the lead is told: %+v", res)
	}
	if line := agent.CompactWorkerResultForLead(res.Result, 0); !strings.Contains(line, "not_run=[acceptance_check(rm a.txt)]") || strings.Contains(line, "failed=") {
		t.Errorf("what its history keeps: %s", line)
	}
	if len(p.asked) != 1 {
		t.Errorf("asked %+v", p.asked)
	}
	declined := map[string]string{}
	for range 2 {
		r.runAcceptanceChecksUnless(context.Background(), []AcceptanceCheck{{Cmd: "rm b.txt"}}, declined, "")
	}
	if len(p.asked) != 2 {
		t.Errorf("a refused check was asked about again: %+v", p.asked)
	}
}

// A child of a child asks the same client, under its own name.
func TestAccess_AGrandchildAsksTheTurnsClient(t *testing.T) {
	m := &scriptLLM{}
	var refused string
	m.reply = func(req llm.CompleteRequest) llm.Message {
		if text := conversation(req); strings.Contains(text, "LEAD-GOAL") {
			if steps(req) == 0 {
				return callTool("task", map[string]any{"subagent_type": "debug", "prompt": "DIG-GOAL"})
			}
			return finish("ok")
		}
		switch steps(req) {
		case 0:
			return callTool("bash", map[string]string{"command": "rm a.txt"})
		case 1:
			return callTool("git.push", map[string]string{})
		}
		refused = conversation(req)
		return finish("ok")
	}
	p := &person{says: says(false, nil)}
	cfg := atLevel(permission.AccessFull, p)
	cfg.Settings.Access = permission.AccessAuto
	cfg.Agency = agencyOn()
	cfg.Agency.Flows = append(cfg.Agency.Flows, cfg.Agency.Flows[0])
	cfg.Agency.Flows[len(cfg.Agency.Flows)-1].From, cfg.Agency.Flows[len(cfg.Agency.Flows)-1].To = "general", "debug"
	r, root := newAgencyRunner(t, m, cfg)
	r.toolRunner.SetDryRun(false)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "LEAD-GOAL", SubagentType: "general"}); res.Status != "done" {
		t.Fatalf("%+v", res)
	}
	if len(p.asked) != 1 || p.asked[0].Agent != "debug" || p.asked[0].TaskID != r.Board()[1].TaskID || strings.Contains(p.asked[0].Reason, "general") {
		t.Fatalf("asked %+v", p.asked)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Error("the refused command ran")
	}
	if names := toolNames(m.requests("DIG-GOAL")[0]); names["git.push"] || names["gh.pr.create"] || !strings.Contains(refused, "not a subagent's to call") {
		t.Errorf("offered %v; answered %s", names, refused)
	}
}

// waiting never answers: it returns when the question is withdrawn.
type waiting struct{ asked, left chan struct{} }

func (w waiting) RequestPermission(ctx context.Context, _ permission.Request) (permission.Response, error) {
	w.asked <- struct{}{}
	<-ctx.Done()
	w.left <- struct{}{}
	return permission.Response{}, ctx.Err()
}

// A turn that ends takes back what its children were asking, also those that
// run apart from the call that started them.
func TestAccess_AnEndedTurnLeavesNoQuestionOpen(t *testing.T) {
	m := &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
		if steps(req) == 0 {
			return callTool("bash", map[string]string{"command": "rm a.txt"})
		}
		return finish("ok")
	}}
	w := waiting{asked: make(chan struct{}, 4), left: make(chan struct{}, 4)}
	r, _ := newAgencyRunner(t, m, atLevel(permission.AccessAuto, w))
	if _, err := r.Spawn(context.WithoutCancel(context.Background()), agent.SubtaskSpawnRequest{Goal: "tidy", SubagentType: "general", MaxSteps: 4, TimeoutMS: 60_000}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		ch   chan struct{}
		then func()
	}{{w.asked, r.Close}, {w.left, func() {}}} {
		select {
		case <-step.ch:
			step.then()
		case <-time.After(20 * time.Second):
			t.Fatal("the question was not asked, or stayed open")
		}
	}
}

// The verifier of a worker asks too, under its own name.
func TestAccess_TheVerifierAsksUnderItsOwnName(t *testing.T) {
	m := &scriptLLM{}
	var verifier map[string]bool
	m.reply = func(req llm.CompleteRequest) llm.Message {
		if isVerifierTurn(req) {
			verifier = toolNames(req)
			if steps(req) == 0 {
				return callTool("bash", map[string]string{"command": "echo hi"})
			}
			return finish("## VERIFICATION PASSED")
		}
		switch steps(req) {
		case 0:
			return callTool("read", map[string]string{"path": "a.txt"})
		case 1:
			return callTool("edit", map[string]string{"path": "a.txt", "search": "a0", "replace": "a1"})
		}
		return finish(`{"status":"success","path":"a.txt"}`)
	}
	p := &person{says: says(true, nil)}
	cfg := atLevel(permission.AccessAsk, p)
	on := true
	cfg.WorkerLLMVerifyEnabled = &on
	r, root := newAgencyRunner(t, m, cfg)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "In a.txt change a0 to a1.\ntarget_files: a.txt", SubagentType: "worker"})
	if len(p.asked) != 1 || p.asked[0].Agent != "verifier" || p.asked[0].Kind != "" || !verifier["bash"] || !verifier["webfetch"] {
		t.Errorf("asked %+v, offered %v: %+v", p.asked, verifier, res)
	}
}
