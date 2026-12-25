package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/agent/guard"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/execshell"
	"github.com/orchestra/orchestra/internal/gotool"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/exec"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/llm"
)

const workerVerifyBuildTimeout = 90 * time.Second

// WorkerVerifyCheck is one deterministic post-worker check.
type WorkerVerifyCheck struct {
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	Skip   bool   `json:"skip,omitempty"`
	// NotApproved: a command the access level leaves to the person, who did
	// not allow it, or one a permission rule denies. It comes with Skip: neither passed nor failed.
	NotApproved bool `json:"not_approved,omitempty"`
}

// WorkerVerifyReport aggregates verifier output for the Lead.
type WorkerVerifyReport struct {
	Passed bool                `json:"passed"`
	Checks []WorkerVerifyCheck `json:"checks"`
}

func (r WorkerVerifyReport) Summary() string {
	if r.Passed {
		return "verification passed"
	}
	var b strings.Builder
	b.WriteString("verification failed:")
	for _, c := range r.Checks {
		if c.Skip || c.OK {
			continue
		}
		fmt.Fprintf(&b, "\n- %s", c.Name)
		if c.Path != "" {
			fmt.Fprintf(&b, " (%s)", c.Path)
		}
		if c.Detail != "" {
			fmt.Fprintf(&b, ": %s", strings.TrimSpace(c.Detail))
		}
	}
	return strings.TrimSpace(b.String())
}

// ParseWorkerTaskResult extracts status and primary path from task_result content.
func ParseWorkerTaskResult(raw string) (status, path string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !json.Valid([]byte(raw)) {
		return "", ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "", ""
	}
	if s, ok := m["status"].(string); ok {
		status = strings.ToLower(strings.TrimSpace(s))
	}
	if p, ok := m["path"].(string); ok {
		path = strings.TrimSpace(p)
	}
	return status, path
}

func workerTaskResultSuccess(raw string) bool {
	st, _ := ParseWorkerTaskResult(raw)
	if st == "" || st == "success" || st == "ok" || st == "done" {
		return true
	}
	return false
}

// workerOutcomeSucceeded reads a worker result after the runtime has wrapped
// it. workerTaskResultSuccess reads the worker's own answer, and to it
// "verified_success" is an unknown status — so every consumer of the final
// result that used it (doc debt among them) saw a verified worker as failed.
func workerOutcomeSucceeded(raw string) bool {
	st, _ := ParseWorkerTaskResult(raw)
	switch st {
	case "verified_success":
		return true
	case "verification_failed", "llm_verification_failed", "needs_review", "no_changes", "no_result", statusIncomplete:
		return false
	}
	return workerTaskResultSuccess(raw)
}

// CollectEditedPaths returns unique relative paths touched by edit/write in history.
func CollectEditedPaths(hist []llm.Message, primaryPath string) []string {
	seen := make(map[string]struct{})
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		p = filepath.ToSlash(p)
		p = strings.TrimPrefix(p, "./")
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
		}
	}
	for _, m := range hist {
		if m.Role != llm.RoleAssistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			name := strings.ToLower(strings.TrimSpace(tc.Function.Name))
			if name != "edit" && name != "write" {
				continue
			}
			add(guard.ExtractWriteOrEditPath(json.RawMessage(tc.Function.Arguments)))
		}
	}
	add(primaryPath)
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	return out
}

// WorkerVerifyOptions widens the deterministic DoD beyond LSP + build
// (spec §5.4, checklist 23): affected Go tests and frontend typecheck.
type WorkerVerifyOptions struct {
	AffectedTests     bool
	FrontendTypecheck bool
	// AllowExec is the turn's exec consent. `go test` runs the code the
	// worker just wrote and `tsc` is a program of the project's own, so they
	// need the same consent as bash; without it they are reported skipped.
	// `go build` only compiles and runs either way.
	AllowExec bool
}

// place is where a worker's checks run: the folder its edits are in, and the
// environment its own commands get. A check without a variable the worker had
// (exec.env_passthrough) fails work that is right.
type place struct {
	root string
	env  []string
}

func placeAt(ctx context.Context, runner *tools.Runner, root string, inShadow bool) place {
	if inShadow {
		return place{root: root, env: runner.ShadowCommandEnv(ctx)}
	}
	return place{root: root, env: runner.CommandEnv()}
}

func (at place) run(ctx context.Context, timeout time.Duration, req exec.RunRequest) (*exec.RunResponse, error) {
	req.Env = at.env
	return exec.Run(ctx, at.root, timeout, 32*1024, req)
}

