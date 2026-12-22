package ckg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func importsIn(t *testing.T, name, src string) []string {
	t.Helper()
	root := t.TempDir()
	f, err := parseSource(context.Background(), "", root, filepath.Join(root, name), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, i := range f.imports {
		s := fmt.Sprintf("%d %s", i.Line, i.Raw)
		if i.Name != "" {
			s += "#" + i.Name
		}
		if i.TypeOnly {
			s += " type"
		}
		if i.Lazy {
			s += " lazy"
		}
		out = append(out, s)
	}
	return out
}

func TestSourceImports(t *testing.T) {
	for _, c := range []struct {
		file, src string
		want      []string
	}{
		{"a.ts", `import a from "./a";
import type { B } from "./b";
import { type C, type D } from './c';
import { type E, f } from "./e";
import "./side";
export * from "./g";
export type { H } from "./h";
export const x = 1;
const lazy = () => import("./i");
const now = require("./j");
function later() { return require("./k"); }
`, []string{"1 ./a", "2 ./b type", "3 ./c type", "4 ./e", "5 ./side", "6 ./g", "7 ./h type", "9 ./i lazy", "10 ./j", "11 ./k lazy"}},
		{"a.jsx", "import React from 'react'\nimport { A } from './A'\n", []string{"1 react", "2 ./A"}},
		{"a.py", `import os, a.b as c
from . import x, y
from .m import f as g
from ..up import *
from typing import TYPE_CHECKING
if TYPE_CHECKING:
    from .t import T
def f():
    import late
`, []string{"1 a.b", "1 os", "2 .#x", "2 .#y", "3 .m#f", "4 ..up", "5 typing#TYPE_CHECKING", "7 .t#T type", "9 late lazy"}},
		{"a.go", "package a\n\nimport (\n\t\"fmt\"\n\t_ \"example.com/m/reg\"\n\tx \"example.com/m/y\"\n)\n", []string{"4 fmt", "5 example.com/m/reg", "6 example.com/m/y"}},
	} {
		if got := importsIn(t, c.file, c.src); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.file, got, c.want)
		}
	}
}

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// linksOf indexes the tree and says where every import of it leads.
func linksOf(t *testing.T, root string) map[string]string {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	o := NewOrchestrator(store, root)
	if err := o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	links, err := o.ImportLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, l := range links {
		key := l.File + " " + l.Raw
		if l.Name != "" {
			key += "#" + l.Name
		}
		out[key] = string(l.State)
		if l.State == ImportLinked {
			out[key] = l.Target
		}
	}
	return out
}

