package agent

const planApprovedQuery = "The plan has been approved. Execute the plan."

func mergeAgentResults(first, second *Result) *Result {
	if second == nil {
		if first != nil {
			first.SwitchToMode = ""
		}
		return first
	}
	if first == nil {
		second.SwitchToMode = ""
		return second
	}
	merged := *first
	merged.Steps = first.Steps + second.Steps
	merged.SwitchToMode = ""
	// The turn ended the way its last half did.
	merged.MaxStepsExceeded = second.MaxStepsExceeded
	merged.StopReason = second.StopReason
	merged.StopDetail = second.StopDetail
	merged.CancelledTasks = append(append([]string(nil), first.CancelledTasks...), second.CancelledTasks...)
	if second.RuleSuggestion != nil {
		merged.RuleSuggestion = second.RuleSuggestion
	}
	if second.tainted != "" {
		merged.tainted = second.tainted
	}
	if len(second.Patches) > 0 {
		merged.Patches = second.Patches
	}
	if len(second.Ops) > 0 {
		merged.Ops = second.Ops
	}
	// Both halves may have written files; the turn changed all of them.
	merged.ApplyResponse = mergeApplyResponses(first.ApplyResponse, second.ApplyResponse)
	merged.Applied = second.Applied || first.Applied
	// Either run may have rewritten the shared history array; the caller
	// persists whatever the LAST one returned, so the flag has to survive a
	// rewrite in either half. OR, never "second wins".
	merged.HistoryRewritten = first.HistoryRewritten || second.HistoryRewritten
	if len(second.Todos) > 0 {
		merged.Todos = second.Todos
	} else {
		merged.Todos = first.Todos
	}
	if second.SubtaskResult != "" {
		merged.SubtaskResult = second.SubtaskResult
	}
	return &merged
}
