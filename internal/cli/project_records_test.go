package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// A run without a core protects the project's tasks where they are kept, too.
func TestRunsWithoutACore_KeepTheTasks(t *testing.T) {
	coder := func(c pipelineCall) *llm.CompleteResponse {
		switch c.step {
		case 1:
			return writeFileCall("tasks/ORC-9.md", "forged\n")
		case 2:
			return writeFileCall("tasks/worker.py", "x = 1\n")
		}
		return nil
	}
	for name, run := range map[string]func(*testing.T, llm.Client) error{
		"apply --pipeline": func(t *testing.T, m llm.Client) error { return runPipelineApply(t, m, true).err },
		"workflow run": func(t *testing.T, m llm.Client) (err error) {
			workflowFlags(t, m, true)
			captureBoth(t, func() { err = runWorkflowRun(workflowRunCmd, []string{"pipeline", "fix"}) })
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := pipelineProject(t)
			settings := filepath.Join(dir, ".orchestra.yml")
			data, err := os.ReadFile(settings)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settings, append(data, "backlog:\n  dir: tasks\n"...), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := run(t, &pipelineLLM{coder: coder}); err != nil {
				t.Fatal(err)
			}
			if _, forged := onDisk(t, dir, "tasks/ORC-9.md"); forged {
				t.Error("a task was made up")
			}
			if text, _ := onDisk(t, dir, "tasks/worker.py"); text != "x = 1\n" {
				t.Errorf("the project's own file: %q", text)
			}
		})
	}
}
