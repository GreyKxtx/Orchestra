package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/decisions"
	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/playbooks"
	"github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/wsview"
)

// linkFile makes link a symlink to target; Windows wants rights for that.
func linkFile(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot make a file symlink here: %v", err)
	}
}

// linkedProject is a project and a folder beside it that it must not reach.
func linkedProject(t *testing.T) (root, outside string) {
	t.Helper()
	setHome(t, t.TempDir())
	return t.TempDir(), t.TempDir()
}

// linkMemoryDir links a directory of the project out of it.
func linkMemoryDir(t *testing.T, root, rel, target string) {
	t.Helper()
	link := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, target, link)
}

// everything is all the project's text that can reach the model from a store.
func everything(s *Store, root string) string {
	var b strings.Builder
	b.WriteString(s.FormatInject(1 << 16))
	for _, layer := range []string{"orchestra", "session", "repo", "lessons"} {
		b.WriteString(s.Read(layer, "", 1<<16).Content)
	}
	for _, e := range s.List() {
		b.WriteString(e.Path + " " + e.Preview + "\n")
	}
	for _, c := range collectSearchChunks(s, root) {
		b.WriteString(c.text)
	}
	b.WriteString(lessons.FormatInject(root, "engineering"))
	b.WriteString(lessons.FormatLeadInject(root))
	for _, h := range lessons.Search(root, "secret", 8) {
		b.WriteString(h.Snippet)
	}
	if e, ok := lessons.LastEntryOfKind(root, "engineering", lessons.KindPattern); ok {
		b.WriteString(e.Task)
	}
	return b.String()
}

func eagerStore(root string) *Store {
	cfg := DefaultConfig()
	cfg.Mode = ModeEager
	return NewStore(root, "s1", cfg)
}

const outsideLesson = "\n## 2026-01-01 00:00 · pattern · engineering\n- task: SECRET\n"

func TestProjectLinks_LinkedDirectoriesAreNotRead(t *testing.T) {
	t.Run("the memory directory", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "agent.md"), "\n---\n*2026-01-01T00:00:00Z*\n\nSECRET-agent\n")
		writeFile(t, filepath.Join(outside, "other.md"), "SECRET-other")
		writeFile(t, filepath.Join(outside, "sessions", "s1.md"), "SECRET-session")
		writeFile(t, filepath.Join(outside, "lessons", "engineering.md"), outsideLesson)
		linkMemoryDir(t, root, memoryRelDir, outside)
		if got := everything(eagerStore(root), root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("lessons", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "engineering.md"), outsideLesson)
		linkMemoryDir(t, root, lessons.RelDir, outside)
		if got := everything(eagerStore(root), root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("sessions", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "s1.md"), "SECRET-session")
		linkMemoryDir(t, root, memoryRelDir+"/sessions", outside)
		if got := everything(eagerStore(root), root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("a subfolder with its instructions", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "ROOT RULES")
		writeFile(t, filepath.Join(outside, "ORCHESTRA.md"), "SECRET")
		writeFile(t, filepath.Join(outside, "ORCHESTRA.local.md"), "SECRET-local")
		linkDir(t, outside, filepath.Join(root, "sub"))
		if got := eagerStore(root).LazyOrchestra(filepath.Join(root, "sub")); got != "ROOT RULES" {
			t.Errorf("got %q", got)
		}
	})
}

