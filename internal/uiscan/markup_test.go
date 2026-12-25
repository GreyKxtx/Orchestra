package uiscan

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
)

func kinds(spots []Spot) string {
	var out []string
	for _, s := range spots {
		out = append(out, s.Kind+" "+s.Subject)
	}
	return strings.Join(out, "; ")
}

func jsx(s string) string { return "export const X = (props) => (\n  <>" + s + "</>\n)\n" }

func TestMarkup_JSXAndHTML(t *testing.T) {
	for _, c := range []struct {
		name, jsx, html, want string // html "" when it cannot be written there
	}{
		{"a button with an icon", `<button onClick={go}><TrashIcon /></button>`, `<button onclick="go()"><svg><path d=""/></svg></button>`, "no_name button"},
		{"a picture without words", `<button id="x"><img src="a.png" /></button>`, `<button id="x"><img src="a.png"></button>`, "no_name button#x"},
		{"a field", `<input type="text" name="q" />`, `<input type="text" name="q">`, "no_name input[name=q]"},
		{"a field with a hint only", `<textarea placeholder="Query" />`, `<textarea placeholder="Query"></textarea>`, "no_name textarea"},
		{"a choice", `<select className="big wide"><option>One</option></select>`, `<select class="big wide"><option>One</select>`, "no_name select.big"},
		{"a click", `<div onClick={go}>Go</div>`, `<div onclick="go()">Go</div>`, "no_keyboard div"},
		{"a click with a role", `<span role="button" onClick={go}>Go</span>`, `<span role="button" @click="go">Go</span>`, "no_keyboard span"},
		{"a link to nowhere", `<a onClick={go}>Go</a>`, `<a onclick="go()">Go</a>`, "no_keyboard a"},
		{"two words", `<p>Save the file</p>`, `<p>Save the file</p>`, "untranslated Save the file"},
		{"two words of another alphabet", `<p>Открыть файл</p>`, `<p>Открыть файл</p>`, "untranslated Открыть файл"},
		{"words in an attribute", `<input aria-label="Name of the file" />`, `<input aria-label="Name of the file">`, "untranslated Name of the file"},

		{"an icon and a label", `<button aria-label="Delete"><TrashIcon /></button>`, `<button aria-label="Delete"><svg/></button>`, ""},
		{"a title", `<button title={t("x")}><TrashIcon /></button>`, `<button :title="t('x')"><svg/></button>`, ""},
		{"a title inside the picture", `<button><svg><title>Delete</title></svg></button>`, `<button><svg><title>Delete</title></svg></button>`, ""},
		{"a picture with words", `<button><img alt="Delete" /></button>`, `<button><img alt="Delete"></button>`, ""},
		{"text", `<button><b>Go</b></button>`, `<button><b>Go</b></button>`, ""},
		{"a value", `<button>{label}</button>`, `<button>{{ label }}</button>`, ""},
		{"a label around", `<label>Name <input /></label>`, `<label>Name <input></label>`, ""},
		{"a label elsewhere", `<label htmlFor="n">Name</label><input id="n" />`, `<label for="n">Name</label><input id="n">`, ""},
		{"fields nobody fills", `<input type="hidden" /><input type="submit" />`, `<input type="hidden"><input type="submit">`, ""},
		{"a hidden one", `<div aria-hidden="true"><button /></div>`, `<div aria-hidden="true"><button></button></div>`, ""},
		{"all three", `<div role="button" tabIndex={0} onClick={go} onKeyDown={go}>Go</div>`, `<div role="button" tabindex="0" onclick="go()" onkeydown="go()">Go</div>`, ""},
		{"what has a keyboard", `<button onClick={go}>Go</button><a href="#" onClick={go}>Go</a><label onClick={go}>Go</label>`, `<button onclick="go()">Go</button><a href="#" onclick="go()">Go</a><summary onclick="go()">Go</summary>`, ""},
		{"a button inside", `<div onClick={go}><button>Go</button></div>`, `<div onclick="go()"><button>Go</button></div>`, ""},
		{"only stops it", `<div onClick={(e) => e.stopPropagation()}>Go</div>`, `<div onclick="event.stopPropagation()">Go</div>`, ""},
		{"behind a window", `<div className="modal-backdrop" onClick={close} />`, `<div class="modal-backdrop" onclick="close()"></div>`, ""},
		{"a list that has the keys", `<ul onKeyDown={k}><li role="option" onClick={go}>Go</li></ul>`, `<ul onkeydown="k()"><li role="option" onclick="go()">Go</li></ul>`, ""},
		{"a name", `<h1>Orchestra Studio</h1>`, `<h1>Orchestra Studio</h1>`, ""},
		{"one word", `<p>Save</p><p>v1.2 — 3 %</p>`, `<p>Save</p><p>v1.2 — 3 %</p>`, ""},
		{"code", `<code>go test it now</code><pre>a b c dd ee</pre>`, `<code>go test it now</code><script>var aa bb</script>`, ""},
		{"translated elsewhere", `<Trans>Save the file</Trans>`, `<p data-i18n="save">Save the file</p>`, ""},
		{"nobody shall translate it", `<p translate="no">Save the file</p>`, `<p translate="no">Save the file</p>`, ""},
		{"a note", `{/* <button /> save the file */}`, `<!-- <button></button> save the file -->`, ""},
	} {
		for path, src := range map[string]string{"a.tsx": jsx(c.jsx), "a.jsx": jsx(c.jsx), "a.html": "<html>\n  " + c.html + "</html>"} {
			got := Markup(t.Context(), path, []byte(src), true)
			if kinds(got) != c.want {
				t.Errorf("%s, %s: %q, want %q", c.name, path, kinds(got), c.want)
			}
			for _, s := range got {
				if s.Line != 2 || s.File != path {
					t.Errorf("%s: %+v", c.name, s)
				}
			}
			if got := Markup(t.Context(), path, []byte(src), false); strings.Contains(kinds(got), Untranslated) {
				t.Errorf("%s: without words: %q", c.name, kinds(got))
			}
		}
	}
	got := Markup(t.Context(), "a.html", []byte("<div onclick='x()' role=button>Go</div>"), false)
	if len(got) != 1 || got[0].Facts["missing"] != "tabindex, keys" {
		t.Errorf("%+v", got)
	}
}

