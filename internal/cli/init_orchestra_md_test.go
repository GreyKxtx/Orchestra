package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureOrchestraMD_CreatesWithDetectedLanguages(t *testing.T) {
	dir := t.TempDir()
	action, _, err := ensureOrchestraMD(dir, false, []string{"go", "typescript"})
	if err != nil {
		t.Fatal(err)
	}
	if action != "created" {
		t.Fatalf("action = %q, want created", action)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ORCHESTRA.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "Language / runtime: go, typescript") {
		t.Errorf("missing detected languages:\n%s", content)
	}
	// The rest of the template (navigation strategy, memory guidance) must
	// survive the fill-in — this is not a from-scratch generation.
	if !strings.Contains(content, "memory_write") {
		t.Errorf("template must keep the Memory section:\n%s", content)
	}
}

func TestEnsureOrchestraMD_NoLanguagesLeavesLineBlank(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := ensureOrchestraMD(dir, false, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ORCHESTRA.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows checkouts of this repo carry CRLF (pre-existing, not something
	// tests should be sensitive to) — normalize before checking line content.
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.Contains(content, "{{LANGUAGES}}") {
		t.Errorf("placeholder leaked into output:\n%s", content)
	}
	if !strings.Contains(content, "Language / runtime:\n") {
		t.Errorf("empty detection must leave a blank field for the human to fill, got:\n%s", content)
	}
}

func TestEnsureOrchestraMD_DoesNotOverwriteExisting(t *testing.T) {
	dir := t.TempDir()
	custom := "# My own rules\ndo not touch\n"
	if err := os.WriteFile(filepath.Join(dir, "ORCHESTRA.md"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	action, foundFallback, err := ensureOrchestraMD(dir, false, []string{"go"})
	if err != nil {
		t.Fatal(err)
	}
	if action != "exists" || foundFallback != "" {
		t.Fatalf("action = %q/%q, want exists/\"\"", action, foundFallback)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ORCHESTRA.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != custom {
		t.Errorf("existing ORCHESTRA.md must never be overwritten, got:\n%s", data)
	}
}

func TestEnsureOrchestraMD_SkipsWhenAgentsMDAlreadyHasContent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# real instructions\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	action, foundFallback, err := ensureOrchestraMD(dir, false, []string{"go"})
	if err != nil {
		t.Fatal(err)
	}
	// ORCHESTRA.md wins the runtime fallback over AGENTS.md — writing an
	// empty stub here would shadow real instructions, not add to them.
	if action != "exists" || foundFallback != "AGENTS.md" {
		t.Fatalf("action = %q/%q, want exists/AGENTS.md", action, foundFallback)
	}
	if _, err := os.Stat(filepath.Join(dir, "ORCHESTRA.md")); !os.IsNotExist(err) {
		t.Fatal("must not create ORCHESTRA.md when AGENTS.md already has content")
	}
}

func TestEnsureOrchestraMD_DryRunDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	action, _, err := ensureOrchestraMD(dir, true, []string{"go"})
	if err != nil {
		t.Fatal(err)
	}
	if action != "would-create" {
		t.Fatalf("action = %q, want would-create", action)
	}
	if _, err := os.Stat(filepath.Join(dir, "ORCHESTRA.md")); !os.IsNotExist(err) {
		t.Fatal("dry-run must not write a file")
	}
}

func TestRunInit_CreatesOrchestraMDOnFreshProject(t *testing.T) {
	dir := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	if err := runInit(initCmd, nil); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ORCHESTRA.md")); err != nil {
		t.Fatalf("ORCHESTRA.md not created by orchestra init: %v", err)
	}
}

func TestRunInit_ReRunOnOlderProjectBackfillsOrchestraMD(t *testing.T) {
	dir := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// Simulate a project that ran `orchestra init` before ORCHESTRA.md
	// existed: config is there, the project file is not.
	if err := os.WriteFile(filepath.Join(dir, ".orchestra.yml"), []byte("llm:\n  api_base: http://localhost:1234/v1\n  model: m\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := runInit(initCmd, nil); err != nil {
		t.Fatalf("runInit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ORCHESTRA.md")); err != nil {
		t.Fatalf("re-running init on an older project must backfill ORCHESTRA.md: %v", err)
	}
}

// init must not create the file a dangling ORCHESTRA.md link points at.
func TestEnsureOrchestraMD_DoesNotWriteThroughADanglingLink(t *testing.T) {
	root, target := t.TempDir(), filepath.Join(t.TempDir(), "profile")
	if err := os.Symlink(target, filepath.Join(root, "ORCHESTRA.md")); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	for _, dryRun := range []bool{true, false} {
		if action, _, err := ensureOrchestraMD(root, dryRun, nil); err == nil {
			t.Errorf("dryRun=%v: %s", dryRun, action)
		}
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("a file appeared outside the project")
	}
}

// The model does not read a link that leads out, so init must not call it an
// instruction file that exists.
func TestEnsureOrchestraMD_SaysALinkOutOfTheProjectIsNotRead(t *testing.T) {
	root, target := t.TempDir(), filepath.Join(t.TempDir(), "rules.md")
	if err := os.WriteFile(target, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "ORCHESTRA.md")); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
	for _, dryRun := range []bool{true, false} {
		if action, _, err := ensureOrchestraMD(root, dryRun, nil); err != nil || action != "outside" {
			t.Errorf("dryRun=%v: %q, %v", dryRun, action, err)
		}
	}
	if got, _ := os.ReadFile(target); string(got) != "mine" {
		t.Errorf("the file outside was changed: %q", got)
	}
}
