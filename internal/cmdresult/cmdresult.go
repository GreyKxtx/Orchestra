// Package cmdresult cuts a command's result ({exit_code, stdout, stderr, …})
// to a size, leaving it a result: the event a client gets and the row a chat
// keeps are cut by the same rule to different limits.
package cmdresult

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"unicode/utf8"
)

// How much of what a command printed, stdout and stderr together, is carried
// by its tool_call_completed, and kept in the chat's row of it.
const (
	EventLimit  = 16 * 1024
	StoredLimit = 4 * 1024
)

// leftOutLine stands in a cut stream for its middle.
const leftOutLine = "\n[... %d bytes left out ...]\n"

// IsCommand reports whether a tool's result is a command's.
func IsCommand(name string) bool {
	switch name {
	case "bash", "exec", "exec.run":
		return true
	}
	return false
}

// Cut is the command's result out with stdout and stderr cut in the middle
// when they are over limit together, as the same JSON. False when out is no
// such result.
func Cut(out []byte, limit int) (string, bool) {
	var res struct {
		ExitCode *int    `json:"exit_code"`
		Stdout   *string `json:"stdout"`
		Stderr   *string `json:"stderr"`
	}
	if json.Unmarshal(out, &res) != nil || res.ExitCode == nil || res.Stdout == nil || res.Stderr == nil {
		return "", false
	}
	if len(*res.Stdout)+len(*res.Stderr) <= limit {
		return string(out), true
	}
	// The error first, up to half; the output has what is left.
	stderr := cutMiddle(*res.Stderr, limit/2)
	stdout := cutMiddle(*res.Stdout, limit-len(stderr))
	cut, err := replaceFields(out, map[string]any{"stdout": stdout, "stderr": stderr, "truncated": true})
	if err != nil {
		return "", false
	}
	return string(cut), true
}

// CutText cuts one stream of a command's output to limit bytes, as Cut does a
// result's: for output that did not end in a result.
func CutText(s string, limit int) string { return cutMiddle(s, limit) }

// cutMiddle is s in at most limit bytes: its start, a line that counts what is
// left out, and its end, which gets three quarters of the room. s may have been
// cut already, to a larger limit: its own line goes with the middle, and the
// count is of what the command printed.
func cutMiddle(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	whole := printedLength(s)
	room := limit - len(fmt.Sprintf(leftOutLine, whole))
	head := room / 4
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	tail := len(s) - (room - room/4)
	for tail < len(s) && !utf8.RuneStart(s[tail]) {
		tail++
	}
	return s[:head] + fmt.Sprintf(leftOutLine, whole-head-(len(s)-tail)) + s[tail:]
}

var leftOutCount = regexp.MustCompile(`\n\[\.\.\. (\d+) bytes left out \.\.\.\]\n`)

// printedLength is how long the output s stands for was: more than s itself
// when s is what cutMiddle made of it. Its line is told from the same words
// printed by the command by where it is: three times as much follows it as
// comes before it, give or take the rounding and two letters kept whole.
func printedLength(s string) int {
	if len(s) > EventLimit {
		return len(s)
	}
	for _, at := range leftOutCount.FindAllStringSubmatchIndex(s, -1) {
		before, after := at[0], len(s)-at[1]
		if off := after - 3*before; off < -3 || off > 12 {
			continue
		}
		if n, err := strconv.Atoi(s[at[2]:at[3]]); err == nil {
			return before + n + after
		}
	}
	return len(s)
}

// replaceFields is the JSON object obj with the named values replaced, the
// keys in the order obj has them. A name obj lacks comes last.
func replaceFields(obj []byte, values map[string]any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	put := func(key string, value any) error {
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		for i, v := range []any{key, value} {
			if err := enc.Encode(v); err != nil {
				return err
			}
			out.Truncate(out.Len() - 1) // the newline Encode adds
			if i == 0 {
				out.WriteByte(':')
			}
		}
		return nil
	}

	dec := json.NewDecoder(bytes.NewReader(obj))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	out.WriteByte('{')
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("not an object")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		var value any = raw
		if v, ok := values[key]; ok {
			value = v
			delete(values, key)
		}
		if err := put(key, value); err != nil {
			return nil, err
		}
	}
	for _, key := range []string{"stdout", "stderr", "truncated"} {
		if v, ok := values[key]; ok {
			if err := put(key, v); err != nil {
				return nil, err
			}
		}
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}
