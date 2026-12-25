package projectdoc

import (
	"strings"
	"testing"
)

func TestNew_FillsStackAndCommands(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod})
	d := New(root, "ru")
	want := Marker + "\n\n## Что это\n\n## Стек\n\n- Go 1.26.0\n\n## Архитектура\n\n" +
		"## Команды\n\n- Тесты: `go test ./...`\n- Проверка: `go vet ./...`\n\n## Правила кода\n\n## Решения\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got\n%s", got)
	}
	if string(Parse(d.Bytes()).Bytes()) != want || !d.Adopted() {
		t.Error("does not read back")
	}
}

func TestNew_EmptyFolderHasSixEmptyTopics(t *testing.T) {
	for lang, first := range map[string]string{"ru": "## Что это", "en": "## About", "fr": "## About"} {
		d := New(t.TempDir(), lang)
		if !d.Adopted() || !d.Empty() || !strings.Contains(string(d.Bytes()), first) {
			t.Errorf("%s: %s", lang, d.Bytes())
		}
		for _, topic := range Topics {
			if !d.Has(topic.ID) {
				t.Errorf("%s: no %s", lang, topic.ID)
			}
		}
	}
}
