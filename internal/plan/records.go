package plan

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Record is a file, or a directory of files, that only its own tool changes.
// No mode changes one with a file tool or a final patch, and a command's
// change to one is not taken from a preview.
type Record struct {
	// Path is relative to the project root, with "/". Every name a file system
	// takes for it is the record (fsutil.CanonicalPath).
	Path string
	// Dir is a directory with everything in it.
	Dir bool
	// Match says, of the names right in a Dir, which are records; nil is all of
	// them. It is given the name as fsutil.CanonicalName has it.
	Match func(name string) bool
	// Route is how the record does change. The model reads it in the refusal.
	Route string
}

// OwnedValue is a value in a YAML file that may otherwise be edited.
type OwnedValue struct {
	File  string
	Key   []string
	Route string
}

// Records is the list of what is protected. It does not change: With returns
// another one, so a list may be read while a new one is put in its place.
type Records struct {
	recs []ownedRecord
	vals []ownedValue
}

// ownedRecord and ownedValue keep where they are: the listed place first, and,
// after Placed, the one it leads to when that is another.
type ownedRecord struct {
	Record
	places []place
}

type ownedValue struct {
	OwnedValue
	places []place
}

// place is a path relative to the project root as it is spelled, and in the
// form it is compared in; the root itself is ".".
type place struct{ spelled, path string }

