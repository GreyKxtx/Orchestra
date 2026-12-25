package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"example.test/tally/ledger"
	"example.test/tally/report"
)

func load(e env) ([]ledger.Entry, error) {
	f, err := os.Open(e.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("there is no %s yet, start with tally add", e.file)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, mistakes := ledger.Parse(f)
	if len(mistakes) > 0 {
		return nil, fmt.Errorf("%s: %w (tally check shows all)", e.file, mistakes[0])
	}
	return entries, nil
}

func runBalance(e env, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: tally balance [account]")
	}
	entries, err := load(e)
	if err != nil {
		return err
	}
	account := ""
	if len(args) == 1 {
		account = args[0]
	}
	return report.Balance(entries, account).Write(e.out)
}

func runMonth(e env, args []string) error {
	flags := flag.NewFlagSet("month", flag.ContinueOnError)
	plain := flags.Bool("plain", false, "numbers only")
	if err := flags.Parse(args); err != nil {
		return err
	}
	month := e.now()
	if flags.NArg() > 0 {
		var err error
		if month, err = time.Parse("2006-01", flags.Arg(0)); err != nil {
			return fmt.Errorf("the month %q is not like 2006-01", flags.Arg(0))
		}
	}
	entries, err := load(e)
	if err != nil {
		return err
	}
	table := report.Month(entries, month.Year(), month.Month())
	table.Bars = !*plain
	return table.Write(e.out)
}

func runCheck(e env, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: tally check")
	}
	f, err := os.Open(e.file)
	if err != nil {
		return err
	}
	defer f.Close()
	entries, mistakes := ledger.Parse(f)
	for _, m := range mistakes {
		fmt.Fprintln(e.out, m)
	}
	if len(mistakes) > 0 {
		return fmt.Errorf("%d mistakes", len(mistakes))
	}
	fmt.Fprintf(e.out, "%d entries, no mistakes\n", len(entries))
	return nil
}
