package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// commandPreviewMax is how much of what a command printed, stdout and stderr
// together, its tool_call_completed carries.
const commandPreviewMax = 16 * 1024

// leftOutLine stands in a cut stream for its middle.
const leftOutLine = "\n[... %d bytes left out ...]\n"

func isCommandTool(name string) bool {
	switch name {
	case "bash", "exec", "exec.run":
		return true
	}
	return false
}

// commandPreview is a command's result as the screen gets it: the same JSON,
// with stdout and stderr cut in the middle when they are too long together.
// False when out is no such result, which is then cut like any other.
func commandPreview(out []byte) (string, bool) {
	var res struct {
		ExitCode *int    `json:"exit_code"`
		Stdout   *string `json:"stdout"`
		Stderr   *string `json:"stderr"`
	}
	if json.Unmarshal(out, &res) != nil || res.ExitCode == nil || res.Stdout == nil || res.Stderr == nil {
		return "", false
	}
	if len(*res.Stdout)+len(*res.Stderr) <= commandPreviewMax {
		return string(out), true
	}
	// The error first, up to half; the output has what is left.
	stderr := cutMiddle(*res.Stderr, commandPreviewMax/2)
	stdout := cutMiddle(*res.Stdout, commandPreviewMax-len(stderr))
	cut, err := replaceFields(out, map[string]any{"stdout": stdout, "stderr": stderr, "truncated": true})
	if err != nil {
		return "", false
	}
	return string(cut), true
}

// cutMiddle is s in at most limit bytes: its start, a line that counts what is
// left out, and its end, which gets three quarters of the room.
func cutMiddle(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	room := limit - len(fmt.Sprintf(leftOutLine, len(s)))
	head := room / 4
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	tail := len(s) - (room - room/4)
	for tail < len(s) && !utf8.RuneStart(s[tail]) {
		tail++
	}
	return s[:head] + fmt.Sprintf(leftOutLine, tail-head) + s[tail:]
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
