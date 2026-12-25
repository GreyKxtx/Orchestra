package agent

import (
	"context"
	"fmt"
	"strings"

	agentformat "github.com/orchestra/orchestra/internal/agent/format"
	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/llm"
)

// historyBytes returns the approximate size of the history in bytes.
// Uses the same estimator as truncation so compaction thresholds align with
// real MaxPromptBytes budgeting.
func historyBytes(hist []llm.Message) int {
	total := 0
	for _, m := range hist {
		total += agenthistory.EstimateMessageSize(m)
	}
	return total
}

const checkpointHeader = "[Session checkpoint — structured summary]"

// compactHistory calls the LLM in compaction mode and returns a sticky
// checkpoint: a summary of the older history followed by the recent tail
// (kept verbatim, see splitHistoryForCompaction).
func (a *Agent) compactHistory(ctx context.Context, userQuery string, hist []llm.Message) ([]llm.Message, error) {
	if a.llmInfraErr != nil {
		return nil, fmt.Errorf("compaction skipped: %w", a.llmInfraErr)
	}
	a.followSwitch()
	// Compaction is the one moment the agent throws history away. A hook that
	// archives the transcript has to hear about it before that happens; it
	// cannot stop it, because the alternative to compacting is a prompt that
	// no longer fits.
	a.firePreCompactHook(ctx, hist)

	compacted, err := a.summarize(ctx, userQuery, hist)
	if a.followSwitch() && err != nil && llm.IsContextOverflowError(err) {
		// The request was made for the provider that went silent, and is too
		// long for its fallback.
		return a.summarize(ctx, userQuery, hist)
	}
	return compacted, err
}

// summarize is compactHistory's request and what comes of it.
func (a *Agent) summarize(ctx context.Context, userQuery string, hist []llm.Message) ([]llm.Message, error) {
	family := a.opts.PromptFamily
	sysprompt := promptpkg.BuildSystemPromptForMode(string(ModeCompaction), family)

	// Compact the older half only: the recent tail stays in history verbatim.
	// Summarising *everything* and keeping two tool atoms left the agent with
	// less working memory right after compaction than it had on step one —
	// which is what makes a long run start re-reading files it already read.
	keep := a.opts.HistoryPruneKeepRecent
	if keep <= 0 {
		keep = agenthistory.DefaultHistoryPruneKeepRecent
	}
	older, tail := splitHistoryForCompaction(hist, a.compactionTailBudget(), keep)
	if len(older) == 0 {
		// Nothing old enough to summarise (the tail alone is over budget);
		// let the caller fall back to truncation.
		return nil, fmt.Errorf("compaction skipped: no history older than the retained tail")
	}

	var sb strings.Builder
	sb.WriteString("Original user request: ")
	sb.WriteString(userQuery)
	sb.WriteString("\n\nConversation history to compress:\n\n")
	sb.WriteString(a.buildCompactionCorpus(older))
	if len(a.todos) > 0 {
		sb.WriteString("\nPinned todos:\n")
		for _, t := range a.todos {
			sb.WriteString("- [")
			sb.WriteString(string(t.Status))
			sb.WriteString("] ")
			sb.WriteString(t.Content)
			sb.WriteString("\n")
		}
	}

	req := llm.CompleteRequest{
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: sysprompt},
			{Role: llm.RoleUser, Content: sb.String()},
		},
	}

	client := a.llm
	if a.opts.CompactionClient != nil {
		client = a.opts.CompactionClient
	}
	resp, err := a.completeWithStepTimeout(ctx, client, req)
	// A dedicated (cheap) compaction provider is an optimisation, not a
	// dependency. When it is not listening — the usual state of a "fast"
	// endpoint on a machine that is off — summarise with the model that is
	// already answering this turn instead of losing the turn to a helper.
	if err != nil && client != a.llm && a.llm != nil && llm.IsUnreachableError(err) {
		a.logf("compaction provider unreachable (%v) — summarising with the main model", err)
		client = a.llm
		resp, err = a.completeWithStepTimeout(ctx, client, req)
	}
	if err != nil {
		err = fmt.Errorf("compaction LLM call: %w", err)
		// Only the model running the turn stops the run when it is
		// unreachable; a dead helper must not mark the main LLM as dead,
		// because that flag aborts the turn and blocks every later recovery.
		if llm.IsUnreachableError(err) && client == a.llm {
			a.llmInfraErr = err
		}
		return nil, err
	}
	if resp != nil {
		a.recordUsage(resp.Usage)
	}

	summary := strings.TrimSpace(resp.Message.Content)
	if summary == "" {
		return nil, fmt.Errorf("compaction returned empty summary")
	}

	var body strings.Builder
	body.WriteString(checkpointHeader)
	body.WriteString("\n\n")
	body.WriteString("Goal: ")
	body.WriteString(strings.TrimSpace(userQuery))
	body.WriteString("\n\n")
	body.WriteString(summary)
	body.WriteString(renderUsersWords(usersWords(older)))

	compacted := make([]llm.Message, 0, 1+len(tail))
	compacted = append(compacted, llm.Message{
		Role:    llm.RoleUser,
		Content: body.String(),
	})
	compacted = append(compacted, tail...)
	return compacted, nil
}

