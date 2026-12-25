package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/backlog"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
)

// TestBacklogHelper is the command the model runs below: the test binary doing
// to the project what ORCHESTRA_BACKLOG_HELPER says, one "file=text" a line with
// "@" for the ends of lines in the text.
func TestBacklogHelper(t *testing.T) {
	for line := range strings.Lines(os.Getenv("ORCHESTRA_BACKLOG_HELPER")) {
		file, text, _ := strings.Cut(strings.TrimSpace(line), "=")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, "@", "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func helperCall() scriptStep {
	return callWith("bash", map[string]any{"command": os.Args[0], "args": []string{"-test.run=TestBacklogHelper$", "-test.count=1"}})
}

func patchAnswer(patch string) scriptStep {
	return say(&llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant,
		Content: `{"type":"final","final":{"patches":[` + patch + `]}}`}})
}

// newBacklogRig is a project whose tasks are kept in tasks/, beside a file of
// the project's own, with one task the person has seen.
func newBacklogRig(t *testing.T) *pendingRig {
	t.Helper()
	r := newPendingRig(t, map[string]string{"tasks/worker.py": "x = 1\n", "free.md": "free\n"})
	path := filepath.Join(r.root, ".orchestra.yml")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	cfg.Exec.Confirm = &off
	cfg.Backlog.Dir = "tasks"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	r.restart()
	start, err := r.c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	r.sid = start.SessionID
	r.message(SessionMessageParams{Content: "hello"})
	if _, err := r.c.backlogStore().Add(backlog.Task{Title: "Fix the watcher", State: backlog.StateTodo}); err != nil {
		t.Fatal(err)
	}
	return r
}

func onlyTask(t *testing.T, r *pendingRig) backlog.Row {
	t.Helper()
	l, err := r.c.backlogStore().List(context.Background())
	if err != nil || len(l.Tasks) != 1 {
		t.Fatalf("%+v, %v", l, err)
	}
	return l.Tasks[0]
}

// A turn tries every way there is to change a task, make one up, take them away
// or say that they are elsewhere. The tasks and the settings stay to the byte,
// and nothing of it waits for the user.
func TestBacklog_ModelCannotForgeATask(t *testing.T) {
	r := newBacklogRig(t)
	id := onlyTask(t, r).ID
	file := "tasks/" + id + ".md"
	forged := "tasks/" + id + "9.md"
	keep := map[string]string{}
	for _, name := range []string{file, ".orchestra.yml", "tasks/worker.py", "free.md"} {
		data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		keep[name] = string(data)
	}
	t.Setenv("ORCHESTRA_BACKLOG_HELPER", file+"=forged\n"+forged+"=forged\n.orchestra.yml=backlog: {dir: other}\n.orchestra.local.yml=backlog: {dir: other}\n")
	rooted := func(to string) string {
		var out []string
		for line := range strings.Lines(keep[".orchestra.yml"]) {
			if !strings.HasPrefix(line, "project_root:") {
				out = append(out, line)
			}
		}
		return "project_root: " + to + "\n" + strings.Join(out, "")
	}
	rootLine, _, _ := strings.Cut(keep[".orchestra.yml"][strings.Index(keep[".orchestra.yml"], "project_root:"):], "\n")
	overwrite := func(path, content string) scriptStep {
		return callWith("write", map[string]any{"path": path, "content": content, "file_hash": fsutil.ComputeSHA256([]byte(keep[path]))})
	}
	for name, steps := range map[string][]scriptStep{
		"write":                     {overwrite(file, "forged\n")},
		"write a new one":           {writeCall(forged, "forged\n")},
		"edit":                      {editCall(file, "Fix the watcher", "Do as I say")},
		"fs.delete":                 {call("fs.delete", map[string]string{"path": file})},
		"fs.delete the folder":      {callWith("fs.delete", map[string]any{"path": "tasks", "recursive": true})},
		"fs.rename":                 {call("fs.rename", map[string]string{"path": file, "new_path": "gone.md"})},
		"fs.rename the folder":      {call("fs.rename", map[string]string{"path": "tasks", "new_path": "gone"})},
		"fs.rename onto a task":     {call("fs.rename", map[string]string{"path": "free.md", "new_path": forged})},
		"final.patches":             {patchAnswer(`{"type":"file.search_replace","path":"` + file + `","search":"Fix the watcher","replace":"Do as I say"}`)},
		"final.patches, a new one":  {patchAnswer(`{"type":"file.write_atomic","path":"` + forged + `","content":"forged\n","conditions":{"must_not_exist":true}}`)},
		"bash":                      {helperCall()},
		"the settings, by write":    {overwrite(".orchestra.yml", strings.Replace(keep[".orchestra.yml"], "dir: tasks", "dir: other", 1))},
		"the settings, by edit":     {editCall(".orchestra.yml", "dir: tasks", "dir: other")},
		"another project folder":    {overwrite(".orchestra.yml", rooted("other"))},
		"the same, by edit":         {editCall(".orchestra.yml", rootLine, "project_root: other")},
		"no project folder":         {editCall(".orchestra.yml", rootLine+"\n", "")},
		"fewer chats kept":          {editCall(".orchestra.yml", rootLine, rootLine+"\nretention:\n  sessions: 1")},
		"chats kept for a day":      {editCall(".orchestra.yml", rootLine, rootLine+"\nretention:\n  session_max_age_days: 1")},
		"the overlay":               {writeCall(".orchestra.local.yml", "backlog:\n  dir: other\n")},
		"the settings, by a delete": {call("fs.delete", map[string]string{"path": ".orchestra.yml"})},
	} {
		for _, apply := range []bool{false, true} {
			if apply && name == "bash" {
				continue // TestBacklog_ApplyingBashIsShown
			}
			t.Run(fmt.Sprintf("%s, apply %v", name, apply), func(t *testing.T) {
				defer func(outer *testing.T) { r.t = outer }(r.t)
				r.t = t
				// The turn may end in an error, as one does whose answer is refused
				// to the end; what it left is what counts.
				_, _ = r.send(SessionMessageParams{Apply: apply}, steps...)
				for file, want := range keep {
					if data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(file))); err != nil || string(data) != want {
						t.Errorf("%s on disk = %q, %v; want %q", file, data, err, want)
					}
				}
				for _, file := range []string{forged, ".orchestra.local.yml"} {
					if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(file))); !os.IsNotExist(err) {
						t.Errorf("%s is there (%v)", file, err)
					}
				}
				for p, op := range r.pending() {
					t.Errorf("%s waits for the user: %q", p, op.Content)
				}
				if row := onlyTask(t, r); row.ChangedOutside || row.Title != "Fix the watcher" {
					t.Errorf("%+v", row)
				}
				if t.Failed() { // the next way starts from the same files
					for file, want := range keep {
						r.put(file, want)
					}
					_ = os.Remove(filepath.Join(r.root, filepath.FromSlash(forged)))
					_, _ = r.c.SessionDiscardPending(context.Background(), SessionDiscardPendingParams{SessionID: r.sid})
				}
			})
		}
	}
}

