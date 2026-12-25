package history

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

func TestFormatToolsCatalog(t *testing.T) {
	defs := []llm.ToolDef{
		{Function: llm.ToolFunctionDef{Name: "read", Description: "Читает файл. Возвращает content+hash."}},
		{Function: llm.ToolFunctionDef{Name: "edit", Description: "Search-and-replace.\nSecond line ignored."}},
		{Function: llm.ToolFunctionDef{Name: "explore", Description: ""}},
	}
	out := FormatToolsCatalog(defs, nil)
	for _, want := range []string{"<available_tools>", "read —", "edit —", "explore", "mutating"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Second line") {
		t.Fatal("should keep first sentence/line only")
	}
}

// Tools without a schema in the request are listed even when the others need no
// list, with the way to call them.
func TestFormatToolsCatalog_OnDemand(t *testing.T) {
	long := []llm.ToolDef{{Function: llm.ToolFunctionDef{Name: "git.log", Description: strings.Repeat("words ", 40)}}}
	read := []llm.ToolDef{{Function: llm.ToolFunctionDef{Name: "read", Description: "Reads a file."}}}
	for _, defs := range [][]llm.ToolDef{nil, read} {
		out := FormatToolsCatalog(defs, long)
		if !strings.Contains(out, "- git.log — words") || !strings.Contains(out, "tool_load {") || !strings.HasSuffix(out, "</available_tools>") {
			t.Errorf("%d sent whole:\n%s", len(defs), out)
		}
		if strings.Contains(out, "- read — ") != (len(defs) > 0) || len(out) > 700 {
			t.Errorf("%d sent whole, %d bytes:\n%s", len(defs), len(out), out)
		}
	}
	if strings.Contains(FormatToolsCatalog(read, nil), "tool_load") {
		t.Error("a full list speaks of tool_load")
	}
}

func TestFormatToolsCatalog_Empty(t *testing.T) {
	if got := FormatToolsCatalog(nil, nil); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
}
