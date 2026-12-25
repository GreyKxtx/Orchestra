package backlog

import (
	"strings"
	"testing"
)

func TestMentions(t *testing.T) {
	for message, want := range map[string]string{
		"ORC-12: x":                             "ORC-12",
		"(ORC-12)":                              "ORC-12",
		"Fixes ORC-12, ORC-3":                   "ORC-12 ORC-3",
		"ORC-3,ORC-12;ORC-1":                    "ORC-3 ORC-12 ORC-1",
		"Subject\n\nCloses ORC-7.\nORC-7 ORC-8": "ORC-7 ORC-8",
		"Закрывает «ORC-12»!":                   "ORC-12",
		"[ORC-12] and `ORC-3`":                  "ORC-12 ORC-3",
		"ORC-12's test, #ORC-3 — ORC-4—done":    "ORC-12 ORC-3 ORC-4",
		"[ORC-12](https://example.com/ORC-3)":   "ORC-12",
		"a/b.go: ORC-12":                        "ORC-12",
		"ORC-999999":                            "ORC-999999",

		"XORC-12": "", "ORC-12a": "", "ORC-012": "", "orc-12": "", "ORC-0": "", "ORC-1234567": "", "ORC-": "", "ORC": "",
		"ЯORC-12": "", "ORC-12я": "", "_ORC-12": "", "ORC-12_x": "", "X-ORC-12": "", "ORC-12-fix": "", "ORC-12.5": "",
		"ABC-12": "", "ORC -12": "", "": "",
		"tasks/ORC-12.md": "", "ORC-12.md": "", `tasks\ORC-12`: "", "feature/ORC-12-fix": "", "ORC-12/notes": "",
		"https://example.com/ORC-12": "", "https://example.com/?a=1,ORC-12": "", "example.com?id=ORC-12": "",
		"ORC-12@example.com": "", "mailto:ORC-12@example.com": "",
		"ORC-12.md and ORC-12": "ORC-12",
	} {
		if got := strings.Join(Mentions(message, "ORC"), " "); got != want {
			t.Errorf("Mentions(%q) = %q, want %q", message, got, want)
		}
	}
	for _, prefix := range []string{"", "o", ".*", "OR"} {
		if got := Mentions("ORC-1 UTF-8", prefix); got != nil {
			t.Errorf("prefix %q: %q", prefix, got)
		}
	}
	if got := Mentions("ORC-12", "ORC"); len(got) != 1 || got[0] == "ORC-1" {
		t.Errorf("ORC-1 is found in ORC-12: %q", got)
	}
}
