package memory

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

// sixTopics is a document of ours with text(id) under every heading.
func sixTopics(lang string, text func(projectdoc.TopicID) string) string {
	var b strings.Builder
	b.WriteString(projectdoc.Marker + "\n")
	for _, t := range projectdoc.Topics {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", t.Title(lang), text(t.ID))
	}
	return b.String()
}

func bareTopics(lang string) string {
	return sixTopics(lang, func(projectdoc.TopicID) string { return "" })
}

func TestProjectDoc_HasItsOwnShare(t *testing.T) {
	setHome(t, t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), sixTopics("en", func(id projectdoc.TopicID) string {
		return "START-" + string(id) + strings.Repeat(" word", 400)
	}))
	var docs []string
	for _, kb := range []int{1, 32} {
		for _, mode := range []string{ModeEager, ModeLazy, ModeHybrid} {
			cfg := DefaultConfig()
			cfg.InjectKB, cfg.Mode = kb, mode
			in := NewStore(root, "", cfg).Inject(0)
			if strings.Contains(in.Block, "START-") {
				t.Errorf("inject_kb %d, %s: the document is in the block too", kb, mode)
			}
			docs = append(docs, in.ProjectDoc)
		}
	}
	for i, doc := range docs {
		if doc != docs[0] || !strings.Contains(doc, "START-decisions") {
			t.Errorf("%d: the text depends on the memory's settings: %d and %d letters", i, len(doc), len(docs[0]))
		}
	}
}

func TestProjectDoc_LeadGetsAboutAndCommands(t *testing.T) {
	setHome(t, t.TempDir())
	long := strings.Repeat(" слово", 400)
	for name, tc := range map[string]struct {
		file, text string
		want, not  []string
	}{
		"six topics": {"ORCHESTRA.md", sixTopics("ru", func(id projectdoc.TopicID) string { return "START-" + string(id) + long }),
			[]string{"## Что это\nSTART-about", "## Команды\nSTART-commands", "… ORCHESTRA.md"}, []string{"START-rules", "START-stack"}},
		"no topics":    {"CLAUDE.md", "# Rules\nSTART-of-file" + long + " END", []string{"START-of-file", "… CLAUDE.md"}, []string{"END"}},
		"other topics": {"ORCHESTRA.md", "## Code rules\nSTART-rules" + long, []string{"START-rules"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, tc.file), tc.text)
			cfg := DefaultConfig()
			cfg.Lead = true
			store := NewStore(root, "", cfg)
			text, file := store.ProjectDoc(ProjectDocOptions{Lead: true})
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("no %q in:\n%s", w, text)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(text, w) {
					t.Errorf("there is %q in:\n%s", w, text)
				}
			}
			// Headings and marks stand on top of the limit.
			if n := utf8.RuneCountInString(text); n > 400*3+80 || file != tc.file {
				t.Errorf("%d letters of %s", n, file)
			}
			if !strings.Contains(store.Inject(0).ProjectDoc, text) {
				t.Error("the inject pass has another text")
			}
		})
	}
}

