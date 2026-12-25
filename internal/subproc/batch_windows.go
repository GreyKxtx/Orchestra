package subproc

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

var plainWord = regexp.MustCompile(`^[A-Za-z0-9._/\\:@+-]+$`)

// KeepArguments sees to it that a command file (.cmd, .bat: npx is one) gets its
// arguments as they are given, or says which of them cannot be handed over. Such
// a file is run by cmd.exe, which reads the whole line as a command first; os/exec
// writes the line for a program. So cmd.exe is started here in the open, with the
// line written for it. Call it before the start.
func KeepArguments(cmd *exec.Cmd) error {
	// A path without its extension gets one only at the start: ask for it now.
	at := cmd.Path
	if !filepath.IsAbs(at) {
		at = filepath.Join(cmd.Dir, at)
	}
	at, err := filepath.Abs(at)
	if err == nil {
		at, err = exec.LookPath(at)
	}
	if err != nil || !slices.Contains([]string{".cmd", ".bat"}, strings.ToLower(filepath.Ext(at))) {
		return nil // what is not there is said by the start
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	file := filepath.Base(at)
	if strings.Contains(at, "%") {
		return fmt.Errorf("%s cannot be started: its folder has a %% in its name", file)
	}
	line := `"` + at + `"`
	quoted := false // as cmd.exe sees it: it knows no \"
	for i, arg := range cmd.Args[1:] {
		word := batchWord(arg)
		line += " " + word
		for _, c := range word {
			switch {
			case c == '"':
				quoted = !quoted
			case c < ' ', c == '%', !quoted && strings.ContainsRune("&|<>^()", c):
				return fmt.Errorf("argument %d cannot be handed to %s as it was typed: Windows takes a %% and some signs beside a quote for its own there", i+1, file)
			}
		}
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.Path = filepath.Join(system, "cmd.exe")
	cmd.SysProcAttr.CmdLine = `cmd.exe /e:ON /v:OFF /d /s /c "` + line + `"`
	return nil
}

// batchWord is an argument in quotes unless it is a plain word, written as a
// program reads it: a quote as \", and the backslashes before a quote doubled.
func batchWord(arg string) string {
	if plainWord.MatchString(arg) {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for i := range len(arg) {
		switch arg[i] {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteByte(arg[i])
	}
	b.WriteString(strings.Repeat(`\`, slashes))
	b.WriteByte('"')
	return b.String()
}
