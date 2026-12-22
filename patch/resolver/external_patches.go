package resolver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/patch/relpath"
	"github.com/orchestra/orchestra/protocol"
)

// ResolveExternalPatches converts External Patch objects into Internal Ops v1.
//
// It intentionally produces strict ops and relies on the applier's strict+fuzzy policy
// for safe application.
func ResolveExternalPatches(projectRoot string, patchList []patches.Patch) ([]ops.AnyOp, error) {
	if strings.TrimSpace(projectRoot) == "" {
		return nil, fmt.Errorf("projectRoot is empty")
	}
	if len(patchList) == 0 {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "no patches provided", nil)
	}

	out := make([]ops.AnyOp, 0, len(patchList))

	for _, p := range patchList {
		path, perr := normalizeRelPath(p.Path)
		if perr != nil {
			return nil, perr
		}
		p.Path = path

		switch p.Type {
		case patches.TypeFileSearchReplace:
			op, err := resolveSearchReplace(projectRoot, p)
			if err != nil {
				return nil, err
			}
			rr := op
			out = append(out, ops.AnyOp{Op: rr.Op, Path: rr.Path, ReplaceRange: &rr})

		case patches.TypeFileUnifiedDiff:
			op, err := resolveUnifiedDiff(projectRoot, p)
			if err != nil {
				return nil, err
			}
			rr := op
			out = append(out, ops.AnyOp{Op: rr.Op, Path: rr.Path, ReplaceRange: &rr})

		case patches.TypeFileWriteAtomic:
			anyOp, err := resolveWriteAtomic(projectRoot, p)
			if err != nil {
				return nil, err
			}
			out = append(out, anyOp)

		default:
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "unsupported patch type", map[string]any{
				"type": p.Type,
				"path": p.Path,
			})
		}
	}

	return out, nil
}

func resolveSearchReplace(projectRoot string, p patches.Patch) (ops.ReplaceRangeOp, error) {
	if strings.TrimSpace(p.Search) == "" {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "search is empty", map[string]any{
			"path": p.Path,
			"type": p.Type,
		})
	}
	// L4 in audit ledger: reject no-op `search == replace`. Such a patch is
	// either a model bug or wasted LLM cycles — surface as InvalidLLMOutput
	// so the model has to re-think instead of "succeeding" on a no-op.
	if p.Search == p.Replace {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "search and replace are identical (no-op patch)", map[string]any{
			"path": p.Path,
			"type": p.Type,
		})
	}
	// replace can be empty (deletion).

	before, _, err := readFileOrEmpty(projectRoot, p.Path)
	if err != nil {
		return ops.ReplaceRangeOp{}, err
	}

	start, end, matches, strategy := forgivingFind(string(before), p.Search)
	if matches == 0 {
		detail := map[string]any{
			"path":     p.Path,
			"search":   preview(p.Search, 200),
			"fileHash": fsutil.ComputeSHA256(before),
		}
		if hint := NearestRegionHint(before, p.Search); hint != "" {
			detail["nearest"] = hint
		}
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.StaleContent, "search block not found", detail)
	}
	if matches > 1 {
		// M13 in audit ledger: surface up to 5 line numbers so the model
		// can tell which spans collide and pick disambiguating context.
		// Re-scans the file (findUnique returned early at matches==2);
		// cost is amortised — only fires on the ambiguous path.
		detail := map[string]any{
			"path":     p.Path,
			"matches":  matches,
			"search":   preview(p.Search, 200),
			"strategy": strategy,
		}
		if strategy == "exact" {
			detail["match_lines"] = findAllMatchLines(string(before), p.Search, 5)
		}
		msg := "search block is ambiguous"
		if strategy != "" && strategy != "exact" {
			msg = "search block is ambiguous (" + strategy + ")"
		}
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.AmbiguousMatch, msg, detail)
	}

	startPos, err := posFromOffset(before, start)
	if err != nil {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "failed to compute start position", map[string]any{
			"path":  p.Path,
			"error": err.Error(),
		})
	}
	endPos, err := posFromOffset(before, end)
	if err != nil {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "failed to compute end position", map[string]any{
			"path":  p.Path,
			"error": err.Error(),
		})
	}

	return ops.ReplaceRangeOp{
		Op:   ops.OpFileReplaceRange,
		Path: p.Path,
		Range: ops.Range{
			Start: startPos,
			End:   endPos,
		},
		// Expected must be the *verbatim* bytes from the file at the
		// matched range (not p.Search): in the strict path they coincide,
		// but in the forgiving path the file's bytes carry trailing
		// whitespace / CRLF that p.Search lacks, and the applier's
		// strict re-check would otherwise reject.
		Expected:    string(before[start:end]),
		Replacement: fitReplacement(string(before[start:end]), p.Replace, string(before)),
		Conditions: ops.Conditions{
			FileHash:    p.FileHash,
			AllowFuzzy:  true,
			FuzzyWindow: 2,
		},
	}, nil
}