// An empty document of ours is no document: the next file of the chain is
// read, and nothing of the empty one reaches a request.
func TestFindProjectInstructions_AnEmptyDocumentShadowsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		files         map[string]string
		content, file string
	}{
		"another agent's file": {map[string]string{"ORCHESTRA.md": bareTopics("en"), "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"saved with a mark":    {map[string]string{"ORCHESTRA.md": "\ufeff" + bareTopics("ru"), "AGENTS.md": "AGENTS RULES"}, "AGENTS RULES", "AGENTS.md"},
		"a copy of it":         {map[string]string{"ORCHESTRA.md": bareTopics("en"), "AGENTS.md": bareTopics("en"), "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"an import of it":      {map[string]string{"ORCHESTRA.md": bareTopics("en"), "AGENTS.md": "@import ORCHESTRA.md", ".cursorrules": "CURSOR RULES"}, "CURSOR RULES", ".cursorrules"},
		"only the local file":  {map[string]string{"ORCHESTRA.md": bareTopics("en"), "ORCHESTRA.local.md": "MY RULES"}, "MY RULES", "ORCHESTRA.local.md"},
		"nothing else":         {map[string]string{"ORCHESTRA.md": bareTopics("en")}, "", ""},
		"bare topics unmarked": {map[string]string{"ORCHESTRA.md": "## About\n\n## Code rules\n", "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"any bare headings":    {map[string]string{"ORCHESTRA.md": "# My project\n\n## About\n\n### Notes\n", "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"a bare fallback":      {map[string]string{"AGENTS.md": "# Agents\n", "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"marked, own headings": {map[string]string{"ORCHESTRA.md": projectdoc.Marker + "\n# My project\n\n## About\n", "CLAUDE.md": "CLAUDE RULES"}, "CLAUDE RULES", "CLAUDE.md"},
		"headings everywhere":  {map[string]string{"AGENTS.md": "# Use tabs", "CLAUDE.md": "# Claude"}, "# Use tabs", "AGENTS.md"},
		"bare topics alone":    {map[string]string{"ORCHESTRA.md": "## About\n\n## Code rules\n"}, "", ""},
		"a rule as a heading":  {map[string]string{".cursorrules": "# Use tabs"}, "# Use tabs", ".cursorrules"},
		"code is no heading":   {map[string]string{"ORCHESTRA.md": "```\n# make all\n```", "CLAUDE.md": "CLAUDE RULES"}, "```\n# make all\n```", "ORCHESTRA.md"},
		"one with text":        {map[string]string{"ORCHESTRA.md": projectdoc.Marker + "\n\n## Stack\n\n## Code rules\n\nTABS\n", "CLAUDE.md": "CLAUDE RULES"}, "## Code rules\nTABS", "ORCHESTRA.md"},
		"a person's file":      {map[string]string{"ORCHESTRA.md": "RULES", "CLAUDE.md": "CLAUDE RULES"}, "RULES", "ORCHESTRA.md"},
	} {
		t.Run(name, func(t *testing.T) {
			setHome(t, t.TempDir())
			root := t.TempDir()
			for n, text := range tc.files {
				writeFile(t, filepath.Join(root, n), text)
			}
			if content, file := FindProjectInstructions(root); content != tc.content || file != tc.file {
				t.Errorf("%q from %q", content, file)
			}
			doc, file := NewStore(root, "", DefaultConfig()).ProjectDoc(ProjectDocOptions{})
			if tc.file == "ORCHESTRA.local.md" {
				if doc != "" || file != "" {
					t.Errorf("a personal file is taken for the document: %q from %q", doc, file)
				}
			} else if doc != tc.content || file != tc.file {
				t.Errorf("the document is %q from %q", doc, file)
			}
		})
	}
}

// ORCHESTRA.md under another name is the same empty document.
func TestFindProjectInstructions_ALinkToAnEmptyDocument(t *testing.T) {
	root, _ := linkedProject(t)
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), bareTopics("en"))
	linkFile(t, filepath.Join(root, "ORCHESTRA.md"), filepath.Join(root, "CLAUDE.md"))
	if content, file := FindProjectInstructions(root); content != "" || file != "" {
		t.Errorf("%q from %q", content, file)
	}
}

// No way by which a text of the project gets to the model gives the marker or
// a heading with nothing under it.
func TestProjectDoc_MarkerAndBareHeadingsReachNoRequest(t *testing.T) {
	setHome(t, t.TempDir())
	doc := projectdoc.Marker + "\n\n## About\n\n## Code rules\n\nTABS\n"
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), doc)
	writeFile(t, filepath.Join(root, "pkg", "ORCHESTRA.md"), doc)
	writeFile(t, filepath.Join(root, "imports", "AGENTS.md"), "@import ../ORCHESTRA.md")
	store := NewStore(root, "", DefaultConfig())
	in := store.Inject(0)
	nested, _ := store.FolderInstructions(filepath.Join(root, "pkg"))
	imported, _ := store.FolderInstructions(filepath.Join(root, "imports"))
	for name, text := range map[string]string{
		"the prompt":       in.ProjectDoc + in.Block,
		"a folder's file":  nested,
		"an import":        imported,
		"memory_read":      store.Read("orchestra", "", 0).Content,
		"by path":          store.Read("", "ORCHESTRA.md", 0).Content,
		"memory_read all":  store.Read("all", "", 0).Content,
		"a layer's sample": "TABS" + fmt.Sprint(store.List()),
	} {
		if !strings.Contains(text, "TABS") || strings.Contains(text, "orchestra:project-doc") || strings.Contains(text, "## About") {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}

func TestInject_NotesDoNotTakeTheFreedShare(t *testing.T) {
	setHome(t, t.TempDir())
	// Many small entries: one that does not fit is shown as a line whatever
	// the budget is.
	var notes strings.Builder
	for i := range 100 {
		fmt.Fprintf(&notes, "\n---\n*2026-01-01T00:00:00Z*\n\nfact %d %s\n", i, strings.Repeat("n", 170))
	}
	inject := func(files map[string]string) Injected {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ".orchestra", "memory", "sessions", "s1.md"), strings.Repeat("s", 20000))
		writeFile(t, filepath.Join(root, ".orchestra", "memory", "agent.md"), notes.String())
		for name, text := range files {
			writeFile(t, filepath.Join(root, name), text)
		}
		return NewStore(root, "s1", DefaultConfig()).Inject(8192)
	}
	without, with := inject(nil), inject(map[string]string{"ORCHESTRA.md": strings.Repeat("rule ", 4000)})
	if with.Block != without.Block {
		t.Errorf("the notes change with the document: %d and %d bytes", len(with.Block), len(without.Block))
	}
	// 25% of the session and 40% of the notes, as before, with their heads.
	if with.TotalBytes > 8192*65/100+150 || with.TotalBytes < 8192*55/100 {
		t.Errorf("the notes take %d bytes of 8192", with.TotalBytes)
	}
}

func TestInject_UserRulesAndLocalFileShareTheirPart(t *testing.T) {
	const budget = 8192
	const share = budget * 35 / 100 / 3
	long := func(name string) string { return name + "-START " + strings.Repeat("rule ", 1000) }
	for name, tc := range map[string]struct {
		user, local         string
		userBytes, locBytes int // at least
	}{
		"both long":       {long("USER"), long("LOCAL"), share/2 - 5, share/2 - 5},
		"only the user's": {long("USER"), "", share - 5, 0},
		"only the local":  {"", long("LOCAL"), 0, share - 5},
		"a short user's":  {"USER-START", long("LOCAL"), 10, share - 15},
		"a short local":   {long("USER"), "LOCAL-START", share - 16, 11},
	} {
		t.Run(name, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			setHome(t, home)
			writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "TEAM RULES")
			if tc.user != "" {
				writeUserOrchestra(t, home, tc.user)
			}
			if tc.local != "" {
				writeFile(t, filepath.Join(root, "ORCHESTRA.local.md"), tc.local)
			}
			in := NewStore(root, "", DefaultConfig()).Inject(budget)
			text := injected(t, in.Block)
			user, local, _ := strings.Cut(text, "[ORCHESTRA.local.md]\n")
			user = strings.TrimSuffix(strings.TrimPrefix(user, "[user instructions; where the project's differ, follow the project's]\n"), layerSeparator)
			if len(user) < tc.userBytes || len(local) < tc.locBytes || len(user)+len(local) > share {
				t.Errorf("%d and %d bytes of %d", len(user), len(local), share)
			}
			if (tc.user != "") != strings.HasPrefix(user, "USER-START") || (tc.local != "") != strings.HasPrefix(local, "LOCAL-START") {
				t.Errorf("a file lost its start:\n%s", text)
			}
			if strings.Contains(in.ProjectDoc, "LOCAL") || !strings.Contains(in.ProjectDoc, "TEAM RULES") {
				t.Errorf("the document: %q", in.ProjectDoc)
			}
			if in.InstructionBytes != len(in.Block) {
				t.Errorf("%d bytes of %d count as instructions", in.InstructionBytes, len(in.Block))
			}
		})
	}
}

