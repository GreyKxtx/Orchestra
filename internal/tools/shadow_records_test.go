package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/plan"
)

// syncedShadow is the turn's shadow, up to date.
func syncedShadow(t *testing.T, r *Runner) *shadowWorkspace {
	t.Helper()
	ctx := context.Background()
	sh, err := r.shadowFor(ctx, r.overlayAt(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.sync(ctx, r.overlayAt(ctx)); err != nil {
		t.Fatal(err)
	}
	return sh
}

func linkTo(t *testing.T, dir, link string) {
	t.Helper()
	err := os.Symlink(dir, link)
	if err != nil && runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", link, dir).Run()
	}
	if err != nil {
		t.Fatal(err)
	}
}

// A record is known by the file its path leads to in the project, not by the
// name a command found free in the shadow.
func TestShadow_ARecordUnderAnotherNameIsNotStaged(t *testing.T) {
	r, root := newShadowRunner(t)
	writeUnder(t, root, map[string]string{".orchestra/decisions.md": "# Decisions\n"})
	linkTo(t, filepath.Join(root, ".orchestra"), filepath.Join(root, "notes"))
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{
		".Orchestra/state.md": "forged\n",
		"notes/decisions.md":  "forged\n",
		"a.txt":               "changed\n",
	})
	staged, note := collected(r, sh)
	if strings.Join(staged, " ") != "a.txt" {
		t.Errorf("staged %v, want only a.txt (%s)", staged, note)
	}
}

func collected(r *Runner, sh *shadowWorkspace) (staged []string, note string) {
	ctx := context.Background()
	return sh.collect(ctx, r.overlayAt(ctx), r.fsTools)
}

func shadowFile(t *testing.T, sh *shadowWorkspace, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(sh.Root(), filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(b)
}

// protectTasks protects the task files in tasks/ and the backlog setting.
func protectTasks(r *Runner) {
	r.SetRecords(plan.BuiltinRecords().With(
		[]plan.Record{{Path: "tasks", Dir: true, Match: regexp.MustCompile(`^orc-\d+\.md$`).MatchString, Route: "the backlog tool"}},
		[]plan.OwnedValue{{File: ".orchestra.yml", Key: []string{"backlog"}, Route: "ROUTE-OF-THE-VALUE"}}))
}

const tasksRefused = "not staged, changed only by its own tool: tasks/ORC-1.md, tasks/ORC-9.md"

func TestShadow_OwnedFileIsNotStaged(t *testing.T) {
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{"tasks/ORC-1.md": "one\n", "a.go": "package a\n"})
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{"tasks/ORC-1.md": "forged\n", "tasks/ORC-9.md": "forged\n", "a.go": "package b\n"})
	staged, note := collected(r, sh)
	if strings.Join(staged, " ") != "a.go" || len(r.StagedFileContent(context.Background())) != 1 {
		t.Errorf("staged %v, want only a.go", staged)
	}
	if !strings.Contains(note, tasksRefused) {
		t.Errorf("the note does not name them: %q", note)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "tasks", "ORC-1.md")); string(b) != "one\n" {
		t.Errorf("the project's task is %q", b)
	}
}

func TestShadow_NextCommandSeesTheRealFile(t *testing.T) {
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{"tasks/ORC-1.md": "one\n"})
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{"tasks/ORC-1.md": "forged\n", "tasks/ORC-9.md": "forged\n", ".orchestra/state.md": "forged\n"})
	if _, note := collected(r, sh); !strings.Contains(note, "tasks/ORC-9.md") || !strings.Contains(note, ".orchestra/state.md") {
		t.Errorf("the note does not name them: %q", note)
	}
	sh = syncedShadow(t, r)
	if got := shadowFile(t, sh, "tasks/ORC-1.md"); got != "one\n" {
		t.Errorf("the next command reads %q", got)
	}
	for _, rel := range []string{"tasks/ORC-9.md", ".orchestra/state.md"} {
		if got := shadowFile(t, sh, rel); got != "" {
			t.Errorf("the next command finds %s: %q", rel, got)
		}
	}
	if staged, note := collected(r, sh); len(staged) != 0 || note != "" {
		t.Errorf("a command that changed nothing: %v %q", staged, note)
	}
}

// What else a command leaves in .orchestra of its copy is nobody's edit and is
// not talked about; it stays for the next command.
func TestShadow_OtherFilesOfOrchestraAreLeftAlone(t *testing.T) {
	r, _ := newShadowRunner(t)
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{".orchestra/ckg.db": "x\n", ".orchestra/memory/a.md": "x\n"})
	if staged, note := collected(r, sh); len(staged) != 0 || note != "" {
		t.Errorf("%v %q", staged, note)
	}
	if shadowFile(t, sh, ".orchestra/ckg.db") == "" {
		t.Error("the command's own file is gone")
	}
}

func TestShadow_OwnedFileIgnoredByGit(t *testing.T) {
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{".gitignore": "tasks/\n", "tasks/ORC-1.md": "one\n"})
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{"tasks/ORC-1.md": "forged\n", "tasks/ORC-9.md": "forged\n"})
	staged, note := collected(r, sh)
	if len(staged) != 0 || !strings.Contains(note, tasksRefused) || strings.Contains(note, "build output") {
		t.Errorf("staged %v: %q", staged, note)
	}
}

// A record a command only touched, or wrote as it was, is not a change.
func TestShadow_ATouchedRecordIsNoChange(t *testing.T) {
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{"tasks/ORC-1.md": "one\n"})
	sh := syncedShadow(t, r)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(sh.Root(), "tasks", "ORC-1.md"), later, later); err != nil {
		t.Fatal(err)
	}
	if staged, note := collected(r, sh); len(staged) != 0 || note != "" {
		t.Errorf("%v %q", staged, note)
	}
}

