package apidiff

import (
	"slices"
	"strings"
	"testing"
)

const (
	pair  = "package a\ntype A struct {\n\tB int `json:\"b\"`\n\tC int `json:\"c\"`\n}\n"
	alone = "package a\ntype A struct {\n\tB int `json:\"b\"`\n}\n"
)

func TestRemoved_Go(t *testing.T) {
	for _, c := range []struct {
		name      string
		then, now []string
		want      string
	}{
		{"a field", []string{"a.go", pair}, []string{"a.go", alone}, "json A.c"},
		{"added", []string{"a.go", alone}, []string{"a.go", pair}, ""},
		{"nothing", []string{"a.go", pair}, []string{"a.go", pair}, ""},
		{"moved to another file", []string{"a.go", pair}, []string{"b/c.go", pair}, ""},
		{"the file is gone", []string{"a.go", pair, "b.go", "package a"}, []string{"b.go", "package a"}, "json A.b; json A.c"},
		{"without a tag", []string{"a.go", "package a\ntype A struct { B, C int }"}, []string{"a.go", "package a\ntype A struct { B int }"}, ""},
		{"the tag says what the name says", []string{"a.go", "package a\ntype A struct { C int `json:\"C\"` }"}, []string{"a.go", "package a\ntype A struct { C int }"}, ""},
		{"into a type that is held", []string{"a.go", pair}, []string{"a.go", alone[:len(alone)-2] + "\tD\n}\ntype D struct { C int `json:\"c\"` }"}, ""},
		{"into one that is not known", []string{"a.go", pair}, []string{"a.go", alone[:len(alone)-2] + "\tx.D\n}"}, ""},
		{"beside one that was there before", []string{"a.go", pair[:len(pair)-2] + "\tx.D\n}"}, []string{"a.go", alone[:len(alone)-2] + "\tx.D\n}"}, "json A.c"},
		{"another name for the type", []string{"a.go", pair}, []string{"a.go", "package a\ntype A = E\ntype E struct { B int `json:\"b\"`; C int `json:\"c\"` }"}, ""},
		{"the type has another name", []string{"a.go", pair}, []string{"a.go", strings.Replace(pair, "type A", "type E", 1)}, ""},
		{"and lost a field", []string{"a.go", pair}, []string{"a.go", strings.Replace(alone, "type A", "type E", 1)}, "json A.b; json A.c"},
		{"a method", []string{"a.go", "package a\nconst MethodA = \"a.b\"\nconst MethodC = \"c.d\""}, []string{"a.go", "package a\nconst MethodA = \"a.b\""}, "method c.d"},
		{"a method in another table", []string{"a.go", "package a\nconst MethodA = \"a.b\""}, []string{"a.go", "package a\nvar t = map[string]func(){\"a.b\": f}"}, ""},
		{"a method that still stands", []string{"a.go", "package a\nconst MethodA = \"a.b\""}, []string{"a.go", "package a\nvar x = list(\"a.b\")"}, ""},
		{"a method that a constant had before", []string{"a.go", "package a\nconst note = \"a.b\"\nfunc f() { switch method { case \"a.b\": } }"}, []string{"a.go", "package a\nconst note = \"a.b\"\nfunc f() { switch method { case note: } }"}, ""},
		{"a route", []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("GET /a", h); m.HandleFunc("GET /b", h) }`}, []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("GET /a", h) }`}, "route GET /b"},
		{"a route of any verb", []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("GET /a", h) }`}, []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("/a", h) }`}, ""},
		{"another verb", []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("GET /a", h) }`}, []string{"a.go", `package a; import "net/http"; func f(m *http.ServeMux) { m.HandleFunc("POST /a", h) }`}, "route GET /a"},
		{"a parameter by another name", []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { r.GET("/a/:id", h) }`}, []string{"a.go", `package a; import "net/http"; func f(r *http.ServeMux) { r.HandleFunc("GET /a/{key}", h) }`}, ""},
		{"into a group", []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { r.GET("/v1/a", h) }`}, []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { g := r.Group("/v1"); g.GET("/a", h) }`}, ""},
		{"out of a group", []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { g := r.Group("/v1"); g.GET("/a", h) }`}, []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { r.GET("/v1/a", h) }`}, ""},
		{"beside a group", []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { r.GET("/v1/a", h); r.GET("/a", h) }`}, []string{"a.go", `package a; import "github.com/gin-gonic/gin"; func f(r *gin.Engine) { r.GET("/a", h) }`}, "route GET /v1/a"},
	} {
		if got := names(Removed(of(c.then...), of(c.now...)).Names); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	got := Removed(of("a.go", pair), of("a.go", alone)).Names
	if len(got) != 1 || got[0].File != "a.go" || got[0].Line != 4 {
		t.Errorf("%+v", got)
	}
}

func TestRemoved_RenamedIsRemoved(t *testing.T) {
	for _, c := range []struct{ path, then, now, want string }{
		{"a.go", alone, strings.Replace(alone, `"b"`, `"d"`, 1), "json A.b"},
		{"a.go", "package a\nconst MethodA = \"a.b\"", "package a\nconst MethodA = \"a.c\"", "method a.b"},
		{"a.ts", "export interface A { b: 1 }", "export interface D { b: 1 }", "typescript A"},
		{"a.ts", "export interface A { b: 1 }", "export interface A { c: 1 }", "typescript A.b"},
		{"a.proto", "message A { string b = 1; }", "message A { string c = 1; }", "proto A.b"},
		{"a.yaml", "openapi: 3\npaths: {/a: {get: {}}}", "openapi: 3\npaths: {/b: {get: {}}}", "openapi GET /a"},
	} {
		if got := names(Removed(of(c.path, c.then), of(c.path, c.now)).Names); got != c.want {
			t.Errorf("%q: %q, want %q", c.now, got, c.want)
		}
	}
}

func TestRemoved_OtherFormats(t *testing.T) {
	const schemas = "openapi: 3\npaths: {}\ncomponents:\n  schemas:\n"
	for _, c := range []struct{ name, path, then, now, want string }{
		{"no longer given out", "a.ts", "export interface A { b: 1 }", "interface A { b: 1 }", "typescript A"},
		{"given out by a list", "a.ts", "export interface A { b: 1 }", "interface A { b: 1 }\nexport { A }", ""},
		{"by another name", "a.ts", "export interface A { b: 1 }", "interface C { b: 1 }\nexport { C as A }", ""},
		{"into one that is extended", "a.ts", "export interface A { b: 1; c: 1 }", "interface D { b: 1 }\nexport interface A extends D { c: 1 }", ""},
		{"into one that is not known", "a.ts", "export interface A { b: 1; c: 1 }", "export interface A extends D { c: 1 }", ""},
		{"counted from another", "a.ts", "export type A = { b: 1; c: 1 }", "export type A = Omit<X, 'q'>", ""},
		{"an interface made a type", "a.ts", "export interface A { b: 1 }", "export type A = { b: 1 }", ""},
		{"a value of an enum", "a.ts", "export enum A { B, C }", "export enum A { B }", "typescript A.C"},
		{"a reference", "a.yaml", schemas + "    A: {properties: {b: {}}}", schemas + "    A: {$ref: '#/components/schemas/B'}\n    B: {properties: {b: {}}}", ""},
		{"a reference to elsewhere", "a.yaml", schemas + "    A: {properties: {b: {}}}", schemas + "    A: {$ref: 'other.yaml'}", ""},
		{"a schema's field", "a.yaml", schemas + "    A: {properties: {b: {}, c: {}}}", schemas + "    A: {properties: {b: {}}}", "openapi A.c"},
		{"a field in a field that is moved out", "a.yaml", schemas + "    A: {properties: {b: {properties: {c: {}}}}}", schemas + "    A: {properties: {b: {$ref: '#/components/schemas/B'}}}\n    B: {properties: {c: {}}}", ""},
		{"a call", "a.proto", "service S { rpc A(M) returns (M); rpc B(M) returns (M); }", "service S { rpc A(M) returns (M); }", "proto S.B"},
		{"a schema that has its number in the title", "a.schema.json", `{"$schema": "https://json-schema.org/x", "title": "A v1", "properties": {"b": {}}}`, `{"$schema": "https://json-schema.org/x", "title": "A v2", "properties": {"b": {}}}`, ""},
		{"a method of a class", "a.ts", "export class A { b: 1; go() {} }", "export class A { b: 1 }", ""},
		{"a whole message", "a.proto", "message A { string b = 1; message C { int32 d = 1; } }\nmessage E {}", "message E {}", "proto A"},
	} {
		if got := names(Removed(of(c.path, c.then), of(c.path, c.now)).Names); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// What was not read is not taken for what was removed.
func TestRemoved_UnreadIsNotRemoved(t *testing.T) {
	then := of("a.go", pair, "b.go", "package a\ntype B struct { X int `json:\"x\"` }")
	for name, c := range map[string]struct {
		now  Surface
		want string
	}{
		"cut":                    {of("a.go", pair[:30], "b.go", "package a"), "json B.x"},
		"empty":                  {of("a.go", "", "b.go", "package a"), "json B.x"},
		"not given":              {Merge([]Surface{Of("a.go", nil), Of("b.go", []byte("package a"))}), ""},
		"moved to one that is":   {of("c.go", pair+"{", "b.go", "package a"), "json B.x"},
		"another file is broken": {of("a.go", alone, "b.go", "package a\ntype B struct { X int `json:\"x\"` }", "z.go", "package {"), "json A.c"},
		"another format is":      {of("a.go", alone, "b.go", "package a\ntype B struct { X int `json:\"x\"` }", "z.proto", "message A { string c = 1;"), "json A.c"},
	} {
		if got := names(Removed(then, c.now).Names); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestRemoved_IntoANoteOfAScript(t *testing.T) {
	then := of("a.ts", "export interface A { b: 1 }\nexport interface C { d: 1 }")
	now := of("b.js", "/**\n * @typedef {{b: number,\n *   e?: {f: 1}}} A\n */\nx()", "a.ts", "")
	now.Unread = nil
	if got := names(Removed(then, now).Names); got != "typescript C" {
		t.Errorf("%q", got)
	}
}

func TestVersionRaised(t *testing.T) {
	version := func(v string) Surface { return of("api/v.go", "package api\nconst APIVersion = "+v) }
	for _, c := range []struct {
		then, now string
		want      bool
	}{
		{"1", "2", true}, {"9", "10", true}, {"2", "2", false}, {"2", "1", false}, {`"1.9.0"`, `"1.10.0"`, true}, {`"v1"`, `"v1"`, false},
		{`"1.2"`, `"1.2.1"`, true}, {`"2024-01-05"`, `"2024-02-01"`, true}, {`"alpha"`, `"beta"`, true}, {"base + 1", "base + 1", false},
		{"99999999999999999999998", "99999999999999999999999", true},
	} {
		if got := VersionRaised(version(c.then), version(c.now)); got != c.want {
			t.Errorf("%s, then %s: %v", c.then, c.now, got)
		}
	}
	none := of("a.go", "package a")
	for name, c := range map[string]struct {
		then, now Surface
		want      bool
	}{
		"no number at all":   {none, none, false},
		"a number is new":    {none, version("1"), true},
		"the number is gone": {version("1"), none, false},
		"and may be unread":  {version("1"), of("api/v.go", "package"), true},
		"in another folder":  {version("1"), of("contract/v.go", "package c\nconst APIVersion = 2"), true},
		"one of two":         {of("api/v.go", "package a\nconst AVersion = 1\nconst BVersion = 1"), of("api/v.go", "package a\nconst AVersion = 1\nconst BVersion = 2"), true},
		"proto":              {of("a.proto", "package x.v1;"), of("a.proto", "package x.v2;"), true},
	} {
		if got := VersionRaised(c.then, c.now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMerge_OrderDoesNotMatter(t *testing.T) {
	all := []Surface{of("a.go", pair), of("b.go", pair), of("a.ts", "export enum E { A }"), of("api/v.go", "package a\nconst AVersion = 1"), of("api/w.go", "package a\nconst AVersion = 2"), of("z.go", "{")}
	want := Merge(all)
	slices.Reverse(all)
	got := Merge(all)
	if names(got.Names) != names(want.Names) || got.Versions["api AVersion"] != "2" || want.Versions["api AVersion"] != "2" || len(got.Unread) != 1 {
		t.Errorf("%+v\n%+v", got, want)
	}
	if len(Removed(of("a.go", pair), of("a.go", alone, "b.go", pair)).Names) != 0 {
		t.Error("the name is still there")
	}
}
