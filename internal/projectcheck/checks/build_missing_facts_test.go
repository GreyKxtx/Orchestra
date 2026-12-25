package checks

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// missingFacts are the findings the check is certain of.
func missingFacts(o rules.Outcome) []string {
	return slices.DeleteFunc(missingSaid(o), func(s string) bool { return strings.HasPrefix(s, "?") })
}

// What a framework, a setting or a build provides is no fact, however it is
// said and whether or not the check has heard of the tool.
func TestBuildMissing_WhatSomethingProvidesIsNoFact(t *testing.T) {
	const goModule = "module example.com/shop\n\ngo 1.24\n"
	pkg := func(name string) string { return "package a\n\nimport _ \"" + name + "\"\n" }
	for what, files := range map[string]map[string]string{
		"a framework's name":            {"a/a.ts": "import '@docusaurus/Link'", "package.json": `{"dependencies": {"@docusaurus/core": "3"}}`},
		"packages of another tool":      {"a/a.ts": "import 'meteor/meteor'", ".meteor/packages": "meteor-base\n"},
		"names of a source package":     {"a/a.ts": "import '@ember/component'", "package.json": `{"devDependencies": {"ember-source": "5"}}`},
		"names of a program":            {"a/a.ts": "import 'k6/http'"},
		"an importmap":                  {"a/a.ts": "import 'three'", "index.html": `<script type="importmap">{"imports": {"three": "/three.js"}}</script>`},
		"an alias of a bundler below":   {"a/a.ts": "import 'utils'", "build/webpack.base.conf.js": "module.exports = { resolve: { alias: { utils: '../src/u' } } }\n"},
		"an alias in a file of its own": {"a/a.ts": "import 'utils'", "config/aliases.js": "export default { 'utils': './src/u' }\n"},
		"an alias of a storybook":       {"a/a.ts": "import 'utils'", ".storybook/main.ts": "export default { alias: { 'utils': '../src/u' } }\n"},
		"a package.yaml":                {"a/a.ts": "import 'gone'", "a/package.yaml": "dependencies:\n  gone: 1\n"},
		"a package that another brings": {"a/a.ts": "import '@jest/globals'\nimport type { Node } from 'estree'", "package.json": `{"devDependencies": {"jest": "30"}}`},

		"Git leaves out the very name":      {"a/a.ts": "import './parser.js'", ".gitignore": "/a/parser.js\n"},
		"or that with another ending":       {"a/a.ts": "import './parser'", ".gitignore": "parser.cjs\n"},
		"or all of the ending":              {"a/a.ts": "import './parser.js'", ".gitignore": "*.js\n"},
		"or all of it, with no ending said": {"a/a.ts": "import './parser'", ".gitignore": "*.js\n"},
		"or what is in the folder":          {"a/a.ts": "import '../gen/client'", ".gitignore": "gen/*\n!gen/.gitkeep\n", "gen/.gitkeep": ""},
		"go: Git leaves out what is in it":  {"go.mod": goModule, "a/a.go": pkg("example.com/shop/gen"), ".gitignore": "/gen/*\n!/gen/.gitkeep\n", "gen/.gitkeep": ""},
		"go: or only the Go":                {"go.mod": goModule, "a/a.go": pkg("example.com/shop/mocks"), ".gitignore": "mocks/*.go\n", "mocks/README.md": "made\n"},
		"outDir":                            {"a/a.ts": "import '../lib/index.js'", "tsconfig.json": `{"compilerOptions": {"outDir": "./lib"}}`},
		"outDir with something in it":       {"a/a.ts": "import '../lib/more.js'", "tsconfig.json": `{"compilerOptions": {"outDir": "./lib"}}`, "lib/index.ts": "export {}\n"},
		"main":                              {"a/a.ts": "import '../lib/index.js'", "package.json": `{"main": "lib/index.js"}`, "lib/a.md": "a"},
		"wasm-pack":                         {"a/a.ts": "import '../pkg/app.js'", "Cargo.toml": "[package]\nname = \"app\"\n"},
		"a name that says so":               {"a/a.ts": "import './routeTree.gen'\nimport './api.generated'"},
		"an output of a command":            {"a/a.ts": "import './client'", "Makefile": "api:\n\ttool --out a/client\n"},
		"a script that writes":              {"a/a.ts": "import './version'", "scripts/stamp.mjs": "import fs from 'fs'\nfs.writeFileSync('a/version.ts', '')\n"},
		"a generator that does not say":     {"a/a.ts": "import './client'", "package.json": `{"scripts": {"prepare": "openapi-codegen"}}`},
		"the browser field":                 {"a/a.ts": "import './node'", "package.json": `{"browser": {"./a/node.js": "./a/web.js"}}`},
		"a mock that is virtual":            {"a/a.test.ts": "import x from './ghost'\njest.mock('./ghost', () => 1, { virtual: true })"},
		"an error that is silenced":         {"a/a.ts": "// @ts-ignore\nimport './ghost'"},
		"a submodule":                       {"a/a.ts": "import '../third/lib/x'", ".gitmodules": "[submodule \"lib\"]\n\tpath = third/lib\n"},
		"a submodule with a file of ours":   {"a/a.ts": "import '../third/lib/x'", ".gitmodules": "[submodule \"lib\"]\n\tpath = third/lib\n", "third/lib/y.ts": "export {}\n"},
		"other letters":                     {"a/a.ts": "import './Cart'\nimport '../Parts/x'", "a/cart.ts": "export {}\n", "parts/x.ts": "export {}\n"},
		"a folder without an index":         {"a/a.ts": "import './Button'", "a/Button/Button.tsx": "export {}\n"},
		"folders laid over each other":      {"a/a.ts": "import './x'", "tsconfig.base.json": `{"compilerOptions": {"rootDirs": ["a", "b"]}}`},
		"baseUrl of another file":           {"a/a.ts": "import '@/x.vue'\nimport '@/y'", "tsconfig.base.json": `{"compilerOptions": {"baseUrl": "src"}}`, "tsconfig.json": `{"extends": "./tsconfig.base.json", "compilerOptions": {"paths": {"@/*": ["./*"]}}}`, "src/x.vue": "<a/>\n"},
		"a comment in tsconfig":             {"a/a.ts": "import '@/x.vue'\nimport '@/y'", "tsconfig.json": "{\"compilerOptions\": {\n// \"baseUrl\": \"old\",\n\"baseUrl\": \"src\", \"paths\": {\"@/*\": [\"./*\"]}}}", "src/x.vue": "<a/>\n"},
		"a tsconfig for other files":        {"a/a.ts": "import '@/x.vue'", "tsconfig.test.json": `{"compilerOptions": {"paths": {"@/*": ["./test/*"]}}}`, "vite.config.ts": "export default { alias: { '@': '/src' } }\n", "src/x.vue": "<a/>\n"},
		"go: the output of go:generate":     {"go.mod": goModule, "a/a.go": pkg("example.com/shop/mocks"), "s/s.go": "package s\n\n//go:generate mockgen -source=s.go -destination=../mocks/s.go\n"},
		"go: with the folder there":         {"go.mod": goModule, "a/a.go": pkg("example.com/shop/mocks"), "mocks/README.md": "made\n", "s/s.go": "//go:build ignore\n\npackage s\n\n//go:generate something\n"},
		"go: buf":                           {"go.mod": goModule, "a/a.go": pkg("example.com/shop/api/v1"), "buf.gen.yaml": "plugins:\n  - out: api\n"},
		"go: a source of something":         {"go.mod": goModule, "a/a.go": pkg("example.com/shop/api"), "api/a.proto": "syntax = \"proto3\";\n"},
		"go: a submodule":                   {"go.mod": goModule, "a/a.go": pkg("example.com/shop/third/lib"), ".gitmodules": "[submodule \"lib\"]\n\tpath = third/lib\n", "third/lib/README.md": "x"},
		"go: a module of a require(":        {"go.mod": goModule + "\nrequire(\n\texample.org/gone v1.0.0\n)\n", "a/a.go": pkg("example.org/gone")},
		"go: a workspace above":             {"go.mod": goModule, "go.work": "go 1.24\n\nuse .\n", "a/a.go": pkg("example.com/shop/docs"), "docs/a.md": "a"},
		"go: no folder":                     {"go.mod": goModule, "a/a.go": pkg("example.com/shop/lost")},
		"go: a module nobody requires":      {"go.mod": goModule, "a/a.go": pkg("example.org/gone")},
		"a package that is nowhere at all":  {"a/a.ts": "import 'gone'"},
		"an alias that leads to nothing":    {"a/a.ts": "import '@/gone'", "tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./a/*"]}}}`},
		"a folder that is not there at all": {"a/a.ts": "import '../gone/x'"},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			all := map[string]string{"package.json": missingShop}
			maps.Copy(all, files)
			if o := outcomeOf(t, registered(t, "build.missing"), missingWith(all)); len(missingFacts(o)) > 0 || o.State != rules.StateDone {
				t.Errorf("%q", missingSaid(o))
			}
		})
	}
}

// But a person is told of each.
func TestBuildMissing_WhatIsAlmostThereIsTold(t *testing.T) {
	o := outcomeOf(t, registered(t, "build.missing"), missingWith(map[string]string{"package.json": missingShop, "a/cart.ts": "export {}\n", "parts/x.ts": "export {}\n", "a/Button/Button.tsx": "export {}\n",
		"a/a.ts": "import './Cart'\nimport '../Parts/x'\nimport './Button'\nimport './parser'\n", ".gitignore": "*.js\n"}))
	for subject, why := range map[string]string{"a/Cart": "there is a/cart", "Parts/": "there is parts", "a/Button": "without an index", "a/parser": "Git leaves it out"} {
		if !slices.ContainsFunc(o.Findings, func(f arch.Finding) bool { return f.ByHand && f.Subject == subject && strings.Contains(f.Note, why) }) {
			t.Errorf("%s is not told with %q: %+v", subject, why, o.Findings)
		}
	}
	if len(o.Findings) != 4 {
		t.Errorf("%q", missingSaid(o))
	}
}

// Whether the packages are installed says nothing of the project itself.
func TestBuildMissing_InstalledOrNotIsTheSame(t *testing.T) {
	files := missingWith(map[string]string{"package.json": missingShop, "a/a.ts": "import 'gone'\nimport '@gone/x/y'\n"})
	want := []string{"?missing_module package.json @gone/x", "?missing_module package.json gone"}
	for _, with := range []map[string]string{{}, {"node_modules/gone/package.json": "{}", "node_modules/@gone/x/package.json": "{}", "node_modules/more/package.json": "{}"}} {
		maps.Copy(files, with)
		if got := missingSaid(outcomeOf(t, registered(t, "build.missing"), files)); !slices.Equal(got, want) {
			t.Errorf("with %d installed: %q", len(with), got)
		}
	}
}

// These are missing, and nothing says otherwise.
func TestBuildMissing_WhatIsCertain(t *testing.T) {
	const goModule = "module example.com/shop\n\ngo 1.24\n"
	for what, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"beside it":                 {map[string]string{"a/a.ts": "import './gone'"}, []string{"missing_file a/a.ts ./gone"}},
		"with an ending":            {map[string]string{"a/a.ts": "import './gone.js'"}, []string{"missing_file a/a.ts ./gone.js"}},
		"above it":                  {map[string]string{"a/b/a.ts": "export * from '../gone'", "a/c.ts": "export {}\n"}, []string{"missing_file a/b/a.ts ../gone"}},
		"in a folder that has more": {map[string]string{"a/a.ts": "import '../b/gone'", "b/b.ts": "export {}\n"}, []string{"missing_file a/a.ts ../b/gone"}},
		"in two files":              {map[string]string{"a/a.ts": "import './gone'", "a/b.ts": "const x = require('./gone')"}, []string{"missing_file a/a.ts ./gone", "missing_file a/b.ts ./gone"}},
		"beside its test":           {map[string]string{"a/a.ts": "import './gone'", "a/gone.test.ts": "export {}\n"}, []string{"missing_file a/a.ts ./gone"}},
		"with settings that name others": {map[string]string{"a/a.ts": "import './gone'", "tsconfig.json": `{"compilerOptions": {"outDir": "dist", "types": ["node"]}, "include": ["a", "src/**/*.ts"]}`,
			"package.json": `{"main": "dist/index.js", "scripts": {"build": "tsc", "test": "vitest run a"}}`, ".gitignore": "dist\nnode_modules\n*.log\n"}, []string{"missing_file a/a.ts ./gone"}},
		"go: a folder without Go": {map[string]string{"go.mod": goModule, "a/a.go": "package a\n\nimport _ \"example.com/shop/docs\"\n", "docs/a.md": "a"}, []string{"missing_file a/a.go example.com/shop/docs"}},
		"go: the module itself":   {map[string]string{"go.mod": goModule, "README.md": "a", "a/a.go": "package a\n\nimport _ \"example.com/shop/deep\"\n", "deep/er/x.go": "package er\n"}, []string{"missing_file a/a.go example.com/shop/deep"}},
	} {
		all := map[string]string{"package.json": missingShop}
		maps.Copy(all, c.files)
		if o := outcomeOf(t, registered(t, "build.missing"), missingWith(all)); !slices.Equal(missingFacts(o), c.want) {
			t.Errorf("%s: %q, want %q; %+v", what, missingFacts(o), c.want, o.Findings)
		}
	}
}

// What this change deleted is missing for whoever still imports it, though the
// disk has it until the change is applied.
func TestBuildMissing_WhatThisChangeTookAway(t *testing.T) {
	p := projectOf(t, missingWith(map[string]string{
		"package.json": missingShop, "tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`, "go.mod": "module example.com/shop\n\ngo 1.24\n", ".gitignore": "made\n*.js\n!src/kept.js\n",
		"src/sum.ts": "export {}\n", "src/list/index.ts": "export {}\n", "src/kept.ts": "export {}\n", "src/kept.js": "x\n", "made/x.js": "x\n", "sum/sum.go": "package sum\n",
		"a/a.ts": "import '../src/sum'\nimport '@/sum'\nimport '../src/list'\nimport '../src/kept'\nimport '../made/x'\n",
		"a/a.go": "package a\n\nimport _ \"example.com/shop/sum\"\n",
	}))
	if o := runOn(t, registered(t, "build.missing"), p); len(o.Findings) != 0 {
		t.Fatalf("before the change: %q", missingSaid(o))
	}
	p.Gone = []string{"src/sum.ts", "src/list/index.ts", "src/kept.js", "sum/sum.go", "made/x.js"}
	p.Files = slices.DeleteFunc(p.Files, func(f rules.FileInfo) bool { return slices.Contains(p.Gone, f.Path) })
	for i, l := range p.Imports { // as the graph has it with the change
		if slices.Contains(p.Gone, l.Target) || l.Target == "sum" {
			p.Imports[i].State, p.Imports[i].Target = ckg.ImportUnresolved, ""
			if l.Raw == "@/sum" {
				p.Imports[i].Meant = []string{"src/sum"}
			}
		}
	}
	want := []string{"missing_file a/a.go example.com/shop/sum", "missing_file a/a.ts ../src/list", "missing_file a/a.ts ../src/sum", "missing_file a/a.ts @/sum"}
	o := runOn(t, registered(t, "build.missing"), p)
	got := missingFacts(o)
	if slices.Sort(got); !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q; %+v", got, want, o)
	}
}

