package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Injected is what one inject pass puts into the prompt.
type Injected struct {
	Block string
	// Detail is a compact per-layer byte breakdown, e.g. "orchestra=512B
	// repo=204B global=0B total=716B/2048B" — what /memory refresh in the TUI
	// and llm_log.jsonl's memory.inject event answer "what actually got
	// injected on this turn" from. Without it that question is answerable only
	// by re-deriving budgets from config and guessing at file sizes.
	Detail string
	// TotalBytes is the content without the tags around it.
	TotalBytes int
	// InstructionBytes is the part of Block that is instructions, the user's
	// and the project's; the rest is remembered notes. A block with no notes
	// is instructions whole.
	InstructionBytes int
}

// Inject renders the memory block for the system prompt.
func (s *Store) Inject(maxBytes int) Injected {
	return s.inject(maxBytes, "")
}

// shortNote ends the memory of a small window when something was left out: some
// of the cuts below leave no mark of their own.
const shortNote = "\n\n(shortened for this model's small window; the rest is in ORCHESTRA.md and .orchestra/memory/)"

// wholeMemory is more than the layers can hold.
const wholeMemory = 1 << 24

// InjectShort is Inject for a model with a small window: half the room, shared
// out as Inject shares it, and a last line when that left something out.
func (s *Store) InjectShort(maxBytes int) Injected {
	if maxBytes <= 0 {
		maxBytes = s.cfg.InjectBytes()
	}
	room := maxBytes / 2
	short, _ := s.buildInjectContentReport(room)
	if whole, _ := s.buildInjectContentReport(wholeMemory); short == whole {
		return s.inject(room, "")
	}
	return s.inject(room-len(shortNote), shortNote)
}

func (s *Store) inject(maxBytes int, note string) Injected {
	if maxBytes <= 0 {
		maxBytes = s.cfg.InjectBytes()
	}
	content, stats := s.buildInjectContentReport(maxBytes)
	in := Injected{TotalBytes: len(content), Detail: formatInjectDetail(stats, len(content), maxBytes)}
	if content == "" {
		return in
	}
	if in.TotalBytes > maxBytes {
		// The instructions come first, so the end is what goes.
		content = truncateHead(content, maxBytes)
	}
	in.Block = "<project_memory>\n" + content + note + "\n</project_memory>"
	if !s.noReadTool && (s.cfg.Mode == ModeLazy || s.cfg.Mode == ModeHybrid) {
		in.Block += "\n\n<memory_hint>\nUse memory_read to load additional project/session memory when needed.\n</memory_hint>"
	}
	notes := false
	for _, st := range stats {
		if st.name == layerOrchestra || st.name == layerUserOrchestra {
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
}

// fullScope reaches every layer — eager inject and memory_read layer=all.
func fullScope() injectScope { return injectScope{global: true, repoFiles: true} }

func (s *Store) buildInjectContentReport(maxBytes int) (string, []layerStat) {
	switch s.cfg.Mode {
	case ModeLazy:
		// Lazy injects instructions only and leaves memory to memory_read. The
		// user's standing instructions are instructions, and a user on a small
		// local model — the reason lazy mode exists — is exactly who cannot
		// afford them to be skipped.
		parts, stats := s.instructionParts(maxBytes / 2)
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

// tieredInject allocates budget: orchestra 35%, session 25%, repo 30%, global remainder.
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

	parts, stats := s.instructionParts(oBudget)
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

// userInstructionShare caps how much of the instruction budget the user's own
// file may take, so a long personal preamble cannot crowd out the project's
// instructions. Whatever it does not use flows back to the project layer, so a
// user with no file sees byte-for-byte the same block as before.
const userInstructionShare = 3

// instructionParts renders the two instruction layers within one shared budget:
// the user's standing rules first, the project's after.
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

	userBudget := budget / userInstructionShare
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

// LazyOrchestraFile is LazyOrchestra plus the filename that actually
// supplied the content — "ORCHESTRA.md" unless a fallback (AGENTS.md,
// CLAUDE.md, .cursorrules) is what was found. Callers that label the text
// for the model (discoverInstructions) need the real name: claiming
// ORCHESTRA.md when the file is actually AGENTS.md points the model at a
// path that doesn't exist.
func (s *Store) LazyOrchestraFile(dir string) (content, name string) {
	if s.workspaceRoot == "" {
		return "", ""
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	for {
		if raw, found := readOrchestraFile(absDir, s.workspaceRoot); raw != "" {
			cap := s.cfg.LazyBytes()
			return truncateHead(raw, cap), found
		}
		if absDir == s.workspaceRoot {
			break
		}
		parent := filepath.Dir(absDir)
		if parent == absDir {
			break
		}
		absDir = parent
	}
	return "", ""
}
