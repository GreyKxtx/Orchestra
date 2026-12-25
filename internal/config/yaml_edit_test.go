package config

import (
	"strings"
	"testing"
)

func at(names ...string) []yamlStep {
	var p []yamlStep
	for _, n := range names {
		if name, ok := strings.CutPrefix(n, "#"); ok {
			p = append(p, yamlStep{name, "name"})
		} else {
			p = append(p, yamlStep{key: n})
		}
	}
	return p
}

func agent(name string) map[string]any { return map[string]any{"name": name} }

func TestEditYAML_ExactText(t *testing.T) {
	theme := yamlChange{path: at("ui", "theme"), value: "x"}
	for name, tc := range map[string]struct {
		text string
		ch   yamlChange
		want string
	}{
		// A block scalar at the end keeps its value when something follows it.
		"open literal, a key":     {"a:\n  b: |\n    hi", theme, "a:\n  b: |-\n    hi\nui:\n  theme: x"},
		"open folded, a key":      {"b: > # c\n  hi", theme, "b: >- # c\n  hi\nui:\n  theme: x"},
		"open keep, a key":        {"b: |+\n  hi", theme, "b: |-\n  hi\nui:\n  theme: x"},
		"open indented, a key":    {"b: |2\n    hi", theme, "b: |2-\n    hi\nui:\n    theme: x"},
		"open literal, an entry":  {"agents:\n  - name: a\n    system_prompt: |\n      hi", yamlChange{path: at("agents", "#b"), value: agent("b")}, "agents:\n  - name: a\n    system_prompt: |-\n      hi\n  - name: b"},
		"open literal, elsewhere": {"c: 1\nb: |\n  hi", yamlChange{path: at("c"), value: 2}, "c: 2\nb: |\n  hi"},
		"kept blank lines":        {"b: |+\n  hi\n\n\n", theme, "b: |+\n  hi\n\n\nui:\n  theme: x\n"},
		"kept, then a key":        {"b: |+\n  hi\n\n\nc: 1\n", yamlChange{path: at("c"), del: true}, "b: |+\n  hi\n\n\n"},
		"a literal comes last":    {"a: 0\nb: 1", yamlChange{path: at("c"), value: "l\nm\n"}, "a: 0\nb: 1\nc: |\n  l\n  m\n"},
		"a literal becomes last":  {"b: |\n  hi\nc: 1", yamlChange{path: at("c"), del: true}, "b: |\n  hi\n"},

		// Brackets are edited where they stand, their comments with them.
		"map, a value":        {"llm: { # c2\n  model: m, # why m\n  x: 1 }\n", yamlChange{path: at("llm", "model"), value: "o"}, "llm: { # c2\n  model: o, # why m\n  x: 1 }\n"},
		"map, a new key":      {"llm: { # c2\n  model: m # why m\n}\n", yamlChange{path: at("llm", "x"), value: 1}, "llm: { # c2\n  model: m, # why m\n  x: 1\n}\n"},
		"map, on one line":    {"llm: {model:  m,x: 1 } # c\n", yamlChange{path: at("llm", "z"), value: "a, b"}, "llm: {model:  m,x: 1, z: 'a, b' } # c\n"},
		"map, a key goes":     {"llm: {model:  m, x: 1, y: 2}\n", yamlChange{path: at("llm", "x"), del: true}, "llm: {model:  m, y: 2}\n"},
		"map, the last goes":  {"llm: {model:  m, x: 1}\n", yamlChange{path: at("llm", "x"), del: true}, "llm: {model:  m}\n"},
		"list, one more":      {"exclude_dirs: [a, b # why b\n]\n", yamlChange{path: at("exclude_dirs"), value: []any{"a", "b", "c"}}, "exclude_dirs: [a, b, # why b\n  c\n]\n"},
		"list, one goes":      {"exclude_dirs: [\n  a, # why a\n  b, # why b\n  c # why c\n]\n", yamlChange{path: at("exclude_dirs"), value: []any{"a", "c"}}, "exclude_dirs: [\n  a, # why a\n  c # why c\n]\n"},
		"list, in the middle": {"exclude_dirs: [a, c]\n", yamlChange{path: at("exclude_dirs"), value: []any{"a", "b", "c"}}, "exclude_dirs: [a, b, c]\n"},
		"entries":             {"agents: [ # c8\n  {name: a, base: ask},\n  {name: b} # c15\n]\n", yamlChange{path: at("agents", "#a", "base"), value: "explore"}, "agents: [ # c8\n  {name: a, base: explore},\n  {name: b} # c15\n]\n"},
		"a root in brackets":  {"{ # r1\n  a: 1, # r2\n  agents: [{name: a}, # r3\n    {name: b}] # r4\n} # r5\n", yamlChange{path: at("agents", "#a"), del: true}, "{ # r1\n  a: 1, # r2\n  agents: [\n    {name: b}] # r4\n} # r5\n"},

		// Lists of values, by the lines that change.
		"block list, middle": {"d:\n  - a # why a\n  - c # why c\n", yamlChange{path: at("d"), value: []any{"a", "b", "c"}}, "d:\n  - a # why a\n  - b\n  - c # why c\n"},
		"rules": {"r:\n  # first\n  - {tool: a} # why a\n  - tool: b # why b\n    path: x # why x\n", yamlChange{path: at("r"), value: []any{map[string]any{"tool": "a"}, map[string]any{"tool": "b", "path": "z"}}},
			"r:\n  # first\n  - {tool: a} # why a\n  - tool: b # why b\n    path: z # why x\n"},

		"a comment after |":   {"a: | # why\n  one\nb: 1\n", yamlChange{path: at("a"), value: "two"}, "a: two # why\nb: 1\n"},
		"a list is emptied":   {"d: [ # of d\n  a, # why a\n  b]\n# next\ne: 1\n", yamlChange{path: at("d"), value: []any{}}, "d: []\n# next\ne: 1\n"},
		"the only entry goes": {"d: 1\nagents: [ # c\n  {name: a}\n]\n", yamlChange{path: at("agents", "#a"), del: true}, "d: 1\nagents: [ # c\n]\n"},

		// Not equal to itself, and no reason to refuse.
		"not a number": {"mine: .nan\n", theme, "mine: .nan\nui:\n  theme: x\n"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, eol := range []string{"\n", "\r\n"} {
				got, err := editYAML([]byte(strings.ReplaceAll(tc.text, "\n", eol)), []yamlChange{tc.ch})
				if want := strings.ReplaceAll(tc.want, "\n", eol); err != nil || string(got) != want {
					t.Fatalf("%v\ngot:\n%s\nwant:\n%s", err, got, want)
				}
			}
		})
	}
}

// A refusal says where and why.
func TestEditYAML_SaysWhatIsInTheWay(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		ch   yamlChange
		want []string
	}{
		"anchor":  {"a: &x\n  k: 1\nb: *x\n", yamlChange{path: at("a", "k"), value: 2}, []string{"a.k", "line 1", "anchor &x"}},
		"alias":   {"a: &x\n  k: 1\nb: {c: *x}\n", yamlChange{path: at("b", "c", "k"), value: 2}, []string{"b.c.k", "line 3", "alias *x"}},
		"tag":     {"z: 1\na: !!str 1\n", yamlChange{path: at("a"), value: "2"}, []string{"a:", "line 2", "tag !!str"}},
		"comment": {"z: 1\na:\n  - 1 # why\n  - 2\n", yamlChange{path: at("a"), value: []any{2, 1}}, []string{"a:", "line 3", "comment"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := editYAML([]byte(tc.text), []yamlChange{tc.ch})
			if err == nil {
				t.Fatalf("written:\n%s", got)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q does not say %q", err, w)
				}
			}
		})
	}
}
