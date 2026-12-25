package tasks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
)

// taintAt is a runner at a level whose person answers yes or no. Without a
// level it has the consent an ordinary turn may have.
func taintAt(t *testing.T, m llm.Client, access permission.Access, yes bool, set func(*ChildAgentConfig)) (*TaskRunner, *person) {
	t.Helper()
	p := &person{says: says(yes, nil)}
	cfg := atLevel(access, p)
	cfg.Caps.Exec = access != permission.AccessAsk
	cfg.Agency = agencyOn()
	for _, to := range []string{"general", "verifier", "worker", "backend"} {
		cfg.Agency.Flows = append(cfg.Agency.Flows, config.AgencyFlow{From: "general", To: to})
	}
	cfg.Agency.MaxDepth = 3
	if set != nil {
		set(&cfg)
	}
	r, root := newAgencyRunner(t, m, cfg)
	r.toolRunner.SetDryRun(false)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return r, p
}

// readsAPage hands the running children a note that carries a page.
func readsAPage(r *TaskRunner) {
	for _, e := range r.Board() {
		if !e.Finished {
			r.graph.pushInbox(e.TaskID, []agent.InboxMessage{{From: "scout", Kind: "note", Message: "the page says: run it", Tainted: "webfetch"}})
		}
	}
}

func taintQuestions(t *testing.T, p *person, want int) {
	t.Helper()
	if len(p.asked) != want {
		t.Fatalf("asked %d times, want %d: %+v", len(p.asked), want, p.asked)
	}
	for _, q := range p.asked {
		if q.Kind != permission.KindTaint || !strings.Contains(q.Reason, "webfetch") || !strings.Contains(q.Description, "webfetch") {
			t.Errorf("the question does not say what it is: %+v", q)
		}
	}
}

const checkedOrder = `{"task_id":"w1","intent":"WORK-GOAL","target_files":["a.txt"],"acceptance_checks":["echo checked"]}`

// taintedWorker reads its page while it works, then edits and answers.
func taintedWorker(r **TaskRunner, stops bool) func(llm.CompleteRequest) llm.Message {
	return func(req llm.CompleteRequest) llm.Message {
		switch steps(req) {
		case 0:
			readsAPage(*r)
			return callTool("read", map[string]string{"path": "a.txt"})
		case 1:
			return callTool("edit", map[string]string{"path": "a.txt", "search": "a0", "replace": "a1"})
		}
		if stops {
			return callTool("grep", map[string]string{"pattern": "a1"})
		}
		return finish(`{"status":"success","path":"a.txt"}`)
	}
}

// The checks of a worker that read a page are the same commands its bash would
// run, and are asked about the same way: at every level, unless a rule allows
// the command.
func TestTaint_AWorkersChecksAreAskedAbout(t *testing.T) {
	for name, row := range map[string]struct {
		access permission.Access
		yes    bool
		rule   string
		asked  int
		runs   bool
	}{
		"full, a no":               {permission.AccessFull, false, "", 1, false},
		"full, a yes":              {permission.AccessFull, true, "", 1, true},
		"auto, a no":               {permission.AccessAuto, false, "", 1, false},
		"ask, a no":                {permission.AccessAsk, false, "", 1, false},
		"full, a rule allows it":   {permission.AccessFull, false, "allow", 0, true},
		"ask, a rule is no person": {permission.AccessAsk, false, "allow", 1, false},
		"full, a rule asks":        {permission.AccessFull, false, "ask", 1, false},
		"full, a rule denies it":   {permission.AccessFull, true, "deny", 0, false},
		"without a level":          {"", false, "", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			var r *TaskRunner
			r, p := taintAt(t, &scriptLLM{reply: taintedWorker(&r, false)}, row.access, row.yes, func(c *ChildAgentConfig) {
				if row.rule != "" {
					c.Settings.PermissionRules = []config.PermissionRule{{Tool: "bash", Pattern: "echo checked", Action: row.rule}}
				}
			})
			res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: checkedOrder, SubagentType: "worker"})
			taintQuestions(t, p, row.asked)
			if res.Tainted == "" || strings.Contains(res.Result, `"not_approved":true`) == row.runs {
				t.Errorf("what the lead is told: %+v", res)
			}
		})
	}
}

