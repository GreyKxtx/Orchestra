package guard

import (
	"encoding/json"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
)

// matchSubject reports whether pattern matches subject.
//
// For file-path subjects (write, edit, read, ls, grep, symbols, glob tool),
// path.Match semantics are used: '*' matches any non-'/' sequence.
// For other subjects (bash commands, URLs, explore names), simple wildcard
// matching is used: '*' matches any sequence including '/'.
func matchSubject(pattern, subject string, isPathSubject bool) bool {
	if pattern == "*" {
		return true
	}
	if isPathSubject {
		ok, _ := path.Match(sameCase(strings.TrimPrefix(pattern, "./")), sameCase(subject))
		return ok
	}
	return matchSimpleGlob(pattern, subject)
}

// matchSimpleGlob matches pattern against s where '*' matches any sequence
// of any characters (including '/').
func matchSimpleGlob(pattern, s string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == s
	}
	parts := strings.Split(pattern, "*")
	pos := 0
	for i, part := range parts {
		switch {
		case i == 0:
			if !strings.HasPrefix(s[pos:], part) {
				return false
			}
			pos += len(part)
		case i == len(parts)-1:
			return strings.HasSuffix(s[pos:], part)
		default:
			idx := strings.Index(s[pos:], part)
			if idx < 0 {
				return false
			}
			pos += idx + len(part)
		}
	}
	return true
}

// SubjectForTool returns the string that permission rule patterns are matched
// against for the given tool name.
//
// Subject table (tool names are the short canonical forms used throughout the
// agent loop, e.g. "bash", "read", "webfetch"):
//
//	bash              → command string
//	webfetch          → URL
//	write, edit,
//	read, ls, grep,
//	symbols           → path argument
//	glob              → pattern argument
//	explore           → name argument
//	(all others)      → "" (rules can still match by tool name with no pattern)
func SubjectForTool(name string, input json.RawMessage) string {
	key := subjectKey(name)
	if key == "" {
		return ""
	}
	// Decoded into fields, as the tools decode it: encoding/json takes
	// "Path" and "PATH" for path, and the last of two wins. Looked up in a
	// map, such a call had no subject, and no rule with a pattern saw it.
	var in struct {
		Command, Args, URL, Path, Pattern, Name json.RawMessage
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return ""
	}
	raw := map[string]json.RawMessage{
		"command": in.Command, "url": in.URL, "path": in.Path, "pattern": in.Pattern, "name": in.Name,
	}[key]
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	if name == "bash" {
		// The command as it runs: its arguments may come apart from it.
		var args []string
		_ = json.Unmarshal(in.Args, &args)
		s = strings.Join(append([]string{s}, args...), " ")
	}
	return s
}

// RuleSubject is SubjectForTool in the form rules are written in: a path is
// relative to the workspace at root, with '/' and without "." or "..",
// however the call spells it.
func RuleSubject(root, name string, input json.RawMessage) string {
	s := SubjectForTool(name, input)
	if subjectKey(name) != "path" || strings.TrimSpace(s) == "" {
		return s
	}
	return relPath(root, s)
}

func relPath(root, p string) string {
	p = strings.TrimSpace(p)
	if filepath.IsAbs(p) {
		if rel, err := filepath.Rel(root, p); err == nil {
			p = rel
		}
	}
	return path.Clean(filepath.ToSlash(p))
}

// sameCase folds what Windows does not tell apart in a path: letter case,
// and dots and spaces at the end of a name.
func sameCase(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	names := strings.Split(strings.ToLower(p), "/")
	for i, n := range names {
		if t := strings.TrimRight(n, ". "); t != "" {
			names[i] = t
		}
	}
	return strings.Join(names, "/")
}

func subjectKey(name string) string {
	switch name {
	case "bash":
		return "command"
	case "webfetch":
		return "url"
	case "write", "edit", "read", "ls", "grep", "symbols":
		return "path"
	case "glob":
		return "pattern"
	case "explore":
		return "name"
	}
	return ""
}

// CheckPermissions evaluates the ordered ruleset against the resolved tool name
// and its subject. First matching rule wins.
//
// The user's own rules (rule.User, from ~/.orchestra/config.yml) are a list of
// their own beside the project's: a deny in either is final, so a project
// cannot lift one of the user's; otherwise the project's answer is taken, and
// the user's where the project has none.
//
// Returns action ("allow", "deny", or "ask") and matched=true when a rule fires.
// Returns matched=false when no rule matches → caller falls through to existing
// consent gates (no change in behaviour).
//
// A rule matches when:
//   - rule.Tool == "*"  OR  rule.Tool matches name (case-insensitive)
//   - rule.Pattern == ""  OR  path.Match(rule.Pattern, subject) is true
func CheckPermissions(rules []config.PermissionRule, name, subject string) (action string, matched bool) {
	isPath := subjectKey(name) == "path" || subjectKey(name) == "pattern"
	var project, user string
	for _, r := range rules {
		verdict := &project
		if r.User {
			verdict = &user
		}
		if *verdict != "" {
			continue
		}
		if !ruleToolMatches(r.Tool, name) {
			continue
		}
		if r.Pattern != "" {
			if !matchSubject(r.Pattern, subject, isPath) {
				continue
			}
		}
		act := strings.ToLower(strings.TrimSpace(r.Action))
		switch act {
		case "allow", "deny", "ask":
			*verdict = act
		default:
			continue // skip malformed rules silently
		}
	}
	switch {
	case project == "deny" || user == "deny":
		return "deny", true
	case project != "":
		return project, true
	}
	return user, user != ""
}

// ruleToolMatches reports whether the rule's Tool field applies to the given
// resolved tool name. Accepts glob patterns via `*` (matches any sequence
// including `:` and `.` so `mcp:server:*`, `mcp:*`, `git.*`, `browser.*`
// all behave as expected). Case-insensitive on both sides.
//
// C7 in audit ledger: previously only the literal `*` token was a wildcard;
// the user had no way to deny a whole MCP server's tools or every git.*
// command short of spelling each name. Now full glob (via matchSimpleGlob,
// the same engine bash/url/explore subjects use).
func ruleToolMatches(ruleTool, name string) bool {
	rt := strings.ToLower(strings.TrimSpace(ruleTool))
	n := strings.ToLower(strings.TrimSpace(name))
	if rt == "*" {
		return true
	}
	if !strings.Contains(rt, "*") {
		return rt == n
	}
	return matchSimpleGlob(rt, n)
}