func TestProjectDoc_ImportsStandInTheirTopic(t *testing.T) {
	setHome(t, t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "## Code rules\n@import docs/rules.md\n\n## Decisions\nKEEP\n")
	writeFile(t, filepath.Join(root, "docs", "rules.md"), "IMPORTED"+strings.Repeat(" rule", 2000))
	text, _ := NewStore(root, "", DefaultConfig()).ProjectDoc(ProjectDocOptions{})
	if !strings.HasPrefix(text, "## Code rules\nIMPORTED") || !strings.HasSuffix(text, "## Decisions\nKEEP") {
		t.Errorf("got:\n%s", text)
	}
}

// With the document out of the block nothing may be left in it, and the notes
// that memory_read gives are still to be told of.
func TestInject_TheHintStaysWhereThereAreNotes(t *testing.T) {
	for name, tc := range map[string]struct {
		mode, file string
		hint       bool
	}{
		"lazy, agent notes":     {ModeLazy, ".orchestra/memory/agent.md", true},
		"hybrid, another file":  {ModeHybrid, ".orchestra/memory/other.md", true},
		"hybrid, nothing":       {ModeHybrid, "", false},
		"eager has them itself": {ModeEager, ".orchestra/memory/other.md", false},
	} {
		t.Run(name, func(t *testing.T) {
			setHome(t, t.TempDir())
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "RULES")
			if tc.file != "" {
				writeFile(t, filepath.Join(root, filepath.FromSlash(tc.file)), "\n---\n*2026-01-01T00:00:00Z*\n\nNOTE\n")
			}
			cfg := DefaultConfig()
			cfg.Mode = tc.mode
			in := NewStore(root, "", cfg).Inject(0)
			if strings.Contains(in.Block, "<memory_hint>") != tc.hint {
				t.Errorf("the block: %q", in.Block)
			}
		})
	}
}

