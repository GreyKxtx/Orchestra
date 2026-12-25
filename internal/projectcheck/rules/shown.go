package rules

import (
	"slices"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/secretscan"
)

// A file can be named by a key, and what a run says names files. The part that
// is a key of a known form is hidden there, in every place alike: findings and
// the files not looked at are compared by path. Such a path opens no file. The
// ids are made before and do not change.

func shownAll(results []Result, err error) ([]Result, error) {
	for i := range results {
		o := &results[i].Outcome
		o.Partial, o.Why = secretscan.MaskKnown(o.Partial), secretscan.MaskKnown(o.Why)
		o.Findings = shownFindings(o.Findings)
		o.Unseen = slices.Clone(o.Unseen)
		for n, file := range o.Unseen {
			o.Unseen[n] = secretscan.MaskKnown(file)
		}
	}
	return results, err
}

func shownFindings(findings []arch.Finding) []arch.Finding {
	for i := range findings {
		findings[i].Places = slices.Clone(findings[i].Places)
		for n, at := range findings[i].Places {
			findings[i].Places[n].File = secretscan.MaskKnown(at.File)
		}
	}
	return findings
}
