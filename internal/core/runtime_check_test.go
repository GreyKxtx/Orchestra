package core

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/projectcheck"
)

// The graph's button asks for the project's state, and a finding the user
// marks as meant stays marked in the next check.
func TestProjectCheck_FindsACircleAndRemembersWhatWasAccepted(t *testing.T) {
	c := newGraphTestCore(t)
	ctx := context.Background()
	for name, body := range map[string]string{
		"src/a/one.ts": "import { two } from '../b/two';\nexport function one() { return two(); }\n",
		"src/b/two.ts": "import { one } from '../a/one';\nexport function two() { return one(); }\n",
	} {
		p := filepath.Join(c.workspaceRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	before, err := c.ProjectCheck(ctx, ProjectCheckParams{Last: true})
	if err != nil {
		t.Fatal(err)
	}
	if !before.Available || before.Report != nil {
		t.Fatalf("no check was made yet: %+v", before)
	}

	circle := func(params ProjectCheckParams) arch.Finding {
		t.Helper()
		res, err := c.ProjectCheck(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range res.Report.Findings {
			if f.Kind == arch.KindCycle {
				return f
			}
		}
		t.Fatalf("the circle is not in the report: %+v", res.Report)
		return arch.Finding{}
	}
	found := circle(ProjectCheckParams{})
	if _, err := c.ProjectAccept(ProjectAcceptParams{ID: found.ID, Reason: "meant"}); err != nil {
		t.Fatal(err)
	}
	if again := circle(ProjectCheckParams{}); again.Status != arch.StatusAccepted {
		t.Fatalf("status = %q", again.Status)
	}
	if _, err := c.ProjectAccept(ProjectAcceptParams{}); err == nil {
		t.Fatal("an accept without an id must be refused")
	}
}

// boundaryCore is a core over two files, one importing the other, with the
// boundary findings a person and the model get.
func boundaryCore(t *testing.T) (c *Core, findings func(what string) (person, model []string)) {
	t.Helper()
	c = newGraphTestCore(t)
	for name, body := range map[string]string{"web/a.ts": "import '../store/s';\n", "store/s.ts": "export {};\n"} {
		p := filepath.Join(c.workspaceRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return c, func(what string) (person, model []string) {
		t.Helper()
		ctx := context.Background()
		raw, err := c.tools.Call(ctx, "project_check", json.RawMessage("{}"))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var b projectcheck.Brief
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatal(err)
		}
		for _, f := range b.Findings {
			model = append(model, f.ID)
		}
		res, err := c.ProjectCheck(ctx, ProjectCheckParams{})
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for _, f := range res.Report.Findings {
			person = append(person, f.ID)
		}
		return person, model
	}
}

// Every way a config is published brings its boundaries, to a turn that runs as
// well, and to the person's check and the model's alike.
func TestRunner_ArchitectureFollowsTheSettings(t *testing.T) {
	c, findings := boundaryCore(t)
	crossing := arch.FindingID(arch.KindBoundary, "web/a.ts", "store/s.ts")
	want := func(what string, there bool) {
		t.Helper()
		var ids []string
		if there {
			ids = []string{crossing}
		}
		person, model := findings(what)
		if strings.Join(person, " ") != strings.Join(ids, " ") || strings.Join(model, " ") != strings.Join(ids, " ") {
			t.Errorf("%s: a person sees %v, the model %v, want %v", what, person, model, ids)
		}
	}
	at := time.Now()
	text := func(deny string) {
		t.Helper()
		body := "project_root: .\nllm:\n  api_base: http://127.0.0.1:1/v1\n  model: m\n" + deny
		if err := os.WriteFile(c.configPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		at = at.Add(2 * time.Second)
		if err := os.Chtimes(c.configPath, at, at); err != nil {
			t.Fatal(err)
		}
	}
	const deny = "architecture:\n  deny:\n    - {from: web, to: store}\n"
	edit := func(change func(*config.ProjectConfig)) {
		t.Helper()
		e, err := c.editConfig(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer e.done()
		change(e.cfg)
		if _, err := e.commit(true); err != nil {
			t.Fatal(err)
		}
	}
	want("no boundary", false)

	leave, err := c.enterTurn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	edit(func(cfg *config.ProjectConfig) {
		cfg.Architecture.Deny = append(cfg.Architecture.Deny, config.BoundaryRule{From: "web", To: "store"})
	})
	want("drawn while a turn runs", true)
	text("")
	edit(func(cfg *config.ProjectConfig) { cfg.LLM.Model = "n" })
	want("the file was changed, and then a setting, while a turn runs", false)
	leave()

	text(deny)
	c.RefreshConfigIfChanged()
	want("written into the file", true)
	text("")
	if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{}); err != nil {
		t.Fatal(err)
	}
	want("taken out before the workspace is trusted", false)
}

func TestRunner_ArchitectureIsThereFromTheStart(t *testing.T) {
	c, _ := boundaryCore(t)
	cfg := c.pinned().cfg.Clone()
	cfg.Architecture = config.ArchitectureConfig{Layers: []string{"web"}, Deny: []config.BoundaryRule{{From: "web", To: "store"}}}
	other, err := New(c.workspaceRoot, Options{Config: cfg, ToolsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if r := other.tools.Architecture(); len(r.Layers) != 1 || len(r.Deny) != 1 {
		t.Errorf("%+v", r)
	}
}

// The project may be a folder of the workspace: its graph is of that folder, so
// the person's check is too, as the model's and the terminal's are.
func TestProjectCheck_OfAProjectInAFolder(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		".orchestra.yml": "project_root: ./app\nllm:\n  api_base: http://127.0.0.1:1/v1\n  model: m\narchitecture:\n  deny:\n    - {from: web, to: store}\n",
		"app/web/a.ts":   "import '../store/s';\n",
		"app/store/s.ts": "export {};\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New(root, Options{ToolsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	res, err := c.ProjectCheck(context.Background(), ProjectCheckParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Report.Findings) != 1 || res.Report.Size.Lines != 2 {
		t.Fatalf("%+v", res.Report)
	}
	kept, err := projectcheck.Last(filepath.Join(root, "app"))
	if err != nil || kept == nil {
		t.Fatalf("the report is not the project's: %v, %v", kept, err)
	}
	if _, err := c.ProjectAccept(ProjectAcceptParams{ID: res.Report.Findings[0].ID}); err != nil {
		t.Fatal(err)
	}
	if last, err := c.ProjectCheck(context.Background(), ProjectCheckParams{Last: true}); err != nil || last.Report == nil {
		t.Errorf("%+v, %v", last, err)
	}
	if again, err := c.ProjectCheck(context.Background(), ProjectCheckParams{}); err != nil || again.Report.Findings[0].Status != arch.StatusAccepted {
		t.Errorf("%+v, %v", again, err)
	}
}

// The tools keep the folder they were started with. A boundary of another root
// is then not one the check could hold.
func TestProjectCheck_AnotherRootNeedsARestart(t *testing.T) {
	c, _ := boundaryCore(t)
	texts := func(root string) (person, model string) {
		t.Helper()
		body := "project_root: " + root + "\nllm:\n  api_base: http://127.0.0.1:1/v1\n  model: m\n"
		if err := os.WriteFile(c.configPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(len(root)) * time.Minute)
		if err := os.Chtimes(c.configPath, at, at); err != nil {
			t.Fatal(err)
		}
		c.RefreshConfigIfChanged()
		res, err := c.ProjectCheck(context.Background(), ProjectCheckParams{})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range res.Report.Criteria {
			if x.Name == arch.CriterionArch {
				person = x.State + " " + x.Why
			}
		}
		raw, err := c.tools.Call(context.Background(), "project_check", json.RawMessage(`{"criterion":"arch"}`))
		if err != nil {
			t.Fatal(err)
		}
		return person, string(raw)
	}
	if person, model := texts("./web"); !strings.HasPrefix(person, "unchecked ") || !strings.Contains(person, "restart") || !strings.Contains(model, "restart") {
		t.Errorf("a person is told %q, the model %s", person, model)
	}
	if person, model := texts("."); person != "good " || strings.Contains(model, "restart") {
		t.Errorf("back again: %q, %s", person, model)
	}
}

func TestRunner_ArchitectureChangesWhileItIsRead(t *testing.T) {
	c, _ := boundaryCore(t)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 20 {
			e, err := c.editConfig(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			e.cfg.Architecture.Deny = append(e.cfg.Architecture.Deny[:0], config.BoundaryRule{From: "web", To: "store"})
			e.publish()
			e.done()
		}
	})
	for range 3 {
		if _, err := c.ProjectCheck(context.Background(), ProjectCheckParams{}); err != nil {
			t.Error(err)
		}
	}
	wg.Wait()
	if r := c.tools.Architecture(); len(r.Deny) != 1 {
		t.Errorf("%+v", r)
	}
}

// A config set beside putConfig would leave its rules behind.
func TestConfigIsPublishedInOnePlace(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	places := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name == "newConfigEdit" { // the clone's, not yet published
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				set, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, to := range set.Lhs {
					if sel, ok := to.(*ast.SelectorExpr); ok && sel.Sel.Name == "cfg" {
						if places++; fn.Name.Name != "putConfig" {
							t.Errorf("%s: %s publishes a config by itself", fset.Position(set.Pos()), fn.Name.Name)
						}
					}
				}
				return true
			})
		}
	}
	if places == 0 {
		t.Error("no place was found")
	}
}
