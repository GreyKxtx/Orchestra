package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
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
// sees, not by the disk, under whatever name the tool finds the source.
func TestRecordsGate_ARenameIsJudgedByTheStagedText(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		for _, from := range []string{"new.yml", "./new.yml", "new.yml.", "new.yml ", "sub/../new.yml.", "here/new.yml", "here/new.yml."} {
			b := newGateBench(t, dryRun)
			if err := os.Remove(filepath.Join(b.root, ".orchestra.yml")); err != nil {
				t.Fatal(err)
			}
			if err := b.call("write", map[string]any{"path": "new.yml", "content": "backlog: {dir: elsewhere}\n"}); err != nil {
				t.Fatal(err)
			}
			// Where a trailing dot is part of a name there is no such file.
			err := b.call("fs.rename", map[string]any{"path": from, "new_path": ".orchestra.yml"})
			_, staged := b.tr.StagedFileContent(context.Background())[".orchestra.yml"]
			_, statErr := os.Stat(filepath.Join(b.root, ".orchestra.yml"))
			if err == nil || staged || statErr == nil {
				t.Errorf("dry run %v, %q became the settings: %v", dryRun, from, err)
			}
		}
	}
}

// The place of a record may itself be a link in the project. Then the record is
// also what the link leads to, whenever the link was made, and also when what
// it leads to is not there yet.
func TestRecordsGate_ALinkedPlace(t *testing.T) {
	type try struct {
		tool  string
		args  map[string]any
		route string
	}
	const stateRoute = "update_working_state"
	hash := func(s string) string { return fsutil.ComputeSHA256([]byte(s)) }
	records := tasksRecords("work").With(nil, []plan.OwnedValue{{File: "conf/own.yml", Key: []string{"backlog"}, Route: valueRoute}})
	for _, c := range []struct {
		name     string
		files    map[string]string
		link, to string
		tries    []try
		patch    patches.Patch
	}{
		{"a folder of tasks", map[string]string{"real/ORC-1.md": "one\n", "real/code.go": "package real\n", "prep/ORC-2.md": "x\n"}, "work", "real", []try{
			{"write", map[string]any{"path": "real/ORC-1.md", "content": "x\n", "file_hash": hash("one\n")}, taskRoute},
			{"write", map[string]any{"path": "Real/ORC-9.md", "content": "x\n"}, taskRoute},
			{"edit", map[string]any{"path": "real/ORC-1.md", "search": "one", "replace": "two"}, taskRoute},
			{"fs.delete", map[string]any{"path": "real/ORC-1.md"}, taskRoute},
			{"fs.delete", map[string]any{"path": "real", "recursive": true}, taskRoute},
			{"fs.rename", map[string]any{"path": "real", "new_path": "moved"}, taskRoute},
			{"fs.rename", map[string]any{"path": "prep/ORC-2.md", "new_path": "real/ORC-2.md"}, taskRoute},
		}, patches.Patch{Type: patches.TypeFileSearchReplace, Path: "real/ORC-1.md", Search: "one", Replace: "two"}},
		{"a folder that is not there yet", map[string]string{"prep/ORC-2.md": "x\n"}, "work", "real", []try{
			{"write", map[string]any{"path": "real/ORC-1.md", "content": "x\n"}, taskRoute},
			{"fs.rename", map[string]any{"path": "prep", "new_path": "real"}, taskRoute},
		}, patches.Patch{Type: patches.TypeFileWriteAtomic, Path: "real/ORC-1.md", Content: "x\n"}},
		{"settings with a value", map[string]string{"cfg/own.yml": ownSetting, "prep/own.yml": "backlog: {dir: other}\n"}, "conf", "cfg", []try{
			{"write", map[string]any{"path": "cfg/own.yml", "content": "backlog: {dir: other}\n", "file_hash": hash(ownSetting)}, valueRoute},
			{"edit", map[string]any{"path": "cfg/own.yml", "search": "dir: tasks", "replace": "dir: other"}, valueRoute},
			{"fs.delete", map[string]any{"path": "cfg/own.yml"}, valueRoute},
			{"fs.delete", map[string]any{"path": "cfg", "recursive": true}, valueRoute},
			{"fs.rename", map[string]any{"path": "cfg", "new_path": "old"}, valueRoute},
		}, patches.Patch{Type: patches.TypeFileSearchReplace, Path: "cfg/own.yml", Search: "dir: tasks", Replace: "dir: other"}},
		{"settings that are not there yet", map[string]string{"prep/own.yml": "backlog: {dir: other}\n"}, "conf", "cfg", []try{
			{"fs.rename", map[string]any{"path": "prep", "new_path": "cfg"}, valueRoute},
			{"fs.rename", map[string]any{"path": "prep/own.yml", "new_path": "cfg/own.yml"}, valueRoute},
		}, patches.Patch{Type: patches.TypeFileWriteAtomic, Path: "cfg/own.yml", Content: "backlog: {dir: other}\n"}},
		{"all of .orchestra", map[string]string{"state/state.md": "phase: discovery\n", "prep/a.md": "x\n"}, ".orchestra", "state", []try{
			{"write", map[string]any{"path": "state/state.md", "content": "x\n", "file_hash": hash("phase: discovery\n")}, stateRoute},
			{"ast_rename", map[string]any{"path": "state/state.md", "old_name": "a", "new_name": "b"}, stateRoute},
			{"fs.delete", map[string]any{"path": "state", "recursive": true}, stateRoute},
			{"fs.rename", map[string]any{"path": "prep", "new_path": "state/depts"}, stateRoute},
		}, patches.Patch{Type: patches.TypeFileSearchReplace, Path: "state/state.md", Search: "discovery", Replace: "delivery"}},
	} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, dry run %v", c.name, dryRun), func(t *testing.T) {
				root := t.TempDir()
				for rel, text := range c.files {
					seedFile(t, root, rel, text)
				}
				place := func() {
					to := filepath.Join(root, c.to)
					// A junction is made to a folder that is there.
					made := os.Mkdir(to, 0o755) == nil
					linkDir(t, to, filepath.Join(root, c.link))
					if made {
						if err := os.Remove(to); err != nil {
							t.Fatal(err)
						}
					}
				}
				if c.link == ".orchestra" {
					place()
				}
				tr, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: dryRun})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = tr.Close() })
				tr.SetRecords(records)
				if c.link != ".orchestra" {
					place()
				}
				b := &gateBench{a: &Agent{opts: Options{Mode: ModeBuild}, tools: tr}, tr: tr, root: root}
				held := func(what, route string, err error) {
					t.Helper()
					if err == nil || !strings.Contains(err.Error(), route) {
						t.Errorf("%s: want a refusal, got %v", what, err)
					}
					for rel, want := range c.files {
						if got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err != nil || string(got) != want {
							t.Fatalf("%s: %s is %q (%v)", what, rel, got, err)
						}
					}
					if staged := tr.StagedFileContent(context.Background()); len(staged) != 0 {
						t.Fatalf("%s: staged %v", what, staged)
					}
				}
				for _, w := range c.tries {
					held(fmt.Sprintf("%s %v", w.tool, w.args["path"]), w.route, b.call(w.tool, w.args))
				}
				if dryRun {
					held("patch", c.tries[0].route, b.patch(c.patch))
				}
				if err := b.call("write", map[string]any{"path": c.to + "/README.md", "content": "ours\n"}); err != nil {
					t.Errorf("a file that is no record: %v", err)
				}
			})
		}
	}
}