func TestMarkup_OnlyJSX(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"all handed on", jsx(`<button {...props}><TrashIcon /></button><div {...props} onClick={go} />`), ""},
		{"a part that may have words", jsx(`<button><Label /></button>`), ""},
		{"an icon by where it is from", "import { X, Plus as Add } from 'lucide-react'\n" + jsx(`<button><X /></button><button><Add /></button>`), "no_name button; no_name button"},
		{"one or the other icon", jsx(`<button>{open ? <UpIcon /> : <DownIcon />}</button>`), "no_name button"},
		{"an icon or a word", jsx(`<button>{open ? <UpIcon /> : "Open"}</button>`), ""},
		{"an icon at times", jsx(`<button>{busy && <Spinner />}</button>`), "no_name button"},
		{"many", jsx(`<ul>{all.map((x) => <li onClick={go}>{x}</li>)}</ul>`), "no_keyboard li"},
		{"a field of a part with a label", jsx(`<Field label="Name"><input /></Field>`), ""},
		{"an id that is counted", jsx(`<input id={id} />`), ""},
		{"an id with its label", jsx(`<Label htmlFor={id}>Name</Label><input id={id} />`), ""},
		{"parts are not looked at", jsx(`<Card onClick={go} /><Button />`), ""},
		{"a title like the label", jsx(`<a href="x" title="Fold the menu" aria-label="Fold the menu" />`), "untranslated Fold the menu"},
		{"text in brackets", jsx(`<p>{"Save the file"}</p>`), "untranslated Save the file"},
		{"no markup", "const a = 1 < 2 && 3 > 2\n", ""},
		{"empty", "", ""},
	} {
		for _, path := range []string{"a.tsx", "a.js"} {
			if got := kinds(Markup(t.Context(), path, []byte(c.src), true)); got != c.want {
				t.Errorf("%s, %s: %q, want %q", c.name, path, got, c.want)
			}
		}
	}
	if got := Markup(t.Context(), "a.ts", []byte("let a = <T>b"), true); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestMarkup_OnlyHTML(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a template in a tag", `<button {{if .X}}aria-label="a"{{end}}></button><button {{with .Y}}{{.}}{{end}}></button>`, ""},
		{"translated by a script", `<button data-i18n-aria-label="x"></button>`, ""},
		{"text a program puts there", `<button><%= label %></button><button v-text="label"></button>`, ""},
		{"tags that are not closed", `<ul><li onclick="go()">Go<li>Two</ul><button></button>`, "no_keyboard li; no_name button"},
		{"quotes", `<button data-x="a > b" title='x'></button><input value=a/>`, "no_name input"},
		{"large letters", `<BUTTON></BUTTON>`, "no_name button"},
		{"what is written as text", `<textarea aria-label=a><button></button></textarea>`, ""},
		{"a hidden click", `<div @click.stop>Go</div>`, ""},
	} {
		if got := kinds(Markup(t.Context(), "a.html", []byte(c.src), true)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	vue := "<script>\nlet a = '<button></button>'\n</script>\n<template>\n  <button @click=\"go\"><i/></button>\n</template>\n<style>.a{}</style>"
	if got := Markup(t.Context(), "a.vue", []byte(vue), true); len(got) != 1 || got[0].Line != 5 {
		t.Errorf("%+v", got)
	}
}

func TestMarkup_CutFileIsSaid(t *testing.T) {
	for path, all := range map[string][]string{
		"a.html": {"<p>a</p><button", "<p>a</p><!-- <button>", "<script>", strings.Repeat(" ", mostBytes+1)},
		"a.tsx":  {"export const X = () => <button><p>", "export const X = () => (<div><button>", strings.Repeat(" ", mostBytes+1)},
	} {
		for _, src := range all {
			got := Markup(t.Context(), path, []byte(src), true)
			if len(got) != 1 || got[0].Kind != Unread || got[0].Facts["why"] == "" {
				t.Errorf("%s %.50q: %+v", path, src, got)
			}
		}
	}
	// What was read whole in a script with a mistake is still told.
	if got := kinds(Markup(t.Context(), "a.tsx", []byte("const a = (<button></button>)\nconst b = = 1\n"), true)); got != "unread ; no_name button" {
		t.Errorf("%q", got)
	}
	// It ends where the button may still get its text.
	if got := Markup(t.Context(), "a.html", []byte("<div><button>"), true); strings.Contains(kinds(got), NoName) {
		t.Errorf("%+v", got)
	}
}

// Whoever has a safer way to parse puts it in place of this one.
func TestMarkup_ParserCanBeReplaced(t *testing.T) {
	was := Parse
	defer func() { Parse = was }()
	calls := 0
	Parse = func(context.Context, *sitter.Language, []byte) (*sitter.Tree, error) {
		calls++
		return nil, errors.New("too deep")
	}
	for _, path := range []string{"a.tsx", "a.jsx", "a.js"} {
		if got := Markup(t.Context(), path, []byte("<p/>"), true); len(got) != 1 || got[0].Kind != Unread || strings.Contains(got[0].Facts["why"], "too deep") {
			t.Errorf("%+v", got)
		}
	}
	got := Dictionaries(t.Context(), filesOf("i18n/en.ts", "export default {a: 'x'}", "i18n/de.ts", "export default {}"))
	if calls != 5 || len(got) != 2 || got[0].Kind != Unread {
		t.Errorf("%d calls, %+v", calls, got)
	}
	Markup(t.Context(), "a.html", []byte("<p>"), true)
	Styles(t.Context(), filesOf("a.css", "a{}"))
	if calls != 5 {
		t.Error("pages and styles are read without it")
	}
}

func TestMarkup_WorkGrowsWithTheFile(t *testing.T) {
	for name, one := range map[string]string{
		"open tags": "<div>", "closed tags": "</div>", "both": "<a></b>", "templates": "{{", "programs": "<%", "notes": "<!--", "attributes": "<a b=",
		"quotes": "<a b=\"", "scripts": "<script>", "labels": "<label><input id=a></label>", "clicks": "<div onclick=a>", "implied": "<li><p>", "signs": "<", "settings": "---\na: b\n--\n", "tags in tags": "<a {{",
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, small := readHTML(strings.Repeat(one, 1000))
			_, large := readHTML(strings.Repeat(one, 8000))
			if small == 0 || large > 12*small+100 {
				t.Errorf("%d, then %d", small, large)
			}
			Markup(t.Context(), "a.html", []byte(strings.Repeat(one, 100000)), true)
			Styles(t.Context(), filesOf("a.html", strings.Repeat(one, 100000)))
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
	for name, src := range map[string]string{
		"elements":   jsx(strings.Repeat("<div onClick={a}><button/></div>", 20000)),
		"attributes": jsx("<div " + strings.Repeat("a={b} ", 100000) + "/>"),
		"children":   jsx(strings.Repeat("{a && <b/>}", 50000)),
		"choices":    jsx("<button>{" + strings.Repeat("a ? b : ", 2000) + "c}</button>"),
	} {
		start := time.Now()
		Markup(t.Context(), "a.tsx", []byte(src), true)
		if took := time.Since(start); took > 15*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

func FuzzMarkup(f *testing.F) {
	f.Add("0     \x00\x00\x00d       \xff") // a run ended with it once; why is not known
	f.Add("<div onClick={a} {...b}><button aria-label='x'>{c ? <I/> : `d`}</button>text of it</div>")
	f.Add("<!doctype html><li a=b c='d'>{{ x }}<li><%= y %><script>z</script></li></ul><!-- ")
	f.Fuzz(func(t *testing.T, s string) {
		for _, path := range []string{"a.html", "a.tsx"} {
			if path == "a.tsx" && strings.Count(s, "(")+strings.Count(s, "<")+strings.Count(s, "{")+strings.Count(s, "[") > 200 {
				continue // how deep a script may be is not up to this package
			}
			if a, b := kinds(Markup(t.Context(), path, []byte(s), true)), kinds(Markup(t.Context(), path, []byte(s), true)); a != b {
				t.Errorf("%q, then %q", a, b)
			}
		}
	})
}
