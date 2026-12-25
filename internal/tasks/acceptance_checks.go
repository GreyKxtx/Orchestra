package tasks

import (
	"context"
	"strings"

	"github.com/orchestra/orchestra/internal/verify"
)

// Acceptance checks (spec §5.4, ADR-4): the machine-executable half of the
// WorkOrder acceptance criteria. The runtime executes them — the model never
// self-assesses. Execution follows the exec.run consent policy: without
// --allow-exec (or exec.confirm: false) checks are skipped, not failed, and
// the skip is visible in the report.

// checkAcceptance is the WorkerVerifyCheck name for acceptance probes.
const checkAcceptance = verify.NameAcceptance

// runAcceptanceChecks executes the WorkOrder's acceptance_checks sequentially
// and returns them as verify-report entries.
func runAcceptanceChecks(ctx context.Context, at verify.Place, checks []AcceptanceCheck, execAllowed, dryRun bool) []WorkerVerifyCheck {
	out := make([]WorkerVerifyCheck, 0, len(checks))
	for _, ac := range checks {
		cmd := strings.TrimSpace(ac.Cmd)
		if why := acceptanceHeldBack(execAllowed, dryRun); cmd != "" && why != "" {
			out = append(out, WorkerVerifyCheck{Name: checkAcceptance, Path: cmd, OK: true, Skip: true, Detail: why})
			continue
		}
		out = append(out, verify.RunAcceptance(ctx, at, ac))
	}
	return out
}

// acceptanceHeldBack says why the turn runs no acceptance check, "" when it
// does.
func acceptanceHeldBack(execAllowed, dryRun bool) string {
	switch {
	case dryRun:
		return "skipped in dry-run (staged changes are not on disk)"
	case !execAllowed:
		return "skipped: exec consent required (--allow-exec or exec.confirm: false)"
	}
	return ""
}

// acceptanceOutcome summarizes executed acceptance checks: ran reports that at
// least one check actually executed (not skipped); green means none failed.
func acceptanceOutcome(checks []WorkerVerifyCheck) (ran, green bool) {
	green = true
	for _, c := range checks {
		if c.Name != checkAcceptance {
			continue
		}
		if c.Skip {
			continue
		}
		ran = true
		if !c.OK {
			green = false
		}
	}
	return ran, green
}

// acceptanceChecksFromGoal extracts acceptance_checks when the worker goal is
// a WorkOrder JSON; plain-text goals have none.
func acceptanceChecksFromGoal(childGoal string) []AcceptanceCheck {
	goal := strings.TrimSpace(childGoal)
	if goal == "" || !strings.HasPrefix(goal, "{") {
		return nil
	}
	wo, err := ParseWorkOrderJSON(goal)
	if err != nil || wo == nil {
		return nil
	}
	return wo.AcceptanceChecks
}
