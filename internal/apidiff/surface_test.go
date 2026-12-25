package apidiff

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
)

// of reads files given as path, text, path, text…
func of(files ...string) Surface {
	var all []Surface
	for i := 0; i+1 < len(files); i += 2 {
		all = append(all, Of(files[i], []byte(files[i+1])))
	}
	return Merge(all)
}

func names(all []Name) string {
	var out []string
	for _, n := range all {
		out = append(out, n.Kind+" "+n.Name)
	}
	return strings.Join(out, "; ")
}

func TestOf_Names(t *testing.T) {
	for _, c := range []struct{ name, path, src, want string }{
		{"fields with a tag", "a.go", "package a\ntype A struct {\n\tB int `json:\"b,omitempty\"`\n\tC int `json:\"-\"`\n\tD int `json:\",omitempty\"`\n\tE int\n\tf int `json:\"f\"`\n}",
			"json A.D; json A.b"},
		{"fields in fields", "a.go", "package a\ntype A struct { B []*struct { C int `json:\"c\"` } `json:\"b\"` }", "json A.b; json A.b.c"},
		{"a type in a function", "a.go", "package a\nfunc f() { type r struct { X int `json:\"x\"` } }", "json r.x"},
		{"methods by name", "a.go", "package a\nconst (\n\tMethodA = \"a.b\"\n\tMethodless = \"c\"\n\tOther = \"d\"\n)", "method a.b"},
		{"methods in a table", "a.go", "package a\nvar t = map[string]handler{\"a.b\": f, X: g}\nvar u = map[string]func(){\"c.d\": f}\nvar v = map[string]string{\"e.f\": \"\"}", "method a.b; method c.d"},
		{"methods in a switch", "a.go", "package a\nfunc f() { switch r.Method { case \"a.b\", \"c.d\": }; switch x { case \"y\": } }", "method a.b; method c.d"},
		{"routes", "a.go", "package a\nimport (\"net/http\"; \"github.com/gin-gonic/gin\")\nfunc f(m *http.ServeMux, r gin.IRouter) { m.HandleFunc(\"GET /a/{id}\", h); m.Handle(\"/b\", h); r.POST(\"/c/:x/*y\", h); r.Get(\"/d\", h); http.Get(\"/e\"); m.HandleFunc(p, h) }",
			"route /b; route GET /a/{}; route GET /d; route POST /c/{}/{}"},
		{"routes of a script", "a.ts", "app.get('/a/:id', h); router.post(`/b`, h); axios.get('/c', o); app.get(`/d/${x}`, h)", "route GET /a/{}; route POST /b"},
		{"types", "a.ts", "export interface A<T> { readonly a?: string; 'b-c': {d: number}[]; m(): void }\ninterface B { x: 1 }\nexport type C = {e: 1} & {f: 1}\nexport enum E { P, Q = 2 }\nexport { B, B as D }",
			"typescript A; typescript A.a; typescript A.b-c; typescript A.b-c.d; typescript A.m; typescript B; typescript B.x; typescript C; typescript C.e; typescript C.f; typescript D; typescript E; typescript E.P; typescript E.Q"},
		{"a class", "a.ts", "export abstract class K { private p = 1; #h = 2; pub: string; constructor(public z: number, y: 1) {} go() {} protected q() {} }", "typescript K; typescript K.pub; typescript K.z"},
		{"proto", "a.proto", "syntax = \"proto3\";\npackage x.v1;\n// no: string a = 9;\nmessage M {\n  string a = 1 [deprecated = true];\n  map<string, N> b = 2;\n  oneof c { int32 d = 3; }\n  message N { repeated .x.M e = 1; }\n  enum E { E_A = 0; }\n  reserved 4, 5; reserved \"z\";\n option (x) = { y: 1 };\n}\nservice S { rpc Get (M) returns (stream M) { option (http) = { get: \"/x\" }; } rpc Put(M) returns (M); }",
			"proto M; proto M.E; proto M.E.E_A; proto M.N; proto M.N.e; proto M.a; proto M.b; proto M.d; proto S; proto S.Get; proto S.Put"},
		{"openapi", "api.yaml", "openapi: 3.0.0\ninfo: {version: 1.2.3}\npaths:\n  /a/{id}:\n    get: {parameters: [{name: q, in: query}]}\n    parameters: []\ncomponents:\n  schemas:\n    A:\n      properties:\n        b: {type: string}\n        c: {type: array, items: {properties: {d: {}}}}\n",
			"openapi A; openapi A.b; openapi A.c; openapi A.c.d; openapi GET /a/{}; openapi GET /a/{} ?q"},
		{"the older one", "api.json", "{\n\t\"swagger\": \"2.0\", \"paths\": {}, \"definitions\": {\"A\": {\"properties\": {\"b\": {}}}}}", "openapi A; openapi A.b"},
		{"a schema", "x.schema.json", `{"$schema": "https://json-schema.org/draft/2020-12/schema", "title": "T", "properties": {"a": {}}, "$defs": {"D": {"allOf": [{"properties": {"b": {}}}]}}}`,
			"schema D; schema D.b; schema x; schema x.a"},
		{"another json", "package.json", `{"name": "x", "version": "1.0.0", "properties": {}}`, ""},
		{"another file", "a.txt", "type A struct", ""},
	} {
		s := Of(c.path, []byte(c.src))
		if got := names(Merge([]Surface{s}).Names); got != c.want || len(s.Unread) != 0 {
			t.Errorf("%s:\n got %s\nwant %s\n%+v", c.name, got, c.want, s.Unread)
		}
	}
	s := Of("a.go", []byte("package a\n\ntype A struct {\n\tB int `json:\"b\"`\n}\n"))
	if want := []Name{{"json", "A.b", "a.go", 4}}; !reflect.DeepEqual(s.Names, want) {
		t.Errorf("%+v", s.Names)
	}
}

