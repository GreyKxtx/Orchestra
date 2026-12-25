package sitter

import (
	"os"
	"strings"
	"testing"
)

// The notices that go out with the binary have the licences of what is copied
// here, word for word.
func TestLicencesAreInTheNotices(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	notices := read("../../../THIRD_PARTY_NOTICES.md")
	mit := read("LICENSE.tree-sitter")
	if !strings.Contains(mit, "Max Brunsfeld") || !strings.Contains(notices, strings.TrimSpace(mit)) {
		t.Error("tree-sitter's licence")
	}
	// ICU's own licence and the one before it; the rest is of data not copied.
	const line = "\n---------------------"
	parts := strings.Split(read("LICENSE.icu"), line)
	older := parts[1][strings.Index(parts[1], "1. ICU License"):]
	for _, part := range []string{parts[0], older} {
		if !strings.Contains(part, "Permission is hereby granted") || !strings.Contains(notices, strings.TrimSpace(part)) {
			t.Errorf("ICU's licence: %.60q", part)
		}
	}
}
