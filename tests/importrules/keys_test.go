package importrules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	configPkg = "github.com/orchestra/orchestra/internal/config"
	llmPkg    = "github.com/orchestra/orchestra/llm"
)

// readsKey are the functions outside internal/config that read the key of llm,
// embed or a provider's entry. Each has the address from the same value, or
// sends the key nowhere.
var readsKey = map[string]string{
	"internal/cli/auth_login.go authStatusLine":               "prints its last characters",
	"internal/cli/modelpicker.go fetchModels":                 "takes address and key as one value",
	"internal/core/runtime_llm.go RuntimeGetLLM":              "answers with its last characters",
	"internal/core/runtime_providers.go RuntimeListProviders": "answers the settings page (include_secrets), beside the address of the same value",
	"internal/embed/client.go New":                            "takes address and key as one value",
	"ui/tui/view/dialog_model.go FetchModelsCmd":              "takes address and key as one value",
}

// setsAddress are the functions outside internal/config that put an address on
// such a block. It was typed for the provider, is the catalogue's, or the block
// is a new one.
var setsAddress = map[string]string{
	"internal/cli/demo.go runDemo":                            "a new config",
	"internal/cli/init_detect.go applyDetectedLocalServer":    "a new config",
	"internal/cli/init_project.go initProject":                "a new config",
	"internal/core/runtime_index.go IndexConfigure":           "typed for the embeddings",
	"internal/core/runtime_llm.go tuneLLM":                    "typed for the provider",
	"internal/core/runtime_llm.go configureProvider":          "the one the entry has already (FindProvider)",
	"internal/core/runtime_orchestra.go patchProviders":       "typed for the provider",
	"internal/core/runtime_orchestra.go assignOrchestraRoles": "a new entry, or none",
	"ui/tui/app_dialogs.go storedEndpoint":                    "no config, no key",
	"ui/tui/app_dialogs.go switchProvider":                    "typed for the provider",
	"ui/tui/app_dialogs.go applyOrchestraResult":              "typed for the provider, or a new entry",
}

// A provider's key and its address are handed out by internal/config as one
// pair (EndpointOf, EndpointAt, FindProvider, LLMRegistry, ResolvedEmbed). A
// caller that takes one from llm and the other from an entry sends a key where
// its owner never sent it.
func TestAKeyIsReadOnlyWithItsAddress(t *testing.T) {
	root := repoRoot(t)
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,Standard,Module", "./...")
	cmd.Dir, cmd.Stderr = root, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	type pkg struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
		Standard                bool
		Module                  *struct{ Path string }
	}
	var ours []pkg
	exports := map[string]string{}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p pkg
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if p.Module != nil && p.Module.Path == "github.com/orchestra/orchestra" && p.ImportPath != configPkg {
			ours = append(ours, p)
		}
	}
	reads, sets := map[string]bool{}, map[string]bool{}
	for _, p := range ours {
		fset := token.NewFileSet()
		var files []*ast.File
		uses := false
		for _, name := range p.GoFiles {
			path := filepath.Join(p.Dir, name)
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			uses = uses || strings.Contains(string(src), "APIKey") || strings.Contains(string(src), "APIBase")
			f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		if !uses {
			continue
		}
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
		conf := types.Config{Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			if exports[path] == "" {
				return nil, fmt.Errorf("no export data of %s", path)
			}
			return os.Open(exports[path])
		})}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			rel, _ := filepath.Rel(root, fset.Position(f.Pos()).Filename)
			for _, d := range f.Decls {
				where := filepath.ToSlash(rel) + " a declaration"
				if fn, ok := d.(*ast.FuncDecl); ok {
					where = filepath.ToSlash(rel) + " " + fn.Name.Name
				}
				written := map[ast.Expr]bool{}
				ast.Inspect(d, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.AssignStmt:
						if n.Tok == token.ASSIGN {
							for _, l := range n.Lhs {
								written[l] = true
							}
						}
					case *ast.SelectorExpr:
						s := info.Selections[n]
						if s == nil || !isEndpoint(s.Recv()) {
							break
						}
						if n.Sel.Name == "APIKey" && !written[n] {
							reads[where] = true
						}
						if n.Sel.Name == "APIBase" && written[n] {
							sets[where] = true
						}
					case *ast.CompositeLit:
						if !isEndpoint(info.Types[n].Type) {
							break
						}
						for _, e := range n.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok && fmt.Sprint(kv.Key) == "APIBase" {
								sets[where] = true
							}
						}
					}
					return true
				})
			}
		}
	}
	for _, list := range []struct {
		found   map[string]bool
		allowed map[string]string
		what    string
	}{{reads, readsKey, "reads a provider's key"}, {sets, setsAddress, "puts an address on a provider's block"}} {
		var all []string
		for where := range list.found {
			all = append(all, where)
		}
		slices.Sort(all)
		for _, where := range all {
			if list.allowed[where] == "" {
				t.Errorf("%s %s; take both from config.EndpointOf or EndpointAt", where, list.what)
			}
		}
		for where := range list.allowed {
			if !list.found[where] {
				t.Errorf("%s no longer %s: take it off the list", where, list.what)
			}
		}
	}
}

// isEndpoint reports whether t is a block with an address and a key.
func isEndpoint(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	at, name := named.Obj().Pkg().Path(), named.Obj().Name()
	return at == llmPkg && name == "LLMConfig" || at == configPkg && name == "EmbedConfig"
}
