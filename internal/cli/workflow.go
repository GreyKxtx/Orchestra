package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/hooks"
	"github.com/orchestra/orchestra/internal/skillrun"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/usage"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/internal/workflow/catalog"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
	"github.com/spf13/cobra"
)

var workflowCmd = &cobra.Command{
	Use:   "workflow",
	Short: "Manage and run multi-stage skill workflows",
	Long:  "Workflows orchestrate skills as a DAG with completion-marker routing.\nDefined as YAML files in .orchestra/workflows/ (project) or ~/.orchestra/workflows/ (user); some are built in.",
}

var workflowListCmd = &cobra.Command{
	Use:   "list",
	Short: "List discovered workflows",
	RunE:  runWorkflowList,
}

var workflowShowCmd = &cobra.Command{
	Use:   "show <name>",
	Short: "Print a workflow's structure",
	Args:  cobra.ExactArgs(1),
	RunE:  runWorkflowShow,
}

var workflowRunCmd = &cobra.Command{
	Use:   "run <name> [arguments...]",
	Short: "Execute a workflow",
	Args:  cobra.MinimumNArgs(1),
	RunE:  runWorkflowRun,
}

var (
	workflowApplyFlag        bool
	workflowAllowExecFlag    bool
	workflowAllowWebFlag     bool
	workflowAllowBrowserFlag bool
)

func init() {
	workflowRunCmd.Flags().BoolVar(&workflowApplyFlag, "apply", false, "Allow workflow stages to write files (default: dry-run; ops are staged in-memory)")
	workflowRunCmd.Flags().BoolVar(&workflowAllowExecFlag, "allow-exec", false, "Allow bash/git.commit/git.push in workflow stages (DANGEROUS)")
	workflowRunCmd.Flags().BoolVar(&workflowAllowWebFlag, "allow-web", false, "Allow webfetch/websearch in workflow stages")
	workflowRunCmd.Flags().BoolVar(&workflowAllowBrowserFlag, "allow-browser", false, "Allow browser.* tools in workflow stages")
	workflowCmd.AddCommand(workflowListCmd, workflowShowCmd, workflowRunCmd)
	rootCmd.AddCommand(workflowCmd)
}

func loadWorkflowConfig(cwd string) (*config.ProjectConfig, error) {
	cfg, err := config.Load(filepath.Join(cwd, ".orchestra.yml"))
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w (run 'orchestra init' first)", err)
	}
	return cfg, nil
}

func loadWorkflows(cwd string) ([]*workflow.Workflow, error) {
	cfg, err := loadWorkflowConfig(cwd)
	if err != nil {
		return nil, err
	}
	return catalog.Discover(cfg.ProjectRoot)
}

func runWorkflowList(cmd *cobra.Command, args []string) error {
	cwd, _ := os.Getwd()
	ws, err := loadWorkflows(cwd)
	if err != nil {
		return err
	}
	fmt.Printf("%-20s  %s\n", "NAME", "DESCRIPTION")
	for _, w := range ws {
		desc := w.Description
		if desc == "" {
			desc = fmt.Sprintf("%d stage(s)", len(w.Stages))
		}
		fmt.Printf("%-20s  %s\n", w.Name, desc)
	}
	return nil
}

func runWorkflowShow(cmd *cobra.Command, args []string) error {
	cwd, _ := os.Getwd()
	ws, err := loadWorkflows(cwd)
	if err != nil {
		return err
	}
	w := workflow.Find(ws, args[0])
	if w == nil {
		return fmt.Errorf("workflow %q not found", args[0])
	}
	fmt.Printf("Workflow: %s\n", w.Name)
	if w.Description != "" {
		fmt.Printf("Description: %s\n", w.Description)
	}
	fmt.Printf("Source: %s\n\n", w.Source)
	order, err := workflow.TopoSort(w)
	if err != nil {
		return err
	}
	fmt.Println("Stages (topological order):")
	for i, id := range order {
		var stage *workflow.Stage
		for j := range w.Stages {
			if w.Stages[j].ID == id {
				stage = &w.Stages[j]
				break
			}
		}
		extras := []string{}
		if stage.Parallel > 1 {
			extras = append(extras, fmt.Sprintf("parallel=%d", stage.Parallel))
		}
		if stage.LoopUntilMarker != "" {
			extras = append(extras, fmt.Sprintf("loop_until=%q", stage.LoopUntilMarker))
		}
		if stage.MaxAttempts > 0 {
			extras = append(extras, fmt.Sprintf("max_attempts=%d", stage.MaxAttempts))
		}
		if stage.OnExhausted != "" {
			extras = append(extras, "on_exhausted="+stage.OnExhausted)
		}
		if stage.MaxSteps > 0 {
			extras = append(extras, fmt.Sprintf("max_steps=%d", stage.MaxSteps))
		}
		extraStr := ""
		if len(extras) > 0 {
			extraStr = " (" + strings.Join(extras, ", ") + ")"
		}
		depStr := ""
		if len(stage.DependsOn) > 0 {
			depStr = " ← " + strings.Join(stage.DependsOn, ", ")
		}
		fmt.Printf("  %d. %s → skill=%s%s%s\n", i+1, stage.ID, stage.Skill, extraStr, depStr)
	}
	return nil
}