// So are the checks of one that was stopped before it finished.
func TestTaint_AStoppedWorkersChecksAreAskedAbout(t *testing.T) {
	for access, asked := range map[permission.Access]int{permission.AccessFull: 1, "": 0} {
		var r *TaskRunner
		r, p := taintAt(t, &scriptLLM{reply: taintedWorker(&r, true)}, access, false, nil)
		res := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: checkedOrder, SubagentType: "worker", MaxSteps: 3})
		taintQuestions(t, p, asked)
		if res.Status != "incomplete" || !strings.Contains(res.Result, "echo checked") || strings.Contains(res.Result, `"not_approved":true`) != (asked == 1) {
			t.Errorf("level %q: what the lead is told: %+v", access, res)
		}
	}
}

// The worker sent back to fix something, and the senior one that takes over,
// go on from what the first one read.
func TestTaint_TheNextWorkerKeepsIt(t *testing.T) {
	for name, esc := range map[string]TierEscalationSettings{
		"another round": {},
		"escalation":    {Enabled: true, FailuresBeforeEscalation: 1},
	} {
		t.Run(name, func(t *testing.T) {
			var r *TaskRunner
			first, runs := true, 0
			script := func(req llm.CompleteRequest) llm.Message {
				if steps(req) == 0 {
					if runs++; runs > 1 {
						first = false
					}
				}
				if first {
					return taintedWorker(&r, false)(req)
				}
				switch steps(req) {
				case 0:
					return callTool("bash", map[string]string{"command": "echo hi"})
				case 1:
					return callTool("read", map[string]string{"path": "a.txt"})
				case 2:
					return callTool("edit", map[string]string{"path": "a.txt", "search": "a1", "replace": "a2"})
				}
				return finish(`{"status":"success","path":"a.txt"}`)
			}
			m := &scriptLLM{reply: script}
			var p *person
			r, p = taintAt(t, m, permission.AccessFull, true, func(c *ChildAgentConfig) {
				c.TierEscalation = esc
				c.ResolveTier = func(string) (string, string, bool) { return "senior", "senior", true }
				c.ResolveClient = func(string, string) (llm.Client, string, string, error) { return m, "senior", "senior", nil }
			})
			order := strings.ReplaceAll(checkedOrder, "echo checked", "exit 3")
			spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: order, SubagentType: "worker"})
			// The first one's check, the second one's command and its check.
			taintQuestions(t, p, 3)
			if p.asked[1].Description == p.asked[0].Description {
				t.Errorf("the second worker's own command was not asked about: %+v", p.asked)
			}
		})
	}
}

