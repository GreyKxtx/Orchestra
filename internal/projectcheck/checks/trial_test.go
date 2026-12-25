package checks

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// trialMost is how many findings a person looks at to say how many are right.
const trialMost = 40

// TestTrial prints what the checks, those that are off too, find in the
// project at ORCH_TRIAL_DIR; ORCH_TRIAL_CHECK picks one. Nothing is written
// there. Its output names the project's files: none of it goes into Trial, a
// test or a commit.
func TestTrial(t *testing.T) {
	dir := os.Getenv("ORCH_TRIAL_DIR")
	if dir == "" {
		t.Skip("ORCH_TRIAL_DIR is not set")
	}
	checks := rules.Registered()
	if sub := os.Getenv("ORCH_TRIAL_CHECK"); sub != "" {
		checks = []rules.Check{registered(t, sub)}
	}
	p := readProject(t, dir)
	languages := map[string]int{}
	for _, f := range p.Files {
		if f.Language != "" {
			languages[f.Language]++
		}
	}
	t.Logf("%d files, %d lines of its own code, languages: %v", len(p.Files), p.Lines, languages)
	for _, c := range checks {
		start := time.Now()
		o := besideOwners(t, c, p)
		t.Logf("%s, revision %d, %s: %s, %d findings, %d of %d, %v; not looked at: %q, %d files; why: %q",
			c.Sub, c.Rev, time.Since(start).Round(time.Millisecond), o.State, len(o.Findings), o.Have, o.Of, o.Counts, o.Partial, len(o.Unseen), o.Why)
		if len(o.Unseen) > 0 {
			t.Logf("  not looked at: %q", o.Unseen[:min(len(o.Unseen), 10)])
		}
		for _, f := range sample(o.Findings) {
			at := arch.Place{}
			if len(f.Places) > 0 {
				at = f.Places[0]
			}
			t.Logf("  %s:%d  %s  %q  %s  by hand: %v  %s", at.File, at.Line, f.Kind, f.Subject, f.Certainty, f.ByHand, f.Note)
		}
	}
}

// sample picks at random which findings to look at when there are too many,
// the same ones each time.
func sample(findings []arch.Finding) []arch.Finding {
	if len(findings) <= trialMost {
		return findings
	}
	some := make([]arch.Finding, 0, trialMost)
	picked := rand.New(rand.NewPCG(1, 1)).Perm(len(findings))[:trialMost]
	slices.Sort(picked)
	for _, i := range picked {
		some = append(some, findings[i])
	}
	return some
}

func TestSample_IsFortyInTheirOrder(t *testing.T) {
	var all []arch.Finding
	for i := range 100 {
		all = append(all, arch.Finding{Lines: i})
	}
	if got := sample(all[:40]); len(got) != 40 {
		t.Errorf("%d of 40", len(got))
	}
	got := sample(all)
	if len(got) != 40 || !slices.IsSortedFunc(got, func(a, b arch.Finding) int { return a.Lines - b.Lines }) || got[39].Lines == 39 {
		t.Errorf("%d of 100: %+v", len(got), got)
	}
}