// VerifyWorkerOutcome runs deterministic checks before Lead sees worker success.
func VerifyWorkerOutcome(ctx context.Context, runner *tools.Runner, paths []string, opts WorkerVerifyOptions) WorkerVerifyReport {
	if len(paths) == 0 {
		return WorkerVerifyReport{Passed: true}
	}
	var checks []WorkerVerifyCheck
	record := func(c WorkerVerifyCheck) {
		checks = append(checks, c)
	}
	for _, p := range paths {
		record(verifyWorkerLSP(ctx, runner, p))
	}
	root, inShadow := "", false
	if runner != nil {
		// The workspace itself when the turn applies; in a preview, the
		// agent's shadow workspace with its staged edits (ORC-12): the
		// build, the tests and the typecheck run against what the turn
		// will be once applied, without an overlay file and without
		// touching the workspace. A preview with no shadow (off, or the
		// tree too large) keeps the overlay build below.
		root, inShadow, _ = runner.VerificationRoot(ctx)
	}
	if runner != nil && (!runner.TurnAt(ctx).DryRun() || inShadow) {
		at := placeAt(ctx, runner, root, inShadow)
		for _, pkg := range goBuildPackages(paths) {
			record(verifyWorkerGoBuild(ctx, at, pkg, ""))
			if opts.AffectedTests {
				record(verifyWorkerGoTest(ctx, at, pkg, "", opts.AllowExec))
			}
		}
		if opts.FrontendTypecheck && hasFrontendFile(paths) {
			record(verifyWorkerFrontendTypecheck(ctx, at, opts.AllowExec))
		}
	} else if runner != nil {
		// Every core turn runs in dry-run — edits live in the staging
		// overlay until the turn is applied — so this is the branch real
		// workers take. go build and go test read the overlay through
		// -overlay; tsc has no such flag and stays skipped.
		if hasGoFile(paths) {
			for _, c := range verifyStagedGo(ctx, runner, paths, opts) {
				record(c)
			}
		}
		if opts.FrontendTypecheck && hasFrontendFile(paths) {
			checks = append(checks, WorkerVerifyCheck{
				Name:   "frontend_typecheck",
				OK:     true,
				Skip:   true,
				Detail: "skipped in dry-run: tsc cannot read the staging overlay (LSP gate covers type errors)",
			})
		}
	}
	if fs.OverlayFrom(ctx) != nil {
		checks = discountSharedLSP(checks)
	}
	allOK := true
	for _, c := range checks {
		if !c.Skip && !c.OK {
			allOK = false
		}
	}
	return WorkerVerifyReport{Passed: allOK, Checks: checks}
}

// discountSharedLSP sets aside an LSP error on a Go file whose package the
// task's own view built cleanly.
//
// There is one language server for the process and it holds one version of
// each document: the last one any task wrote. A task in its own layer is built
// from its own view (go build -overlay), which is exact; the server may be
// showing it a sibling's unfinished edit of a file it depends on. Where the
// build of the task's view passed, an LSP error in that package says more
// about the siblings than about the task.
func discountSharedLSP(checks []WorkerVerifyCheck) []WorkerVerifyCheck {
	built := map[string]bool{}
	for _, c := range checks {
		if c.Name == "go_build" && c.OK && !c.Skip {
			built[c.Path] = true
		}
	}
	for i, c := range checks {
		if c.Name != "lsp" || c.OK || c.Skip || !strings.HasSuffix(c.Path, ".go") {
			continue
		}
		if pkgs := goBuildPackages([]string{c.Path}); len(pkgs) != 1 || !built[pkgs[0]] {
			continue
		}
		checks[i].OK = true
		checks[i].Skip = true
		checks[i].Detail = "set aside: the language server is shared by the whole turn and shows other tasks' unfinished edits; " +
			"go build of this task's own view of the package passed (" + c.Detail + ")"
	}
	return checks
}

// verifyStagedGo builds — and, with exec consent, tests — the packages a
// worker touched as they will be once the turn is applied: `go build
// -overlay` swaps each staged .go file in for its disk copy without writing
// the workspace. Until this, a dry-run worker (every worker of every core
// turn) was verified by LSP alone, and "the pieces build together" was never
// checked by anything.
func verifyStagedGo(ctx context.Context, runner *tools.Runner, paths []string, opts WorkerVerifyOptions) []WorkerVerifyCheck {
	root := runner.WorkspaceRoot()
	skip := func(detail string) []WorkerVerifyCheck {
		return []WorkerVerifyCheck{{Name: "go_build", OK: true, Skip: true, Detail: detail}}
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return skip("no go.mod")
	}
	staged := runner.StagedFileContent(ctx)
	for rel := range staged {
		switch filepath.Base(rel) {
		case "go.mod", "go.sum", "go.work":
			return skip("skipped in dry-run: " + rel + " is staged and go -overlay cannot replace module files (LSP gate covers compile errors)")
		}
	}
	overlay, cleanup, err := writeGoOverlay(root, staged)
	if err != nil {
		return skip("skipped in dry-run: overlay: " + err.Error())
	}
	defer cleanup()
	at := placeAt(ctx, runner, root, false)
	var out []WorkerVerifyCheck
	for _, pkg := range goBuildPackages(paths) {
		out = append(out, verifyWorkerGoBuild(ctx, at, pkg, overlay))
		if opts.AffectedTests {
			out = append(out, verifyWorkerGoTest(ctx, at, pkg, overlay, opts.AllowExec))
		}
	}
	return out
}

// goOverlayDirRel is where overlay files for dry-run builds are written.
// Inside .orchestra/ (ignored by `go ... ./...` for its leading dot) so the
// runtime never writes outside the workspace.
const goOverlayDirRel = ".orchestra/tmp"

// writeGoOverlay writes every staged .go file to a scratch directory and the
// -overlay JSON that maps each workspace path to its staged copy. The caller
// must run cleanup.
func writeGoOverlay(root string, staged map[string]string) (string, func(), error) {
	base := filepath.Join(root, filepath.FromSlash(goOverlayDirRel))
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", func() {}, err
	}
	dir, err := os.MkdirTemp(base, "goverlay-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	replace := map[string]string{}
	i := 0
	for rel, content := range staged {
		if !strings.HasSuffix(strings.ToLower(rel), ".go") {
			continue
		}
		i++
		tmp := filepath.Join(dir, fmt.Sprintf("f%d.go", i))
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			cleanup()
			return "", func() {}, err
		}
		replace[filepath.Join(root, filepath.FromSlash(rel))] = tmp
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0o644); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return overlay, cleanup, nil
}