func runWorkflowRun(cmd *cobra.Command, args []string) error {
	cwd, _ := os.Getwd()
	cfg, err := loadWorkflowConfig(cwd)
	if err != nil {
		return err
	}
	w, err := catalog.Load(cfg.ProjectRoot, args[0])
	if err != nil {
		return err
	}
	arguments := strings.TrimSpace(strings.Join(args[1:], " "))
	if arguments == "" {
		return fmt.Errorf("workflow %q: missing arguments (the user task)", w.Name)
	}

	caps := tools.Capabilities{
		Exec:    workflowAllowExecFlag || (cfg.Exec.Confirm != nil && !*cfg.Exec.Confirm),
		Web:     workflowAllowWebFlag,
		Browser: workflowAllowBrowserFlag,
	}
	// Stages of a run that applies write to disk as they go, unless the
	// workflow asks for one apply at its end: then they stage.
	applyAtEnd := workflowApplyFlag && w.Apply == workflow.ApplyAtEnd
	opts, err := cliRunnerOptions(cfg, !workflowApplyFlag || applyAtEnd, caps.Browser)
	if err != nil {
		return err
	}
	runner, err := tools.NewRunner(cfg.ProjectRoot, opts)
	if err != nil {
		return err
	}
	defer runner.Close()
	keepRecords(runner, cfg)
	runner.SetAppliesAtEnd(applyAtEnd)

	usageTracker := newUsageTracker("workflow:"+w.Name, cfg)
	stages, err := stageConfig(cfg, w, runner, usageTracker, caps)
	if err != nil {
		return err
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	startedAt := time.Now()
	res, runErr := workflow.Run(ctx, w.Workflow, skillrun.New(stages), w.MarkersFor, workflow.RunOptions{
		Arguments: arguments,
		OnStageStart: func(stageID string, attempt int) {
			fmt.Fprintf(os.Stderr, "[workflow:%s] → stage %s (attempt %d)\n", w.Name, stageID, attempt)
		},
		OnStageDone: func(stageID string, attempt int, output, marker, nextAction string) {
			markerStr := marker
			if markerStr == "" {
				markerStr = "(no marker)"
			}
			fmt.Fprintf(os.Stderr, "[workflow:%s] ← stage %s done: marker=%s, action=%s, %dB out\n",
				w.Name, stageID, markerStr, nextAction, len(output))
		},
	})
	finalizeUsage(usageTracker, cfg)
	if res == nil {
		return runErr
	}
	fmt.Fprintf(os.Stderr, "\n[workflow:%s] finished in %s (%d stage invocation(s))\n",
		w.Name, time.Since(startedAt).Round(time.Millisecond), len(res.StagesExecuted))

	if runErr != nil {
		if res.FailureReason != "" {
			fmt.Fprintf(os.Stderr, "[workflow:%s] FAILED: %s\n", w.Name, res.FailureReason)
		}
		return runErr
	}
	for _, id := range res.Exhausted {
		fmt.Fprintf(os.Stderr, "[workflow:%s] WARNING: stage %s ran out of attempts; went on with its last answer\n", w.Name, id)
	}
	if applyAtEnd {
		resp, removed, err := runner.ApplyStaged(ctx, false, true)
		if err != nil {
			return fmt.Errorf("workflow %q: apply: %w", w.Name, err)
		}
		agent.RunOwedHooks(ctx, runner, stages.HooksRunner, resp)
		if resp != nil {
			fmt.Fprintf(os.Stderr, "[workflow:%s] changed files: %s\n", w.Name, strings.Join(resp.ChangedFiles, ", "))
		}
		if len(removed) > 0 {
			fmt.Fprintf(os.Stderr, "[workflow:%s] deleted: %s\n", w.Name, strings.Join(removed, ", "))
		}
	}

	// Print the final stage's output to stdout so the user sees the actual result.
	if text := res.Outputs[res.FinalStage]; text != "" {
		fmt.Println(text)
	}
	return nil
}

// stageConfig is what the stages of a workflow started at a terminal run with
// — workflow run and apply --pipeline: the project's client, or the one a test
// injected, its hooks, its compaction model, and caps for consent.
func stageConfig(cfg *config.ProjectConfig, w *catalog.Runnable, runner *tools.Runner, spent *usage.Tracker, caps tools.Capabilities) (skillrun.Config, error) {
	client, injected := getTestLLMClient(), true
	if client == nil {
		c, _, err := app.ClientFor(cfg, "", "", llm.NewLogger(cfg.ProjectRoot))
		if err != nil {
			return skillrun.Config{}, err
		}
		client, injected = c, false
	}
	validator, err := schema.NewValidator()
	if err != nil {
		return skillrun.Config{}, err
	}
	logger := llm.LoggerOf(client)
	compaction, compactionTokens := compactionClientFor(cfg, logger)
	out := skillrun.Config{
		Cfg:                     cfg,
		Skills:                  w.Skills,
		Refs:                    w.Refs,
		Client:                  client,
		FixedClient:             injected,
		Validator:               validator,
		Runner:                  runner,
		AgentLogger:             logger,
		CompactionClient:        compaction,
		CompactionContextTokens: compactionTokens,
		AllowExec:               caps.Exec,
		AllowWeb:                caps.Web,
		AllowBrowser:            caps.Browser,
	}
	if spent != nil {
		out.UsageTracker = spent
	}
	if hr := hooks.New(cfg.Hooks, cfg.ProjectRoot); hr != nil {
		out.HooksRunner = hr
	}
	return out, nil
}