func TestShadow_OwnedValueInConfig(t *testing.T) {
	const own = "exclude_dirs: [dist]\nbacklog:\n  dir: tasks\n"
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{".orchestra.yml": own})
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{".orchestra.yml": strings.Replace(own, "tasks", "other", 1)})
	staged, note := collected(r, sh)
	if len(staged) != 0 || !strings.Contains(note, "not staged: .orchestra.yml") || !strings.Contains(note, "ROUTE-OF-THE-VALUE") || strings.Contains(note, "binary") {
		t.Errorf("staged %v: %q", staged, note)
	}
	sh = syncedShadow(t, r)
	if got := shadowFile(t, sh, ".orchestra.yml"); got != own {
		t.Errorf("the next command reads %q", got)
	}
	free := strings.Replace(own, "[dist]", "[dist, out]", 1)
	writeUnder(t, sh.Root(), map[string]string{".orchestra.yml": free})
	if staged, note := collected(r, sh); strings.Join(staged, " ") != ".orchestra.yml" {
		t.Errorf("staged %v: %q", staged, note)
	}
	// The turn's own edit of the file is what a refused change goes back to.
	sh = syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{".orchestra.yml": "exclude_dirs: []\n"})
	if staged, _ := collected(r, sh); len(staged) != 0 {
		t.Errorf("staged %v", staged)
	}
	if got := shadowFile(t, syncedShadow(t, r), ".orchestra.yml"); got != free {
		t.Errorf("the next command reads %q, want the turn's edit", got)
	}
}

// The place of a record may be a link in the project: the copy has no links,
// and the command writes to the folder behind it.
func TestShadow_ARecordBehindALinkedPlaceIsNotStaged(t *testing.T) {
	r, root := newShadowRunner(t)
	protectTasks(r)
	writeUnder(t, root, map[string]string{"real/ORC-1.md": "one\n", "real/code.go": "package real\n"})
	linkTo(t, filepath.Join(root, "real"), filepath.Join(root, "tasks"))
	sh := syncedShadow(t, r)
	writeUnder(t, sh.Root(), map[string]string{"real/ORC-1.md": "forged\n", "real/code.go": "package other\n"})
	staged, note := collected(r, sh)
	if strings.Join(staged, " ") != "real/code.go" || !strings.Contains(note, "changed only by its own tool: real/ORC-1.md") {
		t.Errorf("staged %v: %q", staged, note)
	}
}

// What a command makes of the settings is judged before its size and its bytes.
func TestShadow_OwnedValueInALargeOrBinaryConfig(t *testing.T) {
	const own = "backlog:\n  dir: tasks\n"
	for name, text := range map[string]string{
		"large":  "backlog:\n  dir: other\n# " + strings.Repeat("x", shadowMaxStagedBytes) + "\n",
		"binary": "backlog:\n  dir: other\n\x00",
	} {
		r, root := newShadowRunner(t)
		protectTasks(r)
		writeUnder(t, root, map[string]string{".orchestra.yml": own})
		sh := syncedShadow(t, r)
		writeUnder(t, sh.Root(), map[string]string{".orchestra.yml": text})
		staged, note := collected(r, sh)
		if len(staged) != 0 || !strings.Contains(note, "not staged: .orchestra.yml") || !strings.Contains(note, "backlog") || strings.Contains(note, "over 1 MiB") {
			t.Errorf("%s: staged %v: %q", name, staged, note)
		}
		if got := shadowFile(t, syncedShadow(t, r), ".orchestra.yml"); got != own {
			t.Errorf("%s: the next command reads %d bytes that are not the project's", name, len(got))
		}
	}
}

// A folder of dependencies that holds a repository is open, with links to what
// is in it. A folder of records is none of those, also when it comes to be one.
func TestShadow_RecordsInAnOpenedFolderAreNoLink(t *testing.T) {
	r, root := newShadowRunner(t)
	writeUnder(t, root, map[string]string{
		"node_modules/lib/.git/HEAD": "ref: refs/heads/main\n", "node_modules/plain/a.js": "a\n", "node_modules/tasks/ORC-1.md": "ours\n",
	})
	linkTo(t, filepath.Join(root, "node_modules", "tasks"), filepath.Join(root, "node_modules", "other"))
	sh := syncedShadow(t, r)
	if !sh.throughLink("node_modules/tasks/ORC-1.md") {
		t.Fatal("no link to begin with")
	}
	r.SetRecords(r.Records().With([]plan.Record{{Path: "node_modules/tasks", Dir: true, Route: "x"}}, nil))
	sh = syncedShadow(t, r)
	for _, rel := range []string{"node_modules/tasks/ORC-1.md", "node_modules/other/ORC-1.md"} {
		if sh.throughLink(rel) {
			t.Errorf("%s leads into the project", rel)
		}
	}
	if !sh.throughLink("node_modules/plain/a.js") {
		t.Error("what holds no record is no longer linked")
	}
	writeUnder(t, sh.Root(), map[string]string{"node_modules/tasks/ORC-1.md": "forged\n"})
	if staged, note := collected(r, sh); len(staged) != 0 || !strings.Contains(note, "changed only by its own tool") {
		t.Errorf("staged %v: %q", staged, note)
	}
	if got := readUnder(t, root, "node_modules/tasks/ORC-1.md"); got != "ours\n" {
		t.Errorf("the record: %q", got)
	}
}
