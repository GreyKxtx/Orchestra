package plan_test

import (
	"errors"
	"path"
	"regexp"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/plan"
)

var taskName = regexp.MustCompile(`^orc-\d+\.md$`)

func tasksIn(dir string) []plan.Record {
	return []plan.Record{{Path: dir, Dir: true, Match: taskName.MatchString, Route: "the backlog tool"}}
}

func TestBuiltinRecords_KeepsWhatWasOwned(t *testing.T) {
	r := plan.BuiltinRecords()
	for _, p := range []string{
		".orchestra/state.md",
		"./.orchestra/state.md",
		"src/../.orchestra/state.md",
		".Orchestra/State.md",
		".orchestra/depts/frontend@web.md",
		".orchestra/depts",
		".orchestra/decisions.md",
		".orchestra/decisions.archive.md",
		".orchestra/contract/EPOCH.yaml",
		".orchestra/agency/threads/t1.jsonl",
		// Other names Windows and macOS take for the same files.
		".orchestra/decisions.md.",
		".orchestra/decisions.md . ",
		".orchestra./decisions.md",
		".orchestra/decisions.md::$DATA",
		".orchestra::$INDEX_ALLOCATION/state.md",
		".orchestra/Depts./frontend.md",
		`.orchestra\contract\epoch.yaml.`,
		".orchestra/deci\u200csions.md",
	} {
		if _, ok := r.Owns(p); !ok {
			t.Errorf("%s is the runtime's", p)
		}
	}
	for _, p := range []string{
		"",
		".orchestra/plans/a.md",
		".orchestra/contract/NFR.md",
		".orchestra/specs/backend/brief.md",
		".orchestra/state.md.bak/x",
		"docs/decisions.md",
		".orchestra",
	} {
		if _, ok := r.Owns(p); ok {
			t.Errorf("%s is not a runtime record", p)
		}
	}
	for _, p := range []string{".orchestra", ".", ".orchestra/contract", ".ORCHESTRA/depts", ".orchestra.", ".orchestra/contract. "} {
		if _, ok := r.HoldsOwned(p); !ok {
			t.Errorf("deleting %s takes runtime records with it", p)
		}
	}
	for _, p := range []string{"", ".orchestra/plans", "src", ".orchestra/specs"} {
		if _, ok := r.HoldsOwned(p); ok {
			t.Errorf("%s holds no runtime record", p)
		}
	}
}

func TestBuiltinRecords_WhatTheProgramWrites(t *testing.T) {
	r := plan.BuiltinRecords()
	for _, p := range []string{
		".orchestra/tasks/ORC-1.md", ".orchestra/backlog.json", ".orchestra/backlog.lock",
		".orchestra/check.json", ".orchestra/arch_baseline.json",
		".orchestra/sessions/a.json", ".orchestra/sessions/a.events.jsonl", ".orchestra/runs/r.checkpoint.json",
		".orchestra/proofs", ".orchestra/proofs/ORC-1/a.json",
		".orchestra/model_outcomes.jsonl", ".orchestra/model_outcomes.jsonl.lock",
	} {
		if _, ok := r.Owns(p); !ok {
			t.Errorf("%s is the program's", p)
		}
	}
	for _, p := range []string{"tasks/a.md", "check.json", "runs/a", ".orchestra/memory/sessions/a.md", ".orchestra/plan.md", "proofs/a.json", ".orchestra/model_outcomes.md"} {
		if _, ok := r.Owns(p); ok {
			t.Errorf("%s is no record", p)
		}
	}
}

func TestRecords_MatchProtectsOnlyItsNames(t *testing.T) {
	r := plan.BuiltinRecords().With(tasksIn("tasks"), nil)
	for _, p := range []string{"tasks/ORC-7.md", "Tasks/orc-7.MD", "tasks/ORC-7.md. ", "tasks/ORC-7.md/x"} {
		if _, ok := r.Owns(p); !ok {
			t.Errorf("%s is a task", p)
		}
	}
	for _, p := range []string{"tasks", "tasks/worker.py", "tasks/README.md", "tasks/sub/ORC-7.md", "tasks2/ORC-7.md"} {
		if _, ok := r.Owns(p); ok {
			t.Errorf("%s is no task", p)
		}
	}
}