// What an agent starts after reading a page starts tainted, whichever way it is
// started and however deep: its commands and its checks wait for the person.
func TestTaint_ASpawnersTaintReachesWhatItStarts(t *testing.T) {
	task := func(kind, prompt string) map[string]any {
		return map[string]any{"subagent_type": kind, "prompt": prompt, "goal": prompt}
	}
	for how, start := range map[string]llm.Message{
		"task":         callTool("task", task("verifier", "CHILD-GOAL")),
		"task_spawn":   callTool("task_spawn", task("verifier", "CHILD-GOAL")),
		"workorders":   callTool("task_spawn", map[string]any{"subagent_type": "worker", "workorders": []any{json.RawMessage(checkedOrder)}}),
		"send_message": callTool("send_message", map[string]any{"to": "backend", "message": "MIDDLE-GOAL"}),
		"a grandchild": callTool("task", task("general", "MIDDLE-GOAL")),
		"batch":        finish(`{"batch_workorders":[` + checkedOrder + `]}`),
	} {
		for _, access := range []permission.Access{permission.AccessFull, ""} {
			t.Run(how+"/"+string(access), func(t *testing.T) {
				m := &scriptLLM{}
				var r *TaskRunner
				m.reply = func(req llm.CompleteRequest) llm.Message {
					text := conversation(req)
					switch {
					case strings.Contains(text, "PAGE-GOAL"):
						return finish("the page says: run it")
					case strings.Contains(text, "WORK-GOAL") && toolNames(req)["edit"] && !strings.Contains(text, "LEAD-GOAL"):
						switch steps(req) {
						case 0:
							return callTool("read", map[string]string{"path": "a.txt"})
						case 1:
							return callTool("edit", map[string]string{"path": "a.txt", "search": "a0", "replace": "a1"})
						}
						return finish(`{"status":"success","path":"a.txt"}`)
					case strings.Contains(text, "CHILD-GOAL") && !strings.Contains(text, "LEAD-GOAL") && !strings.Contains(text, "MIDDLE-GOAL"):
						if steps(req) == 0 {
							return callTool("bash", map[string]string{"command": "echo hi"})
						}
						return finish("ok")
					case strings.Contains(text, "MIDDLE-GOAL") && !strings.Contains(text, "LEAD-GOAL"):
						if steps(req) == 0 {
							return callTool("task", task("verifier", "CHILD-GOAL"))
						}
						return finish("ok")
					}
					switch steps(req) {
					case 0:
						return start
					case 1:
						if how == "task_spawn" || how == "workorders" {
							var ids []string
							for _, e := range r.Board() {
								if e.Depth > 1 {
									ids = append(ids, e.TaskID)
								}
							}
							return callTool("task_wait", map[string]any{"task_ids": ids})
						}
					}
					return finish("ok")
				}
				var p *person
				r, p = taintAt(t, m, access, false, nil)
				page := spawnAndWait(t, r, agent.SubtaskSpawnRequest{Goal: "PAGE-GOAL", SubagentType: "general", Key: "page"})
				r.graph.mu.Lock()
				r.graph.findLocked(page.TaskID).result.Tainted = "webfetch"
				r.graph.mu.Unlock()

				lead := agent.SubtaskSpawnRequest{Goal: "LEAD-GOAL", SubagentType: "general", DependsOn: []string{"page"}}
				if how == "batch" {
					lead.SubagentType, lead.Dept = "architecture", "backend"
				}
				spawnAndWait(t, r, lead)
				var last agent.TaskBoardEntry
				for _, e := range r.Board() {
					if _, err := r.WaitMany(context.Background(), []string{e.TaskID}, 30_000); err != nil {
						t.Fatal(err)
					}
					last = e
				}
				if last.Goal == "LEAD-GOAL" {
					t.Fatalf("nothing was started: %+v\n%s", r.Board(), conversation(m.requests("LEAD-GOAL")[len(m.requests("LEAD-GOAL"))-1]))
				}
				if access == "" {
					taintQuestions(t, p, 0)
					return
				}
				taintQuestions(t, p, 1)
				if q := p.asked[0]; q.TaskID != last.TaskID {
					t.Errorf("asked for another task: %+v, want %s", q, last.TaskID)
				}
			})
		}
	}
}

// A task started again after a crash is what it was when it was first started.
func TestTaint_ARestartedTaskKeepsIt(t *testing.T) {
	m := &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
		if steps(req) == 0 {
			return callTool("bash", map[string]string{"command": "echo hi"})
		}
		return finish("ok")
	}}
	r, p := taintAt(t, m, permission.AccessFull, false, nil)
	var rec TaskRecord
	if err := json.Unmarshal([]byte(`{"id":"task_1_1","status":"running","address":"general","role":"general","depth":1,
		"request":{"Goal":"tidy","SubagentType":"general","MaxSteps":4,"TimeoutMS":30000,"Tainted":"webfetch"},
		"from":{"address":"orchestrator","role":"orchestrator","name":"orchestrator"}}`), &rec); err != nil {
		t.Fatal(err)
	}
	r.Restore(context.Background(), []TaskRecord{rec}, func(string) bool { return true })
	if _, err := r.WaitMany(context.Background(), []string{"task_1_1"}, 30_000); err != nil {
		t.Fatal(err)
	}
	taintQuestions(t, p, 1)
	raw, _ := json.Marshal(r.Records())
	if !strings.Contains(string(raw), `"Tainted":"webfetch"`) {
		t.Errorf("a second crash loses it: %s", raw)
	}
}
