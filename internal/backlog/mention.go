package backlog

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mentions are the ids with the prefix that a commit's message names, in their
// order and each once. An id inside a path, an address or another word is a
// part of that and names nothing.
func Mentions(message, prefix string) []string {
	if !ValidID(prefix + "-1") {
		return nil
	}
	var out []string
	for _, piece := range strings.FieldsFunc(message, betweenPieces) {
		if strings.ContainsAny(piece, `/\@`) {
			continue
		}
		for at := 0; ; {
			i := strings.Index(piece[at:], prefix+"-")
			if i < 0 {
				break
			}
			start := at + i
			end := start + len(prefix) + 1
			for end < len(piece) && '0' <= piece[end] && piece[end] <= '9' {
				end++
			}
			at = end
			id := piece[start:end]
			if ValidID(id) && standsAlone(piece[:start], piece[end:]) && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// betweenPieces splits a message into words with the signs written against
// them, so that a link's text and its address are two.
func betweenPieces(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("()[]<>\"`«»", r)
}

func standsAlone(before, after string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	if before != "" && (inWord(last) || strings.ContainsRune("-.=&%", last)) {
		return false
	}
	next, size := utf8.DecodeRuneInString(after)
	if after == "" {
		return true
	}
	if inWord(next) {
		return false
	}
	// "ORC-12." ends a sentence, ORC-12.md is a file; the same with a hyphen.
	if next == '.' || next == '-' {
		following, _ := utf8.DecodeRuneInString(after[size:])
		return after[size:] == "" || !inWord(following)
	}
	return true
}

func inWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
