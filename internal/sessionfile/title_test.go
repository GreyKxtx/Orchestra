package sessionfile

import (
	"strings"
	"testing"
)

func TestTitleFromUIMessages(t *testing.T) {
	for name, tc := range map[string]struct {
		rows []UIMessage
		want string
	}{
		"the first line of the first message":  {[]UIMessage{{Role: "system", Text: "hi"}, {Role: "user", Text: "\n  fix\tthe   build \nplease"}, {Role: "user", Text: "later"}}, "fix the build"},
		"cut on a rune":                        {[]UIMessage{{Role: "user", Text: strings.Repeat("ж", 80)}}, strings.Repeat("ж", 59) + "…"},
		"a message that is a picture has none": {[]UIMessage{{Role: "user", Attachments: []UIAttachment{{Path: "a.png"}}}, {Role: "user", Text: "what is this?"}}, "what is this?"},
		"nothing was said":                     {[]UIMessage{{Role: "system", Text: "a notice"}}, ""},
	} {
		if got := TitleFromUIMessages(tc.rows); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// A chat saved before anything was said was named "(empty session)" for good:
// the first message found it named. It is untitled, whoever wrote the file.
func TestLoad_AnEmptySessionIsUntitled(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, &Snapshot{ID: "s1", Title: "(empty session)", UIMessages: []UIMessage{{Role: "system", Text: "a notice"}}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root, "s1")
	if err != nil || got.Title != "" {
		t.Fatalf("title %q (%v), want none", got.Title, err)
	}
}
