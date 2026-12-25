package ckg

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Whatever is done with what loads a file is read, told as an import nobody
// can say the target of, or one of the few uses that load nothing.
func TestScriptImports_NoUseOfALoaderIsSilent(t *testing.T) {
	const (
		all   = ".ts .tsx .js .mjs .cjs .jsx .mts .cts"
		typed = ".ts .tsx .mts .cts"
	)
	for _, c := range []struct {
		exts, src string
		want      []string
	}{
		// The same call in other clothes.
		{typed, `require!("./b")`, []string{"1 ./b"}},
		{typed, `(require as any)("./b")`, []string{"1 ./b"}},
		{typed, `(require satisfies any)("./b" as string)`, []string{"1 ./b"}},
		{".ts .mts .cts", `(<any>require)("./b")`, []string{"1 ./b"}},
		{all, `(require)("./b")`, []string{"1 ./b"}},
		{all, `(0, require)("./b")`, []string{"1 ./b"}},
		{all, "require`./b`", []string{"1 ./b"}},
		{all, `require?.("./b")`, []string{"1 ./b"}},
		{all, `require(("./b"))`, []string{"1 ./b"}},
		{all, `module.require("./b"); globalThis.require("./c")`, []string{"1 ./b", "1 ./c"}},
		{all, `new require("./b")`, []string{"1 require (as a value)"}},
		// Another name for it.
		{all, "const load = require; load(\"./b\")\nload(name)", []string{"1 ./b", "2 require(name)"}},
		{all, "let load\nload = require\nfunction f() { load(\"./b\") }", []string{"3 ./b lazy"}},
		{all, "const a = require, b = a\nb(\"./b\")", []string{"2 ./b"}},
		{all, "function f() { const load = require; load('./b') }\nfunction g(load) { load('./c') }", []string{"1 ./b lazy"}},
		{all, "export const load = require", []string{"1 require (as a value)"}},
		{all, "const load = on ? require : null; load('./b')", []string{"1 require (as a value)"}},
		{all, "import { createRequire } from 'node:module'\nconst req = createRequire(import.meta.url)\nreq('./b.cjs')", []string{"1 node:module", "3 ./b.cjs"}},
		{all, "import { createRequire as cr } from 'module'\nconst req = cr(import.meta.url)\nreq('./b')", []string{"1 module", "3 ./b"}},
		{all, "const { createRequire: cr } = require('module')\ncr(__filename)('./b')", []string{"1 module", "2 ./b"}},
		{all, "import m from 'module'\nconst req = m.createRequire(import.meta.url)\nreq.resolve('./b')", []string{"1 module", "3 ./b lazy"}},
		{all, "const require = createRequire(import.meta.url)\nrequire('./b')", []string{"2 ./b"}},
		// Of another folder: what is relative there is not relative here.
		{all, "const req = createRequire(elsewhere)\nreq('./b'); req('left-pad')", []string{"2 left-pad", "2 require('./b')"}},
		{all, "const require = createRequire(elsewhere)\nrequire('./b')", []string{"2 require('./b')"}},
		{all, `run(createRequire)`, []string{"1 createRequire (as a value)"}},
		{all, `run(createRequire(import.meta.url))`, []string{"1 require (as a value)"}},
		// Handed on, or asked for something else.
		{all, "run(require)", []string{"1 require (as a value)"}},
		{all, "run({ require })", []string{"1 require (as a value)"}},
		{all, "const { resolve } = require", []string{"1 require (as a value)"}},
		{all, "export { require }", []string{"1 require (as a value)"}},
		{all, `require.context("./x", true)`, []string{`1 require.context("./x", true)`}},
		{all, `require["ensure"](["./x"], f)`, []string{`1 require["ensure"](["./x"], f)`}},
		{all, "x = require.extensions", []string{"1 require.extensions (as a value)"}},
		{all, `require.resolve("./b")`, []string{"1 ./b lazy"}},
		{all, `require.resolve(name)`, []string{"1 require.resolve(name) lazy"}},
		// import.x(...)
		{all, `import.defer("./b")`, []string{"1 ./b lazy"}},
		{all, `import.source(name)`, []string{"1 import.source(name) lazy"}},
		{all, `import.meta.resolve("./b")`, []string{"1 ./b lazy"}},
		{all, `import.meta.glob("./*.ts")`, []string{`1 import.meta.glob("./*.ts") lazy`}},
		// new URL(…, import.meta.url)
		{all, `new Worker(new URL("./b.js", import.meta.url), { type: "module" })`, []string{"1 ./b.js lazy"}},
		{all, `new URL("b.js", /* here */ import.meta.url)`, []string{"1 ./b.js lazy"}},
		{all, "new URL(`./${x}.js`, import.meta.url)", []string{"1 new URL(`./${x}.js`) lazy"}},
		{all, `new URL("..", import.meta.url)`, []string{`1 new URL("..") lazy`}},
		// Text with escapes is what it stands for.
		{all, `import b from "\x2e/b"`, []string{"1 ./b"}},
		{all, `export * from '\u002e\u{2f}b'`, []string{"1 ./b"}},
		{all, `import("./\x62"); require('./\c')`, []string{"1 ./b lazy", "1 ./c"}},
		{typed, `import k = require("\x2e/b")`, []string{"1 ./b"}},
		// Harmless.
		{all, "if (typeof require === 'function' && require.main === module) delete require.cache[x]", nil},
		{all, "x.require('./b'); x = { require: 1 }; class A { require() {} }", nil},
		{all, "function require(a) { return a }", nil},
		{all, "((require, exports) => 1)(1)", nil},
		{all, "const u = import.meta.url, e = import.meta.env.MODE.trim(); new URL('./b', base); new URL('https://x.y/z.js', import.meta.url); new URL('./x.png', import.meta.url)", nil},
		{typed, "declare const require: any\ntype R = typeof require", nil},
		{typed, "declare function require(x: string): any", nil},
	} {
		for _, ext := range strings.Fields(c.exts) {
			if got := importsIn(t, "a"+ext, c.src); !slices.Equal(got, c.want) {
				t.Errorf("%s in %s:\n got %q\nwant %q", c.src, ext, got, c.want)
			}
		}
	}
}

