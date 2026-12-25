package ckg

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
)

// Each way to import in TypeScript and JavaScript is seen in every kind of
// file it is legal in, and leads to its file.
func TestScriptImports_EveryForm(t *testing.T) {
	const (
		all    = ".ts .tsx .js .mjs .cjs .jsx .mts .cts"
		common = ".ts .tsx .js .cjs .jsx .cts" // CommonJS
		module = ".ts .tsx .js .mjs .jsx .mts"
		typed  = ".ts .tsx .mts .cts"
	)
	for _, c := range []struct{ exts, src, want string }{
		{module, `import b from "./b"`, "1 ./b"},
		{module, `export * from "./b"`, "1 ./b"},
		{all, `import("./b")`, "1 ./b lazy"},
		{all, "import(`./b`)", "1 ./b lazy"},
		{all, `const f = () => import(/* webpackChunkName: "a" */ "./b")`, "1 ./b lazy"},
		{all, "import(\n// webpackPrefetch: true\n/* and \"./c\" */ './b' /* after */)", "1 ./b lazy"},
		{all, "import(/* a */ `./b`, { with: { type: 'x' } })", "1 ./b lazy"},
		{common, `const b = require("./b")`, "1 ./b"},
		{common, "const b = require(`./b`)", "1 ./b"},
		{common, `const b = require(/* "./c" */ "./b" /* d */)`, "1 ./b"},
		{common, "function f() { return require(/* a */ `./b`) }", "1 ./b lazy"},
		{typed, `import k = require("./b")`, "1 ./b"},
		{typed, `import k = require(/* a */ "./b")`, "1 ./b"},
		{typed, `import type k = require("./b")`, "1 ./b type"},
		{typed, "const a = 1\nexport import k = require(\"./b\");\nexport const z = 1", "2 ./b"},
		{typed, `export import k = require(/* a */ './b')`, "1 ./b"},
		{typed, `export import type k = require("./b")`, "1 ./b type"},
	} {
		for _, ext := range strings.Fields(c.exts) {
			if got := importsIn(t, "a"+ext, c.src); !slices.Equal(got, []string{c.want}) {
				t.Errorf("%s in %s: %q, want %q", c.src, ext, got, c.want)
			}
			// All the white space of the language, and the mark a file may begin
			// with, change nothing of it.
			for _, sign := range []string{"\ufeff", "\u00a0", "\u2028", "\u2029", "\u1680", "\u2003", "\u202f", "\u3000", "\v", "\f"} {
				for what, src := range map[string]string{
					"before it": sign + c.src, "after a statement": "f();" + sign + c.src, "in it": strings.ReplaceAll(c.src, " ", sign),
				} {
					if what == "in it" && (sign == "\u2028" || sign == "\u2029") && strings.Contains(src, "//") {
						continue // they end the comment
					}
					if got := importsIn(t, "a"+ext, src); !slices.Equal(got, []string{c.want}) {
						t.Errorf("%s in %s, %+q %s: %q, want %q", c.src, ext, sign, what, got, c.want)
					}
				}
			}
		}
	}
	for _, ext := range strings.Fields(all) {
		files := map[string]string{"b" + ext: "export {}"}
		want := map[string]string{}
		for i, c := range []struct{ exts, src string }{
			{all, "import(`./b`)"}, {all, `import(/* a */ "./b")`}, {common, "require(/* a */ `./b`)"},
			{typed, `import k = require("./b")`}, {typed, `export import k = require("./b")`},
		} {
			if slices.Contains(strings.Fields(c.exts), ext) {
				from := fmt.Sprintf("f%d%s", i, ext)
				files[from], want[from+" ./b"] = c.src, "b"+ext
			}
		}
		checkLinks(t, linksOf(t, tree(t, files)), want)
	}
}

