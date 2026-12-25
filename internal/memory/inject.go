package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Injected is what one inject pass puts into the prompt.
type Injected struct {
	// ProjectDoc is the project document, ready for the prompt; Block is the
	// rest, within the memory's budget.
	ProjectDoc string
	Block      string
	// Detail is a compact per-layer byte breakdown, e.g. "orchestra=512B
	// repo=204B global=0B total=716B/2048B" — what /memory refresh in the TUI
	// and llm_log.jsonl's memory.inject event answer "what actually got
	// injected on this turn" from. Without it that question is answerable only
	// by re-deriving budgets from config and guessing at file sizes.
	Detail string
	// TotalBytes is Block's content without the tags around it.
	TotalBytes int
	// InstructionBytes is the part of Block that is instructions, the user's
	// and ORCHESTRA.local.md; the rest is remembered notes. A block with no notes
	// is instructions whole.
	InstructionBytes int
}

// Inject renders the memory block for the system prompt.
func (s *Store) Inject(maxBytes int) Injected {
	if maxBytes <= 0 {
		maxBytes = s.cfg.InjectBytes()
	}
	content, stats := s.buildInjectContentReport(maxBytes)
	in := Injected{TotalBytes: len(content), Detail: formatInjectDetail(stats, len(content), maxBytes)}
	if doc, _ := s.ProjectDoc(ProjectDocOptions{Lead: s.cfg.Lead}); doc != "" {
		// Outside the total: the document has a share of its own.
		in.ProjectDoc = "<project>\n" + doc + "\n</project>"
		in.Detail = fmt.Sprintf("%s=%dB ", layerOrchestra, len(doc)) + in.Detail
	}
	onDemand := s.cfg.Mode == ModeLazy || s.cfg.Mode == ModeHybrid
	if content == "" {
		if onDemand && in.ProjectDoc != "" && s.hasNotes() {
			in.Block = memoryHint
		}
		return in
	}
	if in.TotalBytes > maxBytes {
		// The instructions come first, so the end is what goes.
		content = truncateHead(content, maxBytes)
	}
	in.Block = "<project_memory>\n" + content + "\n</project_memory>"
	if onDemand {
		in.Block += "\n\n" + memoryHint
	}
	notes := false
	for _, st := range stats {
		if st.name == layerLocalOrchestra || st.name == layerUserOrchestra {
			in.InstructionBytes += st.bytes
		} else {
			notes = true
		}
	}
	// The instructions come first, so they are what a cut content still holds.
	in.InstructionBytes = min(in.InstructionBytes, len(content))
	if !notes {
		in.InstructionBytes = len(in.Block)
	}
	return in
}

const memoryHint = "<memory_hint>\nUse memory_read to load additional project/session memory when needed.\n</memory_hint>"

// hasNotes reports whether memory_read has more to give than instructions.
func (s *Store) hasNotes() bool {
	return slices.ContainsFunc(s.List(), func(l LayerSummary) bool {
		return l.Layer != layerOrchestra && l.Layer != layerUserOrchestra
	})
}

// layerStat is one layer's contribution to an inject pass, for reporting.
type layerStat struct {
	name  string
	bytes int
}

func formatInjectDetail(stats []layerStat, totalBytes, budget int) string {
	var b strings.Builder
	for _, st := range stats {
		fmt.Fprintf(&b, "%s=%dB ", st.name, st.bytes)
	}
	fmt.Fprintf(&b, "total=%dB/%dB", totalBytes, budget)
	return b.String()
}

// injectScope selects which layers an inject pass is allowed to reach. It is
// what separates hybrid from eager: hybrid keeps the prompt to the layers a
// small local model needs on every step and leaves the rest to memory_read.
type injectScope struct {
	global    bool // ~/.orchestra/memory.md
	repoFiles bool // .orchestra/memory/*.md beyond agent.md
	project   bool // the project document, which a prompt has beside the block
}

// fullScope reaches every layer of an eager inject.
func fullScope() injectScope { return injectScope{global: true, repoFiles: true} }

