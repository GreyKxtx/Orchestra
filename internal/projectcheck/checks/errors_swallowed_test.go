package checks

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func TestErrorsSwallowed_Dropped(t *testing.T) {
	const load = "\n\nfunc load() (string, error) { return \"\", failed }\n\ntype S struct{}\n\nfunc (s *S) get() (int, error) { return 0, failed }\n\nfunc find() (string, bool) { return \"\", false }"
	testErrors(t, "errors.swallowed", []errorsCase{
		{"of the standard library", inGo("os strconv", `func f(s string) { n, _ := strconv.Atoi(s); data, _ := os.ReadFile(s); use(n, data) }`), []string{"dropped_error strconv.Atoi", "dropped_error os.ReadFile"}},
		{"of the package", inGo("", `func f() { v, _ := load(); use(v) }`+load), []string{"dropped_error load"}},
		{"of a method", inGo("", `func (s *S) f() { v, _ := s.get(); use(v) }; func g(a S) { v, _ := a.get(); use(v) }; func h() { b := &S{}; v, _ := b.get(); use(v) }`+load),
			[]string{"dropped_error s.get", "dropped_error a.get", "dropped_error b.get"}},
		{"of an interface", inGo("", `type I interface{ get() (int, error) }; func f(i I) { v, _ := i.get(); use(v) }`), []string{"dropped_error i.get"}},
		{"put into a field", inGo("", `func f(c *C) { c.name, _ = load() }`+load), []string{"dropped_error load"}},
		{"of a command", inGo("os/exec", `func f() { out, _ := exec.Command("a").Output(); use(out) }`), []string{"dropped_error exec.Command.Output"}},

		{"nothing of it is used", inGo("os", `func f(n string) { _, _ = os.ReadFile(n); _ = os.Remove(n) }`), nil},
		{"no error", inGo("", `func f(m map[string]int, x any) { v, _ := find(); n, _ := m["a"]; s, _ := x.(string); use(v, n, s) }`+load), nil},
		{"said why", inGo("strconv", "func f(s string) {\n\tn, _ := strconv.Atoi(s) // 0 is no number either\n\t// checked by the caller\n\tm, _ := strconv.Atoi(s)\n\tuse(n, m)\n}"), nil},
		{"told by the value", inGo("", `func f() { v, _ := load(); if v == "" { v = "a" }; use(v) }`+load), nil},
		{"told by how long it is", inGo("os", `func f(n string) { v, _ := os.ReadFile(n); if len(v) < 9 { return }; use(v) }`), nil},
		{"on the way out with another", inGo("io net/http", `func f(r *http.Response) error { if r.StatusCode != 200 { body, _ := io.ReadAll(r.Body); return fail(body) }; return nil }`), nil},
		{"not on the way out", inGo("io net/http", `func f(r *http.Response) error { if r.StatusCode != 200 { body, _ := io.ReadAll(r.Body); use(body); return nil }; return nil }`), []string{"dropped_error io.ReadAll"}},
		{"asked at once", inGo("", `type T struct{}; func (t *T) is() (bool, error) { return false, failed }; func f(t *T) { if ok, _ := t.is(); ok { use() } }`), nil},
		{"a number a pattern found", inGo("strconv", `func f(s string) { m := re.FindStringSubmatch(s); n, _ := strconv.Atoi(m[1]); all := re.FindAllStringSubmatch(s, -1); k, _ := strconv.Atoi(all[0][1]); use(n, k) }`), nil},
		{"the one without an error", inGo("", `func must() string { v, _ := load(); return v }`+load), nil},
		{"what cannot fail", inGo("net/url", `func f() { v, _ := url.Parse("https://example.com"); use(v) }`), nil},
		{"a method of nobody knows what", inGo("", `func f() { s := other(); v, _ := s.get(); use(v) }`+load), nil},
		{"a local of the same name", inGo("", `func f(load func() (string, int)) { v, _ := load(); use(v) }`+load), nil},
		{"two of that name that differ", map[string]string{
			"a.go": "package a\n\nfunc f() { v, _ := load(); use(v) }\n", "b.go": "//go:build linux\n\npackage a\n\nfunc load() (int, error) { return 0, failed }\n",
			"c.go": "//go:build !linux\n\npackage a\n\nfunc load() (int, bool) { return 0, false }\n"}, nil},
		{"a test", map[string]string{"a_test.go": "package a\n\nimport \"os\"\n\nfunc f() { v, _ := os.ReadFile(\"a\"); use(v) }\n"}, nil},
	})
}

