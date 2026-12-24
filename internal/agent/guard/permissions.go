package guard

import (
	"encoding/json"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/patch/fsutil"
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
		ok, _ := path.Match(pattern, subject)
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
	// Decoded into the types the tools decode it into, so that both read the
	// same call: encoding/json takes "PATH" for path, the last of two wins,
	// and a null changes nothing. A field of the wrong type is an error the
	// tool will report; the others are filled in all the same.
	var in struct {
		Command, URL, Path, Pattern, Name string

		Args []string
	}
	_ = json.Unmarshal(input, &in)
	switch subjectKey(name) {
	case "command":
		// The command as it runs: its arguments may come apart from it.
		return strings.Join(append([]string{in.Command}, in.Args...), " ")
	case "url":
		return in.URL
	case "path":
		return in.Path
	case "pattern":
		return in.Pattern
	case "name":
		return in.Name
	}
	return ""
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

// Decide is CheckPermissions for one call in the workspace at root. A path is
// compared as the file it names: relative to root, with '/' and without "."
// or "..", in the rule as in the call, whichever way each spells it. A rule
// that denies or asks holds for the file the path leads to as well, through a
// link or a short name of Windows (PRIVAT~1).
func Decide(root string, rules []config.PermissionRule, name string, input json.RawMessage) (action string, matched bool) {
	subject := SubjectForTool(name, input)
	if subjectKey(name) != "path" || strings.TrimSpace(subject) == "" {
		return CheckPermissions(rules, name, subject)
	}
	rules = slices.Clone(rules)
	for i, r := range rules {
		if r.Pattern != "" {
			rules[i].Pattern = relPath(root, r.Pattern)
		}
	}
	action, matched = CheckPermissions(rules, name, relPath(root, subject))
	if action == "deny" {
		return action, matched
	}
	if real, err := toolpath.RealRel(root, subject); err == nil {
		if a, _ := CheckPermissions(rules, name, relPath(root, real)); a == "deny" || a == "ask" {
			return a, true
		}
	}
	return action, matched
}

// relPath is p, relative to root where it is absolute, in the one form two
// spellings of a file share. Windows does not tell apart letter case, dots and
// spaces at the end of a name, or a file and its stream; macOS, letter case.
func relPath(root, p string) string {
	p = strings.TrimSpace(p)
	if filepath.IsAbs(p) {
		if rel, err := filepath.Rel(root, p); err == nil {
			p = rel
		}
	}
	p = path.Clean(filepath.ToSlash(p))
	switch runtime.GOOS {
	case "windows":
		return fsutil.CanonicalPath(p)
	case "darwin":
		return strings.ToLower(p)
	}
	return p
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

// HasAllowRule reports whether some call of the tool may be allowed by a rule.
// Whether this call is, Decide says.
func HasAllowRule(rules []config.PermissionRule, name string) bool {
	return slices.ContainsFunc(rules, func(r config.PermissionRule) bool {
		return ruleToolMatches(r.Tool, name) && strings.EqualFold(strings.TrimSpace(r.Action), "allow")
	})
}