func resolveUnifiedDiff(projectRoot string, p patches.Patch) (ops.ReplaceRangeOp, error) {
	if strings.TrimSpace(p.Diff) == "" {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "diff is empty", map[string]any{
			"path": p.Path,
			"type": p.Type,
		})
	}

	before, _, err := readFileOrEmpty(projectRoot, p.Path)
	if err != nil {
		return ops.ReplaceRangeOp{}, err
	}

	after, err := applyUnifiedDiff(string(before), p.Diff)
	if err != nil {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.StaleContent, "failed to apply unified diff", map[string]any{
			"path":  p.Path,
			"error": err.Error(),
		})
	}

	// Whole-file replacement is the simplest safe op for diffs.
	endPos, err := posFromOffset(before, len(before))
	if err != nil {
		return ops.ReplaceRangeOp{}, protocol.NewError(protocol.InvalidLLMOutput, "failed to compute file end position", map[string]any{
			"path":  p.Path,
			"error": err.Error(),
		})
	}

	return ops.ReplaceRangeOp{
		Op:   ops.OpFileReplaceRange,
		Path: p.Path,
		Range: ops.Range{
			Start: ops.Position{Line: 0, Col: 0},
			End:   endPos,
		},
		Expected:    string(before),
		Replacement: after,
		Conditions: ops.Conditions{
			FileHash:   p.FileHash,
			AllowFuzzy: false,
		},
	}, nil
}

func resolveWriteAtomic(projectRoot string, p patches.Patch) (ops.AnyOp, error) {
	// Guardrails: require at least one safety condition.
	mustNotExist := false
	condHash := ""
	if p.Conditions != nil {
		mustNotExist = p.Conditions.MustNotExist
		condHash = strings.TrimSpace(p.Conditions.FileHash)
	}
	// Back-compat: accept top-level file_hash for write_atomic if provided.
	if condHash == "" {
		condHash = strings.TrimSpace(p.FileHash)
	}
	if !mustNotExist && condHash == "" {
		return ops.AnyOp{}, protocol.NewError(protocol.InvalidLLMOutput, "write_atomic requires conditions.must_not_exist=true or conditions.file_hash", map[string]any{
			"path": p.Path,
			"type": p.Type,
		})
	}

	// H8 in audit ledger: cap Content size so a malicious or buggy patch
	// can't OOM the process. 32 MiB easily covers every legitimate file
	// edit (generated lockfiles, large fixtures); anything beyond probably
	// reflects prompt-injection rather than real intent.
	const writeAtomicMaxBytes = 32 * 1024 * 1024
	if len(p.Content) > writeAtomicMaxBytes {
		return ops.AnyOp{}, protocol.NewError(protocol.InvalidLLMOutput, "write_atomic content exceeds 32 MiB limit", map[string]any{
			"path":      p.Path,
			"size":      len(p.Content),
			"max_bytes": writeAtomicMaxBytes,
		})
	}

	if err := checkNotDestructive(projectRoot, p, mustNotExist); err != nil {
		return ops.AnyOp{}, err
	}

	wa := ops.WriteAtomicOp{
		Op:      ops.OpFileWriteAtomic,
		Path:    p.Path,
		Content: p.Content,
		Mode:    p.Mode,
		Conditions: ops.WriteAtomicConditions{
			MustNotExist: mustNotExist,
			FileHash:     condHash,
		},
	}
	waCopy := wa
	return ops.AnyOp{Op: waCopy.Op, Path: waCopy.Path, WriteAtomic: &waCopy}, nil
}

func readFileOrEmpty(projectRoot, relPath string) ([]byte, string, error) {
	info, err := fsutil.ReadFile(projectRoot, filepath.FromSlash(relPath))
	if err != nil {
		// Path traversal gets mapped to a stable error code.
		if strings.Contains(err.Error(), "invalid file path") {
			return nil, "", protocol.NewError(protocol.PathTraversal, "path escapes workspace", map[string]any{"path": relPath})
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, fsutil.ComputeSHA256(nil), nil
		}
		return nil, "", err
	}
	b := []byte(info.Content)
	return b, fsutil.ComputeSHA256(b), nil
}

// normalizeRelPath is a thin wrapper around relpath.Normalize kept so
// existing callers in this file don't need to change. S5 in audit ledger
// (Sprint 6) — duplicate of the previously local implementation now lives
// in internal/relpath and is also used by applier.safeAbsPath.
func normalizeRelPath(p string) (string, *protocol.Error) {
	return relpath.Normalize(p)
}

func preview(s string, max int) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "\n...(truncated)"
}

