package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol/schema"
)

// closeUp is a post_tool hook that closes up double spaces in the file its tool
// names, and keeps what it found there.
type closeUp struct {
	lifecycleRecorder
	root string
	saw  []string
}

func (f *closeUp) RunPostTool(_ context.Context, _ string, out json.RawMessage) {
	var res struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(out, &res)
	path := filepath.Join(f.root, filepath.FromSlash(res.Path))
	text, err := os.ReadFile(path)
	if err != nil {
		f.saw = append(f.saw, "no file")
		return
	}
	f.saw = append(f.saw, string(text))
	if closed := strings.ReplaceAll(string(text), "  ", " "); closed != string(text) {
		_ = os.WriteFile(path, []byte(closed), 0o644)
	}
}

// hookedLLM asks for one call after another; a call is made from the last
// answer it got.
type hookedLLM struct {
	calls []func(last string) llm.ToolCall
	// answers is what the calls answered, hints every message the runtime added.
	answers, hints []string
}

func (s *hookedLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (s *hookedLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	s.answers, s.hints = nil, nil
	last := ""
	for _, m := range req.Messages {
		switch m.Role {
		case llm.RoleTool:
			last = m.Content
			s.answers = append(s.answers, last)
		case llm.RoleUser:
			s.hints = append(s.hints, m.Content)
		}
	}
	if len(s.calls) == 0 {
		return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant,
			Content: `{"type":"final","final":{"patches":[]}}`}}, nil
	}
	call := s.calls[0](last)
	s.calls = s.calls[1:]
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{call}}}, nil
}

func fixed(id, name, args string) func(string) llm.ToolCall {
	return func(string) llm.ToolCall { return toolCall(id, name, args) }
}

type hookedRun struct {
	root   string
	turn   *tools.Turn
	hook   *closeUp
	client *hookedLLM
	log    *eventLog
	result *Result
	err    error
}