func TestRecords_HoldsOwned(t *testing.T) {
	r := plan.BuiltinRecords().With(tasksIn("docs/tasks"), nil)
	for _, p := range []string{"docs/tasks", "docs/tasks/", "docs", "Docs.", ".", "docs/tasks/ORC-1.md"} {
		if _, ok := r.HoldsOwned(p); !ok {
			t.Errorf("%s takes the tasks along", p)
		}
	}
	for _, p := range []string{"docs/tasks/worker.py", "docs/tasks/sub", "doc", "docs/tasks2"} {
		if _, ok := r.HoldsOwned(p); ok {
			t.Errorf("%s holds no task", p)
		}
	}
}

func TestRecords_WithDoesNotChangeTheOriginal(t *testing.T) {
	val := func(route string) []plan.OwnedValue {
		return []plan.OwnedValue{{File: ".orchestra.yml", Key: []string{"backlog"}, Route: route}}
	}
	base := plan.BuiltinRecords().With(tasksIn("tasks"), val("one"))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			moved := base.With([]plan.Record{{Path: "Tasks", Dir: true, Route: "moved"}, {Path: path.Join("work", string(rune('a'+i))), Dir: true, Route: "x"}}, val("two"))
			if rec, ok := moved.Owns("tasks/worker.py"); !ok || rec.Route != "moved" {
				t.Errorf("a record of the same path takes the place of the first: %+v %v", rec, ok)
			}
			if v, _, _ := moved.ChangedValue(".orchestra.yml", "", "backlog: 1"); v.Route != "two" {
				t.Errorf("a value of the same key takes the place of the first: %+v", v)
			}
		}()
		go func() {
			defer wg.Done()
			if _, ok := base.Owns("tasks/worker.py"); ok {
				t.Error("the copy changed the list it was made from")
			}
			if _, ok := base.HoldsOwned("work"); ok {
				t.Error("the copy added to the list it was made from")
			}
			if v, _, _ := base.ChangedValue(".orchestra.yml", "", "backlog: 1"); v.Route != "one" {
				t.Errorf("the copy changed a value of the list it was made from: %+v", v)
			}
		}()
	}
	wg.Wait()
	if _, ok := plan.BuiltinRecords().Owns("tasks/ORC-1.md"); ok {
		t.Error("a project's record is in the builtin list")
	}
}