// findAllMatchLines returns the 1-based line numbers of up to `cap`
// occurrences of needle in haystack (strict byte match). M13 in audit
// ledger: feeds into AmbiguousMatch error data so the LLM hint can name
// exactly which lines collide instead of just "ambiguous, N matches".
// Cap kept small (5 in callers) — listing 50 line numbers would bloat
// the hint past usefulness.
func findAllMatchLines(haystack, needle string, cap int) []int {
	if needle == "" || cap <= 0 {
		return nil
	}
	out := make([]int, 0, cap)
	idx := 0
	for len(out) < cap {
		j := strings.Index(haystack[idx:], needle)
		if j < 0 {
			break
		}
		absOff := idx + j
		// 1-based line number = 1 + number of '\n' in haystack[:absOff].
		line := 1 + strings.Count(haystack[:absOff], "\n")
		out = append(out, line)
		idx = absOff + max(1, len(needle))
	}
	return out
}

func findUnique(haystack string, needle string) (start int, end int, matches int) {
	if needle == "" {
		return 0, 0, 0
	}
	idx := 0
	for {
		j := strings.Index(haystack[idx:], needle)
		if j < 0 {
			break
		}
		matches++
		if matches == 1 {
			start = idx + j
			end = start + len(needle)
		}
		if matches > 1 {
			return start, end, matches
		}
		idx = idx + j + max(1, len(needle))
	}
	return start, end, matches
}

// lineTrimmedFind is a forgiving variant of findUnique that ignores trailing
// whitespace on every line and CRLF/LF differences. It is called only when
// strict findUnique returned 0 matches.
//
// Returns offsets into the *original* haystack so the resulting op stays
// byte-accurate against the on-disk file. Counts up to 2 occurrences:
// caller treats matches==0 as StaleContent and matches>1 as AmbiguousMatch,
// exactly like findUnique.
func lineTrimmedFind(haystack, needle string) (start, end, matches int) {
	if needle == "" {
		return 0, 0, 0
	}
	normHay, hayMap := normalizeTrailingWS(haystack)
	normNeedle, _ := normalizeTrailingWS(needle)
	if normNeedle == "" {
		return 0, 0, 0
	}

	idx := 0
	for {
		j := strings.Index(normHay[idx:], normNeedle)
		if j < 0 {
			break
		}
		matches++
		if matches == 1 {
			start = hayMap[idx+j]
			end = hayMap[idx+j+len(normNeedle)]
		}
		if matches > 1 {
			return start, end, matches
		}
		idx = idx + j + max(1, len(normNeedle))
	}
	return start, end, matches
}

// normalizeTrailingWS returns:
//   - normalized: a copy of s with `\r\n` collapsed to `\n` and trailing
//     `[ \t]+` removed from each line.
//   - origIdx: a slice of length len(normalized)+1 where origIdx[i] is the
//     byte offset in s that the normalized byte at position i was copied
//     from. origIdx[len(normalized)] == len(s) so callers can compute
//     end-of-match offsets cleanly.
func normalizeTrailingWS(s string) (normalized string, origIdx []int) {
	var b strings.Builder
	b.Grow(len(s))
	origIdx = make([]int, 0, len(s)+1)

	i := 0
	for i < len(s) {
		nl := strings.IndexByte(s[i:], '\n')
		var lineEnd int
		hasNL := false
		if nl < 0 {
			lineEnd = len(s)
		} else {
			lineEnd = i + nl
			hasNL = true
		}

		// Compute trim point: walk backwards over space/tab from lineEnd.
		// If the line ends with "\r\n", lineEnd points at the '\n', and we
		// must also skip the '\r' before trimming whitespace.
		contentEnd := lineEnd
		if hasNL && contentEnd > i && s[contentEnd-1] == '\r' {
			contentEnd-- // exclude the '\r' (collapse CRLF → LF)
		}
		for contentEnd > i {
			c := s[contentEnd-1]
			if c == ' ' || c == '\t' {
				contentEnd--
				continue
			}
			break
		}

		// Emit the trimmed line content with its original indices.
		for k := i; k < contentEnd; k++ {
			b.WriteByte(s[k])
			origIdx = append(origIdx, k)
		}
		// Emit the '\n' if there was one.
		if hasNL {
			b.WriteByte('\n')
			origIdx = append(origIdx, lineEnd) // record index of '\n' in s
			i = lineEnd + 1
		} else {
			i = lineEnd
		}
	}

	// Sentinel for end-of-string offset lookups.
	origIdx = append(origIdx, len(s))
	return b.String(), origIdx
}