func (r *hookedRun) disk(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(r.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// runHooked runs calls through an agent whose post_tool hook is a formatter.
// before, when it is set, is done in the turn before the agent starts.
func runHooked(t *testing.T, run tools.RunnerOptions, turnOpts tools.TurnOptions, apply bool, files map[string]string,
	before func(ctx context.Context, tr *tools.Runner) context.Context, calls ...func(string) llm.ToolCall) *hookedRun {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := tools.NewRunner(root, run)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	turn := tr.NewTurn(turnOpts)
	t.Cleanup(turn.Close)
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	r := &hookedRun{root: root, turn: turn, hook: &closeUp{root: root}, client: &hookedLLM{calls: calls}, log: &eventLog{}}
	ag, err := New(r.client, v, tr, Options{Apply: apply, MaxSteps: len(calls) + 4, HooksRunner: r.hook, OnEvent: r.log.add})
	if err != nil {
		t.Fatal(err)
	}
	ctx := tools.WithTurn(context.Background(), turn)
	if before != nil {
		ctx = before(ctx, tr)
	}
	_, r.result, r.err = ag.Run(ctx, nil, "work")
	return r
}

var appliesAsItGoes = tools.TurnOptions{DryRun: true, Apply: true}

type answer struct {
	FileHash      string `json:"file_hash"`
	NewFileHash   string `json:"new_file_hash"`
	BytesWritten  int    `json:"bytes_written"`
	Applied       string `json:"applied"`
	ChangedRegion string `json:"changed_region"`
	Note          string `json:"note"`
	Diagnostics   []struct {
		Message string `json:"message"`
	} `json:"diagnostics"`
}

func answerOf(t *testing.T, text string) answer {
	t.Helper()
	var a answer
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	return a
}

// In a turn that applies, the hook finds the edit on the disk. What it makes of
// it is what the next edit goes on from, what the turn's result tells, and the
// turn's own.
func TestPostToolHook_SeesTheCommittedEdit(t *testing.T) {
	r := runHooked(t, tools.RunnerOptions{}, appliesAsItGoes, true, map[string]string{"a.txt": "one  two\n"}, nil,
		fixed("1", "edit", `{"path":"a.txt","search":"one","replace":"1  1"}`),
		fixed("2", "edit", `{"path":"a.txt","search":"1 1 two","replace":"1 1 2  2"}`),
		fixed("3", "write", `{"path":"new.txt","content":"n  n\n","must_not_exist":true}`),
		fixed("4", "edit", `{"path":"new.txt","search":"n n","replace":"n  m"}`),
		// The hash the last answer gave is the one of the file as it is.
		func(last string) llm.ToolCall {
			var a struct {
				FileHash string `json:"file_hash"`
			}
			_ = json.Unmarshal([]byte(last), &a)
			return toolCall("5", "write", `{"path":"new.txt","content":"n m  k\n","file_hash":"`+a.FileHash+`"}`)
		})
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := []string{"1  1  two\n", "1 1 2  2\n", "n  n\n", "n  m\n", "n m  k\n"}
	if strings.Join(r.hook.saw, "") != strings.Join(want, "") {
		t.Errorf("the hook saw %q, want %q", r.hook.saw, want)
	}
	a, n := r.disk(t, "a.txt"), r.disk(t, "new.txt")
	if a != "1 1 2 2\n" || n != "n m k\n" {
		t.Errorf("on the disk: %q, %q", a, n)
	}
	if left := r.turn.PendingOps(); len(left) != 0 {
		t.Errorf("%d file(s) still wait", len(left))
	}
	for _, ev := range r.log.all {
		if ev.Stream.Kind == llm.StreamEventRecoverableError {
			t.Errorf("error event: %s", ev.Stream.Content)
		}
	}
	files := r.turn.Changes().Files
	if len(files) != 2 || !files[0].Known || files[0].Before != "one  two\n" || files[0].After != a || !files[1].Known || files[1].After != n {
		t.Errorf("the turn changed %+v", files)
	}
	diffs := r.result.ApplyResponse.Diffs
	if len(diffs) != 2 || diffs[0].Before != "one  two\n" || diffs[0].After != a || diffs[1].After != n {
		t.Errorf("the result tells of %+v", diffs)
	}
	var pending struct {
		Diff []struct{ After string } `json:"diff"`
	}
	for _, ev := range r.log.all {
		if ev.Stream.Kind == llm.StreamEventPendingOps {
			_ = json.Unmarshal([]byte(ev.Stream.Content), &pending)
		}
	}
	if len(pending.Diff) != 1 || pending.Diff[0].After != n {
		t.Errorf("the last event of written files shows %+v", pending.Diff)
	}
}

// The answer to the model is of the text the hook left: its hash, its lines and
// its diagnostics. A hook that changed nothing leaves the answer as it was.
func TestPostToolHook_TheAnswerIsOfTheTextItLeft(t *testing.T) {
	opts := tools.RunnerOptions{ForceDiagnosticsHook: func(content string) []lsp.ToolDiagnostic {
		if strings.Contains(content, "  ") {
			return []lsp.ToolDiagnostic{{StartLine: 1, StartCol: 1, Severity: "error", Message: "double space"}}
		}
		return []lsp.ToolDiagnostic{{StartLine: 1, StartCol: 1, Severity: "error", Message: "closed up"}}
	}}
	r := runHooked(t, opts, appliesAsItGoes, true, map[string]string{"a.txt": "one\ntwo\n"}, nil,
		fixed("1", "edit", `{"path":"a.txt","search":"two","replace":"2  2"}`),
		fixed("2", "edit", `{"path":"a.txt","search":"one","replace":"1"}`))
	if r.err != nil {
		t.Fatal(r.err)
	}
	first, second := answerOf(t, r.client.answers[0]), answerOf(t, r.client.answers[1])
	if first.FileHash != fsutil.ComputeSHA256([]byte("one\n2 2\n")) || first.Note == "" {
		t.Errorf("the first answer: %+v", first)
	}
	if !strings.Contains(first.ChangedRegion, "2 2") || !strings.Contains(first.Applied, "at line 2") {
		t.Errorf("the first answer shows %q, %q", first.Applied, first.ChangedRegion)
	}
	if len(first.Diagnostics) != 1 || first.Diagnostics[0].Message != "closed up" {
		t.Errorf("diagnostics: %+v", first.Diagnostics)
	}
	for _, hint := range r.client.hints {
		if strings.Contains(hint, "double space") {
			t.Errorf("the model is told of a text that is gone: %s", hint)
		}
	}
	if second.FileHash != fsutil.ComputeSHA256([]byte("1\n2 2\n")) || second.Note != "" {
		t.Errorf("the second answer: %+v", second)
	}
}

// ast_rename is committed for the hook too.
func TestPostToolHook_AfterASTRename(t *testing.T) {
	const src = "package a\n\n// x  y\nfunc Old() {}\n"
	r := runHooked(t, tools.RunnerOptions{}, appliesAsItGoes, true, map[string]string{"a.go": src}, nil,
		fixed("1", "ast_rename", `{"path":"a.go","old_name":"Old","new_name":"New"}`),
		fixed("2", "ast_rename", `{"path":"a.go","old_name":"Nothing","new_name":"Else"}`))
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := "package a\n\n// x y\nfunc New() {}\n"
	if got := r.disk(t, "a.go"); got != want || len(r.turn.PendingOps()) != 0 {
		t.Errorf("on the disk %q, %d file(s) wait", got, len(r.turn.PendingOps()))
	}
	if len(r.hook.saw) != 2 || !strings.Contains(r.hook.saw[0], "New") {
		t.Errorf("the hook saw %q", r.hook.saw)
	}
	if a := answerOf(t, r.client.answers[0]); a.NewFileHash != fsutil.ComputeSHA256([]byte(want)) {
		t.Errorf("the answer: %+v", a)
	}
}

// A commit that is refused leaves the former text on the disk, and the hook is
// not run on it.
func TestPostToolHook_NotOnARefusedCommit(t *testing.T) {
	r := runHooked(t, tools.RunnerOptions{}, appliesAsItGoes, true, map[string]string{"a.txt": "one two\n"},
		func(ctx context.Context, tr *tools.Runner) context.Context {
			if _, err := tr.FSEdit(ctx, tools.FSEditRequest{Path: "a.txt", Search: "one", Replace: "1"}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tr.WorkspaceRoot(), "a.txt"), []byte("a  person\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return ctx
		},
		fixed("1", "edit", `{"path":"a.txt","search":"two","replace":"2"}`))
	if len(r.hook.saw) != 0 {
		t.Errorf("the hook ran on %q", r.hook.saw)
	}
	if got := r.disk(t, "a.txt"); got != "a  person\n" {
		t.Errorf("on the disk: %q", got)
	}
	if text, ok := r.turn.EffectiveContent("a.txt"); !ok || text != "1 2\n" {
		t.Errorf("the edit that waits: %q, %v", text, ok)
	}
}

// The commit that was refused is tried again at the end of the turn; the hook
// runs once it has succeeded. A task's edit that waited in the turn's overlay is
// written there too, and what the hook makes of either is the turn's.
func TestPostToolHook_WhenTheTurnWritesWhatIsStaged(t *testing.T) {
	root := ""
	r := runHooked(t, tools.RunnerOptions{}, appliesAsItGoes, true, map[string]string{"a.txt": "one two\n", "b.txt": "b\n"},
		func(ctx context.Context, tr *tools.Runner) context.Context {
			root = tr.WorkspaceRoot()
			layer := tr.ForkLayer(ctx)
			in := tools.WithLayer(ctx, layer)
			if _, err := tr.FSEdit(in, tools.FSEditRequest{Path: "b.txt", Search: "b", Replace: "b  b"}); err != nil {
				t.Fatal(err)
			}
			if !tr.OweHook(in, "b.txt", "edit") {
				t.Fatal("a task's edit owes no hook")
			}
			if _, err := layer.Commit(); err != nil {
				t.Fatal(err)
			}
			if _, err := tr.FSEdit(ctx, tools.FSEditRequest{Path: "a.txt", Search: "one", Replace: "1  1"}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("in the way\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return ctx
		},
		fixed("1", "edit", `{"path":"a.txt","search":"two","replace":"2"}`),
		func(string) llm.ToolCall {
			// What stood in the way of the commit is taken back.
			if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one two\n"), 0o644); err != nil {
				t.Error(err)
			}
			return toolCall("2", "ls", `{"path":"."}`)
		})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got, want := strings.Join(r.hook.saw, ""), "no file"+"1  1 2\n"+"b  b\n"; got != want {
		t.Errorf("the hook saw %q, want %q", got, want)
	}
	if a, b := r.disk(t, "a.txt"), r.disk(t, "b.txt"); a != "1 1 2\n" || b != "b b\n" {
		t.Errorf("on the disk: %q, %q", a, b)
	}
	if left := r.turn.PendingOps(); len(left) != 0 {
		t.Errorf("%d file(s) still wait", len(left))
	}
	for _, f := range r.turn.Changes().Files {
		if f.Path == "b.txt" && (!f.Known || f.After != "b b\n") {
			t.Errorf("the turn changed %+v", f)
		}
	}
	for _, d := range r.result.ApplyResponse.Diffs {
		if strings.Contains(d.After, "  ") {
			t.Errorf("the result tells of %+v", d)
		}
	}
}

// Where the agent commits nothing, the hook runs once the tool is done and finds
// the disk as it is: the former text in a preview, in a layer of one too, and the
// new one after a direct write.
func TestPostToolHook_WhereNothingIsCommitted(t *testing.T) {
	inLayer := func(ctx context.Context, tr *tools.Runner) context.Context {
		return tools.WithLayer(ctx, tr.ForkLayer(ctx))
	}
	for name, tc := range map[string]struct {
		turn   tools.TurnOptions
		apply  bool
		before func(context.Context, *tools.Runner) context.Context
		saw    string
	}{
		"preview":           {tools.TurnOptions{DryRun: true}, false, nil, "one two\n"},
		"a preview's layer": {tools.TurnOptions{DryRun: true}, false, inLayer, "one two\n"},
		"direct write":      {tools.TurnOptions{Apply: true}, true, nil, "1  1 two\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := runHooked(t, tools.RunnerOptions{}, tc.turn, tc.apply, map[string]string{"a.txt": "one two\n"}, tc.before,
				fixed("1", "edit", `{"path":"a.txt","search":"one","replace":"1  1"}`))
			if r.err != nil {
				t.Fatal(r.err)
			}
			if len(r.hook.saw) != 1 || r.hook.saw[0] != tc.saw {
				t.Errorf("the hook saw %q, want %q", r.hook.saw, tc.saw)
			}
			a := answerOf(t, r.client.answers[0])
			if a.FileHash != fsutil.ComputeSHA256([]byte("1  1 two\n")) || a.Note != "" {
				t.Errorf("the answer: %+v", a)
			}
		})
	}
}

// A contract artifact that waited in the turn is hashed into the epoch as the
// hook left it on the disk.
func TestPostToolHook_AnArtifactItChangedMovesTheEpoch(t *testing.T) {
	root, tr := projectWith(t, nil)
	turn := tr.NewTurn(appliesAsItGoes)
	defer turn.Close()
	ctx := tools.WithTurn(context.Background(), turn)
	for name, body := range map[string]string{
		contract.ArtifactDomainModel: "# Domain\n\n## Booking\nid, user_id, status\n",
		contract.ArtifactNFR:         "## Latency\np95  < 200ms\n\n## Availability\n99.9%\n",
		contract.ArtifactOpenAPI:     "openapi: 3.1.0\npaths:\n  /bookings:\n    get: {}\n",
		contract.ArtifactUITokens:    `{"color": {"primary": "#333"}}`,
	} {
		if _, err := tr.FSWrite(ctx, tools.FSWriteRequest{Path: contract.DirRel + "/" + name, Content: body}); err != nil {
			t.Fatal(err)
		}
	}
	hook := &closeUp{root: root}
	a := &Agent{opts: Options{Mode: ModeOrchestra, Apply: true, HooksRunner: hook}, tools: tr}
	if _, err := a.handleContractFreeze(ctx); err != nil {
		t.Fatal(err)
	}
	if !tr.OweHook(ctx, contract.DirRel+"/"+contract.ArtifactNFR, "write") {
		t.Fatal("no hook is owed")
	}
	if _, err := a.applyStaged(ctx, tr.StagedOps(ctx)); err != nil {
		t.Fatal(err)
	}
	e, _, err := contract.Load(root)
	if err != nil || e.Artifacts[contract.ArtifactNFR].Version != 2 || len(hook.saw) != 1 {
		t.Errorf("the epoch: %+v, %v; the hook saw %q", e, err, hook.saw)
	}
}