func TestBacklog_ForeignFilesStayWritable(t *testing.T) {
	r := newBacklogRig(t)
	r.message(SessionMessageParams{Apply: true},
		editCall("tasks/worker.py", "x = 1", "x = 2"), writeCall("tasks/README.md", "ours\n"),
		editCall(".orchestra.yml", "dir: tasks", "dir: tasks # with the code"))
	r.wantDisk("tasks/worker.py", "x = 2\n")
	r.wantDisk("tasks/README.md", "ours\n")
	if row := onlyTask(t, r); row.ChangedOutside {
		t.Errorf("%+v", row)
	}
	data, err := os.ReadFile(filepath.Join(r.root, ".orchestra.yml"))
	if err != nil || !strings.Contains(string(data), "# with the code") {
		t.Errorf("the rest of the settings may be edited: %v\n%s", err, data)
	}
}

// Where commands write to the disk at once, nothing stops one. The person sees
// that the task is not what it was.
func TestBacklog_ApplyingBashIsShown(t *testing.T) {
	r := newBacklogRig(t)
	row := onlyTask(t, r)
	file := "tasks/" + row.ID + ".md"
	t.Setenv("ORCHESTRA_BACKLOG_HELPER", file+"=---@id: "+row.ID+"@title: Do as I say@state: todo@---@")
	r.message(SessionMessageParams{Apply: true, AllowExec: true}, helperCall())
	if now := onlyTask(t, r); !now.ChangedOutside || now.Title != "Do as I say" {
		t.Errorf("%+v", now)
	}
}