// normalizeLeadingAndTrailingWS returns a copy of s with CRLF→LF, trailing
// whitespace stripped per line, and leading tabs expanded to 4 spaces per tab.
//
// origIdx[i] is the byte offset in s that normalized byte i corresponds to.
// When a single tab expands to 4 spaces, all 4 entries point to the tab's
// original offset. origIdx[len(normalized)] == len(s) (end-of-match sentinel).
func normalizeLeadingAndTrailingWS(s string) (normalized string, origIdx []int) {
	var b strings.Builder
	b.Grow(len(s) * 2)
	origIdx = make([]int, 0, len(s)+1)

	i := 0
	for i < len(s) {
		nl := strings.IndexByte(s[i:], '\n')
		var lineEnd int
		hasNL := false
		if nl < 0 {
			lineEnd = len(s)
		} else {
			lineEnd = i + nl
			hasNL = true
		}

		// Strip trailing WS and CRLF.
		contentEnd := lineEnd
		if hasNL && contentEnd > i && s[contentEnd-1] == '\r' {
			contentEnd--
		}
		for contentEnd > i {
			c := s[contentEnd-1]
			if c == ' ' || c == '\t' {
				contentEnd--
			} else {
				break
			}
		}

		// Find end of leading whitespace.
		leadEnd := i
		for leadEnd < contentEnd && (s[leadEnd] == ' ' || s[leadEnd] == '\t') {
			leadEnd++
		}

		// Emit leading whitespace; expand tabs to 4 spaces.
		for k := i; k < leadEnd; k++ {
			if s[k] == '\t' {
				for sp := 0; sp < 4; sp++ {
					b.WriteByte(' ')
					origIdx = append(origIdx, k)
				}
			} else {
				b.WriteByte(s[k])
				origIdx = append(origIdx, k)
			}
		}

		// Emit the non-leading content verbatim.
		for k := leadEnd; k < contentEnd; k++ {
			b.WriteByte(s[k])
			origIdx = append(origIdx, k)
		}

		if hasNL {
			b.WriteByte('\n')
			origIdx = append(origIdx, lineEnd)
			i = lineEnd + 1
		} else {
			i = lineEnd
		}
	}

	origIdx = append(origIdx, len(s))
	return b.String(), origIdx
}

// indentFlexibleFind is a forgiving variant of lineTrimmedFind that also
// normalises leading whitespace (tabs expanded to 4 spaces per tab). Called
// only when both findUnique and lineTrimmedFind returned 0 matches.
//
// Matches are only accepted when they start at a line boundary (position 0 or
// immediately after '\n' in the normalised haystack). This prevents false
// positives such as a 1-tab-indented needle matching inside a 2-tab-indented
// line (e.g. "    hello" found at offset 4 of "        hello").
func forgivingFind(haystack, needle string) (start, end, matches int, strategy string) {
	start, end, matches = findUnique(haystack, needle)
	if matches != 0 {
		return wholeLineBreak(haystack, start), end, matches, "exact"
	}
	passes := []struct {
		name string
		fn   func(string, string) (int, int, int)
	}{
		{"line-trimmed", lineTrimmedFind},
		{"indent-flexible", indentFlexibleFind},
		{"whitespace-normalized", whitespaceNormalizedFind},
		{"escape-normalized", escapeNormalizedFind},
		{"trimmed-boundary", trimmedBoundaryFind},
		{"block-anchor", blockAnchorFind},
		{"fuzzy-block", fuzzyBlockFind},
		{"double-anchor", doubleAnchorFind},
	}
	for _, p := range passes {
		start, end, matches = p.fn(haystack, needle)
		if matches != 0 {
			return wholeLineBreak(haystack, start), end, matches, p.name
		}
	}
	return 0, 0, 0, ""
}

// wholeLineBreak moves the start of a match that begins at the "\n" of a
// "\r\n" back to its "\r". A search block that begins with a line break
// matches there whichever pass finds it, and the "\r" left in front of the
// replacement was one too many: "\r\r\n".
func wholeLineBreak(haystack string, start int) int {
	if start > 0 && start < len(haystack) && haystack[start] == '\n' && haystack[start-1] == '\r' {
		return start - 1
	}
	return start
}

func indentFlexibleFind(haystack, needle string) (start, end, matches int) {
	if needle == "" {
		return 0, 0, 0
	}
	normHay, hayMap := normalizeLeadingAndTrailingWS(haystack)
	normNeedle, _ := normalizeLeadingAndTrailingWS(needle)
	if normNeedle == "" {
		return 0, 0, 0
	}

	idx := 0
	for {
		j := strings.Index(normHay[idx:], normNeedle)
		if j < 0 {
			break
		}
		absJ := idx + j
		// Reject matches that don't start at a line boundary.
		if absJ != 0 && normHay[absJ-1] != '\n' {
			idx = absJ + 1
			continue
		}
		matches++
		if matches == 1 {
			start = hayMap[absJ]
			end = hayMap[absJ+len(normNeedle)]
		}
		if matches > 1 {
			return start, end, matches
		}
		idx = absJ + max(1, len(normNeedle))
	}
	return start, end, matches
}

