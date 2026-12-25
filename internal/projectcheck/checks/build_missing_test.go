package checks

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The examples are made here: it takes many good imports before a bad one is
// believed, and folders like vendor and dist are in no repository.
func init() {
	example("build.missing", "fires", "go", missingWith(map[string]string{
		"go.mod":         missingGoMod,
		"cart/cart.go":   "package cart\n\nimport (\n\t\"example.com/shop/prices\"\n\t\"example.org/money\"\n)\n\nvar Sum money.Sum = prices.Zero\n",
		"cart/x_test.go": "package cart\n\nimport _ \"example.org/fake/v2\"\n",
	}))
	example("build.missing", "fires", "typescript", missingWith(map[string]string{
		"package.json": missingShop,
		"src/cart.ts":  "import { Sum } from 'money'\nimport { zero } from './prices'\n\nexport const sum: Sum = zero\n",
	}))
	example("build.missing", "silent", "go", missingWith(map[string]string{
		"go.mod":                       missingGoMod,
		"go.work":                      "go 1.24\n\nuse (\n\t.\n\t./tool\n)\n",
		"tool/go.mod":                  "module example.com/tool\n\ngo 1.24\n\nrequire example.org/flags v1.0.0\n",
		"tool/main.go":                 "package main\n\nimport (\n\t\"example.com/shop/build/plan\"\n\t\"example.org/flags\"\n)\n\nfunc main() { plan.Run(flags.All()) }\n",
		"build/plan/plan.go":           "package plan\n\nimport \"example.org/swapped/run\"\n\nfunc Run(all []string) { run.All(all) }\n",
		"cart/cart.go":                 "package cart\n\nimport (\n\t\"fmt\"\n\n\t\"example.org/had/money\"\n\t\"example.org/kept\"\n)\n\nfunc Print(s money.Sum) { fmt.Println(kept.Round(s)) }\n",
		"cart/gen.go":                  "//go:build ignore\n\npackage main\n\nimport _ \"example.org/generator\"\n",
		"vendor/example.org/kept/k.go": "package kept\n",
	}))
	example("build.missing", "silent", "typescript", missingWith(map[string]string{
		"package.json":    missingShop,
		"ui/package.json": `{"name": "@shop/ui", "main": "dist/ui.js"}`,
		"src/cart.ts":     "import { readFile } from 'node:fs/promises'\nimport path from 'path'\nimport had from 'had/list'\nimport { button } from '@shop/ui'\nimport Cart from './Cart.vue'\nimport { sum } from './sum'\n",
		"src/Cart.vue":    "<template></template>\n",
		"src/sum.ts":      "import built from '../dist/tables.js'\n\nexport const sum = built\n",
		"src/colour.ts":   "let colour\ntry {\n  colour = require('colours')\n} catch {\n  colour = null\n}\n",
		"dist/tables.js":  "module.exports = {}\n",
	}))
}

// missingSaid is each finding as "kind file subject", with a "?" before what a
// person has to look at.
func missingSaid(o rules.Outcome) []string {
	var said []string
	for _, f := range o.Findings {
		ask := ""
		if f.ByHand {
			ask = "?"
		}
		said = append(said, ask+f.Kind+" "+f.Places[0].File+" "+f.Subject)
	}
	return said
}

// missingWith adds to files as many good imports as it takes to trust the graph.
func missingWith(files map[string]string) map[string]string {
	all := map[string]string{}
	maps.Copy(all, files)
	for i := range 30 {
		if files["go.mod"] != "" {
			all[fmt.Sprintf("good/g%d.go", i)] = "package good\n\nimport _ \"example.com/shop/there\"\n"
			all["there/there.go"] = "package there\n"
		}
		all[fmt.Sprintf("good/g%d.ts", i)] = "import './g0'\n"
	}
	return all
}

const missingGoMod = "module example.com/shop\n\ngo 1.24\n\nrequire (\n\texample.org/had v1.2.0 // indirect\n\t\"example.org/quoted\" v1.0.0\n)\n\nrequire example.org/single/v2 v2.0.0\n\nreplace example.org/swapped => ../swapped\n"

