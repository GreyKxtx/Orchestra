package plan

// RecordPaths lists the paths of r, for the tests of the whole list.
func RecordPaths(r Records) []string {
	var out []string
	for _, rec := range r.recs {
		out = append(out, rec.Path)
	}
	return out
}