func TestOf_Versions(t *testing.T) {
	for _, c := range []struct{ path, src, want string }{
		{"protocol/version.go", "package p\nconst (\n\tProtocolVersion = 29\n\tMinProtocolVersion = 25\n\tName = \"x\"\n)", "protocol ProtocolVersion=29"},
		{"protocol/version.go", "package p\nconst V = 1\nconst APIVersion = \"v2\"\n", "protocol APIVersion=v2"},
		{"cmd/version.go", "package p\nconst Version = 1", ""},
		{"src/protocol/a.ts", "export const PROTOCOL_VERSION = 29 as const", "protocol PROTOCOL_VERSION=29"},
		{"a.yaml", "swagger: '2.0'\ninfo: {version: 1.2.3}\npaths: {}", "info.version=1.2.3"},
		{"a.proto", "package x.y.v2;", "x.y=2"},
	} {
		s := Of(c.path, []byte(c.src))
		var got []string
		for _, k := range slices.Sorted(maps.Keys(s.Versions)) {
			got = append(got, k+"="+s.Versions[k])
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s: %q, want %q", c.path, got, c.want)
		}
	}
}

func TestOf_TestsAreLeftOut(t *testing.T) {
	const src = "package a\ntype A struct { B int `json:\"b\"` }"
	for _, path := range []string{"a_test.go", "testdata/a.go", "x/testdata/y/a.go", "vendor/x/a.go", "tests/a.go", "test/a.go", "node_modules/x/a.go"} {
		if s := Of(path, []byte(src)); len(s.Names)+len(s.Unread) != 0 {
			t.Errorf("%s: %+v", path, s)
		}
		if s := Of(path, nil); len(s.Unread) != 0 {
			t.Errorf("%s: %+v", path, s)
		}
	}
	for _, path := range []string{"a.test.ts", "a.spec.tsx", "src/__tests__/a.ts", "src/__mocks__/a.ts"} {
		if s := Of(path, []byte("export interface A { b: 1 }")); len(s.Names)+len(s.Unread) != 0 {
			t.Errorf("%s: %+v", path, s)
		}
	}
	if s := Of("latest/a.go", []byte(src)); len(s.Names) != 1 {
		t.Errorf("%+v", s)
	}
}

