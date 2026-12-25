package agent

import (
	"strings"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/llm"
)

// compactableMinBytes is the least history worth summarising for the sake of
// an estimate: the smallest tail compaction keeps word for word.
const compactableMinBytes = 8 * 1024

// contextTight reports whether the history is close enough to pct of the
// prompt budget to act on: to warn of it, or to compact it.
//
// shouldCompactHistoryEx alone is not enough. It counts the system prompt and
// the tools as a fixed promptOverheadBytes, which by itself is past the
// threshold of the default budget when the model's window is unknown
// (limits.context_kb 50): the first message of an empty chat was "almost
// full". Unless the history's own bytes are past the threshold, there has to
// be something to shorten: enough history, and for a compaction, or with the
// window unknown, a part a summary would replace.
func (a *Agent) contextTight(userQuery string, history []llm.Message, pct int, toWarn bool) bool {
	if a.opts.MaxPromptBytes <= 0 || pct <= 0 {
		return false
	}
	query := promptpkg.UserQueryBlock(userQuery)
	// What a summary can do nothing with: the query being answered, and the
	// summary made before.
	fixed := func(m llm.Message) bool {
		return m.Role == llm.RoleUser &&
			(strings.TrimSpace(m.Content) == query || strings.HasPrefix(m.Content, checkpointHeader))
	}
	other := 0
	for _, m := range history {
		if !fixed(m) {
			other++
		}
	}
	if other == 0 {
		return false
	}
	size := historyBytes(history)
	if size > a.opts.MaxPromptBytes*pct/100 {
		return true
	}
	if !shouldCompactHistoryEx(history, a.opts.MaxPromptBytes, pct, a.lastPromptTokens,
		a.opts.ModelContextTokens, a.opts.CompletionMaxTokens, a.bytesPerToken()) {
		return false
	}
	// A small history is not what fills the prompt, unless the provider has
	// counted more than the window takes.
	overWindow := a.opts.ModelContextTokens > 0 &&
		a.lastPromptTokens > llm.PromptBudgetTokens(a.opts.ModelContextTokens, a.opts.CompletionMaxTokens)
	if !overWindow && size <= compactableMinBytes {
		return false
	}
	// A window that is known is warned of even when a summary could not help:
	// what comes next is the provider refusing the request.
	if toWarn && a.opts.ModelContextTokens > 0 {
		return true
	}
	keep := a.opts.HistoryPruneKeepRecent
	if keep <= 0 {
		keep = agenthistory.DefaultHistoryPruneKeepRecent
	}
	older, _ := splitHistoryForCompaction(history, a.compactionTailBudget(), keep)
	shortened := older[:0:0]
	for _, m := range older {
		if !fixed(m) {
			shortened = append(shortened, m)
		}
	}
	// The user's words are carried over as they were. Less than a fifth of the
	// history to give up would not converge (see compact).
	gain := historyBytes(shortened)
	for _, w := range usersWords(shortened) {
		gain -= len(w)
	}
	return gain*5 > size
}
