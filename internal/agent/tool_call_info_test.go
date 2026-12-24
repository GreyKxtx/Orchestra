package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/web"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol/schema"
)

type eventLog struct {
	mu  sync.Mutex
	all []AgentEvent
}

func (l *eventLog) add(ev AgentEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, ev)
}

// of is the call's events of one kind.
func (l *eventLog) of(kind llm.StreamEventKind, id string) []AgentEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []AgentEvent
	for _, ev := range l.all {
		if ev.Stream.Kind == kind && ev.Stream.ToolCallID == id {
			out = append(out, ev)
		}
	}
	return out
}

// one is the call's only event of a kind.
func (l *eventLog) one(t *testing.T, kind llm.StreamEventKind, id string) AgentEvent {
	t.Helper()
	got := l.of(kind, id)
	if len(got) != 1 {
		t.Fatalf("%s of %s: %d events", kind, id, len(got))
	}
	return got[0]
}

// stepsLLM answers with one step of calls after another, then ends the turn.
type stepsLLM struct{ steps [][]llm.ToolCall }

func (s *stepsLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *stepsLLM) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if len(s.steps) == 0 {
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant,
			Content: `{"type":"final","final":{"patches":[]}}`}}, nil
	}
	calls := s.steps[0]
	s.steps = s.steps[1:]
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: calls}}, nil
}

func projectWith(t *testing.T, files map[string]string) (string, *tools.Runner) {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{ExecTimeout: 30 * time.Second, ExecOutputLimit: 64 * 1024})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return root, tr
}

