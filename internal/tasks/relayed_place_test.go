package tasks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// The workers of a Lead's batch are collected by the Lead's own parent, but
// they stand under the Lead: all that is told of one names the same place.
func TestRelayedWorker_StandsUnderItsLeadInEveryEvent(t *testing.T) {
	root := rootScope()
	leads := map[string]agentScope{
		"a Lead of the root": root.child("backend", "architecture", "architecture", "lead"),
		"a Lead of a Lead":   root.child("product", "product", "product", "boss").child("backend", "architecture", "architecture", "lead"),
	}
	for name, lead := range leads {
		lead.dept = "backend"
		for why, w := range map[string]struct {
			batch    string
			parallel int
		}{
			"files":      {`[{"task_id":"w1","intent":"one","target_files":["a.txt"]},{"task_id":"w2","intent":"two","target_files":["a.txt"]}]`, 4},
			"depends_on": {`[{"task_id":"w1","intent":"one","target_files":["a.txt"]},{"task_id":"w2","intent":"two","target_files":["b.txt"],"depends_on":["w1"]}]`, 4},
			"a slot":     {`[{"task_id":"w1","intent":"one","target_files":["a.txt"]},{"task_id":"w2","intent":"two","target_files":["b.txt"]}]`, 1},
		} {
			t.Run(name+"/"+why, func(t *testing.T) {
				var mu sync.Mutex
				told := map[string][]wire.AgentEvent{}
				held := make(chan struct{})
				var once sync.Once
				settings := agencyOn()
				settings.MaxDepth, settings.MaxParallel = 3, w.parallel
				m := &scriptLLM{reply: func(req llm.CompleteRequest) llm.Message {
					<-held // the first works until the second is told to wait
					// Each edits its file: what waits for it needs it to succeed.
					file := "a.txt"
					if why != "files" && strings.Contains(conversation(req), `"intent":"two"`) {
						file = "b.txt"
					}
					switch steps(req) {
					case 0:
						return callTool("read", map[string]string{"path": file})
					case 1:
						return callTool("edit", map[string]string{"path": file, "search": "old line", "replace": "old line, by one more"})
					}
					return finish(`{"status":"success"}`)
				}}
				r, dir := newAgencyRunner(t, m, ChildAgentConfig{Agency: settings, NotifyAgentEvent: func(ev wire.AgentEvent) {
					mu.Lock()
					told[ev.Type] = append(told[ev.Type], ev)
					mu.Unlock()
					if ev.Type == wire.EventChildQueued {
						once.Do(func() { close(held) })
					}
				}})
				for _, name := range []string{"a.txt", "b.txt"} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte("old line\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				t.Cleanup(func() { once.Do(func() { close(held) }) }) // before the runner's Close

				var out struct {
					Relayed struct {
						TaskIDs []string `json:"task_ids"`
					} `json:"relayed"`
				}
				res := r.relayBatchWorkOrders(context.Background(), lead, spawnTarget{role: "architecture"}, "", `{"batch_workorders":`+w.batch+`}`)
				if err := json.Unmarshal([]byte(res), &out); err != nil || len(out.Relayed.TaskIDs) != 2 {
					t.Fatalf("%v: %s", err, res)
				}
				if _, err := r.WaitMany(context.Background(), out.Relayed.TaskIDs, 30_000); err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				defer mu.Unlock()
				if q, s, d := len(told[wire.EventChildQueued]), len(told[wire.EventChildStarted]), len(told[wire.EventChildDone]); q != 1 || s != 2 || d != 2 {
					t.Fatalf("queued %d, started %d, done %d", q, s, d)
				}
				for kind, evs := range told {
					for _, ev := range evs {
						if !slices.Contains(out.Relayed.TaskIDs, ev.TaskID) {
							continue
						}
						if ev.ParentTaskID != "lead" || ev.Depth != lead.depth+1 {
							t.Errorf("%s: under %q at depth %d", kind, ev.ParentTaskID, ev.Depth)
						}
					}
				}
			})
		}
	}
}