// A part of a repository opened by itself has settings above that no one sees.
func TestBuildMissing_APartOfARepository(t *testing.T) {
	files := missingWith(map[string]string{"package.json": missingShop, "go.mod": missingGoMod, "docs/a.md": "a",
		"a/a.ts": "import 'up'\nimport './gone'\n", "a/a.go": "package a\n\nimport (\n\t_ \"example.com/lib\"\n\t_ \"example.com/shop/docs\"\n)\n"})
	inner := map[string]string{}
	for name, src := range files {
		inner["app/"+name] = src
	}
	maps.Copy(inner, map[string]string{".git/HEAD": "x", "go.work": "use (\n\t./app\n\t./lib\n)\n", "package.json": `{"workspaces": ["app"], "dependencies": {"up": "1"}}`})
	p := projectOf(t, inner)
	part := readProject(t, filepath.Join(p.Root, "app"))
	o := runOn(t, registered(t, "build.missing"), part)
	if got := missingSaid(o); !slices.Equal(got, []string{"?missing_file a/a.go docs", "?missing_file a/a.ts a/gone"}) {
		t.Errorf("%q", got)
	}
	for _, why := range []string{"go.work", "package.json"} {
		if !strings.Contains(o.Partial, "a "+why+" lies above the opened folder") {
			t.Errorf("%s: %q", why, o.Partial)
		}
	}
}

