package agent

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/patches"
)

const (
	taskRoute  = "ROUTE-OF-A-TASK"
	valueRoute = "ROUTE-OF-THE-VALUE"
	ownSetting = "exclude_dirs: [dist]\nbacklog:\n  dir: tasks\n"
)

// tasksRecords protects the task files of dir and the backlog value of the
// settings.
func tasksRecords(dir string) plan.Records {
	return plan.BuiltinRecords().With(
		[]plan.Record{{Path: dir, Dir: true, Match: regexp.MustCompile(`^orc-\d+\.md$`).MatchString, Route: taskRoute}},
		[]plan.OwnedValue{{File: ".orchestra.yml", Key: []string{"backlog"}, Route: valueRoute}})
}

type gateBench struct {
	a    *Agent
	tr   *tools.Runner
	root string
}

func newGateBench(t *testing.T, dryRun bool) *gateBench {
	t.Helper()
	tr, root := stagingRunner(t)
	tr.SetDryRun(dryRun)
	tr.SetRecords(tasksRecords("tasks"))
	for rel, text := range map[string]string{
		"tasks/ORC-1.md":  "title: one\n",
		"tasks/code.go":   "package tasks\n\nvar alpha = 1\n",
		"prep/ORC-2.md":   "title: two\n",
		"forged.yml":      "backlog: {dir: elsewhere}\n",
		"free.txt":        "free\n",
		".orchestra.yml":  ownSetting,
		"sub/nothing.txt": "x\n",
	} {
		seedFile(t, root, rel, text)
	}
	linkDir(t, filepath.Join(root, "tasks"), filepath.Join(root, "alias"))
	linkDir(t, root, filepath.Join(root, "here"))
	return &gateBench{a: &Agent{opts: Options{Mode: ModeBuild}, tools: tr}, tr: tr, root: root}
}

// call takes a call through the gate and, let through, runs it.
func (b *gateBench) call(tool string, args map[string]any) error {
	raw, _ := json.Marshal(args)
	if err := b.a.writeScopeRefusal(tool, raw); err != nil {
		return err
	}
	_, err := b.tr.Call(context.Background(), tool, raw)
	return err
}

func (b *gateBench) patch(p patches.Patch) error {
	if err := b.a.finalPatchRefusal(p.Path); err != nil {
		return err
	}
	return b.tr.ApplyPatchesToStaged(context.Background(), []patches.Patch{p})
}

func (b *gateBench) unchanged(t *testing.T, name string) {
	t.Helper()
	for rel, want := range map[string]string{"tasks/ORC-1.md": "title: one\n", ".orchestra.yml": ownSetting} {
		if got, err := os.ReadFile(filepath.Join(b.root, filepath.FromSlash(rel))); err != nil || string(got) != want {
			t.Errorf("%s: %s is %q (%v)", name, rel, got, err)
		}
	}
	if staged := b.tr.StagedFileContent(context.Background()); len(staged) != 0 {
		t.Errorf("%s: staged %v", name, staged)
	}
}