func runSteps(t *testing.T, ctx context.Context, tr *tools.Runner, opts Options, steps ...[]llm.ToolCall) *eventLog {
	t.Helper()
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	log := &eventLog{}
	opts.OnEvent = log.add
	opts.MaxSteps = len(steps) + 3
	opts.MaxDeniedToolRepeats = 10
	ag, err := New(&stepsLLM{steps: steps}, v, tr, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ag.Run(ctx, nil, "work"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return log
}

func step(calls ...llm.ToolCall) []llm.ToolCall { return calls }

func targetText(c *CallInfo) string {
	if c == nil || c.Target == nil {
		return "none"
	}
	b, _ := json.Marshal(c.Target)
	return string(b)
}

func TestToolEvent_Targets(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		id, name, args, ready, done string
	}{
		{"read", "read", `{"path":"pkg/a.txt"}`, `{"path":"pkg/a.txt","action":"read"}`, ""},
		{"read-alias", "fs.read", `{"path":"./pkg//a.txt"}`, `{"path":"pkg/a.txt","action":"read"}`, ""},
		{"create", "write", `{"path":"new.txt","content":"one\ntwo\n"}`,
			`{"path":"new.txt","action":"create"}`, `{"path":"new.txt","start_line":1,"end_line":2,"action":"create"}`},
		// The file the call before made is there for this one.
		{"rewrite", "fs.write", `{"path":"new.txt","content":"one\n2\nthree\n","file_hash":"` + fsutil.ComputeSHA256([]byte("one\ntwo\n")) + `"}`,
			`{"path":"new.txt","action":"edit"}`, `{"path":"new.txt","start_line":2,"end_line":3,"action":"edit"}`},
		{"edit", "edit", `{"path":"pkg/a.txt","search":"beta","replace":"B"}`,
			`{"path":"pkg/a.txt","action":"edit"}`, `{"path":"pkg/a.txt","start_line":2,"end_line":2,"action":"edit"}`},
		{"rename", "fs.rename", `{"path":"pkg/a.txt","new_path":"pkg/b.txt"}`, `{"path":"pkg/b.txt","action":"edit"}`, ""},
		{"delete", "fs.delete", `{"path":"new.txt"}`, `{"path":"new.txt","action":"delete"}`, ""},
		// Deleted a moment ago, so writing it creates it.
		{"again", "write", `{"path":"new.txt","content":"x\n"}`,
			`{"path":"new.txt","action":"create"}`, `{"path":"new.txt","start_line":1,"end_line":1,"action":"create"}`},
		{"grep-one", "grep", `{"query":"one","paths":["pkg"]}`, `{"path":"pkg","action":"search"}`, ""},
		{"grep-bare", "search.text", `{"query":"one","paths":"pkg"}`, `{"path":"pkg","action":"search"}`, ""},
		{"grep-all", "grep", `{"query":"one"}`, `{"action":"search"}`, ""},
		{"grep-two", "grep", `{"query":"one","paths":["pkg","other"]}`, `{"action":"search"}`, ""},
		{"glob", "glob", `{"pattern":"pkg/**/*.txt"}`, `{"path":"pkg","action":"search"}`, ""},
		{"glob-all", "glob", `{"pattern":"*.txt"}`, `{"action":"search"}`, ""},
		{"symbols", "symbols", `{"path":"pkg/a.txt"}`, `{"path":"pkg/a.txt","action":"search"}`, ""},
		{"explore", "explore", `{"symbol_name":"Run"}`, `{"action":"search"}`, ""},
		{"bash", "bash", `{"command":"echo hi"}`, `{"action":"run"}`, ""},
		{"todo", "todoread", `{}`, "none", ""},
		{"ls", "ls", `{}`, "none", ""},

		{"out-read", "read", `{"path":"../secret.txt"}`, "none", ""},
		{"out-abs", "read", `{"path":` + quote(filepath.Join(outside, "secret.txt")) + `}`, "none", ""},
		{"out-write", "write", `{"path":"../new.txt","content":"x"}`, "none", ""},
		{"out-rename", "fs.rename", `{"path":"pkg/a.txt","new_path":"../a.txt"}`, "none", ""},
		{"out-grep", "grep", `{"query":"one","paths":["pkg",".."]}`, "none", ""},
		{"out-glob", "glob", `{"pattern":"../*.txt"}`, "none", ""},
	}
	check := func(t *testing.T, opts Options, ctx func(*tools.Runner) context.Context) {
		_, tr := projectWith(t, map[string]string{"pkg/a.txt": "alpha\nbeta\n"})
		var steps [][]llm.ToolCall
		for _, r := range rows {
			steps = append(steps, step(toolCall(r.id, r.name, r.args)))
		}
		log := runSteps(t, ctx(tr), tr, opts, steps...)
		for _, r := range rows {
			ready := log.one(t, llm.StreamEventToolCallReady, r.id)
			if got := targetText(ready.Call); got != r.ready {
				t.Errorf("%s ready: %s, want %s", r.id, got, r.ready)
			}
			if ready.Stream.ArgsDelta != "" || ready.Stream.Content != "" {
				t.Errorf("%s ready carries more than the target: %+v", r.id, ready.Stream)
			}
			want := r.done
			if want == "" {
				want = r.ready
			}
			done := log.one(t, llm.StreamEventToolCallCompleted, r.id)
			if got := targetText(done.Call); got != want {
				t.Errorf("%s completed: %s, want %s (%s)", r.id, got, want, done.Stream.Content)
			}
		}
	}
	opts := Options{Mode: ModeBuild, AllowExec: true}
	t.Run("root", func(t *testing.T) {
		check(t, opts, func(*tools.Runner) context.Context { return context.Background() })
	})
	// A subagent works in a layer of its own over its caller's view.
	t.Run("subagent", func(t *testing.T) {
		child := opts
		child.IsChild = true
		check(t, child, func(tr *tools.Runner) context.Context {
			return tools.WithLayer(context.Background(), tr.ForkLayer(context.Background()))
		})
	})
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// A link in the project that leads out of it is not the project's.
func TestToolEvent_NoTargetThroughALinkOut(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, tr := projectWith(t, nil)
	linkDir(t, outside, filepath.Join(root, "out"))
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeBuild},
		step(toolCall("r", "read", `{"path":"out/secret.txt"}`)),
		step(toolCall("w", "write", `{"path":"out/new.txt","content":"x"}`)))
	for _, id := range []string{"r", "w"} {
		for _, kind := range []llm.StreamEventKind{llm.StreamEventToolCallReady, llm.StreamEventToolCallCompleted} {
			if got := targetText(log.one(t, kind, id).Call); got != "none" {
				t.Errorf("%s %s: %s", id, kind, got)
			}
		}
	}
}

