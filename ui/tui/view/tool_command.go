package view

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// commandRows is the least a command's box gives to what the command said.
const commandRows = 5

// commandText is a command's result as lines of text for a box width cells
// wide: its code when it failed, and the end of what it printed, the error
// last. False when result is no command's result, or a running command's
// output so far.
//
// The result is up to 16 KiB of JSON on one line; printed as it is, it wraps
// to hundreds of rows. The box takes no more of them than the 256 bytes of it
// that used to arrive, and no line wraps.
func commandText(result string, width int) (string, bool) {
	var res struct {
		ExitCode *int    `json:"exit_code"`
		Stdout   *string `json:"stdout"`
		Stderr   *string `json:"stderr"`
	}
	if json.Unmarshal([]byte(result), &res) != nil || res.ExitCode == nil || res.Stdout == nil || res.Stderr == nil {
		return "", false
	}
	var lines []string
	for _, stream := range []string{*res.Stdout, *res.Stderr} {
		if stream = strings.TrimRight(stream, "\r\n"); stream == "" {
			continue
		}
		for _, line := range strings.Split(stream, "\n") {
			lines = append(lines, ansi.Truncate(printable(line), width, "…"))
		}
	}
	var head []string
	if *res.ExitCode != 0 {
		head = append(head, fmt.Sprintf("exit %d", *res.ExitCode))
	}
	room := max(commandRows, (270+width-1)/width) - len(head)
	if len(lines) > room {
		earlier := len(lines) - (room - 1)
		head = append(head, ansi.Truncate(fmt.Sprintf("… %d earlier lines", earlier), width, "…"))
		lines = lines[earlier:]
	}
	if len(head)+len(lines) == 0 {
		return "(no output)", true
	}
	return strings.Join(append(head, lines...), "\n"), true
}

// printable is a line of a command's output that moves nothing on the screen:
// no escape sequences, no control characters, tabs as spaces. What a carriage
// return wrote over is gone.
func printable(line string) string {
	line = strings.TrimRight(ansi.Strip(line), "\r")
	line = line[strings.LastIndexByte(line, '\r')+1:]
	line = strings.ReplaceAll(line, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, line)
}