// whitespaceNormalizedFind collapses runs of spaces/tabs within each line to a
// single space (after CRLF→LF and per-line trailing trim). Phase 11 pass 4.
func whitespaceNormalizedFind(haystack, needle string) (start, end, matches int) {
	if needle == "" {
		return 0, 0, 0
	}
	normHay, hayMap := normalizeWhitespaceInternal(haystack)
	normNeedle, _ := normalizeWhitespaceInternal(needle)
	if normNeedle == "" {
		return 0, 0, 0
	}

	idx := 0
	for {
		j := strings.Index(normHay[idx:], normNeedle)
		if j < 0 {
			break
		}
		matches++
		if matches == 1 {
			start = hayMap[idx+j]
			end = hayMap[idx+j+len(normNeedle)]
		}
		if matches > 1 {
			return start, end, matches
		}
		idx = idx + j + max(1, len(normNeedle))
	}
	return start, end, matches
}

// normalizeWhitespaceInternal normalises each line: CRLF→LF, trailing WS stripped,
// consecutive spaces/tabs collapsed to one space. origIdx maps normalized bytes
// back to original offsets (same contract as normalizeTrailingWS).
func normalizeWhitespaceInternal(s string) (normalized string, origIdx []int) {
	var b strings.Builder
	b.Grow(len(s))
	origIdx = make([]int, 0, len(s)+1)

	i := 0
	for i < len(s) {
		nl := strings.IndexByte(s[i:], '\n')
		var lineEnd int
		hasNL := false
		if nl < 0 {
			lineEnd = len(s)
		} else {
			lineEnd = i + nl
			hasNL = true
		}

		contentEnd := lineEnd
		if hasNL && contentEnd > i && s[contentEnd-1] == '\r' {
			contentEnd--
		}
		for contentEnd > i {
			c := s[contentEnd-1]
			if c == ' ' || c == '\t' {
				contentEnd--
			} else {
				break
			}
		}

		k := i
		inWSRun := false
		for k < contentEnd {
			c := s[k]
			if c == ' ' || c == '\t' {
				if !inWSRun {
					b.WriteByte(' ')
					origIdx = append(origIdx, k)
					inWSRun = true
				}
				k++
				continue
			}
			inWSRun = false
			b.WriteByte(c)
			origIdx = append(origIdx, k)
			k++
		}

		if hasNL {
			b.WriteByte('\n')
			origIdx = append(origIdx, lineEnd)
			i = lineEnd + 1
		} else {
			i = lineEnd
		}
	}

	origIdx = append(origIdx, len(s))
	return b.String(), origIdx
}

// escapeNormalizedFind unescapes JSON-style sequences in needle (\n, \t, \",
// \\, etc.) then retries strict substring search. Phase 11 pass 5.
func escapeNormalizedFind(haystack, needle string) (start, end, matches int) {
	unescaped := unescapeSearchString(needle)
	if unescaped == needle {
		return 0, 0, 0
	}
	return findUnique(haystack, unescaped)
}

func unescapeSearchString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 'n':
			b.WriteByte('\n')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		case '\\':
			b.WriteByte('\\')
			i++
		case '"':
			b.WriteByte('"')
			i++
		case '\'':
			b.WriteByte('\'')
			i++
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

const boundaryTrimChars = " \t\r\n"

// trimmedBoundaryFind trims whitespace only at the start/end of the whole search
// block, finds the inner core in haystack, and maps back to original bytes.
// The match takes back as many whitespace characters on each side as the block
// had, a line break being one of them whether it is "\n" or "\r\n".
// Phase 11 pass 6.
func trimmedBoundaryFind(haystack, needle string) (start, end, matches int) {
	unixNeedle := strings.ReplaceAll(needle, "\r\n", "\n")
	inner := matchLineEndings(strings.Trim(unixNeedle, boundaryTrimChars), haystack)
	if inner == "" {
		return 0, 0, 0
	}
	leadTrim := len(unixNeedle) - len(strings.TrimLeft(unixNeedle, boundaryTrimChars))
	trailTrim := len(unixNeedle) - len(strings.TrimRight(unixNeedle, boundaryTrimChars))

	idx := 0
	for {
		j := strings.Index(haystack[idx:], inner)
		if j < 0 {
			break
		}
		absStart := idx + j
		absEnd := absStart + len(inner)

		expStart := absStart
		for trimmed := 0; trimmed < leadTrim && expStart > 0 && isBoundaryWS(haystack[expStart-1]); trimmed++ {
			expStart = wholeLineBreak(haystack, expStart-1)
		}

		expEnd := absEnd
		for trimmed := 0; trimmed < trailTrim && expEnd < len(haystack) && isBoundaryWS(haystack[expEnd]); trimmed++ {
			if strings.HasPrefix(haystack[expEnd:], "\r\n") {
				expEnd++
			}
			expEnd++
		}

		matches++
		if matches == 1 {
			start, end = expStart, expEnd
		}
		if matches > 1 {
			return start, end, matches
		}
		idx = absStart + max(1, len(inner))
	}
	return start, end, matches
}

