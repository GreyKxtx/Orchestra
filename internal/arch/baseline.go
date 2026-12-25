package arch

import (
	"maps"
	"slices"
)

// Statuses of a finding against the baseline.
const (
	StatusNew      = "new"
	StatusKnown    = "known"
	StatusAccepted = "accepted"
)

// Known is a finding the project already had.
type Known struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Subject  string   `json:"subject,omitempty"`
	Units    []string `json:"units,omitempty"` // of a cycle, to tell a smaller one from a new one
	Accepted string   `json:"accepted,omitempty"`

	Sub string `json:"sub,omitempty"`
	// Files are the files of all its places, the first one's first: what it
	// rests on. It is not gone before every one of them was looked at. "" is
	// the whole project, and so is having none.
	Files []string `json:"files,omitempty"`
	// File is the first of them alone, in a baseline of before there were
	// Files. It is read and no longer written.
	File      string `json:"file,omitempty"`
	Confirmed bool   `json:"confirmed,omitempty"`
}

// Baseline is the state later ones are compared with.
type Baseline struct {
	Findings []Known `json:"findings"`
	// Checks are the parts of the catalogue that were checked, each with the
	// revision of its check. A baseline of before there were any has none.
	Checks map[string]int `json:"checks,omitempty"`
	// Boundaries are those a check has already met, by ID.
	Boundaries []string `json:"boundaries,omitempty"`
	// Lost are crossings a check found new whose code went out of sight since.
	// They are not known: one that is seen again is new still.
	Lost []Known `json:"lost,omitempty"`
}

// BaselineOf makes the findings the state to compare with. What was accepted
// or confirmed in was, and is still there, stays so.
func BaselineOf(findings []Finding, was Baseline) Baseline {
	had := map[string]Known{}
	for _, k := range was.Findings {
		had[k.ID] = k
	}
	b := Baseline{Findings: make([]Known, 0, len(findings)), Checks: maps.Clone(was.Checks), Boundaries: slices.Clone(was.Boundaries), Lost: slices.Clone(was.Lost)}
	for _, f := range findings {
		k := knownOf(f)
		k.Accepted, k.Confirmed = had[f.ID].Accepted, had[f.ID].Confirmed
		b.Findings = append(b.Findings, k)
	}
	return b
}

func knownOf(f Finding) Known {
	k := Known{ID: f.ID, Kind: f.Kind, Subject: f.Subject, Sub: f.Sub, Files: f.files()}
	if f.Kind == KindCycle {
		k.Units = f.Units
	}
	return k
}

// Compare sets the status of every finding and returns what the baseline has
// and the project no longer does. A cycle that lost members is the old one
// getting better, not a new one; a cycle that gained some is new.
func Compare(now []Finding, was Baseline) (gone []Known) {
	byID := map[string]Known{}
	for _, k := range was.Findings {
		byID[k.ID] = k
	}
	met := map[string]bool{}
	for i := range now {
		k, ok := byID[now[i].ID]
		now[i].Confirmed = now[i].Confirmed || k.Confirmed
		if !ok && now[i].Kind == KindCycle {
			k, ok = cycleAround(now[i].Units, was.Findings)
		}
		switch {
		case !ok:
			now[i].Status = StatusNew
			continue
		case k.Accepted != "" && k.ID == now[i].ID:
			now[i].Status = StatusAccepted
		default:
			now[i].Status = StatusKnown
		}
		met[k.ID] = true
	}
	for _, k := range was.Findings {
		if !met[k.ID] {
			gone = append(gone, k)
		}
	}
	return gone
}

// Ran is what a run looked at, by the parts of the catalogue.
type Ran struct {
	Revs   map[string]int      // what was checked, with the revision of its check
	Unseen map[string][]string // the files a check that got through did not look at
	Held   []string            // the ids of findings not made because of a file not looked at
	// Code reports a file in a language the graph reads: a cycle and a hub rest
	// on all of those. Without it any file may be one.
	Code func(file string) bool
}

// Compared is what a baseline has and a run did not find.
type Compared struct {
	Gone      []Known // the project no longer has it
	Rechecked []Known // the check looks for other things than it did: it may be there still
}

// CompareWithin is Compare for a run that did not look at everything. What a
// check that did not run, or did not see the file, says nothing of is in
// neither list of the result: it stays as it was. What the baseline was never
// checked for, or by another revision, is not new: it was there and nobody had
// looked. Nor is what rests on a file that was seen in part.
func CompareWithin(now []Finding, was Baseline, ran Ran) (c Compared) {
	missed := Compare(now, was)
	checked := was.Checks
	if len(checked) == 0 {
		checked = map[string]int{}
		for kind, sub := range subOfKind {
			// There were no boundaries before the baseline had a list of them.
			if kind != KindBoundary || len(was.Boundaries) > 0 {
				checked[sub] = 1
			}
		}
	}
	same := func(sub string) bool {
		rev, ok := checked[sub]
		return ok && rev == ran.Revs[sub]
	}
	unseen := map[[2]string]bool{}
	for sub, files := range ran.Unseen {
		for _, f := range files {
			unseen[[2]string{sub, f}] = true
		}
	}
	hidden := func(sub string, files []string) bool {
		return slices.ContainsFunc(files, func(f string) bool { return unseen[[2]string{sub, f}] })
	}
	// What was found is there, by the files it names; that it is not there any
	// more takes all it could rest on.
	unsure := func(sub string, k Known) bool {
		files := k.files()
		switch {
		case k.Kind == KindCycle || k.Kind == KindHub:
			return slices.ContainsFunc(ran.Unseen[sub], func(f string) bool { return ran.Code == nil || ran.Code(f) })
		case len(files) == 0 || slices.Contains(files, ""):
			return len(ran.Unseen[sub]) > 0
		}
		return hidden(sub, files)
	}
	held := map[string]bool{}
	for _, id := range ran.Held {
		held[id] = true
	}
	for _, k := range missed {
		sub := subOf(k.Sub, k.Kind)
		_, checkedNow := ran.Revs[sub]
		switch {
		case !checkedNow || held[k.ID] || unsure(sub, k):
		case same(sub):
			c.Gone = append(c.Gone, k)
		default:
			c.Rechecked = append(c.Rechecked, k)
		}
	}
	for i := range now {
		sub := subOf(now[i].Sub, now[i].Kind)
		if now[i].Status == StatusNew && (!same(sub) || hidden(sub, now[i].files())) {
			now[i].Status = StatusKnown
		}
	}
	return c
}

// files are the files of the finding's places, each once, "" for a place that
// is in no file.
func (f Finding) files() []string {
	var out []string
	had := map[string]bool{}
	for _, p := range f.Places {
		if !had[p.File] {
			had[p.File] = true
			out = append(out, p.File)
		}
	}
	return out
}

func (k Known) files() []string {
	if len(k.Files) == 0 && k.File != "" {
		return []string{k.File}
	}
	return k.Files
}

func subOf(sub, kind string) string {
	if sub != "" {
		return sub
	}
	return SubOfKind(kind)
}

// cycleAround finds the known cycle that had all of units in it.
func cycleAround(units []string, known []Known) (Known, bool) {
	for _, k := range known {
		if k.Kind == KindCycle && within(units, k.Units) {
			return k, true
		}
	}
	return Known{}, false
}

// within reports whether all of units are among of.
func within(units, of []string) bool {
	had := make(map[string]bool, len(of))
	for _, u := range of {
		had[u] = true
	}
	for _, u := range units {
		if !had[u] {
			return false
		}
	}
	return true
}
