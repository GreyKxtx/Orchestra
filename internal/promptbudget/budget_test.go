package promptbudget

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/llm"
)

func TestTokens(t *testing.T) {
	const english, russian = "a list of the tasks", "это список из задач"
	if utf8.RuneCountInString(english) != utf8.RuneCountInString(russian) {
		t.Fatal("setup: the texts differ in length")
	}
	if e, r := Tokens(english), Tokens(russian); e != r || e != 7 {
		t.Errorf("19 letters: %d in English, %d in Russian, want 7", e, r)
	}
	for s, want := range map[string]int{"": 0, "a": 1, "abc": 1, "abcd": 2, "задача": 2} {
		if got := Tokens(s); got != want {
			t.Errorf("Tokens(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestWireTokens(t *testing.T) {
	for n, want := range map[int]int{0: 0, 1: 1, 3: 1, 4: 2, 37: 10, 38: 11, 8192: 2215, 20_000: 5406} {
		if got := WireTokens(strings.Repeat("x", n)); got != want {
			t.Errorf("WireTokens of %d bytes = %d, want %d", n, got, want)
		}
	}
}

func TestCut(t *testing.T) {
	for _, s := range []string{"", "short", "коротко", strings.Repeat("a long text ", 50), strings.Repeat("длинный текст ", 50), strings.Repeat("🙂é", 90)} {
		for max := -1; max <= 250; max++ {
			got := Cut(s, max)
			if Tokens(got) > max && got != "" {
				t.Fatalf("Cut(%.10q, %d) takes %d", s, max, Tokens(got))
			}
			if !utf8.ValidString(got) {
				t.Fatalf("Cut(%.10q, %d) split a letter: %q", s, max, got)
			}
			if Tokens(s) <= max {
				if got != s {
					t.Fatalf("Cut(%.10q, %d) changed a text that fits: %q", s, max, got)
				}
				continue
			}
			if max > 0 && (!strings.HasSuffix(got, "…") || !strings.HasPrefix(s, strings.TrimSuffix(got, "…")) || Tokens(got) != max) {
				t.Fatalf("Cut(%.10q, %d) = %q, want the start of the text, as much as fits, and …", s, max, got)
			}
		}
	}
}

func TestSplit(t *testing.T) {
	const text = "You are <b>.\n<unclosed>\n\n<project_memory>\nnotes\n<user_query>\nquoted\n</user_query>\n</project_memory>\n\n<dept source=\"a.md\">\nx\n</dept>\nthe end"
	got := Split(text)
	var all, labels []string
	for _, b := range got {
		all = append(all, b.Text)
		labels = append(labels, b.Label)
	}
	if joined := strings.Join(all, ""); joined != text {
		t.Errorf("the blocks are not the text:\n%q\n%q", joined, text)
	}
	if l := strings.Join(labels, ","); l != ",project_memory,,dept," {
		t.Fatalf("labels %q", l)
	}
	if in := got[1].Inside(); in != "notes\n<user_query>\nquoted\n</user_query>" {
		t.Errorf("inside project_memory: %q", in)
	}
	if in := got[3].Inside(); in != "x" {
		t.Errorf("inside dept: %q", in)
	}
}

// What stands under a label nobody listed is not taken for the system prompt.
func TestParts_CountTheirOwn(t *testing.T) {
	req := llm.CompleteRequest{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "0123456\n\n<project_memory>\n" + strings.Repeat("m", 37) + "\n</project_memory>\n\n<project_x>\n" + strings.Repeat("x", 370) + "\n</project_x>"},
		{Role: llm.RoleUser, Content: "<user_query>\nhello\n</user_query>"},
	}}
	got := map[string]int{}
	for _, p := range Parts {
		got[p.Name] = p.Of(req)
	}
	if got["system"] < 2 || got["system"] > 5 || got["memory"] != 10 || got["tools"] != 0 {
		t.Errorf("parts %v", got)
	}
	req.Tools = []llm.ToolDef{{Type: "function", Function: llm.ToolFunctionDef{Name: "ls", Parameters: []byte(`{}`)}}}
	for _, p := range Parts {
		if now := p.Of(req); (now != got[p.Name]) != (p.Name == "tools") {
			t.Errorf("%s was %d, with a tool %d", p.Name, got[p.Name], now)
		}
	}
}