func checkLinks(t *testing.T, got, want map[string]string) {
	t.Helper()
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	for k := range want {
		if _, ok := got[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if got[k] != want[k] {
			t.Errorf("%s: got %q, want %q", k, got[k], want[k])
		}
	}
}

func TestImportLinks_TypeScript(t *testing.T) {
	root := tree(t, map[string]string{
		"tsconfig.json": `{
  // comments and trailing commas are allowed here
  "compilerOptions": { "baseUrl": ".", "paths": { "@/*": ["app/*"], "~conf": ["app/conf.ts"], }, },
}`,
		"app/main.ts": `import a from "./a";
import b from "./b.js";
import dir from "./dir";
import c from "@/deep/c";
import conf from "~conf";
import base from "app/a";
import one from "@org/one";
import sub from "@org/one/sub";
import two from "@org/two/part";
import react from "react";
import fs from "node:fs";
import gone from "./gone";
import lost from "@/lost";
import css from "./style.css";
import svg from "./logo.svg";
`,
		"app/a.ts": "export {}", "app/b.tsx": "export {}", "app/dir/index.ts": "export {}",
		"app/deep/c.ts": "export {}", "app/conf.ts": "export {}", "app/style.css": "a{}",
		"packages/one/package.json": `{"name": "@org/one", "main": "dist/index.js"}`,
		"packages/one/src/index.ts": "export {}", "packages/one/src/sub.ts": "export {}",
		"packages/two/package.json": `{"name": "@org/two", "exports": {"./*": {"types": "./dist/*.d.ts", "source": "./lib/*.js"}}}`,
		"packages/two/lib/part.ts":  "export {}",
	})
	checkLinks(t, linksOf(t, root), map[string]string{
		"app/main.ts ./a": "app/a.ts", "app/main.ts ./b.js": "app/b.tsx", "app/main.ts ./dir": "app/dir/index.ts",
		"app/main.ts @/deep/c": "app/deep/c.ts", "app/main.ts ~conf": "app/conf.ts", "app/main.ts app/a": "app/a.ts",
		"app/main.ts @org/one": "packages/one/src/index.ts", "app/main.ts @org/one/sub": "packages/one/src/sub.ts",
		"app/main.ts @org/two/part": "packages/two/lib/part.ts",
		"app/main.ts react":         "external", "app/main.ts node:fs": "external",
		"app/main.ts ./gone": "unresolved", "app/main.ts @/lost": "unresolved",
	})
}

// A tsconfig takes what it does not say from the one it extends.
func TestImportLinks_TsconfigExtends(t *testing.T) {
	root := tree(t, map[string]string{
		"tsconfig.base.json":   `{"compilerOptions": {"baseUrl": "./shared", "paths": {"#lib/*": ["lib/*"]}}}`,
		"pkg/tsconfig.json":    `{"extends": "../tsconfig.base.json"}`,
		"pkg/x.ts":             `import y from "#lib/y"`,
		"shared/lib/y.ts":      "export {}",
		"loop/tsconfig.json":   `{"extends": "./tsconfig.json"}`,
		"loop/x.ts":            `import y from "#lib/y"`,
		"out/tsconfig.json":    `{"extends": "../../../../etc/tsconfig.json"}`,
		"out/x.ts":             `import y from "./x"`,
		"broken/tsconfig.json": `{"compilerOptions": `,
		"broken/x.ts":          `import y from "./y"`,
		"broken/y.ts":          "export {}",
	})
	checkLinks(t, linksOf(t, root), map[string]string{
		"pkg/x.ts #lib/y": "shared/lib/y.ts", "loop/x.ts #lib/y": "unresolved",
		"out/x.ts ./x": "out/x.ts", "broken/x.ts ./y": "broken/y.ts",
	})
}

func TestImportLinks_Python(t *testing.T) {
	root := tree(t, map[string]string{
		"src/pkg/__init__.py":     "from .core import run\nfrom . import util, VERSION\n",
		"src/pkg/core.py":         "import json\nimport pkg.util\nfrom pkg.sub import thing\nfrom pkg import gone, util\nimport pkg.nothing\nfrom ..far import x\n",
		"src/pkg/util.py":         "",
		"src/pkg/sub/__init__.py": "",
		"tests/test_a.py":         "from pkg import util\nimport helper\n",
		"tests/helper.py":         "",
	})
	checkLinks(t, linksOf(t, root), map[string]string{
		"src/pkg/__init__.py .core#run": "src/pkg/core.py",
		"src/pkg/__init__.py .#util":    "src/pkg/util.py", "src/pkg/__init__.py .#VERSION": "src/pkg/__init__.py",
		"src/pkg/core.py json": "external", "src/pkg/core.py pkg.util": "src/pkg/util.py",
		"src/pkg/core.py pkg.sub#thing": "src/pkg/sub/__init__.py",
		"src/pkg/core.py pkg#gone":      "src/pkg/__init__.py", "src/pkg/core.py pkg#util": "src/pkg/util.py",
		"src/pkg/core.py pkg.nothing": "unresolved", "src/pkg/core.py ..far#x": "unresolved",
		"tests/test_a.py pkg#util": "src/pkg/util.py", "tests/test_a.py helper": "tests/helper.py",
	})
}

func TestImportLinks_Go(t *testing.T) {
	root := tree(t, map[string]string{
		"go.mod": "module example.com/m\n", "a/a.go": "package a\n\nimport (\n\t\"fmt\"\n\t\"example.com/m/b\"\n\t\"example.com/m/gone\"\n\t\"example.com/m/sub/c\"\n\t\"github.com/x/y\"\n)\n",
		"b/b.go": "package b\n", "sub/go.mod": "module example.com/m/sub\n", "sub/c/c.go": "package c\n",
	})
	checkLinks(t, linksOf(t, root), map[string]string{
		"a/a.go fmt": "external", "a/a.go example.com/m/b": "b", "a/a.go example.com/m/gone": "unresolved",
		"a/a.go example.com/m/sub/c": "sub/c", "a/a.go github.com/x/y": "external",
	})
}

// The links follow the files: an import nobody could place is placed once its
// file is there, with the importing file left alone.
func TestImportLinks_FollowTheTree(t *testing.T) {
	root := tree(t, map[string]string{"a.ts": `import b from "./b"`})
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	o := NewOrchestrator(store, root)
	state := func() ImportState {
		t.Helper()
		if err := o.UpdateGraph(context.Background()); err != nil {
			t.Fatal(err)
		}
		links, err := o.ImportLinks(context.Background())
		if err != nil || len(links) != 1 {
			t.Fatalf("%v, %v", links, err)
		}
		return links[0].State
	}
	if s := state(); s != ImportUnresolved {
		t.Fatalf("before: %s", s)
	}
	if err := os.WriteFile(filepath.Join(root, "b.ts"), []byte("export {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := state(); s != ImportLinked {
		t.Fatalf("after: %s", s)
	}
}
