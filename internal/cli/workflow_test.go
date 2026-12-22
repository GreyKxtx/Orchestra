package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// workflowFlags puts the flags of `workflow run` back after the test.
func workflowFlags(t *testing.T, mock llm.Client, write bool) {
	t.Helper()
	orig := []bool{workflowApplyFlag, workflowAllowExecFlag, workflowAllowWebFlag, workflowAllowBrowserFlag}
	t.Cleanup(func() {
		workflowApplyFlag, workflowAllowExecFlag, workflowAllowWebFlag, workflowAllowBrowserFlag = orig[0], orig[1], orig[2], orig[3]
	})
	workflowApplyFlag, workflowAllowExecFlag, workflowAllowWebFlag, workflowAllowBrowserFlag = write, false, false, false
	SetTestClient(mock)
	t.Cleanup(ResetTestClient)
}

func writeProjectFile(t *testing.T, dir, name, body string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The built-in workflow is in the list, marked, beside the project's own.
func TestWorkflowList_ShowsTheBuiltIn(t *testing.T) {
	dir := pipelineProject(t)
	writeProjectFile(t, dir, ".orchestra/workflows/mine.yaml", "name: mine\ndescription: ours\nstages:\n  - id: a\n    skill: x\n")
	out, _ := captureBoth(t, func() {
		if err := runWorkflowList(workflowListCmd, nil); err != nil {
			t.Error(err)
		}
	})
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "pipeline ") != strings.Contains(line, "Built in") {
			t.Errorf("line %q", line)
		}
	}
	if !strings.Contains(out, "pipeline ") || !strings.Contains(out, "mine ") {
		t.Errorf("list = %s", out)
	}

	out, _ = captureBoth(t, func() {
		if err := runWorkflowShow(workflowShowCmd, []string{"pipeline"}); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"Source: built-in", "investigator → skill=pipeline-investigator (max_steps=10)", "on_exhausted=accept"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
}

// `workflow run pipeline --apply` keeps the promise of --pipeline: nothing is
// on disk while the critic reads, and all of it is once the critic accepted.
func TestWorkflowRun_TheBuiltInAppliesAtItsEnd(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(fmt.Sprintf("apply=%v", write), func(t *testing.T) {
			dir := pipelineProject(t)
			early := false
			mock := &pipelineLLM{
				coder: func(c pipelineCall) *llm.CompleteResponse {
					if c.step == 1 {
						return writeFileCall("out.txt", "made\n")
					}
					return nil
				},
				critic: func(pipelineCall) *llm.CompleteResponse {
					_, early = onDisk(t, dir, "out.txt")
					return nil
				},
			}
			workflowFlags(t, mock, write)
			stdout, stderr := captureBoth(t, func() {
				if err := runWorkflowRun(workflowRunCmd, []string{"pipeline", "fix", "the", "bug"}); err != nil {
					t.Error(err)
				}
			})
			if early {
				t.Error("out.txt was on disk while the critic was reading it")
			}
			if _, ok := onDisk(t, dir, "out.txt"); ok != write {
				t.Errorf("out.txt on disk after the run: %v", ok)
			}
			if strings.Contains(stderr, "changed files: out.txt") != write {
				t.Errorf("stderr = %s", stderr)
			}
			if strings.TrimSpace(stdout) != "looks right" {
				t.Errorf("stdout = %q, want the critic's reason", stdout)
			}
		})
	}
}

// A workflow of the project's own keeps writing as it goes, so a later stage
// can build or commit what an earlier one wrote.
func TestWorkflowRun_AProjectsWorkflowAppliesAsItGoes(t *testing.T) {
	dir := pipelineProject(t)
	writeProjectFile(t, dir, ".orchestra/skills/scribe.md", "---\nname: scribe\ndescription: x\ntools: [write]\n---\nWrite.\n")
	writeProjectFile(t, dir, ".orchestra/skills/reader.md", "---\nname: reader\ndescription: x\n---\nRead.\n")
	writeProjectFile(t, dir, ".orchestra/workflows/two.yaml", "name: two\nstages:\n  - id: write\n    skill: scribe\n  - id: read\n    skill: reader\n    depends_on: [write]\n")
	found := false
	mock := &pipelineLLM{
		coder: func(c pipelineCall) *llm.CompleteResponse {
			if c.step == 1 {
				return writeFileCall("out.txt", "made\n")
			}
			return finalAnswer("wrote it")
		},
		critic: func(pipelineCall) *llm.CompleteResponse {
			_, found = onDisk(t, dir, "out.txt")
			return answerTask("read it")
		},
	}
	workflowFlags(t, mock, true)
	captureBoth(t, func() {
		if err := runWorkflowRun(workflowRunCmd, []string{"two", "go"}); err != nil {
			t.Error(err)
		}
	})
	if !found {
		t.Error("the second stage did not find out.txt on disk")
	}
}