func TestBuildMissing_Go(t *testing.T) {
	imports := func(path string) string { return "package a\n\nimport _ \"" + path + "\"\n" }
	for _, c := range []struct {
		what, path string
		more       map[string]string
		want       []string
	}{
		{"a module go.mod has not", "example.org/gone/list", nil, []string{"?missing_module go.mod example.org/gone/list"}},
		{"a module by nearly the name", "example.org/hadnt", nil, []string{"?missing_module go.mod example.org/hadnt"}},
		{"another major version", "example.org/single/v3", nil, []string{"?missing_module go.mod example.org/single/v3"}},
		{"a package of its own that is not there", "example.com/shop/gone", nil, []string{"?missing_file a/a.go gone"}},
		{"a folder without Go", "example.com/shop/docs", map[string]string{"docs/a.md": "# A\n"}, []string{"missing_file a/a.go example.com/shop/docs"}},

		{"a package of a module it has", "example.org/had/list", nil, nil},
		{"one in quotes", "example.org/quoted", nil, nil},
		{"one in a line of its own", "example.org/single/v2/x", nil, nil},
		{"one that is replaced", "example.org/swapped/x", nil, nil},
		{"the standard library", "net/http/httptest", nil, nil},
		{"cgo", "C", nil, nil},
		{"its own", "example.com/shop/there", nil, nil},
		{"one that was built", "example.com/shop/internal/build", map[string]string{"internal/build/b.go": "package build\n"}, nil},
		{"one in vendor", "example.org/kept", map[string]string{"vendor/example.org/kept/k.go": "package kept\n"}, nil},
		{"one a program will write", "example.com/shop/gen/pb", map[string]string{".gitignore": "gen/\n"}, []string{"?missing_file a/a.go gen/pb"}},
		{"a module inside with its own go.mod", "example.com/shop/tool", map[string]string{"tool/go.mod": "module example.com/shop/tool\n", "tool/t.go": "package tool\n"}, nil},
		{"a go.mod without a version", "example.org/gone", map[string]string{"go.mod": "module example.com/shop\n"}, []string{"?missing_module go.mod example.org/gone"}},
		{"before go 1.17", "example.org/gone", map[string]string{"go.mod": "module example.com/shop\n\ngo 1.16\n"}, []string{"?missing_module go.mod example.org/gone"}},
		{"a workspace that has it", "example.org/theirs", map[string]string{"go.work": "go 1.24\n\nuse (\n\t.\n\t./other // the other\n)\n", "other/go.mod": "module example.com/other\n\nrequire example.org/theirs v1.0.0\n"}, nil},
		{"a workspace Git does not have", "example.org/theirs", map[string]string{".gitignore": "go.work\n", "go.work": "use (\n\t.\n\t./other\n)\n", "other/go.mod": "module example.com/other\n\nrequire example.org/theirs v1.0.0\n"}, nil},
		{"a workspace that replaces it", "example.org/theirs", map[string]string{"go.work": "use .\nreplace example.org/theirs => ./theirs\n", "theirs/t.go": "package theirs\n"}, nil},
		{"a workspace that leads out", "example.org/theirs", map[string]string{"go.work": "use (\n\t.\n\t../outside\n)\n"}, nil},
	} {
		files := map[string]string{"go.mod": missingGoMod, "a/a.go": imports(c.path)}
		maps.Copy(files, c.more)
		if got := missingSaid(outcomeOf(t, registered(t, "build.missing"), missingWith(files))); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}

// Whether a file is built decides, not whether it is a test.
func TestBuildMissing_FilesOfABuild(t *testing.T) {
	const body = "package a\n\nimport _ \"example.org/gone\"\n"
	for name, want := range map[string]bool{
		"a/a_test.go": true, "a/a_windows.go": true, "tests/a.go": true, "a/a.pb.go": true,
		"testdata/a.go": false, "_old/a.go": false, ".hidden/a.go": false, "a/_gen.go": false, "a/.gen.go": false,
	} {
		o := outcomeOf(t, registered(t, "build.missing"), map[string]string{"go.mod": missingGoMod, name: body})
		if got := len(o.Findings) == 1; got != want {
			t.Errorf("%s: %+v", name, o)
		}
	}
	for tag, want := range map[string]bool{
		"//go:build windows": true, "//go:build !linux && cgo": true, "//go:build go1.21": true, "//go:build race": true,
		"//go:build ignore": false, "//go:build tools": false, "//go:build linux && integration": false, "// +build ignore": false,
	} {
		o := outcomeOf(t, registered(t, "build.missing"), map[string]string{"go.mod": missingGoMod, "a.go": tag + "\n\n" + body})
		if got := len(o.Findings) == 1; got != want {
			t.Errorf("%s: %+v", tag, o)
		}
	}
	if o := outcomeOf(t, registered(t, "build.missing"), map[string]string{"a.go": body}); len(o.Findings) != 0 {
		t.Errorf("without a go.mod: %+v", o)
	}
}

const missingShop = `{"name": "shop", "dependencies": {"had": "1", "@had/scoped": "1"}, "devDependencies": {"@types/typed": "1", "@types/an__other": "1"}, "peerDependencies": {"peer": "1"}}`

func TestBuildMissing_Scripts(t *testing.T) {
	for _, c := range []struct {
		what, src string
		more      map[string]string
		want      []string
	}{
		{"a file", "import './gone'", nil, []string{"missing_file a/a.ts ./gone"}},
		{"a file above", "export * from '../gone.js'", nil, []string{"missing_file a/a.ts ../gone.js"}},
		{"a package", "import x from 'gone/list'", nil, []string{"?missing_module package.json gone"}},
		{"a package twice", "import x from 'gone'\nimport y from 'gone/y'", nil, []string{"?missing_module package.json gone"}},
		{"a package with a scope", "const x = require('@gone/x')", nil, []string{"?missing_module package.json @gone/x"}},

		{"a package of a scope it has another of", "import '@had/other'", nil, []string{"?missing_module package.json @had/other"}},
		{"a package another's name begins with", "import 'ha'", nil, []string{"?missing_module package.json ha"}},
		{"one it has, beside another name that begins so", "import '@had/scoped'", map[string]string{"tsconfig.json": `{"compilerOptions": {"paths": {"@had/*": ["./src/*"]}}}`}, nil},
		{"one it has, where others of the scope are its own", "import '@had/ui'\nimport '@had/scoped'", map[string]string{"packages/ui/package.json": `{"name": "@had/ui"}`, "packages/ui/index.ts": "export {}\n"}, nil},
		{"a name by settings that are elsewhere", "import '@far/x'", map[string]string{"tsconfig.json": `{"extends": "./config/base.json"}`, "config/base.json": `{"compilerOptions": {"baseUrl": "..", "paths": {"@far/*": ["src/*"]}}}`}, []string{"?missing_file a/a.ts src/"}},
		{"those it has", "import 'had'\nimport 'had/list'\nimport '@had/scoped/x'\nimport 'peer'\nimport type { T } from 'typed'\nimport '@an/other'", nil, nil},
		{"those of Node", "import 'fs'\nimport 'node:test'\nimport 'fs/promises'\nimport 'path/posix'", nil, nil},
		{"itself", "import 'shop'", nil, nil},
		{"another of the workspace", "import '@shop/ui/dist/x'", map[string]string{"ui/package.json": `{"name": "@shop/ui"}`}, nil},
		{"one further up", "import 'up'", map[string]string{"a/package.json": `{"dependencies": {}}`, "package.json": `{"dependencies": {"up": "1"}}`}, nil},
		{"one of another part", "import 'up'", map[string]string{"b/package.json": `{"dependencies": {"up": "1"}}`}, []string{"?missing_module package.json up"}},
		{"what a loader reads", "import 'virtual:pwa'\nimport 'https://x.example/a.js'\nimport 'raw-loader!./x'", nil, nil},
		{"tried", "let x\ntry { x = require('gone') } catch { x = null }", nil, nil},
		{"tried and not only", "try { require('gone') } catch { }\nrequire('gone')", nil, []string{"?missing_module package.json gone"}},
		{"caught", "import('gone').catch(() => null)", nil, nil},
		{"declared", "import 'gone'", map[string]string{"types.d.ts": "declare module 'gone' {\n  export const x: number\n}\n"}, nil},
		{"one a bundler has by another name", "import 'gone'", map[string]string{"vite.config.ts": "export default { resolve: { alias: { gone: './a/x' } } }\n"}, []string{"?missing_module package.json gone"}},
		{"one jest has by another name", "import 'gone'", map[string]string{"package.json": `{"jest": {"moduleNameMapper": {"^gone$": "x"}}}`}, []string{"?missing_module package.json gone"}},
		{"one that is only installed", "import 'gone'", map[string]string{"node_modules/gone/package.json": "{}"}, []string{"?missing_module package.json gone"}},
		{"a folder of the project", "import 'parts/x'", map[string]string{"src/parts/y.ts": "export {}\n"}, []string{"?missing_module package.json parts"}},
		{"Deno", "import 'gone'", map[string]string{"deno.json": "{}"}, nil},

		{"one there is only a test of", "import x from './x'", map[string]string{"a/x.test.ts": "export {}\n"}, []string{"missing_file a/a.ts ./x"}},
		{"a component", "import x from './x.vue'\nimport y from './y'", map[string]string{"a/x.vue": "<a/>\n", "a/y.svelte": "<a/>\n"}, nil},
		{"one for a system", "import x from './x'", map[string]string{"a/x.ios.tsx": "export {}\n", "a/x.android.tsx": "export {}\n"}, nil},
		{"what a build makes", "import x from '../dist/x'", nil, []string{"?missing_file a/a.ts dist/"}},
		{"what was built", "import x from '../dist/x'", map[string]string{"dist/x.js": "x\n"}, nil},
		{"what Git leaves out", "import x from './client'", map[string]string{".gitignore": "client\n"}, []string{"?missing_file a/a.ts a/client"}},
		{"what may be the source, or what is made of it", "import x from './client'\nimport y from './y.js'", map[string]string{".gitignore": "*.js\n"}, []string{"?missing_file a/a.ts a/client", "?missing_file a/a.ts a/y.js"}},
		{"a file called as folders of builds are", "import type { T } from './types'\nimport './lib/x'", nil, []string{"missing_file a/a.ts ./types", "?missing_file a/a.ts a/lib/"}},
		{"what a framework writes", "import type { T } from './$types'", nil, nil},
		{"out of the project", "import x from '../../x'", nil, nil},

		{"another name for a folder, and no settings", "import x from '@/x'\nimport y from '@/y'", nil, []string{"?missing_file package.json @/"}},
		{"another name for a folder", "import { b } from '@/b'\nimport x from '@/x'", map[string]string{"tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`, "src/b.ts": "export const b = 1\n"}, []string{"?missing_file a/a.ts src/x"}},
		{"another name, of a part it refers to", "import x from '@app/x'", map[string]string{"tsconfig.json": `{"references": [{"path": "./tsconfig.app.json"}]}`, "tsconfig.app.json": `{"compilerOptions": {"paths": {"@app/*": ["./src/*"]}}}`}, []string{"?missing_file a/a.ts src/"}},
		{"one that is there", "import x from '@/x'", map[string]string{"tsconfig.json": `{"references": [{"path": "./tsconfig.app.json"}]}`, "tsconfig.app.json": "{\n  // names\n  \"compilerOptions\": {\"baseUrl\": \"src\", \"paths\": {\"@/*\": [\"./*\"],},}\n}", "src/x.vue": "<a/>\n"}, nil},
		{"another name, with the stroke in what it stands for", "import x from '@/a/x'\nimport y from '@/a/y'\nimport '@/a/../..'", map[string]string{"tsconfig.json": `{"compilerOptions": {"paths": {"@*": ["./*"]}}}`, "a/x.vue": "<a/>\n"}, []string{"?missing_file a/a.ts a/y"}},
		{"another name, by a setting not made out", "import x from '@app/x'", map[string]string{"vite.config.ts": "export default { alias: { '@app': dir('src') } }\n"}, []string{"?missing_module package.json @app/x"}},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"package.json": missingShop, "a/a.ts": c.src + "\n"}
			maps.Copy(files, c.more)
			if got := missingSaid(outcomeOf(t, registered(t, "build.missing"), missingWith(files))); !slices.Equal(got, c.want) {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
	if o := outcomeOf(t, registered(t, "build.missing"), map[string]string{"a.ts": "import 'gone'\n"}); len(o.Findings) != 0 {
		t.Errorf("without a package.json: %+v", o)
	}
	if got := missingSaid(outcomeOf(t, registered(t, "build.missing"), missingWith(map[string]string{"package.json": missingShop, "a.test.ts": "import 'gone'\n"}))); !slices.Equal(got, []string{"?missing_module package.json gone"}) {
		t.Errorf("a test: %q", got)
	}
}

// Where the graph links little, a miss is more likely the graph's own.
func TestBuildMissing_WhereTheGraphSeesLittle(t *testing.T) {
	o := outcomeOf(t, registered(t, "build.missing"), map[string]string{"package.json": missingShop, "a.ts": "import './b'\nimport './gone'\nimport 'nowhere'\n", "b.ts": "export {}\n"})
	if got := missingSaid(o); !slices.Equal(got, []string{"?missing_file a.ts gone", "?missing_module package.json nowhere"}) || o.Partial == "" {
		t.Errorf("%q, partial %q", got, o.Partial)
	}
}

// What the check finds itself, by settings the graph does not read, is found.
func TestBuildMissing_CountsWhatItFindsItself(t *testing.T) {
	files := map[string]string{"package.json": missingShop, "tsconfig.json": `{"references": [{"path": "./tsconfig.app.json"}]}`, "tsconfig.app.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`, "src/x.ts": "export {}\n", "src/gone.ts": "import '@/nowhere'\n"}
	for i := range 12 {
		files[fmt.Sprintf("src/a%d.ts", i)] = "import '@/x'\n"
	}
	o := outcomeOf(t, registered(t, "build.missing"), files)
	if got := missingSaid(o); !slices.Equal(got, []string{"?missing_file src/gone.ts src/nowhere"}) || o.Partial != "" {
		t.Errorf("%q, partial %q", got, o.Partial)
	}
}

// A setting nobody can look at, or make anything of, could have the module.
func TestBuildMissing_IsKeptBackForItsSettings(t *testing.T) {
	const half = `{"name": "shop", "dependencies": {`
	gone, ts := "package a\n\nimport _ \"example.org/gone\"\n", "import 'gone'\n"
	for _, c := range []struct {
		what   string
		files  map[string]string
		hidden string
		found  int
	}{
		{"all seen", map[string]string{"go.mod": missingGoMod, "a/a.go": gone, "package.json": missingShop, "a/a.ts": ts}, "", 2},
		{"go.mod", map[string]string{"go.mod": missingGoMod, "a/a.go": gone}, "go.mod", 0},
		{"a go.mod nearer to it", map[string]string{"go.mod": missingGoMod, "a/go.mod": "module example.com/a\n", "a/a.go": gone}, "a/go.mod", 0},
		{"go.work", map[string]string{"go.mod": missingGoMod, "go.work": "use .\n", "a/a.go": gone}, "go.work", 0},
		{"package.json", map[string]string{"package.json": missingShop, "a/a.ts": ts}, "package.json", 0},
		{"one of two", map[string]string{"package.json": missingShop, "a/package.json": "{}", "a/a.ts": ts}, "package.json", 0},
		{"tsconfig.json", map[string]string{"package.json": missingShop, "tsconfig.json": "{}", "a/a.ts": ts}, "tsconfig.json", 0},
		{"the settings of another part", map[string]string{"package.json": missingShop, "b/tsconfig.json": "{}", "b/package.json": "{}", "a/a.ts": ts}, "b/tsconfig.json", 1},
		{"half a package.json", map[string]string{"package.json": missingShop, "a/package.json": half, "a/a.ts": ts}, "", 0},
	} {
		p := projectOf(t, c.files)
		o := runOn(t, registered(t, "build.missing"), p)
		if c.hidden != "" {
			o = withHidden(t, registered(t, "build.missing"), p, c.hidden)
		}
		if len(o.Findings) != c.found {
			t.Errorf("%s: %+v", c.what, o)
		}
		if c.found == 0 && len(o.Unseen) == 0 {
			t.Errorf("%s: nothing says that not all was looked at: %+v", c.what, o)
		}
	}
}