func TestErrorsSwallowed_NobodyWroteAMinifiedFile(t *testing.T) {
	withScripts(t)
	line := "try{a()}catch(e){}" + strings.Repeat("a(1);", 200) + "\n"
	testErrors(t, "errors.swallowed", []errorsCase{
		{"minified", map[string]string{"a.js": line}, nil},
		{"by hand, with a long line of data", map[string]string{"a.js": strings.Repeat("a(1)\n", 60) + "try{a()}catch(e){}\nconst data = \"" + strings.Repeat("a", 99999) + "\"\n"}, []string{"empty_catch catch"}},
	})
}

func TestErrorsSwallowed_NamesTheFileThatSaysSo(t *testing.T) {
	o := outcomeOf(t, registered(t, "errors.swallowed"), map[string]string{
		"go.mod": "module example.com/a\n", "a.go": "package a\n\nimport \"example.com/a/b\"\n\nfunc f() { v, _ := b.Load(); use(v) }\n",
		"b/b.go": "package b\n\nfunc Load() (int, error) { return 0, failed }\n",
	})
	if len(o.Findings) != 1 || len(o.Findings[0].Places) != 2 || o.Findings[0].Places[1].File != "b/b.go" || o.Findings[0].Places[1].Line != 3 {
		t.Errorf("%+v", o.Findings)
	}
}

// Two systems have a load of their own, and it can fail in one of them alone.
func TestErrorsSwallowed_AFileNobodySawMayTellOtherwise(t *testing.T) {
	const caller = "package a\n\nfunc f() { v, _ := load(); use(v) }\n"
	files := map[string]string{"a.go": caller, "b_linux.go": "package a\n\nfunc load() (int, error) { return 0, failed }\n", "c_windows.go": "package a\n\nfunc load() (int, error) { return 0, nil }\n"}
	const half = "package a\n\nfunc load() (int, error) { return 0, nil \n"
	see := func(name string, found, held int) {
		t.Helper()
		if o := outcomeOf(t, registered(t, "errors.swallowed"), files); len(o.Findings) != found || len(o.Held) != held {
			t.Errorf("%s: %d findings and %d held, want %d and %d", name, len(o.Findings), len(o.Held), found, held)
		}
	}
	see("all seen", 0, 0)
	files["c_windows.go"] = half
	see("one half edited", 0, 1)
	delete(files, "c_windows.go")
	files["c_test.go"], files["d/d.go"] = half, half
	see("a test, and another folder", 1, 0)
	files["a.go"], files["c_windows.go"] = "package a\n\nimport \"os\"\n\nfunc f() { v, _ := os.ReadFile(\"a\"); use(v) }\n", half
	see("the standard library", 1, 0)
	files["go.mod"], files["a.go"] = "module example.com/a\n", "package a\n"
	files["e/e.go"] = "package e\n\nimport \"example.com/a\"\n\nfunc f() { v, _ := a.Load(); use(v) }\n"
	files["b_linux.go"] = "package a\n\nfunc Load() (int, error) { return 0, failed }\n"
	see("in the folder of what is called", 0, 1)
}

