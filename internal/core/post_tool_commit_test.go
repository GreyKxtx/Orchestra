package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// formatterOn sets a post_tool hook that closes up double spaces in the file its
// tool names; the function reads what each run of it found, "tool:text".
func formatterOn(t *testing.T) (set func(*config.ProjectConfig), ran func() string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "hook.log")
	t.Setenv("ORCH_CORE_HOOK_MODE", "format")
	t.Setenv("ORCH_CORE_HOOK_OUT", log)
	return func(cfg *config.ProjectConfig) {
			cfg.Hooks = config.HooksConfig{Enabled: true, TimeoutMS: 20000, PostTool: config.HookList{{
				Match: "write|edit", Command: []string{os.Args[0], "-test.run=TestCoreHookHelperProcess"},
			}}}
		}, func() string {
			text, _ := os.ReadFile(log)
			return string(text)
		}
}

// The turn writes a file and hands it to a skill, which writes it twice. The
// skill's edits are on no disk while it works, so the formatter waits for them:
// it runs once, on what the turn has written of them in the end. It used to run
// under the skill's edits, on the turn's file, and the skill's work was refused
// as a conflict.
func TestPostToolHook_WaitsForASkillsLayer(t *testing.T) {
	set, ran := formatterOn(t)
	var c *Core
	var turn *tools.Turn
	var parent, child int
	var afterWrite []tools.TurnFile
	client := &funcLLM{fn: func(_ context.Context, _ int, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
		if offersSkillInvoke(req) {
			switch parent++; parent {
			case 1:
				return toolCall("write", `{"path":"note.txt","content":"a  b\n","must_not_exist":true}`), nil
			case 2:
				afterWrite = turn.Changes().Files
				return toolCall("skill_invoke", `{"skill":"noter","task":"take a note"}`), nil
			}
			return finalText("done"), nil
		}
		switch child++; child {
		case 1:
			return toolCall("read", `{"path":"note.txt"}`), nil
		case 2:
			return toolCall("write", `{"path":"note.txt","content":"c  d\n","file_hash":"`+lastFileHash(req)+`"}`), nil
		case 3:
			return toolCall("write", `{"path":"note.txt","content":"c  d  e\n","file_hash":"`+lastFileHash(req)+`"}`), nil
		}
		return finalText("took the note"), nil
	}}
	c = noterProject(t, client, set)
	started, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := c.sessions.Get(started.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	turn = sess.Turn(c.tools)
	res, err := c.SessionMessage(t.Context(), SessionMessageParams{SessionID: started.SessionID, Content: "take a note", Mode: "build", Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterWrite) != 1 || !afterWrite[0].Known || afterWrite[0].After != "a b\n" {
		t.Errorf("after its own write the turn has changed %+v", afterWrite)
	}
	if got, want := ran(), "write:a  b\nwrite:c  d  e\n"; got != want {
		t.Errorf("the hook ran on\n%swant\n%s", got, want)
	}
	if text, _ := os.ReadFile(filepath.Join(c.workspaceRoot, "note.txt")); string(text) != "c d e\n" {
		t.Errorf("on the disk: %q", text)
	}
	if left := turn.PendingOps(); len(left) != 0 {
		t.Errorf("%d file(s) wait for the person", len(left))
	}
	if d := res.ApplyResponse.Diffs; len(d) != 1 || d[0].After != "c d e\n" {
		t.Errorf("the answer tells of %+v", d)
	}
}

// A workflow writes when its last stage is done, and the hook runs then; not in
// a preview's place of it, and not when the workflow failed.
func TestPostToolHook_AfterAWorkflowHasWritten(t *testing.T) {
	for name, tc := range map[string]struct {
		fail error
		want string
	}{"done": {nil, "write:noted\n"}, "failed": {errors.New("the model refused"), ""}} {
		t.Run(name, func(t *testing.T) {
			set, ran := formatterOn(t)
			c := noterProject(t, &noteTakerLLM{fail: tc.fail}, set)
			_, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "note", Arguments: "take a note", Apply: true})
			if (err != nil) != (tc.fail != nil) {
				t.Fatal(err)
			}
			if got := ran(); got != tc.want {
				t.Errorf("the hook ran on %q, want %q", got, tc.want)
			}
		})
	}
}
