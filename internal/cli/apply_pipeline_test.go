package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// What `orchestra apply --pipeline` promises, checked through the command
// itself. The tests were written against internal/pipeline, the hard-coded
// Investigator → Coder → Critic, and hold the workflow preset that replaced it
// to the same behaviour.

// pipelineCall is one request a stage made: which attempt of the stage it
// belongs to, and which step of that attempt.
type pipelineCall struct {
	attempt, step int
	req           llm.CompleteRequest
}

// goal is the user turn the stage was started with.
func (c pipelineCall) goal() string {
	for _, m := range c.req.Messages {
		if m.Role == llm.RoleUser {
			return m.Content
		}
	}
	return ""
}

func (c pipelineCall) system() string {
	for _, m := range c.req.Messages {
		if m.Role == llm.RoleSystem {
			return m.Content
		}
	}
	return ""
}

func (c pipelineCall) tools() []string {
	var out []string
	for _, d := range c.req.Tools {
		out = append(out, d.Function.Name)
	}
	sort.Strings(out)
	return out
}

// pipelineLLM plays the three stages, told apart by what they are offered:
// only the coder can write, and of the other two only the investigator can
// query the runtime.
type pipelineLLM struct {
	investigator, coder, critic func(pipelineCall) *llm.CompleteResponse

	mu    sync.Mutex
	calls map[string][]pipelineCall
}

func (p *pipelineLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (p *pipelineLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	offered := map[string]bool{}
	for _, d := range req.Tools {
		offered[d.Function.Name] = true
	}
	stage := "critic"
	switch {
	case offered["write"]:
		stage = "coder"
	case offered["runtime_query"]:
		stage = "investigator"
	}

	p.mu.Lock()
	if p.calls == nil {
		p.calls = map[string][]pipelineCall{}
	}
	c := pipelineCall{attempt: 1, step: 1, req: req}
	if prev := p.calls[stage]; len(prev) > 0 {
		last := prev[len(prev)-1]
		c.attempt, c.step = last.attempt, last.step+1
		// The first request of an attempt has no answer of the stage in it.
		if !hasAssistant(req) {
			c.attempt, c.step = last.attempt+1, 1
		}
	}
	p.calls[stage] = append(p.calls[stage], c)
	p.mu.Unlock()

	var play func(pipelineCall) *llm.CompleteResponse
	switch stage {
	case "investigator":
		play = p.investigator
	case "coder":
		play = p.coder
	default:
		play = p.critic
	}
	var resp *llm.CompleteResponse
	if play != nil {
		resp = play(c)
	}
	if resp == nil {
		switch stage {
		case "investigator":
			resp = answerTask("FOUND: the bug is in a.txt")
		case "coder":
			resp = lookThenFinish(c)
		default:
			resp = answerTask(`{"status":"accept","reason":"looks right"}`)
		}
	}
	resp.Usage = &llm.TokenUsage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110}
	return resp, nil
}

// firstOf is the first request of one attempt of a stage.
func (p *pipelineLLM) firstOf(t *testing.T, stage string, attempt int) pipelineCall {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.calls[stage] {
		if c.attempt == attempt {
			return c
		}
	}
	t.Fatalf("%s was never run a %d. time (%d requests)", stage, attempt, len(p.calls[stage]))
	return pipelineCall{}
}

func hasAssistant(req llm.CompleteRequest) bool {
	for _, m := range req.Messages {
		if m.Role == llm.RoleAssistant {
			return true
		}
	}
	return false
}

func callTool(name string, args map[string]any) *llm.CompleteResponse {
	raw, _ := json.Marshal(args)
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
		ID: "call-" + name, Type: "function", Function: llm.ToolCallFunc{Name: name, Arguments: llm.ToolArguments(raw)},
	}}}}
}

// lookThenFinish is a stage that looks around and ends without changing
// anything; an agent does not take a final before the first tool call.
func lookThenFinish(c pipelineCall) *llm.CompleteResponse {
	if c.step == 1 {
		return callTool("ls", map[string]any{})
	}
	return finalAnswer("")
}

func answerTask(content string) *llm.CompleteResponse {
	return callTool("task_result", map[string]any{"content": content})
}

