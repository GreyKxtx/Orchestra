package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/protocol"
)

// ResultCheck looks at the text a file is about to have, before it is written
// or staged. An error is the answer to the call, and the file stays as it was.
// before is "" for a file that is not there. On a write to disk it runs under
// the applier's lock, so it must not write itself.
type ResultCheck func(ctx context.Context, relSlash, before, after string) error

type namedCheck struct {
	name string
	run  ResultCheck
}

// recordsCheck is the name of the check every runner starts with.
const recordsCheck = "records"

// SetRecords replaces the list of what only its own tool changes. The next call
// meets the new list, in a turn that is running too.
func (r *Runner) SetRecords(rec plan.Records) { r.records.Store(&rec) }

// Records is that list; the records every project has until SetRecords.
func (r *Runner) Records() plan.Records {
	if r != nil {
		if rec := r.records.Load(); rec != nil {
			return *rec
		}
	}
	return plan.BuiltinRecords()
}

// AddResultCheck adds a check of the text files are left with. Only while the
// runner is being set up, before its first call: the checks run in the order
// they were added, after the one of the records, until the first error.
func (r *Runner) AddResultCheck(name string, fn ResultCheck) {
	for _, c := range r.resultChecks {
		if c.name == name {
			panic("tools: result check " + name + " is added twice")
		}
	}
	r.resultChecks = append(r.resultChecks, namedCheck{name, fn})
}

func (r *Runner) checkResult(ctx context.Context, relSlash, before, after string) error {
	for _, c := range r.resultChecks {
		if err := c.run(ctx, relSlash, before, after); err != nil {
			return err
		}
	}
	return nil
}

// checkOwnedValues refuses a text that changes a value only its own tool
// changes, under whatever name the file is written.
func (r *Runner) checkOwnedValues(_ context.Context, relSlash, before, after string) error {
	names := []string{relSlash}
	if real, err := toolpath.RealRel(r.workspaceRoot, relSlash); err == nil && real != relSlash {
		names = append(names, real)
	}
	for _, name := range names {
		v, changed, err := r.Records().ChangedValue(name, before, after)
		var msg string
		switch {
		case err != nil:
			msg = fmt.Sprintf("%v. It holds a setting that is not changed here (%s), so the file has to stay readable", err, strings.Join(v.Key, "."))
		case changed:
			msg = fmt.Sprintf("%s: %s is not changed by editing the file: %s. The rest of the file may be edited", relSlash, strings.Join(v.Key, "."), v.Route)
		default:
			continue
		}
		return protocol.NewError(protocol.InvalidParams, msg, map[string]any{"path": relSlash, "reason": "protected value"})
	}
	return nil
}

// ownedRecord is the record rel is, by its name or by the file the name leads
// to in the project.
func (r *Runner) ownedRecord(rel string) bool {
	rec := r.Records()
	if _, ok := rec.Owns(rel); ok {
		return true
	}
	real, err := toolpath.RealRel(r.workspaceRoot, rel)
	if err != nil {
		return false
	}
	_, ok := rec.Owns(real)
	return ok
}