// The Lead writes the work orders: it has to know what it was not given.
func TestProjectDoc_LeadIsToldWhatIsLeftOut(t *testing.T) {
	setHome(t, t.TempDir())
	long := strings.Repeat(" слово", 400)
	for name, tc := range map[string]struct{ text, line string }{
		"some topics": {projectdoc.Marker + "\n\n## About\n\nA\n\n## Stack\n\n## Code rules\n\nR\n\n## Decisions\n\nD\n", "Not shown here: Code rules, Decisions."},
		"in Russian":  {"## Команды\nC\n\n## Правила кода\nR\n", "Not shown here: Правила кода."},
		"other text":  {"# Project\nhello\n\n## About\nA\n", "Not shown here: the text outside the topics."},
		"a title":     {"# My project\n\n## About\nA\n\n## Stack\n### Later\n\n## Commands\nC\n", ""},
		"all there":   {"## About\nA\n\n## Commands\nC\n", ""},
		"all full":    {sixTopics("ru", func(projectdoc.TopicID) string { return "START" + long }), "Not shown here: Стек, Архитектура, Правила кода, Решения."},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "ORCHESTRA.md"), tc.text)
			text, _ := NewStore(root, "", DefaultConfig()).ProjectDoc(ProjectDocOptions{Lead: true})
			_, line, found := strings.Cut(text, "\n\nNot shown here:")
			if found != (tc.line != "") || found && "Not shown here:"+line != tc.line+` Read it with memory_read{"layer":"orchestra"}.` {
				t.Errorf("got:\n%s", text)
			}
			// Two headings and two marks stand on top of the limit.
			if n := utf8.RuneCountInString(text); n > 400*3+60 {
				t.Errorf("%d letters", n)
			}
			whole, _ := NewStore(root, "", DefaultConfig()).ProjectDoc(ProjectDocOptions{})
			if strings.Contains(whole, "Not shown") {
				t.Error("the others are told too")
			}
		})
	}
}
