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

func TestCloseMark(t *testing.T) {
	whole := "a\n" + Mark("s", "body")
	for cut := range len(whole) + 1 {
		got := CloseMark(whole[:cut])
		if opened, closed := strings.Count(got, MarkOpen), strings.Count(got, markClose); opened != closed {
			t.Errorf("cut at %d: %q", cut, got)
		}
	}
}
