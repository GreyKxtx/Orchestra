package usage

import "time"

// Summary is what was spent in a period.
type Summary struct {
	Models []ModelUse // by provider, then model
	Total  Entry
	// Since is the start of the period, or the first record if that is later:
	// before it nothing was counted.
	Since time.Time
}

// ModelUse is one model's part.
type ModelUse struct {
	Entry
	// Priced: something is known of the price. Without it CostUSD is no zero
	// dollars, and only the tokens can be shown.
	Priced bool
}

// finished is when a run ended, which decides the period it belongs to. A
// record without a date that can be read belongs to none.
func finished(r Record) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, r.FinishedAt)
	return at, err == nil
}

// Since gives the records of runs that ended at from or later, in their order.
func Since(records []Record, from time.Time) []Record {
	var out []Record
	for _, r := range records {
		if at, ok := finished(r); ok && !at.Before(from) {
			out = append(out, r)
		}
	}
	return out
}

// Summarize adds up the period that starts at from; a zero from is all there
// is.
func Summarize(records []Record, from time.Time) Summary {
	models, total := Aggregate(Since(records, from))
	s := Summary{Total: total, Since: from}
	for _, m := range models {
		s.Models = append(s.Models, ModelUse{Entry: m, Priced: m.CostUSD != 0})
	}
	var first time.Time
	for _, r := range records {
		if at, ok := finished(r); ok && (first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	if first.After(from) {
		s.Since = first
	}
	return s
}