// Scripts are off, and the line says so.
func TestErrorsSwallowed_ScriptsAreNotLookedAt(t *testing.T) {
	c := registered(t, "errors.swallowed")
	o := outcomeOf(t, c, map[string]string{"a.go": "package a\n\nfunc f() {}\n", "b.ts": "try { a() } catch {}\ntry { b() } catch {}\n"})
	if len(o.Findings) > 0 || !strings.Contains(o.Partial, "typescript") {
		t.Errorf("%d findings, partial %q", len(o.Findings), o.Partial)
	}
	if !strings.Contains(c.Trial, "TypeScript") || !strings.Contains(c.Trial, "fewer than half") || !strings.Contains(c.Trial, "overwritten") || !strings.Contains(c.Trial, "about six in ten") {
		t.Errorf("Trial does not say what is off and why, what was hardly met, or how many are right: %q", c.Trial)
	}
}

// What never gives an error may be asked without looking.
func TestErrorsSwallowed_OfWhatNeverFails(t *testing.T) {
	testErrors(t, "errors.swallowed", []errorsCase{
		{"never", inGo("", "func f() { n, _ := g(); use(n) }\nfunc g() (int, error) { if a() { return 1, nil }; b(func() error { return c() }); return 2, nil }"), nil},
		{"on one way", inGo("", "func f() { n, _ := g(); use(n) }\nfunc g() (int, error) { if a() { return 1, nil }; return 2, c() }"), []string{"dropped_error g"}},
		{"by its name", inGo("", "func f() { n, _ := g(); use(n) }\nfunc g() (n int, err error) { err = c(); return }"), []string{"dropped_error g"}},
		{"handed on", inGo("", "func f() { n, _ := g(); use(n) }\nfunc g() (int, error) { return h() }"), []string{"dropped_error g"}},
		{"changed when it ends", inGo("", "func f() { n, _ := g(); use(n) }\nfunc g() (n int, err error) { defer func() { err = c() }(); return 1, nil }"), []string{"dropped_error g"}},
	})
}

func TestErrorsSwallowed_Overwritten(t *testing.T) {
	testErrors(t, "errors.swallowed", []errorsCase{
		{"overwritten", inGo("", `func f() error { err := a(); err = b(); return err }`), []string{"overwritten_error err"}},
		{"overwritten beside a value", inGo("", `func f() error { x, err := a(); y, err := b(x); use(y); return err }`), []string{"overwritten_error err"}},
		{"not read any more", inGo("", `func f() { err := a(); if err != nil { return }; err = b() }`), []string{"overwritten_error err"}},
		{"in a case", inGo("", `func f(n int) error { var err error; switch n { case 1: err = a(); err = b() }; return err }`), []string{"overwritten_error err"}},

		{"read by the next", inGo("", `func f() error { err := a(); err = wrap(err); return err }`), nil},
		{"read between", inGo("", `func f() error { err := a(); if err == nil { err = b() }; return err }`), nil},
		{"in one of two ways", inGo("", `func f(x bool) error { err := a(); if x { err = b() }; return err }`), nil},
		{"read by a closure", inGo("", `func f() { var err error; defer func() { use(err) }(); err = a(); err = b() }`), nil},
		{"a closure has its own", inGo("", `func f() error { go func() { err := a(); use(err) }(); err := b(); return err }`), nil},
		{"given back by its name", inGo("", `func f() (err error) { err = a(); return }`), nil},
		{"in a loop", inGo("", `func f() { var err error; for { if err != nil { return }; err = a() } }`), nil},
		{"somebody has its address", inGo("", `func f() { var err error; keep(&err); err = a(); err = b() }`), nil},
		{"a field of that name", inGo("", `func f(s *S) { s.err = a(); s.err = b() }`), nil},
		{"said why", inGo("", "func f() error {\n\t// the second time tells\n\terr := a()\n\terr = b()\n\treturn err\n}"), nil},
		{"begun with one", inGo("errors", `func f() error { err := errors.New("a"); err = b(); return err }`), nil},
	})
}

