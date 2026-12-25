package projectdoc

import (
	"slices"
	"strings"
	"testing"
)

func sameCommands(a, b Commands) bool {
	return slices.EqualFunc(a, b, func(x, y Command) bool {
		return x.Kind == y.Kind && slices.Equal(x.Lines, y.Lines)
	})
}

func TestParseCommands_OnlyBackticksAreCommands(t *testing.T) {
	cs := ParseCommands("- Тесты: смотри README\n- Проверка: `go vet ./...` перед каждым коммитом\n- Прод:\nПросто `ls`", FileName)
	c, ok := cs.Of(CommandTest)
	if !ok || len(c.Lines) != 0 || c.Text != "смотри README" || c.Source != SourceDocument || c.From != FileName {
		t.Errorf("tests: %+v", c)
	}
	if c, _ := cs.Of(CommandCheck); !slices.Equal(c.Lines, []string{"go vet ./..."}) || c.Text != "`go vet ./...` перед каждым коммитом" {
		t.Errorf("check: %+v", c)
	}
	if _, ok := cs.Of(CommandProd); ok || len(cs) != 2 {
		t.Errorf("a row with nothing after the colon is not written: %+v", cs)
	}
	if cs := ParseCommands("```\nTests: `rm x`\n```", FileName); len(cs) != 0 {
		t.Errorf("a sample in a code block became a command: %+v", cs)
	}
}

func TestParseCommands_SeveralSpansKeepTheirOrder(t *testing.T) {
	cs := ParseCommands("Tests: `b`, then `a` and ``echo `x` ``\r\ntests: `later`", FileName)
	c, _ := cs.Of(CommandTest)
	if len(cs) != 1 || !slices.Equal(c.Lines, []string{"b", "a", "echo `x`"}) {
		t.Errorf("%+v", cs)
	}
}