func TestProjectLinks_LinkedFiles(t *testing.T) {
	t.Run("an instruction file out of the project gives way to the next name", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "secret.md"), "SECRET")
		linkFile(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "ORCHESTRA.md"))
		store := eagerStore(root)
		if got := everything(store, root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
		writeFile(t, filepath.Join(root, "AGENTS.md"), "NEXT RULES")
		if got, name := FindProjectInstructions(root); got != "NEXT RULES" || name != "AGENTS.md" {
			t.Errorf("got %q from %q", got, name)
		}
	})
	t.Run("in a subfolder", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "secret.md"), "SECRET")
		linkFile(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "pkg", "ORCHESTRA.md"))
		if got := eagerStore(root).LazyOrchestra(filepath.Join(root, "pkg")); got != "" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("the local overlay", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "TEAM RULES")
		writeFile(t, filepath.Join(outside, "secret.md"), "SECRET")
		linkFile(t, filepath.Join(outside, "secret.md"), filepath.Join(root, localOrchestraFile))
		if got := eagerStore(root).sliceLayer(layerOrchestra, 4096); got != "TEAM RULES" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("memory files", func(t *testing.T) {
		root, outside := linkedProject(t)
		secret := filepath.Join(outside, "secret.md")
		writeFile(t, secret, outsideLesson)
		for _, rel := range []string{"agent.md", "other.md", "sessions/s1.md", "lessons/engineering.md"} {
			linkFile(t, secret, filepath.Join(root, filepath.FromSlash(memoryRelDir+"/"+rel)))
		}
		if got := everything(eagerStore(root), root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("a link inside the project is read", func(t *testing.T) {
		root, _ := linkedProject(t)
		writeFile(t, filepath.Join(root, "AGENTS.md"), "SHARED RULES")
		linkFile(t, filepath.Join(root, "AGENTS.md"), filepath.Join(root, "ORCHESTRA.md"))
		if got, name := FindProjectInstructions(root); got != "SHARED RULES" || name != "ORCHESTRA.md" {
			t.Errorf("got %q from %q", got, name)
		}
	})
	t.Run("the user's own linked file is read", func(t *testing.T) {
		root, outside := linkedProject(t)
		home := t.TempDir()
		setHome(t, home)
		writeFile(t, filepath.Join(outside, "dotfiles.md"), "MY RULES")
		linkFile(t, filepath.Join(outside, "dotfiles.md"), filepath.Join(home, ".orchestra", "ORCHESTRA.md"))
		if got := eagerStore(root).sliceLayer(layerUserOrchestra, 4096); got != "MY RULES" {
			t.Errorf("got %q", got)
		}
	})
}

// The user's folder may itself be a link: it is theirs.
func TestProjectLinks_TheUsersLinkedFolderIsRead(t *testing.T) {
	root, outside := linkedProject(t)
	home := t.TempDir()
	setHome(t, home)
	writeFile(t, filepath.Join(outside, "ORCHESTRA.md"), "MY RULES")
	linkDir(t, outside, filepath.Join(home, ".orchestra"))
	if got := eagerStore(root).sliceLayer(layerUserOrchestra, 4096); got != "MY RULES" {
		t.Errorf("got %q", got)
	}
}

func TestFindProjectInstructions_RelativeDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ORCHESTRA.md"), "RULES")
	t.Chdir(dir)
	if got, _ := FindProjectInstructions("."); got != "RULES" {
		t.Errorf("got %q", got)
	}
}

// records is all the other .orchestra text the runtime gives the model that
// can be reached from outside its packages.
func records(root string) string {
	var b strings.Builder
	b.WriteString(prompt.LoadSystemOverride(root))
	b.WriteString(prompt.LoadModeSystemOverride(root, "worker"))
	b.WriteString(decisions.Tail(root, 1<<16))
	b.WriteString(playbooks.FormatLeadPlaybooksInject(root, ""))
	b.WriteString(playbooks.FormatLeadPlaybooksInject(root, "backend"))
	body, _ := playbooks.ReadLocalOverlayBody(root, "backend")
	b.WriteString(body)
	for _, rel := range []string{"decisions.md", "playbooks/backend.md", "product/PRD.md"} {
		data, _ := wsview.Disk(root).ReadFile(".orchestra/" + rel)
		b.Write(data)
	}
	return b.String()
}

var recordFiles = []string{"system.txt", "system.worker.txt", "decisions.md", "playbooks/backend.md", "playbooks/local/backend.md", "product/PRD.md"}

func TestProjectLinks_LinkedRecordsAreAbsent(t *testing.T) {
	t.Run("a linked directory", func(t *testing.T) {
		root, outside := linkedProject(t)
		for _, rel := range append([]string{"playbooks/SECRET-name.md"}, recordFiles...) {
			writeFile(t, filepath.Join(outside, filepath.FromSlash(rel)), "SECRET")
		}
		linkDir(t, outside, filepath.Join(root, ".orchestra"))
		if got := records(root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("linked files", func(t *testing.T) {
		root, outside := linkedProject(t)
		writeFile(t, filepath.Join(outside, "secret.md"), "SECRET")
		for _, rel := range recordFiles {
			linkFile(t, filepath.Join(outside, "secret.md"), filepath.Join(root, ".orchestra", filepath.FromSlash(rel)))
		}
		if got := records(root); strings.Contains(got, "SECRET") {
			t.Errorf("read through the link: %s", got)
		}
	})
	t.Run("a link inside the project is read", func(t *testing.T) {
		root, _ := linkedProject(t)
		writeFile(t, filepath.Join(root, "docs", "system.txt"), "OURS")
		linkDir(t, filepath.Join(root, "docs"), filepath.Join(root, ".orchestra"))
		if got := prompt.LoadSystemOverride(root); got != "OURS" {
			t.Errorf("got %q", got)
		}
	})
}

// A note written through a link would land outside and could not be read back.
func TestProjectLinks_NothingIsWrittenThroughALink(t *testing.T) {
	writes := func(root string) map[string]error {
		store := eagerStore(root)
		out := map[string]error{}
		_, _, out["project"] = store.Append("project", "a fact")
		_, _, out["session"] = store.Append("session", "a fact")
		out["lessons"] = lessons.AppendAgentNote(root, "engineering", "a note")
		return out
	}
	empty := func(t *testing.T, dir string) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			t.Errorf("written outside the project: %s", e.Name())
		}
	}
	t.Run("a linked memory directory", func(t *testing.T) {
		root, outside := linkedProject(t)
		linkMemoryDir(t, root, memoryRelDir, outside)
		for scope, err := range writes(root) {
			if err == nil {
				t.Errorf("%s: written through the link", scope)
			}
		}
		empty(t, outside)
	})
	t.Run("files that lead nowhere yet", func(t *testing.T) {
		root, outside := linkedProject(t)
		for _, rel := range []string{"agent.md", "sessions/s1.md", "lessons/engineering.md"} {
			linkFile(t, filepath.Join(outside, filepath.Base(rel)), filepath.Join(root, filepath.FromSlash(memoryRelDir+"/"+rel)))
		}
		for scope, err := range writes(root) {
			if err == nil {
				t.Errorf("%s: written through the link", scope)
			}
		}
		empty(t, outside)
	})
}

// A lock is a file too: a dangling link under its name must not be followed.
func TestProjectLinks_NoLockFileThroughALink(t *testing.T) {
	root, outside := linkedProject(t)
	for _, rel := range []string{"agent.md", "sessions/s1.md", "lessons/engineering.md",
		"lessons/signals/engineering.log", "lessons/rule_signals/engineering.log"} {
		name := strings.ReplaceAll(rel, "/", "-") + ".lock"
		linkFile(t, filepath.Join(outside, name), filepath.Join(root, filepath.FromSlash(memoryRelDir+"/"+rel+".lock")))
	}
	store := eagerStore(root)
	if _, _, err := store.Append("project", "a fact"); err == nil {
		t.Error("project: no refusal")
	}
	if _, _, err := store.Append("session", "a fact"); err == nil {
		t.Error("session: no refusal")
	}
	if err := lessons.AppendAgentNote(root, "engineering", "a note"); err == nil {
		t.Error("lessons: no refusal")
	}
	lessons.BumpAntiPatternSignal(root, "engineering", "k")
	lessons.BumpRuleSignal(root, "engineering", "k")
	lessons.ClearRuleSignal(root, "engineering", "k")
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("created outside the project: %s", e.Name())
	}
}

// The repeat counters are neither written, rewritten nor removed out there.
func TestProjectLinks_LessonCountersStayInTheProject(t *testing.T) {
	root, outside := linkedProject(t)
	const line = "2026-01-01T00:00:00Z|k\n"
	files := []string{"signals/engineering.log", "rule_signals/engineering.log"}
	for _, rel := range files {
		writeFile(t, filepath.Join(outside, filepath.FromSlash(rel)), line)
	}
	linkMemoryDir(t, root, lessons.RelDir, outside)

	if n := lessons.BumpAntiPatternSignal(root, "engineering", "k"); n != 0 {
		t.Errorf("counted %d through the link", n)
	}
	if n := lessons.BumpRuleSignal(root, "engineering", "k"); n != 0 {
		t.Errorf("counted %d through the link", n)
	}
	lessons.ClearRuleSignal(root, "engineering", "k")
	lessons.ClearAntiPatternSignals(root, "engineering")

	for _, rel := range files {
		got, err := os.ReadFile(filepath.Join(outside, filepath.FromSlash(rel)))
		if err != nil || string(got) != line {
			t.Errorf("%s was changed outside the project: %q, %v", rel, got, err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(outside, "signals"))
	if err != nil || len(entries) != 1 {
		t.Errorf("signals: %v, %v", entries, err)
	}
}

// Merging an overlay must not copy an outside playbook into the project, nor
// replace one out there with a fresh file.
func TestProjectLinks_PlaybookMergeStaysInTheProject(t *testing.T) {
	root, outside := linkedProject(t)
	writeFile(t, filepath.Join(outside, "backend.md"), "THEIRS")
	writeFile(t, filepath.Join(root, ".orchestra", "playbooks", "local", "backend.md"), "---\ndecision_ref: yes-do-it\n---\nrule")
	linkFile(t, filepath.Join(outside, "backend.md"), filepath.Join(root, ".orchestra", "playbooks", "backend.md"))

	if _, err := playbooks.MergeApprovedLocalToL2(root, "backend", "", "yes-do-it"); err == nil {
		t.Error("merged through the link")
	}
	if got, _ := os.ReadFile(filepath.Join(outside, "backend.md")); string(got) != "THEIRS" {
		t.Errorf("changed outside the project: %q", got)
	}
}

// A promote that would refuse must not be suggested.
func TestProjectLinks_NoPromoteHintForALinkedPlaybook(t *testing.T) {
	root, outside := linkedProject(t)
	writeFile(t, filepath.Join(outside, "backend.md"), "THEIRS")
	linkFile(t, filepath.Join(outside, "backend.md"), filepath.Join(root, ".orchestra", "playbooks", "backend.md"))
	if playbooks.NeedsPlaybookPromoteHint(root, "backend", "---\ndecision_ref: yes-do-it\n---\nrule", "yes-do-it") {
		t.Error("hinted")
	}
}
