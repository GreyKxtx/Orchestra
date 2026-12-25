// Package report adds up entries.
package report

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"example.test/tally/ledger"
)

// Row is an account with its sum.
type Row struct {
	Account string
	Sum     ledger.Amount
}

// Table is a list of accounts with a total below.
type Table struct {
	Rows  []Row
	Total ledger.Amount
	Bars  bool // draw how large each sum is
}

const barWidth = 30

// Write prints the table.
func (t Table) Write(w io.Writer) error {
	out := bufio.NewWriter(w)
	names, sums, most := len("total"), len(t.Total.String()), ledger.Amount(0)
	for _, r := range t.Rows {
		names = max(names, len([]rune(r.Account)))
		sums = max(sums, len(r.Sum.String()))
		most = max(most, r.Sum)
	}
	for _, r := range t.Rows {
		fmt.Fprintf(out, "%-*s  %*s", names, r.Account, sums, r.Sum)
		if t.Bars && r.Sum > 0 {
			fmt.Fprint(out, "  ", strings.Repeat("█", max(1, int(r.Sum*barWidth/most))))
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "%s\n%-*s  %*s\n", strings.Repeat("-", names+sums+2), names, "total", sums, t.Total)
	return out.Flush()
}
