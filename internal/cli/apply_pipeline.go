package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/skillrun"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/internal/workflow/catalog"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// The stages of the built-in pipeline that --pipeline knows by id: whose
// answers it keeps as files, and whose verdict it reports. A workflow that
// takes the built-in's place gets the same for the ids it keeps.
const (
	pipelineInvestigator = "investigator"
	pipelineCritic       = "critic"

	defaultPipelineAttempts = 2
)

// runPipeline runs the workflow called pipeline: the built-in Investigator →
// Coder → Critic, or the file the project or the user put in its place.
//
// Its stages only stage, --apply or not: what the coder's attempts came to is
// written once, after the critic is done.
func (r *applyRun) runPipeline(ctx context.Context, out *applyOutcome) error {
	out.mode = "pipeline"
	cfg := r.cfg

	w, err := catalog.Load(cfg.ProjectRoot, catalog.Pipeline)
	if err != nil {
		return err
	}
	if !w.BuiltIn {
		fmt.Fprintf(os.Stderr, "[pipeline] running %s in place of the built-in one\n", w.Source)
	}
	// The file's own bound holds unless the flag was given.
	if w.BuiltIn || r.attemptsGiven {
		boundPipelineAttempts(w.Workflow, pipelineMaxAttempts)
	}

	runner, err := tools.NewRunner(cfg.ProjectRoot, cliRunnerOptions(cfg, true, r.allowBrowser))
	if err != nil {
		return err
	}
	defer runner.Close()

	// No consent is passed on: --allow-exec and --allow-web are the direct
	// path's, and no stage was ever offered a command or the web.
	stages, err := stageConfig(cfg, w, runner, r.usage, tools.Capabilities{})
	if err != nil {
		return err
	}
	stages.ProviderLabel = providerLabelFor(cfg, applyProvider)
	stages.Debug = debugMode
	stages.OnStageEvent = pipelineEvents()

	res, err := workflow.Run(ctx, w.Workflow, skillrun.New(stages), w.MarkersFor, workflow.RunOptions{
		Arguments:       r.query,
		RuntimeEvidence: runtimeEvidence(ctx, runner, pipelineTraceID),
		OnStageDone: func(stageID string, attempt int, output, _, _ string) {
			switch stageID {
			case pipelineInvestigator:
				savePipelineArtifact(cfg.ProjectRoot, "investigation.md", output)
			case pipelineCritic:
				savePipelineArtifact(cfg.ProjectRoot, fmt.Sprintf("critique_%d.md", attempt), output)
			}
		},
	})
	if err != nil {
		return fmt.Errorf("pipeline: %w", err)
	}

	out.plan = newPlanArtifact(r.query, time.Now())
	critiques := 0
	for _, s := range res.StagesExecuted {
		out.steps += s.Outcome.Steps
		out.plan.Patches = append(out.plan.Patches, s.Outcome.Patches...)
		if s.StageID == pipelineCritic {
			critiques++
		}
	}
	switch {
	case len(res.Exhausted) > 0:
		fmt.Fprintln(os.Stderr, "[pipeline] WARNING: Critic did not accept after all attempts — using last Coder output")
	case critiques > 0:
		fmt.Fprintf(os.Stderr, "[pipeline] Critic accepted after %d attempt(s)\n", critiques)
	}

	// Everything the attempts staged, one on top of the other: a file only the
	// first attempt touched is part of what the critic accepted.
	out.plan.Ops = runner.StagedOps(ctx)
	if out.applyResp, err = applyStaged(ctx, runner, r.dryRun, r.backup); err != nil {
		return fmt.Errorf("pipeline apply: %w", err)
	}
	return nil
}

// applyStaged writes what the runner's turn has staged, once, or with dryRun
// says what that would change; nil when there is nothing.
func applyStaged(ctx context.Context, runner *tools.Runner, dryRun, backup bool) (*tools.FSApplyOpsResponse, error) {
	staged := runner.StagedOps(ctx)
	if len(staged) == 0 {
		return nil, nil
	}
	return runner.FSApplyOps(ctx, tools.FSApplyOpsRequest{Ops: staged, DryRun: dryRun, Backup: backup})
}

// boundPipelineAttempts makes n the number of Coder→Critic cycles; the flag's
// default when n is no bound.
func boundPipelineAttempts(w *workflow.Workflow, n int) {
	if n <= 0 {
		n = defaultPipelineAttempts
	}
	for i := range w.Stages {
		if w.Stages[i].ID == pipelineCritic {
			w.Stages[i].MaxAttempts = n
		}
	}
}

// pipelineEvents prints the stages' streams, a header where another stage
// begins to speak; nil when nothing is to be printed.
func pipelineEvents() func(stageID string, ev agent.AgentEvent) {
	render := buildCLIRenderer()
	if render == nil {
		return nil
	}
	var mu sync.Mutex // the stages of a project's own pipeline may run side by side
	var speaking string
	return func(stageID string, ev agent.AgentEvent) {
		mu.Lock()
		defer mu.Unlock()
		if stageID != speaking {
			fmt.Fprintf(os.Stderr, "\n[pipeline:%s]\n", stageID)
			speaking = stageID
		}
		render(ev)
	}
}

// savePipelineArtifact keeps a stage's answer under .orchestra/ for the user to
// read. The run does not need it, so failing to write it is no error.
func savePipelineArtifact(projectRoot, name, content string) {
	dir := filepath.Join(projectRoot, ".orchestra")
	_ = os.MkdirAll(dir, 0o755)
	_ = fsutil.AtomicWriteFile(filepath.Join(dir, name), []byte(content), 0o644)
}

// runtimeEvidence is the spans of --trace-id as a <runtime_evidence> block: put
// in front of the stages rather than left to the model to ask for. Empty when
// no trace was named or nobody recorded it.
func runtimeEvidence(ctx context.Context, runner *tools.Runner, traceID string) string {
	if traceID == "" {
		return ""
	}
	resp, err := runner.RuntimeQuery(ctx, tools.RuntimeQueryRequest{TraceID: traceID})
	if err != nil {
		return ""
	}
	return formatRuntimeEvidence(resp)
}

func formatRuntimeEvidence(resp *tools.RuntimeQueryResponse) string {
	if resp == nil || len(resp.Spans) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<runtime_evidence>\n")
	if resp.Service != "" {
		fmt.Fprintf(&b, "Service: %s | Trace: %s\n\n", resp.Service, resp.TraceID)
	}
	for _, s := range resp.Spans {
		fmt.Fprintf(&b, "[%s] %s", s.Status, s.Name)
		if s.NodeFQN != "" {
			fmt.Fprintf(&b, " → CKG:%s", s.NodeFQN)
		}
		if s.ErrorMsg != "" {
			fmt.Fprintf(&b, " | err: %s", s.ErrorMsg)
		}
		if s.CodeFile != "" {
			fmt.Fprintf(&b, " | %s", s.CodeFile)
			if s.CodeLineno > 0 {
				fmt.Fprintf(&b, ":%d", s.CodeLineno)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("</runtime_evidence>")
	return b.String()
}