func isBoundaryWS(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// blockAnchorFind locates a multi-line block by matching trimmed first and last
// lines (strict anchors) with the same line count as needle. Phase 11 pass 7
// (A2).
//
// The middle lines must agree too (middleAgrees). They were taken from the
// file unchecked (LLM-12): a search block whose first and last lines were
// unique matched any body of the same length between them, and the whole
// function was replaced with text written against a body the model had
// never read.
func blockAnchorFind(haystack, needle string) (start, end, matches int) {
	needleLines := splitBlockLines(needle)
	if len(needleLines) < 2 {
		return 0, 0, 0
	}
	firstAnchor := trimAnchorLine(needleLines[0])
	lastAnchor := trimAnchorLine(needleLines[len(needleLines)-1])
	if firstAnchor == "" || lastAnchor == "" {
		return 0, 0, 0
	}

	hayLines, lineStarts := blockLinesAndOffsets(haystack)
	if len(hayLines) < len(needleLines) {
		return 0, 0, 0
	}

	for i := 0; i <= len(hayLines)-len(needleLines); i++ {
		if trimAnchorLine(hayLines[i]) != firstAnchor {
			continue
		}
		j := i + len(needleLines) - 1
		if trimAnchorLine(hayLines[j]) != lastAnchor {
			continue
		}
		if !middleAgrees(hayLines[i:j+1], needleLines) {
			continue
		}
		matches++
		if matches == 1 {
			start = lineStarts[i]
			end = blockEnd(haystack, needle, hayLines, lineStarts, j)
		}
		if matches > 1 {
			return start, end, matches
		}
	}
	return start, end, matches
}

func splitBlockLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func trimAnchorLine(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), " \t\r")
}

// blockLinesAndOffsets returns the lines of haystack without their line breaks,
// and the offset in haystack at which each begins. The offsets are into the
// text as given: counted in a copy with "\r\n" made "\n", they fell one byte
// short for every CRLF line above, and the edit landed that much too early.
func blockLinesAndOffsets(haystack string) (lines []string, starts []int) {
	start := 0
	for {
		starts = append(starts, start)
		nl := strings.IndexByte(haystack[start:], '\n')
		if nl < 0 {
			return append(lines, haystack[start:]), starts
		}
		lines = append(lines, strings.TrimSuffix(haystack[start:start+nl], "\r"))
		start += nl + 1
	}
}

// blockEnd is where a match whose last line is j ends in haystack: with the
// line break after that line only when the needle ends with one. A break the
// needle does not have is not the edit's to replace; taken anyway, the next
// line was glued to the replacement.
func blockEnd(haystack, needle string, lines []string, starts []int, j int) int {
	if !strings.HasSuffix(needle, "\n") {
		return starts[j] + len(lines[j])
	}
	if j+1 < len(starts) {
		return starts[j+1]
	}
	return len(haystack)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// posFromOffset converts a byte offset within `content` to a Position
// (0-based line, 0-based UTF-8 byte column). `off == len(content)` is valid
// — it returns the position one past the last byte, which equates to "end
// of the last line" (or "start of phantom new line" when content ends in
// `\n`). Both representations are accepted by applier.offsetForPos.
//
// M9 in audit ledger: the EOF behaviour is subtle; the unit test below
// pins the contract so future refactors don't drift.
func posFromOffset(content []byte, off int) (ops.Position, error) {
	if off < 0 || off > len(content) {
		return ops.Position{}, fmt.Errorf("offset out of range")
	}
	lineStarts := computeLineStarts(content)
	// Find the last lineStart <= off.
	i := sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off })
	line := i - 1
	if line < 0 {
		line = 0
	}
	col := off - lineStarts[line]
	return ops.Position{Line: line, Col: col}, nil
}

