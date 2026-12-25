package report

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"example.test/tally/ledger"
)

// Balance gives what each account holds, with the accounts above it. With a
// name only this account and those below it are shown.
func Balance(entries []ledger.Entry, account string) Table {
	sums := map[string]ledger.Amount{}
	var table Table
	for _, e := range entries {
		for _, l := range e.Lines {
			if !within(l.Account, account) {
				continue
			}
			table.Total += l.Amount
			for name := l.Account; name != ""; name = above(name) {
				if within(name, account) {
					sums[name] += l.Amount
				}
			}
		}
	}
	for name, sum := range sums {
		table.Rows = append(table.Rows, Row{name, sum})
	}
	slices.SortFunc(table.Rows, func(a, b Row) int { return cmp.Compare(a.Account, b.Account) })
	return table
}

// Month gives what was spent in a month, the largest first.
func Month(entries []ledger.Entry, year int, month time.Month) Table {
	sums := map[string]ledger.Amount{}
	var table Table
	for _, e := range entries {
		if e.Date.Year() != year || e.Date.Month() != month {
			continue
		}
		for _, l := range e.Lines {
			if within(l.Account, "expenses") {
				sums[l.Account] += l.Amount
				table.Total += l.Amount
			}
		}
	}
	for name, sum := range sums {
		table.Rows = append(table.Rows, Row{strings.TrimPrefix(name, "expenses:"), sum})
	}
	slices.SortFunc(table.Rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.Sum, a.Sum), cmp.Compare(a.Account, b.Account))
	})
	return table
}

func within(name, account string) bool {
	return account == "" || name == account || strings.HasPrefix(name, account+":")
}

func above(name string) string {
	i := strings.LastIndexByte(name, ':')
	if i < 0 {
		return ""
	}
	return name[:i]
}
