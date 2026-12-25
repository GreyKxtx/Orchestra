package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

func TestEnsureOrchestraMD_CreatesTheSixTopics(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.26.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	action, _, err := ensureOrchestraMD(dir, false)
	if err != nil || action != "created" {
		t.Fatalf("%q, %v", action, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ORCHESTRA.md"))
	if err != nil {
		t.Fatal(err)
	}
	d := projectdoc.Parse(data)
	if !d.Adopted() || d.Lang() != "en" || d.Rest() != "" {
		t.Errorf("not a new document in English:\n%s", data)
	}
	for _, topic := range projectdoc.Topics {
		if !d.Has(topic.ID) {
			t.Errorf("no %s", topic.ID)
		}
	}
	if d.Text(projectdoc.TopicStack) != "- Go 1.26.0" || !strings.Contains(d.Text(projectdoc.TopicCommands), "`go test ./...`") {
		t.Errorf("the build file was not read:\n%s", data)
	}
	// Its own file is there the next time, and nothing is said about it.
	if action, found, err := ensureOrchestraMD(dir, false); err != nil || action != "exists" || found != "" {
		t.Errorf("the second time: %q, %q, %v", action, found, err)
	}
}

// Whatever the project has for instructions comes out byte for byte, and beside
// another agent's file no ORCHESTRA.md appears.
func TestInitProject_InstructionsStayAsTheyAre(t *testing.T) {
	template, err := os.ReadFile("../projectdoc/old/template-1.md")
	if err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string]map[string]string{
		"CLAUDE.md":              {"CLAUDE.md": "# Theirs\r\n\r\nBe kind. \r\n"},
		"AGENTS.md":              {"AGENTS.md": "agents, no line end"},
		"cursor rules":           {".cursorrules": "rules\n"},
		"personal rules only":    {"ORCHESTRA.local.md": "mine\n"},
		"written by hand":        {"ORCHESTRA.md": "## Stack\n\nmine\n", "CLAUDE.md": "x"},
		"blank":                  {"ORCHESTRA.md": "\n", "CLAUDE.md": "x"},
		"the old template":       {"ORCHESTRA.md": string(template)},
		"a document made before": {"ORCHESTRA.md": projectdoc.Marker + "\n\n## Что это\n\nПроект\n"},
	} {
		root := t.TempDir()
		files["go.mod"] = "module example.com/x\n"
		for f, text := range files {
			if err := os.WriteFile(filepath.Join(root, f), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// The second run takes the other branch: the config is there.
		for range 2 {
			if err := initProject(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		for f, text := range files {
			if got, err := os.ReadFile(filepath.Join(root, f)); err != nil || string(got) != text {
				t.Errorf("%s: %s is now %q, %v", name, f, got, err)
			}
		}
		if _, had := files["ORCHESTRA.md"]; !had {
			if _, err := os.Stat(filepath.Join(root, "ORCHESTRA.md")); err == nil {
				t.Errorf("%s: ORCHESTRA.md was made beside it", name)
			}
		}
	}
}

func TestEnsureOrchestraMD_LeavesTheOldTemplate(t *testing.T) {
	template, err := os.ReadFile("../projectdoc/old/template-2.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(template), "{{LANGUAGES}}", " go, java", 1)
	dir := t.TempDir()
	path := filepath.Join(dir, "ORCHESTRA.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dryRun := range []bool{true, false} {
		action, _, err := ensureOrchestraMD(dir, dryRun)
		if err != nil || action != "old-template" {
			t.Errorf("dryRun=%v: %q, %v", dryRun, action, err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != text {
		t.Errorf("the file changed: %v\n%s", err, got)
	}
	said := orchestraMDReport("old-template", "")
	if !strings.Contains(said, "Document") || strings.Count(said, "\n") != 1 {
		t.Errorf("one line that says where to replace it: %q", said)
	}
	for _, action := range []string{"exists", "created", "outside", "would-create"} {
		if strings.Contains(orchestraMDReport(action, ""), "template") {
			t.Errorf("%s speaks of the template", action)
		}
	}
}

func TestEnsureOrchestraMD_DoesNotOverwriteExisting(t *testing.T) {
	dir := t.TempDir()
	custom := "# My own rules\ndo not touch\n"
	if err := os.WriteFile(filepath.Join(dir, "ORCHESTRA.md"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	action, foundFallback, err := ensureOrchestraMD(dir, false)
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

	action, foundFallback, err := ensureOrchestraMD(dir, false)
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
	action, _, err := ensureOrchestraMD(dir, true)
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
		if action, _, err := ensureOrchestraMD(root, dryRun); err == nil {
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
		if action, _, err := ensureOrchestraMD(root, dryRun); err != nil || action != "outside" {
			t.Errorf("dryRun=%v: %q, %v", dryRun, action, err)
		}
	}
	if got, _ := os.ReadFile(target); string(got) != "mine" {
		t.Errorf("the file outside was changed: %q", got)
	}
}

// Where nothing was found init does not say it was, and does not say there are
// no build files: there may be one it does not read.
func TestEnsureOrchestraMD_AnEmptyFolderIsNotSaidToHaveAStack(t *testing.T) {
	for name, tc := range map[string]struct {
		files     map[string]string
		says, not string
	}{
		"empty":    {nil, "no stack or commands were found in the build files Orchestra reads", "there are no"},
		"not read": {map[string]string{"pom.xml": "<project/>\n"}, "no stack or commands were found in the build files Orchestra reads", "there are no"},
		"go":       {map[string]string{"go.mod": "module example.com/x\n\ngo 1.22\n"}, "with the stack and the commands found in the build files", "no stack"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, text := range tc.files {
				if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			action, found, err := ensureOrchestraMD(root, false)
			if err != nil {
				t.Fatal(err)
			}
			if said := orchestraMDReport(action, found); !strings.Contains(said, "Created ORCHESTRA.md") || !strings.Contains(said, tc.says) || strings.Contains(said, tc.not) {
				t.Errorf("said %q", said)
			}
		})
	}
}