func finalAnswer(summary string, patches ...map[string]any) *llm.CompleteResponse {
	if patches == nil {
		patches = []map[string]any{}
	}
	final := map[string]any{"patches": patches}
	if summary != "" {
		final["summary"] = summary
	}
	raw, _ := json.Marshal(map[string]any{"type": "final", "final": final})
	return &llm.CompleteResponse{Message: llm.Message{Role: llm.RoleAssistant, Content: string(raw)}}
}

func writeFileCall(path, content string) *llm.CompleteResponse {
	return callTool("write", map[string]any{"path": path, "content": content})
}

func rejectWith(reason string, issues ...string) *llm.CompleteResponse {
	raw, _ := json.Marshal(map[string]any{"status": "reject", "reason": reason, "issues": issues})
	return answerTask(string(raw))
}

// pipelineProject is a project in a home of its own: the workflows and skills
// of the developer running the tests are not the project's.
func pipelineProject(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := t.TempDir()
	cfg := `project_root: "` + filepath.ToSlash(dir) + `"
llm:
  api_base: http://127.0.0.1:1/v1
  model: test-model
  timeout_s: 30
agent:
  max_steps: 24
exec:
  timeout_s: 30
  output_limit_kb: 100
`
	if err := os.WriteFile(filepath.Join(dir, ".orchestra.yml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	return dir
}

// pipelineRun is what one `apply --pipeline` printed and returned.
type pipelineRun struct {
	stdout, stderr string
	err            error
}

func runPipelineApply(t *testing.T, mock llm.Client, write bool, setup ...func()) pipelineRun {
	t.Helper()
	applyFlagsForTest(t)
	SetTestClient(mock)
	t.Cleanup(ResetTestClient)
	origTrace, origStream, origAttempts := pipelineTraceID, applyStream, pipelineMaxAttempts
	t.Cleanup(func() { pipelineTraceID, applyStream, pipelineMaxAttempts = origTrace, origStream, origAttempts })
	pipelineMode, applyFlag = true, write
	for _, f := range setup {
		f()
	}
	var res pipelineRun
	res.stdout, res.stderr = captureBoth(t, func() {
		res.err = runApply(applyCmd, []string{"fix the bug"})
	})
	return res
}

func captureBoth(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	read := func(f **os.File) func() string {
		orig := *f
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		*f = w
		got := make(chan string, 1)
		go func() {
			b, _ := io.ReadAll(r)
			got <- string(b)
		}()
		return func() string {
			*f = orig
			_ = w.Close()
			return <-got
		}
	}
	endOut, endErr := read(&os.Stdout), read(&os.Stderr)
	defer func() { stdout, stderr = endOut(), endErr() }()
	fn()
	return
}

func readPlan(t *testing.T, dir string) planArtifact {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".orchestra", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p planArtifact
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func planFiles(p planArtifact) map[string]string {
	out := map[string]string{}
	for _, op := range p.Ops {
		if op.WriteAtomic != nil {
			out[op.Path] = op.WriteAtomic.Content
		}
	}
	return out
}

func readLastResult(t *testing.T, dir string) lastResult {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".orchestra", "last_result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r lastResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func onDisk(t *testing.T, dir, name string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// The investigation reaches the coder and the critic, the critique reaches the
// coder's next attempt, and the first attempt has no critique in its prompt.
func TestPipeline_WhatEachStageIsGiven(t *testing.T) {
	pipelineProject(t)
	mock := &pipelineLLM{critic: func(c pipelineCall) *llm.CompleteResponse {
		if c.attempt == 1 {
			return rejectWith("the nil check is missing", "a.txt: line 3", "no test")
		}
		return nil
	}}
	res := runPipelineApply(t, mock, false)
	if res.err != nil {
		t.Fatalf("apply --pipeline: %v\n%s", res.err, res.stderr)
	}

	inv := mock.firstOf(t, "investigator", 1).goal()
	for _, want := range []string{"Investigator", "task_result", "fix the bug"} {
		if !strings.Contains(inv, want) {
			t.Errorf("the investigator is not told %q:\n%s", want, inv)
		}
	}
	if strings.Contains(inv, "runtime_evidence") {
		t.Errorf("without --trace-id there is no runtime evidence:\n%s", inv)
	}

	first := mock.firstOf(t, "coder", 1).goal()
	for _, want := range []string{"fix the bug", "<investigation>\nFOUND: the bug is in a.txt\n</investigation>"} {
		if !strings.Contains(first, want) {
			t.Errorf("the coder is not told %q:\n%s", want, first)
		}
	}
	for _, not := range []string{"critique", "попытка", "critic.output"} {
		if strings.Contains(first, not) {
			t.Errorf("the first coder prompt speaks of %q:\n%s", not, first)
		}
	}
	second := mock.firstOf(t, "coder", 2).goal()
	for _, want := range []string{"fix the bug", "попытка №2", "<critique>\nthe nil check is missing\na.txt: line 3\nno test\n</critique>", "FOUND: the bug"} {
		if !strings.Contains(second, want) {
			t.Errorf("the coder's second prompt lacks %q:\n%s", want, second)
		}
	}

	critic := mock.firstOf(t, "critic", 1).goal()
	for _, want := range []string{"Critic", "task_result", `"status":"accept"`, "fix the bug", "<investigation>\nFOUND: the bug is in a.txt\n</investigation>"} {
		if !strings.Contains(critic, want) {
			t.Errorf("the critic is not told %q:\n%s", want, critic)
		}
	}
	if !strings.Contains(res.stderr, "[pipeline] Critic accepted after 2 attempt(s)") {
		t.Errorf("stderr = %s", res.stderr)
	}
}

// The critic reads the start of a long investigation, not all of it: eight
// steps and a small window leave no room for it.
func TestPipeline_TheCriticGetsTheStartOfALongInvestigation(t *testing.T) {
	pipelineProject(t)
	long := strings.Repeat("0123456789", 300) + "THE END"
	mock := &pipelineLLM{investigator: func(pipelineCall) *llm.CompleteResponse { return answerTask(long) }}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	if goal := mock.firstOf(t, "critic", 1).goal(); strings.Contains(goal, "THE END") || !strings.Contains(goal, "0123456789") || !strings.Contains(goal, "(truncated)") {
		t.Errorf("the critic's goal is %d bytes long", len(goal))
	}
	if goal := mock.firstOf(t, "coder", 1).goal(); !strings.Contains(goal, "THE END") {
		t.Error("the coder needs the whole investigation")
	}
}

// Every stage runs on the build agent's own prompt, a project's
// .orchestra/system.txt included; its role comes with the task.
func TestPipeline_StagesKeepTheBuildPrompt(t *testing.T) {
	dir := pipelineProject(t)
	mock := &pipelineLLM{}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	system := mock.firstOf(t, "coder", 1).system()
	if !strings.Contains(system, "patches") || len(system) < 1000 {
		t.Errorf("the coder's system prompt is not build's:\n%s", system)
	}

	if err := os.WriteFile(filepath.Join(dir, ".orchestra", "system.txt"), []byte("HOUSE RULES"), 0o600); err != nil {
		t.Fatal(err)
	}
	mock = &pipelineLLM{}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	for stage, role := range map[string]string{"investigator": "Investigator", "coder": "Реализуй задачу", "critic": "Critic"} {
		c := mock.firstOf(t, stage, 1)
		if !strings.Contains(c.system(), "HOUSE RULES") {
			t.Errorf("%s does not follow .orchestra/system.txt", stage)
		}
		if !strings.Contains(c.goal(), role) {
			t.Errorf("%s lost its role to .orchestra/system.txt:\n%s", stage, c.goal())
		}
	}
}

// The tools of each stage: reading and the runtime for the investigator,
// reading for the critic, build's whole list for the coder.
func TestPipeline_StageTools(t *testing.T) {
	pipelineProject(t)
	mock := &pipelineLLM{}
	// The consent flags are the direct path's: a stage is offered no command
	// and no web whatever they say.
	res := runPipelineApply(t, mock, false, func() { allowExec, allowWeb = true, true })
	if res.err != nil {
		t.Fatal(res.err)
	}
	names := func(defs []llm.ToolDef) string {
		var out []string
		for _, d := range defs {
			out = append(out, d.Function.Name)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	for stage, want := range map[string]string{
		"investigator": names(tools.ListToolsForInvestigator()),
		"coder":        names(tools.ListTools(tools.Capabilities{})),
		"critic":       names(tools.ListToolsForChild()),
	} {
		if got := strings.Join(mock.firstOf(t, stage, 1).tools(), " "); got != want {
			t.Errorf("%s is offered\n  %s\nwant\n  %s", stage, got, want)
		}
	}
}

// Ten steps for the investigator, eight for the critic, the project's
// agent.max_steps for the coder. A stage that runs out of them ends the run,
// and nothing is applied.
func TestPipeline_StepLimits(t *testing.T) {
	look := func(c pipelineCall) *llm.CompleteResponse {
		return callTool("read", map[string]any{"path": fmt.Sprintf("f%d.txt", c.step)})
	}
	for _, tc := range []struct {
		stage string
		limit int
		mock  *pipelineLLM
	}{
		{"investigator", 10, &pipelineLLM{investigator: look}},
		{"coder", 24, &pipelineLLM{coder: look}},
		{"critic", 8, &pipelineLLM{
			coder: func(c pipelineCall) *llm.CompleteResponse {
				if c.step == 1 {
					return finalAnswer("", map[string]any{"type": "file.write_atomic", "path": "new.txt", "content": "new\n", "conditions": map[string]any{"must_not_exist": true}})
				}
				return nil
			},
			critic: look,
		}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			dir := pipelineProject(t)
			for i := 1; i <= 30; i++ {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), []byte("x\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			res := runPipelineApply(t, tc.mock, true)
			if res.err == nil || !strings.Contains(res.err.Error(), tc.stage) || !strings.Contains(res.err.Error(), "step limit") {
				t.Fatalf("err = %v, want the stage and its limit", res.err)
			}
			if got := len(tc.mock.calls[tc.stage]); got != tc.limit {
				t.Errorf("the %s took %d steps, want %d", tc.stage, got, tc.limit)
			}
			if _, ok := onDisk(t, dir, "new.txt"); ok {
				t.Error("a run whose critic never finished applied the change")
			}
		})
	}
}

// How the critic's answer is read: the JSON verdict, else the words, and no
// verdict at all as acceptance.
func TestPipeline_Verdicts(t *testing.T) {
	for _, tc := range []struct {
		name, answer string
		accept       bool
		critique     string
	}{
		{"accept", `{"status":"accept","reason":"fine"}`, true, "fine"},
		{"accept in capitals", `{"status":"Accept","reason":"fine"}`, true, "fine"},
		{"reject", `{"status":"reject","reason":"no tests","issues":["a","b"]}`, false, "no tests\na\nb"},
		{"reject without issues", `{"status":"reject","reason":"no tests"}`, false, "no tests"},
		{"the word accept", "Looks good. ACCEPT.", true, "Looks good. ACCEPT."},
		{"the word reject", "REJECT: no error handling", false, "REJECT: no error handling"},
		{"reject outweighs accept", "I would accept it, but REJECT overall", false, "I would accept it, but REJECT overall"},
		{"neither word", "the implementation is fine overall", false, "the implementation is fine overall"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := pipelineProject(t)
			mock := &pipelineLLM{critic: func(pipelineCall) *llm.CompleteResponse { return answerTask(tc.answer) }}
			res := runPipelineApply(t, mock, false, func() { pipelineMaxAttempts = 1 })
			if res.err != nil {
				t.Fatal(res.err)
			}
			if got := strings.Contains(res.stderr, "Critic accepted after 1 attempt(s)"); got != tc.accept {
				t.Errorf("accepted = %v, want %v:\n%s", got, tc.accept, res.stderr)
			}
			if got := strings.Contains(res.stderr, "WARNING: Critic did not accept after all attempts — using last Coder output"); got == tc.accept {
				t.Errorf("warned = %v:\n%s", got, res.stderr)
			}
			if got, _ := onDisk(t, dir, ".orchestra/critique_1.md"); got != tc.critique {
				t.Errorf("critique_1.md = %q, want %q", got, tc.critique)
			}
		})
	}
}

// A critic that ends without a word gave no reason to stop the change.
func TestPipeline_NoVerdictIsAcceptance(t *testing.T) {
	pipelineProject(t)
	mock := &pipelineLLM{critic: lookThenFinish}
	res := runPipelineApply(t, mock, false)
	if res.err != nil || !strings.Contains(res.stderr, "Critic accepted after 1 attempt(s)") {
		t.Fatalf("err = %v\n%s", res.err, res.stderr)
	}
}

// --pipeline-attempts bounds the Coder→Critic cycles; the last coder's output
// is used when the critic never accepts, with a warning.
func TestPipeline_AttemptsRunOut(t *testing.T) {
	for _, attempts := range []int{1, 2, 4} {
		dir := pipelineProject(t)
		mock := &pipelineLLM{
			coder: func(c pipelineCall) *llm.CompleteResponse {
				return finalAnswer("", map[string]any{"type": "file.write_atomic", "path": "out.txt",
					"content": fmt.Sprintf("version %d\n", c.attempt), "file_hash": "", "conditions": writeCondition(c)})
			},
			critic: func(c pipelineCall) *llm.CompleteResponse {
				return rejectWith(fmt.Sprintf("still wrong %d", c.attempt))
			},
		}
		res := runPipelineApply(t, mock, true, func() { pipelineMaxAttempts = attempts })
		if res.err != nil {
			t.Fatalf("attempts=%d: %v\n%s", attempts, res.err, res.stderr)
		}
		if got := mock.firstOf(t, "coder", attempts); got.attempt != attempts || len(mock.calls["critic"]) != attempts {
			t.Errorf("attempts=%d: the critic ran %d time(s)", attempts, len(mock.calls["critic"]))
		}
		if !strings.Contains(res.stderr, "[pipeline] WARNING: Critic did not accept after all attempts — using last Coder output") {
			t.Errorf("attempts=%d: no warning:\n%s", attempts, res.stderr)
		}
		if got, _ := onDisk(t, dir, "out.txt"); got != fmt.Sprintf("version %d\n", attempts) {
			t.Errorf("attempts=%d: out.txt = %q", attempts, got)
		}
		for i := 1; i <= attempts; i++ {
			if got, _ := onDisk(t, dir, fmt.Sprintf(".orchestra/critique_%d.md", i)); got != fmt.Sprintf("still wrong %d", i) {
				t.Errorf("attempts=%d: critique_%d.md = %q", attempts, i, got)
			}
		}
		if _, ok := onDisk(t, dir, fmt.Sprintf(".orchestra/critique_%d.md", attempts+1)); ok {
			t.Errorf("attempts=%d: one critique too many", attempts)
		}
	}
}

// writeCondition is what a whole-file patch of out.txt needs: the file does
// not exist at first, and a retry replaces the version it was handed.
func writeCondition(c pipelineCall) map[string]any {
	if c.attempt == 1 {
		return map[string]any{"must_not_exist": true}
	}
	return map[string]any{}
}

// The investigation is kept for the user to read, and usage.jsonl counts the
// calls of every stage.
func TestPipeline_ArtifactsAndUsage(t *testing.T) {
	dir := pipelineProject(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mock := &pipelineLLM{coder: func(c pipelineCall) *llm.CompleteResponse {
		if c.step == 1 {
			return finalAnswer("", map[string]any{"type": "file.search_replace", "path": "a.txt", "search": "old", "replace": "new"})
		}
		return nil
	}}
	res := runPipelineApply(t, mock, true)
	if res.err != nil {
		t.Fatalf("%v\n%s", res.err, res.stderr)
	}
	if got, _ := onDisk(t, dir, ".orchestra/investigation.md"); got != "FOUND: the bug is in a.txt" {
		t.Errorf("investigation.md = %q", got)
	}
	if got, _ := onDisk(t, dir, "a.txt"); got != "new\n" {
		t.Errorf("a.txt = %q", got)
	}
	plan := readPlan(t, dir)
	if plan.Query != "fix the bug" || planFiles(plan)["a.txt"] != "new\n" || len(plan.Patches) != 1 || plan.Patches[0].Path != "a.txt" {
		t.Errorf("plan.json = %+v", plan)
	}
	last := readLastResult(t, dir)
	if last.Mode != "pipeline" || !last.Applied || last.DryRun || strings.Join(last.ChangedFiles, ",") != "a.txt" || last.Steps != 3 {
		t.Errorf("last_result.json = %+v", last)
	}
	if got, _ := onDisk(t, dir, ".orchestra/diff.txt"); !strings.Contains(got, "a.txt") || !strings.Contains(got, "old") || !strings.Contains(got, "new") {
		t.Errorf("diff.txt = %q", got)
	}
	if !strings.Contains(res.stdout, "Changed files: a.txt") {
		t.Errorf("stdout = %s", res.stdout)
	}
	if got, _ := onDisk(t, dir, "a.txt.orchestra.bak"); got != "old\n" {
		t.Errorf("the backup = %q", got)
	}

	usage, _ := onDisk(t, dir, ".orchestra/usage.jsonl")
	var rec struct {
		Command string `json:"command"`
		Totals  struct {
			Calls int `json:"calls"`
		} `json:"totals"`
		Entries []struct {
			Provider, Model string
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(usage)), &rec); err != nil {
		t.Fatalf("usage.jsonl: %v\n%s", err, usage)
	}
	if rec.Command != "apply" || rec.Totals.Calls != 3 || len(rec.Entries) != 1 || rec.Entries[0].Model != "test-model" || rec.Entries[0].Provider != "openai" {
		t.Errorf("usage = %s", usage)
	}
}

// --trace-id puts the spans of that trace in front of the investigator and
// the critic, not the coder.
func TestPipeline_RuntimeEvidence(t *testing.T) {
	dir := pipelineProject(t)
	const trace = "aabb00112233445566778899aabb0011"
	if err := os.MkdirAll(filepath.Join(dir, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := ckg.NewStore(filepath.Join(dir, ".orchestra", "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.IngestTrace(context.Background(), ckg.TraceData{
		TraceID: trace, Service: "mysvc", StartedAt: time.Now(),
		Spans: []ckg.SpanData{{SpanID: "s1", Name: "handler.Create", Status: "ERROR", ErrorMsg: "nil pointer", CodeFile: "handler.go", CodeLineno: 42}},
	}); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()

	mock := &pipelineLLM{}
	res := runPipelineApply(t, mock, false, func() { pipelineTraceID = trace })
	if res.err != nil {
		t.Fatal(res.err)
	}
	for _, stage := range []string{"investigator", "critic"} {
		goal := mock.firstOf(t, stage, 1).goal()
		for _, want := range []string{"<runtime_evidence>", "Service: mysvc", trace, "handler.Create", "err: nil pointer", "handler.go:42", "</runtime_evidence>"} {
			if !strings.Contains(goal, want) {
				t.Errorf("%s: %q is missing:\n%s", stage, want, goal)
			}
		}
	}
	if goal := mock.firstOf(t, "investigator", 1).goal(); !strings.Contains(goal, "CKG-нодам") {
		t.Errorf("the investigator is not told what to do with the evidence:\n%s", goal)
	}
	if goal := mock.firstOf(t, "coder", 1).goal(); strings.Contains(goal, "runtime_evidence") {
		t.Errorf("the coder was handed the raw evidence:\n%s", goal)
	}

	// A trace nobody recorded is no evidence, and no error.
	mock = &pipelineLLM{}
	res = runPipelineApply(t, mock, false, func() { pipelineTraceID = "deadbeefdeadbeefdeadbeefdeadbeef" })
	if res.err != nil {
		t.Fatal(res.err)
	}
	if goal := mock.firstOf(t, "investigator", 1).goal(); strings.Contains(goal, "runtime_evidence") {
		t.Errorf("an unknown trace left something in the prompt:\n%s", goal)
	}
}

// The stream says which stage is speaking.
func TestPipeline_EventsNameTheirStage(t *testing.T) {
	pipelineProject(t)
	mock := &pipelineLLM{coder: func(c pipelineCall) *llm.CompleteResponse {
		if c.step == 1 {
			return writeFileCall("n.txt", "n\n")
		}
		return nil
	}}
	res := runPipelineApply(t, mock, false, func() { applyStream = true })
	if res.err != nil {
		t.Fatal(res.err)
	}
	if !strings.Contains(res.stderr, "[pipeline:coder]") {
		t.Errorf("stderr = %s", res.stderr)
	}
}

// The critic is told which files the coder changed.
func TestPipeline_TheCriticSeesThePatches(t *testing.T) {
	dir := pipelineProject(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mock := &pipelineLLM{coder: func(c pipelineCall) *llm.CompleteResponse {
		return finalAnswer("",
			map[string]any{"type": "file.search_replace", "path": "a.txt", "search": "old", "replace": "new"},
			map[string]any{"type": "file.write_atomic", "path": "b.txt", "content": "12345\n", "conditions": map[string]any{"must_not_exist": true}})
	}}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	goal := mock.firstOf(t, "critic", 1).goal()
	for _, want := range []string{"<proposed_changes>", "[search_replace] a.txt", "[write_atomic] b.txt (6 bytes)", "</proposed_changes>"} {
		if !strings.Contains(goal, want) {
			t.Errorf("the critic is not told %q:\n%s", want, goal)
		}
	}

	// A coder that changed nothing leaves no empty block.
	mock = &pipelineLLM{}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	if goal := mock.firstOf(t, "critic", 1).goal(); strings.Contains(goal, "proposed_changes") {
		t.Errorf("an empty block:\n%s", goal)
	}
}

// The coder's retry works on what its first attempt left: the files are there
// to read as it staged them.
func TestPipeline_ARetryStartsFromTheFirstAttempt(t *testing.T) {
	dir := pipelineProject(t)
	var seen string
	mock := &pipelineLLM{
		coder: func(c pipelineCall) *llm.CompleteResponse {
			switch {
			case c.attempt == 1 && c.step == 1:
				return writeFileCall("draft.txt", "first draft\n")
			case c.attempt == 2 && c.step == 1:
				return callTool("read", map[string]any{"path": "draft.txt"})
			case c.attempt == 2 && c.step == 2:
				for _, m := range c.req.Messages {
					if m.Role == llm.RoleTool {
						seen = m.Content
					}
				}
			}
			return nil
		},
		critic: func(c pipelineCall) *llm.CompleteResponse {
			if c.attempt == 1 {
				return rejectWith("not enough")
			}
			return nil
		},
	}
	if res := runPipelineApply(t, mock, false); res.err != nil {
		t.Fatal(res.err)
	}
	if !strings.Contains(seen, "first draft") {
		t.Errorf("the retry read %q", seen)
	}
	if _, ok := onDisk(t, dir, "draft.txt"); ok {
		t.Error("a preview wrote draft.txt")
	}
}

// Nothing is on disk before the run ends, whatever the coder works with.
func TestPipeline_NothingIsWrittenBeforeTheEnd(t *testing.T) {
	coders := map[string]func(pipelineCall) *llm.CompleteResponse{
		"final.patches": func(c pipelineCall) *llm.CompleteResponse {
			return finalAnswer("", map[string]any{"type": "file.write_atomic", "path": "out.txt", "content": "made\n", "conditions": map[string]any{"must_not_exist": true}})
		},
		"write": func(c pipelineCall) *llm.CompleteResponse {
			if c.step == 1 {
				return writeFileCall("out.txt", "made\n")
			}
			return nil
		},
	}
	for name, coder := range coders {
		for _, write := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s apply=%v", name, write), func(t *testing.T) {
				dir := pipelineProject(t)
				early := false
				mock := &pipelineLLM{coder: coder, critic: func(pipelineCall) *llm.CompleteResponse {
					_, early = onDisk(t, dir, "out.txt")
					return nil
				}}
				res := runPipelineApply(t, mock, write)
				if res.err != nil {
					t.Fatal(res.err)
				}
				if early {
					t.Error("out.txt was on disk while the critic was reading it")
				}
				if _, ok := onDisk(t, dir, "out.txt"); ok != write {
					t.Errorf("out.txt on disk after the run: %v", ok)
				}
				if got := planFiles(readPlan(t, dir))["out.txt"]; got != "made\n" {
					t.Errorf("plan.json does not carry out.txt: %q", got)
				}
				if write && !strings.Contains(res.stdout, "Changed files: out.txt") {
					t.Errorf("stdout = %s", res.stdout)
				}
			})
		}
	}
}

// What the run ends with is everything its attempts changed: a file only the
// first attempt touched is part of what the critic accepted.
func TestPipeline_ARetryKeepsTheFirstAttemptsFiles(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(fmt.Sprintf("apply=%v", write), func(t *testing.T) {
			dir := pipelineProject(t)
			mock := &pipelineLLM{
				coder: func(c pipelineCall) *llm.CompleteResponse {
					if c.step == 1 {
						return writeFileCall(fmt.Sprintf("file%d.txt", c.attempt), "x\n")
					}
					return nil
				},
				critic: func(c pipelineCall) *llm.CompleteResponse {
					if c.attempt == 1 {
						return rejectWith("file2.txt is missing")
					}
					return nil
				},
			}
			if res := runPipelineApply(t, mock, write); res.err != nil {
				t.Fatal(res.err)
			}
			files := planFiles(readPlan(t, dir))
			for _, f := range []string{"file1.txt", "file2.txt"} {
				if files[f] != "x\n" {
					t.Errorf("plan.json lacks %s: %v", f, files)
				}
				if _, ok := onDisk(t, dir, f); ok != write {
					t.Errorf("%s on disk: %v", f, ok)
				}
			}
		})
	}
}

// The one write at the end comes minutes after the coder read the files. A
// file the user saved in between is theirs: the run is refused as stale, and
// writes none of its files rather than half of them.
func TestPipeline_AFileTheUserChangedMeanwhileIsKept(t *testing.T) {
	for name, users := range map[string]string{"edited": "a.txt", "created": "new.txt"} {
		t.Run(name, func(t *testing.T) {
			dir := pipelineProject(t)
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			mock := &pipelineLLM{
				coder: func(c pipelineCall) *llm.CompleteResponse {
					if c.step == 1 {
						return writeFileCall("new.txt", "made\n")
					}
					return finalAnswer("", map[string]any{"type": "file.search_replace", "path": "a.txt", "search": "old", "replace": "new"})
				},
				critic: func(pipelineCall) *llm.CompleteResponse {
					if err := os.WriteFile(filepath.Join(dir, users), []byte("the user's\n"), 0o600); err != nil {
						t.Error(err)
					}
					return nil
				},
			}
			res := runPipelineApply(t, mock, true)
			if res.err == nil {
				t.Error("the run wrote over what the user saved")
			}
			want := map[string]string{"a.txt": "old\n", "new.txt": ""}
			want[users] = "the user's\n"
			for f, content := range want {
				if got, _ := onDisk(t, dir, f); got != content {
					t.Errorf("%s = %q, want %q", f, got, content)
				}
			}
			// The work is not lost: plan.json has it.
			if files := planFiles(readPlan(t, dir)); files["a.txt"] != "new\n" || files["new.txt"] != "made\n" {
				t.Errorf("plan.json = %v", files)
			}
		})
	}
}

// Without --apply the run is a preview, and it shows what it would write: the
// plan had the edits, while the summary said that no file changed and diff.txt
// was empty.
func TestPipeline_APreviewShowsItsEdits(t *testing.T) {
	dir := pipelineProject(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mock := &pipelineLLM{coder: func(c pipelineCall) *llm.CompleteResponse {
		if c.step == 1 {
			return finalAnswer("", map[string]any{"type": "file.search_replace", "path": "a.txt", "search": "old", "replace": "new"})
		}
		return nil
	}}
	res := runPipelineApply(t, mock, false)
	if res.err != nil {
		t.Fatalf("%v\n%s", res.err, res.stderr)
	}
	if got, _ := onDisk(t, dir, "a.txt"); got != "old\n" {
		t.Errorf("a preview wrote a.txt: %q", got)
	}
	if got, _ := onDisk(t, dir, ".orchestra/diff.txt"); !strings.Contains(got, "a.txt") || !strings.Contains(got, "new") {
		t.Errorf("diff.txt = %q", got)
	}
	if !strings.Contains(res.stdout, "a.txt") {
		t.Errorf("stdout = %s", res.stdout)
	}
	if last := readLastResult(t, dir); last.Applied || !last.DryRun || strings.Join(last.ChangedFiles, ",") != "a.txt" {
		t.Errorf("last_result.json = %+v", last)
	}
}
