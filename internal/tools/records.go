package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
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

// OnRecordsDue sets what brings the list up to date (with SetRecords) when it is
// about to decide what reaches the disk: the settings it is made of may have
// changed since, with no request to tell. Only while the runner is being set up.
func (r *Runner) OnRecordsDue(refresh func()) { r.recordsDue = refresh }

// RefreshRecords brings the list up to date.
func (r *Runner) RefreshRecords() {
	if r != nil && r.recordsDue != nil {
		r.recordsDue()
	}
}

// PlacedRecords is Records with every place that is a link in the project also
// under the name it leads to, as the links are at this moment. An error means a
// place could not be told: then nothing says the file about to change is not a
// record, and the caller refuses.
func (r *Runner) PlacedRecords() (plan.Records, error) {
	if r == nil {
		return plan.BuiltinRecords(), nil
	}
	return r.placed(r.Records())
}

func (r *Runner) placed(rec plan.Records) (plan.Records, error) {
	places, err := toolpath.Places(r.workspaceRoot)
	if err == nil {
		rec, err = rec.Placed(places)
	}
	if err != nil {
		return plan.Records{}, fmt.Errorf("the place of the program's own records is unknown, so no file is changed: %w", err)
	}
	return rec, nil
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
	// Asked about every file of a large rename: only the places it needs.
	records, err := r.placed(r.Records().Values())
	if err != nil {
		return protocol.NewError(protocol.InvalidParams, err.Error(), map[string]any{"path": relSlash, "reason": "protected value"})
	}
	names := []string{relSlash}
	if real, err := toolpath.RealRel(r.workspaceRoot, relSlash); err == nil && real != relSlash {
		names = append(names, real)
	}
	for _, name := range names {
		changed, err := records.ChangedValues(name, before, after)
		if len(changed) == 0 {
			continue
		}
		v := changed[0]
		var msg string
		if err != nil {
			msg = fmt.Sprintf("%v. It holds a setting that is not changed here (%s), so the file has to stay readable", err, strings.Join(v.Key, "."))
		} else {
			msg = fmt.Sprintf("%s: %s is not changed by editing the file: %s. The rest of the file may be edited", relSlash, strings.Join(v.Key, "."), v.Route)
		}
		settings := make([]string, 0, len(changed))
		for _, v := range changed {
			settings = append(settings, strings.Join(v.Key, "."))
		}
		return protocol.NewError(protocol.InvalidParams, msg, map[string]any{"path": relSlash, "reason": "protected value", "settings": settings})
	}
	return nil
}

// ProtectedEdit is a file of an edit that is not written: a record, or a file
// with Settings that only their own tool or the person changes.
type ProtectedEdit struct {
	Path     string
	Settings []string
}

// ProtectedEdits are the files FSApplyStagedOps refuses to change for what they
// are. edits are the ops and diffs what a dry run of them gave; nothing is
// written.
func (r *Runner) ProtectedEdits(ctx context.Context, edits []ops.AnyOp, diffs []applier.FileDiff) ([]ProtectedEdit, error) {
	r.RefreshRecords()
	if _, err := r.PlacedRecords(); err != nil {
		return nil, err
	}
	var out []ProtectedEdit
	take := func(rel string, err error) error {
		e, ok := protocol.AsError(err)
		if !ok {
			return err
		}
		data, _ := e.Data.(map[string]any)
		switch data["reason"] {
		case "protected record":
			out = append(out, ProtectedEdit{Path: rel})
		case "protected value":
			settings, _ := data["settings"].([]string)
			out = append(out, ProtectedEdit{Path: rel, Settings: settings})
		default:
			return err
		}
		return nil
	}
	checkPlace := r.checkPlaces(true)
	for _, op := range edits {
		if op.MkdirAll == nil {
			continue // its file is among the diffs
		}
		if err := take(op.MkdirAll.Path, checkPlace(op.MkdirAll.Path)); err != nil {
			return nil, err
		}
	}
	for _, d := range diffs {
		err := checkPlace(d.Path)
		if err == nil {
			err = r.checkOwnedValues(ctx, d.Path, d.Before, d.After)
		}
		if err := take(d.Path, err); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkPlaces is asked where edits lead when they are written, for a folder may
// have come, or become a link, since they were made. None goes to a record under
// another name. A record by its own name is refused to an edit that was staged:
// the record's own tool does not stage. What a client sends is a person's.
func (r *Runner) checkPlaces(staged bool) func(relSlash string) error {
	var records plan.Records
	var err error
	asked := false
	return func(relSlash string) error {
		if !asked { // once for all the files of a write
			r.RefreshRecords()
			records, err = r.PlacedRecords()
			asked = true
		}
		refuse := func(why string) error {
			return protocol.NewError(protocol.InvalidParams, why, map[string]any{"path": relSlash, "reason": "protected record"})
		}
		if err != nil {
			return refuse(err.Error())
		}
		if !staged {
			if _, own := r.Records().Owns(relSlash); own {
				return nil
			}
		}
		real, resolveErr := toolpath.RealRel(r.workspaceRoot, relSlash)
		if resolveErr != nil {
			return resolveErr
		}
		for _, name := range []string{relSlash, real} {
			if rec, ok := records.Owns(name); ok {
				return refuse(fmt.Sprintf("%s leads to a record (%s) that is not changed by editing the file: %s. Nothing was written", relSlash, name, rec.Route))
			}
		}
		return nil
	}
}

// leadsTo reports a path that is one of those by its name, or by the file the
// name leads to in the project at root.
func leadsTo(root, rel string, those func(string) bool) bool {
	if those(rel) {
		return true
	}
	real, err := toolpath.RealRel(root, rel)
	return err == nil && those(real)
}
