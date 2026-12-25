package uiscan

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDictionaries_MissingKey(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		want  string
	}{
		{"one key", []string{"locales/en.json", "{\n \"a\": \"A\",\n \"b\": {\"c\": \"C\"}\n}", "locales/de.json", `{"a": "A"}`}, "locales/en.json:3 missing_key b.c"},
		{"the other way", []string{"locales/en.json", `{"a": "A"}`, "locales/de.json", "{\"a\": \"A\",\n\"b\": \"B\"}"}, "locales/de.json:2 missing_key b"},
		{"folders", []string{"src/i18n/en/menu.json", `{"a": "A"}`, "src/i18n/pt-BR/menu.json", `{}`, "src/i18n/en/page.json", `{"x": "A"}`}, "src/i18n/en/menu.json:1 missing_key a\nsrc/i18n/en/page.json:0 missing_key page"},
		{"yaml with the language on top", []string{"config/locales/en.yml", "en:\n  a: A\n  b: B\n", "config/locales/ru.yml", "ru:\n  a: A\n"}, "config/locales/en.yml:3 missing_key b"},
		{"the language in the name", []string{"messages.en.json", `{"a": "A"}`, "messages.fr.json", `{"b": "B"}`}, "messages.en.json:1 missing_key a\nmessages.fr.json:1 missing_key b"},
		{"scripts", []string{"i18n/en.ts", "export default {\n  a: 'A',\n  'b.c': `B`,\n} as const\n", "i18n/ru.ts", "const ru = { a: 'A' }\nexport default ru\n"}, "i18n/en.ts:3 missing_key b.c"},
		{"all in one", []string{"src/words.ts", "const WORDS: Record<Lang, Words> = {\n  en: { a: 'A', b: ['x'], c: 'C', d: 'D' },\n  ru: { a: 'A', c: 'C', d: 'D' },\n};\n"}, "src/words.ts:2 maybe_missing_key b"},

		{"alike", []string{"locales/en.json", `{"a": "A"}`, "locales/de.json", `{"a": ""}`}, ""},
		{"forms of a number", []string{"locales/en.json", `{"a_one": "A", "a_other": "B"}`, "locales/ru.json", `{"a_one": "A", "a_few": "B", "a_many": "C"}`}, ""},
		{"forms of a number in yaml", []string{"locales/en.yml", "en: {a: {one: A, other: B}}", "locales/ru.yml", "ru: {a: {one: A, few: B, many: C, other: D}}"}, ""},
		{"a country that takes the rest from its language", []string{"locales/en.json", `{"a": "A", "b": "B"}`, "locales/en-GB.json", `{"a": "A"}`, "locales/de.json", `{"a": "A", "b": "B"}`}, ""},
		{"one language", []string{"locales/en.json", `{"a": "A"}`}, ""},
		{"no dictionaries", []string{"data/id.json", `{"a": 1}`, "data/no.json", `{}`}, ""},
		{"a part from elsewhere, which is said", []string{"i18n/en.ts", "export default { a: 'A' }", "i18n/ru.ts", "export default { ...rest }"}, "i18n/ru.ts:0 unread"},
		{"an object that is none", []string{"a.ts", "const x = { id: {a: 1}, name: {b: 1} }"}, ""},
	} {
		if got := brief(Dictionaries(t.Context(), filesOf(c.files...))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	got := Dictionaries(t.Context(), filesOf("locales/en.json", `{"a": "A"}`, "locales/de.json", `{}`, "locales/fr.json", `{}`, "locales/ru.json", `{"a": "A"}`))
	want := []Spot{{Kind: MissingKey, File: "locales/en.json", Subject: "a", Line: 1, Facts: map[string]string{"in": "en, ru", "missing": "de, fr"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestDictionaries_BrokenIsNotEmpty(t *testing.T) {
	for path, src := range map[string]string{
		"locales/de.json": `{"a": "A", `, "locales/de.yml": "a: [", "locales/de.ts": "export default { a: 'A', ",
		"locales/de.yaml": "x: &x [*x]\n<<: {", "locales/de.js": "module.exports = load('x')",
	} {
		en := strings.Replace(path, "de.", "en.", 1)
		words := `{"a": "A", "b": "B"}`
		if strings.HasSuffix(path, "s") {
			words = "export default " + words
		}
		if strings.HasSuffix(path, "json") || !strings.HasSuffix(path, "s") {
			words = `{"a": "A", "b": "B"}`
		}
		got := Dictionaries(t.Context(), filesOf(en, words, path, src))
		if len(got) != 1 || got[0].Kind != Unread || got[0].File != path {
			t.Errorf("%s: %+v", path, got)
		}
	}
	for _, src := range []string{strings.Repeat(`{"a":`, 5000) + "1" + strings.Repeat("}", 5000), strings.Repeat(" ", mostBytes+1), "[1]", ""} {
		if got := Dictionaries(t.Context(), filesOf("locales/de.json", src, "locales/en.json", `{"a": "A"}`)); len(got) != 1 || got[0].Kind != Unread {
			t.Errorf("%.20q: %+v", src, got)
		}
	}
}

func TestHasWords(t *testing.T) {
	for path, want := range map[string]bool{"locales/en.json": true, "src/i18n/ru.ts": true, "messages.en.json": true, "data/en.json": false, "a/words.ts": false, "a/translations.ts": true} {
		src := "{}"
		if strings.HasSuffix(path, "ts") {
			src = "export const X = { en: { a: 'A', b: 'B', c: 'C' }, ru: { a: 'A', b: 'B', c: 'C' } }"
		}
		if got := HasWords(t.Context(), filesOf(path, src)); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
	if HasWords(t.Context(), nil) || len(Dictionaries(t.Context(), nil)) != 0 {
		t.Error("words out of nothing")
	}
}

func TestDictionaries_LargeOnesEnd(t *testing.T) {
	files := map[string][]byte{}
	var b strings.Builder
	b.WriteString("{")
	for i := range 20000 {
		fmt.Fprintf(&b, "\"key%d\": \"x\",\n", i)
	}
	b.WriteString("\"z\": 1}")
	for i, lang := range strings.Fields("aa ab af ak am an ar as av ay az ba be bg bi bm bn bo br bs ca ce ch co cr cs cu cv cy da") {
		files["locales/"+lang+".json"] = []byte("{}")
		if i == 0 {
			files["locales/"+lang+".json"] = []byte(b.String())
		}
	}
	files["i18n/en.yml"] = []byte("a0: &a0 {x: 1}\n" + strings.Repeat("b: ", 1) + "1\n" + func() string {
		var y strings.Builder
		for i := 1; i < 60; i++ {
			fmt.Fprintf(&y, "a%d: &a%d {l: *a%d, r: *a%d}\n", i, i, i-1, i-1)
		}
		return y.String()
	}())
	files["i18n/de.yml"] = []byte("a: 1")
	files["locales/en.json"] = []byte(`{"` + strings.Repeat("x", 500000) + `": {` + strings.Repeat(`"a":1,`, 50000) + `"b":1}}`)
	start := time.Now()
	got := Dictionaries(t.Context(), files)
	if len(got) < 20000 || len(got[1000].Facts["missing"]) > 200 {
		t.Errorf("%d", len(got))
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}
