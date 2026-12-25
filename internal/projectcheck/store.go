package projectcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// What the check keeps in .orchestra: its last report, and the state later
// ones are compared with.
const (
	reportFile   = "check.json"
	baselineFile = "arch_baseline.json"
)

func readBaseline(root string) (b arch.Baseline, had bool, err error) {
	p := filepath.Join(root, ".orchestra", baselineFile)
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return b, false, nil
	}
	if err != nil {
		return b, false, fmt.Errorf("read the baseline: %w", err)
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, false, fmt.Errorf("read the baseline %s: %w; mend it, or delete it to start from the state now", p, err)
	}
	return b, true, nil
}

func writeBaseline(root string, b arch.Baseline) error { return writeJSON(root, baselineFile, b) }

func writeReport(root string, r *Report) error { return writeJSON(root, reportFile, r) }

func writeJSON(root, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	dir := filepath.Join(root, ".orchestra")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := fsutil.AtomicWriteFile(filepath.Join(dir, name), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// Last is the report of the last check, or nil when there was none.
func Last(root string) (*Report, error) {
	data, err := os.ReadFile(filepath.Join(root, ".orchestra", reportFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the last check: %w", err)
	}
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("read the last check: %w", err)
	}
	return &r, nil
}

// Accept takes a finding of the last check for what it is: it is shown apart,
// with the reason, and counts for nothing. A crossing of a boundary that the last
// check did not see is dropped instead: the person says that it is gone, not that
// it is meant, and seen again it is new.
func Accept(root, id, reason string) error {
	running.Lock()
	defer running.Unlock()
	last, err := Last(root)
	if err != nil {
		return err
	}
	b, _, err := readBaseline(root)
	if err != nil {
		return err
	}
	if reason == "" {
		reason = "accepted"
	}
	is := func(k arch.Known) bool { return k.ID == id }
	seen := last == nil || slices.ContainsFunc(last.Findings, func(f arch.Finding) bool { return f.ID == id })
	for i, k := range b.Findings {
		if is(k) {
			if !seen && k.Kind == arch.KindBoundary {
				b.Findings = slices.Delete(b.Findings, i, i+1)
				return writeBaseline(root, b)
			}
			b.Findings[i].Accepted = reason
			return writeBaseline(root, b)
		}
	}
	if i := slices.IndexFunc(b.Lost, is); i >= 0 && !seen {
		b.Lost = slices.Delete(b.Lost, i, i+1)
		return writeBaseline(root, b)
	}
	if last != nil {
		for _, f := range last.Findings {
			if f.ID == id {
				k := arch.BaselineOf([]arch.Finding{f}, arch.Baseline{}).Findings[0]
				k.Accepted = reason
				b.Findings = append(b.Findings, k)
				return writeBaseline(root, b)
			}
		}
	}
	return fmt.Errorf("no finding %q in the last check", id)
}

// without is the baseline less what is gone. What was accepted stays: its
// reason was somebody's work, and it may only be out of sight.
func without(b arch.Baseline, gone []arch.Known) arch.Baseline {
	is := map[string]bool{}
	for _, k := range gone {
		is[k.ID] = k.Accepted == ""
	}
	kept := b
	kept.Findings = []arch.Known{}
	for _, k := range b.Findings {
		if !is[k.ID] {
			kept.Findings = append(kept.Findings, k)
		}
	}
	return kept
}