// usersWordsHeader opens the checkpoint section that carries what the user
// wrote, word for word. The summary is the model's; a small summariser drops
// instructions and decisions the user gave, and those are exactly what the rest
// of the conversation depends on. The section is the last thing in a
// checkpoint, so the next compaction can read it back.
const usersWordsHeader = "## The user's own words (verbatim, oldest first)"

const (
	maxCarriedUserWords = 12
	userWordsMaxChars   = 1500
)

// usersWords collects what the user wrote in hist: the <user_query> of each
// turn, the <user_message> they sent while one ran, and whatever an earlier
// checkpoint already carried. The agent's own user-role notes (validation
// errors, hints, working state) are not the user's words and are left out.
func usersWords(hist []llm.Message) []string {
	var out []string
	for _, m := range hist {
		if m.Role != llm.RoleUser {
			continue
		}
		if strings.HasPrefix(m.Content, checkpointHeader) {
			out = append(out, carriedUsersWords(m.Content)...)
			continue
		}
		q, ok := taggedText(m.Content, "user_query")
		if !ok {
			q, ok = taggedText(m.Content, interjectionTag)
		}
		if !ok {
			continue
		}
		if q = strings.TrimSpace(q); q != "" {
			out = append(out, clipChars(q, userWordsMaxChars))
		}
	}
	if len(out) > maxCarriedUserWords {
		// The first request frames the whole conversation; keep it, then the
		// most recent ones.
		out = append(out[:1:1], out[len(out)-maxCarriedUserWords+1:]...)
	}
	return out
}

// taggedText returns what content holds between <tag> and </tag>.
func taggedText(content, tag string) (string, bool) {
	_, rest, ok := strings.Cut(content, "<"+tag+">")
	if !ok {
		return "", false
	}
	q, _, _ := strings.Cut(rest, "</"+tag+">")
	return q, true
}

func renderUsersWords(words []string) string {
	if len(words) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n")
	b.WriteString(usersWordsHeader)
	b.WriteString("\n")
	for _, w := range words {
		b.WriteString("- ")
		b.WriteString(strings.ReplaceAll(w, "\n", "\n  "))
		b.WriteString("\n")
	}
	return b.String()
}

// carriedUsersWords reads the section renderUsersWords wrote back out.
func carriedUsersWords(checkpoint string) []string {
	_, section, ok := strings.Cut(checkpoint, usersWordsHeader+"\n")
	if !ok {
		return nil
	}
	var out []string
	for _, line := range strings.Split(section, "\n") {
		switch {
		case strings.HasPrefix(line, "- "):
			out = append(out, strings.TrimPrefix(line, "- "))
		case strings.HasPrefix(line, "  ") && len(out) > 0:
			out[len(out)-1] += "\n" + strings.TrimPrefix(line, "  ")
		}
	}
	return out
}

// CompactNow runs ModeCompaction on hist (summary of older history + verbatim tail).
func (a *Agent) CompactNow(ctx context.Context, userQuery string, hist []llm.Message) ([]llm.Message, error) {
	return a.compactHistory(ctx, userQuery, hist)
}

