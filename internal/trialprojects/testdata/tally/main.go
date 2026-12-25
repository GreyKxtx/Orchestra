// Command tally keeps a ledger in a text file.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

var version = "dev"

// command is one word after "tally".
type command struct {
	about string
	run   func(env, []string) error
}

// env is what a command works with; tests give their own.
type env struct {
	file string
	out  io.Writer
	now  func() time.Time
}

var commands = map[string]command{
	"add":     {"add an entry", runAdd},
	"balance": {"what every account holds", runBalance},
	"month":   {"where the money of a month went", runMonth},
	"check":   {"look for mistakes in the file", runCheck},
}

// errUsage asks for the help text; the message was already printed.
var errUsage = errors.New("usage")

func main() {
	err := run(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		usage(os.Stderr)
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "tally:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("tally", flag.ContinueOnError)
	flags.Usage = func() {}
	file := flags.String("f", "", "the ledger file")
	showVersion := flags.Bool("version", false, "print the version")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintln(out, "tally", version)
		return nil
	}
	if flags.NArg() == 0 {
		return errUsage
	}
	cmd, ok := commands[flags.Arg(0)]
	if !ok {
		return fmt.Errorf("no command %q, see tally -h", flags.Arg(0))
	}
	path, err := ledgerFile(*file)
	if err != nil {
		return err
	}
	return cmd.run(env{file: path, out: out, now: time.Now}, flags.Args()[1:])
}

// ledgerFile finds the file: the flag, then TALLY_FILE, then the home folder.
func ledgerFile(flagged string) (string, error) {
	if flagged != "" {
		return flagged, nil
	}
	if f := os.Getenv("TALLY_FILE"); f != "" {
		return f, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home folder, name the file with -f: %w", err)
	}
	return filepath.Join(home, "tally.ledger"), nil
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: tally [-f file] command [arguments]")
	fmt.Fprintln(w)
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "  %-9s %s\n", name, commands[name].about)
	}
}
