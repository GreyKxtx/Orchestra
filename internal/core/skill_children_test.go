package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/usage"
	"github.com/orchestra/orchestra/llm"
)

// noteTakerLLM is a skill's child that writes note.txt and finishes; a parent
// that is offered skill_invoke hands the job to the skill first. Every answer
// costs 100 + 10 tokens.
type noteTakerLLM struct {
	mu            sync.Mutex
	parent, child int
	// fail makes the child's run end in an error once it has written.
	fail error
}

func (n *noteTakerLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (n *noteTakerLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	var resp *llm.CompleteResponse
	if offersSkillInvoke(req) {
		n.parent++
		if resp = finalText("the skill took the note"); n.parent == 1 {
			resp = toolCall("skill_invoke", `{"skill":"noter","task":"take a note"}`)
		}
	} else {
		n.child++
		switch {
		case n.child == 1:
			resp = toolCall("write", `{"path":"note.txt","content":"noted\n"}`)
		case n.fail != nil:
			return nil, n.fail
		default:
			resp = finalText("took the note")
		}
	}
	resp.Usage = &llm.TokenUsage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110}
	return resp, nil
}

// noterProject has one skill that writes, and a workflow of that one stage.
func noterProject(t *testing.T, client llm.Client, set func(*config.ProjectConfig)) *Core {
	t.Helper()
	isolateHome(t)
	root := t.TempDir()
	writeSkill(t, root, "noter.md", "---\nname: noter\ndescription: takes a note\ntools: [read, write]\n---\nTake the note.\n")
	writeYAML(t, root, "note.yaml", "name: note\nstages:\n  - id: take\n    skill: noter\n")
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	cfg.LLM.Provider, cfg.LLM.Model = "openai", "test-model"
	if set != nil {
		set(cfg)
	}
	c, err := New(root, Options{LLMClient: client, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// skillDoors are the ways a client has a skill run as a child.
var skillDoors = map[string]func(*Core) error{
	"workflow.run": func(c *Core) error {
		_, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "note", Arguments: "take a note"})
		return err
	},
	"skill.invoke": func(c *Core) error {
		_, err := c.SkillInvoke(context.Background(), SkillInvokeParams{Name: "noter", Arguments: "take a note"})
		return err
	},
	"skill_invoke": func(c *Core) error {
		_, err := c.AgentRun(context.Background(), AgentRunParams{Query: "take a note", Mode: "build"})
		return err
	},
}

// What a skill's child spends is on the project's account, whichever door the
// skill came through. None of the core's three counted it: a workflow left no
// line in usage.jsonl, and a turn's total was short by its skills.
func TestSkillChildren_AreCountedInTheUsage(t *testing.T) {
	calls := map[string]int{"workflow.run": 2, "skill.invoke": 2, "skill_invoke": 4}
	for door, run := range skillDoors {
		t.Run(door, func(t *testing.T) {
			c := noterProject(t, &noteTakerLLM{}, nil)
			if err := run(c); err != nil {
				t.Fatal(err)
			}
			recs, err := usage.Load(c.workspaceRoot)
			if err != nil || len(recs) != 1 {
				t.Fatalf("usage records = %+v (%v), want one", recs, err)
			}
			if got := recs[0].Totals.Calls; got != calls[door] {
				t.Errorf("calls = %d, want %d", got, calls[door])
			}
			if len(recs[0].Entries) != 1 || recs[0].Entries[0].Provider != "openai" || recs[0].Entries[0].Model != "test-model" {
				t.Errorf("entries = %+v, want the project's provider and model", recs[0].Entries)
			}
		})
	}
}

// The project's tool hooks guard a skill's child as they guard the turn: a
// pre_tool hook that refuses writes did not see the ones a skill made.
func TestSkillChildren_RunUnderTheProjectsHooks(t *testing.T) {
	for door, run := range skillDoors {
		t.Run(door, func(t *testing.T) {
			seen := filepath.Join(t.TempDir(), "hook.json")
			t.Setenv("ORCH_CORE_HOOK_MODE", "capture")
			t.Setenv("ORCH_CORE_HOOK_OUT", seen)
			c := noterProject(t, &noteTakerLLM{}, func(cfg *config.ProjectConfig) {
				cfg.Hooks = config.HooksConfig{Enabled: true, TimeoutMS: 20000, PreTool: config.HookList{{
					Match:   "write",
					Command: []string{os.Args[0], "-test.run=TestCoreHookHelperProcess"},
				}}}
			})
			if err := run(c); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(seen)
			if err != nil {
				t.Fatalf("the hook did not hear of the child's write: %v", err)
			}
			if !strings.Contains(string(body), "note.txt") {
				t.Errorf("the hook was told %s", body)
			}
		})
	}
}
