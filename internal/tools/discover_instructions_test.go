package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

func TestDiscoverInstructions_LabelsActualFallbackFile(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg", "auth")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// No ORCHESTRA.md in this package — only AGENTS.md, which LazyOrchestra
	// now falls back to. The label handed to the model must name the file
	// that actually supplied the text, not a file that doesn't exist.
	if err := os.WriteFile(filepath.Join(sub, "AGENTS.md"), []byte("AUTH PACKAGE RULES"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := testMemoryRunner(t, dir)
	got := r.discoverInstructions(context.Background(), sub)

	if !strings.Contains(got, "AUTH PACKAGE RULES") {
		t.Fatalf("missing fallback content: %q", got)
	}
	if !strings.Contains(got, "pkg/auth/AGENTS.md") {
		t.Errorf("label must name the actual file (AGENTS.md), got: %q", got)
	}
	if strings.Contains(got, "pkg/auth/ORCHESTRA.md") {
		t.Errorf("label must not claim a file that does not exist: %q", got)
	}
}

// A package directory without a file of its own must not be credited with
// the root's: LazyOrchestraFile walks up, and so does discoverInstructions,
// so the root text arrived twice — once labelled "internal/api/ORCHESTRA.md",
// a file that never existed (site-sandbox run 2, 2026-09-18).
func TestDiscoverInstructions_NestedDirWithoutFileDoesNotRepeatTheRoot(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "internal", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ORCHESTRA.md"), []byte("ROOT RULES"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := testMemoryRunner(t, dir)
	got := r.discoverInstructions(context.Background(), sub)

	if strings.Count(got, "ROOT RULES") != 1 {
		t.Fatalf("root text must appear exactly once, got:\n%s", got)
	}
	if strings.Contains(got, "internal/api/ORCHESTRA.md") {
		t.Fatalf("a nested directory without a file must not be labelled as having one:\n%s", got)
	}
	if !strings.Contains(got, "Instructions from ORCHESTRA.md:") {
		t.Fatalf("the root file keeps its own label:\n%s", got)
	}
}

// Every agent of a run gets a directory's rules once — not only the first
// agent of the process to read there (audit §3.4).
func TestDiscoverInstructions_EachAgentGetsTheRulesOnce(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg", "auth")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "ORCHESTRA.md"), []byte("AUTH PACKAGE RULES"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := testMemoryRunner(t, dir)
	lead := llm.WithTrace(context.Background(), llm.Trace{RunID: "r1"})
	worker := llm.WithTrace(context.Background(), llm.Trace{RunID: "r1", TaskID: "task_1", Depth: 1})
	nextTurn := llm.WithTrace(context.Background(), llm.Trace{RunID: "r2"})

	if !strings.Contains(r.discoverInstructions(lead, sub), "AUTH PACKAGE RULES") {
		t.Fatal("the first agent gets the rules")
	}
	if got := r.discoverInstructions(lead, sub); got != "" {
		t.Fatalf("the same agent gets them once: %q", got)
	}
	if !strings.Contains(r.discoverInstructions(worker, sub), "AUTH PACKAGE RULES") {
		t.Fatal("a worker of the same run gets them too")
	}
	if !strings.Contains(r.discoverInstructions(nextTurn, sub), "AUTH PACKAGE RULES") {
		t.Fatal("the next turn gets them again")
	}
}

// A run's memo goes with the run: its launch closing drops what its agents
// were given, and a run under the same id later — none exists, but a memo
// that never shrank held every run the core ever served.
func TestDiscoverInstructions_ARunsMemoGoesWithTheRun(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg", "auth")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "ORCHESTRA.md"), []byte("AUTH PACKAGE RULES"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := testMemoryRunner(t, dir)
	lead := llm.WithTrace(context.Background(), llm.Trace{RunID: "r1"})
	worker := llm.WithTrace(context.Background(), llm.Trace{RunID: "r1", TaskID: "task_1", Depth: 1})
	other := llm.WithTrace(context.Background(), llm.Trace{RunID: "r10"})
	for _, ctx := range []context.Context{lead, worker, other} {
		if !strings.Contains(r.discoverInstructions(ctx, sub), "AUTH PACKAGE RULES") {
			t.Fatal("the first time, the rules")
		}
	}
	r.ForgetInstructionsOf("r1")
	if len(r.seenInstructionDirs.sets) != 1 || len(r.seenInstructionDirs.order) != 1 {
		t.Fatalf("r1's two agents are forgotten, r10 kept: %v", r.seenInstructionDirs.order)
	}
	if got := r.discoverInstructions(other, sub); got != "" {
		t.Fatalf("another run's memo is untouched: %q", got)
	}
	if !strings.Contains(r.discoverInstructions(lead, sub), "AUTH PACKAGE RULES") {
		t.Fatal("a forgotten run starts with the rules again")
	}
}

func TestInstructionSeen_IsBounded(t *testing.T) {
	var s instructionSeen
	for i := 0; i < maxInstructionAgents+10; i++ {
		s.firstTime(fmt.Sprintf("r/%d", i), "/x")
	}
	if len(s.sets) != maxInstructionAgents || len(s.order) != maxInstructionAgents {
		t.Fatalf("kept %d sets, want %d", len(s.sets), maxInstructionAgents)
	}
}

// A linked folder's file is not read, and the root's text must not be handed
// out under its name.
func TestDiscoverInstructions_FolderLinkedOutOfTheProject(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ORCHESTRA.md"), []byte("ROOT RULES"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "ORCHESTRA.md"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", sub, outside).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, sub); err != nil {
		t.Skip(err)
	}

	r := testMemoryRunner(t, dir)
	got := r.discoverInstructions(context.Background(), sub)

	if strings.Contains(got, "SECRET") || strings.Contains(got, "sub/ORCHESTRA.md") || strings.Count(got, "ROOT RULES") != 1 {
		t.Fatalf("got:\n%s", got)
	}
}

