package memory

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// longInstructions is far over every budget; only its first and last lines
// tell which end of it survived.
func longInstructions() string {
	return "НАЧАЛО\n" + strings.Repeat("Правило проекта, которое надо соблюдать. ", 270) + "\nКОНЕЦ"
}

// injected is the part of the block the byte limit is about: what sits between
// the project_memory tags.
func injected(t *testing.T, block string) string {
	t.Helper()
	_, after, opened := strings.Cut(block, "<project_memory>\n")
	content, _, closed := strings.Cut(after, "\n</project_memory>")
	if !opened || !closed {
		t.Fatalf("no project_memory block: %q", block)
	}
	return content
}

func TestInject_KeepsTheStartOfTheInstructions(t *testing.T) {
	setHome(t, t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), longInstructions())

	content := strings.TrimSuffix(NewStore(root, "", DefaultConfig()).Inject(4096).ProjectDoc, "\n</project>")

	if !strings.Contains(content, "НАЧАЛО") || strings.Contains(content, "КОНЕЦ") {
		t.Fatalf("the instructions must keep their start: %q ... %q", content[:60], content[len(content)-60:])
	}
	if !utf8.ValidString(content) {
		t.Fatal("the cut split a letter")
	}
	if !strings.HasSuffix(content, "\n… ORCHESTRA.md") {
		t.Fatalf("no mark at the end: %q", content[len(content)-60:])
	}
}

func TestInject_NotesKeepTheirTail(t *testing.T) {
	setHome(t, t.TempDir())
	root := t.TempDir()
	filler := strings.Repeat("x", 8000)
	writeFile(t, filepath.Join(root, ".orchestra", "memory", "sessions", "s1.md"),
		"SESSION-OLD\n"+filler+"\nSESSION-NEW")
	writeFile(t, filepath.Join(root, ".orchestra", "memory", "agent.md"),
		"\n---\n*2026-01-01T00:00:00Z*\n\nAGENT-OLD "+filler+
			"\n---\n*2026-02-01T00:00:00Z*\n\nAGENT-NEW\n")

	store := NewStore(root, "s1", DefaultConfig())
	content := injected(t, store.FormatInject(4096))
	byPath := store.Read("", ".orchestra/memory/agent.md", 1024).Content

	if !strings.Contains(content, "SESSION-NEW") || strings.Contains(content, "SESSION-OLD") {
		t.Errorf("session notes must keep their end: %q", content)
	}
	if !strings.Contains(content, "AGENT-NEW") {
		t.Errorf("the newest agent note is gone: %q", content)
	}
	if !strings.Contains(byPath, "AGENT-NEW") || strings.Contains(byPath, "AGENT-OLD") {
		t.Errorf("agent.md read by path must keep its end: %q", byPath)
	}
}

func TestInject_FullLayersStillStartAtTheStart(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	root := t.TempDir()
	// ASCII notes: their tail cut counts bytes, not letters.
	notes := strings.Repeat("note ", 4000)
	writeUserOrchestra(t, home, "USERSTART\n"+longInstructions())
	writeFile(t, filepath.Join(home, ".orchestra", "memory.md"), notes)
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), longInstructions())
	writeFile(t, filepath.Join(root, ".orchestra", "memory", "sessions", "s1.md"), notes)
	writeFile(t, filepath.Join(root, ".orchestra", "memory", "agent.md"),
		"\n---\n*2026-01-01T00:00:00Z*\n\n"+notes)
	writeFile(t, filepath.Join(root, ".orchestra", "memory", "other.md"), notes)

	cfg := DefaultConfig()
	cfg.Mode = ModeEager
	store := NewStore(root, "s1", cfg)
	block := store.FormatInject(4096)
	content := injected(t, block)

	if !strings.HasPrefix(content, "[user instructions; where the project's differ, follow the project's]\nUSERSTART") || !strings.Contains(block, "<project>\nНАЧАЛО") {
		t.Errorf("the start of the instructions is gone: %q", content[:200])
	}
	if len(content) > 4096 {
		t.Errorf("block is %d bytes, limit 4096", len(content))
	}

	lazy := store.LazyOrchestra(root)
	if !strings.HasPrefix(lazy, "НАЧАЛО") || strings.Contains(lazy, "КОНЕЦ") || !utf8.ValidString(lazy) {
		t.Errorf("fs.read reminder must keep the start: %q", lazy[:60])
	}
	if len(lazy) > cfg.LazyBytes() {
		t.Errorf("reminder is %d bytes, limit %d", len(lazy), cfg.LazyBytes())
	}
}

// memory_read cuts the same files, and has to say that it did.
func TestRead_InstructionsKeepTheirStartAndReportTheCut(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	root := t.TempDir()
	writeUserOrchestra(t, home, longInstructions())
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), longInstructions())
	store := NewStore(root, "", DefaultConfig())

	// Several limits, so that one of them falls inside a two-byte letter.
	for limit := 1000; limit < 1004; limit++ {
		for _, res := range []ReadResult{
			store.Read("orchestra", "", limit),
			store.Read("orchestra-user", "", limit),
			store.Read("", "ORCHESTRA.md", limit),
		} {
			if !strings.HasPrefix(res.Content, "НАЧАЛО") || !utf8.ValidString(res.Content) || len(res.Content) > limit {
				t.Errorf("limit %d, layer %s: %d bytes, %q", limit, res.Layer, len(res.Content), res.Content)
			}
			if !res.Truncated {
				t.Errorf("limit %d, layer %s: a cut file reported whole", limit, res.Layer)
			}
		}
	}
	if store.Read("orchestra", "", 1<<20).Truncated {
		t.Error("a whole file reported cut")
	}
}