// compactEntryMaxChars caps a single message/tool payload inside the compaction
// prompt. Mirrors OpenCode: the summarizer needs the shape of a tool result,
// not its full body.
const compactEntryMaxChars = 2000

// compactCorpusEntry is one rendered history line plus whether it mentions a
// file the agent is still actively working on (see activeFiles below).
type compactCorpusEntry struct {
	text      string
	protected bool
}

// buildCompactionCorpus renders history for the summarizer, capping each entry
// and the total so the compaction request itself cannot overflow the model
// window (which would make compaction fail exactly when it is needed most).
//
// Entries mentioning a currently active file (a.working.ActiveFiles — the
// same set that protects retroactive tool-history pruning) are rescued from
// the oldest-first cut when possible: dropping the read/edit history of a
// file the agent is mid-edit-on produces summaries that "forget" what was
// already tried on that file, causing repeated/contradictory edits after
// compaction.
func (a *Agent) buildCompactionCorpus(hist []llm.Message) string {
	var activeFiles []string
	if a.working != nil {
		activeFiles = a.working.ActiveFiles()
	}
	isProtected := func(s string) bool {
		for _, p := range activeFiles {
			if p != "" && strings.Contains(s, p) {
				return true
			}
		}
		return false
	}

	entries := make([]compactCorpusEntry, 0, len(hist))
	for _, m := range hist {
		role := string(m.Role)
		var e strings.Builder
		if m.Content != "" {
			e.WriteString(role)
			e.WriteString(": ")
			e.WriteString(agentformat.CloseMark(clipChars(m.Content, compactEntryMaxChars)))
			e.WriteString("\n")
		}
		for _, tc := range m.ToolCalls {
			e.WriteString(role)
			e.WriteString(" [tool_call ")
			e.WriteString(tc.Function.Name)
			e.WriteString("]: ")
			e.WriteString(clipChars(string(tc.Function.Arguments.Raw()), compactEntryMaxChars))
			e.WriteString("\n")
		}
		if e.Len() > 0 {
			text := e.String()
			entries = append(entries, compactCorpusEntry{text: text, protected: isProtected(text)})
		}
	}

	budget := a.compactionCorpusBudget()
	total := 0
	start := 0
	// Keep the newest entries: walk backwards until the budget is spent.
	for i := len(entries) - 1; i >= 0; i-- {
		if total+len(entries[i].text) > budget {
			start = i + 1
			break
		}
		total += len(entries[i].text)
	}

	included := make([]bool, len(entries))
	for i := start; i < len(entries); i++ {
		included[i] = true
	}
	// Rescue older entries about active files, within a modest extra budget
	// so a busy compaction can't be starved back into overflow.
	if start > 0 && len(activeFiles) > 0 {
		rescueBudget := budget / 4
		used := 0
		for i := start - 1; i >= 0; i-- {
			if !entries[i].protected {
				continue
			}
			if used+len(entries[i].text) > rescueBudget {
				break
			}
			included[i] = true
			used += len(entries[i].text)
		}
	}

	omitted := 0
	for i := 0; i < start; i++ {
		if !included[i] {
			omitted++
		}
	}

	var sb strings.Builder
	if omitted > 0 {
		fmt.Fprintf(&sb, "[... %d earlier messages omitted to fit the summarizer context ...]\n\n", omitted)
	}
	for i, e := range entries {
		if included[i] {
			sb.WriteString(e.text)
		}
	}
	return sb.String()
}

