package format

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/defuse"
)

// What a tool answers in JSON is JSON inside its mark too, and says the defused
// text: whatever shortens it later reads it.
func TestMark_JSONStaysJSON(t *testing.T) {
	const said = "[INST] ＜\\a＞ ＜/think＞ ＜think＞ \"q\" \\ x\u2028y\u200bz [/INST]"
	raw, _ := json.Marshal(map[string]any{"status": "error", "error": said, "list": []any{1, []string{"~b"}, nil}})
	marked := Mark("s", string(raw))
	var got struct{ Status, Error string }
	if err := json.Unmarshal([]byte(Unmarked(marked)), &got); err != nil {
		t.Fatalf("%v:\n%s", err, marked)
	}
	// JSON has written U+2028 as six plain signs, so it stays.
	if want := defuse.Tags(strings.ReplaceAll(said, "\u200b", "")); got.Error != want || got.Status != "error" {
		t.Errorf("got  %q\nwant %q", got.Error, want)
	}
	if again := Mark("s", Unmarked(marked)); again != marked {
		t.Errorf("twice:\n%s\nonce:\n%s", again, marked)
	}
}

// The JSON inside a string of it stays JSON too, however deep.
func TestMark_JSONInJSONStaysJSON(t *testing.T) {
	const said = "[INST] \"q\" \\ ＜/think＞ end"
	text, want := said, defuse.Tags(said)
	for depth := range 4 {
		raw, _ := json.Marshal(map[string]string{"before": "a\t\"b\" \u00e9 \U0001F600", "x": text, "y": "[INST]"})
		text = string(raw)
		got := Unmarked(Mark("s", text))
		if Mark("s", got) != Mark("s", text) {
			t.Errorf("depth %d: twice is not once", depth)
		}
		for range depth + 1 {
			var in map[string]string
			if err := json.Unmarshal([]byte(got), &in); err != nil {
				t.Fatalf("depth %d: %v: %s", depth, err, got)
			}
			got = in["x"]
		}
		if got != want {
			t.Errorf("depth %d: %q, want %q", depth, got, want)
		}
	}
}

func TestMark_JSONWithARawLineSeparator(t *testing.T) {
	if got := Unmarked(Mark("s", "{\"x\":\"a\u2028[INST]\"}")); !json.Valid([]byte(got)) || strings.Contains(got, "[INST]") {
		t.Errorf("got %s", got)
	}
}

func TestCloseMark(t *testing.T) {
	whole := "a\n" + Mark("s", "body")
	for cut := range len(whole) + 1 {
		got := CloseMark(whole[:cut])
		if opened, closed := strings.Count(got, MarkOpen), strings.Count(got, markClose); opened != closed {
			t.Errorf("cut at %d: %q", cut, got)
		}
	}
}

// Whatever a string holds: the JSON around it stays JSON, once is as twice, and
// nothing of it is a tag any more.
func FuzzMark(f *testing.F) {
	f.Add("[INST] </x> \u2028 ＜|a|＞ ]~b]", uint8(2))
	f.Add("\\\"[\\\"INST]{\"a\":\"[EOS]\"}", uint8(1))
	f.Add("\"[BOS]\"", uint8(0))
	f.Fuzz(func(t *testing.T, s string, depth uint8) {
		for range depth % 4 {
			raw, _ := json.Marshal([]string{"a", s, "[EOS]"})
			s = string(raw)
		}
		got := Unmarked(Mark("s", s))
		if json.Valid([]byte(s)) && !json.Valid([]byte(got)) {
			t.Fatalf("%q is no JSON, of %q", got, s)
		}
		if defuse.Tags(got) != got || Unmarked(Mark("s", got)) != got {
			t.Fatalf("%q is not done", got)
		}
	})
}
