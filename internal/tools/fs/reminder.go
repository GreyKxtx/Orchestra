package fs

import "strings"

const (
	reminderOpen  = "<system-reminder>\n"
	reminderClose = "\n</system-reminder>\n\n"
)

// WithReminder puts the runtime's reminder in front of a file's content. The
// reminder must not hold the closing tag (tools.instructionPart).
func WithReminder(reminder, content string) string {
	return reminderOpen + reminder + reminderClose + content
}

// CutReminder takes the two apart again; reminder is "" when content has none.
// A file's own first line never looks like it: it has its number in front.
func CutReminder(content string) (reminder, rest string) {
	inner, ok := strings.CutPrefix(content, reminderOpen)
	if !ok {
		return "", content
	}
	if reminder, rest, ok = strings.Cut(inner, reminderClose); !ok {
		return "", content
	}
	return reminder, rest
}