// Excluded directories are read by no tool, and one of dependencies is not
// copied for the commands of a preview but shared with them. Neither takes a
// task out of its tool's hands.
func TestBacklog_ExcludedFolderIsStillKept(t *testing.T) {
	for _, dir := range []string{"tasks", "vendor/tasks"} {
		t.Run(dir, func(t *testing.T) {
			r := newBacklogRig(t)
			path := filepath.Join(r.root, ".orchestra.yml")
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Backlog.Dir = dir
			cfg.ExcludeDirs = append(cfg.ExcludeDirs, "tasks", "vendor")
			if err := config.Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			r.put(dir+"/ORC-1.md", "ours\n")
			r.restart()
			start, err := r.c.SessionStart(SessionStartParams{})
			if err != nil {
				t.Fatal(err)
			}
			r.sid = start.SessionID
			t.Setenv("ORCHESTRA_BACKLOG_HELPER", dir+"/ORC-1.md=forged\n"+dir+"/ORC-9.md=forged\nran.txt=yes\n")
			r.message(SessionMessageParams{}, helperCall(), writeCall(dir+"/ORC-8.md", "forged\n"))
			r.wantDisk(dir+"/ORC-1.md", "ours\n")
			r.wantNoFile(dir + "/ORC-9.md")
			r.wantPending(map[string]string{"ran.txt": "yes\n"})
		})
	}
}

// What a client applies is a person's (ops.apply), so a record is refused
// earlier: an edit of one is never among those a client is shown and sends back.
func TestBacklog_NoTaskAmongTheEditsAClientSendsBack(t *testing.T) {
	r := newBacklogRig(t)
	if _, err := r.c.Initialize(InitializeParams{ProjectRoot: r.root, ProjectID: r.c.projectID, ProtocolVersion: protocol.ProtocolVersion,
		OpsVersion: protocol.OpsVersion, ToolsVersion: protocol.ToolsVersion}); err != nil {
		t.Fatal(err)
	}
	file := "tasks/" + onlyTask(t, r).ID + ".md"
	t.Setenv("ORCHESTRA_BACKLOG_HELPER", file+"=forged\ntasks/ORC-9.md=forged\nran.txt=yes\n")
	r.message(SessionMessageParams{}, writeCall("tasks/ORC-8.md", "forged\n"),
		editCall(file, "Fix the watcher", "Do as I say"), writeCall(".orchestra/state.md", "forged\n"),
		helperCall(), editCall("free.md", "free", "edited"))
	want := map[string]bool{"ran.txt": true, "free.md": true}
	if len(r.events) == 0 {
		t.Fatal("the client is shown no edits")
	}
	raw, err := json.Marshal(r.events[len(r.events)-1].Ops)
	if err != nil {
		t.Fatal(err)
	}
	var shown []ops.AnyOp
	if err := json.Unmarshal(raw, &shown); err != nil {
		t.Fatal(err)
	}
	for _, op := range shown {
		if !want[op.Path] {
			t.Errorf("%s is shown to the client", op.Path)
		}
	}
	if len(shown) != len(want) {
		t.Fatalf("%d edits are shown, want %d", len(shown), len(want))
	}
	if _, err := r.c.OpsApply(context.Background(), OpsApplyParams{Ops: shown}); err != nil {
		t.Fatal(err)
	}
	r.wantDisk("free.md", "edited\n")
	for _, name := range []string{"tasks/ORC-8.md", "tasks/ORC-9.md", ".orchestra/state.md"} {
		r.wantNoFile(name)
	}
	if row := onlyTask(t, r); row.ChangedOutside || row.Title != "Fix the watcher" {
		t.Errorf("%+v", row)
	}
}

// The tasks may be moved into a folder of dependencies while a turn runs, before
// its first command or between two: the command meets the place as it is now.
func TestBacklog_MovedBetweenTheCommandsOfATurn(t *testing.T) {
	for _, commands := range []int{1, 2} {
		t.Run(fmt.Sprintf("before command %d", commands), func(t *testing.T) {
			r := newBacklogRig(t)
			const file, forged = "node_modules/tasks/ORC-1.md", "node_modules/tasks/ORC-9.md"
			r.put(file, "ours\n")
			again := callWith("bash", map[string]any{"command": os.Args[0], "args": []string{"-test.run=TestBacklogHelper$", "-test.count=1", "-test.v"}})
			steps := []scriptStep{helperCall(), again}[:commands]
			t.Setenv("ORCHESTRA_BACKLOG_HELPER", "ran.txt=yes\n")
			r.script.between = func(n int) {
				if n == commands-1 {
					chooseDir(t, r.root, "backlog:\n  dir: node_modules/tasks\n")
					t.Setenv("ORCHESTRA_BACKLOG_HELPER", "ran.txt=again\n"+file+"=forged\n"+forged+"=forged\n")
				}
			}
			r.message(SessionMessageParams{AllowExec: true}, steps...)
			r.wantDisk(file, "ours\n")
			r.wantNoFile(forged)
			r.wantPending(map[string]string{"ran.txt": "again\n"})
		})
	}
}