// Calls side by side, and calls a gate refuses, say where they were aimed; a
// refused one has no time and no code of its own.
func TestToolEvent_ParallelAndRefusedCalls(t *testing.T) {
	_, tr := projectWith(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeBuild},
		step(toolCall("r1", "read", `{"path":"a.txt"}`), toolCall("r2", "read", `{"path":"b.txt"}`), toolCall("r3", "read", `{"path":"a.txt"}`)),
		step(toolCall("x", "bash", `{"command":"echo hi"}`)))
	for id, path := range map[string]string{"r1": "a.txt", "r2": "b.txt", "r3": "a.txt"} {
		want := `{"path":"` + path + `","action":"read"}`
		if got := targetText(log.one(t, llm.StreamEventToolCallReady, id).Call); got != want {
			t.Errorf("%s ready: %s", id, got)
		}
		done := log.one(t, llm.StreamEventToolCallCompleted, id)
		if got := targetText(done.Call); got != want {
			t.Errorf("%s completed: %s", id, got)
		}
		// The twin did not run.
		if ran := done.Call.DurationMS != nil; ran == (id == "r3") {
			t.Errorf("%s: duration present = %v", id, ran)
		}
	}
	done := log.one(t, llm.StreamEventToolCallCompleted, "x")
	if !strings.HasPrefix(done.Stream.Content, "error: denied") {
		t.Fatalf("not refused: %s", done.Stream.Content)
	}
	if done.Call.DurationMS != nil || done.Call.ExitCode != nil {
		t.Errorf("a refused call: %+v", done.Call)
	}
}

func TestToolEvent_FailedCommandHasItsCode(t *testing.T) {
	_, tr := projectWith(t, nil)
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeBuild, AllowExec: true},
		step(toolCall("fail", "bash", `{"command":"exit 3"}`)),
		step(toolCall("ok", "bash", `{"command":"exit 0"}`)),
		step(toolCall("slow", "bash", `{"command":"sleep 30","timeout_ms":200}`)),
		step(toolCall("read", "read", `{"path":"nothing.txt"}`)))
	for id, want := range map[string]int{"fail": 3, "ok": 0} {
		c := log.one(t, llm.StreamEventToolCallCompleted, id).Call
		if c.ExitCode == nil || *c.ExitCode != want {
			t.Errorf("%s: exit code %v, want %d", id, c.ExitCode, want)
		}
		if c.DurationMS == nil || *c.DurationMS < 0 {
			t.Errorf("%s: duration %v", id, c.DurationMS)
		}
	}
	for _, id := range []string{"slow", "read"} {
		c := log.one(t, llm.StreamEventToolCallCompleted, id).Call
		if c.ExitCode != nil {
			t.Errorf("%s has no exit code of its own, got %d", id, *c.ExitCode)
		}
		if c.DurationMS == nil {
			t.Errorf("%s: no duration", id)
		}
	}
}

// A command of a stopped turn, or one a signal ended, comes back as a result
// on some systems; neither ended with a code of its own.
func TestToolEvent_NoCodeForAStoppedCommand(t *testing.T) {
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		ctx context.Context
		out string
	}{
		"stopped": {stopped, `{"exit_code":1}`},
		"signal":  {context.Background(), `{"exit_code":-1}`},
		"started": {context.Background(), `{"bg_id":"1"}`},
	} {
		r := &callReport{name: "bash"}
		(&Agent{}).ran(tc.ctx, r, time.Second, []byte(tc.out), nil)
		if r.info.ExitCode != nil {
			t.Errorf("%s: exit code %d", name, *r.info.ExitCode)
		}
	}
}

type slowYes struct{}

func (slowYes) RequestPermission(context.Context, permission.Request) (permission.Response, error) {
	time.Sleep(300 * time.Millisecond)
	return permission.Response{Approved: true}, nil
}