func verifyWorkerLSP(ctx context.Context, runner *tools.Runner, relPath string) WorkerVerifyCheck {
	check := WorkerVerifyCheck{Name: "lsp", Path: relPath, OK: true}
	if runner == nil {
		check.Skip = true
		check.Detail = "no tool runner"
		return check
	}
	resp, err := runner.LSPDiagnostics(ctx, tools.LSPDiagnosticsRequest{Path: relPath})
	if err != nil {
		check.Skip = true
		check.Detail = err.Error()
		return check
	}
	var errs []string
	for _, d := range resp.Diagnostics {
		if d.Severity == "error" {
			errs = append(errs, fmt.Sprintf("line %d:%d: %s", d.StartLine, d.StartCol, d.Message))
		}
	}
	if len(errs) > 0 {
		check.OK = false
		check.Detail = strings.Join(errs, "; ")
		if len(check.Detail) > 400 {
			check.Detail = check.Detail[:400] + "..."
		}
	}
	return check
}

func verifyWorkerGoBuild(ctx context.Context, at place, pkg, overlay string) WorkerVerifyCheck {
	check := WorkerVerifyCheck{Name: "go_build", Path: pkg, OK: true}
	if _, err := os.Stat(filepath.Join(at.root, "go.mod")); err != nil {
		check.Skip = true
		check.Detail = "no go.mod"
		return check
	}
	// Without the stamp go starts no git, which would read the project's own
	// .git/config: nobody was asked about a program from there.
	args := append([]string{"build", "-o", goBuildDevNull()}, gotool.NoStamp()...)
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	resp, err := at.run(ctx, workerVerifyBuildTimeout, exec.RunRequest{
		Command:   "go",
		Args:      append(args, pkg),
		TimeoutMS: int(workerVerifyBuildTimeout / time.Millisecond),
	})
	if err != nil {
		check.OK = false
		check.Detail = err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		out := strings.TrimSpace(resp.Stderr)
		if out == "" {
			out = strings.TrimSpace(resp.Stdout)
		}
		check.Detail = out
		if len(check.Detail) > 400 {
			check.Detail = check.Detail[:400] + "..."
		}
	}
	return check
}

// verifyWorkerGoTest runs the tests of one edited package (affected tests,
// checklist 23). Whole-repo test runs stay on the Platform stage; the worker
// gate covers only the packages the worker touched.
func verifyWorkerGoTest(ctx context.Context, at place, pkg, overlay string, allowExec bool) WorkerVerifyCheck {
	check := WorkerVerifyCheck{Name: "go_test", Path: pkg, OK: true}
	if _, err := os.Stat(filepath.Join(at.root, "go.mod")); err != nil {
		check.Skip = true
		check.Detail = "no go.mod"
		return check
	}
	if !allowExec {
		check.Skip = true
		check.Detail = "needs exec consent (--allow-exec or exec.confirm: false): go test runs the code the worker wrote"
		return check
	}
	args := append([]string{"test", "-count=1"}, gotool.NoStamp()...)
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	resp, err := at.run(ctx, workerVerifyBuildTimeout, exec.RunRequest{
		Command:   "go",
		Args:      append(args, pkg),
		TimeoutMS: int(workerVerifyBuildTimeout / time.Millisecond),
	})
	if err != nil {
		check.OK = false
		check.Detail = err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		check.Detail = compactOutput(resp.Stdout, resp.Stderr)
	}
	return check
}

// verifyWorkerFrontendTypecheck runs `tsc --noEmit` when the worker touched
// frontend sources and the project has a tsconfig.json. A missing toolchain
// downgrades to skip — the gate must not fail on environments without node.
func verifyWorkerFrontendTypecheck(ctx context.Context, at place, allowExec bool) WorkerVerifyCheck {
	check := WorkerVerifyCheck{Name: "frontend_typecheck", OK: true}
	if _, err := os.Stat(filepath.Join(at.root, "tsconfig.json")); err != nil {
		check.Skip = true
		check.Detail = "no tsconfig.json"
		return check
	}
	if !allowExec {
		check.Skip = true
		check.Detail = "needs exec consent (--allow-exec or exec.confirm: false): tsc is a program from the project's node_modules"
		return check
	}
	resp, err := at.run(ctx, workerVerifyBuildTimeout, exec.RunRequest{
		Command:   "npx",
		Args:      []string{"--no-install", "tsc", "--noEmit"},
		TimeoutMS: int(workerVerifyBuildTimeout / time.Millisecond),
	})
	if err != nil {
		check.Skip = true
		check.Detail = "typecheck toolchain unavailable: " + err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		check.Detail = compactOutput(resp.Stdout, resp.Stderr)
	}
	return check
}

func hasFrontendFile(paths []string) bool {
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte":
			return true
		}
	}
	return false
}

func goBuildDevNull() string {
	if filepath.Separator == '\\' {
		return "NUL"
	}
	return os.DevNull
}

func hasGoFile(paths []string) bool {
	for _, p := range paths {
		if strings.HasSuffix(strings.ToLower(p), ".go") {
			return true
		}
	}
	return false
}