// Behind a link lies what nobody here may look at: there, for all one knows.
func TestBuildMissing_AFolderThatIsALink(t *testing.T) {
	p := projectOf(t, missingWith(map[string]string{"package.json": missingShop, "go.mod": "module example.com/shop\n\ngo 1.24\n",
		"a/a.ts": "import '../shared/x'\nimport '../shared/deep/x'\nimport '../shared'\n", "a/a.go": "package a\n\nimport _ \"example.com/shop/shared/x\"\n"}))
	out, link := t.TempDir(), filepath.Join(p.Root, "shared")
	if err := os.Symlink(out, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		if said, err := exec.Command("cmd", "/c", "mklink", "/J", link, out).CombinedOutput(); err != nil {
			t.Skipf("no junction: %s", said)
		}
	}
	o := runOn(t, registered(t, "build.missing"), p)
	if len(o.Findings) != 0 || !strings.Contains(o.Partial, "folders that lead elsewhere") {
		t.Errorf("%q, partial %q", missingSaid(o), o.Partial)
	}
}

// A person is asked once for each thing, and not for more than one can read.
func TestBuildMissing_TheListIsShort(t *testing.T) {
	files := map[string]string{"package.json": missingShop}
	for i := range 40 {
		files[fmt.Sprintf("a/a%d.ts", i)] = fmt.Sprintf("import '../gen/x%d'\nimport 'gone'\nimport 'one%d'\n", i, i)
	}
	o := outcomeOf(t, registered(t, "build.missing"), files)
	if len(o.Findings) != missingMost || !strings.Contains(o.Partial, "22 more names") {
		t.Errorf("%d findings, partial %q", len(o.Findings), o.Partial)
	}
	said := missingSaid(o)
	if !slices.Contains(said, "?missing_file a/a0.ts gen/") || !slices.Contains(said, "?missing_module package.json gone") {
		t.Errorf("%q", said)
	}
	if note := o.Findings[slices.Index(said, "?missing_module package.json gone")].Note; !strings.Contains(note, "imported in 40 files") {
		t.Errorf("%q", note)
	}
}

