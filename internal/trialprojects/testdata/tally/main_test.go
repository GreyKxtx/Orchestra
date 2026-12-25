package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tally(t *testing.T, file string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(append([]string{"-f", file}, args...), &out)
	return out.String(), err
}

func TestAddThenBalance(t *testing.T) {
	file := filepath.Join(t.TempDir(), "my.ledger")
	for _, args := range [][]string{
		{"add", "-d", "2024-03-01", "Pay", "assets:bank", "1000", "income:work"},
		{"add", "-d", "2024-03-02", "Market", "expenses:food", "34.15", "assets:bank"},
	} {
		if _, err := tally(t, file, args...); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
	out, err := tally(t, file, "balance", "assets")
	if err != nil || !strings.Contains(out, "965.85") {
		t.Errorf("%v\n%s", err, out)
	}
	if out, err := tally(t, file, "check"); err != nil || !strings.HasPrefix(out, "2 entries") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestCheckSaysAllMistakes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "my.ledger")
	text := "2024-03-01 One\n    a  1\n    b  2\n\n2024-13-01 Two\n    a  1\n    b\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := tally(t, file, "check")
	if err == nil || strings.Count(out, "\n") != 2 {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestUnknownCommand(t *testing.T) {
	if _, err := tally(t, "x", "ballance"); err == nil {
		t.Error("no error")
	}
}
