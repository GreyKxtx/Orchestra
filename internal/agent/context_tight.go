package agent

import (
	"strings"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/llm"
)

// compactableMinBytes is what an estimate alone is not trusted under: the
// smallest tail compaction keeps word for word. A history no larger is not
// called tight by it, a summary replacing less is not asked for on its word,
// and after one that did not converge there must be this much more to give up.
const compactableMinBytes = 8 * 1024

// contextTight reports whether the prompt is at pct of its limit. The
// contract, which TestRun_ContextPressureTable holds:
//
//   - tight: measured (the provider counted pct of a known window, or the
//     history's bytes are pct of MaxPromptBytes), or estimated so with a
//     history over compactableMinBytes. The estimate counts a fixed stand-in
//     for the system prompt and tools, which fills the default budget by
//     itself.
//   - warned of (once a turn): tight, and the window is known, or the bytes are
//     over, or a summary would help.
//   - compacted: tight and a summary would help — by compactableMinBytes at
//     least when only estimated, and by that much more than before after one
//     that did not converge. Over MaxPromptBytes with no help to be had, the
//     history is truncated without asking a model.
func (a *Agent) contextTight(history []llm.Message, pct int) bool {
	if a.opts.MaxPromptBytes <= 0 || pct <= 0 {
		return false
	}
	return a.measuredTight(history, pct) ||
		historyBytes(history) > compactableMinBytes && shouldCompactHistoryEx(history, a.opts.MaxPromptBytes, pct,
			a.lastPromptTokens, a.opts.ModelContextTokens, a.opts.CompletionMaxTokens, a.bytesPerToken())
}

// measuredTight is contextTight by what was counted: the provider's tokens of
// a known window, or the history's own bytes.
func (a *Agent) measuredTight(history []llm.Message, pct int) bool {
	window := a.opts.ModelContextTokens
	return window > 0 && a.lastPromptTokens > llm.PromptBudgetTokens(window, a.opts.CompletionMaxTokens)*pct/100 ||
		historyBytes(history) > a.opts.MaxPromptBytes*pct/100
}

// warnOfContext reports whether the client should hear that the context nears
// its limit (see contextTight).
func (a *Agent) warnOfContext(userQuery string, history []llm.Message, pct int) bool {
	return a.contextTight(history, pct) && (a.opts.ModelContextTokens > 0 ||
		historyBytes(history) > a.opts.MaxPromptBytes*pct/100 ||
		a.shortenable(userQuery, history) > 0)
}

// shortenable is how many bytes of history a summary would replace: what is
// older than the tail compaction keeps, without the query being answered, the
// summary made before and the user's words, which are all carried as they are.
// Zero when that is no fifth of the history, which would not converge.
func (a *Agent) shortenable(userQuery string, history []llm.Message) int {
	keep := a.opts.HistoryPruneKeepRecent
	if keep <= 0 {
		keep = agenthistory.DefaultHistoryPruneKeepRecent
	}
	older, _ := splitHistoryForCompaction(history, a.compactionTailBudget(), keep)
	query := promptpkg.UserQueryBlock(userQuery)
	var replaced []llm.Message
	for _, m := range older {
		if m.Role == llm.RoleUser &&
			(strings.TrimSpace(m.Content) == query || strings.HasPrefix(m.Content, checkpointHeader)) {
			continue
		}
		replaced = append(replaced, m)
	}
	gain := historyBytes(replaced)
	for _, w := range usersWords(replaced) {
		gain -= len(w)
	}
	if gain*5 <= historyBytes(history) {
		return 0
	}
	return gain
}

// truncateHistory drops history down to limit. After a summary that did not
// converge, what is dropped also leaves what the next one has to outgrow: it
// is asked for again after compactableMinBytes of new material.
func (a *Agent) truncateHistory(history []llm.Message, limit int) []llm.Message {
	out := agenthistory.TruncateMessages(history, limit)
	if dropped := historyBytes(history) - historyBytes(out); dropped > 0 && a.compactionStuckAt > 0 {
		a.compactionStuckAt = max(a.compactionStuckAt-dropped, 1)
	}
	return out
}

// worthAsking reports whether a summary replacing gain bytes is worth a model
// call (see contextTight).
func (a *Agent) worthAsking(gain int, measured bool) bool {
	if a.compactionStuckAt > 0 {
		return gain >= a.compactionStuckAt+compactableMinBytes
	}
	return gain > 0 && (measured || gain >= compactableMinBytes)
}
