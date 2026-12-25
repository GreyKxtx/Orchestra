package checks

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// FuzzBuildMissing looks at settings, sources and names of imports that are
// anything at all.
//
//	go test ./internal/projectcheck/checks -run '^$' -fuzz FuzzBuildMissing -fuzztime 30s
func FuzzBuildMissing(f *testing.F) {
	f.Add(missingGoMod, "//go:build ignore\n\npackage a\n\nimport _ \"example.org/gone\"\n", "example.org/gone")
	f.Add("module (\nrequire (\nx\n)\nreplace a => ../b\ngo 1\nuse", "package a // +build x", "a/b/")
	f.Add(missingShop, "try { require('gone') } catch {}\nimport('x').catch()\ndeclare module 'a*b' {}\n", "@gone/x")
	f.Add(`{"imports": 1, "dependencies": ["a"], "compilerOptions": {"baseUrl": "..", "paths": {"@/*": ["./*", "/"]}}}`, "export * from ''\nrequire()\nfunction (require, a) {}", "@/x/../..")
	f.Add(`{"paths": {"@*": ["./*"]}}`, "0", "@/x/..")
	f.Add("{\"outDir\": \"a/../..\", \"rootDirs\": [\"*\"], \"x\": \"-o \\\\ /\"}\n[submodule]\npath = ./\n", "//go:generate x\npackage a", "./gone")
	f.Fuzz(func(t *testing.T, settings, src, raw string) {
		if len(settings)+len(src)+len(raw) > 20000 {
			return
		}
		files := map[string]string{"go.mod": settings, "go.work": settings, "package.json": settings, "tsconfig.json": settings, ".gitmodules": settings, "Makefile": settings, "a/a.go": src, "a/a.ts": src}
		p := &rules.Project{Gone: []string{raw, "a/gone.ts"}, Read: func(name string) ([]byte, bool) { src, ok := files[name]; return []byte(src), ok }}
		for name := range files {
			p.Files = append(p.Files, rules.FileInfo{Path: name, Language: map[string]string{"a/a.go": "go", "a/a.ts": "typescript"}[name], Lines: 1})
		}
		meant := []string{raw, "a/" + raw}
		for _, state := range []ckg.ImportState{ckg.ImportExternal, ckg.ImportUnresolved} {
			p.Imports = append(p.Imports,
				ckg.ImportLink{Import: ckg.Import{Line: 1, Raw: raw}, File: "a/a.go", Language: "go", State: state},
				ckg.ImportLink{Import: ckg.Import{Line: 1, Raw: raw}, File: "a/a.ts", Language: "typescript", State: state, Meant: meant})
		}
		results, err := rules.RunOnly(context.Background(), p, registered(t, "build.missing"))
		if err != nil {
			t.Fatal(err)
		}
		if o := results[0].Outcome; o.State == rules.StateFailed || strings.Contains(o.Why, "panic") {
			t.Errorf("%s\n%q\n%q\n%q", o.Why, settings, src, raw)
		}
	})
}
