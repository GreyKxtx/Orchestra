package checks

import (
	"slices"
	"testing"
)

type errorsCase struct {
	name  string
	files map[string]string
	want  []string
}

func testErrors(t *testing.T, sub string, cases []errorsCase) {
	t.Helper()
	for _, c := range cases {
		if got := kindsIn(t, sub, c.files); !slices.Equal(got, append([]string{}, c.want...)) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestErrorsTimeout_Go(t *testing.T) {
	const closed = "\nfunc use(r *http.Response, err error) { r.Body.Close() }"
	testErrors(t, "errors.no_timeout", []errorsCase{
		{"http.Get and its like", inGo("net/http", `func f() { use(http.Get("a")); use(http.Post("a", "b", nil)); use(http.DefaultClient.Get("a")) }`+closed),
			[]string{"no_timeout http.Get", "no_timeout http.Post", "no_timeout http.DefaultClient.Get"}},
		{"the client all use has one", inGo("net/http time", `func init() { http.DefaultClient.Timeout = time.Second }; func f() { use(http.Get("a")) }`+closed), nil},
		{"a client of the function", inGo("net/http", `func f() { c := &http.Client{}; use(c.Get("a")) }`+closed), []string{"no_timeout http.Client"}},
		{"a request without a context", inGo("net/http", `func f() { c := http.Client{}; req, err := http.NewRequest("GET", "a", nil); use(c.Do(req)) }`+closed), []string{"no_timeout http.Client"}},
		{"a client kept, requests without a context", inGo("net/http", `var c = &http.Client{}; func f() { req, err := http.NewRequest("GET", "a", nil); use(c.Do(req)) }`+closed), []string{"no_timeout http.Client"}},
		{"a client with a limit", inGo("net/http time", `func f() { c := &http.Client{Timeout: time.Second}; use(c.Get("a")) }`+closed), nil},
		{"the limit is set after", inGo("net/http time", `func f() { c := &http.Client{}; c.Timeout = time.Second; use(c.Get("a")) }`+closed), nil},
		{"a request with a context", inGo("context net/http", `func f(ctx context.Context) { c := &http.Client{}; req, err := http.NewRequestWithContext(ctx, "GET", "a", nil); use(c.Do(req)) }`+closed), nil},
		{"the context is given after", inGo("context net/http", `func f(ctx context.Context) { req, err := http.NewRequest("GET", "a", nil); req = req.WithContext(ctx); use(http.DefaultClient.Do(req)) }`+closed), nil},
		{"nobody sees how it is used", inGo("net/http", `func f() *http.Client { return &http.Client{} }`), nil},

		{"a command", inGo("os/exec", `func f() { cmd := exec.Command("a"); cmd.Dir = "b"; cmd.Run() }`), []string{"no_timeout exec.Command"}},
		{"started and waited for", inGo("os/exec", `func f() { cmd := exec.Command("a"); cmd.Start(); cmd.Wait() }`), []string{"no_timeout exec.Command"}},
		{"waited for elsewhere", inGo("os/exec", `func f() { cmd := exec.Command("a"); cmd.Start(); go func() { cmd.Wait() }() }`), nil},
		{"stopped by hand", inGo("os/exec time", `func f() { cmd := exec.Command("a"); time.AfterFunc(9, func() { cmd.Process.Kill() }); cmd.Run() }`), nil},
		{"a person sits at it", inGo("os os/exec", `func f() { cmd := exec.Command("a"); cmd.Stdin = os.Stdin; cmd.Run() }`), nil},
		{"a person sits at it in a session", inGo("os/exec", `func f(s Session) { cmd := exec.Command("a"); cmd.Stdin = s.Stdin; cmd.Run() }`), nil},
		{"given to somebody", inGo("os/exec", `func f() *exec.Cmd { return exec.Command("a") }`), nil},

		{"net.Dial", inGo("net", `func f(a string) { net.Dial("tcp", a) }`), []string{"no_timeout net.Dial"}},
		{"what does not wait", inGo("net", `func f(a string) { net.Dial("udp", a); net.Dial("unix", a); net.DialTimeout("tcp", a, 9) }`), nil},

		{"a server", inGo("net/http", `func f(h http.Handler) { s := http.Server{Handler: h}; s.ListenAndServe() }; func g() { http.ListenAndServe(":1", nil) }`), []string{"no_timeout http.Server", "no_timeout http.ListenAndServe"}},
		{"a server with a limit", inGo("net/http", `func f() { s := &http.Server{ReadTimeout: 9}; q := &http.Server{}; q.ReadHeaderTimeout = 9; use(s, q) }`), nil},
		{"a test", map[string]string{"a_test.go": "package a\n\nimport \"net/http\"\n\nfunc f() { http.Get(\"a\") }\n"}, nil},
	})
}

func TestErrorsTimeout_Scripts(t *testing.T) {
	testErrors(t, "errors.no_timeout", []errorsCase{
		{"fetch", inTS("fetch(a)\nwindow.fetch(a, { method: 'POST' })"), []string{"no_timeout fetch", "no_timeout fetch"}},
		{"fetch that can be stopped", inTS("fetch(a, { signal }); fetch(a, { signal: s, method }); fetch(a, { ...rest }); fetch(a, options)"), nil},
		{"fetch in a race", inTS("Promise.race([fetch(a), late(1000)])"), nil},
		{"a request made elsewhere", inTS("self.addEventListener('fetch', (e) => e.respondWith(fetch(e.request)))"), nil},
		{"a fetch of one's own", inTS("function f(fetch: F) { fetch(a) }"), nil},
		{"a fetch from elsewhere", inTS("import { fetch } from './mine'\nfetch(a)"), nil},
		{"a method called fetch", inTS("repository.fetch(a)"), nil},
		{"programs", inTS("import { exec, execFileSync as run } from 'child_process'\nimport * as cp from 'node:child_process'\nexec('a', done)\nrun('a', ['b'])\ncp.spawnSync('a', args, { cwd })"),
			[]string{"no_timeout exec", "no_timeout execFileSync", "no_timeout spawnSync"}},
		{"required", map[string]string{"a.js": "const { execSync } = require('child_process')\nconst cp = require('child_process')\nconst later = promisify(cp.exec)\nexecSync('a')\nlater('b')\n"},
			[]string{"no_timeout execSync", "no_timeout exec"}},
		{"programs with a limit", inTS("import { exec, execFile, execSync } from 'child_process'\nexec('a', { timeout: 5 }, done)\nexecFile('a', [], { signal })\nexecSync('a', options)\nexecFile('a', [], options, done)"), nil},
		{"a person sits at it", inTS("import { execSync } from 'child_process'\nexecSync('a', { stdio: 'inherit' })"), nil},
		{"not a program", inTS("import { spawn } from 'child_process'\nspawn('a')\nconst exec = 1;\n/a/.exec(b)"), nil},
	})
}