// An import whose target is known only as the code runs is told, with its
// place, as one nobody can say the target of.
func TestScriptImports_WhatOnlyRunningTells(t *testing.T) {
	long := strings.Repeat("я", 500)
	for _, c := range []struct{ src, want string }{
		{"\nrequire(name)", "2 require(name)"},
		{"import(name)", "1 import(name) lazy"},
		{"import(/* a */ name)", "1 import(name) lazy"},
		{"import(`./p/${x}.js`)", "1 import(`./p/${x}.js`) lazy"},
		{"require(`${x}`)", "1 require(`${x}`)"},
		{`require("./p/" + x)`, `1 require("./p/" + x)`},
		{"require(\n  on\n    ? './a'\n    : './b')", "1 require(on ? './a' : './b')"},
		{`require(["./a", "./b"], f)`, `1 require(["./a", "./b"])`},
		{`import(...a)`, "1 import(...a) lazy"},
	} {
		for _, ext := range strings.Fields(".ts .tsx .js .mjs .cjs") {
			if got := importsIn(t, "a"+ext, c.src); !slices.Equal(got, []string{c.want}) {
				t.Errorf("%s in %s: %q, want %q", c.src, ext, got, c.want)
			}
		}
	}
	if got := importsIn(t, "a.js", "require("+long+")"); len(got) != 1 || len(got[0]) > 300 || !strings.HasSuffix(got[0], "я…)") {
		t.Errorf("a long one: %q", got)
	}

	// name is no package, and what looks like one is not somebody else's library.
	root := tree(t, map[string]string{
		"a.js": "require(name)\nimport(`./b${x}.css`)\n", "b.js": "", "name.js": "",
		"tsconfig.json": `{"compilerOptions": {"baseUrl": "."}}`,
	})
	checkLinks(t, linksOf(t, root), map[string]string{
		"a.js require(name)": string(ImportUnresolved), "a.js import(`./b${x}.css`)": string(ImportUnresolved),
	})
	_, store, _ := indexTree(t, map[string]string{"a.js": "require(name)\n"})
	var n int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM edges WHERE relation = 'imports'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d edges to what nobody knows, %v", n, err)
	}
}

func TestScriptImports_WhatIsNone(t *testing.T) {
	const src = "const s = 'import(\"./a\")', u = `require(\"./b\") import(\"./c\")`\n" +
		"// require(\"./d\")\n/* import k = require(\"./e\") */\n" +
		"const r = /require\\(\"x\"\\)/, q = /import(`y`)/\n" +
		"loader.require(\"./f\"); loader.require(name); require(); import.meta.url\n"
	for _, ext := range strings.Fields(".ts .tsx .js .mjs .cjs") {
		if got := importsIn(t, "a"+ext, src); len(got) != 0 {
			t.Errorf("%s: %q", ext, got)
		}
	}
	if got := importsIn(t, "a.ts", "namespace A { export const B = 1 }\nimport C = A.B\nexport import D = A.B\n"); len(got) != 0 {
		t.Errorf("an alias: %q", got)
	}
}

