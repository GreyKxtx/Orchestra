package arch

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

	Sub       string `json:"sub,omitempty"`
	Confirmed bool   `json:"confirmed,omitempty"`
}

// Baseline is the state later ones are compared with.
type Baseline struct {
	Findings []Known `json:"findings"`
	// Checks are the parts of the catalogue that were checked, each with the
	// revision of its check. A baseline of before there were any has none.
	Checks map[string]int `json:"checks,omitempty"`
}

// BaselineOf makes the findings the state to compare with. What was accepted
// or confirmed in was, and is still there, stays so.
func BaselineOf(findings []Finding, was Baseline) Baseline {
	had := map[string]Known{}
	for _, k := range was.Findings {
		had[k.ID] = k
	}
	b := Baseline{Findings: make([]Known, 0, len(findings)), Checks: was.Checks}
	for _, f := range findings {
		k := Known{ID: f.ID, Kind: f.Kind, Subject: f.Subject, Sub: f.Sub, Accepted: had[f.ID].Accepted, Confirmed: had[f.ID].Confirmed}
		if f.Kind == KindCycle {
			k.Units = f.Units
		}
		b.Findings = append(b.Findings, k)
	}
	return b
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

// CompareWithin is Compare for a run in which not every check took part: ran
// are the parts of the catalogue that were checked, each with the revision of
// its check. What did not run found nothing and mended nothing, so its known
// findings are not gone. What the baseline was never checked for, or by
// another revision, is not new: it was there and nobody had looked.
func CompareWithin(now []Finding, was Baseline, ran map[string]int) (gone []Known) {
	for _, k := range Compare(now, was) {
		if _, ok := ran[subOf(k.Sub, k.Kind)]; ok {
			gone = append(gone, k)
		}
	}
	checked := was.Checks
	if len(checked) == 0 {
		checked = map[string]int{}
		for _, sub := range subOfKind {
			checked[sub] = 1
		}
	}
	for i := range now {
		sub := subOf(now[i].Sub, now[i].Kind)
		if rev, ok := checked[sub]; now[i].Status == StatusNew && (!ok || rev != ran[sub]) {
			now[i].Status = StatusKnown
		}
	}
	return gone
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
