package apidiff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestOf_LineDirectives(t *testing.T) {
	const src = "package a\n//line x.y:700\ntype A struct {\n\tB int `json:\"b\"`\n}\n/*line z.go:77:1*/ const MethodA = \"a.b\"\n"
	for _, n := range Of("a.go", []byte(src)).Names {
		if want := map[string]int{"A.b": 4, "a.b": 6}[n.Name]; n.Line != want || n.File != "a.go" {
			t.Errorf("%+v, want line %d", n, want)
		}
	}
}

// A call is a route only when it is known what it is called on.
func TestOf_WhoServesARoute(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a client", "func f() { c.Get(\"/users/1\", &out) }", ""},
		{"a cache", "func f() { cache.Delete(\"/tmp/a\", true) }", ""},
		{"a client by its type", "import \"x/resty\"\nfunc f(c *resty.Client, body []byte) { c.Post(\"/a\", body) }", ""},
		{"the client of the library", "import \"net/http\"\nfunc f(r *http.Client) { r.Post(\"/a\", body, x) }", ""},
		{"a handler nobody can be", "import \"github.com/go-chi/chi/v5\"\nfunc f(r chi.Router) { r.Get(\"/a\", nil); r.Get(\"/b\", \"x\"); r.Get(\"/c\", &x); r.Get(\"/d\", []byte(\"x\")) }", ""},
		{"a request with the name of the router", "import (\"net/http\"; \"github.com/go-chi/chi\")\nfunc f(r chi.Router) { r.Get(\"/a\", func(w http.ResponseWriter, r *http.Request) { r.Get(\"/b\", h) }); r.Get(\"/c\", h) }", "GET /a; GET /c"},

		{"the library itself", "import \"net/http\"\nfunc f() { http.HandleFunc(\"/a\", h); http.Handle(\"/b\", &x{}); http.Get(\"/c\", h) }", "/a; /b"},
		{"by another name", "import web \"net/http\"\nfunc f() { m := web.NewServeMux(); m.HandleFunc(\"/a\", h) }", "/a"},
		{"made there", "import \"github.com/go-chi/chi/v5\"\nfunc f() { r := chi.NewRouter(); r.Get(\"/a\", h); r.With(m).Post(\"/b\", h); r.Route(\"/c\", func(r chi.Router) { r.Put(\"/d\", h) }) }", "GET /a; POST /b; PUT /d"},
		{"groups", "import \"github.com/labstack/echo/v4\"\nfunc f() { var e = echo.New(); g := e.Group(\"/x\"); g.GET(\"/a\", s.list, auth); { h := g.Group(\"/y\"); h.Any(\"/b\", k) } }", "/b; GET /a"},
		{"a field", "import \"github.com/gorilla/mux\"\ntype S struct { x int; routes *mux.Router }\nfunc (s *S) f() { s.routes.HandleFunc(\"/a\", s.a).Methods(\"GET\"); s.routes.PathPrefix(\"/v\").Subrouter().Handle(\"/b\", s) }", "/a; /b"},
		{"one that holds it", "import \"net/http\"\ntype S struct { *http.ServeMux }\nfunc f() { s := &S{}; s.HandleFunc(\"/a\", h) }", "/a"},
		{"one of the package", "import \"net/http\"\nvar m = http.NewServeMux()\nfunc init() { m.HandleFunc(\"/a\", h) }", "/a"},
		{"one a function gives", "import \"net/http\"\nfunc make() *http.ServeMux { return nil }\nfunc f() { make().HandleFunc(\"/a\", h) }", "/a"},
		{"set later", "import \"github.com/gofiber/fiber/v2\"\nfunc f() { var a *fiber.App; if x { a = fiber.New() }; a.Get(\"/a\", h) }", "GET /a"},
		{"the verb before the path", "import (\"github.com/julienschmidt/httprouter\"; \"github.com/go-chi/chi\")\nfunc f() { r := httprouter.New(); r.Handle(\"GET\", \"/a/:b\", h); c := chi.NewMux(); c.MethodFunc(\"PUT\", \"/c\", h) }", "GET /a/{}; PUT /c"},

		{"nobody knows on what", "func (s *Server) f() { s.mux.HandleFunc(\"GET /a\", h) }", "?"},
		{"it looks like one", "func f() { router.Get(\"/a\", h); router.Get(\"/b\", h) }", "?"},
		{"a library is there", "import \"github.com/go-chi/chi\"\nfunc f() { x.Get(\"/a\", h) }\nvar _ chi.Router", "?"},
		{"one of another package", "import \"x/web\"\nfunc f(r web.Router) { r.Get(\"/a\", h) }", "?"},
		{"a thing that keeps things", "import \"github.com/go-chi/chi\"\nfunc f() { cache.Get(\"/a\", v); s.client.Post(\"/a\", body) }\nvar _ chi.Router", ""},
	} {
		s := Of("a.go", []byte("package a\n"+c.src))
		var got []string
		for _, n := range s.Names {
			if n.Kind == Route {
				got = append(got, n.Name)
			}
		}
		for range s.Unread {
			got = append(got, "?")
		}
		if text := strings.Join(got, "; "); text != c.want {
			t.Errorf("%s: %q, want %q %+v", c.name, text, c.want, s.Unread)
		}
	}
}