// A listed place that is a link is protected where it leads too.
func TestRecords_Placed(t *testing.T) {
	base := plan.BuiltinRecords().With(tasksIn("tasks"), []plan.OwnedValue{{File: ".orchestra.yml", Key: []string{"backlog"}, Route: "the settings"}})
	leads := map[string]string{"tasks": "Work/Real", ".orchestra.yml": "cfg/Own.yml", ".orchestra/state.md": ""}
	r, err := base.Placed(func(p string) (string, bool, error) {
		to, ok := leads[p]
		if !ok {
			return p, true, nil
		}
		return to, to != "", nil // "" is a link out of the project
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"tasks/ORC-1.md", "work/real/orc-1.md", ".orchestra/state.md"} {
		if _, ok := r.Owns(p); !ok {
			t.Errorf("%s is a record", p)
		}
	}
	for _, p := range []string{"tasks", "work", "work/real", "cfg", "."} {
		_, held := r.HoldsOwned(p)
		if want := p != "cfg"; held != want {
			t.Errorf("%s holds records: %v", p, held)
		}
	}
	if _, ok := r.Owns("work/real/code.go"); ok {
		t.Error("a file beside the tasks is a record")
	}
	if got := r.ValuesUnder("CFG"); len(got) != 1 || got[0] != (plan.ValuePlace{File: ".orchestra.yml", Below: "Own.yml"}) {
		t.Errorf("under cfg: %+v", got)
	}
	if !r.HoldsValue("cfg/own.yml") || !r.HoldsValue(".orchestra.yml") || r.HoldsValue("cfg") || r.HoldsValue(".") {
		t.Error("the files with the value are the listed one and the one it leads to")
	}
	if _, changed, _ := r.ChangedValue("cfg/own.yml", "", "backlog: 1"); !changed {
		t.Error("the value behind the link may be changed")
	}
	if _, ok := base.Owns("work/real/orc-1.md"); ok {
		t.Error("the list it was made from has changed")
	}
	if _, err := base.Placed(func(string) (string, bool, error) { return "", false, errors.New("no answer") }); err == nil {
		t.Error("a place that cannot be told is passed over")
	}
	root, err := base.Placed(func(p string) (string, bool, error) {
		if p == "tasks" {
			return ".", true, nil
		}
		return p, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := root.Owns("ORC-1.md"); !ok {
		t.Error("the tasks lie in the root")
	}
	if _, ok := root.Owns("main.go"); ok {
		t.Error("the whole root is a record")
	}
}

func TestChangedValue(t *testing.T) {
	r := plan.BuiltinRecords().With(nil, []plan.OwnedValue{
		{File: ".orchestra.yml", Key: []string{"backlog"}, Route: "the settings"},
		{File: ".orchestra.yml", Key: []string{"architecture", "deny"}, Route: "the user"},
	})
	const base = "exclude_dirs: [dist]\nbacklog:\n  dir: tasks\n  prefix: ORC\n"
	for _, c := range []struct {
		name, path, before, after string
		changed, fails            bool
	}{
		{"the same", ".orchestra.yml", base, base, false, false},
		{"added", ".orchestra.yml", "exclude_dirs: [dist]\n", base, true, false},
		{"changed", ".orchestra.yml", base, "exclude_dirs: [dist]\nbacklog:\n  dir: other\n  prefix: ORC\n", true, false},
		{"removed", ".orchestra.yml", base, "exclude_dirs: [dist]\n", true, false},
		{"the file emptied", ".orchestra.yml", base, "", true, false},
		{"order, comment, quotes", ".orchestra.yml", base, "# ours\nbacklog: {prefix: 'ORC', dir: \"tasks\"} # here\nexclude_dirs: [dist]\n", false, false},
		{"the key beside", ".orchestra.yml", base, "exclude_dirs: [dist, out]\nbacklog:\n  dir: tasks\n  prefix: ORC\n", false, false},
		{"after is no YAML", ".orchestra.yml", base, "backlog: [\n", false, true},
		{"after is no mapping", ".orchestra.yml", base, "tasks\n", false, true},
		{"a key twice", ".orchestra.yml", base, base + "backlog: {dir: other}\n", false, true},
		{"before is no YAML, after has it", ".orchestra.yml", "backlog: [\n", base, true, false},
		{"before is no YAML, after has none", ".orchestra.yml", "backlog: [\n", "exclude_dirs: [dist]\n", false, false},
		{"through an anchor", ".orchestra.yml", "x: &b {dir: tasks}\nbacklog: *b\n", "x: &b {dir: other}\nbacklog: *b\n", true, false},
		{"through a merge key", ".orchestra.yml", "a: 1\n", "x: &b {backlog: {dir: other}}\n<<: *b\n", true, false},
		{"a new file with it", ".orchestra.yml", "", base, true, false},
		{"a new file without", ".orchestra.yml", "", "exclude_dirs: []\n", false, false},
		{"a key deeper", ".orchestra.yml", "architecture: {layers: [a]}\n", "architecture: {layers: [a], deny: [b]}\n", true, false},
		{"beside a key deeper", ".orchestra.yml", "architecture: {deny: [b]}\n", "architecture: {layers: [a], 1: x, deny: [b]}\n", false, false},
		{"another name of the file", ".Orchestra.yml.", base, "backlog: {dir: other}\n", true, false},
		{"another file", "sub/.orchestra.yml", base, "backlog: [\n", false, false},
	} {
		v, changed, err := r.ChangedValue(c.path, c.before, c.after)
		if changed != c.changed || (err != nil) != c.fails {
			t.Errorf("%s: changed=%v err=%v", c.name, changed, err)
		}
		if changed && v.Route == "" {
			t.Errorf("%s: the value does not say its route", c.name)
		}
	}
}

func TestEveryRecordSaysItsRoute(t *testing.T) {
	r := plan.BuiltinRecords()
	for _, p := range plan.RecordPaths(r) {
		if rec, ok := r.Owns(p); !ok || rec.Route == "" {
			t.Errorf("%s: owned=%v, and its route is %q", p, ok, rec.Route)
		}
	}
}
