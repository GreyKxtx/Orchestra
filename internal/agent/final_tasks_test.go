package agent

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
)

// runningAgency reports one running task until something waits for it.
type runningAgency struct {
	*fakeAgency
	mu      sync.Mutex
	waited  []string
	tainted TaintSource
	patient bool // the last wait leaves the person's time out
}

func (r *runningAgency) Board() []TaskBoardEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return []TaskBoardEntry{{TaskID: "task_7", Agent: "worker", Status: "running", Goal: "edit a.go", Finished: len(r.waited) > 0}}
}

func (r *runningAgency) WaitMany(ctx context.Context, ids []string, _ int) (*WaitManyResult, error) {
	r.patient = permission.Patient(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waited = append(r.waited, ids...)
	return &WaitManyResult{Results: []*SubtaskResult{{TaskID: "task_7", Status: "done", Result: "WORKER-RESULT", Tainted: r.tainted}}}, nil
}

// The top-level agent does not finish while its tasks run: the first final is
// sent back with the list, the second makes the runtime collect them.
func TestFinalWaitsForRunningTasks(t *testing.T) {
	runner := &runningAgency{fakeAgency: &fakeAgency{info: leadInfo()}}
	llmClient := &recordingFinalLLM{}
	ag, _ := newTestAgent(t, llmClient, Options{Mode: ModeBuild, SubtaskRunner: runner})
	if _, _, err := ag.Run(context.Background(), nil, "do the work"); err != nil {
		t.Fatalf("run: %v", err)
	}
	if llmClient.calls < 3 {
		t.Fatalf("expected refusal, wait, then the final, got %d calls", llmClient.calls)
	}
	if !strings.Contains(llmClient.notes[0], "task_7") || !strings.Contains(llmClient.notes[0], "task_wait") {
		t.Fatalf("the first refusal must name the task and the way out: %q", llmClient.notes[0])
	}
	if len(runner.waited) != 1 || runner.waited[0] != "task_7" {
		t.Fatalf("the second final must make the runtime wait, waited=%v", runner.waited)
	}
	if !runner.patient {
		t.Fatal("a task that waits for the person would be cancelled for it")
	}
	if !strings.Contains(llmClient.notes[1], "WORKER-RESULT") {
		t.Fatalf("the collected results go back to the model: %q", llmClient.notes[1])
	}
}

// What the runtime collected itself is read like the answer to a task_wait: a
// page a task read is marked, and the turn that got it asks before a command.
func TestFinalWaitsForRunningTasks_AndReadsWhatTheyRead(t *testing.T) {
	for _, tainted := range []TaintSource{"webfetch", ""} {
		runner := &runningAgency{fakeAgency: &fakeAgency{info: leadInfo()}, tainted: tainted}
		client := &twoFinalsLLM{callsLLM: callsLLM{calls: []llm.ToolCall{toolCall("b1", "bash", echo)}, results: map[string]string{}}}
		ag, _ := newTestAgent(t, client, Options{Mode: ModeBuild, SubtaskRunner: runner, AllowExec: true})
		if _, _, err := ag.Run(context.Background(), nil, "do the work"); err != nil {
			t.Fatalf("run: %v", err)
		}
		marked := strings.Contains(client.collected, "<untrusted source=\"task_7 (read webfetch)\">\n{") && strings.HasSuffix(client.collected, "</untrusted>")
		if marked != (tainted != "") || !strings.Contains(client.collected, "WORKER-RESULT") {
			t.Errorf("tainted by %q, handed back as:\n%s", tainted, client.collected)
		}
		if asks := strings.Contains(client.results["b1"], "no one to ask"); asks != (tainted != "") {
			t.Errorf("tainted by %q, the command: %s", tainted, client.results["b1"])
		}
	}
}

// twoFinalsLLM tries to finish twice, then makes its calls.
type twoFinalsLLM struct {
	callsLLM
	finals    int
	collected string
}

func (s *twoFinalsLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if s.finals < 2 {
		s.finals++
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "All done."}}, nil
	}
	if s.collected == "" {
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "WORKER-RESULT") {
				s.collected = m.Content
			}
		}
	}
	return s.callsLLM.Complete(ctx, req)
}

// recordingFinalLLM always answers with an empty final and records the last
// user message of each request after the first.
type recordingFinalLLM struct {
	calls int
	notes []string
}

func (r *recordingFinalLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (r *recordingFinalLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	r.calls++
	if r.calls > 1 {
		for i := len(req.Messages) - 1; i >= 0; i-- {
			if m := req.Messages[i]; m.Role == llm.RoleUser && (strings.Contains(m.Content, "task_7")) {
				r.notes = append(r.notes, m.Content)
				break
			}
		}
	}
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: "All done."}}, nil
}
