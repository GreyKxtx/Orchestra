package tasks

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/protocol/schema"
)

// The edit of a task that succeeded is on the disk only when its turn writes it,
// and until then the turn owes the file its post_tool hook.
func TestWorker_ItsEditOwesTheHook(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"width.go": "package width\n\nfunc Width() int {\n\treturn 640\n}\n",
		"go.mod":   "module evalws\n\ngo 1.21\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	turn := tr.NewTurn(tools.TurnOptions{DryRun: true, Apply: true})
	r := New(&editingChildLLM{}, v, tr, ChildAgentConfig{})
	t.Cleanup(func() {
		r.Close()
		turn.Close()
		_ = tr.Close()
	})
	ctx := tools.WithTurn(context.Background(), turn)
	id, err := r.Spawn(ctx, agent.SubtaskSpawnRequest{
		Goal:         "In width.go, change Width to return 1920.\ntarget_files: width.go",
		SubagentType: "worker", MaxSteps: 4, TimeoutMS: 30_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Wait(ctx, id, 30_000)
	if err != nil || res.Status != "done" {
		t.Fatalf("%+v, %v", res, err)
	}
	owed := tr.TakeOwedHooks(ctx)
	if len(owed) != 1 || owed[0].Path != "width.go" || owed[0].Tool != "edit" {
		t.Errorf("owed: %+v", owed)
	}
}