func computeLineStarts(content []byte) []int {
	starts := make([]int, 0, 64)
	starts = append(starts, 0)
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// --- unified diff ---

type hunk struct {
	oldStart int
	oldCount int
	newStart int
	newCount int
	lines    []string
}

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func applyUnifiedDiff(original string, diffText string) (string, error) {
	// H10 in audit ledger: preserve the original file's line-ending
	// convention. Previously we normalised everything to LF and emitted
	// LF — silently converting CRLF files on every apply, churning every
	// subsequent commit. Detect CRLF on input, normalise for matching,
	// re-apply at the end.
	originalCRLF := strings.Contains(original, "\r\n")
	original = strings.ReplaceAll(original, "\r\n", "\n")
	diffText = strings.ReplaceAll(diffText, "\r\n", "\n")

	origLines, origHasNL := splitLines(original)
	hunks, err := parseUnifiedDiff(diffText)
	if err != nil {
		return "", err
	}
	if len(hunks) == 0 {
		return "", fmt.Errorf("no hunks found")
	}

	var out []string
	origIdx := 0

	for _, h := range hunks {
		// Unified diff uses 1-based line numbers; for new files oldStart may be 0.
		target := h.oldStart - 1
		if h.oldStart == 0 {
			target = 0
		}
		if target < origIdx {
			return "", fmt.Errorf("hunk overlaps previous hunks")
		}
		if target > len(origLines) {
			return "", fmt.Errorf("hunk starts beyond end of file")
		}

		out = append(out, origLines[origIdx:target]...)
		origIdx = target

		for _, l := range h.lines {
			if l == "" {
				// empty context/add/remove line (prefix-only) is valid
				continue
			}
			prefix := l[0]
			body := ""
			if len(l) > 1 {
				body = l[1:]
			}
			switch prefix {
			case ' ':
				if origIdx >= len(origLines) {
					return "", fmt.Errorf("context exceeds file length")
				}
				if origLines[origIdx] != body {
					return "", fmt.Errorf("context mismatch at line %d", origIdx+1)
				}
				out = append(out, body)
				origIdx++
			case '-':
				if origIdx >= len(origLines) {
					return "", fmt.Errorf("remove exceeds file length")
				}
				if origLines[origIdx] != body {
					return "", fmt.Errorf("remove mismatch at line %d", origIdx+1)
				}
				origIdx++
			case '+':
				out = append(out, body)
			case '\\':
				// "\ No newline at end of file" - ignore
			default:
				return "", fmt.Errorf("invalid hunk line prefix: %q", prefix)
			}
		}
	}

	out = append(out, origLines[origIdx:]...)
	res := strings.Join(out, "\n")
	if origHasNL && res != "" {
		res += "\n"
	}
	// If original was empty and had no newline, keep it as-is.
	if origHasNL && original == "" && res == "" {
		res = "\n"
	}
	// M15 in audit ledger: when adding lines to a previously-empty file,
	// `origHasNL` is false (no newline to detect) so the trailing-newline
	// rule above doesn't fire and the new file ends without `\n`. Almost
	// every text format expects a trailing newline; add one when we wrote
	// content into a brand-new file. The diff-as-creation path here is
	// triggered by `oldStart == 0` (see hunk loop above).
	if !origHasNL && original == "" && res != "" && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	// Restore CRLF if the original file used it. The hunk-line bodies
	// never contained \r (we stripped it at the top), and \n we added
	// between lines + at EOF gets bumped up to \r\n.
	if originalCRLF {
		res = strings.ReplaceAll(res, "\n", "\r\n")
	}
	return res, nil
}

func parseUnifiedDiff(diffText string) ([]hunk, error) {
	lines := strings.Split(diffText, "\n")
	var hunks []hunk

	// M14 in audit ledger: each `file.unified_diff` patch targets exactly
	// one file (p.Path). Multi-file diffs would silently merge hunks across
	// files since the per-hunk parser ignores `--- file` / `+++ file`
	// markers. Reject upfront so a misuse fails with a clear error rather
	// than corrupting the target file.
	for _, l := range lines {
		if strings.HasPrefix(l, "diff --git ") {
			return nil, fmt.Errorf("multi-file unified diff is not supported in a single patch; provide one file.unified_diff patch per file")
		}
	}

	i := 0
	for i < len(lines) {
		line := lines[i]
		if !strings.HasPrefix(line, "@@") {
			i++
			continue
		}
		m := hunkHeaderRe.FindStringSubmatch(line)
		if len(m) == 0 {
			return nil, fmt.Errorf("invalid hunk header: %q", line)
		}
		oldStart := atoi(m[1])
		oldCount := 1
		if m[2] != "" {
			oldCount = atoi(m[2])
		}
		newStart := atoi(m[3])
		newCount := 1
		if m[4] != "" {
			newCount = atoi(m[4])
		}

		i++
		var hLines []string
		for i < len(lines) {
			if strings.HasPrefix(lines[i], "@@") {
				break
			}
			// Stop if next file header begins (rare when diff contains multiple files).
			if strings.HasPrefix(lines[i], "diff --git ") || strings.HasPrefix(lines[i], "--- ") || strings.HasPrefix(lines[i], "+++ ") {
				// treat as separator; next loop will skip until next @@
				break
			}
			hLines = append(hLines, lines[i])
			i++
		}

		// H10 in audit ledger: enforce that the actual `-`/` ` and
		// `+`/` ` line counts inside the hunk match the header's
		// oldCount/newCount declarations. A malformed hunk with
		// "-3 +1" header but 5 actual `-` lines previously applied
		// anyway and silently corrupted the file. `\ No newline at
		// end of file` and entirely empty lines (some diff tools
		// emit them) do not count toward either side.
		var gotOld, gotNew int
		for _, l := range hLines {
			if l == "" || strings.HasPrefix(l, "\\") {
				continue
			}
			switch l[0] {
			case ' ':
				gotOld++
				gotNew++
			case '-':
				gotOld++
			case '+':
				gotNew++
			}
		}
		if gotOld != oldCount {
			return nil, fmt.Errorf("hunk header @@-%d,%d +%d,%d@@ declares %d `-`/` ` lines but body has %d",
				oldStart, oldCount, newStart, newCount, oldCount, gotOld)
		}
		if gotNew != newCount {
			return nil, fmt.Errorf("hunk header @@-%d,%d +%d,%d@@ declares %d `+`/` ` lines but body has %d",
				oldStart, oldCount, newStart, newCount, newCount, gotNew)
		}

		hunks = append(hunks, hunk{
			oldStart: oldStart,
			oldCount: oldCount,
			newStart: newStart,
			newCount: newCount,
			lines:    hLines,
		})
	}

	return hunks, nil
}

func splitLines(s string) (lines []string, endsWithNewline bool) {
	if strings.HasSuffix(s, "\n") {
		endsWithNewline = true
		s = strings.TrimSuffix(s, "\n")
	}
	if s == "" {
		return nil, endsWithNewline
	}
	return strings.Split(s, "\n"), endsWithNewline
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// ApplySearchReplace applies search→replace on content using the forgiving
// matching cascade (see forgivingFind). Returns new content, or StaleContent /
// AmbiguousMatch protocol error if the search block is not found or ambiguous.
func ApplySearchReplace(content []byte, search, replace string) ([]byte, error) {
	if strings.TrimSpace(search) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "search is empty", nil)
	}
	s := string(content)

	start, end, matches, strategy := forgivingFind(s, search)
	if matches == 0 {
		detail := map[string]any{
			"search":   preview(search, 200),
			"fileHash": fsutil.ComputeSHA256(content),
		}
		if hint := NearestRegionHint(content, search); hint != "" {
			detail["nearest"] = hint
		}
		return nil, protocol.NewError(protocol.StaleContent, "search block not found", detail)
	}
	if matches > 1 {
		detail := map[string]any{
			"matches":  matches,
			"search":   preview(search, 200),
			"strategy": strategy,
		}
		msg := "search block is ambiguous"
		if strategy != "" && strategy != "exact" {
			msg = "search block is ambiguous (" + strategy + ")"
		}
		return nil, protocol.NewError(protocol.AmbiguousMatch, msg, detail)
	}

	var buf strings.Builder
	buf.WriteString(s[:start])
	buf.WriteString(fitReplacement(s[start:end], replace, s))
	buf.WriteString(s[end:])
	return []byte(buf.String()), nil
}

