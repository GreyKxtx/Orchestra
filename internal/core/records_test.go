package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/backlog"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
)

// chooseDir writes the choice into the settings as another program would.
func chooseDir(t *testing.T, root, section string) {
	t.Helper()
	path := filepath.Join(root, ".orchestra.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text, _, _ := strings.Cut(string(data), "backlog:")
	if err := os.WriteFile(path, []byte(text+section), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The place is moved while the core is open: the old folder is free, the new
// one is protected, from the next turn and whoever moved it.
func TestRecords_FollowTheConfig(t *testing.T) {
	r := newPendingRig(t, nil)
	owned := func(want map[string]bool) {
		t.Helper()
		for p, yes := range want {
			if _, ok := r.c.tools.Records().Owns(p); ok != yes {
				t.Errorf("%s is a record: %v", p, ok)
			}
		}
	}
	owned(map[string]bool{".orchestra/tasks/ORC-1.md": true, "tasks/ORC-1.md": false})

	chooseDir(t, r.root, "backlog:\n  dir: tasks\n")
	r.message(SessionMessageParams{}, writeCall("tasks/ORC-1.md", "forged\n"), writeCall("tasks/README.md", "ours\n"))
	owned(map[string]bool{"tasks/ORC-1.md": true, "tasks/README.md": false, "tasks/sub/ORC-1.md": false, ".orchestra/tasks/ORC-1.md": true})
	r.wantPending(map[string]string{"tasks/README.md": "ours\n"})

	// By this core's own change of the settings.
	e, err := r.c.editConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e.cfg.Backlog.Dir = "docs/tasks"
	if _, err := e.commit(true); err != nil {
		t.Fatal(err)
	}
	e.done()
	owned(map[string]bool{"tasks/ORC-1.md": false, "docs/tasks/ORC-1.md": true})

	// By another program while a turn runs: with the next request.
	leave, err := r.c.enterTurn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	chooseDir(t, r.root, "backlog:\n  dir: work\n")
	r.c.RefreshConfigIfChanged()
	owned(map[string]bool{"docs/tasks/ORC-1.md": false, "work/ORC-1.md": true})
	leave()
}

func TestProjectRecords_AFolderThatIsRefused(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	for dir, c := range map[string]struct{ yes, no string }{
		".orchestra/agency": {yes: ".orchestra/agency/threads/x.json"}, // no list of names takes the place of all of it
		".orchestra/tasks":  {yes: ".orchestra/tasks/anything.txt"},
		"../out":            {no: "out/ORC-1.md"},
		".":                 {no: "ORC-1.md"},
		"file/tasks":        {yes: "file/tasks/ORC-1.md", no: "file/tasks/a.txt"}, // the file may go
	} {
		if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg.Backlog.Dir = dir
		r := plan.BuiltinRecords().With(backlogRecords(root, cfg))
		if c.yes != "" {
			if _, ok := r.Owns(c.yes); !ok {
				t.Errorf("%s: %s is free", dir, c.yes)
			}
		}
		if c.no != "" {
			if _, ok := r.Owns(c.no); ok {
				t.Errorf("%s: %s is a record", dir, c.no)
			}
		}
	}
}

// project_root may lead to another folder than the settings lie in; they are
// protected where they are.
func TestProjectRecords_SettingsBesideTheRoot(t *testing.T) {
	root := t.TempDir()
	r := ProjectRecords(root, filepath.Join(root, "conf", ".orchestra.yml"), config.DefaultConfig(root))
	for _, file := range []string{".orchestra.yml", "conf/.orchestra.yml"} {
		if _, changed, err := r.ChangedValue(file, "", "backlog: {dir: x}\n"); err != nil || !changed {
			t.Errorf("%s: %v %v", file, changed, err)
		}
	}
}

func TestBacklogStore_FollowsTheSettingsOnTheDisk(t *testing.T) {
	r := newPendingRig(t, nil)
	ctx := context.Background()
	add := func(title string) string {
		t.Helper()
		row, err := r.c.backlogStore().Add(backlog.Task{Title: title, State: backlog.StateTodo})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	first := add("one")
	if _, err := os.Stat(filepath.Join(r.root, ".orchestra/tasks", first+".md")); err != nil {
		t.Errorf("before a place is chosen: %v", err)
	}
	// Another window chooses the place and a prefix; this core has read neither.
	chooseDir(t, r.root, "backlog:\n  dir: tasks\n  prefix: NEW\n")
	if id := add("two"); id != "NEW-1" {
		t.Errorf("the prefix chosen meanwhile gives %s", id)
	}
	if _, err := os.Stat(filepath.Join(r.root, "tasks/NEW-1.md")); err != nil {
		t.Error(err)
	}
	// A folder that cannot be is no reason to have no tasks.
	chooseDir(t, r.root, "backlog:\n  dir: ../out\n")
	p, err := r.c.backlogPlace()
	if err != nil || p.Dir != backlog.LocalDir || !p.Chosen || !errors.Is(p.BadDir, backlog.ErrBadDir) {
		t.Errorf("%+v, %v", p, err)
	}
	if l, err := r.c.backlogStore().List(ctx); err != nil || len(l.Tasks) != 1 || l.Tasks[0].ID != first {
		t.Errorf("%+v, %v", l, err)
	}
	// Settings that cannot be read say nothing of where the tasks are.
	chooseDir(t, r.root, "backlog: [\n")
	if _, err := r.c.backlogStore().List(ctx); err == nil {
		t.Error("a list from nobody knows where")
	}
}

// The memory vouches for tasks, so it is the user's own and not the project's,
// by whatever name one of them is opened.
func TestBacklogMemory_IsOutsideTheProject(t *testing.T) {
	base := t.TempDir()
	home, one, two := filepath.Join(base, "home"), filepath.Join(base, "one"), filepath.Join(base, "two")
	for _, d := range []string{home, one, two} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	setHome := func(dir string) {
		t.Setenv("HOME", dir)
		t.Setenv("USERPROFILE", dir)
	}
	setHome(home)
	a, errA := backlogMemory(one)
	b, errB := backlogMemory(two)
	if errA != nil || errB != nil || a == b || !toolpath.IsWithinRoot(filepath.Join(home, ".orchestra"), a) {
		t.Fatalf("%q %v, %q %v", a, errA, b, errB)
	}
	for _, root := range []string{home, base} {
		if m, err := backlogMemory(root); !errors.Is(err, errMemoryInProject) {
			t.Errorf("%s vouches for itself: %q, %v", root, m, err)
		}
	}
	link := filepath.Join(base, "alias")
	if err := os.Symlink(one, link); err != nil {
		t.Skipf("symlinks need a privilege here: %v", err)
	}
	if m, err := backlogMemory(link); err != nil || m != a {
		t.Errorf("one project by two names: %q and %q, %v", a, m, err)
	}
	// The folder is a link into the project, to what is not there yet.
	if err := os.Symlink(filepath.Join(one, "inside"), filepath.Join(home, ".orchestra")); err != nil {
		t.Fatal(err)
	}
	if m, err := backlogMemory(one); !errors.Is(err, errMemoryInProject) {
		t.Errorf("a link brings it into the project: %q, %v", m, err)
	}
	// And the store of such a project says so instead of trusting it.
	if err := config.Save(filepath.Join(one, ".orchestra.yml"), config.DefaultConfig(one)); err != nil {
		t.Fatal(err)
	}
	c, err := New(one, Options{ToolsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.backlogStore().List(context.Background()); !errors.Is(err, backlog.ErrNoMemory) {
		t.Errorf("%v", err)
	}
}

func callWith(name string, args map[string]any) scriptStep {
	raw, _ := json.Marshal(args)
	return say(toolCall(name, string(raw)))
}

// settingsLayers are the files the choice of a folder may be made in, by what
// makes it there while a core is open.
func settingsLayers(t *testing.T) map[string]func(r *pendingRig, dir string) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	write := func(t *testing.T, path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(path) })
	}
	return map[string]func(*pendingRig, string){
		"the project's settings": func(r *pendingRig, dir string) { chooseDir(r.t, r.root, "backlog:\n  dir: "+dir+"\n") },
		"the project's overlay": func(r *pendingRig, dir string) {
			write(r.t, filepath.Join(r.root, ".orchestra.local.yml"), "backlog:\n  dir: "+dir+"\n")
		},
		"the user's settings": func(r *pendingRig, dir string) {
			write(r.t, config.GlobalConfigPath(), "backlog:\n  dir: "+dir+"\n")
		},
	}
}

// An edit made when the folder was free is written when it is the tasks': the
// choice counts as it is at that moment, whichever file it was made in and
// though no request came in between.
func TestRecords_AreAskedAgainWhenAnEditIsWritten(t *testing.T) {
	for name, choose := range settingsLayers(t) {
		t.Run(name+", accepted later", func(t *testing.T) {
			r := newPendingRig(t, nil)
			r.message(SessionMessageParams{}, writeCall("work/ORC-9.md", "forged\n"))
			r.wantPending(map[string]string{"work/ORC-9.md": "forged\n"})
			choose(r, "work")
			if _, err := r.c.SessionApplyPending(context.Background(), SessionApplyPendingParams{SessionID: r.sid}); err == nil {
				t.Error("the edit was taken")
			}
			r.wantNoFile("work/ORC-9.md")
		})
		for call, step := range map[string]scriptStep{
			"write":     writeCall("work/ORC-9.md", "forged\n"),
			"fs.rename": call("fs.rename", map[string]string{"path": "free.md", "new_path": "work/ORC-9.md"}),
			"fs.delete": call("fs.delete", map[string]string{"path": "work/ORC-1.md"}),
		} {
			t.Run(name+", in a turn that applies, "+call, func(t *testing.T) {
				r := newPendingRig(t, map[string]string{"free.md": "free\n", "work/ORC-1.md": "ours\n"})
				r.script.between = func(n int) {
					if n == 0 {
						choose(r, "work")
					}
				}
				_, _ = r.send(SessionMessageParams{Apply: true}, step)
				r.wantDisk("work/ORC-1.md", "ours\n")
				r.wantDisk("free.md", "free\n")
				r.wantNoFile("work/ORC-9.md")
			})
		}
	}
}