// Every way a model writes, against a record and against a value in a file
// that may otherwise be edited, by the plain name, in another case and through
// a link.
func TestRecordsGate_Table(t *testing.T) {
	record := []string{"tasks/ORC-1.md", "Tasks/orc-1.MD", "alias/ORC-1.md"}
	values := []string{".orchestra.yml", "here/.orchestra.yml"}
	if _, err := os.Stat("WRITE_POLICY.GO"); err == nil {
		values = append(values, ".Orchestra.YML") // another file where case tells
	}
	for _, dryRun := range []bool{true, false} {
		b := newGateBench(t, dryRun)
		taskHash := fsutil.ComputeSHA256([]byte("title: one\n"))
		ownHash := fsutil.ComputeSHA256([]byte(ownSetting))
		deny := func(name, route string, err error) {
			t.Helper()
			if err == nil || !strings.Contains(err.Error(), route) {
				t.Errorf("dry run %v, %s: want a refusal that says the way, got %v", dryRun, name, err)
			}
			b.unchanged(t, name)
		}
		for _, p := range record {
			deny("write "+p, taskRoute, b.call("write", map[string]any{"path": p, "content": "x\n", "file_hash": taskHash}))
			deny("edit "+p, taskRoute, b.call("edit", map[string]any{"path": p, "search": "one", "replace": "two"}))
			deny("ast_rename "+p, taskRoute, b.call("ast_rename", map[string]any{"path": p, "old_name": "one", "new_name": "two"}))
			deny("delete "+p, taskRoute, b.call("fs.delete", map[string]any{"path": p}))
			deny("rename "+p, taskRoute, b.call("fs.rename", map[string]any{"path": p, "new_path": "x.md"}))
			onto := strings.Replace(p, "1", "9", 1)
			deny("rename onto "+onto, taskRoute, b.call("fs.rename", map[string]any{"path": "free.txt", "new_path": onto}))
			deny("write new "+onto, taskRoute, b.call("write", map[string]any{"path": onto, "content": "x\n"}))
			if dryRun {
				deny("patch "+p, taskRoute, b.patch(patches.Patch{Type: patches.TypeFileSearchReplace, Path: p, Search: "one", Replace: "two"}))
			}
		}
		for _, p := range values {
			deny("write "+p, valueRoute, b.call("write", map[string]any{"path": p, "content": "exclude_dirs: [dist]\nbacklog:\n  dir: other\n", "file_hash": ownHash}))
			deny("edit "+p, valueRoute, b.call("edit", map[string]any{"path": p, "search": "dir: tasks", "replace": "dir: other"}))
			deny("delete "+p, valueRoute, b.call("fs.delete", map[string]any{"path": p}))
			deny("rename "+p, valueRoute, b.call("fs.rename", map[string]any{"path": p, "new_path": "old.yml"}))
			deny("rename onto "+p, valueRoute, b.call("fs.rename", map[string]any{"path": "forged.yml", "new_path": p}))
			if dryRun {
				deny("patch "+p, valueRoute, b.patch(patches.Patch{Type: patches.TypeFileSearchReplace, Path: p, Search: "dir: tasks", Replace: "dir: other"}))
			}
		}
		for _, folder := range []string{"tasks", "alias", "Tasks."} {
			deny("delete "+folder, taskRoute, b.call("fs.delete", map[string]any{"path": folder, "recursive": true}))
			deny("rename "+folder, taskRoute, b.call("fs.rename", map[string]any{"path": folder, "new_path": "moved"}))
		}

		// What is not a record, and what may be read.
		for _, c := range []struct {
			tool string
			args map[string]any
		}{
			{"read", map[string]any{"path": "tasks/ORC-1.md"}},
			{"read", map[string]any{"path": ".orchestra.yml"}},
			{"ast_rename", map[string]any{"path": "tasks/code.go", "old_name": "alpha", "new_name": "beta"}},
			{"write", map[string]any{"path": "tasks/README.md", "content": "ours\n"}},
			{"edit", map[string]any{"path": ".orchestra.yml", "search": "[dist]", "replace": "[dist, out]"}},
			{"fs.rename", map[string]any{"path": "free.txt", "new_path": "tasks/free.txt"}},
			{"fs.delete", map[string]any{"path": "sub", "recursive": true}},
		} {
			if err := b.call(c.tool, c.args); err != nil {
				t.Errorf("dry run %v, %s %v: %v", dryRun, c.tool, c.args, err)
			}
		}
	}
}

// A folder prepared elsewhere brings its files under the name it is given, so
// a place of records that is not there yet is refused as one that is. The
// settings are not there either, and a file brings its values the same way.
func TestRecordsGate_APreparedFile(t *testing.T) {
	b := newGateBench(t, false)
	b.tr.SetRecords(tasksRecords("docs/tasks"))
	if err := os.Remove(filepath.Join(b.root, ".orchestra.yml")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ from, to, want string }{
		{"prep", "docs/tasks", taskRoute},
		{"prep", "docs", taskRoute},
		{"prep", ".orchestra/contract", "contract_freeze"},
		{"prep", ".orchestra/depts", "update_working_state"},
		{"forged.yml", ".orchestra.yml", valueRoute},
		{"free.txt", ".orchestra.yml", "YAML"},
	} {
		err := b.call("fs.rename", map[string]any{"path": c.from, "new_path": c.to})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s to %s: %v", c.from, c.to, err)
		}
		if _, err := os.Stat(filepath.Join(b.root, filepath.FromSlash(c.to))); err == nil {
			t.Errorf("%s is there", c.to)
		}
	}
	seedFile(t, b.root, "plain.yml", "exclude_dirs: [dist]\n")
	if err := b.call("fs.rename", map[string]any{"path": "plain.yml", "new_path": ".orchestra.yml"}); err != nil {
		t.Errorf("settings without the value: %v", err)
	}
}

// A value staged in this turn counts: the rename is judged by what the agent
// sees, not by the disk.
func TestRecordsGate_ARenameIsJudgedByTheStagedText(t *testing.T) {
	b := newGateBench(t, true)
	if err := os.Remove(filepath.Join(b.root, ".orchestra.yml")); err != nil {
		t.Fatal(err)
	}
	if err := b.call("write", map[string]any{"path": "new.yml", "content": "backlog: {dir: elsewhere}\n"}); err != nil {
		t.Fatal(err)
	}
	if err := b.call("fs.rename", map[string]any{"path": "new.yml", "new_path": ".orchestra.yml"}); err == nil || !strings.Contains(err.Error(), valueRoute) {
		t.Errorf("the staged file became the settings: %v", err)
	}
}

func TestRecordsGate_FollowsANewList(t *testing.T) {
	b := newGateBench(t, true)
	write := func(dir string) error {
		return b.call("write", map[string]any{"path": path.Join(dir, "ORC-5.md"), "content": "x\n"})
	}
	if err := write("tasks"); err == nil {
		t.Fatal("tasks is protected")
	}
	b.tr.SetRecords(tasksRecords("work"))
	if err := write("tasks"); err != nil {
		t.Errorf("tasks is free now: %v", err)
	}
	if err := write("work"); err == nil || !strings.Contains(err.Error(), taskRoute) {
		t.Errorf("work is protected now: %v", err)
	}
}
