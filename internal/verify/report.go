package verify

import (
	"fmt"
	"strings"
)

// The names checks are reported under.
const (
	NameGoBuild    = "go_build"
	NameGoTest     = "go_test"
	NameTypecheck  = "frontend_typecheck"
	NameAcceptance = "acceptance_check"
)

// Check is how one deterministic check ended.
type Check struct {
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	Skip   bool   `json:"skip,omitempty"`
	// NotApproved: a command the access level leaves to the person, who did
	// not allow it, or one a permission rule denies. It comes with Skip: neither passed nor failed.
	NotApproved bool `json:"not_approved,omitempty"`
}

// Report is the outcome of a set of checks.
type Report struct {
	Passed bool    `json:"passed"`
	Checks []Check `json:"checks"`
}

// Summary names what failed and why.
func (r Report) Summary() string {
	if r.Passed {
		return "verification passed"
	}
	var b strings.Builder
	b.WriteString("verification failed:")
	for _, c := range r.Checks {
		if c.Skip || c.OK {
			continue
		}
		fmt.Fprintf(&b, "\n- %s", c.Name)
		if c.Path != "" {
			fmt.Fprintf(&b, " (%s)", c.Path)
		}
		if c.Detail != "" {
			fmt.Fprintf(&b, ": %s", strings.TrimSpace(c.Detail))
		}
	}
	return strings.TrimSpace(b.String())
}

func compactOutput(primary, fallback string) string {
	out := strings.TrimSpace(primary)
	if out == "" {
		out = strings.TrimSpace(fallback)
	}
	if len(out) > 400 {
		out = out[:400] + "..."
	}
	return out
}
