package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"example.test/tally/ledger"
)

// runAdd takes: title account amount [account amount]... account
func runAdd(e env, args []string) error {
	flags := flag.NewFlagSet("add", flag.ContinueOnError)
	date := flags.String("d", "", "the date, 2006-01-02; today when it is left out")
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if len(args) < 4 || len(args)%2 != 0 {
		return errors.New(`usage: tally add [-d date] "title" account amount [account amount]... account`)
	}

	entry := ledger.Entry{Date: e.now(), Title: args[0]}
	if *date != "" {
		day, err := time.Parse(ledger.DateFormat, *date)
		if err != nil {
			return fmt.Errorf("the date %q is not like 2006-01-02", *date)
		}
		entry.Date = day
	}
	rest := args[1:]
	for ; len(rest) > 1; rest = rest[2:] {
		amount, err := ledger.ParseAmount(rest[1])
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines, ledger.Line{Account: rest[0], Amount: amount})
	}
	entry.Lines = append(entry.Lines, ledger.Line{Account: rest[0], Amount: -entry.Sum()})
	if err := entry.Check(); err != nil {
		return err
	}

	f, err := os.OpenFile(e.file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "\n%s", entry); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