func TestOf_WhatIsNotReadIsSaid(t *testing.T) {
	for path, src := range map[string]string{
		"a.go": "package a\ntype A struct {", "a.ts": "export interface A { b: ", "a.proto": "message M { string a = 1;", "openapi.yaml": "openapi: 3\n a: b: c",
		"openapi.json": `{"openapi": "3", "paths": {`, "x.schema.json": `{"$schema": "https://json-schema.org/x"} 1`, "b.go": "", "b.proto": "", "c.proto": "/* ", "d.proto": "message M { string a = \"x",
	} {
		if s := Of(path, []byte(src)); len(s.Unread) != 1 || s.Unread[0].File != path || s.Unread[0].Why == "" {
			t.Errorf("%s: %+v", path, s)
		}
	}
	for _, path := range []string{"a.go", "a.ts", "a.proto", "openapi.json", "x.schema.json"} {
		for _, src := range [][]byte{nil, make([]byte, mostBytes+1)} {
			if s := Of(path, src); len(s.Unread) != 1 {
				t.Errorf("%s of %d bytes: %+v", path, len(src), s)
			}
		}
	}
	for path, src := range map[string]string{"tsconfig.json": "{// a\n}", "a.yaml": "{{ if }}", "a.js": "x = ", "a.md": ""} {
		if s := Of(path, []byte(src)); len(s.Unread) != 0 {
			t.Errorf("%s: %+v", path, s)
		}
	}
}

func TestOf_ParserCanBeReplaced(t *testing.T) {
	was := Parse
	defer func() { Parse = was }()
	calls := 0
	Parse = func(context.Context, *sitter.Language, []byte) (*sitter.Tree, error) {
		calls++
		return nil, errors.New("too deep")
	}
	s := of("a.ts", "export interface A {}", "b.js", "app.get('/x', h)", "c.js", "x()", "d.go", "package d", "e.proto", "message M {}")
	if calls != 2 || len(s.Unread) != 2 || strings.Contains(s.Unread[0].Why, "deep") {
		t.Errorf("%d calls, %+v", calls, s)
	}
}

func repeat(n int, one string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(strings.ReplaceAll(one, "#", fmt.Sprint(i)))
	}
	return b.String()
}