func TestRemoved_RouteOfWhatIsNotKnown(t *testing.T) {
	const known = "package a\nimport \"net/http\"\nfunc f(m *http.ServeMux) { m.HandleFunc(\"/a\", h); m.HandleFunc(\"/b\", h) }"
	for _, c := range []struct{ name, then, now, want string }{
		{"a client", "package a\nfunc f() { c.Get(\"/users/1\", &out) }", "package a", ""},
		{"a cache", "package a\nfunc f() { cache.Delete(\"/tmp/a\", true) }", "package a", ""},
		{"it is there still, on something", known, "package a\nfunc f() { s.mux.HandleFunc(\"/a\", h) }", "route /b"},
		{"any verb, now one on something", known, "package a\nfunc f() { s.mux.HandleFunc(\"GET /a\", h); s.mux.HandleFunc(\"/b\", h) }", ""},
		{"out of a group, on something", "package a\nimport \"github.com/gin-gonic/gin\"\nfunc f(g *gin.RouterGroup) { g.GET(\"/a\", h) }", "package a\nfunc f() { s.router.GET(\"/v1/a\", h) }", ""},
		{"it was on something", "package a\nfunc f() { s.mux.HandleFunc(\"/a\", h) }", "package a", ""},
	} {
		if got := names(Removed(of("a.go", c.then), of("a.go", c.now)).Names); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// Of the other names of the file all is known.
	then, now := of("api/a.go", pair+"const AVersion = 1"), of("api/a.go", alone+"func f() { s.mux.HandleFunc(\"/a\", h) }")
	if got := names(Removed(then, now).Names); got != "json A.c" || VersionRaised(then, now) {
		t.Errorf("%q", got)
	}
}

func manyFields(types int) string {
	return "package a\n" + repeat(types, "type T# struct { A int `json:\"a#\"`; B int `json:\"b#\"` }\n") + "type Zed struct { K int `json:\"key\"` }\n"
}

func TestRemoved_EarlyIsSaid(t *testing.T) {
	then := of("a.go", manyFields(9000))
	for _, gaps := range []int{0, 100, 300} {
		files := []string{"b.go", "package a"}
		for i := range gaps {
			files = append(files, fmt.Sprintf("z%d.go", i), fmt.Sprintf("package a\nx := { T%d, Zed", i))
		}
		start := time.Now()
		got := Removed(then, of(files...))
		if len(got.Names) != 18_001 || got.Early || got.Names[18_000].Name != "Zed.key" || len(got.Unread) != gaps {
			t.Errorf("%d gaps: %d names, early %v, %d unread", gaps, len(got.Names), got.Early, len(got.Unread))
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("took %v", took)
		}
	}
	for _, most := range []int{0, 1, 100, 20_000} {
		if got, _ := removed(then, of("b.go", "package a"), most); !got.Early || len(got.Names) > most {
			t.Errorf("%d steps: %d names, early %v", most, len(got.Names), got.Early)
		}
	}
	if got := Removed(of("a.go", "package a", "b.go", "{", "c.go", "{"), of("a.go", "package a", "b.go", "{")); got.Early || len(got.Unread) != 2 {
		t.Errorf("%+v", got)
	}
}

func TestRemoved_ATypeWithLittleIsNoOther(t *testing.T) {
	const a = "package a\ntype A struct { ID int `json:\"id\"` }"
	for _, c := range []struct{ name, then, now, want string }{
		{"one that has its only field", a, "package a\ntype B struct { ID int `json:\"id\"`; X int `json:\"x\"` }", "json A.id"},
		{"one with that field only", a, "package a\ntype B struct { ID int `json:\"id\"` }", ""},
		{"it grew by one", "package a\ntype A struct { X int `json:\"x\"`; Y int `json:\"y\"`; Z int `json:\"z\"` }", "package a\ntype B struct { X int `json:\"x\"`; Y int `json:\"y\"`; Z int `json:\"z\"`; N int `json:\"n\"` }", ""},
	} {
		if got := names(Removed(of("a.go", c.then), of("a.go", c.now)).Names); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// There may be very many that have one field of it.
	then := of("a.go", "package a\ntype A struct { ID int `json:\"id\"`; Z int `json:\"z\"` }")
	now := of("a.go", "package a\n"+repeat(500, "type B# struct { ID int `json:\"id\"`; Z int `json:\"y\"` }\n")+repeat(500, "type C# struct { ID int `json:\"i\"`; Z int `json:\"z\"` }\n")+"type D struct { ID int `json:\"id\"`; Z int `json:\"z\"` }")
	if got := Removed(then, now); len(got.Names) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestRaisedFor(t *testing.T) {
	yaml := func(title, version string) string {
		return "openapi: 3\ninfo: {title: " + title + ", version: " + version + "}\npaths: {/a: {get: {}}}"
	}
	number := func(v string) string { return "package a\nconst AVersion = " + v }
	for _, c := range []struct {
		name      string
		n         Name
		then, now Surface
		want      bool
	}{
		{"its own description", Name{OpenAPI, "GET /a", "x.yaml", 1}, of("x.yaml", yaml("X", "1"), "y.yaml", yaml("Y", "1")), of("x.yaml", yaml("X", "2"), "y.yaml", yaml("Y", "1")), true},
		{"another description", Name{OpenAPI, "GET /a", "x.yaml", 1}, of("x.yaml", yaml("X", "1"), "y.yaml", yaml("Y", "1")), of("x.yaml", yaml("X", "1"), "y.yaml", yaml("Y", "2")), false},
		{"a constant elsewhere", Name{OpenAPI, "GET /a", "x.yaml", 1}, of("x.yaml", yaml("X", "1"), "api/v.go", number("1")), of("x.yaml", yaml("X", "1"), "api/v.go", number("2")), false},
		{"the folder it is in", Name{JSON, "A.b", "svc/api/v1/a.go", 1}, of("svc/api/v.go", number("1"), "api/v.go", number("7")), of("svc/api/v.go", number("2"), "api/v.go", number("7")), true},
		{"another folder", Name{JSON, "A.b", "svc/api/a.go", 1}, of("svc/api/v.go", number("1"), "api/v.go", number("1")), of("svc/api/v.go", number("1"), "api/v.go", number("2")), false},
		{"no folder of its own", Name{JSON, "A.b", "core/a.go", 1}, of("api/v.go", number("1")), of("api/v.go", number("2")), true},
		{"the numbers moved", Name{JSON, "A.b", "api/a.go", 1}, of("api/v.go", number("1")), of("contract/v.go", number("2")), true},
		{"a file for the next one", Name{Proto, "M", "v1/a.proto", 1}, of("v1/a.proto", "package x.v1;"), of("v2/a.proto", "package x.v2;"), true},
		{"the first number", Name{JSON, "A.b", "api/a.go", 1}, of("api/a.go", "package a"), of("api/v.go", number("1")), true},
		{"it may be unread", Name{JSON, "A.b", "api/a.go", 1}, of("api/v.go", number("1")), of("api/v.go", "{"), true},
		{"none", Name{JSON, "A.b", "a.go", 1}, of("a.go", alone), of("a.go", alone), false},
	} {
		if got := RaisedFor(c.n, c.then, c.now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestOf_WorkOfRoutesAndTypes(t *testing.T) {
	for name, c := range map[string]struct{ path, src string }{
		"a chain":        {"a.go", "package a\nfunc f() { r" + strings.Repeat(".Get(\"/a\", h)", 20_000) + " }"},
		"one in another": {"a.go", "package a\nfunc f() { g := r; " + strings.Repeat("{ g := g.Group(); g.Get(\"/a\", h); ", 5000) + strings.Repeat("}", 5000) + " }"},
		"types that hold others": {"a.go", "package a\ntype S0 struct{}\n" + repeat(5000, "type T# struct { T0; T1; T2; T3; T# }\n") +
			"func f(t T4) { " + strings.Repeat("t.HandleFunc(\"/a\", h); ", 20_000) + "}"},
		"many types": {"a.ts", repeat(100_000, "export type A# = 1\n")},
	} {
		start := time.Now()
		s := Of(c.path, []byte(c.src))
		if took := time.Since(start); took > 8*time.Second || len(s.Names)+len(s.Unread) == 0 {
			t.Errorf("%s: took %v", name, took)
		}
	}
}