func (s *Store) buildInjectContentReport(maxBytes int) (string, []layerStat) {
	switch s.cfg.Mode {
	case ModeLazy:
		// Lazy injects instructions only and leaves memory to memory_read. The
		// user's standing instructions are instructions, and a user on a small
		// local model — the reason lazy mode exists — is exactly who cannot
		// afford them to be skipped.
		parts, stats := s.personalParts(maxBytes / 2 / personalShare)
		if len(parts) == 0 {
			return "", nil
		}
		return strings.Join(parts, layerSeparator), stats
	case ModeHybrid:
		return s.tieredInjectReport(maxBytes, injectScope{})
	default:
		return s.tieredInjectReport(maxBytes, fullScope())
	}
}

// tieredInject allocates budget: instructions 35%, session 25%, repo 30%,
// global remainder. Without the project document two thirds of the first part
// stay unused: the constant part of a request grew by the document already.
func (s *Store) tieredInject(maxBytes int, scope injectScope) string {
	content, _ := s.tieredInjectReport(maxBytes, scope)
	return content
}

func (s *Store) tieredInjectReport(maxBytes int, scope injectScope) (string, []layerStat) {
	if maxBytes <= 0 {
		return "", nil
	}
	oBudget := maxBytes * 35 / 100
	sBudget := 0
	rBudget := maxBytes * 30 / 100
	gBudget := maxBytes - oBudget - rBudget
	if s.cfg.SessionEnabled && s.sessionID != "" {
		sBudget = maxBytes * 25 / 100
		gBudget = maxBytes - oBudget - sBudget - rBudget
	}
	includeGlobal := scope.global && s.cfg.GlobalEnabled
	if !includeGlobal {
		// Spend the unused global slice on recent agent.md entries rather than
		// shrinking the whole block — those are the facts this project earned.
		rBudget += gBudget
		gBudget = 0
	}

	parts, stats := s.personalParts(oBudget / personalShare)
	if scope.project {
		parts, stats = s.instructionParts(oBudget)
	}
	if sBudget > 0 {
		if chunk := s.readSessionFile(sBudget); chunk != "" {
			parts = append(parts, "[session]\n"+chunk)
			stats = append(stats, layerStat{layerSession, len(chunk)})
		}
	}
	if chunk := s.sliceRepoMemory(rBudget, scope.repoFiles); chunk != "" {
		parts = append(parts, chunk)
		stats = append(stats, layerStat{layerRepo, len(chunk)})
	}
	if includeGlobal && gBudget > 0 {
		if chunk := s.sliceLayer(layerGlobal, gBudget); chunk != "" {
			parts = append(parts, chunk)
			stats = append(stats, layerStat{layerGlobal, len(chunk)})
		}
	}
	return strings.Join(parts, "\n\n---\n\n"), stats
}

// truncationMarker ends a text that did not fit its budget.
const truncationMarker = "\n...(truncated)"

// truncateToMax cuts notes: they grow downwards, so the end is the newest.
func truncateToMax(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	keep := maxBytes - len(truncationMarker)
	if keep <= 0 {
		return truncationMarker[1:]
	}
	return tailBytes(s, keep) + truncationMarker
}

// truncateHead cuts instructions: a file of rules opens with what matters
// most, so its start is what reaches the model. The result, mark included,
// is never longer than maxBytes.
func truncateHead(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	keep := maxBytes - len(truncationMarker)
	if keep <= 0 {
		return headBytes(s, maxBytes)
	}
	return headBytes(s, keep) + truncationMarker
}

// headBytes keeps the first maxBytes of s without splitting a letter.
func headBytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

// layerSeparator is the horizontal rule between injected layers.
const layerSeparator = "\n\n---\n\n"

// personalShare is the part of the instruction budget, one of so many, that
// the person's own rules may take.
const personalShare = 3

