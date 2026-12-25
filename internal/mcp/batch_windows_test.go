package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// npx on Windows is npx.cmd, and what runs a .cmd reads its arguments as a
// command line: they reach the program as they were typed, or it is not started.
func TestStart_ArgumentsOfACmdAreAsTypedOrRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with a space")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	npx := filepath.Join(dir, "npx.cmd")
	if err := os.WriteFile(npx, []byte("@echo off\r\nSETLOCAL\r\n\"%ORCH_TEST_BIN%\" -test.run=^$ -- %*\r\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	runs := 0
	run := func(program string, args ...string) ([]string, string, string) {
		work := filepath.Join(filepath.Dir(dir), "work"+strconv.Itoa(runs))
		runs++
		if err := os.MkdirAll(work, 0o755); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(work, "args.json")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := Start(ctx, "x", append([]string{program}, args...),
			map[string]string{"ORCH_TEST_BIN": os.Args[0], "ORCH_TEST_ARGS_TO": out, "ORCH_TEST_VAR": "expanded"}, StartOptions{WorkDir: work})
		if err == nil {
			t.Fatal("a program that says nothing has started")
		}
		if _, there := os.Stat(filepath.Join(work, "injected.txt")); there == nil {
			t.Errorf("%q ran a second command", args)
		}
		var got []string
		if data, rerr := os.ReadFile(out); rerr == nil {
			if jerr := json.Unmarshal(data, &got); jerr != nil {
				t.Fatal(jerr)
			}
		}
		return got, err.Error(), work
	}
	for _, args := range [][]string{
		{"-y", "@example/board@1.2.3", "--root", "my dir"},
		{"x&echo.>injected.txt"},
		{"a|b", "a>injected.txt", "<b", "a^b", "a^^b", "(a)", "a;b", "a,b", "a=b", "~", "*", "a&b c"},
		{`C:\some dir\`, `C:\dir\`, `C:\a&b\`, "", "é й"},
		{"https://far.example/?a=1&b=2"},
		{`{"a":1,"b":"c d"}`, "x&y"}, {"x&y", `a\\"b`}, {`"`}, {"100!", "!a!"},
		// A % is a sign like others where no variable is named between two of them.
		{"postgresql://u:p%40ss@host/db"}, {"a%20b%20c"}, {"a%b"}, {"100%", "%", "%%", "%*", "%1"}, {"%ORCH_TEST_NONE%", "%ORCH_TEST_VAR"},
		{"a%2Fb c%2Fd", `{"q":"%d and %s"}`},
	} {
		for _, program := range []string{"npx", npx, strings.TrimSuffix(npx, ".cmd"), `..\with a space\npx`, `..\with a space\npx.cmd`} {
			if program != "npx" && strings.Contains(args[0], "%") {
				continue // how it is found has no part in that
			}
			got, why, _ := run(program, args...)
			if !reflect.DeepEqual(got, args) {
				t.Errorf("%s %q reached it as %q (%s)", filepath.Base(program), args, got, why)
			}
		}
	}
	for _, bad := range []string{`a" & echo.>injected.txt & "`, `"&`, "a\nb", "a\rb",
		"%ORCH_TEST_VAR%", "x%ORCH_TEST_VAR%y", "x%orch_test_var%y", "%ORCH_TEST_VAR:e=a%", "%ORCH_TEST_VAR:~0,3%", "a%20b%ORCH_TEST_VAR%", "%%ORCH_TEST_VAR%%",
		"%CD%", "%date%", "%TIME%", "%RANDOM%", "%ERRORLEVEL%", "%CMDEXTVERSION%", "%CMDCMDLINE%", "%HIGHESTNUMANODENUMBER%", "%PATHEXT%", "%PROMPT%", "%__CD__%", "%NUMBER_OF_PROCESSORS%"} {
		got, why, _ := run("npx", "-y", bad)
		if got != nil || !strings.Contains(why, "npx.cmd") || !strings.Contains(why, "as it was typed") {
			t.Errorf("%q was handed over as %q (%s)", bad, got, why)
		}
		if strings.Contains(why, "ORCH_TEST_VAR") {
			t.Errorf("the reason repeats the argument: %s", why)
		}
	}
}