func TestErrorsSwallowed_EmptyCatch(t *testing.T) {
	withScripts(t)
	testErrors(t, "errors.swallowed", []errorsCase{
		{"empty", inTS("try { a() } catch (e) {}\ntry { a() } catch { }"), []string{"empty_catch catch", "empty_catch catch"}},
		{"gives back nothing", inTS("function f() { try { return a() } catch { return undefined } }\nfunction g() { try { return a() } catch { return [] } }\nfunction h() { try { return a() } catch { return } }"),
			[]string{"empty_catch catch", "empty_catch catch", "empty_catch catch"}},
		{"says why", inTS("try { a() } catch { /* not there yet */ }\n\n\ntry {\n  a()\n} catch {} // old browsers\n\n\n// best effort\ntry {\n  a()\n} catch {\n}"), nil},
		{"does something", inTS("try { a() } catch (e) { log(e) }\nfunction f() { try { return a() } catch (e) { return e } }"), nil},
		{"an answer", inTS("function f() { try { a(); return true } catch { return false } }"), nil},
		{"asking whether it is there", inTS("let s; try { s = fs.statSync(a) } catch {}\ntry { x = require('x') } catch {}\nfunction f() { try { return new URL(String(a)).href } catch { return null } }"), nil},
		{"made to see whether it can be", inTS("function f(s) { try { return new Range(s).text } catch { return null } }\nclass T { static of(s) { try { return new this(s) } catch { return null } } }"), nil},
		{"waiting for one that was made", inTS("async function f(s) { try { return await new Client(s).load() } catch { return null } }\nasync function g(s) { try { return await new Promise(s) } catch { return null } }"),
			[]string{"empty_catch catch", "empty_catch catch"}},
		{"an answer given after", inTS("function f() { try { a(); return true } catch {} return false }\ntry { b = !!(c + '') } catch {}"), nil},
		{"asking and then doing", inTS("try { fs.statSync(a); write(a) } catch {}"), []string{"empty_catch catch"}},
		{"tidying up", inTS("try { fs.unlinkSync(a) } catch {}\ntry { socket.close(); } catch {}"), nil},
	})
}

func TestErrorsSwallowed_ALongFunctionTakesNoLongTime(t *testing.T) {
	src := "package a\n\nfunc f() error {\n\terr := a()\n" + strings.Repeat("\terr = a()\n\tv, _ = f()\n", 10000) + "\treturn err\n}\n"
	start := time.Now()
	o := outcomeOf(t, registered(t, "errors.swallowed"), map[string]string{"a.go": src})
	if o.State != rules.StateDone || len(o.Unseen) > 0 || len(o.Findings) == 0 {
		t.Errorf("%s, unseen %v, %d findings", o.State, o.Unseen, len(o.Findings))
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("it took %s", d)
	}
}

// withScripts turns scripts on for a test.
func withScripts(t *testing.T) {
	had := swallowedLangs
	swallowedLangs = append(slices.Clone(had), rules.Scripts...)
	t.Cleanup(func() { swallowedLangs = had })
}

func TestErrorsSwallowed_InScriptsAPlaceIsOneFindingToo(t *testing.T) {
	for _, c := range []errorsCase{
		{"a program", inTS("import { execSync } from 'child_process'\nfunction v() {\n  try { return execSync('git rev-parse HEAD').toString() } catch { return null }\n}"), nil},
		{"fetch", inTS("async function v() {\n  try { await fetch('/a') } catch {}\n}"), nil},
		{"on another line", inTS("async function v() {\n  try {\n    await fetch('/a')\n  } catch {}\n}"), []string{"no_timeout fetch"}},
	} {
		testErrors(t, "errors.no_timeout", []errorsCase{{c.name + ", scripts off", c.files, kindsIn(t, "errors.no_timeout", c.files)}})
		if n := len(kindsIn(t, "errors.no_timeout", c.files)); n != 1 {
			t.Errorf("%s: %d waits found with scripts off", c.name, n)
		}
		t.Run(c.name, func(t *testing.T) {
			withScripts(t)
			testErrors(t, "errors.no_timeout", []errorsCase{c})
			testErrors(t, "errors.swallowed", []errorsCase{{c.name, c.files, []string{"empty_catch catch"}}})
		})
	}
}
