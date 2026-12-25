package mcpauth

import (
	"context"
	"strings"
	"testing"
)

func TestSignInText_NamesACommandThatCanBeTyped(t *testing.T) {
	isolateHome(t)
	for name, want := range map[string]string{
		"linear":     "run: orchestra mcp login linear",
		"my server":  `run: orchestra mcp login "my server"`,
		"трекер":     `run: orchestra mcp login "трекер"`,
		"-v":         "another name",
		"a$(whoami)": "another name",
		`a" & calc`:  "another name",
		"a\nb":       "another name",
	} {
		_, stored := NewOAuthHandler(context.Background(), name, "https://mcp.example.com/mcp")
		asked := (&oauthHandlerAdapter{serverName: name}).Authorize(context.Background(), nil, nil)
		for _, err := range []error{stored, asked} {
			if err == nil || !strings.Contains(err.Error(), "not authenticated") || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: %v", name, err)
			}
			if err != nil && strings.HasPrefix(want, "another") && strings.Contains(err.Error(), "mcp login") {
				t.Errorf("%q gets a command: %v", name, err)
			}
		}
	}
}
