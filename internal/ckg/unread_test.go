package ckg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type unreadProject struct {
	t    *testing.T
	root string
	o    *Orchestrator
}

func newUnreadProject(t *testing.T, ignores []string, files ...string) *unreadProject {
	t.Helper()
	p := &unreadProject{t: t, root: t.TempDir()}
	for _, f := range files {
		p.write(f, "")
	}
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	p.o = NewOrchestratorWithIgnores(store, p.root, ignores)
	return p
}

func (p *unreadProject) write(name, body string) {
	p.t.Helper()
	at := filepath.Join(p.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func isATest(file string) bool { return strings.Contains(file, ".test.") }

// under answers for one folder, each place as "path why".
func (p *unreadProject) under(folder string) (FolderCode, []string) {
	p.t.Helper()
	got, err := p.o.CodeUnder(context.Background(), []string{folder, folder}, isATest)
	if err != nil {
		p.t.Fatal(err)
	}
	var said []string
	for _, u := range got[folder].Unread {
		said = append(said, u.Path+" "+string(u.Why))
	}
	return got[folder], said
}

func TestCodeUnder(t *testing.T) {
	p := newUnreadProject(t, []string{"old", "dist"},
		"web/a.ts", "web/old/b.ts", "web/old/deep/c.ts", "web/gen/deep/d.go", "web/x.gen.ts", "web/style/s.css", "web/data/t.json", "web/p.html",
		"web/node_modules/p/i.js", "web/target/o.py", "web/dist/o.js", "web/logs/node_modules/i.js", "web/A.java", "web/v.vue", "web/m.svelte", "web/n.mts",
		"web/checks/old/a.test.ts", "web/build/b.test.ts", "web/c.test.java", "web/readme.md",
		"build/tool/t.go", "store/s.go", "core/c.go", "single.ts")
	p.write("web/large.ts", strings.Repeat("//\n", maxFileBytes/3+1))
	p.write(".gitignore", "gen/\n*.gen.ts\nstyle/\ndata/\nlogs/\nstore\nsingle.ts\n")
	if err := p.o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.write("web/late.ts", "")
	for folder, want := range map[string][]string{
		"web": {"web/A.java language", "web/dist never_entered", "web/gen left_out", "web/large.ts too_large", "web/late.ts missing", "web/m.svelte language",
			"web/old left_out", "web/target never_entered", "web/v.vue language", "web/x.gen.ts left_out"},
		"web/old/deep":     {"web/old/deep left_out"},
		"store":            {"store left_out"},
		"core":             nil,
		"core/c.go":        nil,
		"single.ts":        {"single.ts left_out"},
		"build/tool":       {"build/tool never_entered"},
		"web/node_modules": {"web/node_modules never_entered"}, // asked for by name
		"web/checks":       nil,
	} {
		if code, got := p.under(folder); !code.Found || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v\n%q, want\n%q", folder, code.Found, got, want)
		}
	}
	for folder, like := range map[string]string{"Web": "web", "web/OLD/Deep": "web/old/deep", "nowhere": "", "web/nowhere/x": "", "core/c.go/x": ""} {
		if code, got := p.under(folder); code.Found || code.Like != like || got != nil {
			t.Errorf("%s: %+v", folder, code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.o.CodeUnder(ctx, []string{"web"}, isATest); err == nil {
		t.Error("a cancelled look has an answer")
	}
}

// Heaps of data are not looked through to their end, all of them together. That
// there is no code in them is not said then.
func TestCodeUnder_LooksOnlySoFar(t *testing.T) {
	was := unreadLook
	defer func() { unreadLook = was }()
	p := newUnreadProject(t, []string{"data", "more"}, "core/c.go")
	for i := range 10 {
		p.write(fmt.Sprintf("core/data/%d.txt", i), "")
		p.write(fmt.Sprintf("core/more/%d.txt", i), "")
	}
	if err := p.o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	for look, want := range map[int][]string{
		100: nil,
		15:  {"core/more unlooked"},
		5:   {"core/data unlooked", "core/more unlooked"},
	} {
		unreadLook = look
		if _, got := p.under("core"); !reflect.DeepEqual(got, want) {
			t.Errorf("%d: %q, want %q", look, got, want)
		}
	}
}

// What is code though nothing here parses it, and which folders bear a name of
// a build's output.
func TestCodeUnder_OtherCodeAndOutputs(t *testing.T) {
	p := newUnreadProject(t, []string{"old"}, "web/n.ipynb", "web/w.pyw", "web/old/a.ts", "web/dist/a.ts", "web/vendor/a.ts", "web/.venv/a.py", "web/old/build/a.ts")
	if err := p.o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	code, said := p.under("web")
	if want := []string{"web/.venv never_entered", "web/dist never_entered", "web/n.ipynb language", "web/old left_out", "web/vendor never_entered", "web/w.pyw language"}; !reflect.DeepEqual(said, want) {
		t.Errorf("%q, want %q", said, want)
	}
	for _, u := range code.Unread {
		if want := u.Path == "web/.venv" || u.Path == "web/dist"; u.Output != want {
			t.Errorf("%+v", u)
		}
	}
	if code, _ := p.under("web/dist"); code.Unread[0].Output {
		t.Error("a folder that is asked for by name is no output")
	}
}

func TestCodeUnder_ALinkIsNotFollowed(t *testing.T) {
	p := newUnreadProject(t, nil, "web/a.ts", "far/f.ts", "far/deep/g.ts")
	for link, to := range map[string]string{"web/far": "far", "web/f.ts": "far/f.ts", "near": "far"} {
		if err := os.Symlink(filepath.Join(p.root, filepath.FromSlash(to)), filepath.Join(p.root, filepath.FromSlash(link))); err != nil {
			t.Skip("no links here:", err)
		}
	}
	if err := p.o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string][]string{"web": {"web/f.ts link", "web/far link"}, "near": {"near link"}, "near/deep": {"near link"}} {
		if _, got := p.under(folder); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", folder, got, want)
		}
	}
}