// A tool that asks the person itself does not count their time as its own.
func TestToolEvent_DurationLeavesOutTheAnswer(t *testing.T) {
	ctx := permission.WithRequester(context.Background(), slowYes{})
	_, took, err := timed(ctx, func(ctx context.Context) ([]byte, error) {
		_, err := permission.RequesterFrom(ctx).RequestPermission(ctx, permission.Request{})
		return nil, err
	})
	if err != nil || took > 200*time.Millisecond {
		t.Fatalf("took %s: %v", took, err)
	}
}

func TestExecOutput_NamesItsCall(t *testing.T) {
	_, tr := projectWith(t, nil)
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeBuild, AllowExec: true},
		step(toolCall("c1", "bash", `{"command":"echo first"}`), toolCall("c2", "bash", `{"command":"echo second"}`)))
	for id, want := range map[string]string{"c1": "first", "c2": "second"} {
		var got strings.Builder
		for _, ev := range log.of(llm.StreamEventExecOutput, id) {
			got.WriteString(ev.Stream.Content)
		}
		if strings.TrimSpace(got.String()) != want {
			t.Errorf("%s printed %q, want %q", id, got.String(), want)
		}
	}
}

var onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

type shotPanel struct{ image string }

func (p shotPanel) Call(context.Context, string, map[string]any) (json.RawMessage, error) {
	return json.Marshal(map[string]string{"image": p.image})
}

func TestToolEvent_BrowserShotIsKept(t *testing.T) {
	png, err := base64.StdEncoding.DecodeString(onePixelPNG)
	if err != nil {
		t.Fatal(err)
	}
	for name, image := range map[string]string{
		"base64":   onePixelPNG,
		"data uri": "data:image/png;base64," + onePixelPNG,
	} {
		t.Run(name, func(t *testing.T) {
			root, tr := projectWith(t, nil)
			ctx := web.WithPanel(context.Background(), shotPanel{image}, web.PanelPermits{})
			// Two in one step run side by side, one alone runs in turn.
			log := runSteps(t, ctx, tr, Options{Mode: ModeBuild, AllowBrowser: true},
				step(toolCall("s1", "browser.screenshot", `{}`), toolCall("s2", "browser.screenshot", `{"full_page":true}`)),
				step(toolCall("s3", "browser.screenshot", `{}`)))
			seen := map[string]bool{}
			for _, id := range []string{"s1", "s2", "s3"} {
				c := log.one(t, llm.StreamEventToolCallCompleted, id).Call
				if len(c.Attachments) != 1 {
					t.Fatalf("%s: attachments %+v", id, c.Attachments)
				}
				a := c.Attachments[0]
				if a.MIME != "image/png" || !strings.HasPrefix(a.Path, ".orchestra/attachments/shot-") || seen[a.Path] {
					t.Errorf("%s: %+v", id, a)
				}
				seen[a.Path] = true
				got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.Path)))
				if err != nil || string(got) != string(png) {
					t.Errorf("%s: the file: %v, %d bytes", id, err, len(got))
				}
			}
		})
	}
}

// What is not a picture is kept nowhere, and a shot that cannot be kept does
// not fail the call.
func TestToolEvent_BrowserShotThatIsNotKept(t *testing.T) {
	outside := t.TempDir()
	for name, tc := range map[string]struct {
		image   string
		linkOut bool
	}{
		"words":    {image: "no page is open"},
		"text":     {image: base64.StdEncoding.EncodeToString([]byte("<svg/>"))},
		"link out": {image: onePixelPNG, linkOut: true},
	} {
		t.Run(name, func(t *testing.T) {
			root, tr := projectWith(t, nil)
			if tc.linkOut {
				if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
					t.Fatal(err)
				}
				linkDir(t, outside, filepath.Join(root, ".orchestra", "attachments"))
			}
			ctx := web.WithPanel(context.Background(), shotPanel{tc.image}, web.PanelPermits{})
			log := runSteps(t, ctx, tr, Options{Mode: ModeBuild, AllowBrowser: true},
				step(toolCall("s", "browser.screenshot", `{}`)))
			done := log.one(t, llm.StreamEventToolCallCompleted, "s")
			if strings.HasPrefix(done.Stream.Content, "error:") || len(done.Call.Attachments) != 0 {
				t.Errorf("%+v %s", done.Call, done.Stream.Content)
			}
		})
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("written outside the project: %v", left)
	}
}

