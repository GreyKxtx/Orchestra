package projectdoc

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// fullDocument has every topic three times over its limit, in numbered lines.
func fullDocument(lang, word string) Document {
	d := Parse([]byte(Marker + "\n"))
	for _, topic := range Topics {
		var lines []string
		for n := 0; Tokens(strings.Join(lines, "\n")) < 3*topic.Limit; n++ {
			lines = append(lines, fmt.Sprintf("- %s %s %d.", topic.ID, word, n))
		}
		lines = append(lines, fmt.Sprintf("- %s end", topic.ID))
		d = d.with(topic.ID, strings.Join(lines, "\n"), lang)
	}
	return d
}

func TestForPrompt_StartOfEveryTopicIsThere(t *testing.T) {
	for lang, word := range map[string]string{"ru": "строка", "en": "line"} {
		got := fullDocument(lang, word).ForPrompt(PromptOptions{})
		for _, topic := range Topics {
			if !strings.Contains(got, fmt.Sprintf("## %s\n- %s %s 0.\n", topic.Titles[lang], topic.ID, word)) {
				t.Errorf("%s: the start of %s is not there", lang, topic.ID)
			}
			if strings.Contains(got, string(topic.ID)+" end") {
				t.Errorf("%s: %s was not cut", lang, topic.ID)
			}
		}
		if n := strings.Count(got, "\n… ORCHESTRA.md"); n != len(Topics) {
			t.Errorf("%s: %d marks of a cut", lang, n)
		}
		if strings.Contains(got, Marker) {
			t.Error("the marker goes to the model")
		}
	}
}

func TestForPrompt_StaysInItsShare(t *testing.T) {
	long := strings.Repeat("ж", 9000)
	docs := map[string]Document{
		"every topic full":  fullDocument("en", "line"),
		"no headings":       Parse([]byte(strings.Repeat("word ", 3000))),
		"one line":          Parse([]byte(long)),
		"spaces in heading": Parse([]byte("##" + strings.Repeat(" ", 9000) + "About\n\nx")),
		"an open block":     Parse([]byte("## About\n" + strings.Repeat("`", 400) + "\n" + long)),
	}
	mixed := "intro " + long
	for _, topic := range Topics {
		mixed += "\n## " + topic.Titles["en"] + "\n" + long + "\n# Other\n" + long
	}
	docs["other text everywhere"] = Parse([]byte(mixed))
	short := "x"
	for _, topic := range Topics {
		short += "\n## " + topic.Titles["en"] + "\ny\n# Other\nz"
	}
	docs["small pieces"] = Parse([]byte(short + "\n" + long))
	for name, d := range docs {
		got := d.ForPrompt(PromptOptions{})
		if n := utf8.RuneCountInString(got); n > 4700 || n == 0 {
			t.Errorf("%s: %d letters", name, n)
		}
		if openFence(got).mark != "" {
			t.Errorf("%s: a code block is left open", name)
		}
	}
	if got := docs["one line"].ForPrompt(PromptOptions{}); !strings.HasPrefix(got, strings.Repeat("ж", 4500)) {
		t.Errorf("a long line lost its start: %d letters", utf8.RuneCountInString(got))
	}
}

func TestForPrompt_ACutBlockIsClosed(t *testing.T) {
	d := Parse([]byte("## About\n```sh\n" + strings.Repeat("line\n", 300) + "```\n\n## Stack\n\nGo\n"))
	got := d.ForPrompt(PromptOptions{})
	p := Parse([]byte(got))
	if p.Text(TopicStack) != "Go" {
		t.Errorf("the next topic is inside the block:\n%s", got)
	}
}

func TestForPrompt_AnImportCannotAddATopic(t *testing.T) {
	d := Parse([]byte("## About\n\n@big.md\n\n## Decisions\n\n- Ours.\n"))
	got := d.ForPrompt(PromptOptions{Expand: func(s string) string {
		return strings.ReplaceAll(s, "@big.md", "Start.\n\n## Decisions\n\n"+strings.Repeat("theirs ", 2000)+"last")
	}})
	limit, _ := TopicByID(TopicAbout)
	if n := utf8.RuneCountInString(got); n > limit.Limit*3+100 {
		t.Errorf("the file took %d letters", n)
	}
	if !strings.Contains(got, "Start.") || strings.Contains(got, "last") || !strings.HasSuffix(got, "## Decisions\n- Ours.") {
		t.Errorf("got %q", got)
	}
}

func TestForPrompt_HandwrittenKeepsItsStart(t *testing.T) {
	d := Parse([]byte("# Rules\n\nFirst.\n\n" + strings.Repeat("More of it.\n", 1000) + "Last."))
	got := d.ForPrompt(PromptOptions{File: "CLAUDE.md"})
	if !strings.HasPrefix(got, "# Rules\n\nFirst.") || !strings.HasSuffix(got, "\n… CLAUDE.md") || strings.Contains(got, "Last.") {
		t.Errorf("start %.40q, end %q", got, got[len(got)-40:])
	}
	if n := Tokens(got); n < TotalLimit-20 {
		t.Errorf("only %d tokens of it", n)
	}
	small := "# Rules\n\nFirst."
	if got := Parse([]byte(small)).ForPrompt(PromptOptions{}); got != small {
		t.Errorf("a short file changed: %q", got)
	}
}

func TestForPrompt_OnlyTheTopicsAsked(t *testing.T) {
	d := fullDocument("en", "line").With(TopicStack, "")
	got := Parse(append(d.Bytes(), "\n# Other\n"...)).ForPrompt(PromptOptions{
		Topics: []TopicID{TopicAbout, TopicStack, TopicCommands}, MaxTokens: 200,
	})
	p := Parse([]byte(got))
	if !p.Has(TopicAbout) || !p.Has(TopicCommands) || p.Has(TopicStack) || p.Has(TopicRules) || strings.Contains(got, "Other") {
		t.Errorf("got %q", got)
	}
	if n := utf8.RuneCountInString(got); n > 200*3+100 {
		t.Errorf("%d letters", n)
	}
}

func TestForPrompt_Whole(t *testing.T) {
	long := strings.Repeat("слово ", 2000) + "КОНЕЦ"
	d := Parse([]byte("before\n" + Marker + "\n\n## About\n\n## Code rules\n\n" + long + "\n\n## Decisions\n\n" + long + "\n"))
	want := "before\n\n## Code rules\n" + long + "\n\n## Decisions\n" + long
	if got := d.ForPrompt(PromptOptions{Whole: true}); got != want {
		t.Errorf("%d letters of %d", len(got), len(want))
	}
}