func placeAt(p string) place {
	p = path.Clean(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
	return place{spelled: p, path: fsutil.CanonicalPath(p)}
}

// below is what of p lies under the place; false for the place itself and for
// everything beside it.
func (l place) below(p string) (string, bool) {
	if l.path == "." {
		return p, p != "."
	}
	return strings.CutPrefix(p, l.path+"/")
}

// isIn reports the place at p or under it.
func (l place) isIn(p string) bool {
	return p == "." || p == l.path || strings.HasPrefix(l.path, p+"/")
}

const (
	runLogRoute = "the program writes it as it runs, to show and to resume that work"
	programOnly = "the program writes it itself, and there is no tool for it"
	backlogTool = "the backlog tool changes a task and keeps its number and history"
)

// builtinRecords are the records every project has. One whose place depends on
// the project or its settings is added with With.
var builtinRecords = Records{}.With([]Record{
	{Path: OrchestraStateRelPath, Route: "the orchestra Lead changes it with update_working_state{content}, which checks the phase transition and asks the user for what is theirs to allow"},
	{Path: strings.TrimSuffix(OrchestraDeptsRelDir, "/"), Dir: true, Route: "the orchestra Lead changes a department scratchpad with update_working_state{content, dept}; the runtime appends worker results"},
	{Path: ".orchestra/decisions.md", Route: "it records the user's answers, appended by the runtime; to ask the user, return open_questions in task_result or use the question tool"},
	{Path: ".orchestra/decisions.archive.md", Route: "the runtime moves the older entries of decisions.md there"},
	{Path: ".orchestra/contract/EPOCH.yaml", Route: "the runtime maintains it: contract_freeze freezes the artifacts, and an owner's write to an artifact moves the epoch"},
	{Path: ".orchestra/agency", Dir: true, Route: "agents talk through send_message and agent_post"},
	{Path: ".orchestra/tasks", Dir: true, Route: backlogTool},
	{Path: ".orchestra/backlog.lock", Route: backlogTool},
	{Path: ".orchestra/check.json", Route: "project_check writes it: run the check again"},
	{Path: ".orchestra/arch_baseline.json", Route: "project_check keeps in it what was known before, and the user accepts a finding; if it cannot be read, ask the user to mend or delete it"},
	{Path: ".orchestra/sessions", Dir: true, Route: runLogRoute},
	{Path: ".orchestra/runs", Dir: true, Route: runLogRoute},
	{Path: ".orchestra/proofs", Dir: true, Route: programOnly},
	{Path: ".orchestra/model_outcomes.jsonl", Route: programOnly},
	{Path: ".orchestra/model_outcomes.jsonl.lock", Route: programOnly},
}, nil)

// BuiltinRecords are the records every project has.
func BuiltinRecords() Records { return builtinRecords }

// With is r with recs and vals added. One of a path, or of a file and key, that
// is there already takes its place.
func (r Records) With(recs []Record, vals []OwnedValue) Records {
	out := Records{
		recs: append(make([]ownedRecord, 0, len(r.recs)+len(recs)), r.recs...),
		vals: append(make([]ownedValue, 0, len(r.vals)+len(vals)), r.vals...),
	}
	for _, rec := range recs {
		add := ownedRecord{Record: rec, places: []place{placeAt(rec.Path)}}
		at := len(out.recs)
		for i, have := range out.recs {
			if have.places[0].path == add.places[0].path {
				at = i
			}
		}
		if at == len(out.recs) {
			out.recs = append(out.recs, add)
			continue
		}
		out.recs[at] = add
	}
	for _, v := range vals {
		v.Key = append([]string(nil), v.Key...)
		add := ownedValue{OwnedValue: v, places: []place{placeAt(v.File)}}
		at := len(out.vals)
		for i, have := range out.vals {
			if have.places[0].path == add.places[0].path && reflect.DeepEqual(have.Key, add.Key) {
				at = i
			}
		}
		if at == len(out.vals) {
			out.vals = append(out.vals, add)
			continue
		}
		out.vals[at] = add
	}
	return out
}

// Placed is r as the project's links place it now: a record whose listed place is
// a link, or lies behind one, is also what the link leads to. resolve says where
// a path relative to the root leads; inside is false for one that leads out of
// the project, where nothing is written by a tool. Links come and go, so the
// answer is for one question and is not kept.
func (r Records) Placed(resolve func(path string) (leads string, inside bool, err error)) (Records, error) {
	out := Records{recs: slices.Clone(r.recs), vals: slices.Clone(r.vals)}
	also := func(places *[]place) error {
		listed := (*places)[0]
		leads, inside, err := resolve(listed.spelled)
		if err != nil {
			return err
		}
		*places = []place{listed}
		if to := placeAt(leads); inside && to.path != listed.path {
			*places = append(*places, to)
		}
		return nil
	}
	for i := range out.recs {
		if err := also(&out.recs[i].places); err != nil {
			return Records{}, err
		}
	}
	for i := range out.vals {
		if err := also(&out.vals[i].places); err != nil {
			return Records{}, err
		}
	}
	return out, nil
}

// Values is r without the records: the values in files alone.
func (r Records) Values() Records { return Records{vals: r.vals} }

// Owns reports a path that is a record, or that lies in one.
func (r Records) Owns(path string) (Record, bool) {
	p := fsutil.CanonicalPath(path)
	if p == "" {
		return Record{}, false
	}
	for _, rec := range r.recs {
		if rec.owns(p) {
			return rec.Record, true
		}
	}
	return Record{}, false
}

func (rec ownedRecord) owns(p string) bool {
	for _, at := range rec.places {
		if p == at.path && rec.Match == nil {
			return true
		}
		below, ok := at.below(p)
		if !ok || !rec.Dir {
			continue
		}
		if name, _, _ := strings.Cut(below, "/"); rec.Match == nil || rec.Match(name) {
			return true
		}
	}
	return false
}

// HoldsOwned reports a path that is a record or a directory records lie in,
// there yet or not: to delete or rename it takes them along, and to rename
// something onto it puts them there.
func (r Records) HoldsOwned(path string) (Record, bool) {
	if rec, ok := r.Owns(path); ok {
		return rec, true
	}
	p := fsutil.CanonicalPath(path)
	if p == "" {
		return Record{}, false
	}
	for _, rec := range r.recs {
		for _, at := range rec.places {
			if at.isIn(p) {
				return rec.Record, true
			}
		}
	}
	return Record{}, false
}

// ValuePlace is where a file with an owned value lies in a directory: File as it
// is listed, and Below, its path from the directory, "" for the file itself.
type ValuePlace struct{ File, Below string }

// ValuesUnder are the files with an owned value that are path or lie under it.
func (r Records) ValuesUnder(path string) []ValuePlace {
	p := fsutil.CanonicalPath(path)
	if p == "" {
		return nil
	}
	depth := 0
	if p != "." {
		depth = strings.Count(p, "/") + 1
	}
	var out []ValuePlace
	for _, v := range r.vals {
		for _, at := range v.places {
			if !at.isIn(p) {
				continue
			}
			found := ValuePlace{File: v.File, Below: strings.Join(strings.Split(at.spelled, "/")[depth:], "/")}
			if !slices.Contains(out, found) {
				out = append(out, found)
			}
		}
	}
	return out
}

// HoldsValue reports a file with an owned value.
func (r Records) HoldsValue(path string) bool {
	return slices.ContainsFunc(r.ValuesUnder(path), func(v ValuePlace) bool { return v.Below == "" })
}

// ChangedValue is the first of ChangedValues.
func (r Records) ChangedValue(path, before, after string) (OwnedValue, bool, error) {
	changed, err := r.ChangedValues(path, before, after)
	if len(changed) == 0 {
		return OwnedValue{}, false, err
	}
	return changed[0], err == nil, err
}

// ChangedValues are the owned values of the file at path that before and after,
// two texts of the file, do not both have. A before that is no YAML has no
// values; an after that is none is an error, for nobody can say what it holds,
// and the values are all the file has.
func (r Records) ChangedValues(path, before, after string) ([]OwnedValue, error) {
	if before == after {
		return nil, nil
	}
	var out []OwnedValue
	var unreadable error
	p := fsutil.CanonicalPath(path)
	var was, is map[string]any
	parsed := false
	for _, v := range r.vals {
		if !slices.ContainsFunc(v.places, func(at place) bool { return at.path == p }) {
			continue
		}
		if !parsed {
			parsed = true
			// Read as the settings are (config.Load): anchors, merge keys and
			// the first document count for what they do there.
			if err := yaml.Unmarshal([]byte(after), &is); err != nil {
				unreadable = fmt.Errorf("%s would not be readable YAML: %w", v.File, err)
			}
			if err := yaml.Unmarshal([]byte(before), &was); err != nil {
				was = nil
			}
		}
		old, had := valueAt(was, v.Key)
		now, has := valueAt(is, v.Key)
		if unreadable != nil || had != has || !reflect.DeepEqual(old, now) {
			out = append(out, v.OwnedValue)
		}
	}
	return out, unreadable
}

// valueAt is the value under key, a name per level.
func valueAt(doc map[string]any, key []string) (any, bool) {
	var v any = doc
	for _, name := range key {
		var ok bool
		switch m := v.(type) {
		case map[string]any:
			v, ok = m[name]
		case map[any]any: // a mapping with a key that is no string
			v, ok = m[name]
		}
		if !ok {
			return nil, false
		}
	}
	return v, true
}