// The document in the agent's request is not given with a read; one agent
// having it says nothing of another, in whatever layer that one works.
func TestDiscoverInstructions_TheDocumentGivenAtTheStart(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(dir, "ORCHESTRA.md"):       "ROOT RULES",
		filepath.Join(dir, "ORCHESTRA.local.md"): "LOCAL RULES",
		filepath.Join(sub, "ORCHESTRA.md"):       "PKG RULES",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := testMemoryRunner(t, dir)
	lead := llm.WithTrace(context.Background(), llm.Trace{RunID: "r1"})
	worker := WithLayer(llm.WithTrace(context.Background(), llm.Trace{RunID: "r1", TaskID: "task_1"}), r.ForkLayer(lead))
	r.ProjectDocGiven(lead)
	r.LocalInstructionsGiven(lead)

	if got := r.discoverInstructions(lead, sub); got != "Instructions from pkg/ORCHESTRA.md:\nPKG RULES" {
		t.Errorf("the lead gets %q", got)
	}
	want := "Instructions from pkg/ORCHESTRA.md:\nPKG RULES\n\n---\n\nInstructions from ORCHESTRA.md:\nROOT RULES\n\n---\n\nInstructions from ORCHESTRA.local.md:\nLOCAL RULES"
	if got := r.discoverInstructions(worker, sub); got != want {
		t.Errorf("the worker gets %q", got)
	}
	r.ForgetInstructionsOf("r1")
	if got := r.discoverInstructions(lead, sub); got != want {
		t.Errorf("a forgotten run gets %q", got)
	}
}

// A folder whose own file is empty is not credited with the root's.
func TestDiscoverInstructions_AnEmptyFolderFile(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(dir, "ORCHESTRA.md"): "ROOT RULES",
		filepath.Join(sub, "ORCHESTRA.md"): "<!-- orchestra:project-doc v1 -->\n\n## About\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := testMemoryRunner(t, dir)
	if got := r.discoverInstructions(context.Background(), sub); got != "Instructions from ORCHESTRA.md:\nROOT RULES" {
		t.Errorf("got %q", got)
	}
}