// What a grammar older than the language cannot read is read all the same,
// or said not to have been.
func TestScriptImports_WhatTheGrammarCannotRead(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
	}{
		{`export * from "./b" with { type: "json" }`, []string{"1 ./b"}},
		{"export { x } from './b' /* a */ with { 'type': 'x', a: \"b\", }\nimport d from './d'", []string{"1 ./b", "2 ./d"}},
		{"import b from \"./b\" assert { type: \"x\" }\nimport './c' assert {\n type: 'x' }\nimport('./e')", []string{"1 ./b", "2 ./c", "4 ./e lazy"}},
		{"import x from './b' foo bar\n", []string{"1 import x from './b' foo bar"}},
		{"const a = 1\nexport { x } from './b' where { a: 1 }\n", []string{"2 export { x } from './b' where { a: 1 }"}},
		{"import {a from './b'\n", []string{"1 import {a from './b'"}},
		{"import a from './a'\nfunction f( { return 1\n", []string{"1 ./a"}},
	} {
		for _, ext := range strings.Fields(".ts .tsx .js .mjs .cjs .jsx .mts .cts") {
			if got := importsIn(t, "a"+ext, c.src); !slices.Equal(got, c.want) {
				t.Errorf("%s in %s:\n got %q\nwant %q", c.src, ext, got, c.want)
			}
		}
	}
	_, _, orch := indexTree(t, map[string]string{"a.ts": "\nimport x from './b' foo bar\n", "b.ts": "export {}\n"})
	links, err := orch.ImportLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].State != ImportUnknown || links[0].Line != 2 || links[0].Target != "" || !links[0].Untold() {
		t.Errorf("%+v", links)
	}
}

// Text in which a statement stands is no statement, and taking the attributes
// out of it moves nothing.
func TestScriptImports_AttributesInText(t *testing.T) {
	const src = "const s = 'from \"./z\" with { a: \"b\" }'\n// from \"./y\" assert { a: 'b' }\n" +
		"export * from './b' with {\n  type: 'x' }\nexport function after() { return s }\n"
	nodes, _, _, err := ParseSource(context.Background(), "", ".", "a.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := importsIn(t, "a.ts", src); !slices.Equal(got, []string{"3 ./b"}) {
		t.Errorf("imports: %q", got)
	}
	if n := nodes[len(nodes)-1]; n.ShortName != "after" || n.LineStart != 5 {
		t.Errorf("%+v", n)
	}
}
