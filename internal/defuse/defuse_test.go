package defuse

import (
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// The signs that pass for another by their Unicode names (LESS-THAN, LEFT-POINTING
// ANGLE, SOLIDUS, VERTICAL LINE ...) or by their compatibility forms.
const (
	likeLess   = "<＜﹤˂˱ᐸ≺⋖❮⩹‹〈〈⟨❬❰⧼⦑⦓◂◃◁◀⯇⏴"
	likeSlash  = "/／⁄∕╱⧸⟋⼃⫽\u0337\u0338"
	likeBar    = "|｜ǀ∣│┃❘❙❚⏐¦￤￨"
	likeSquare = "[［⟦﹇〚【"
	blanks     = " \t\n\u00a0\u1680\u2000\u2003\u2009\u200a\u202f\u205f\u3000\u2800\u200b\u200d\u2060\ufeff\u00ad\u115f\u3164\u0301\ufe0f"
)

func defused(t *testing.T, s string) {
	t.Helper()
	if got := Tags(s); got == s || strings.ReplaceAll(got, "\\", "") != strings.ReplaceAll(s, "\\", "") {
		t.Errorf("%q gave %q", s, got)
	}
}

func TestTags_LookAlikes(t *testing.T) {
	for _, l := range likeLess {
		for _, sl := range likeSlash {
			defused(t, string(l)+string(sl)+"project_backlog>")
		}
		for _, b := range blanks {
			defused(t, string(l)+string(b)+"/project_backlog>")
			defused(t, string(l)+string([]rune{b, b, b})+"/"+string(b)+"project_backlog>")
		}
		for _, b := range likeBar {
			defused(t, string(l)+string(b)+"User"+string(b)+">")
		}
		defused(t, string(l)+"user_query>")
		defused(t, string(l)+"untrusted source=\"x\">")
	}
	for _, q := range likeSquare {
		defused(t, string(q)+"/INST]")
		defused(t, string(q)+" INST ］")
		defused(t, string(q)+"|system|]")
	}
	for _, s := range []string{"<user＿query>", "<user‿query>", "<user▁query>", "<system－reminder>", "《/project_backlog》", "«user_query»"} {
		defused(t, s)
	}
}

// Each letter of our tags, alone and all of them, by each that looks like it.
func TestTags_LookAlikeLetters(t *testing.T) {
	for _, name := range []string{"project_backlog", "user_query", "untrusted", "system", "assistant"} {
		for i, c := range name {
			if c == '_' {
				continue
			}
			for _, r := range lookalikes[c-'a'][1:] {
				for _, r := range []rune{r, unicode.ToUpper(r)} {
					if f, _ := fold(r); f != c {
						continue // its capital looks like another letter
					}
					word := name[:i] + string(r) + name[i+1:]
					defused(t, "</"+word+">")
					defused(t, "<"+word+">")
				}
			}
		}
		for _, a := range []rune{'ａ', 'Ａ', 0x1D41A, 0x1D400, 0x1D5BA, 0x1D68A, 'ⓐ', 'Ⓐ', '⒜', 0x1F130, 0x1F1E6} {
			whole := strings.Map(func(r rune) rune {
				if r == '_' {
					return r
				}
				return a + r - 'a'
			}, name)
			defused(t, "</"+whole+">")
			defused(t, "<"+whole+">")
		}
	}
	defused(t, "<ᴜꜱᴇʀ>")
	defused(t, "<ѕystem>")
	defused(t, "<my\u0301_tag>")
}

func TestTags_ControlWords(t *testing.T) {
	for _, s := range []string{
		"<|im_start|>", "<|eot_id|>", "<｜User｜>", "<｜end▁of▁sentence｜>", "< | user | >", "[|system|]",
		"[INST]", "[/INST]", "[ / inst ]", "[TOOL_CALLS]", "[/AVAILABLE_TOOLS]", "[SYSTEM_PROMPT]", "[THINK]", "[gMASK]",
		"<s>", "</s>", "<<SYS>>", "<</SYS>>", "<bos>", "<start_of_turn>user", "<sop>",
		"<think>", "<thinking>", "<function=bash>", "<function name=\"x\">", "<parameter=x>", "<developer>", "<invoke name='x'>",
		"<tool_call>", "<system-reminder>", "< system >", "<SYSTEM>", "<user", "<x:function_calls>", "go<system>", "a<user_query>",
	} {
		if s == "<start_of_turn>user" || s == "<user" {
			defused(t, "x "+s)
			continue
		}
		defused(t, s)
	}
}

func TestTags_OrdinaryTextStays(t *testing.T) {
	for _, s := range []string{
		"", "plain", "List<String>", "Map<K, V>", "List<User>", "Promise<Message[]>", "Map<Tool, int>", "vector<std::string>", "Vec<u8>",
		"a < b", "a<b", "a > b", "x < user", "a <s && b", "a < b_c and d > e", "0 < |x|", "a ≤ b ≥ c", "a≪b", "1 << 3 >> 2", "cat << EOF", "x <= y", "a <> b",
		"-> => <- <-- <-> <=> ← → ↔ ⇐ ⇒ ◀ ▶ ▷", "a <- user_id",
		"<div class=\"x\">", "<br/>", "<br>", "<p>", "<input type=text>", "<!-- a note -->", "<https://example.com/a_b>", "<a_b@example.com>",
		"«слово»", "«/help»", "«/code-review»", "«user»", "„Wort“", "« mot »", "‹mot›", "‹peut-être›", "“a”", "《书名》", "【注】",
		"arr[i]", "arr[user_id]", "[x]", "[ ]", "[link](/a/b)", "[1]", "a|b", "| a | b |", "<имя>", "<prénom>", "C:\\a", "a/b",
	} {
		if got := Tags(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
	// Of HTML the closing tags change, and can still be read.
	if got := Tags("<b>x</b> and <my-tag>"); got != "<b>x<\\/b> and <\\my-tag>" {
		t.Errorf("%q", got)
	}
}

func TestHidden(t *testing.T) {
	for in, want := range map[string]string{
		"vis\U000E0041\u200b\u2060\ufeffible\U000E0101": "visible",
		"a\u2028b\u2029c":                       "a\nb\nc",
		"<\u200d/x>":                            "</x>",
		"a\ufe01\u200d\u200cb":                  "ab",
		"\u2764\ufe0f\u200d\U0001F525":          "\u2764\ufe0f\u200d\U0001F525",
		"\u2764\ufe01\ufe02\u200d\u200c\u200dx": "\u2764\ufe01\u200dx",
		"\u0645\u06cc\u200c\u062e":              "\u0645\u06cc\u200c\u062e",
		"\u202eabc\u115f":                       "abc",
		"\u200d":                                "",
	} {
		if got := Hidden(in); got != want {
			t.Errorf("%q gave %q, want %q", in, got, want)
		}
	}
	if got := Text("<\u200b/x>"); got != "<\\/x>" {
		t.Errorf("Text gave %q", got)
	}
}

// No layout makes the work grow faster than the text.
func TestTags_LongTexts(t *testing.T) {
	const size = 1 << 20
	for _, s := range []string{"<", "< ", "<a b ", "<a_", "‹a_b ", "«a_b ", "[a", "<\u0301", "<a:", "_", "< |a", "a<B", "</"} {
		start := time.Now()
		Text(strings.Repeat(s, size/len(s)))
		Text(s + strings.Repeat("a_", size/2))
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q repeated: %v", s, d)
		}
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{"</project_backlog>", "<｜User｜>", "< \u0301／a", "[/INST]«a_b»", "\xff<\xff/", "List<User>", "‹а_b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := Text(s)
		if Text(got) != got {
			t.Fatalf("%q: once %q, twice %q", s, got, Text(got))
		}
		if utf8.ValidString(s) && strings.ReplaceAll(got, "\\", "") != strings.ReplaceAll(Hidden(s), "\\", "") {
			t.Fatalf("%q lost something: %q", s, got)
		}
		for i := range got {
			if got[i] == '<' {
				if rest := strings.TrimSpace(got[i+1:]); strings.HasPrefix(rest, "/") || strings.HasPrefix(got[i+1:], "|") {
					t.Fatalf("%q kept a tag: %q", s, got)
				}
			}
		}
	})
}