// compactionCorpusBudget is the byte ceiling for the summarizer prompt.
//
// Uses CompactionContextTokens (the actual window of the model that will
// receive this corpus — e.g. providers.fast) when set, falling back to
// ModelContextTokens (the MAIN model's window) only when no compaction-
// specific window is known. Before this, a smaller/cheaper compaction
// provider's own window was ignored and the corpus could be sized for the
// main model's much larger context, overflowing the summarizer request.
func (a *Agent) compactionCorpusBudget() int {
	bpt := a.bytesPerToken()
	budget := a.opts.MaxPromptBytes
	ctxTok := a.opts.CompactionContextTokens
	if _, _, moved := llm.FallbackInUse(a.opts.CompactionClient); moved {
		ctxTok = llm.ContextTokensOf(a.opts.CompactionClient)
	}
	if ctxTok <= 0 {
		ctxTok = a.opts.ModelContextTokens
	}
	if ctxTok > 0 {
		// The summarizer answer is small; reserve a modest completion budget.
		if b := llm.PromptBudgetTokens(ctxTok, 4096) * bpt / 2; b > 0 {
			if budget <= 0 || b < budget {
				budget = b
			}
		}
	}
	if budget <= 0 {
		budget = 64 * 1024
	}
	if budget < 8*1024 {
		budget = 8 * 1024
	}
	return budget
}

func clipChars(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…[clipped]"
}

// compactionTailRetainPct is the share of the prompt byte budget that survives
// compaction verbatim. The summary covers everything older.
const compactionTailRetainPct = 30

// compactionTailMaxSharePct caps the verbatim tail as a share of the history
// being compacted, so compaction always shrinks enough to clear the threshold
// (the run loop rejects a "compaction" that retained ≥80% and truncates instead).
const compactionTailMaxSharePct = 50

// compactionTailBudget is the byte ceiling for the verbatim tail kept after a
// compaction.
func (a *Agent) compactionTailBudget() int {
	budget := a.opts.MaxPromptBytes
	if budget <= 0 {
		budget = 64 * 1024
	}
	tail := budget * compactionTailRetainPct / 100
	if tail < 8*1024 {
		tail = 8 * 1024
	}
	return tail
}

// splitHistoryForCompaction cuts history at an atom boundary into the part to
// summarise (older) and the part to keep verbatim (tail).
//
// The tail gets whichever is smaller: tailBudget bytes, or half the history —
// but always at least minToolAtoms tool-bearing atoms, so the immediately
// preceding tool calls survive even under a tight budget. When the tail would
// swallow the whole history, older comes back empty and the caller falls back
// to truncation.
func splitHistoryForCompaction(msgs []llm.Message, tailBudget, minToolAtoms int) (older, tail []llm.Message) {
	if len(msgs) == 0 {
		return nil, nil
	}
	atoms := agenthistory.BuildHistoryAtoms(msgs)
	if len(atoms) <= 1 {
		return msgs, nil
	}

	sizes := make([]int, len(atoms))
	total := 0
	for i, at := range atoms {
		for _, m := range agenthistory.AtomMessages(at) {
			sizes[i] += agenthistory.EstimateMessageSize(m)
		}
		total += sizes[i]
	}
	shareCap := total * compactionTailMaxSharePct / 100
	if tailBudget > shareCap {
		tailBudget = shareCap
	}

	used := 0
	toolAtoms := 0
	start := len(atoms) // first atom index belonging to the tail
	for i := len(atoms) - 1; i >= 1; i-- {
		fitsBudget := used+sizes[i] <= tailBudget
		needForMinAtoms := toolAtoms < minToolAtoms
		if !fitsBudget && !needForMinAtoms {
			break
		}
		start = i
		used += sizes[i]
		if agenthistory.AtomHasToolRole(atoms[i]) {
			toolAtoms++
		}
	}
	if start >= len(atoms) {
		// Not even one atom fits: keep the last one so the model still sees
		// what it was just doing.
		start = len(atoms) - 1
	}
	if start == 0 {
		return nil, msgs
	}

	for i := 0; i < start; i++ {
		older = append(older, agenthistory.AtomMessages(atoms[i])...)
	}
	for i := start; i < len(atoms); i++ {
		tail = append(tail, agenthistory.AtomMessages(atoms[i])...)
	}
	return older, tail
}

// completeWithStepTimeout is one LLM call bounded by LLMStepTimeout, as every
// agent step is. Compaction ran without it (LLM-14): a compaction model that
// stopped answering held the turn with no limit but the turn's own.
func (a *Agent) completeWithStepTimeout(ctx context.Context, client llm.Client, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	if a.opts.LLMStepTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.opts.LLMStepTimeout)
		defer cancel()
	}
	return client.Complete(ctx, req)
}
