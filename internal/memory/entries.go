package memory

import (
	"strings"
)

const entrySep = "\n---\n"

// splitEntries splits markdown files that use --- delimiters (memory_write format).
// Returns entries in file order (oldest first).
func splitEntries(content string) []string {
	var out []string
	for _, e := range entrySpans(content) {
		out = append(out, e.text)
	}
	return out
}

// entrySpan is one entry and the bytes of the file that go with it: from the
// separator before it to the one after it. The first has all that stands
// before it, the last all that stands after it.
type entrySpan struct {
	text     string
	from, to int
}

func entrySpans(content string) []entrySpan {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil
	}
	at := strings.Index(content, trimmed)
	end := at + len(trimmed)
	// Entries are written as "\n---\n<body>", so a file starts with a
	// separator. TrimSpace above has already turned that leading "\n---\n"
	// into "---\n", which Split can no longer cut — without this the first
	// stored fact carries a stray "---" into every search hit, memory_read
	// response and injected prompt.
	if strings.HasPrefix(trimmed, "---\n") {
		at += len("---\n")
	}
	var out []entrySpan
	for from := 0; ; {
		to, last := end, true
		if i := strings.Index(content[at:end], entrySep); i >= 0 {
			to, last = at+i, false
		}
		text := strings.TrimSpace(content[at:to])
		if last {
			to = len(content)
		}
		if text != "" {
			out = append(out, entrySpan{text, from, to})
		}
		if last {
			return out
		}
		from, at = to, to+len(entrySep)
	}
}

// IsPinnedEntry reports sticky facts that must survive agent.md compaction.
func IsPinnedEntry(entry string) bool {
	s := strings.TrimSpace(entry)
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "[pin]") ||
		strings.HasPrefix(lower, "pin:") ||
		strings.Contains(lower, "\n[pin]")
}

// PinnedEntries returns pin-marked entries from agent.md-style content.
func PinnedEntries(content string) []string {
	var out []string
	for _, e := range splitEntries(content) {
		if IsPinnedEntry(e) {
			out = append(out, e)
		}
	}
	return out
}

// SearchEntries does case-insensitive substring search across entries (Phase 2 memory_search).
func SearchEntries(content, query string, limit int) []string {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return nil
	}
	if limit <= 0 {
		limit = 8
	}
	var out []string
	for _, e := range splitEntries(content) {
		if strings.Contains(strings.ToLower(e), query) {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// tailBytes keeps the last maxBytes of s, preferring entry boundaries when possible.
func tailBytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	tail := s[len(s)-maxBytes:]
	if idx := strings.Index(tail, entrySep); idx >= 0 {
		tail = tail[idx+len(entrySep):]
	}
	return strings.TrimSpace(tail)
}
