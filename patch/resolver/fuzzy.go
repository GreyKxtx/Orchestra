package resolver

import "strings"

// levenshteinDistance returns the edit distance between two strings (runes).
func levenshteinDistance(a, b string) int {
	if a == b {
		return 0
	}
	ra := []rune(a)
	rb := []rune(b)
	na, nb := len(ra), len(rb)
	if na == 0 {
		return nb
	}
	if nb == 0 {
		return na
	}
	if na < nb {
		ra, rb = rb, ra
		na, nb = nb, na
	}

	prev := make([]int, nb+1)
	cur := make([]int, nb+1)
	for j := 0; j <= nb; j++ {
		prev[j] = j
	}
	for i := 1; i <= na; i++ {
		cur[0] = i
		for j := 1; j <= nb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := cur[j-1] + 1
			sub := prev[j-1] + cost
			cur[j] = minInt(del, minInt(ins, sub))
		}
		prev, cur = cur, prev
	}
	return prev[nb]
}

func lineSimilarity(a, b string) float64 {
	a = trimAnchorLine(a)
	b = trimAnchorLine(b)
	if a == b {
		return 1.0
	}
	maxLen := len([]rune(a))
	if lb := len([]rune(b)); lb > maxLen {
		maxLen = lb
	}
	if maxLen == 0 {
		return 1.0
	}
	d := levenshteinDistance(a, b)
	return 1.0 - float64(d)/float64(maxLen)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// fuzzyLineMinRatio is the per-line similarity floor for fuzzyBlockFind (E4).
const fuzzyLineMinRatio = 0.85

// anchorLineMinRatio is the similarity floor for first/last lines in fuzzyBlockFind.
const anchorLineMinRatio = 0.90

// fuzzyBlockFind matches first/last lines with bounded Levenshtein (≥ anchorLineMinRatio)
// and middle lines with ≥ fuzzyLineMinRatio. Same line count as needle. E4 pass 8.
func fuzzyBlockFind(haystack, needle string) (start, end, matches int) {
	needleLines := splitBlockLines(needle)
	if len(needleLines) < 3 {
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
		if lineSimilarity(hayLines[i], needleLines[0]) < anchorLineMinRatio {
			continue
		}
		j := i + len(needleLines) - 1
		if lineSimilarity(hayLines[j], needleLines[len(needleLines)-1]) < anchorLineMinRatio {
			continue
		}
		ok := true
		for k := 1; k < len(needleLines)-1; k++ {
			if lineSimilarity(hayLines[i+k], needleLines[k]) < fuzzyLineMinRatio {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		// Skip windows already matched by strict block-anchor (exact first/last).
		if trimAnchorLine(hayLines[i]) == firstAnchor && trimAnchorLine(hayLines[j]) == lastAnchor {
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

// doubleAnchorFind uses the first two and last two non-empty trimmed lines as
// anchors, and the lines between them must agree (middleAgrees, LLM-12).
// Phase 11 pass 9 (E4).
//
// A window counts blank lines at either end as lines, so one block fits
// several windows when blank lines surround it: it is one match, and where it
// begins and ends is what the needle's own blank lines say. Taken from the
// window, an edit swallowed the blank line after a block for the one the
// needle had before it, or came out ambiguous with itself.
func doubleAnchorFind(haystack, needle string) (start, end, matches int) {
	needleLines := splitBlockLines(needle)
	needleAnchors := nonEmptyTrimmedLines(needleLines)
	if len(needleAnchors) < 4 {
		return 0, 0, 0
	}
	lead, trail := blankEdges(needleLines)
	a1, a2 := needleAnchors[0], needleAnchors[1]
	b1, b2 := needleAnchors[len(needleAnchors)-2], needleAnchors[len(needleAnchors)-1]

	hayLines, lineStarts := blockLinesAndOffsets(haystack)
	if len(hayLines) < len(needleLines) {
		return 0, 0, 0
	}

	matched := -1 // the first line of the block matched last
	for i := 0; i <= len(hayLines)-len(needleLines); i++ {
		window := hayLines[i : i+len(needleLines)]
		winAnchors := nonEmptyTrimmedLines(window)
		if len(winAnchors) < 4 {
			continue
		}
		if winAnchors[0] != a1 || winAnchors[1] != a2 {
			continue
		}
		if winAnchors[len(winAnchors)-2] != b1 || winAnchors[len(winAnchors)-1] != b2 {
			continue
		}
		if !middleAgrees(window, needleLines) {
			continue
		}
		above, below := blankEdges(window)
		first, last := i+above, i+len(needleLines)-1-below
		if first == matched {
			continue
		}
		matched = first
		matches++
		if matches == 1 {
			start = blockStart(hayLines, lineStarts, first, lead)
			for n := trail; n > 0 && last+1 < len(hayLines) && trimAnchorLine(hayLines[last+1]) == ""; n-- {
				last++
			}
			end = blockEnd(haystack, needle, hayLines, lineStarts, last)
		}
		if matches > 1 {
			return start, end, matches
		}
	}
	return start, end, matches
}

// blankEdges is how many blank lines a block begins and ends with.
func blankEdges(lines []string) (lead, trail int) {
	for lead < len(lines) && trimAnchorLine(lines[lead]) == "" {
		lead++
	}
	for trail < len(lines)-lead && trimAnchorLine(lines[len(lines)-1-trail]) == "" {
		trail++
	}
	return lead, trail
}

// blockStart is where a match whose first non-blank line is i begins when the
// needle opens with lead blank lines: it takes back that many line breaks from
// above, the one that ends the line before once the blank lines run out.
func blockStart(lines []string, starts []int, i, lead int) int {
	for ; lead > 0 && i > 0; lead-- {
		i--
		if trimAnchorLine(lines[i]) != "" {
			return starts[i] + len(lines[i])
		}
	}
	return starts[i]
}

func nonEmptyTrimmedLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		t := trimAnchorLine(ln)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// middleAgrees reports whether a window of the file says what the needle
// says, line for line, blank lines aside: each non-empty line equal once
// runs of whitespace are collapsed, or as similar as fuzzyBlockFind asks of
// its middle lines. The anchor passes tolerate drift — indentation, a
// misremembered token — not a different body between two matching lines.
func middleAgrees(window, needle []string) bool {
	a, b := collapsedLines(window), collapsedLines(needle)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && lineSimilarity(a[i], b[i]) < fuzzyLineMinRatio {
			return false
		}
	}
	return true
}

// collapsedLines is lines' non-empty lines with each run of whitespace made
// one space.
func collapsedLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		if f := strings.Fields(ln); len(f) > 0 {
			out = append(out, strings.Join(f, " "))
		}
	}
	return out
}
