package arch

// Delta is what came and what went between two states of a project.
type Delta struct{ Added, Gone []Finding }

// DeltaOf compares two states by what the findings are about, not by where
// they stand. A cycle that gained members is added, and the one it grew from
// is not gone; one that lost some, or fell into several, is neither: the
// circle is still there and it is no worse. What a person accepted, and what
// is only to be looked at by hand, is no change either way.
func DeltaOf(before, after []Finding) Delta {
	return Delta{
		Added: missing(after, before, func(f, was Finding) bool { return within(f.Units, was.Units) }),
		Gone: missing(before, after, func(f, is Finding) bool {
			return within(f.Units, is.Units) || within(is.Units, f.Units)
		}),
	}
}

// missing are the findings that others lack; same tells whether a cycle of
// others stands for a cycle under another name.
func missing(findings, others []Finding, same func(f, other Finding) bool) []Finding {
	ids := map[string]bool{}
	var cycles []Finding
	for _, o := range others {
		ids[o.ID] = true
		if o.Kind == KindCycle {
			cycles = append(cycles, o)
		}
	}
	var out []Finding
next:
	for _, f := range findings {
		// Left out here and not before: accepting a finding does not make it go.
		if ids[f.ID] || f.Status == StatusAccepted || f.ByHand {
			continue
		}
		if f.Kind == KindCycle {
			for _, c := range cycles {
				if same(f, c) {
					continue next
				}
			}
		}
		out = append(out, f)
	}
	return out
}
