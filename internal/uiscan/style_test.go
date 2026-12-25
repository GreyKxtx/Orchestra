package uiscan

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func filesOf(pairs ...string) map[string][]byte {
	files := map[string][]byte{}
	for i := 0; i < len(pairs); i += 2 {
		files[pairs[i]] = []byte(pairs[i+1])
	}
	return files
}

// brief is what the spots say, without what belongs to one kind only.
func brief(spots []Spot) string {
	var out []string
	for _, s := range spots {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s:%d %s %s", s.File, s.Line, s.Kind, s.Subject)))
	}
	return strings.Join(out, "\n")
}

func TestStyles_Contrast(t *testing.T) {
	for _, c := range []struct {
		name, css, want string
	}{
		{"gray on white", ".a { color: #999; background: #fff }", "a.css:1 low_contrast .a"},
		{"names", ".a {\n  background: white;\n  color: silver;\n}", "a.css:3 low_contrast .a"},
		{"other ways to write it", ".a { color: rgb(153 153 153); background-color: hsl(0, 0%, 100%) !important }", "a.css:1 low_contrast .a"},
		{"oklch", ".a { color: oklch(0.7 0 0); background: oklch(100% 0 0) }", "a.css:1 low_contrast .a"},
		{"variables", ":root { --fg: #aaa; --bg: var(--paper); --paper: 255 255 255 }\n.a { color: var(--fg); background: rgb(var(--bg)) }", "a.css:2 low_contrast .a"},
		{"what stands in for a variable", ".a { color: var(--nowhere, #aaa); background: #fff }", "a.css:1 low_contrast .a"},
		{"inside others", "@layer x { @media (min-width: 1px) { .a { .b & { color: #aaa; background: #fff no-repeat } } } }", "a.css:1 low_contrast .b .a"},
		{"large and too faint", "h1 { color: #aaa; background: #fff; font-size: 40px }", "a.css:1 low_contrast h1"},
		{"a variable of the rule", ".a { --c: #aaa; color: var(--c); background: #fff }", "a.css:1 low_contrast .a"},

		{"black on white", ".a { color: #000; background: #fff }", ""},
		{"large", ".a { color: #888; background: #fff; font-size: 2rem }", ""},
		{"bold and rather large", ".a { color: #888; background: #fff; font: 700 14pt/1.2 serif }", ""},
		{"nobody knows how large", ".a { color: #888; background: #fff; font-size: 2em }", ""},
		{"a heading", "h2 { color: #888; background: #fff }", ""},
		{"the ground is of another rule", ".a { color: #999 }\n.b { background: #fff }", ""},
		{"it can be seen through", ".a { color: #9999; background: #fff }\n.b { color: #999; background: rgb(255 255 255 / 50%) }\n.c { color: transparent; background: #fff }", ""},
		{"seen through as a whole", ".a { color: #999; background: #fff; opacity: .5 }", ""},
		{"a picture", ".a { color: #999; background: #fff url(\"x;}.png\") }\n.b { color: #999; background: linear-gradient(#fff, #000) }\n.c { color: #999; background: #fff; background-image: url(x) }", ""},
		{"a variable nobody sets", ".a { color: var(--x); background: #fff }", ""},
		{"a variable that differs by place", ":root { --fg: #aaa }\n.card { --fg: #000 }\n.a { color: var(--fg); background: #fff }", ""},
		{"set again later", ".a { color: #999; background: #fff }\n.a { color: #000 }", ""},
		{"switched off", "button:disabled { color: #999; background: #fff }\n.b[aria-disabled=true] { color: #999; background: #fff }", ""},
		{"on paper", "@media print { .a { color: #999; background: #fff } }", ""},
		{"in a note", "/* .a { color: #999; background: #fff } */", ""},
		{"a text", ".a::before { content: \"} .b { color: #999; background: #fff }\" }", ""},
		{"no text at all", ".dot { color: #0a0; background: #0a0 }", ""},
		{"empty", "", ""},
	} {
		if got := brief(Styles(t.Context(), filesOf("a.css", c.css))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	got := Styles(t.Context(), filesOf("a.css", ".a { color: #999; background: #fff }"))
	want := []Spot{{Kind: LowContrast, File: "a.css", Subject: ".a", Line: 1, Facts: map[string]string{"color": "#999999", "background": "#ffffff", "ratio": "2.84", "need": "4.5"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestStyles_BothThemes(t *testing.T) {
	const use = "\n.a { color: var(--fg); background: var(--bg) }"
	for _, c := range []struct{ name, css, themes string }{
		{"the other one is faint", ":root { --fg: #000; --bg: #fff }\n[data-theme=\"dark\"] { --fg: #333; --bg: #111 }", "dark"},
		{"half of it is set again", ":root { --fg: #000; --bg: #fff }\nhtml.dark { --bg: #111 }", "dark"},
		{"the system asks", ":root { --fg: #000; --bg: #fff }\n@media (prefers-color-scheme: dark) { :root:not([data-theme=light]) { --bg: #111 } }", "dark"},
		{"the first one is faint", ":root { --fg: #aaa; --bg: #fff }\nbody.theme-dark { --bg: #111 }", ""},
		{"both", ":root { --fg: #888; --bg: #999 }\n.dark { --bg: #777 }", "+dark"},
		{"both alike", ":root { --fg: #aaa; --bg: #fff }\n.dark { --other: #111 }", "+dark"},
	} {
		var got []string
		for _, s := range Styles(t.Context(), filesOf("a.css", c.css+use)) {
			if s.Kind != LowContrast || s.Subject != ".a" {
				t.Errorf("%s: %+v", c.name, s)
			}
			got = append(got, s.Facts["theme"])
		}
		want := []string{c.themes}
		switch c.name {
		case "both":
			want = []string{"", "dark"}
		case "both alike":
			want = []string{""}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}
	// A theme that sets the rule itself.
	got := Styles(t.Context(), filesOf("a.css", ".a { color: #aaa; background: #fff }\n.dark .a { color: #000 }\n.dark .b { color: #aaa; background: #fff }"))
	if len(got) != 2 || got[0].Facts["theme"] != "" || got[1].Facts["theme"] != "dark" || got[1].Subject != ".dark .b" {
		t.Errorf("%+v", got)
	}
}

func TestStyles_ManyFiles(t *testing.T) {
	// The value is in another file, and the page has its styles inside.
	got := brief(Styles(t.Context(), filesOf("t/tokens.css", ":root { --fg: #aaa }", "b.html", "<p>\n<style>\n.a { color: var(--fg); background: #fff }\n</style>", "x.js", ".a { color: #aaa; background: #fff }")))
	if got != "b.html:3 low_contrast .a" {
		t.Errorf("%q", got)
	}
	// Two pages, each with its own.
	two := filesOf("one/a.css", ":root { --fg: #aaa }\n.a { color: var(--fg); background: #fff }", "two/a.css", ":root { --fg: #000 }\n.b { color: var(--fg); background: #fff }", "c.css", ".c { color: var(--fg); background: #fff }")
	if got := brief(Styles(t.Context(), two)); got != "one/a.css:2 low_contrast .a" {
		t.Errorf("%q", got)
	}
	// One file twice.
	copies := filesOf("src/a.css", ".a { color: #aaa; background: #fff }", "dist/a.css", ".a { color: #aaa; background: #fff }")
	if got := Styles(t.Context(), copies); len(got) != 2 || got[0].File != "dist/a.css" {
		t.Errorf("%+v", got)
	}
}

func TestStyles_VariableCycleEnds(t *testing.T) {
	for _, css := range []string{
		":root { --a: var(--b); --b: var(--a) }\n.a { color: var(--a); background: #fff }",
		":root { --a: var(--a, var(--a)) }\n.a { color: var(--a); background: #fff }",
		":root { --a0: 1 1 1; --a1: var(--a0) var(--a0); --a2: var(--a1) var(--a1); --a3: var(--a2) var(--a2); --a4: var(--a3) var(--a3); --a5: var(--a4) var(--a4); --a6: var(--a5) var(--a5); --a7: var(--a6) var(--a6); --a8: var(--a7) var(--a7); --a9: var(--a8) var(--a8) }\n.a { color: rgb(var(--a9)); background: #fff }",
	} {
		if got := Styles(t.Context(), filesOf("a.css", css)); len(got) != 0 {
			t.Errorf("%+v", got)
		}
	}
}

func TestStyles_CutFileIsSaid(t *testing.T) {
	for _, css := range []string{".a { color: #999; background: #fff", ".b {} /* .a {", "@media x { .a { color: red }", ".a { content: \"", strings.Repeat(" ", mostBytes+1)} {
		got := Styles(t.Context(), filesOf("a.css", css))
		if len(got) != 1 || got[0].Kind != Unread || got[0].Facts["why"] == "" || got[0].File != "a.css" {
			t.Errorf("%.40q: %+v", css, got)
		}
	}
	// What stands before the cut is still looked at.
	if got := Styles(t.Context(), filesOf("a.css", ".a { color: #999; background: #fff }\n.b {")); len(got) != 2 {
		t.Errorf("%+v", got)
	}
}

// TestStyles_WorkGrowsWithTheFiles counts what is looked at, not the time.
func TestStyles_WorkGrowsWithTheFiles(t *testing.T) {
	for name, shape := range map[string]func(n int) string{
		"rules":         func(n int) string { return strings.Repeat(".a { color: #999; background: #fff }\n", n) },
		"nested":        func(n int) string { return strings.Repeat(".a { ", n) + strings.Repeat("}", n) },
		"selectors":     func(n int) string { return strings.Repeat(".a, ", n) + ".b { color: #999; background: #fff }" },
		"open brackets": func(n int) string { return strings.Repeat("a((((", n) },
		"open notes":    func(n int) string { return strings.Repeat("a/*", n) },
		"open var":      func(n int) string { return ".a { background: #fff; color: " + strings.Repeat("var(", n) + " }" },
		"one long value": func(n int) string {
			return ":root { --a: " + strings.Repeat("1 ", n) + "}\n" + strings.Repeat(".a { color: var(--a); background: #fff }\n", n)
		},
		"themes": func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, "[data-theme=t%d] { --a: #%06d }\n.c%d { color: var(--a); background: #fff }\n", i, i, i)
			}
			return b.String()
		},
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, small := styles(t.Context(), filesOf("a.css", shape(1000)))
			_, large := styles(t.Context(), filesOf("a.css", shape(8000)))
			if small == 0 || large > 12*small {
				t.Errorf("%d, then %d", small, large)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

func FuzzStyles(f *testing.F) {
	f.Add(":root{--a:#fff}.dark{--a:rgb(1 2 3/.5)}@media (prefers-color-scheme:dark){.a{color:var(--a,red);background:url(x) #000;font:700 1rem/2 x}}")
	f.Add(".a{&:hover{color:hsl(1deg 2% 3%);background:oklch(1 0 0)}}/*")
	f.Fuzz(func(t *testing.T, s string) {
		a, b := Styles(t.Context(), filesOf("a.css", s, "b.html", "<style>"+s)), Styles(t.Context(), filesOf("a.css", s, "b.html", "<style>"+s))
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%v, then %v", a, b)
		}
	})
}
