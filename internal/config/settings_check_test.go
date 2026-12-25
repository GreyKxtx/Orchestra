package config

import (
	"strings"
	"testing"
)

func checkSays(t *testing.T, name string, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("%s: %v", name, err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("%s: %v, want it to say %q", name, err, want)
	}
}

func TestCheckRule_SaysWhatIsWrong(t *testing.T) {
	for name, tc := range map[string]struct {
		rule PermissionRule
		want string
	}{
		"plain":                       {PermissionRule{Tool: "bash", Pattern: "go test *", Action: "allow"}, ""},
		"any case":                    {PermissionRule{Tool: " Write ", Pattern: "docs/*", Action: " Deny "}, ""},
		"every tool":                  {PermissionRule{Tool: "*", Action: "ask"}, ""},
		"no tool":                     {PermissionRule{Tool: "  ", Action: "deny"}, "tool"},
		"no action":                   {PermissionRule{Tool: "bash"}, "action"},
		"unknown action":              {PermissionRule{Tool: "bash", Action: "block"}, `"block"`},
		"a path that does not parse":  {PermissionRule{Tool: "write", Pattern: "docs/[a", Action: "deny"}, "docs/[a"},
		"the same for a file pattern": {PermissionRule{Tool: "Glob", Pattern: "[", Action: "deny"}, "pattern"},
		"text for a command":          {PermissionRule{Tool: "bash", Pattern: "[ -f x", Action: "deny"}, ""},
		"tools by a pattern":          {PermissionRule{Tool: "w*", Pattern: "docs/[a", Action: "deny"}, "docs/[a"},
		"other tools by a pattern":    {PermissionRule{Tool: "mcp:*", Pattern: "[", Action: "deny"}, ""},
	} {
		checkSays(t, name, CheckRule(tc.rule), tc.want)
	}
}

func TestCheckHook_SaysWhatIsWrong(t *testing.T) {
	for name, tc := range map[string]struct {
		hook HookSpec
		want string
	}{
		"plain":            {HookSpec{Match: "bash|write", Command: []string{"gate"}, TimeoutMS: 10}, ""},
		"every tool":       {HookSpec{Command: []string{"gate", ""}}, ""},
		"no command":       {HookSpec{Match: "bash"}, "command"},
		"a blank one":      {HookSpec{Command: []string{" ", "x"}}, "command"},
		"a bad matcher":    {HookSpec{Match: "ba(sh", Command: []string{"gate"}}, "ba(sh"},
		"a negative limit": {HookSpec{Command: []string{"gate"}, TimeoutMS: -1}, "timeout_ms"},
	} {
		checkSays(t, name, CheckHook(tc.hook), tc.want)
	}
}

func TestCheckLSPServer_SaysWhatIsWrong(t *testing.T) {
	ok := LSPServerConfig{Language: "go", Extensions: []string{".go"}, Command: []string{"gopls"}, Env: map[string]string{"A": "made-up-value"}}
	with := func(change func(*LSPServerConfig)) LSPServerConfig { s := ok; change(&s); return s }
	for name, tc := range map[string]struct {
		server LSPServerConfig
		want   string
	}{
		"plain":               {ok, ""},
		"switched off":        {LSPServerConfig{Language: "go", Disabled: true}, ""},
		"no language":         {with(func(s *LSPServerConfig) { s.Language = " " }), "language"},
		"no command":          {with(func(s *LSPServerConfig) { s.Command = nil }), "command"},
		"a blank command":     {with(func(s *LSPServerConfig) { s.Command = []string{""} }), "command"},
		"no files":            {with(func(s *LSPServerConfig) { s.Extensions = nil }), "extensions"},
		"an extension's form": {with(func(s *LSPServerConfig) { s.Extensions = []string{"go"} }), `"go"`},
		"a variable's name":   {with(func(s *LSPServerConfig) { s.Env = map[string]string{"A=B": "made-up-value"} }), "A=B"},
		"no variable's name":  {with(func(s *LSPServerConfig) { s.Env = map[string]string{"": "made-up-value"} }), "env"},
	} {
		err := CheckLSPServer(tc.server)
		checkSays(t, name, err, tc.want)
		if err != nil && strings.Contains(err.Error(), "made-up-value") {
			t.Errorf("%s: the error has a value of env in it", name)
		}
	}
}

// A rule that decides nothing used to be passed over in silence, a deny too.
// The project still opens.
func TestWarnings_SayWhichRuleAndHookDoNotWork(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, keysHead+"permissions:\n  rules:\n    - {tool: bash, action: block}\n    - {tool: write, action: deny}\n")
	got := strings.Join(mustLoad(t, path).Warnings(), "\n")
	if !strings.Contains(got, `"block"`) || !strings.Contains(got, `"bash"`) || strings.Contains(got, `"write"`) {
		t.Fatalf("warnings: %s", got)
	}
}
