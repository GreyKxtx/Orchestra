package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
)

// A saved plan was a model's, and may be older than the records: it changes none
// of them, and the person is told before and after in words of theirs.
func TestFromPlan_ChangesNoRecord(t *testing.T) {
	file := func(path, content string) ops.AnyOp {
		return ops.AnyOp{Op: ops.OpFileWriteAtomic, Path: path, WriteAtomic: &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: path, Content: content}}
	}
	for name, c := range map[string]struct {
		op   ops.AnyOp
		says string
	}{
		"a task":           {file("tasks/ORC-9.md", "forged\n"), "Orchestra's own records"},
		"the state":        {file(".orchestra/state.md", "forged\n"), "Orchestra's own records"},
		"the settings":     {file(".orchestra.yml", "project_root: other\nretention:\n  sessions: 1\nbacklog:\n  dir: other\n"), "backlog, project_root, retention.sessions"},
		"a folder of them": {ops.AnyOp{Op: ops.OpFileMkdirAll, Path: ".orchestra/tasks/x", MkdirAll: &ops.MkdirAllOp{Op: ops.OpFileMkdirAll, Path: ".orchestra/tasks/x"}}, "Orchestra's own records"},
	} {
		for _, write := range []bool{false, true} {
			mode := "a preview"
			if write {
				mode = "written"
			}
			t.Run(name+", "+mode, func(t *testing.T) {
				dir := pipelineProject(t)
				settings := filepath.Join(dir, ".orchestra.yml")
				data, err := os.ReadFile(settings)
				if err != nil {
					t.Fatal(err)
				}
				before := string(data) + "backlog:\n  dir: tasks\n"
				if err := os.WriteFile(settings, []byte(before), 0o600); err != nil {
					t.Fatal(err)
				}
				raw, err := json.Marshal(map[string]any{
					"protocol_version": protocol.ProtocolVersion, "ops_version": protocol.OpsVersion, "tools_version": protocol.ToolsVersion,
					"query": "old", "ops": []ops.AnyOp{file("tasks/worker.py", "x = 1\n"), c.op},
				})
				if err != nil {
					t.Fatal(err)
				}
				applyFlagsForTest(t)
				fromPlan, applyFlag = filepath.Join(t.TempDir(), "old.json"), write
				if err := os.WriteFile(fromPlan, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				_, stderr := captureBoth(t, func() { err = runApply(applyCmd, nil) })
				told := stderr
				if write {
					if err == nil {
						t.Fatal("the plan was applied")
					}
					told = err.Error()
				} else if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{c.op.Path, c.says, "plan", "Nothing "} {
					if !strings.Contains(told, want) {
						t.Errorf("does not say %q:\n%s", want, told)
					}
				}
				// What is said to a model is no help here.
				for _, no := range []string{"InvalidParams", "update_working_state", "backlog tool"} {
					if strings.Contains(told, no) {
						t.Errorf("says %q:\n%s", no, told)
					}
				}
				for _, p := range []string{"tasks/ORC-9.md", ".orchestra/state.md", "tasks/worker.py", ".orchestra/tasks"} {
					if _, there := onDisk(t, dir, p); there {
						t.Errorf("%s is written", p)
					}
				}
				if text, _ := onDisk(t, dir, ".orchestra.yml"); text != before {
					t.Errorf("the settings: %s", text)
				}
			})
		}
	}
}

func TestFromPlan_OtherFilesAreWritten(t *testing.T) {
	dir := pipelineProject(t)
	plan := `{"ops":[{"op":"file.write_atomic","path":"tasks/worker.py","content":"x = 1\n"}]}`
	applyFlagsForTest(t)
	fromPlan, applyFlag = filepath.Join(t.TempDir(), "plan.json"), true
	if err := os.WriteFile(fromPlan, []byte(plan), 0o600); err != nil {
		t.Fatal(err)
	}
	var err error
	_, stderr := captureBoth(t, func() { err = runApply(applyCmd, nil) })
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := onDisk(t, dir, "tasks/worker.py"); text != "x = 1\n" || strings.Contains(stderr, "records") {
		t.Errorf("%q, %s", text, stderr)
	}
}
