package prompt

import (
	"bytes"
	"testing"
)

// A carriage return in a prompt is a token the model pays for and nobody sees.
func TestBuiltInPromptsHaveNoCarriageReturns(t *testing.T) {
	entries, err := promptFiles.ReadDir("files")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := promptFiles.ReadFile("files/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if bytes.ContainsRune(data, '\r') {
			t.Errorf("%s has CRLF line ends: check it out again, .gitattributes keeps it LF", e.Name())
		}
	}
}
