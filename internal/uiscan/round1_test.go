package uiscan

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Only what is a dictionary for sure is compared.
func TestDictionaries_WhatIsNone(t *testing.T) {
	const countries = "{ de: { capital: 'Berlin', phone: '49', tld: 'de' }, fr: { capital: 'Paris', phone: '33', tld: 'fr', sea: 'yes' } }"
	const bubble = "const size = { sm: { icon: 'h-4', text: 'text-sm' }, lg: { icon: 'h-6', text: 'text-lg', gap: 'gap-2' } }"
	for _, c := range []struct{ name, path, src, want string }{
		{"columns", "a.tsx", "const cols = { sm: { span: 6 }, lg: { span: 4, offset: 1 } }", ""},
		{"columns with texts", "a.tsx", "const cols = { sm: { a: 'x', b: 'y', c: 'z' }, lg: { a: 'x', b: 'y', c: 'z', d: 'w' } }", ""},
		{"tags", "a.tsx", "const styles = { hr: { margin: '1px' }, br: { display: 'none' }, li: { color: 'red', padding: 0 } }", ""},
		{"directions", "a.ts", "const x = { en: { dir: 'ltr' }, ar: { dir: 'rtl', font: 'Noto' } }", ""},
		{"directions among the words", "src/i18n/config.ts", "export const x = { en: { dir: 'ltr', name: 'English' }, ar: { dir: 'rtl', name: 'Arabic', font: 'Noto' } }", ""},
		{"numbers", "a.ts", "const x = { en: { a: 1, b: 2, c: 3 }, de: { a: 1, b: 2, c: 3, d: 4 } }", ""},
		{"little in common", "a.ts", "const x = { en: { a: 'a', b: 'b', c: 'c' }, de: { a: 'a', d: 'd', e: 'e' } }", ""},
		{"columns in a part that is translated", "a.tsx", "import { useTranslation } from 'react-i18next'\nconst cols = { sm: { a: '6' }, lg: { a: '4', b: '1' } }", ""},

		{"columns among the words", "src/i18n/index.ts", "const cols = { sm: { span: 6 }, lg: { span: 4, offset: 1 } }", ""},

		{"texts that are alike", "a.ts", "const x = { en: { a: 'a', b: 'b', c: 'c', d: 'd' }, de: { a: 'a', b: `b`, c: () => 'c' } }", "a.ts:1 maybe_missing_key d"},
		{"one of three has little", "a.ts", "const x = { en: { a: 'a', b: 'b', c: 'c' }, de: { a: 'a', b: 'b', c: 'c' }, fr: { a: 'a' } }", "a.ts:1 maybe_missing_key b\na.ts:1 maybe_missing_key c"},
		{"a table by country", "src/geo.ts", "export const x = " + countries, ""},
		{"with a language that is no country", "src/geo.ts", "export const x = { en: { capital: 'London', phone: '44', tld: 'uk' }, fr: { capital: 'Paris', phone: '33', tld: 'fr', sea: 'yes' } }", "src/geo.ts:1 maybe_missing_key sea"},
		{"countries of the island", "src/geo.ts", "export const x = { uk: { a: 'a', b: 'b', c: 'c' }, fr: { a: 'a', b: 'b', c: 'c', d: 'd' } }", ""},
		{"a language with its country", "src/geo.ts", "export const x = { 'de-DE': { a: 'a', b: 'b', c: 'c' }, 'fr-FR': { a: 'a', b: 'b', c: 'c', d: 'd' } }", "src/geo.ts:1 maybe_missing_key d"},
		{"a table by country in a known place", "src/i18n/geo.ts", "export const x = " + countries, "src/i18n/geo.ts:1 missing_key sea"},
		{"and in a library's resources", "src/a.ts", "import i18n from 'i18next'\ni18n.init({ resources: " + countries + " })", "src/a.ts:2 missing_key sea"},
		{"a known place", "src/i18n/index.ts", "export const x = { en: { a: 'a', b: 'b' }, de: { a: 'a' } }", "src/i18n/index.ts:1 missing_key b"},
		{"a known place, of languages that are words too", "src/i18n/index.ts", "export const x = { it: { a: 'a', b: 'b' }, hr: { a: 'a' } }", "src/i18n/index.ts:1 maybe_missing_key b"},
		{"and with a plain one beside them", "src/i18n/index.ts", "export const x = { it: { a: 'a', b: 'b' }, hr: { a: 'a' }, de: { a: 'a', b: 'b' } }", "src/i18n/index.ts:1 missing_key b"},
		{"of a library, all words too", "src/a.ts", "import i18n from 'i18next'\ni18n.init({ resources: { it: { a: 'a', b: 'b' }, hr: { a: 'a' } } })", "src/a.ts:2 missing_key b"},
		{"a part of a chat", "src/components/messages/Bubble.tsx", bubble, ""},
		{"a part by that name", "src/components/messages.tsx", bubble, ""},
		{"tags of a chat", "messages/Md.tsx", "const x = { hr: { className: 'a' }, li: { className: 'a', role: 'b' } }", ""},
		{"a part in a place for words", "src/i18n/Bubble.tsx", bubble, "src/i18n/Bubble.tsx:1 maybe_missing_key gap"},
		{"sizes alone in a module", "src/messages/sizes.ts", "export " + bubble, "src/messages/sizes.ts:1 maybe_missing_key gap"},
		{"words in a part of a chat", "src/messages/Bubble.tsx", "const x = { en: { a: 'a', b: 'b', c: 'c' }, de: { a: 'a', b: 'b', c: 'c', d: 'd' } }", "src/messages/Bubble.tsx:1 maybe_missing_key d"},
		{"words beside code of a chat", "src/messages/send.ts", "const x = { en: { a: 'a', b: 'b', c: 'c' }, de: { a: 'a', b: 'b', c: 'c', d: 'd' } }\nexport function send() { return x }", "src/messages/send.ts:1 maybe_missing_key d"},
		{"a module of messages", "src/messages/index.ts", "// all\nimport type { T } from './t'\nexport type K = 'a'\nconst x = { en: { a: 'a' }, de: { a: 'a', b: 'b' } } as const\nexport default x\n", "src/messages/index.ts:4 missing_key b"},
		{"and by that name", "src/messages.js", "module.exports = { en: { a: 'a' }, de: { a: 'a', b: 'b' } }", "src/messages.js:1 missing_key b"},
		{"a known name", "src/translations.js", "module.exports = { en: { a: 'a', b: 'b' }, de: { a: 'a' } }", "src/translations.js:1 missing_key b"},
		{"a known library", "src/setup.ts", "import i18n from 'i18next'\ni18n.init({ resources: { en: { translation: { a: 'a', b: 'b' } }, sm: { translation: { a: 'a' } } } })", "src/setup.ts:2 missing_key translation.b"},
	} {
		files := filesOf(c.path, c.src)
		if got := brief(Dictionaries(t.Context(), files)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if got := HasWords(t.Context(), files); got != strings.Contains(c.want, " "+MissingKey) {
			t.Errorf("%s: has words: %v", c.name, got)
		}
	}
}

func TestDictionaries_FilesOfALanguage(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		want  string
	}{
		{"two files of one", []string{"locales/en.json", `{"a": "A"}`, "locales/en.yml", "b: B\n"}, ""},
		{"two files of one and another", []string{"locales/en.json", `{"a": "A"}`, "locales/en.yml", "b: B\n", "locales/de.json", `{"a": "A"}`}, "locales/en.yml:1 missing_key b [en|de]"},
		{"one of the two cannot be read", []string{"locales/en.json", `{"a": "A"}`, "locales/en.yml", "b: [", "locales/de.json", `{"a": "A", "b": "B"}`}, "locales/en.yml:0 unread  [|]"},
		{"a file is missing", []string{"i18n/en/a.json", `{"a": "A"}`, "i18n/en/b.json", `{"x": "A", "y": "B"}`, "i18n/de/a.json", `{"a": "A"}`}, "i18n/en/b.json:0 missing_key b [en|de] file"},
		{"a file with the language in its name", []string{"a/messages.en.json", `{"a": "A"}`, "a/strings.en.json", `{"x": "A"}`, "a/messages.de.json", `{"a": "A"}`}, "a/strings.en.json:0 missing_key strings [en|de] file"},
		{"a country has it from its language", []string{"i18n/en/a.json", `{"a": "A"}`, "i18n/en/b.json", `{"x": "A"}`, "i18n/en-GB/a.json", `{"a": "A"}`}, ""},
		{"not told of a language that is not read", []string{"i18n/en/a.json", `{"a": "A"}`, "i18n/en/b.json", `{"x": "A"}`, "i18n/de/a.json", `{"a": `}, "i18n/de/a.json:0 unread  [|]"},
		{"notes for translators", []string{"_locales/en/messages.json", `{"app": {"message": "A $N$", "description": "D", "placeholders": {"n": {"content": "$1", "example": "E"}}}, "b": {"message": "B"}}`,
			"_locales/de/messages.json", `{"app": {"message": "A $N$"}}`}, "_locales/en/messages.json:1 missing_key b [en|de]"},
	} {
		var got []string
		for _, s := range Dictionaries(t.Context(), filesOf(c.files...)) {
			got = append(got, strings.TrimSpace(fmt.Sprintf("%s:%d %s %s [%s|%s] %s", s.File, s.Line, s.Kind, s.Subject, s.Facts["in"], s.Facts["missing"], s.Facts["what"])))
		}
		if strings.Join(got, "\n") != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStyles_AThemeIsAWholeName(t *testing.T) {
	const faint = " { color: #aaa; background: #fff }"
	for selector, want := range map[string]string{".dark-card": "", ".light-text": "", ".is-dark": "", ".darker": "", ".dark .a": "dark", ".dark.a": "dark",
		".theme-dark .a": "dark", ".sepia-theme .a": "sepia-theme", ".vscode-light .a": "light", ".a:is(.dark .b)": "dark"} {
		got := Styles(t.Context(), filesOf("a.css", selector+faint))
		if len(got) != 1 || got[0].Facts["theme"] != want {
			t.Errorf("%s: %+v, want %q", selector, got, want)
		}
	}
}

func TestStyles_WorkOfOneRule(t *testing.T) {
	for name, shape := range map[string]func(n int) string{
		"selectors and variables": func(n int) string {
			return strings.Repeat(".a, ", n) + ".b { " + strings.Repeat("--a: 1; ", n) + "}"
		},
		"selectors and a long value": func(n int) string {
			return strings.Repeat(".a,", n) + ".b{color:" + strings.Repeat("a", n) + "}"
		},
		"themes and variables": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "[data-theme=t%d], ", i)
			}
			return b.String() + ".b { " + strings.Repeat("--a: 1; ", n) + "}"
		},
	} {
		start := time.Now()
		_, small := styles(t.Context(), filesOf("a.css", shape(500)))
		_, large := styles(t.Context(), filesOf("a.css", shape(4000)))
		if small == 0 || large > 12*small {
			t.Errorf("%s: %d, then %d", name, small, large)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
	// Each small rule in a long one is for all that the long one is for.
	long := strings.Repeat("a,", 900) + "b { "
	for _, one := range []string{"c {} ", "@media x {} "} {
		got, work := styles(t.Context(), filesOf("a.css", long+strings.Repeat(one, 40_000)+"}"))
		if work > 30_000_000 || len(got) != 1 || got[0].Kind != Unread {
			t.Errorf("%q: %d steps, %.300v", one, work, got)
		}
	}
}

func TestDictionaries_WorkGrowsWithTheKeys(t *testing.T) {
	for name, shape := range map[string]func(n int) []dictionary{
		"one language again and again": func(n int) (all []dictionary) {
			for i := range n {
				all = append(all, dictionary{lang: []string{"en", "de"}[i%2], words: map[string]int{fmt.Sprint("a", i): 1}})
			}
			return all
		},
		"many languages": func(n int) (all []dictionary) {
			for i := range n {
				all = append(all, dictionary{lang: fmt.Sprintf("en-%06d", i), words: map[string]int{fmt.Sprint("a", i): 1}})
			}
			return all
		},
	} {
		start := time.Now()
		_, small := compare(shape(500))
		_, large := compare(shape(4000))
		if small < 500 || large > 12*small {
			t.Errorf("%s: %d, then %d", name, small, large)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
	// A long name before many short ones costs its length each time.
	var b strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&b, ",\"%d\":1", i)
	}
	src := `{"` + strings.Repeat("x", 900) + `": {"z": "z"` + b.String()
	got := Dictionaries(t.Context(), filesOf("locales/en.json", src+"}}", "locales/de.json", "{}"))
	if len(got) != 1 || got[0].Kind != Unread {
		t.Errorf("%d spots", len(got))
	}
}

func TestMarkup_TextOutsideOfElements(t *testing.T) {
	const src = "Save the file\n<p>a</p>\nand close it {{ now }}\n"
	if got := brief(Markup(t.Context(), "a.html", []byte(src), true)); got != "a.html:1 untranslated Save the file\na.html:3 untranslated and close it" {
		t.Errorf("%q", got)
	}
	if got := Markup(t.Context(), "a.html", []byte(src), false); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := Markup(t.Context(), "a.vue", []byte("a note between the parts\n<template><p>a</p></template>"), true); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// Who stops it is told that it did not end.
func TestStoppedIsSaid(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, got := range map[string][]Spot{
		"styles":       Styles(ctx, filesOf("a.css", ".a { color: #aaa; background: #fff }")),
		"a page":       Markup(ctx, "a.html", []byte("<button></button>"), true),
		"a script":     Markup(ctx, "a.tsx", []byte(jsx("<button></button>")), true),
		"dictionaries": Dictionaries(ctx, filesOf("locales/en.json", `{"a": "A"}`, "locales/de.json", `{}`)),
	} {
		if len(got) != 1 || got[0].Kind != Unread || got[0].Facts["why"] != "it was stopped" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := Markup(ctx, "a.txt", nil, true); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestDictionaries_ManyInOneFile(t *testing.T) {
	src := "export const x = [" + strings.Repeat("{en:{a:'a'},de:{a:'a'}},", 4000) + "]"
	size := 0
	all := catalogue(t.Context(), "i18n/index.ts", []byte(src))
	for _, d := range all {
		size += len(d.group)
	}
	if len(all) != 8000 || size > 100*len(all) {
		t.Errorf("%d dictionaries whose groups have names of %d characters", len(all), size)
	}
}

// What stands before a page for the program that makes it is no text of it.
func TestMarkup_FrontMatter(t *testing.T) {
	const page = "\n<p>Save the file</p>\n"
	for _, c := range []struct{ name, src, want string }{
		{"of a page", "---\ntitle: Main page of it\nlayout: x\n---" + page, "a.html:5 untranslated Save the file"},
		{"with other line ends", "\ufeff---\r\ntitle: Main page of it\r\n--- \r\n<p>Save the file</p>", "a.html:4 untranslated Save the file"},
		{"with tags in it", "---\n# a note\n\ntext: a <b> of it's\n---" + page, "a.html:6 untranslated Save the file"},
		{"with nothing in it", "---\n---" + page, "a.html:3 untranslated Save the file"},
		{"and no more", "---\ntitle: Main page of it\n---", ""},
		{"not closed", "---\ntitle: x\n" + page, "a.html:4 untranslated Save the file"},
		{"not closed by a longer line", "---\ntitle: x\n----" + page, "a.html:4 untranslated Save the file"},
		{"a line drawn above and below", "---\n<p>Close the file</p>\n---" + page, "a.html:2 untranslated Close the file\na.html:4 untranslated Save the file"},
		{"not at the top", "<p>a</p>\n---\ntitle: it is a text\n---\n", "a.html:2 untranslated --- title: it is a text ---"},
	} {
		if got := brief(Markup(t.Context(), "a.html", []byte(c.src), true)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// In a folder "messages" a file may be called like a language and be none.
func TestDictionaries_PartsOfAChat(t *testing.T) {
	for _, c := range []struct {
		path, src, want string
		words           bool
	}{
		{"src/messages/li.tsx", "export const Li = () => <li/>", "", false},
		{"src/messages/en.tsx", "export const En = () => <p/>", "", false},
		{"src/messages.to.tsx", "export const To = () => <p/>", "", false},
		{"src/messages/to.ts", "export function to() {}", "", false},
		{"src/messages/it.ts", "export default { a: 'a' }", "", true},
		{"src/messages/to.ts", "export default { a: ", "src/messages/to.ts:0 unread", true},
		{"src/messages/en.ts", "export function en() {}", "src/messages/en.ts:0 unread", true},
		{"src/messages/li.json", "{}", "", true},
		{"src/i18n/en.tsx", "export default { a: 'a' }", "", true},
		{"src/i18n/messages/en.tsx", "export default { a: 'a' }", "", true},
	} {
		files := filesOf(c.path, c.src)
		if got := brief(Dictionaries(t.Context(), files)); got != c.want || HasWords(t.Context(), files) != c.words {
			t.Errorf("%s: %q, want %q, has words: %v", c.path, got, c.want, !c.words)
		}
	}
}
