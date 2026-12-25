package memory

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A small window gets half the memory, the same choice of what matters, and is
// told that this is not all of it.
func TestInjectShort(t *testing.T) {
	dir := t.TempDir()
	setHome(t, t.TempDir())
	var rules, notes, session strings.Builder
	for i := range 300 {
		fmt.Fprintf(&rules, "- rule %03d of the project\n", i)
		fmt.Fprintf(&notes, "\n---\n*2026-01-01T00:00:00Z* [project]\n\nfact %03d\n", i)
		fmt.Fprintf(&session, "\n---\nstep %03d\n", i)
	}
	notes.WriteString("\n---\n*2020-01-01T00:00:00Z* [feedback]\n\nask before a push\n")
	writeFile(t, filepath.Join(dir, "ORCHESTRA.md"), rules.String())
	writeFile(t, filepath.Join(dir, ".orchestra", "memory", "agent.md"), notes.String())
	writeFile(t, filepath.Join(dir, ".orchestra", "memory", "sessions", "s.md"), session.String())
	cfg := DefaultConfig()
	s := NewStore(dir, "s", cfg)

	inside := func(in Injected) string {
		text, _, _ := strings.Cut(strings.TrimPrefix(in.Block, "<project_memory>\n"), "\n</project_memory>")
		return text
	}
	full, short := inside(s.Inject(0)), inside(s.InjectShort(0))
	if len(short) > cfg.InjectBytes()/2 || len(short) < cfg.InjectBytes()*4/10 {
		t.Errorf("%d bytes, want close to half of %d", len(short), cfg.InjectBytes())
	}
	for _, want := range []string{"rule 000", "step 299", "ask before a push"} {
		if !strings.Contains(full, want) || !strings.Contains(short, want) {
			t.Errorf("%q: in the full memory %v, in the short one %v", want, strings.Contains(full, want), strings.Contains(short, want))
		}
	}
	if !strings.HasSuffix(short, strings.TrimSpace(shortNote)) || strings.Contains(full, "small window") {
		t.Errorf("the short memory ends with %q", short[max(0, len(short)-120):])
	}

	// Nothing is left out: nothing is said of it.
	small := t.TempDir()
	writeFile(t, filepath.Join(small, "ORCHESTRA.md"), "PROJECT-RULES")
	s = NewStore(small, "s", cfg)
	if got, want := s.InjectShort(0).Block, s.Inject(0).Block; got != want || got == "" {
		t.Errorf("a memory that fits changed:\n%s\n%s", got, want)
	}
}

// Only the session's notes are too long: their cut has no mark of its own.
func TestInjectShort_SaysWhatTheSessionLost(t *testing.T) {
	dir := t.TempDir()
	setHome(t, t.TempDir())
	writeFile(t, filepath.Join(dir, ".orchestra", "memory", "sessions", "s.md"), strings.Repeat("\n---\na note of the session\n", 80))
	if got := NewStore(dir, "s", DefaultConfig()).InjectShort(0).Block; !strings.Contains(got, strings.TrimSpace(shortNote)) {
		t.Errorf("nothing says the session's notes were cut:\n%.200s", got)
	}
}