func goBuildPackages(paths []string) []string {
	seen := make(map[string]struct{})
	for _, p := range paths {
		if !strings.HasSuffix(strings.ToLower(p), ".go") {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		dir = strings.TrimPrefix(dir, "./")
		pkg := "."
		if dir != "" && dir != "." {
			pkg = "./" + dir
		}
		seen[pkg] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for pkg := range seen {
		out = append(out, pkg)
	}
	return out
}

// appliedEditPaths returns the paths of mutating calls whose RESULT shows the
// change was actually made.
//
// CollectEditedPaths above answers a different question — which files the
// worker aimed at — and that is the right input for "what should we verify".
// It is the wrong input for "did anything happen", because it reads the calls
// and never the answers: a worker whose every edit was refused still produces
// a full list of paths it tried.
//
// That is how a worker came to report verified_success having changed nothing.
// Its edits were denied by the explore-first gate, CollectEditedPaths returned
// width.go anyway, the LSP check on the untouched file passed (of course — it
// was still valid Go), go_build was skipped in dry-run, and the Lead was told
// the job was done. Measured, not supposed: one Lead run spent 27 delegations
// and 148 model calls that way and changed nothing.
//
// The test is positive evidence rather than a list of failure shapes, which
// would have to be kept in step with every refusal the runtime can produce: an
// edit or write that landed answers with a file_hash, and nothing else does.
func appliedEditPaths(hist []llm.Message) []string {
	results := make(map[string]string, len(hist))
	for _, m := range hist {
		if m.Role == llm.RoleTool && m.ToolCallID != "" {
			results[m.ToolCallID] = m.Content
		}
	}
	seen := make(map[string]struct{})
	for _, m := range hist {
		if m.Role != llm.RoleAssistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			name := strings.ToLower(strings.TrimSpace(tc.Function.Name))
			if !mutatesWorkspace(name) {
				continue
			}
			if !toolResultShowsAChange(name, results[tc.ID]) {
				continue
			}
			p := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(
				guard.ExtractWriteOrEditPath(json.RawMessage(tc.Function.Arguments)))), "./")
			if p != "" {
				seen[p] = struct{}{}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func mutatesWorkspace(name string) bool {
	switch name {
	case "edit", "write", "fs.delete", "fs.rename", "ast_rename":
		return true
	}
	return false
}

// toolResultShowsAChange reads the answer, not the request.
func toolResultShowsAChange(name, result string) bool {
	result = strings.TrimSpace(result)
	if result == "" {
		return false
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		// A non-JSON answer from a mutating tool is an error string.
		return false
	}
	if s, _ := payload["status"].(string); s == "denied" || s == "error" {
		return false
	}
	switch name {
	case "edit", "write":
		h, _ := payload["file_hash"].(string)
		return strings.TrimSpace(h) != ""
	default:
		// fs.delete and fs.rename answer with a `pending` line precisely when
		// the run only previewed and the file is still there.
		if p, _ := payload["pending"].(string); strings.TrimSpace(p) != "" {
			return false
		}
		return true
	}
}

// wrapWorkerNoChanges is the answer for a worker that claimed success without
// touching anything. It is deliberately not a verification failure: the
// WorkOrder may already have been satisfied, the worker may have been refused,
// or it may simply have stopped early. Only the Lead has the context to tell
// those apart, and this hands it the fact instead of a verdict.
func wrapWorkerNoChanges(workerResult string, attempted []string) string {
	payload := map[string]any{
		"status":        "no_changes",
		"worker_result": parseJSONOrString(workerResult),
		"detail": "The worker reported success and no edit or write of its was applied, " +
			"so the workspace is unchanged. This is not a verification failure — the " +
			"result is simply not evidence of work.",
		"suggestion_for_lead": "Check whether the WorkOrder was already satisfied. If it " +
			"was not, re-issue it naming the exact file and change; do not count this as done.",
	}
	if len(attempted) > 0 {
		payload["attempted_paths"] = attempted
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult
	}
	return string(b)
}

// wrapWorkerNoResult answers the case where the child finished without saying
// anything at all — its task_result never carried content, or it ran out of
// steps before reporting. That empty string used to read as success
// (workerTaskResultSuccess treats an absent status as success), so the Lead was
// handed {"status":"verified_success","worker_result":""}: a WorkOrder marked
// done with no account of what was done. A worker that reports nothing has not
// succeeded, so its edits are dropped with its layer.
func wrapWorkerNoResult(attempted []string) string {
	payload := map[string]any{
		"status": "no_result",
		"detail": "The child finished without reporting a result: its task_result " +
			"carried no content. Its edits were discarded with it: the target files " +
			"are as they were before it ran.",
		"suggestion_for_lead": "Do not count this as done. Re-issue the WorkOrder " +
			"naming the exact file and change.",
	}
	if len(attempted) > 0 {
		payload["attempted_paths"] = attempted
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return `{"status":"no_result"}`
	}
	return string(b)
}

func formatWorkerVerifyRetryPrompt(failure string) string {
	return "\n\n--- VERIFICATION FAILED (system) ---\n" +
		strings.TrimSpace(failure) +
		"\nFix the issues above, then call task_result again with status=success."
}

// wrapWorkerVerifyFailure formats a compact Lead-facing payload.
func wrapWorkerVerifyFailure(workerResult string, report WorkerVerifyReport) string {
	payload := map[string]any{
		"status":              "verification_failed",
		"worker_result":       parseJSONOrString(workerResult),
		"verification":        report,
		"suggestion_for_lead": "Replan, spawn debug child, or issue a narrower WorkOrder with fix instructions.",
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult + "\n\n" + report.Summary()
	}
	return string(b)
}

func appendWorkerVerifyPassed(workerResult string, report WorkerVerifyReport) string {
	payload := map[string]any{
		"status":        "verified_success",
		"worker_result": parseJSONOrString(workerResult),
		"verification":  report,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult
	}
	return string(b)
}

func parseJSONOrString(raw string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if json.Valid([]byte(raw)) {
		var v any
		if json.Unmarshal([]byte(raw), &v) == nil {
			return v
		}
	}
	return raw
}

func (r *TaskRunner) resolvedWorkerLLMVerifyEnabled() bool {
	if r.child.WorkerLLMVerifyEnabled == nil {
		return false
	}
	return *r.child.WorkerLLMVerifyEnabled
}

// VerifierResultPassed reports whether task_result content contains a PASSED marker
// without a FAILED marker (goal-backward verifier contract).
func VerifierResultPassed(content string) bool {
	upper := strings.ToUpper(content)
	if strings.Contains(upper, "## VERIFICATION FAILED") {
		return false
	}
	return strings.Contains(upper, "## VERIFICATION PASSED")
}

func formatLLMVerifierPrompt(childGoal, workerResult string, paths []string, detReport WorkerVerifyReport) string {
	var b strings.Builder
	b.WriteString("Verify the worker outcome against acceptance criteria (goal-backward, independent checks).\n\n")
	b.WriteString("## WorkOrder / task\n")
	b.WriteString(strings.TrimSpace(childGoal))
	b.WriteString("\n\n## Worker task_result\n")
	b.WriteString(strings.TrimSpace(workerResult))
	if len(paths) > 0 {
		b.WriteString("\n\n## Edited paths\n")
		for _, p := range paths {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	if len(detReport.Checks) > 0 {
		b.WriteString("\n\n## Deterministic checks (none failed; one marked skip did not run and proves nothing)\n")
		if raw, err := json.MarshalIndent(detReport, "", "  "); err == nil {
			b.Write(raw)
		}
	}
	b.WriteString("\n\nFinish with ## VERIFICATION PASSED or ## VERIFICATION FAILED in task_result.")
	return b.String()
}

func appendWorkerLLMVerifyPassed(workerResult string, detReport WorkerVerifyReport, llmResult string) string {
	payload := map[string]any{
		"status":              "verified_success",
		"worker_result":       parseJSONOrString(workerResult),
		"verification":        detReport,
		"llm_verified":        true,
		"llm_verifier_result": parseJSONOrString(llmResult),
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult
	}
	return string(b)
}

// wrapWorkerNeedsReview is spec §5.4 arbitration rule 2: executable
// acceptance checks are green but the LLM verifier is red — a criteria
// dispute, not a proven defect. The Lead arbitrates.
func wrapWorkerNeedsReview(workerResult string, detReport WorkerVerifyReport, llmResult string) string {
	payload := map[string]any{
		"status":              "needs_review",
		"worker_result":       parseJSONOrString(workerResult),
		"verification":        detReport,
		"llm_verifier_result": parseJSONOrString(llmResult),
		"suggestion_for_lead": "acceptance_checks are green but the LLM verifier disagrees: decide whether to fix the code or fix the acceptance criterion.",
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult + "\n\nneeds_review: checks green, LLM verifier red"
	}
	return string(b)
}

func wrapWorkerLLMVerifyFailure(workerResult string, detReport WorkerVerifyReport, llmResult string) string {
	payload := map[string]any{
		"status":              "llm_verification_failed",
		"worker_result":       parseJSONOrString(workerResult),
		"verification":        detReport,
		"llm_verifier_result": parseJSONOrString(llmResult),
		"suggestion_for_lead": "Replan, spawn debug child, or issue a narrower WorkOrder with fix instructions.",
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return workerResult + "\n\nLLM verification failed"
	}
	return string(b)
}

func (r *TaskRunner) runInlineLLMVerifier(
	ctx context.Context,
	client llm.Client,
	workerOpts agent.Options,
	prompt string,
) (string, error) {
	maxPrompt := r.child.MaxPromptBytes
	if maxPrompt <= 0 {
		maxPrompt = 64 * 1024
	}
	maxSteps := r.child.MaxStepsCap
	if maxSteps <= 0 {
		maxSteps = DefaultChildMaxSteps
	}
	opts := app.ChildOptions(r.child.Settings, func(o *agent.Options) {
		o.MaxSteps = maxSteps
		o.MaxPromptBytes, o.WindowlessPromptBytes = maxPrompt, maxPrompt
		o.CompactThresholdPct = r.child.CompactThresholdPct
		o.ModelContextTokens = r.child.ModelContextTokens
		o.CompletionMaxTokens = r.child.CompletionMaxTokens
		o.ToolDigestBytes = r.child.ToolDigestBytes
		o.HistoryPruneKeepRecent = r.child.HistoryPruneKeepRecent
		o.LLMStepTimeout = r.child.LLMStepTimeout
		o.AgentLogger = r.child.AgentLogger
		o.CustomTools = childToolsForSubagent("verifier", r.offeredCaps(ctx))
		o.WithheldTools = r.withheldTools(spawnTarget{role: "verifier"}, o.CustomTools)
		o.Mode = agent.ModeVerifier
		o.UsageTracker = r.child.UsageTracker
		o.ProviderLabel = workerOpts.ProviderLabel
		o.ModelLabel = workerOpts.ModelLabel
		o.AllowExec = r.child.Caps.Exec
		o.SkipMemoryInject = true
		if r.access() != "" {
			o.AllowWeb = r.child.Caps.Web
			// It is handed the worker's answer, and its verdict goes into it.
			o.Tainted, o.OnTaint = workerOpts.Tainted, workerOpts.OnTaint
		}
	})
	if r.child.OnChildEvent != nil {
		opts.OnEvent = r.child.OnChildEvent
	}
	_, res, runErr := r.launchChild(ctx, client, opts, nil, prompt)
	if runErr != nil {
		return "", runErr
	}
	if res == nil {
		return "", fmt.Errorf("verifier returned no result")
	}
	if why, stopped := res.Incomplete(); stopped {
		return "", fmt.Errorf("the verifier gave no verdict: %s", why)
	}
	return res.SubtaskResult, nil
}

func (r *TaskRunner) resolvedWorkerVerifyEnabled() bool {
	if r.child.WorkerVerifyEnabled == nil {
		return true
	}
	return *r.child.WorkerVerifyEnabled
}

// resolvedWorkerVerifyOptions: affected tests default to true (spec §5.4),
// frontend typecheck too — both self-gate on project shape (go.mod /
// tsconfig.json) and dry-run.
func (r *TaskRunner) resolvedWorkerVerifyOptions() WorkerVerifyOptions {
	opts := WorkerVerifyOptions{AffectedTests: true, FrontendTypecheck: true, AllowExec: r.child.Caps.Exec}
	if r.child.WorkerVerifyAffectedTests != nil {
		opts.AffectedTests = *r.child.WorkerVerifyAffectedTests
	}
	if r.child.WorkerVerifyFrontendTypecheck != nil {
		opts.FrontendTypecheck = *r.child.WorkerVerifyFrontendTypecheck
	}
	return opts
}

func (r *TaskRunner) resolvedMaxWorkerVerifyRetries() int {
	if r.child.MaxWorkerVerifyRetries <= 0 {
		return 1
	}
	return r.child.MaxWorkerVerifyRetries
}

// runWorkerWithVerification executes worker rounds on the assigned tier and,
// when tier escalation is enabled (spec §5.5) and verification keeps failing,
// re-runs the same WorkOrder on the escalation tier. Escalation triggers only
// on deterministic verification_failed — never on malformed task_result JSON
// (schema repair-retry handles format issues at the tool-call layer).
func (r *TaskRunner) runWorkerWithVerification(
	ctx context.Context,
	client llm.Client,
	opts agent.Options,
	childGoal string,
	acChecks []AcceptanceCheck,
) ([]llm.Message, *agent.Result, error) {
	esc := r.child.TierEscalation
	maxRounds := 1
	if r.resolvedWorkerVerifyEnabled() {
		if esc.Enabled {
			maxRounds = esc.baseRounds()
		} else {
			maxRounds = 1 + r.resolvedMaxWorkerVerifyRetries()
		}
	}
	declined := map[string]string{}
	taint := &childTaint{}
	taint.note(opts.Tainted)
	note := opts.OnTaint
	opts.OnTaint = func(source string) {
		taint.note(source)
		if note != nil {
			note(source)
		}
	}
	hist, res, err := r.runWorkerRounds(ctx, client, opts, childGoal, maxRounds, acChecks, declined, taint)
	if err != nil || res == nil || !esc.Enabled || !r.resolvedWorkerVerifyEnabled() {
		return hist, res, err
	}
	failSummary, failed := workerVerificationFailure(res.SubtaskResult)
	if !failed {
		return hist, res, nil
	}
	escClient, providerLabel, modelLabel, ok := r.escalationClient()
	if !ok {
		// No senior tier configured/resolvable — keep the base failure for replan.
		return hist, res, nil
	}
	escOpts := opts
	escOpts.ProviderLabel = providerLabel
	escOpts.ModelLabel = modelLabel
	escGoal := childGoal + formatTierEscalationPrompt(esc.tierName(), failSummary)
	escHist, escRes, escErr := r.runWorkerRounds(ctx, escClient, escOpts, escGoal, esc.escalatedRounds(), acChecks, declined, taint)
	if escErr != nil || escRes == nil {
		// Escalation infrastructure failure must not mask the original outcome.
		return hist, res, nil
	}
	escRes.SubtaskResult = annotateEscalatedResult(escRes.SubtaskResult, esc.tierName(), modelLabel)
	return escHist, escRes, nil
}

// runAcceptanceChecksAt runs the WorkOrder's acceptance checks where the
// worker's edits are: the workspace when the turn applies, the worker's
// shadow workspace in a preview (ORC-12). A preview that cannot be shadowed
// skips them, as it always did.
func (r *TaskRunner) runAcceptanceChecksAt(ctx context.Context, checks []AcceptanceCheck) []WorkerVerifyCheck {
	return r.runAcceptanceChecksUnless(ctx, checks, map[string]string{}, "")
}

// runAcceptanceChecksUnless is runAcceptanceChecksAt for a worker that may be
// verified again: declined holds what nobody approved, by command, and is not
// asked about twice. tainted is the untrusted source the worker read, if any: at
// a level its checks are then asked about as its bash is.
func (r *TaskRunner) runAcceptanceChecksUnless(ctx context.Context, checks []AcceptanceCheck, declined map[string]string, tainted string) []WorkerVerifyCheck {
	if r.access() == "" {
		tainted = ""
	}
	root, inShadow, err := r.toolRunner.VerificationRoot(ctx)
	dryRun := r.toolRunner.TurnAt(ctx).DryRun() && !inShadow
	if err != nil {
		root = r.toolRunner.WorkspaceRoot()
		dryRun = true
	}
	at := placeAt(ctx, r.toolRunner, root, inShadow)
	out := make([]WorkerVerifyCheck, 0, len(checks))
	for _, ac := range checks {
		cmd, allowed := strings.TrimSpace(ac.Cmd), r.child.Caps.Exec
		// The model wrote the command, and no gate of the agent sees it.
		why, risky := r.levelAsks(cmd)
		rule := r.ruleOn(cmd)
		if why == "" && rule == "ask" {
			why = "a permission rule asks about it"
		}
		kind := ""
		switch {
		case tainted != "" && (why != "" || rule != "allow"):
			kind = permission.KindTaint
			why = fmt.Sprintf("the task has read untrusted text (%s), which may be what asks for this command", tainted)
		case risky:
			kind = permission.KindRisk
		}
		if (why != "" || rule == "deny") && cmd != "" && !dryRun {
			refusal, asked := declined[cmd]
			switch {
			case rule == "deny":
				refusal = "denied by a rule in permissions.rules"
			case !asked:
				if refusal = r.askAboutCheck(ctx, cmd, why, kind); refusal != "" {
					declined[cmd] = refusal
				}
			}
			if refusal != "" {
				out = append(out, WorkerVerifyCheck{Name: checkAcceptance, Path: cmd, Skip: true, NotApproved: true,
					Detail: "not run: " + refusal})
				continue
			}
			allowed = true
		}
		out = append(out, runAcceptanceChecks(ctx, at, []AcceptanceCheck{ac}, allowed, dryRun)...)
	}
	return out
}

// ruleOn is what permissions.rules say of a check's command at an access level,
// as they would of the same command in bash: "deny", "ask", "allow" or "". A rule
// that allows answers for a tainted task, not for the level.
func (r *TaskRunner) ruleOn(cmd string) string {
	if r.access() == "" {
		return ""
	}
	input, _ := json.Marshal(map[string]string{"command": cmd})
	if act, ok := guard.Decide(r.toolRunner.WorkspaceRoot(), r.child.Settings.PermissionRules, "bash", input); ok {
		return act
	}
	return ""
}

// askAboutCheck puts a check's command to the turn's client and returns why it
// may not run, "" for a yes.
func (r *TaskRunner) askAboutCheck(ctx context.Context, cmd, why, kind string) string {
	unanswered := fmt.Sprintf("the user has to approve it at this access level (%s)", why)
	asker := permission.AskingAs(r.child.PermissionRequester, r.askerName(ctx, agent.ModeWorker), llm.TraceFrom(ctx).TaskID)
	if asker == nil {
		return unanswered + ", and there is no one to ask"
	}
	req := permission.Request{Tool: "bash", Description: cmd, Reason: "an acceptance check of its work order: " + why, Kind: kind}
	if kind == permission.KindTaint {
		// The kind is the person's alone, and the call is shown with its source.
		req.Description += " — " + why
	}
	resp, err := permission.StopsClock(asker).RequestPermission(ctx, req)
	switch {
	case err != nil:
		return unanswered + ", and asking failed: " + err.Error()
	case !resp.Approved:
		return strings.TrimSpace("the user did not approve it (" + why + ") " + resp.Reason)
	}
	return ""
}

// levelAsks says why the turn's access level leaves command to the person, ""
// when it does not, and whether for its risk: that answer is the person's
// alone (permission.KindRisk).
func (r *TaskRunner) levelAsks(command string) (why string, risky bool) {
	access := r.access()
	if access == "" {
		return "", false
	}
	risk, why := execpolicy.RiskIn(execshell.Default(), strings.TrimSpace(command), nil)
	switch {
	case access.AsksAbout(risk):
		return why, true
	case !access.Acts(): // every command is the person's to allow
		return "it runs a command", false
	}
	return "", false
}

// runWorkerRounds executes up to maxRounds worker attempts with post-run
// deterministic checks, feeding verification failures back as hints.
// Arbitration order (spec §5.4): deterministic checks → acceptance_checks →
// LLM verifier. Red acceptance_checks block with priority over the verifier;
// green checks + red verifier yield needs_review for the Lead to arbitrate.
func (r *TaskRunner) runWorkerRounds(
	ctx context.Context,
	client llm.Client,
	opts agent.Options,
	childGoal string,
	maxRounds int,
	acChecks []AcceptanceCheck,
	declined map[string]string,
	taint *childTaint,
) ([]llm.Message, *agent.Result, error) {
	if maxRounds < 1 {
		maxRounds = 1
	}
	var (
		hist       []llm.Message
		res        *agent.Result
		runErr     error
		verifyFail string
	)
	for round := 0; round < maxRounds; round++ {
		runGoal := childGoal
		if round > 0 && verifyFail != "" {
			runGoal = childGoal + formatWorkerVerifyRetryPrompt(verifyFail)
		}
		if r.access() != "" {
			// This one goes on from what the one before it left.
			opts.Tainted = taint.current()
		}
		hist, res, runErr = r.launchChild(ctx, client, opts, nil, runGoal)
		if runErr != nil {
			return hist, res, runErr
		}
		// Stopped before it answered: there is no claim to verify and no use
		// in another round of the same length. The task judges what it left.
		if _, stopped := res.Incomplete(); stopped {
			return hist, res, nil
		}
		taskResult := ""
		if res != nil {
			taskResult = res.SubtaskResult
		}
		// No answer at all is answered first. workerTaskResultSuccess reads an
		// absent status as success, which is right for a worker that replies in
		// prose but wrong for a worker that replies with nothing: an empty
		// string used to pass verification (the named files are valid, because
		// nobody asked about them) and reach the Lead as verified_success with
		// an empty worker_result.
		if strings.TrimSpace(taskResult) == "" {
			if res != nil {
				res.SubtaskResult = wrapWorkerNoResult(CollectEditedPaths(hist, ""))
			}
			return hist, res, nil
		}
		// A claim of success with nothing applied is answered before any
		// verification runs, because verification cannot catch it: its checks
		// ask whether the named files are valid, and an untouched file always
		// is. This is independent of whether verification is enabled at all —
		// the claim is equally empty either way.
		if workerTaskResultSuccess(taskResult) && len(appliedEditPaths(hist)) == 0 {
			if res != nil {
				res.SubtaskResult = wrapWorkerNoChanges(taskResult, CollectEditedPaths(hist, ""))
			}
			return hist, res, nil
		}
		if !r.resolvedWorkerVerifyEnabled() || !workerTaskResultSuccess(taskResult) {
			return hist, res, nil
		}
		_, primaryPath := ParseWorkerTaskResult(taskResult)
		paths := CollectEditedPaths(hist, primaryPath)
		report := VerifyWorkerOutcome(ctx, r.toolRunner, paths, r.resolvedWorkerVerifyOptions())
		if report.Passed {
			// Acceptance checks run only after green deterministic checks:
			// no point probing behavior of code that does not compile.
			acResults := r.runAcceptanceChecksUnless(ctx, acChecks, declined, taint.current())
			report.Checks = append(report.Checks, acResults...)
			acRan, acGreen := acceptanceOutcome(acResults)
			if !acGreen {
				// Red acceptance check blocks with priority over the LLM
				// verifier (spec §5.4 arbitration, rule 1) and feeds the
				// same retry/escalation loop as any verification failure.
				report.Passed = false
				verifyFail = report.Summary()
				if round == maxRounds-1 {
					if res != nil {
						res.SubtaskResult = wrapWorkerVerifyFailure(taskResult, report)
					}
					return hist, res, nil
				}
				continue
			}
			if r.resolvedWorkerLLMVerifyEnabled() {
				verifyPrompt := formatLLMVerifierPrompt(childGoal, taskResult, paths, report)
				verifierOpts := opts
				verifierOpts.Tainted = taint.current()
				llmResult, verifyErr := r.runInlineLLMVerifier(ctx, client, verifierOpts, verifyPrompt)
				if verifyErr != nil {
					if res != nil {
						res.SubtaskResult = wrapWorkerLLMVerifyFailure(taskResult, report, verifyErr.Error())
					}
					return hist, res, nil
				}
				if VerifierResultPassed(llmResult) {
					if res != nil {
						res.SubtaskResult = appendWorkerLLMVerifyPassed(taskResult, report, llmResult)
					}
					return hist, res, nil
				}
				if res != nil {
					if acRan {
						// Rule 2: checks green, verifier red → needs_review;
						// the Lead decides whether to fix code or criterion.
						res.SubtaskResult = wrapWorkerNeedsReview(taskResult, report, llmResult)
					} else {
						res.SubtaskResult = wrapWorkerLLMVerifyFailure(taskResult, report, llmResult)
					}
				}
				return hist, res, nil
			}
			if res != nil {
				res.SubtaskResult = appendWorkerVerifyPassed(taskResult, report)
			}
			return hist, res, nil
		}
		verifyFail = report.Summary()
		if round == maxRounds-1 {
			if res != nil {
				res.SubtaskResult = wrapWorkerVerifyFailure(taskResult, report)
			}
			return hist, res, nil
		}
	}
	return hist, res, runErr
}

// workerVerificationFailure reports whether a wrapped worker result is a
// deterministic verification failure and returns its summary for the
// escalation hint. llm_verification_failed is excluded: a red LLM verifier
// with green deterministic checks is a criteria dispute for the Lead, not a
// code-quality signal (spec §5.4 arbitration).
func workerVerificationFailure(raw string) (summary string, failed bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !json.Valid([]byte(raw)) {
		return "", false
	}
	var payload struct {
		Status       string             `json:"status"`
		Verification WorkerVerifyReport `json:"verification"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", false
	}
	if payload.Status != "verification_failed" {
		return "", false
	}
	return payload.Verification.Summary(), true
}

// escalationClient resolves the senior-tier LLM client via the same
// TierResolver/ChildClientResolver pair the spawn path uses.
func (r *TaskRunner) escalationClient() (client llm.Client, providerLabel, modelLabel string, ok bool) {
	if r.child.ResolveTier == nil || r.child.ResolveClient == nil {
		return nil, "", "", false
	}
	provider, model, found := r.child.ResolveTier(r.child.TierEscalation.tierName())
	if !found || (provider == "" && model == "") {
		return nil, "", "", false
	}
	c, pl, ml, err := r.child.ResolveClient(provider, model)
	if err != nil || c == nil {
		return nil, "", "", false
	}
	if pl == "" {
		pl = provider
	}
	if ml == "" {
		ml = model
	}
	return c, pl, ml, true
}

func formatTierEscalationPrompt(tier, failure string) string {
	return "\n\n--- TIER ESCALATION (system) ---\n" +
		"A lower-tier worker failed deterministic verification on this WorkOrder. Last failure:\n" +
		strings.TrimSpace(failure) +
		"\nYou are running on the senior tier (" + tier + "). Implement the WorkOrder correctly, fix the reported issues, then call task_result."
}

// annotateEscalatedResult marks the result JSON so the Lead sees the outcome
// came from an escalated tier (verified_success and verification_failed alike).
func annotateEscalatedResult(raw, tier, model string) string {
	trimmed := strings.TrimSpace(raw)
	var m map[string]any
	if trimmed == "" || json.Unmarshal([]byte(trimmed), &m) != nil {
		return raw
	}
	m["escalated_to_tier"] = tier
	if model != "" {
		m["escalated_model"] = model
	}
	if b, err := json.Marshal(m); err == nil {
		return string(b)
	}
	return raw
}
