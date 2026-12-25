package depfiles

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGoMod_Blocks(t *testing.T) {
	src := "\ufeffmodule example.com/app // the app\r\n" + `
go 1.26
toolchain go1.26.1

require example.com/one v1.2.3
require example.com/two v0.1.0 // indirect; for the tests

require(
	// a comment of its own
	example.com/three/v3 v3.0.0-20240101000000-abcdefabcdef
	"example.com/four" ` + "`v4.0.0+incompatible`" + ` // indirectly said
	example.com/five v5.0.0 // indirect

)

exclude example.com/one v1.2.2
retract (
	v0.9.0
	[v0.1.0, v0.2.0] // broken
)
godebug default=go1.21

replace (
	example.com/one => ../one
	example.com/three/v3 v3.9.9 => example.com/fork/v3 v3.1.0
	example.com/five v5.0.0 => example.com/fork v5.0.1
)
replace example.com/four => example.com/fourth v4.4.4

tool example.com/two/cmd/gen
tool (
	example.com/app/cmd/own
)
`
	got, err := GoMod("sub/go.mod", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	const f = "sub/go.mod"
	want := []Dep{
		{Name: "example.com/one", Version: "../one", Scope: "require", File: f, Line: 6, Direct: true},
		{Name: "example.com/two", Version: "v0.1.0", Scope: "require", File: f, Line: 7},
		{Name: "example.com/three/v3", Version: "v3.0.0-20240101000000-abcdefabcdef", Scope: "require", File: f, Line: 11, Direct: true},
		{Name: "example.com/four", Version: "v4.4.4", Scope: "require", File: f, Line: 12, Direct: true},
		{Name: "example.com/five", Version: "v5.0.1", Scope: "require", File: f, Line: 13},
		{Name: "example.com/two/cmd/gen", Scope: "tool", File: f, Line: 31, Direct: true},
		{Name: "example.com/app/cmd/own", Scope: "tool", File: f, Line: 33, Direct: true},
	}
	if !reflect.DeepEqual(got, want) {
		for i := range max(len(got), len(want)) {
			if i >= len(got) || i >= len(want) || got[i] != want[i] {
				t.Errorf("%d: got %+v", i, got[min(i, len(got)-1)])
			}
		}
	}
}

func TestGoMod_BrokenIsAnError(t *testing.T) {
	for name, src := range map[string]string{
		"a conflict":          "module m\n<<<<<<< HEAD\nrequire a.b/c v1.0.0\n=======\n",
		"no version":          "module m\nrequire a.b/secret\n",
		"a block without end": "module m\nrequire (\n\ta.b/c v1.0.0\n",
		"a half string":       "module m\nrequire \"a.b/c v1.0.0\n",
		"half a replace":      "module m\nreplace a.b/c =>\n",
		"another file":        "{\"name\": \"x\"}\n",
		"too large":           "module m\n" + strings.Repeat("// secret\n", mostManifest/10),
		"prose":               "hello secret world\n",
		"no module":           "require a.b/c v1.0.0\n",
		"an end of nothing":   ")\n",
	} {
		deps, err := GoMod("go.mod", []byte(src))
		if err == nil {
			t.Errorf("%s: read as %v", name, deps)
		} else if strings.Contains(err.Error(), "secret") || !strings.HasPrefix(err.Error(), "go.mod") {
			t.Errorf("%s: the error is %q", name, err)
		}
	}
	if deps, err := GoMod("go.mod", nil); len(deps) != 0 || err != nil {
		t.Errorf("nothing: %v, %v", deps, err)
	}
}

func TestGoMod_ManyLinesOfOneName(t *testing.T) {
	const n = 60_000
	src := "module m\n" + strings.Repeat("require a.b/c v1.0.0\n", n) + strings.Repeat("replace a.b/c => ./x\n", n-1) + "replace a.b/c v1.0.0 => ./y\n"
	started := time.Now()
	deps, err := GoMod("go.mod", []byte(src))
	if err != nil || len(deps) != n || deps[n-1].Version != "./y" {
		t.Errorf("%d, %v", len(deps), err)
	}
	if d := time.Since(started); d > 10*time.Second {
		t.Errorf("it took %v", d)
	}
	// And one line of many words.
	started = time.Now()
	_, err = GoMod("go.mod", []byte("module m\nexclude "+strings.Repeat("a ", mostManifest/2-20)))
	if d := time.Since(started); err != nil || d > 10*time.Second {
		t.Errorf("it took %v, %v", d, err)
	}
}

// The go command reads the module files of this repository the same way.
func TestGoMod_AsGoReadsIt(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	for _, dir := range []string{".", "llm", "patch", "protocol"} {
		file := filepath.Join("..", "..", dir, "go.mod")
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		deps, err := GoMod("go.mod", src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("go", "mod", "edit", "-json", file).Output()
		if err != nil {
			t.Fatal(err)
		}
		var mod struct {
			Require []struct {
				Path, Version string
				Indirect      bool
			}
			Replace []struct {
				Old, New struct{ Path, Version string }
			}
		}
		if err := json.Unmarshal(out, &mod); err != nil {
			t.Fatal(err)
		}
		for i, r := range mod.Require {
			for _, p := range mod.Replace {
				if p.Old.Path == r.Path {
					if r.Version = p.New.Version; r.Version == "" {
						r.Version = p.New.Path
					}
				}
			}
			if i >= len(deps) || deps[i].Name != r.Path || deps[i].Version != r.Version || deps[i].Direct == r.Indirect {
				t.Errorf("%s: %+v is not at %d", dir, r, i)
				continue
			}
			if line := strings.Split(string(src), "\n")[deps[i].Line-1]; !strings.Contains(line, r.Path) {
				t.Errorf("%s: %s is not on line %d", dir, r.Path, deps[i].Line)
			}
		}
		if len(deps) != len(mod.Require) {
			t.Errorf("%s: %d of %d", dir, len(deps), len(mod.Require))
		}
	}
}

func FuzzGoMod(f *testing.F) {
	f.Add([]byte("module m\nrequire (\n\ta v1 // indirect\n)\nreplace a => ./b\ntool a/b\n"))
	f.Fuzz(func(t *testing.T, src []byte) {
		deps, err := GoMod("go.mod", src)
		if err != nil && deps != nil {
			t.Error("both")
		}
		lines := strings.Count(string(src), "\n") + 1
		for _, d := range deps {
			if d.Name == "" || d.Line < 1 || d.Line > lines {
				t.Errorf("%+v", d)
			}
		}
	})
}
