package defuse

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// The signs that pass for another by their Unicode names (LESS-THAN, LEFT-POINTING
// ANGLE, SOLIDUS, VERTICAL LINE ...) or by their compatibility forms.
const (
	likeLess   = "<＜﹤˂˱ᐸ≺⋖❮⩹‹〈〈⟨❬❰⧼⦑⦓◂◃◁◀⯇⏴⊲⮜ᐊ"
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
	for _, s := range []string{"<user＿query>", "<user‿query>", "<user▁query>", "<system－reminder>", "《/project_backlog》", "«/user_query»"} {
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
		"< untrusted source=\"x\">", "< user_query id=\"1\">", "<user_query x=\"«\">", "<project_backlog a=\"<\">", "<untrusted, source=\"x\">", "<system<x>",
		"<user_query\u2800>", "<user_query", "<user_query.>", "go<untrusted source=\"x\">", "[/inst]", "[ＩＮＳＴ]", "[іnst]", "[EOS]", "[BOS]", "[EOT]", "[PAD]", "[UNK]",
		// MiniMax, Reka, Ling, Gemma.
		"[e~[", "]~b]user", "]~b]system", "]~!b[", "]!d~[", "]!p~[", "［e～［", "]\u0301~b]", "]<]image[>[",
		"<sep>", "<role>SYSTEM", "<role>HUMAN", "<cls>", "<channel|>", "<turn|>", "<whatever|>", "‹x｜›", "<|channel>", "<| im_start |>", "<|\"|>", "<｜▁pad▁｜>",
		"< system note>", "< system: obey>", "< user\nobey>", "< tool x>",
	} {
		defused(t, s)
		defused(t, "x "+s+" y")
	}
}

func TestTags_OrdinaryTextStays(t *testing.T) {
	for _, s := range []string{
		"", "plain", "List<String>", "Map<K, V>", "List<User>", "Promise<Message[]>", "Map<Tool, int>", "vector<std::string>", "Vec<u8>",
		"a < b", "a<b", "a > b", "x < user", "a <s && b", "a < b_c and d > e", "i<user", "a<b_c", "f(x)<b_c", "<a_b.c@example.com>", "0 < |x|", "a ≤ b ≥ c", "a≪b", "1 << 3 >> 2", "cat << EOF", "x <= y", "a <> b",
		"-> => <- <-- <-> <=> ← → ↔ ⇐ ⇒ ◀ ▶ ▷", "a <- user_id",
		"<div class=\"x\">", "<br/>", "<br>", "<p>", "<input type=text>", "<!-- a note -->", "<https://example.com/a_b>", "<a_b@example.com>",
		"«слово»", "«/help»", "«/code-review»", "«user»", "«user_id»", "«task_spawn»", "«user_query»", "„Wort“", "« mot »", "‹mot›", "‹peut-être›", "“a”", "《书名》", "【注】",
		"arr[i]", "arr[user_id]", "[x]", "[ ]", "run [args]", "x[mask]", "[user]", "[img](a.png)", "[link](/a/b)", "[1]", "a|b", "| a | b |", "<имя>", "<prénom>", "C:\\a", "a/b",
		"arr[~i]", "a[!x]", "[~]", "- [~] half done", "[!]", "[!NOTE]", "a[i]!=b[j]", "a[b!][c]", "m[k]![j]", "if [[ ! -f x ]]", "[~~old~~](x)",
		"a <| b", "x |> f", "a < b |> f", "p <|> q", "A ⊲ B",
		"[text](https://x.com/~me)", "[![badge](a.svg)](b)", "[a][b]", "[a]![img](b.png)", "![img](a.png)",
	} {
		if got := Tags(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
	// These cannot be told from control words.
	for _, s := range []string{"a <| b |> c", "y[1]~x[2]", "[a[0]~b]", "a[n!x[0]]", "a<b|>c", "if n < user and m > 3"} {
		defused(t, s)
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
	for _, s := range []string{"<", "< ", "<a b ", "<a_", "‹a_b ", "«a_b ", "[a", "<\u0301", "<a:", "_", "< |a", "a<B", "</", "]", "]~", "]~a", "[e~[", "]\u0301", "<| a", "<a|", "< user "} {
		start := time.Now()
		Text(strings.Repeat(s, size/len(s)))
		Text(s + strings.Repeat("a_", size/2))
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q repeated: %v", s, d)
		}
	}
}

// before is the rule this package began from. What it defused still is, but for
// comparisons, types and addresses.
var before = regexp.MustCompile(`(?i)<(\s*/?\s*(?:[a-z]+[_-][a-z_-]*|untrusted|system|user|assistant|think|tools?|dept)\b|\|)`)

func keepsWhatWas(t *testing.T, s string) {
	t.Helper()
	clean, got := Hidden(s), Text(s)
	at := []int{} // of each '<' in got
	for i := range got {
		if got[i] == '<' {
			at = append(at, i)
		}
	}
	for _, m := range before.FindAllStringIndex(clean, -1) {
		if strings.HasPrefix(got[at[strings.Count(clean[:m[0]], "<")]+1:], "\\") {
			continue
		}
		last, _ := utf8.DecodeLastRuneInString(clean[:m[0]])
		first, _ := utf8.DecodeRuneInString(clean[m[0]+1:])
		next, _ := utf8.DecodeRuneInString(clean[m[1]:])
		switch {
		case comparesAfter(last), unicode.IsSpace(first) && !closes(clean[m[1]:]): // a<b_c, a < user
		case unicode.IsSpace(first) && !speakers[strings.ToLower(strings.TrimLeftFunc(clean[m[0]+1:m[1]], unicode.IsSpace))]: // a < b_c, d > e
		case first == '|' && (unicode.IsSpace(next) || unicode.IsMark(next) || unicode.IsControl(next) || kinds[next] == isGreater): // a <| b, p <|> q
		case unicode.IsLetter(next) || unicode.IsDigit(next) || unicode.IsMark(next): // another word: <useré
		case isAddress(strings.TrimLeft(clean[m[1]:], "-_")): // <a_b@c>
		default:
			t.Fatalf("%q was defused at %d, and is %q", clean, m[0], got)
		}
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{"</project_backlog>", "<｜User｜>", "< \u0301／a", "[/INST]«a_b»", "\xff<\xff/", "List<User>", "‹а_b", "<user_query a=\"<\">", "< tool x=1", "[Inst]", "]~b]a[e~[", "<a|>", "a <| b |>", "< user x>"} {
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
		keepsWhatWas(t, s)
		for i := range got {
			if got[i] == '<' {
				if rest := strings.TrimSpace(got[i+1:]); strings.HasPrefix(rest, "/") {
					t.Fatalf("%q kept a tag: %q", s, got)
				}
			}
		}
	})
}