// personalParts renders the person's rules, their own file and the project's
// ORCHESTRA.local.md. Each is promised half of the budget and may use what the
// other leaves.
func (s *Store) personalParts(budget int) ([]string, []layerStat) {
	if budget < 2 {
		return nil, nil
	}
	user, local := s.readLayerRaw(layerUserOrchestra), ""
	if s.workspaceRoot != "" {
		local = readLocalOrchestra(s.workspaceRoot, s.workspaceRoot)
	}
	var parts []string
	var stats []layerStat
	add := func(name, head, text string) {
		if text != "" {
			parts = append(parts, "["+head+"]\n"+text)
			stats = append(stats, layerStat{name, len(text)})
		}
	}
	user = truncateHead(user, max(budget/2, budget-len(local)))
	// The project's document stands before this block, so its place no longer
	// says that it is the one to follow.
	add(layerUserOrchestra, "user instructions; where the project's differ, follow the project's", user)
	if left := budget - len(user); left > 0 {
		add(layerLocalOrchestra, localOrchestraFile, truncateHead(local, left))
	}
	return parts, stats
}

// instructionParts renders the two instruction layers within one shared budget:
// the user's standing rules first, the project's after. What the user's file
// does not use of its share flows to the project's.
//
// General before specific — the project layer is the more specific one and sits
// closest to the task. It also matches how the two files relate: the project's
// instructions are the ones that get to override.
func (s *Store) instructionParts(budget int) ([]string, []layerStat) {
	if budget <= 0 {
		return nil, nil
	}
	var parts []string
	var stats []layerStat

	userBudget := budget / personalShare
	if chunk := s.sliceLayer(layerUserOrchestra, userBudget); chunk != "" {
		parts = append(parts, "[user instructions]\n"+chunk)
		stats = append(stats, layerStat{layerUserOrchestra, len(chunk)})
		budget -= len(chunk)
	}
	if chunk := s.sliceLayer(layerOrchestra, budget); chunk != "" {
		parts = append(parts, chunk)
		stats = append(stats, layerStat{layerOrchestra, len(chunk)})
	}
	return parts, stats
}

func (s *Store) sliceLayer(layer string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	raw := s.readLayerRaw(layer)
	if raw == "" {
		return ""
	}
	// The global layer holds notes; the other two are instructions.
	if layer == layerGlobal {
		return truncateToMax(raw, maxBytes)
	}
	return truncateHead(raw, maxBytes)
}

// sliceRepoMemory returns recent agent.md entries and, when includeOtherFiles
// is set, the remaining .orchestra/memory/*.md files.
func (s *Store) sliceRepoMemory(maxBytes int, includeOtherFiles bool) string {
	if maxBytes <= 0 {
		return ""
	}
	// Recent agent.md entries first, then other sorted repo files.
	var parts []string
	remaining := maxBytes

	agentPath := filepath.Join(s.workspaceRoot, ".orchestra", "memory", "agent.md")
	if data, err := fsutil.ReadInWorkspace(s.workspaceRoot, agentPath); err == nil {
		entries := splitEntries(string(data))
		if len(entries) > 0 {
			// Ordered by type, then recency, so the budget is spent on the
			// entries most expensive to lose rather than simply the newest.
			// What does not fit becomes a one-line index rather than being
			// cut off: memory the model cannot see is memory it cannot ask
			// for either.
			recent := sliceEntriesWithIndex(entries, remaining)
			parts = append(parts, "[agent memory — feedback, user, project, reference; recent first within each]\n"+recent)
			remaining -= len(recent)
		}
	}

	if !includeOtherFiles || remaining <= 0 {
		return strings.Join(parts, "\n\n")
	}

	memDir := filepath.Join(s.workspaceRoot, ".orchestra", "memory")
	entries, err := os.ReadDir(memDir)
	if err != nil {
		return strings.Join(parts, "\n\n")
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".md") || name == "agent.md" {
			continue
		}
		files = append(files, filepath.Join(memDir, name))
	}
	sort.Strings(files)
	for _, f := range files {
		data, err := fsutil.ReadInWorkspace(s.workspaceRoot, f)
		if err != nil {
			continue
		}
		trimmed := strings.TrimSpace(string(data))
		if trimmed == "" {
			continue
		}
		label := filepath.Base(f)
		block := fmt.Sprintf("[%s]\n%s", label, trimmed)
		if len(block) > remaining {
			block = tailBytes(block, remaining)
		}
		parts = append(parts, block)
		remaining -= len(block)
		if remaining <= 0 {
			break
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}