// A project may put its own file in the built-in pipeline's place: --pipeline
// runs it, says so, and leaves its bound alone unless the flag is given.
func TestPipeline_AProjectsOwnFile(t *testing.T) {
	for _, flag := range []string{"", "1"} {
		t.Run("attempts="+flag, func(t *testing.T) {
			dir := pipelineProject(t)
			writeProjectFile(t, dir, ".orchestra/workflows/pipeline.yaml", `name: pipeline
stages:
  - id: coder
    skill: pipeline-coder
    inputs: ["OURS: $ARGUMENTS"]
  - id: critic
    skill: pipeline-critic
    depends_on: [coder]
    verdict: true
    loop_until_marker: "## ACCEPTED"
    on_marker: {"## REJECTED": "redo:coder"}
    max_attempts: 3
    on_exhausted: accept
`)
			mock := &pipelineLLM{critic: func(pipelineCall) *llm.CompleteResponse { return rejectWith("no") }}
			want := 3
			if flag != "" {
				want = 1
				f := applyCmd.Flags().Lookup("pipeline-attempts")
				t.Cleanup(func() { f.Changed = false })
			}
			res := runPipelineApply(t, mock, false, func() {
				if flag != "" {
					if err := applyCmd.Flags().Set("pipeline-attempts", flag); err != nil {
						t.Error(err)
					}
				}
			})
			if res.err != nil {
				t.Fatal(res.err)
			}
			if len(mock.calls["investigator"]) != 0 || !strings.Contains(mock.firstOf(t, "coder", 1).goal(), "OURS: fix the bug") {
				t.Error("the project's own pipeline was not run")
			}
			if len(mock.calls["critic"]) != want {
				t.Errorf("the critic ran %d time(s), want %d", len(mock.calls["critic"]), want)
			}
			if !strings.Contains(res.stderr, "pipeline.yaml in place of the built-in one") {
				t.Errorf("stderr = %s", res.stderr)
			}
		})
	}
}

// Only what the critic gives through task_result is its verdict. Closing words
// are kept for the user to read and stop nothing.
func TestPipeline_ClosingWordsAreNoVerdict(t *testing.T) {
	dir := pipelineProject(t)
	mock := &pipelineLLM{critic: func(c pipelineCall) *llm.CompleteResponse {
		if c.step == 1 {
			return callTool("ls", map[string]any{})
		}
		return finalAnswer("Fine: the parser now rejects empty input.")
	}}
	res := runPipelineApply(t, mock, false)
	if res.err != nil || !strings.Contains(res.stderr, "Critic accepted after 1 attempt(s)") {
		t.Fatalf("err = %v\n%s", res.err, res.stderr)
	}
	if got, _ := onDisk(t, dir, ".orchestra/critique_1.md"); got != "Fine: the parser now rejects empty input." {
		t.Errorf("critique_1.md = %q", got)
	}
}

func TestFormatRuntimeEvidence(t *testing.T) {
	if got := formatRuntimeEvidence(nil) + formatRuntimeEvidence(&tools.RuntimeQueryResponse{TraceID: "t"}); got != "" {
		t.Errorf("no spans are no evidence, got %q", got)
	}
	got := formatRuntimeEvidence(&tools.RuntimeQueryResponse{TraceID: "trace-1", Service: "api", Spans: []tools.RuntimeSpanResult{
		{Status: "ERROR", Name: "handler.Create", NodeFQN: "github.com/foo/bar.Create", ErrorMsg: "nil pointer dereference", CodeFile: "handler.go", CodeLineno: 42},
		{Status: "OK", Name: "db.Query", CodeFile: "db.go"},
	}})
	want := "<runtime_evidence>\nService: api | Trace: trace-1\n\n" +
		"[ERROR] handler.Create → CKG:github.com/foo/bar.Create | err: nil pointer dereference | handler.go:42\n" +
		"[OK] db.Query | db.go\n</runtime_evidence>"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A stage that fails leaves nothing behind when the workflow applies at its end.
func TestWorkflowRun_AFailedBuiltInWritesNothing(t *testing.T) {
	dir := pipelineProject(t)
	mock := &pipelineLLM{
		coder: func(c pipelineCall) *llm.CompleteResponse {
			if c.step == 1 {
				return writeFileCall("out.txt", "made\n")
			}
			return nil
		},
		critic: func(c pipelineCall) *llm.CompleteResponse {
			return callTool("read", map[string]any{"path": fmt.Sprintf("f%d.txt", c.step)})
		},
	}
	workflowFlags(t, mock, true)
	var err error
	captureBoth(t, func() {
		err = runWorkflowRun(workflowRunCmd, []string{"pipeline", "fix it"})
	})
	if err == nil || !strings.Contains(err.Error(), "critic") {
		t.Fatalf("err = %v, want the critic's", err)
	}
	if _, ok := onDisk(t, dir, "out.txt"); ok {
		t.Error("a workflow that failed wrote out.txt")
	}
}

// A bound that bounds nothing is the flag's default, not a run without end.
func TestPipeline_AttemptsOfZeroAreTheDefault(t *testing.T) {
	pipelineProject(t)
	mock := &pipelineLLM{critic: func(pipelineCall) *llm.CompleteResponse { return rejectWith("no") }}
	if res := runPipelineApply(t, mock, false, func() { pipelineMaxAttempts = 0 }); res.err != nil {
		t.Fatal(res.err)
	}
	if len(mock.calls["critic"]) != 2 {
		t.Errorf("the critic ran %d time(s), want 2", len(mock.calls["critic"]))
	}
}