// The graph's own edges, a page's script and a component's styles read the
// same list of imports.
func TestScriptImports_AllReadersHaveThem(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"a.ts":   "import k = require('./k')\nexport import m = require('./m')\nconst n = () => import(`./n`)\n",
		"p.html": "<script>import(`./s.js`); require(name)</script>\n",
		"c.jsx":  "require(/* styles */ './c.css')\nexport const C = () => <b className=\"x\"/>\n",
		"c.css":  ".x { color: red }\n",
	})
	rows, err := store.db.Query(`
		SELECT DISTINCT s.fqn || ' ' || e.relation || ' ' || e.target_fqn FROM edges e JOIN nodes s ON s.id = e.source_id
		WHERE e.relation IN ('imports', 'styled_by') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	for _, want := range []string{"a.ts imports ./k", "a.ts imports ./m", "a.ts imports ./n", "p.html imports ./s.js", "c.jsx imports c.css", "c.jsx::.x styled_by c.css::css .x"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "require(") }) {
		t.Errorf("an edge to what nobody knows: %q", got)
	}
}

// Who imports through "export import" is reached like who does through "export
// from".
func TestImpact_ThroughAnExportedImport(t *testing.T) {
	files := map[string]string{
		"t.ts": "export const limit = 1\n", "mid.ts": "export import t = require('./t')\n", "user.ts": "import { t } from './mid'\nt.limit\n",
	}
	root, _, orch := indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"t.ts": "export const limit = 2\n"})
	reached, possible := said(got), said(&Impact{Files: got.Possible})
	if !slices.Equal(reached, []string{"1 imports mid.ts"}) || !slices.Equal(possible, []string{"2 imports user.ts"}) {
		t.Errorf("files %q, possible %q", reached, possible)
	}
}

// An import nobody can tell the target of may be one of the changed file.
func TestImpact_ImportsWithoutATarget(t *testing.T) {
	for n, c := range []struct {
		user, src, changed string
		untold             bool
	}{
		{"web/u.ts", "import x from './t' foo bar", "web/t.ts", true},
		{"web/u.ts", "import x from './t.js' foo bar", "web/t.ts", true},
		{"web/u.ts", "import x from './v' foo bar", "web/t.ts", false},
		{"u.mjs", "const x = require(process.argv[2])", "web/t.ts", true},
		{"u.mjs", "const x = require(process.argv[2])", "web/s.css", true},
		{"u.mjs", "const x = require(process.argv[2])", "web/d.json", true},
		{"u.mjs", "const x = require(process.argv[2])", "web/v.vue", true},
		{"u.mjs", "import(`./${l}.json`)", "web/t.ts", false},
		{"u.mjs", "run(require)", "web/t.ts", true},
		{"u.ts", "export const x = 1", "web/t.ts", false},
		{"u.mjs", "const x = require(process.argv[2])", "p.py", false},
		{"u.mjs", "const x = require(process.argv[2])", "d.md", false},
		{"u.mjs", "const x = require(process.argv[2])", "x.java", false},
		{"tests/u.mjs", "const x = require(process.argv[2])", "web/t.ts", false},
		{"web/u.test.ts", "const x = require(name)", "web/t.ts", false},
		{"web/u.js", "import(`./locales/${l}.js`)", "web/t.ts", false},
		{"web/u.js", "import(`./locales/${l}.js`)", "web/locales/de.ts", true},
		{"web/u.js", "import(`./locales/${l}`)", "web/locales/de.ts", true},
		{"web/u.js", "import(`../${l}/index`)", "lib/index.ts", true},
		{"web/u.js", "import(`./${l}.css`)", "web/t.ts", false},
		{"web/u.js", "import(`./${l}.css?inline`)", "web/s.css", true},
		{"web/u.js", "require('./loc' + l + '.js')", "web/locales/de.ts", true},
		{"web/u.js", "require('./loc' + l + '.json')", "web/locales/de.ts", false},
		{"web/u.js", "require('./lib/' + l)", "web/t.ts", false},
		{"web/u.js", "require(l ? './lib/' + l : m)", "web/t.ts", true},
		{"web/u.js", "import.meta.glob('./lib/*.ts')", "web/t.ts", false},
		{"web/u.js", "import.meta.glob('./*.ts')", "web/t.ts", true},
		{"web/u.ts", "import.meta.glob<any>('./lib/*.ts')", "web/t.ts", false},
		{"web/u.js", "require.context('./lib', true)", "web/t.ts", false},
		{"web/u.js", "import a from 'pkg/a'; import(`pkg/${l}`)", "web/t.ts", true},
		{"web/u.js", "import(`@/${l}`)", "web/t.ts", true},
		{"web/u.js", "import(`https://x.y/${l}`)", "web/t.ts", true},
		// The folder is not this file's, or not surely.
		{"web/u.js", "require.main.require('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "require.main.require('./src/' + x + '.css')", "src/t.ts", false},
		{"web/u.js", "const r = createRequire(root); r('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "const r = createRequire(root); r(`./src/${x}`)", "src/t.ts", true},
		{"web/u.js", "const r = createRequire(root); r.resolve('./src/' + x); f", "src/t.ts", true},
		{"web/u.js", "const r = createRequire(root); r.context('./src', true)", "src/t.ts", true},
		{"web/u.js", "const { require: r } = require.main; r('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "require.resolve('./src/' + x, { paths: [root] })", "src/t.ts", true},
		{"web/u.js", "import.meta.resolve('./src/' + x, root)", "src/t.ts", true},
		{"web/u.js", "new URL('./src/' + x, new URL('..', import.meta.url))", "src/t.ts", true},
		{"web/u.js", "import.meta.glob('./src/*.ts', { base: '..' })", "src/t.ts", true},
		{"web/u.js", "import.meta.glob('./src/*.ts', { eager: true })", "src/t.ts", false},
		{"web/u.js", "let r = require; r = other; r('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "function f(require) { require('./src/' + x) }", "src/t.ts", true},
		{"web/u.js", "const a = b, b = require; function f() { b = other }; a('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "window.require('./src/' + x)", "src/t.ts", true},
		{"web/u.js", "require.other('./src/' + x)", "src/t.ts", true},
		// And here it is.
		{"web/u.js", "const r = require; r('./src/' + x)", "src/t.ts", false},
		{"web/u.js", "const require = createRequire(import.meta.url); require('./src/' + x)", "src/t.ts", false},
		{"web/u.js", "const u = import.meta.url; new URL('src/' + x + '.js', u)", "src/t.ts", false},
		{"web/u.js", "new URL('src/' + x + '.js', import.meta.url)", "web/src/t.ts", true},
		// With a query, or something else that is not so in the name.
		{"web/u.js", "import(`./a.js?t=${Date.now()}`)", "web/a.js", true},
		{"web/u.js", "import(`./a.js?t=${Date.now()}`)", "web/t.ts", false},
		{"web/u.js", "import('./a.js?t=' + Date.now())", "web/a.js", true},
		{"web/u.js", "import(`./a.js#${x}.js`)", "web/a.js", true},
		{"web/u.js", "import(`./${x}?v=${y}.css`)", "web/t.ts", true},
		{"web/u.js", "import(`#lib/${x}`)", "web/t.ts", true},
		{"web/u.js", "import(`./my%20lib/${x}`)", "web/my lib/t.ts", true},
		{"web/u.js", "import('./my  lib/' + x)", "web/my  lib/t.ts", true},
		{"web/u.js", "import('./lib/' + '../t' + x)", "web/t.ts", true},
		{"web/u.js", "import(`./${x}/../t.js`)", "web/t.ts", true},
		{"web/u.js", "import(`${x}//t.js`)", "web/t.ts", true},
		{"web/u.js", "import(`./${x}/../v.js`)", "web/t.ts", false},
		{"web/u.js", "import.meta.glob('./lib/*/../../*.ts')", "web/t.ts", true},
		{"web/u.js", "import(`./Lib/${x}`)", "web/lib/t.ts", true},
		{"web/u.js", "import x from './t.ts?raw' foo bar", "web/t.ts", true},
		// A bundler takes a file of any kind that is named with its ending.
		{"web/u.js", "import(`./locales/${x}.mdx`)", "web/locales/a.mdx", true},
		{"web/u.js", "import.meta.glob('./*.yaml')", "web/a.yaml", true},
		{"web/u.js", "import.meta.glob('./*.yaml')", "web/lib/a.md", false},
		{"web/u.js", "import a from './a.yaml' foo bar", "web/a.yaml", true},
	} {
		parsed, err := parseSource(context.Background(), "", ".", c.user, []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		var links []ImportLink
		for _, i := range parsed.imports {
			links = append(links, ImportLink{Import: i, File: c.user, Language: "javascript", State: ImportUnresolved})
		}
		w := &impactWalk{diff: &impactDiff{imported: map[importedAs]bool{{false, c.changed}: true}, notFollowed: map[string]bool{}}}
		w.noteUntold(links)
		if got := w.untold; w.diff.notFollowed[NotFollowedUntoldImport] != c.untold || (got.Count > 0) != c.untold || (got.File == c.user) != c.untold {
			t.Errorf("%s in %s, %s changed: %+v, want %v", c.src, c.user, c.changed, got, c.untold)
		}
		if ext := path.Ext(c.changed); n > 0 && (ext == ".ts" || ext == ".js") {
			continue // the way through the graph is the same
		}
		of := map[string][2]string{
			".ts": {"export const limit = 1\n", "export const limit = 2\n"}, ".py": {"limit = 1\n", "limit = 2\n"}, ".md": {"# a\n", "# b\n"},
			".css": {".a { top: 1px }\n", ".a { top: 2px }\n"}, ".java": {"class A { void m() {} }\n", "class A { void m() { return; } }\n"},
			".json": {"[1]\n", "[2]\n"}, ".vue": {"<script>let a = 1</script>\n", "<script>let a = 2</script>\n"},
			".js": {"export const limit = 1\n", "export const limit = 2\n"}, ".mdx": {"# a\n", "# b\n"}, ".yaml": {"a: 1\n", "a: 2\n"},
		}[path.Ext(c.changed)]
		root, _, orch := indexTree(t, map[string]string{c.changed: of[0], c.user: c.src + "\n"})
		got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.changed: of[1]})
		if said := slices.Contains(got.NotFollowed, NotFollowedUntoldImport); said != c.untold || said != (got.Untold.Count > 0) || said != (got.Untold.File == c.user) {
			t.Errorf("%s in %s, %s changed: %v, %+v, want %v", c.src, c.user, c.changed, got.NotFollowed, got.Untold, c.untold)
		}
	}
	files := map[string]string{"t.ts": "export const limit = 1\n", "a.js": "\nrequire(name); require('./lib/' + x)\n", "b.js": "import(name)\n"}
	r, _, o := indexTree(t, files)
	if got := impactOf(t, r, o, ImpactOptions{}, map[string]string{"t.ts": "export const limit = 2\n"}); got.Untold != (UntoldImports{Count: 2, File: "a.js", Line: 2, Raw: "require(name)"}) {
		t.Errorf("%+v", got.Untold)
	}
	root, _, orch := indexTree(t, map[string]string{"t.ts": "export const limit = 1\nimport(limit)\n"})
	if got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"t.ts": "export const limit = 2\nimport(limit)\n"}); len(got.NotFollowed) != 0 {
		t.Errorf("its own import: %q", got.NotFollowed)
	}
}

func TestModuleFiles_AreInTheGraph(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"a.mjs": "import { b } from './b.cjs'\nexport function run() { b() }\n",
		"b.cjs": "function b() {}\nmodule.exports = { b }\n",
	})
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, []string{"a.mjs::run (a.mjs) calls b.cjs::b (b.cjs), linked, by name"}) {
		t.Errorf("links: %q", got)
	}
	if !MeasuresComplexity("a.mjs") {
		t.Error("the branches in a .mjs are not counted")
	}
	_, _, orch = indexTree(t, map[string]string{
		"a.mts": "import { b } from './b.cjs'\nexport function run(): void { b() }\n",
		"b.cts": "export function b(): void {}\n",
	})
	if got := callLinks(t, context.Background(), orch); !slices.Equal(got, []string{"a.mts::run (a.mts) calls b.cts::b (b.cts), linked, by name"}) {
		t.Errorf("links: %q", got)
	}
}

