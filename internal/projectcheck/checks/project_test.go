package checks

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// outcomeOf runs one check on a project made of files, whether it is on or
// not. The cases of a check's own test are made of it:
//
//	o := outcomeOf(t, registered(t, "tests.empty"), map[string]string{"a_test.go": "…"})
func outcomeOf(t *testing.T, c rules.Check, files map[string]string) rules.Outcome {
	t.Helper()
	return runOn(t, c, projectOf(t, files))
}

func runOn(t *testing.T, c rules.Check, p *rules.Project) rules.Outcome {
	t.Helper()
	got, err := rules.RunOnly(context.Background(), p, c)
	if err != nil {
		t.Fatal(err)
	}
	return got[0].Outcome
}

// registered is the check of a line of the catalogue.
func registered(t *testing.T, sub string) rules.Check {
	t.Helper()
	for _, c := range rules.Registered() {
		if c.Sub == sub {
			return c
		}
	}
	t.Fatalf("no check %q is registered", sub)
	return rules.Check{}
}

// projectOf writes the files into a folder of their own and reads it.
func projectOf(t *testing.T, files map[string]string) *rules.Project {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return readProject(t, root)
}

// filesIn is what lies under dir, by path from it.
func filesIn(dir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		files[filepath.ToSlash(rel)] = string(body)
		return err
	})
	return files, err
}

// readProject makes of a folder what the checks look at. The graph is kept
// outside of it: nothing is written into a project one tries a check on.
func readProject(t *testing.T, root string) *rules.Project {
	t.Helper()
	ctx := context.Background()
	store, err := ckg.NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	graph := ckg.NewOrchestrator(store, root)
	if err := graph.UpdateGraph(ctx); err != nil {
		t.Fatal(err)
	}
	p := &rules.Project{Root: root, Read: func(name string) ([]byte, bool) { return readIn(root, name) }}
	if p.Imports, err = graph.ImportLinks(ctx); err != nil {
		t.Fatal(err)
	}
	if p.Funcs, err = graph.Functions(ctx, 0); err != nil {
		t.Fatal(err)
	}
	files, err := graph.ProjectFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		p.Files = append(p.Files, fileInfo(p, f.Path, f.Language, f.Module))
	}
	all, err := graph.FileMap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	others, _, err := graph.OtherFiles(ctx, all, ckg.MaxOtherFiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range others {
		p.Files = append(p.Files, fileInfo(p, f.Path, "", ""))
	}
	p.Layers = layersOf(t, root)
	return p
}

// layersOf is the order of layers in the project's own settings. The rest of
// them, and the user's, are not asked: a check knows nothing of them.
func layersOf(t *testing.T, root string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".orchestra.yml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Architecture config.ArchitectureConfig `yaml:"architecture"`
	}
	if err := yaml.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	return settings.Architecture.Layers
}

func fileInfo(p *rules.Project, name, language, module string) rules.FileInfo {
	src, ok := p.Read(name)
	f := rules.FileInfo{
		Path: name, Language: language, Module: module, Lines: ckg.CountLines(src),
		Test: rules.IsTestFile(name), Generated: rules.IsGenerated(name, src), Unreadable: !ok,
	}
	if language != "" && language != "html" && language != "css" && !f.Test && !f.Generated {
		p.Lines += f.Lines
	}
	return f
}

func readIn(root, name string) ([]byte, bool) {
	file, _, err := fsutil.ResolveInWorkspace(root, filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, false
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, rules.MaxFileBytes+1))
	return src, err == nil
}