func TestParseCommands_BothLanguages(t *testing.T) {
	want := Commands{
		{Kind: CommandDev, Lines: []string{"d"}}, {Kind: CommandTest, Lines: []string{"t"}},
		{Kind: CommandCheck, Lines: []string{"c"}}, {Kind: CommandDemo, Lines: []string{"m"}},
		{Kind: CommandProd, Lines: []string{"p"}},
	}
	for _, text := range []string{
		"* ПРОД: `p`\n* Разработка : `d`\n* тесты: `t`\n* Проверка: `c`\n* Демо: `m`",
		"1. dev: `d`\n2. TESTS: `t`\n+ Check: `c`\nDemo: `m`\n  - Prod: `p`",
	} {
		if got := ParseCommands(text, FileName); !sameCommands(got, want) {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestCommandKey_ChangesWithAnyEdit(t *testing.T) {
	base := Command{Kind: CommandTest, Lines: []string{"go test", "./..."}}
	for _, other := range []Command{
		{Kind: CommandCheck, Lines: base.Lines},
		{Kind: CommandTest, Lines: []string{"go test ./..."}},
		{Kind: CommandTest, Lines: []string{"./...", "go test"}},
		{Kind: CommandTest, Lines: []string{"go test", "./... "}},
		{Kind: CommandTest, Lines: []string{"go test"}},
		{Kind: CommandTest},
	} {
		if other.Key() == base.Key() {
			t.Errorf("%+v has the key of %+v", other, base)
		}
	}
	if (Command{Lines: []string{"sh a\xff.sh"}}).Key() == (Command{Lines: []string{"sh a\xfe.sh"}}).Key() {
		t.Error("two broken letters have one key")
	}
	same := base
	same.Text, same.Source, same.From = "other words", SourceManifest, "go.mod"
	if same.Key() != base.Key() {
		t.Error("the key speaks of more than the command")
	}
}

func TestRenderCommands_ReadsBack(t *testing.T) {
	cs := Commands{
		{Kind: CommandDev, Lines: []string{"npm run dev"}, Source: SourceManifest},
		{Kind: CommandTest, Lines: []string{"go test ./...", "echo `date`"}, Source: SourceManifest},
		{Kind: CommandProd, Text: "ask first", Source: SourceDocument},
	}
	for _, lang := range []string{"ru", "en"} {
		text := RenderCommands(cs, lang)
		if got := ParseCommands(text, FileName); !sameCommands(got, cs) || got[2].Text != "ask first" {
			t.Errorf("%s: %q reads as %+v", lang, text, got)
		}
	}
	if got, want := RenderCommands(cs[:1], "ru"), "- Разработка: `npm run dev`"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestParseCommands_ReadsTheLinesUnderARow(t *testing.T) {
	for text, want := range map[string]Commands{
		"- Tests:\n  - `a`\n\n  - `b`, then `c`\n- Check: `d`": {
			{Kind: CommandTest, Lines: []string{"a", "b", "c"}}, {Kind: CommandCheck, Lines: []string{"d"}}},
		"Tests:\n\t`a`":              {{Kind: CommandTest, Lines: []string{"a"}}},
		"- Tests:\n  see the README": {{Kind: CommandTest}},
		"- Tests:\n  ```sh\n  echo `x`\n  Check: `y`\n  ```\n- Prod: `p`": {
			{Kind: CommandTest}, {Kind: CommandProd, Lines: []string{"p"}}},
		"- Tests:\n    ```sh\n    echo `x`\n    Check: `y`\n    ```": {{Kind: CommandTest}},
		"- Tests:\n- Check:\n\n`x`":                                  nil,
		"- Demo:\n  - Prod: `p`\n    or `q`":                         {{Kind: CommandProd, Lines: []string{"p"}}},
		"- Demo:\n  - Prod: `p`\n  - `m`": {
			{Kind: CommandDemo, Lines: []string{"m"}}, {Kind: CommandProd, Lines: []string{"p"}}},
		"- Tests:\n- Tests: `a`\n- Tests:\n  - `b`": {{Kind: CommandTest, Lines: []string{"a"}}},
	} {
		got := ParseCommands(text, FileName)
		if !sameCommands(got, want) {
			t.Errorf("%q: %+v", text, got)
		}
		for _, c := range got {
			if strings.ContainsAny(c.Text, "\n") || strings.Contains(c.Text, "echo") {
				t.Errorf("%q: text is %q", text, c.Text)
			}
		}
	}
}

func TestParseCommands_NamesMayBeBoldOrItalic(t *testing.T) {
	for _, row := range []string{"- **Check:** `c`", "* __Check__: `c`", "*Check*: `c`", "- **_Check:_** `c`", "**Check:**\n  `c`"} {
		cs := ParseCommands(row, FileName)
		if c, _ := cs.Of(CommandCheck); !slices.Equal(c.Lines, []string{"c"}) || c.Text != "`c`" {
			t.Errorf("%q: %+v", row, cs)
		}
	}
	if cs := ParseCommands("- **Check:**", FileName); len(cs) != 0 {
		t.Errorf("an empty row is written: %+v", cs)
	}
}

func TestParseCommands_ReadsTheListAfterAPlainRow(t *testing.T) {
	tests := func(lines ...string) Commands { return Commands{{Kind: CommandTest, Lines: lines}} }
	for text, want := range map[string]Commands{
		"Tests:\n- `a`\n- `b`, then `c`":                   tests("a", "b", "c"),
		"**Tests:**\n\n1. `a`\n   and `b`\n\n2. `c`":       tests("a", "b", "c"),
		"Tests:\n- by hand":                                tests(),
		"Tests:\n- `a`\ntext `x`\n- `y`":                   tests("a"),
		"Tests:\n- `a`\n- Check: `c`\n- `x`":               {{Kind: CommandTest, Lines: []string{"a"}}, {Kind: CommandCheck, Lines: []string{"c"}}},
		"Tests:\n- Check: `c`\n- `x`":                      {{Kind: CommandCheck, Lines: []string{"c"}}},
		"Tests:\nCheck:\n- `c`":                            {{Kind: CommandCheck, Lines: []string{"c"}}},
		"Tests:\n\n\n- `x`":                                nil,
		"Tests:\ntext\n- `x`":                              tests(),
		"- Tests:\n- `x`":                                  nil,
		"Tests: ask\n- `x`":                                tests(),
		"Tests:\n- ```sh\n  echo `x`\n  ```\n- `a`":        tests("a"),
		"- Tests:\n    - ```sh\n      echo `x`\n      ```": tests(),
	} {
		if got := ParseCommands(text, FileName); !sameCommands(got, want) {
			t.Errorf("%q: %+v", text, got)
		}
	}
	root := project(t, map[string]string{"go.mod": goMod, FileName: "## Commands\n\nTests:\n\n- `make special`\n"})
	got, err := ResolveCommands(root)
	if c, _ := got.Of(CommandTest); err != nil || !slices.Equal(c.Lines, []string{"make special"}) {
		t.Errorf("the build file's command wins: %+v, %v", c, err)
	}
}

func TestParseCommands_ReadsABlockOrTextAfterAPlainRow(t *testing.T) {
	tests := func(lines ...string) Commands { return Commands{{Kind: CommandTest, Lines: lines}} }
	check := Command{Kind: CommandCheck, Lines: []string{"c"}}
	for text, want := range map[string]Commands{
		"Tests:\n```sh\nmake special\n```":                      tests(),
		"Tests:\n\n~~~\nCheck: `y`\n\n\n  `z`\n~~~\nCheck: `c`": {{Kind: CommandTest}, check},
		"Tests:\n```\nx\n```\nthen `y`":                         tests(),
		"Tests:\n```\nx\n```\n    `y`":                          tests(),
		"Tests:\n```\nx\n```\n```\n`y`\n```":                    tests(),
		"Tests:\nrun `a`,\nthen `b`\n\nand `x`":                 tests("a", "b"),
		"Tests:\n\nrun `a`\nCheck: `c`\n`x`":                    {{Kind: CommandTest, Lines: []string{"a"}}, check},
		"Tests:\nsee the README":                                tests(),
		"Tests:\n\n\nrun `x`":                                   nil,
		"Tests:\n\n\n```\nx\n```":                               nil,
		"Tests:\n### `x`":                                       nil,
		"- Tests:\nrun `x`":                                     nil,
		"- Tests:\n```\nx\n```":                                 nil,
	} {
		if got := ParseCommands(text, FileName); !sameCommands(got, want) {
			t.Errorf("%q: %+v", text, got)
		}
	}
	for _, under := range []string{"```sh\nmake special\n```", "make special, by hand"} {
		root := project(t, map[string]string{"go.mod": goMod, FileName: "## Commands\n\nTests:\n" + under + "\n"})
		got, err := ResolveCommands(root)
		if c, _ := got.Of(CommandTest); err != nil || c.Source != SourceDocument || len(c.Lines) != 0 {
			t.Errorf("%q: the build file's command wins: %+v, %v", under, c, err)
		}
	}
}

// What a row read from several lines shows as its text gives, on one line, the
// same commands and no others.
func TestRenderCommands_ASampleDoesNotBecomeACommand(t *testing.T) {
	for _, text := range []string{
		"- Tests:\n  ```\n  Prod: `rm x`\n  ```\n  - `ok`",
		"- Tests:\n  ```\n  Prod: `rm x`\n  ```\n  by hand",
		"Tests:\n```\nProd: `rm x`\n```",
		"Tests:\nthe key ` and\nthe key ` rm x ` too",
	} {
		cs := ParseCommands(text, FileName)
		if len(cs) != 1 {
			t.Fatalf("%q: %+v", text, cs)
		}
		for _, lang := range []string{"en", "ru"} {
			rendered := RenderCommands(cs, lang)
			again := ParseCommands(rendered, FileName)
			if c, _ := again.Of(CommandTest); len(again) > 1 || !slices.Equal(c.Lines, cs[0].Lines) || strings.Contains(cs[0].Text, "Prod") {
				t.Errorf("%q: text %q, rendered %q, read as %+v", text, cs[0].Text, rendered, again)
			}
		}
	}
}
