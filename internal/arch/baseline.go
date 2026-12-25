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
// in was, and is still there, stays accepted.
func BaselineOf(findings []Finding, was Baseline) Baseline {
	accepted := map[string]string{}
	for _, k := range was.Findings {
		accepted[k.ID] = k.Accepted
	}
	b := Baseline{Findings: make([]Known, 0, len(findings))}
	for _, f := range findings {
		k := Known{ID: f.ID, Kind: f.Kind, Subject: f.Subject, Accepted: accepted[f.ID]}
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

// cycleAround finds the known cycle that had all of units in it.
func cycleAround(units []string, known []Known) (Known, bool) {
	for _, k := range known {
		if k.Kind != KindCycle {
			continue
		}
		had := make(map[string]bool, len(k.Units))
		for _, u := range k.Units {
			had[u] = true
		}
		all := true
		for _, u := range units {
			all = all && had[u]
		}
		if all {
			return k, true
		}
	}
	return Known{}, false
}