// What imports cost grows with the file, not with its square.
func turns(n int) string { // from the last to the first
	var b strings.Builder
	for i := n; i > 0; i-- {
		fmt.Fprintf(&b, "var a%d = a%d\n", i, i-1)
	}
	return b.String()
}

func TestScriptImports_TimeGrowsWithTheFile(t *testing.T) {
	for name, make := range map[string]func(n int) string{
		"requires":        func(n int) string { return strings.Repeat("const a = require('./b')\n", n) },
		"in one function": func(n int) string { return "function f() {\n" + strings.Repeat("require('./b')\n", n) + "}\n" },
		"names":           func(n int) string { return "import {" + strings.Repeat("a, ", n) + "} from './b'\n" },
		"comments":        func(n int) string { return "require(" + strings.Repeat("/**/", n) + "'./b')\n" },
		"names in turn":   func(n int) string { return "var a0 = require\n" + turns(n/8) + "a0('./b')\n" },
		"either":          func(n int) string { return "x = " + strings.Repeat("require || ", n) + "1\n" },
		"in functions": func(n int) string {
			return "const r = require\n" + strings.Repeat("function f() { const r = require; r('./b') }\n", n/4)
		},
		"in one another": func(n int) string {
			return "function g() { const r = require }\nconst r = require\n" + strings.Repeat("function f() { r('./b')\n", n/40) + strings.Repeat("}", n/40)
		},
		"exports": func(n int) string {
			return strings.Repeat("export { a }\n", n) + strings.Repeat("from\n", n) + "require('./b')\n"
		},
		"names given it": func(n int) string { return strings.Repeat("a = require\n", n) + strings.Repeat("a('./b')\n", n) },
		"nested":         func(n int) string { return strings.Repeat("require(", n/20) + "x" + strings.Repeat(")", n/20) + "\n" },
	} {
		t.Run(name, func(t *testing.T) {
			took := func(n int) time.Duration {
				src := []byte(make(n))
				parser := sitter.NewParser()
				parser.SetLanguage(sitterLanguageFor(".js"))
				parsed, err := parser.ParseCtx(context.Background(), nil, src)
				if err != nil {
					t.Fatal(err)
				}
				defer parsed.Close()
				fc := &fileCtx{ext: ".js", src: src, lang: sitterLanguageFor(".js")}
				start := time.Now()
				if len(importsOf(fc, parsed.RootNode())) == 0 {
					t.Fatal("no imports")
				}
				return time.Since(start)
			}
			// A busy machine can spoil one comparison; the square, 256 times for
			// 16 times the length, spoils them all.
			var ratios []string
			for range 10 {
				small, big := took(4000), took(64000)
				if big < 80*small {
					return
				}
				ratios = append(ratios, fmt.Sprintf("%s after %s", big, small))
			}
			t.Errorf("for 16 times the length: %s", strings.Join(ratios, ", "))
		})
	}
}
