package config

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// What a person sets is told what is wrong with it. Load does not refuse such
// an entry: it was passed over until now, and the project has to open.

// pathTools are the tools whose rules are matched against a path or a file
// pattern (internal/agent/guard, whose test holds the two together).
var pathTools = []string{"write", "edit", "read", "ls", "grep", "symbols", "glob"}

// CheckRule says what is wrong with a permission rule.
func CheckRule(r PermissionRule) error {
	tool := strings.ToLower(strings.TrimSpace(r.Tool))
	if tool == "" {
		return fmt.Errorf("the rule names no tool: give its name, or * for every tool")
	}
	switch strings.ToLower(strings.TrimSpace(r.Action)) {
	case "allow", "deny", "ask":
	default:
		return fmt.Errorf("the rule's action is %q: it has to be allow, deny or ask", r.Action)
	}
	// Only paths have a syntax. For a command or a URL a bracket is a bracket.
	ofPaths := slices.ContainsFunc(pathTools, func(name string) bool {
		ok, _ := path.Match(tool, name)
		return ok
	})
	if ofPaths {
		if _, err := path.Match(filepath.ToSlash(strings.TrimSpace(r.Pattern)), ""); err != nil {
			return fmt.Errorf("the rule's pattern %q does not parse, so it would match no file: close the bracket", r.Pattern)
		}
	}
	return nil
}

// CheckHook says what is wrong with a hook.
func CheckHook(h HookSpec) error {
	if len(h.Command) == 0 || strings.TrimSpace(h.Command[0]) == "" {
		return fmt.Errorf("the hook has no command to run")
	}
	if _, err := regexp.Compile(strings.TrimSpace(h.Match)); err != nil {
		return fmt.Errorf("the hook's match %q is no regular expression, so it would run for every tool: %w", h.Match, err)
	}
	if h.TimeoutMS < 0 {
		return fmt.Errorf("the hook's timeout_ms is %d: it cannot be negative", h.TimeoutMS)
	}
	return nil
}

// CheckLSPServer says what is wrong with a language server. Values of env are
// not repeated: one may be a token.
func CheckLSPServer(s LSPServerConfig) error {
	if strings.TrimSpace(s.Language) == "" {
		return fmt.Errorf("the language server names no language")
	}
	for _, name := range sortedStrings(s.Env) {
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "=\x00") {
			return fmt.Errorf("the %s server's env has a variable called %q, which is no name", s.Language, name)
		}
	}
	for _, ext := range s.Extensions {
		if len(ext) < 2 || ext[0] != '.' {
			return fmt.Errorf("the %s server's extensions have %q: write it with the dot, like .go", s.Language, ext)
		}
	}
	if s.Disabled {
		return nil
	}
	if len(s.Command) == 0 || strings.TrimSpace(s.Command[0]) == "" {
		return fmt.Errorf("the %s server has no command to start", s.Language)
	}
	if len(s.Extensions) == 0 {
		return fmt.Errorf("the %s server has no extensions, so it would be asked about no file", s.Language)
	}
	return nil
}