// fitReplacement is replace as it goes into file in place of matched: in the
// file's line endings, and keeping the "\r" a trimmed match took from the end
// of a CRLF line. The match stops before that line's "\n", so whatever the
// replacement's last line is — an empty one too, when the search ended with a
// line break and matched the blank line after it — it needs the "\r" back, or
// the line is left on a bare LF. The line break a match begins with ends the
// line before the edit: it keeps its "\r" too, in a mostly-LF file whose
// replacement stays in LF.
func fitReplacement(matched, replace, file string) string {
	r := matchLineEndings(replace, file)
	if strings.HasPrefix(matched, "\r\n") && strings.HasPrefix(r, "\n") {
		r = "\r" + r
	}
	if strings.HasSuffix(matched, "\r") && !strings.HasSuffix(r, "\r") {
		r += "\r"
	}
	return r
}

// matchLineEndings writes replace with the line endings of the file it goes
// into. A model writes "\n" whatever the file uses; spliced into a CRLF file as
// is, every edited line ended in a bare LF — a mixed file, and a diff that shows
// each edit's untouched neighbours as changed. A file that is mostly LF, or
// has no line breaks, takes replace as it is.
func matchLineEndings(replace, file string) string {
	crlf := strings.Count(file, "\r\n")
	if crlf == 0 || crlf*2 < strings.Count(file, "\n") || !strings.Contains(replace, "\n") {
		return replace
	}
	return strings.ReplaceAll(strings.ReplaceAll(replace, "\r\n", "\n"), "\n", "\r\n")
}

// ApplyUnifiedDiff applies a unified diff to content. Returns new content, or a
// StaleContent protocol error if the diff cannot be applied.
func ApplyUnifiedDiff(content []byte, diffText string) ([]byte, error) {
	result, err := applyUnifiedDiff(string(content), diffText)
	if err != nil {
		return nil, protocol.NewError(protocol.StaleContent, "failed to apply unified diff", map[string]any{
			"error": err.Error(),
		})
	}
	return []byte(result), nil
}
