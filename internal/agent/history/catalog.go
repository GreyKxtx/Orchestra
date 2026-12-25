package history

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/defuse"
	"github.com/orchestra/orchestra/llm"
)

const maxToolDescRunes = 140

// maxShortDescRunes is for a small window: enough to know when to use a tool;
// its schema says the rest.
const maxShortDescRunes = 70

// formatToolsCatalog builds an <available_tools> block from the live tool defs.
// Local models often ignore the tools[] schema; this puts names + short
// descriptions in the system prompt so the model knows what it can call.
//
// onDemand are the tools whose schemas the request leaves out; the model
// reaches them through tool_load.
func FormatToolsCatalog(defs, onDemand []llm.ToolDef) string {
	if len(defs)+len(onDemand) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n<available_tools>\n")
	if len(defs) > 0 {
		maxRunes := maxToolDescRunes
		if len(onDemand) > 0 {
			maxRunes = maxShortDescRunes // these have their schemas too
		}
		b.WriteString("Use ONLY these tools via real tool_calls (names must match exactly). Schema details are in tools[]; below is the catalog.\n\n")
		listTools(&b, defs, maxRunes)
		b.WriteString("\nGroups: read-only (ls/read/glob/grep/symbols/explore/…) may run in parallel; mutating (write/edit/bash/…) one per step.\n")
	}
	if len(onDemand) > 0 {
		b.WriteString("\nOn demand, not in tools[]: tool_load {\"name\": \"…\"} returns what a tool takes, tool_load {\"name\": \"…\", \"args\": {…}} runs it.\n\n")
		listTools(&b, onDemand, maxShortDescRunes)
	}
	b.WriteString("</available_tools>")
	return b.String()
}

func listTools(b *strings.Builder, defs []llm.ToolDef, maxRunes int) {
	for _, d := range defs {
		name := strings.TrimSpace(d.Function.Name)
		if name == "" {
			continue
		}
		desc := defuse.Text(compactToolDesc(d.Function.Description, maxRunes))
		if desc == "" {
			fmt.Fprintf(b, "- %s\n", name)
			continue
		}
		fmt.Fprintf(b, "- %s — %s\n", name, desc)
	}
}

func compactToolDesc(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// First sentence / line is enough for the catalog.
	if i := strings.IndexAny(s, ".\n"); i > 0 && i < maxRunes {
		s = strings.TrimSpace(s[:i+1])
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes-1]) + "…"
}