// shapes are files made to keep a reader busy.
var shapes = map[string]func(n int) (path, src string){
	"structs in structs": func(n int) (string, string) {
		n = min(n, 9000)
		return "a.go", "package a\ntype A " + strings.Repeat("struct { B ", n) + "int" + strings.Repeat(" `json:\"b\"` }", n)
	},
	"many names of one struct": func(n int) (string, string) {
		return "a.go", "package a\ntype A struct { " + strings.TrimSuffix(repeat(n, "F#, "), ", ") + " struct { " + repeat(n, "G# int `json:\"g#\"`; ") + "} `json:\"\"` }"
	},
	"structs that hold the one before": func(n int) (string, string) {
		return "a.go", "package a\ntype T0 struct {}\n" + repeat(n, "type U# struct { T#; F# int `json:\"f#\"` }\n")
	},
	"anchors": func(n int) (string, string) {
		return "a.yaml", "openapi: 3\npaths: {}\ndefinitions: {}\nx0: &x0 {type: string}\n" + repeat(30, "x#a: &y# {properties: {a: *x0, b: *x0}}\n") +
			"b0: &b0 {properties: {z: {}}}\nb1: &b1 {allOf: [*b0, *b0], properties: {p: *b0, q: *b0}}\nb2: &b2 {allOf: [*b1, *b1], properties: {p: *b1, q: *b1}}\n" +
			"b3: &b3 {properties: {p: *b2, q: *b2, r: *b2}}\nb4: &b4 {properties: {p: *b3, q: *b3, r: *b3}}\nb5: &b5 {properties: {p: *b4, q: *b4, r: *b4}}\nb6: &b6 {properties: {p: *b5, q: *b5, r: *b5}}\n" +
			"components: {schemas: {" + repeat(n/10, "S#: *b6, ") + "}}\n"
	},
	"messages in messages": func(n int) (string, string) {
		return "a.proto", strings.Repeat("message M { ", n) + strings.Repeat("}", n)
	},
	"braces":        func(n int) (string, string) { return "a.proto", "message M { option x = " + strings.Repeat("{", n) },
	"long comments": func(n int) (string, string) { return "a.proto", strings.Repeat("/", n*8) },
	"schemas in schemas": func(n int) (string, string) {
		return "openapi.json", `{"openapi": "3", "components": {"schemas": {"A": ` + strings.Repeat(`{"properties": {"a": `, n) + "{}" + strings.Repeat("}}", n) + "}}}"
	},
	"lists in lists": func(n int) (string, string) { return "openapi.json", `{"openapi": ` + strings.Repeat("[", n*4) },
	"long routes": func(n int) (string, string) {
		return "a.go", "package a\nimport \"net/http\"\nfunc f(m *http.ServeMux) { m.HandleFunc(\"" + strings.Repeat("/a", n) + "\", h) }"
	},
	"many types": func(n int) (string, string) { return "a.ts", repeat(n, "export interface A# extends A { b: 1 }\n") },
}

func TestOf_WorkGrowsWithTheFile(t *testing.T) {
	for name, shape := range shapes {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			whole := true
			work := func(n int) (work, size int) {
				path, src := shape(n)
				s := Of(path, []byte(src))
				if len(s.Names) == 0 && len(s.Unread) == 0 && name != "many names of one struct" && name != "long comments" {
					t.Errorf("neither a name nor a gap")
				}
				whole = len(s.Unread) == 0
				total := 0
				for _, one := range s.Names {
					total += len(one.Name)
				}
				if total > 64*len(src)+1<<20 {
					t.Errorf("%d bytes of names for %d", total, len(src))
				}
				_, more := removed(s, Of(path, []byte("package a")), mostCompare)
				return s.worked + more, len(src)
			}
			small, one := work(1000)
			large, eight := work(8000)
			// It grows with the file, or ends at a bound and says so.
			if small == 0 || large > 2*mostWork+mostCompare || whole && large > 2*small*(eight/one+1)+10000 {
				t.Errorf("%d for %d bytes, %d for %d", small, one, large, eight)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

func FuzzOf(f *testing.F) {
	f.Add("a.proto", "message M { string a = 1; oneof x { int32 b = 2; } } service S { rpc G(M) returns (M); }")
	f.Add("a.yaml", "openapi: 3\npaths: {/a: {get: {}}}\ncomponents: {schemas: {A: {allOf: [{$ref: '#/components/schemas/B'}]}}}")
	f.Add("a.json", `{"swagger": "2", "definitions": {"A": {"properties": {"b": {}}}}}`)
	f.Add("api/a.go", "package a\nconst APIVersion = 1\ntype A struct { B; C int `json:\"c\"` }")
	f.Fuzz(func(t *testing.T, path, src string) {
		if strings.HasSuffix(path, "s") || strings.HasSuffix(path, "x") {
			return // how deep a script may be is not up to this package
		}
		s := Merge([]Surface{Of(path, []byte(src))})
		if again := Merge([]Surface{Of(path, []byte(src))}); !reflect.DeepEqual(s, again) {
			t.Error("another answer")
		}
		if len(Removed(s, s).Names) != 0 || VersionRaised(s, s) {
			t.Error("it differs from itself")
		}
	})
}