// missingLong is a project of n files with imports of their own that lead
// nowhere, and settings of as many lines.
func missingLong(n int) *rules.Project {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "    \"name%d\": \"src/deep/part%d/index.ts\",\n", i, i)
	}
	settings := map[string]string{"package.json": "{\"scripts\": {\n" + b.String() + "\"end\": \"\"}}", "tsconfig.json": "{" + b.String() + "}"}
	p := &rules.Project{Read: func(name string) ([]byte, bool) { src, ok := settings[name]; return []byte(src), ok }}
	for name := range settings {
		p.Files = append(p.Files, rules.FileInfo{Path: name})
	}
	for i := range n {
		file := fmt.Sprintf("a/a%d.ts", i)
		p.Files = append(p.Files, rules.FileInfo{Path: file, Language: "typescript", Lines: 1})
		for _, raw := range []string{fmt.Sprintf("gone%d", i), fmt.Sprintf("@/gone/of/some/depth/%d", i), fmt.Sprintf("./gone/%d", i)} {
			l := ckg.ImportLink{File: file, Language: "typescript", State: ckg.ImportUnresolved}
			l.Line, l.Raw = 1, raw
			p.Imports = append(p.Imports, l)
		}
	}
	return p
}

// The work is counted, not timed: words of the settings, places looked at.
func TestBuildMissing_TheWorkGrowsWithTheLength(t *testing.T) {
	work := func(n int) int {
		p := missingLong(n)
		p.Root = t.TempDir()
		if err := os.Mkdir(filepath.Join(p.Root, "a"), 0o755); err != nil {
			t.Fatal(err)
		}
		var got []rules.Got
		for _, f := range p.Files {
			if f.Language != "" {
				got = append(got, rules.Got{Path: f.Path, Fact: missingFile{}})
			}
		}
		m := missingOf(p, got)
		if o := m.outcome(); len(o.Findings) == 0 {
			t.Fatalf("nothing is found: %+v", o)
		}
		return m.work
	}
	small, large := work(500), work(4000)
	if small < 1000 || large > 9*small {
		t.Errorf("%d steps for 500, %d for 4000", small, large)
	}
}

// The last step hears a cancel, wherever it is.
func TestBuildMissing_IsLeftWhenCancelled(t *testing.T) {
	p := missingLong(4000)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	read, after := p.Read, 0
	p.Read = func(name string) ([]byte, bool) {
		if name == "package.json" || name == "tsconfig.json" {
			if ctx.Err() != nil {
				after++
			}
			cancel()
			return read(name)
		}
		return []byte("export {}\n"), true
	}
	if _, err := rules.RunOnly(ctx, p, registered(t, "build.missing")); !errors.Is(err, context.Canceled) || after > 0 {
		t.Errorf("%v, %d more files read", err, after)
	}
}
