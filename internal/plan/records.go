package plan

import (
	"fmt"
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

// ownedRecord and ownedValue keep the path in the form it is compared in.
type ownedRecord struct {
	Record
	path string
}

type ownedValue struct {
	OwnedValue
	file string
}

const (
	runLogRoute = "the program writes it as it runs, to show and to resume that work"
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
	{Path: ".orchestra/backlog.json", Route: backlogTool},
	{Path: ".orchestra/backlog.lock", Route: backlogTool},
	{Path: ".orchestra/check.json", Route: "project_check writes it: run the check again"},
	{Path: ".orchestra/arch_baseline.json", Route: "project_check keeps in it what was known before, and the user accepts a finding; if it cannot be read, ask the user to mend or delete it"},
	{Path: ".orchestra/sessions", Dir: true, Route: runLogRoute},
	{Path: ".orchestra/runs", Dir: true, Route: runLogRoute},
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
		add := ownedRecord{Record: rec, path: fsutil.CanonicalPath(rec.Path)}
		at := len(out.recs)
		for i, have := range out.recs {
			if have.path == add.path {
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
		add := ownedValue{OwnedValue: v, file: fsutil.CanonicalPath(v.File)}
		at := len(out.vals)
		for i, have := range out.vals {
			if have.file == add.file && reflect.DeepEqual(have.Key, add.Key) {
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

// Owns reports a path that is a record, or that lies in one.
func (r Records) Owns(path string) (Record, bool) {
	p := fsutil.CanonicalPath(path)
	for _, rec := range r.recs {
		if rec.owns(p) {
			return rec.Record, true
		}
	}
	return Record{}, false
}

func (rec ownedRecord) owns(p string) bool {
	if p == rec.path {
		return rec.Match == nil
	}
	below, ok := strings.CutPrefix(p, rec.path+"/")
	if !ok || !rec.Dir {
		return false
	}
	name, _, _ := strings.Cut(below, "/")
	return rec.Match == nil || rec.Match(name)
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
		if p == "." || p == rec.path || strings.HasPrefix(rec.path, p+"/") {
			return rec.Record, true
		}
	}
	return Record{}, false
}

// ValueFiles are the files with an owned value that are path or lie under it.
func (r Records) ValueFiles(path string) []string {
	p := fsutil.CanonicalPath(path)
	var out []string
	for _, v := range r.vals {
		if p != "." && v.file != p && !strings.HasPrefix(v.file, p+"/") {
			continue
		}
		if !slices.Contains(out, v.File) {
			out = append(out, v.File)
		}
	}
	return out
}

// ChangedValue reports the owned value of the file at path that before and
// after, two texts of the file, do not both have. A before that is no YAML has
// no values; an after that is none is an error, for nobody can say what it
// holds.
func (r Records) ChangedValue(path, before, after string) (OwnedValue, bool, error) {
	if before == after {
		return OwnedValue{}, false, nil
	}
	p := fsutil.CanonicalPath(path)
	var was, is map[string]any
	parsed := false
	for _, v := range r.vals {
		if v.file != p {
			continue
		}
		if !parsed {
			parsed = true
			// Read as the settings are (config.Load): anchors, merge keys and
			// the first document count for what they do there.
			if err := yaml.Unmarshal([]byte(after), &is); err != nil {
				return v.OwnedValue, false, fmt.Errorf("%s would not be readable YAML: %w", v.File, err)
			}
			if err := yaml.Unmarshal([]byte(before), &was); err != nil {
				was = nil
			}
		}
		old, had := valueAt(was, v.Key)
		now, has := valueAt(is, v.Key)
		if had != has || !reflect.DeepEqual(old, now) {
			return v.OwnedValue, true, nil
		}
	}
	return OwnedValue{}, false, nil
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
