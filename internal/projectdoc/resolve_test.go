package projectdoc

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResolveCommands_DocumentWinsPerKind(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod, "Makefile": "deploy:\n",
		FileName: Marker + "\n\n## Команды\n\n- Прод: спроси меня\n- Тесты: `make all-tests`\n",
	})
	got, err := ResolveCommands(root)
	if err != nil {
		t.Fatal(err)
	}
	want := Commands{
		{CommandTest, []string{"make all-tests"}, "`make all-tests`", SourceDocument, FileName},
		{CommandCheck, []string{"go vet ./..."}, "", SourceManifest, "go.mod"},
		{CommandProd, nil, "спроси меня", SourceDocument, FileName},
	}
	if !slices.EqualFunc(got, want, func(a, b Command) bool {
		return a.Kind == b.Kind && slices.Equal(a.Lines, b.Lines) && a.Text == b.Text && a.Source == b.Source && a.From == b.From
	}) {
		t.Errorf("got %+v", got)
	}
}

func TestResolveCommands_NothingFound(t *testing.T) {
	if got, err := ResolveCommands(t.TempDir()); err != nil || len(got) != 0 {
		t.Errorf("%v, %v", got, err)
	}
}

func TestResolveCommands_ReadsAnyKnownHeading(t *testing.T) {
	root := project(t, map[string]string{FileName: "# Mine\n\n## commands\n\nCheck: `make lint`\n"})
	got, err := ResolveCommands(root)
	if c, ok := got.Of(CommandCheck); err != nil || !ok || !slices.Equal(c.Lines, []string{"make lint"}) {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestResolveCommands_ADocumentThatCannotBeReadIsAnError(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod})
	if err := os.Mkdir(filepath.Join(root, FileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveCommands(root); err == nil {
		t.Errorf("fell back to %+v", got)
	}
}

func TestResolveCommands_LinesUnderARowBeatTheBuildFile(t *testing.T) {
	for under, want := range map[string][]string{"- `make special`": {"make special"}, "ask me": nil} {
		root := project(t, map[string]string{"go.mod": goMod, FileName: "## Commands\n\n- Tests:\n  " + under + "\n- Check:\n"})
		got, err := ResolveCommands(root)
		if err != nil {
			t.Fatal(err)
		}
		if c, _ := got.Of(CommandTest); c.Source != SourceDocument || !slices.Equal(c.Lines, want) {
			t.Errorf("%q: %+v", under, c)
		}
		if c, _ := got.Of(CommandCheck); c.Source != SourceManifest {
			t.Errorf("a row with nothing under it is written: %+v", c)
		}
	}
}