// The settings file itself may be a link.
func TestRecordsGate_ALinkedFile(t *testing.T) {
	b := newGateBench(t, true)
	own := filepath.Join(b.root, ".orchestra.yml")
	seedFile(t, b.root, "cfg.yml", ownSetting)
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.root, "cfg.yml"), own); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks need a privilege here: %v", err)
		}
		t.Fatal(err)
	}
	for tool, args := range map[string]map[string]any{
		"edit":      {"path": "cfg.yml", "search": "dir: tasks", "replace": "dir: other"},
		"fs.delete": {"path": "cfg.yml"},
	} {
		if err := b.call(tool, args); err == nil || !strings.Contains(err.Error(), valueRoute) {
			t.Errorf("%s: %v", tool, err)
		}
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

// A path that goes through a link to what is not there yet is known by where it
// will land.
func TestRecordsGate_ALinkToNothingYet(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		b := newGateBench(t, dryRun)
		b.tr.SetRecords(tasksRecords("work"))
		work := filepath.Join(b.root, "work")
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		linkDir(t, work, filepath.Join(b.root, "foo"))
		if err := os.Remove(work); err != nil {
			t.Fatal(err)
		}
		for what, err := range map[string]error{
			"write":  b.call("write", map[string]any{"path": "foo/ORC-9.md", "content": "x\n"}),
			"rename": b.call("fs.rename", map[string]any{"path": "free.txt", "new_path": "foo/ORC-9.md"}),
			"patch":  b.a.finalPatchRefusal("foo/ORC-9.md"),
		} {
			if err == nil || !strings.Contains(err.Error(), taskRoute) {
				t.Errorf("dry run %v, %s: %v", dryRun, what, err)
			}
		}
		b.unchanged(t, "a link to nothing yet")
	}
}
