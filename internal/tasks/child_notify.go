package tasks

import (
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/protocol/wire"
)

// PromoteHintsFromTaskResult extracts learning promote suggestions from task_result JSON.
func PromoteHintsFromTaskResult(taskResult string) (lessonHint, playbookHint string) {
	return extractPromoteHintForTest(taskResult), extractPlaybookPromoteHintForTest(taskResult)
}

// queuedFunc tells that a task is held: behind which tasks, none when it waits
// for a slot, and why.
type queuedFunc func(behind []*taskEntry, reason string)

// notifyChildQueued announces that e is held before it starts. It places and
// names the task as child_started will: until then nobody has heard of it, and
// a task that is stopped while it waits never gets a child_started. Its parent
// here is the task that spawned it, for a relayed worker its Lead; who collects
// it (parentTaskID) is another matter.
func (r *TaskRunner) notifyChildQueued(e *taskEntry, req agent.SubtaskSpawnRequest, subagentType string, behind []*taskEntry, reason string) {
	if r.child.NotifyAgentEvent == nil {
		return
	}
	ids := make([]string, 0, len(behind))
	for _, b := range behind {
		ids = append(ids, b.id)
	}
	r.child.NotifyAgentEvent(wire.AgentEvent{
		Type:             wire.EventChildQueued,
		TaskID:           e.id,
		ParentToolCallID: req.ParentToolCallID,
		ParentTaskID:     e.spawner,
		SubagentType:     subagentType,
		Agent:            e.address,
		Depth:            e.depth,
		Content:          req.Goal,
		WaitingFor:       ids,
		Reason:           reason,
	})
}

// notifyChildDone announces the end of e. Like child_started it names the
// task that spawned it and its depth, so the delegation tree can be rebuilt
// from the event log alone.
func (r *TaskRunner) notifyChildDone(e *taskEntry, parentToolCallID, subagentType string, result *agent.SubtaskResult) {
	if r == nil || r.child.NotifyAgentEvent == nil || e == nil {
		return
	}
	if result == nil {
		result = &agent.SubtaskResult{TaskID: e.id, Status: "error", Error: "task ended without a result"}
	}
	ev := wire.AgentEvent{
		Type:             wire.EventChildDone,
		TaskID:           e.id,
		ParentToolCallID: parentToolCallID,
		ParentTaskID:     e.spawner,
		SubagentType:     subagentType,
		Status:           result.Status,
		Depth:            e.depth,
		Error:            result.Error,
		Content:          truncateChildSummary(result.Result),
	}
	ev.LessonPromoteSuggestion, ev.PlaybookPromoteSuggestion = PromoteHintsFromTaskResult(result.Result)
	r.child.NotifyAgentEvent(ev)
}

func truncateChildSummary(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	const max = 240
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}