type doneRunner struct{ SubtaskRunner }

func (doneRunner) Spawn(context.Context, SubtaskSpawnRequest) (string, error) { return "t1", nil }

func (doneRunner) Wait(context.Context, string, int) (*SubtaskResult, error) {
	return &SubtaskResult{Status: "done", Result: "ok"}, nil
}

// Waiting on a helper, which may be waiting on the person, is nobody's time.
func TestToolEvent_NoDurationForWaitingOnAHelper(t *testing.T) {
	_, tr := projectWith(t, nil)
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeBuild, SubtaskRunner: doneRunner{}},
		step(toolCall("t", "task", `{"prompt":"look around"}`)),
		step(toolCall("w", "task_wait", `{"task_id":"t1"}`)))
	for _, id := range []string{"t", "w"} {
		done := log.one(t, llm.StreamEventToolCallCompleted, id)
		if strings.HasPrefix(done.Stream.Content, "error:") || done.Call.DurationMS != nil {
			t.Errorf("%s: %+v %s", id, done.Call, done.Stream.Content)
		}
	}
}

type unseenWait struct{}

func (unseenWait) Call(ctx context.Context, name string, _ json.RawMessage) (json.RawMessage, error) {
	if name == "mcp:s:ask" {
		permission.MarkWait(ctx)
	}
	return json.RawMessage(`{"ok":true}`), nil
}

// An MCP server asks the person out of reach of the call's context; the call
// that was marked reports no duration, the next one does.
func TestToolEvent_NoDurationWhenTheCallWaitedOutOfSight(t *testing.T) {
	_, tr := projectWith(t, nil)
	tr.SetMCPCaller(unseenWait{})
	log := runSteps(t, context.Background(), tr, Options{
		Mode:            ModeBuild,
		PermissionRules: []config.PermissionRule{{Tool: "mcp:s:*", Action: "allow"}},
		ExtraTools: []llm.ToolDef{
			{Type: "function", Function: llm.ToolFunctionDef{Name: "mcp:s:ask"}},
			{Type: "function", Function: llm.ToolFunctionDef{Name: "mcp:s:do"}},
		},
	}, step(toolCall("a", "mcp:s:ask", `{}`)), step(toolCall("d", "mcp:s:do", `{}`)))
	asked, plain := log.one(t, llm.StreamEventToolCallCompleted, "a"), log.one(t, llm.StreamEventToolCallCompleted, "d")
	if asked.Call.DurationMS != nil {
		t.Errorf("asked: %d ms, %s", *asked.Call.DurationMS, asked.Stream.Content)
	}
	if plain.Call.DurationMS == nil {
		t.Errorf("plain: no duration, %s", plain.Stream.Content)
	}
}

// Writing the working state can put a phase's consent to the person.
func TestToolEvent_NoDurationForTheWorkingState(t *testing.T) {
	_, tr := projectWith(t, nil)
	args, err := json.Marshal(map[string]string{"content": "---\norchestra:\n    phase: discovery\n---\n\n## Goal\nx\n"})
	if err != nil {
		t.Fatal(err)
	}
	log := runSteps(t, context.Background(), tr, Options{Mode: ModeOrchestra},
		step(toolCall("u", "update_working_state", string(args))))
	done := log.one(t, llm.StreamEventToolCallCompleted, "u")
	if strings.HasPrefix(done.Stream.Content, "error:") || strings.HasPrefix(done.Stream.Content, "skipped:") || done.Call.DurationMS != nil {
		t.Errorf("%+v %s", done.Call, done.Stream.Content)
	}
}
