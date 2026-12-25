package projectdoc

import (
	"slices"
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
