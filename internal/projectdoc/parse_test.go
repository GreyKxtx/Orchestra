package projectdoc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func examples(t testing.TB) map[string][]byte {
	t.Helper()
	files, err := filepath.Glob("testdata/*.md")
	if err != nil || len(files) < 7 {
		t.Fatalf("examples: %v, %v", files, err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = data
	}
	return out
}

func TestParse_RoundTripsByteForByte(t *testing.T) {
	for name, data := range examples(t) {
		if got := Parse(data).Bytes(); !bytes.Equal(got, data) {
			t.Errorf("%s changed:\n%q\n%q", name, data, got)
		}
	}
	if data := examples(t)["crlf_bom.md"]; !bytes.HasPrefix(data, []byte("\ufeff")) || !bytes.Contains(data, []byte("\r\n")) {
		t.Error("the CRLF example lost its line ends or its mark")
	}
}

func TestParse_KnowsTheSixTopicsInBothLanguages(t *testing.T) {
	for name, lang := range map[string]string{"ru.md": "ru", "en.md": "en", "crlf_bom.md": "ru"} {
		d := Parse(examples(t)[name])
		if !d.Adopted() || d.Lang() != lang || d.Rest() != "" || d.Empty() {
			t.Errorf("%s: adopted %v, language %q, rest %q", name, d.Adopted(), d.Lang(), d.Rest())
		}
		for _, topic := range Topics {
			if !d.Has(topic.ID) || d.Text(topic.ID) == "" {
				t.Errorf("%s: no %s", name, topic.ID)
			}
		}
		if strings.Contains(d.Text(TopicStack), "\r") || !strings.HasPrefix(d.Text(TopicStack), "- Go 1.26") {
			t.Errorf("%s: stack is %q", name, d.Text(TopicStack))
		}
	}
	d := Parse(examples(t)["foreign.md"])
	if d.Adopted() || d.Has(TopicAbout) || d.Text(TopicCommands) != "- Tests: `make test`" {
		t.Errorf("foreign.md: %q", d.Text(TopicCommands))
	}
	for _, want := range []string{"# My project", "By hand.", "### Commands", "last line"} {
		if !strings.Contains(d.Rest(), want) {
			t.Errorf("rest has no %q: %q", want, d.Rest())
		}
	}
	if d := Parse(nil); !d.Empty() || d.Lang() != "" || d.Adopted() {
		t.Error("an empty file is an empty document")
	}
	if !Parse([]byte(Marker + "\n\n## About\n\n## Stack\n")).Empty() {
		t.Error("headings alone are an empty document")
	}
}

func TestParse_HeadingInsideAFenceIsText(t *testing.T) {
	d := Parse(examples(t)["fences.md"])
	for id, want := range map[TopicID]bool{
		TopicAbout: true, TopicRules: true, TopicStack: false, TopicDecisions: false, TopicCommands: false,
	} {
		if d.Has(id) != want {
			t.Errorf("%s: %v", id, d.Has(id))
		}
	}
	if d.Rest() != "" || d.Text(TopicRules) != "- Real." {
		t.Errorf("rest %q, rules %q", d.Rest(), d.Text(TopicRules))
	}
	if Parse([]byte("```\n" + Marker + "\n```\n")).Adopted() {
		t.Error("the marker shown in a code block adopts the file")
	}
	// The end of a list item ends its code block.
	if !Parse([]byte("- ```sh\n  x\n\n## Stack\n")).Has(TopicStack) {
		t.Error("a heading after a list item was taken for its code")
	}
}

func TestParse_SecondHeadingOfATopicIsRest(t *testing.T) {
	d := Parse([]byte("## Stack\n\nGo\n\n## Стек\n\nRust\n"))
	if d.Text(TopicStack) != "Go" || d.Rest() != "## Стек\n\nRust" {
		t.Errorf("stack %q, rest %q", d.Text(TopicStack), d.Rest())
	}
}

func TestTopics_LimitsAddUpToTheTotal(t *testing.T) {
	sum := 0
	for _, topic := range Topics {
		sum += topic.Limit
	}
	if len(Topics) != 6 || sum != TotalLimit {
		t.Errorf("%d topics, %d tokens", len(Topics), sum)
	}
}

func TestTokens_CountsLettersNotBytes(t *testing.T) {
	for _, letter := range []string{"ж", "g"} {
		if got := Tokens(strings.Repeat(letter, 300)); got != 100 {
			t.Errorf("300 %s: %d", letter, got)
		}
	}
	if Tokens("") != 0 || Tokens("a") != 1 || Tokens("abcd") != 2 {
		t.Error("a part of a token is a token")
	}
}

func TestWith_LeavesOtherBytesAlone(t *testing.T) {
	const text = "first\n\n    second"
	for name, data := range examples(t) {
		for _, topic := range Topics {
			before := Parse(data)
			after := before.With(topic.ID, text)
			if !bytes.Equal(before.Bytes(), data) {
				t.Fatalf("%s: With changed the document it was called on", name)
			}
			again := Parse(after.Bytes())
			if again.Text(topic.ID) != text {
				t.Errorf("%s: %s reads back as %q", name, topic.ID, again.Text(topic.ID))
			}
			if again.Adopted() != before.Adopted() || again.Rest() != before.Rest() {
				t.Errorf("%s: %s changed the rest", name, topic.ID)
			}
			if i := before.index(topic.ID); i >= 0 {
				var head, tail string
				for _, p := range before.parts[:i] {
					head += p.raw()
				}
				for _, p := range before.parts[i+1:] {
					tail += p.raw()
				}
				got := string(after.Bytes())
				if !strings.HasPrefix(got, before.bom+head+before.parts[i].head) || !strings.HasSuffix(got, tail) {
					t.Errorf("%s: bytes outside %s changed:\n%q", name, topic.ID, got)
				}
			}
			if got := string(after.Bytes()); before.eol() == "\r\n" && strings.Count(got, "\n") != strings.Count(got, "\r\n") {
				t.Errorf("%s: mixed line ends after %s", name, topic.ID)
			}
			if cleared := Parse(after.With(topic.ID, "").Bytes()); !cleared.Has(topic.ID) || cleared.Text(topic.ID) != "" {
				t.Errorf("%s: %s was not cleared", name, topic.ID)
			}
		}
	}
	if d := Parse([]byte("## About")).With("seventh", "x"); string(d.Bytes()) != "## About" {
		t.Errorf("an unknown topic changed the file: %q", d.Bytes())
	}
}

func TestWith_PutsAMissingTopicInItsPlace(t *testing.T) {
	d := Parse([]byte("intro\n## Стек\nGo\n## Чужое\nx"))
	for _, topic := range Topics {
		if !d.Has(topic.ID) {
			d = d.With(topic.ID, "")
		}
	}
	want := "intro\n\n## Что это\n\n## Стек\nGo\n\n## Архитектура\n\n## Команды\n\n## Правила кода\n\n## Решения\n\n## Чужое\nx"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWith_KeepsAMarkerThatStandsInATopic(t *testing.T) {
	d := Parse([]byte("## About\n\nold\n"+Marker+"\n\n## Stack\n")).With(TopicAbout, "new")
	if !d.Adopted() || d.Text(TopicAbout) != "new" {
		t.Errorf("%q", d.Bytes())
	}
}

func FuzzParse_RoundTrips(f *testing.F) {
	for _, data := range examples(f) {
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d := Parse(data)
		if !bytes.Equal(d.Bytes(), data) {
			t.Fatalf("%q became %q", data, d.Bytes())
		}
		if n := len([]rune(d.ForPrompt(PromptOptions{}))); n > 4700 {
			t.Fatalf("%d letters go to the model", n)
		}
	})
}
