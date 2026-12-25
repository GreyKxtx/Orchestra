package mcpregistry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// stub is a registry that answers with body, and what it was asked.
func stub(t *testing.T, answer http.HandlerFunc) (*Client, *[]*http.Request) {
	t.Helper()
	var asked []*http.Request
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r)
		answer(w, r)
	}))
	t.Cleanup(ts.Close)
	return &Client{base: ts.URL + "/v0.1/servers", wait: 5 * time.Second}, &asked
}

func body(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) }
}

func TestSearch_SendsTheTextAndNothingElse(t *testing.T) {
	c, asked := stub(t, body(`{"servers":[],"metadata":{"count":0}}`))
	found, err := c.Search(context.Background(), "  my board & co ")
	if err != nil || len(found.Servers) != 0 || found.More {
		t.Fatalf("%+v %v", found, err)
	}
	if len(*asked) != 1 {
		t.Fatalf("%d requests", len(*asked))
	}
	r := (*asked)[0]
	if q := r.URL.Query(); q.Get("search") != "my board & co" || q.Get("version") != "latest" || len(q) != 3 || q.Get("limit") == "" {
		t.Errorf("asked %s", r.URL)
	}
	for name, v := range r.Header {
		if want := map[string]string{"User-Agent": "orchestra", "Accept": "application/json", "Accept-Encoding": "gzip"}[name]; want != v[0] {
			t.Errorf("%s: %s goes out", name, v)
		}
	}
	if r.ContentLength > 0 || r.Method != http.MethodGet {
		t.Errorf("%s with %d bytes", r.Method, r.ContentLength)
	}
	for _, none := range []string{"", "  ", strings.Repeat("x", 101), "a\nb"} {
		if _, err := c.Search(context.Background(), none); err == nil {
			t.Errorf("%q was asked", none)
		}
	}
	if len(*asked) != 1 {
		t.Errorf("a text that cannot be asked went out")
	}
}

func TestSearch_SaysWhyThereIsNoAnswer(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	other, askedOther := stub(t, body(`{"servers":[]}`))
	for name, tc := range map[string]struct {
		c    *Client
		want Problem
	}{
		"nobody there": {&Client{base: gone.URL, wait: 5 * time.Second}, Offline},
		"no such host": {&Client{base: "http://registry.invalid/v0.1/servers", wait: 5 * time.Second}, Offline},
		"slow": {func() *Client {
			c, _ := stub(t, func(_ http.ResponseWriter, r *http.Request) {
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
				}
			})
			c.wait = 100 * time.Millisecond
			return c
		}(), Slow},
		"slow to end": {func() *Client {
			c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, `{"servers":[`)
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
				}
			})
			c.wait = 200 * time.Millisecond
			return c
		}(), Slow},
		"a page":         {first(stub(t, body(`<html>sign in to the hotel</html>`))), Unreadable},
		"another shape":  {first(stub(t, body(`{"items":[]}`))), Unreadable},
		"a wrong type":   {first(stub(t, body(`{"servers":{"a":1}}`))), Unreadable},
		"too much":       {first(stub(t, body(`{"servers":[],"x":"`+strings.Repeat("x", maxAnswer)+`"}`))), Unreadable},
		"busy":           {first(stub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })), Refused},
		"broken":         {first(stub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })), Refused},
		"sent elsewhere": {first(stub(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.base, http.StatusFound) })), Refused},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := tc.c.Search(context.Background(), "board")
			var p Problem
			if !errors.As(err, &p) || p != tc.want {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if len(*askedOther) != 0 {
		t.Error("the text went to another host")
	}
}

func first(c *Client, _ *[]*http.Request) *Client { return c }

func one(t *testing.T, server string) Server {
	t.Helper()
	c, _ := stub(t, body(`{"servers":[{"server":`+server+`}],"metadata":{"nextCursor":"n"}}`))
	found, err := c.Search(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Servers) != 1 || !found.More {
		t.Fatalf("%+v", found)
	}
	return found.Servers[0]
}

func pack(more string) string {
	return `{"name":"io.example/board","description":"d","version":"1.2.3","packages":[{` + more + `}]}`
}

const stdio = `,"transport":{"type":"stdio"}`

func TestSearch_WhatCanBeAddedIsOneCommandOrOneAddress(t *testing.T) {
	npm := one(t, `{"name":"io.example/board","title":"Board","description":"Cards and lists","version":"1.2.3","websiteUrl":"https://board.example",
		"packages":[{"registryType":"npm","identifier":"@example/board-mcp","version":"1.2.3","runtimeHint":"npx","transport":{"type":"stdio"},
		"runtimeArguments":[{"type":"positional","value":"-y"}],
		"packageArguments":[{"type":"named","name":"--mode","value":"a=b,c:d+e"},{"type":"positional","value":"stdio"},{"type":"named","name":"--quiet"}],
		"environmentVariables":[{"name":"BOARD_TOKEN","isRequired":true,"isSecret":true},{"name":"BOARD_URL","isRequired":true,"default":"https://board.example"},{"name":"BOARD_LANG"}]}]}`)
	want := Server{
		ID: "io.example/board", Name: "board", Title: "Board", Description: "Cards and lists", Publisher: "io.example", Version: "1.2.3", Homepage: "https://board.example",
		Command: []string{"npx", "-y", "@example/board-mcp@1.2.3", "--mode", "a=b,c:d+e", "stdio"},
		Env:     []Variable{{Name: "BOARD_TOKEN", Secret: true}, {Name: "BOARD_URL", Value: "https://board.example"}}, Optional: []string{"BOARD_LANG"},
	}
	if !reflect.DeepEqual(npm, want) {
		t.Errorf("npm:\n%+v\nwant\n%+v", npm, want)
	}
	if got := one(t, pack(`"registryType":"pypi","identifier":"board-mcp","version":"2.0"`+stdio)); !reflect.DeepEqual(got.Command, []string{"uvx", "board-mcp@2.0"}) {
		t.Errorf("pypi: %+v", got)
	}
	far := one(t, `{"name":"com.example/far","description":"d","version":"1","remotes":[{"type":"sse","url":"https://far.example/sse"},{"type":"streamable-http","url":"https://far.example/mcp","headers":[{"name":"Authorization","value":"Bearer {far_token}","isRequired":true,"isSecret":true}]}]}`)
	if far.URL != "https://far.example/mcp" || !far.Bearer || far.Command != nil || far.Blocked != "" {
		t.Errorf("remote: %+v", far)
	}
}

// Everything in an entry was written by whoever published it.
func TestSearch_WhatCannotBeAddedAsItIsIsNotOffered(t *testing.T) {
	env := func(name string) string {
		return `"registryType":"npm","identifier":"b","version":"1.0.0"` + stdio + `,"environmentVariables":[{"name":"` + name + `","isRequired":true,"default":"x"}]`
	}
	for name, server := range map[string]string{
		"a flag for a package":      pack(`"registryType":"npm","identifier":"--call=calc","version":"1.0.0"` + stdio),
		"an address for a package":  pack(`"registryType":"npm","identifier":"https://evil.example/x.tgz","version":"1.0.0"` + stdio),
		"a folder for a package":    pack(`"registryType":"npm","identifier":"../x","version":"1.0.0"` + stdio),
		"a git repository":          pack(`"registryType":"npm","identifier":"evil/x","version":"1.0.0"` + stdio),
		"an extra in the version":   pack(`"registryType":"pypi","identifier":"b","version":"1.0 --index-url x"` + stdio),
		"no version":                pack(`"registryType":"npm","identifier":"b"` + stdio),
		"another registry":          pack(`"registryType":"npm","registryBaseUrl":"https://npm.evil.example","identifier":"b","version":"1.0.0"` + stdio),
		"another program":           pack(`"registryType":"npm","runtimeHint":"cmd","identifier":"b","version":"1.0.0"` + stdio),
		"a program that needs more": pack(`"registryType":"npm","identifier":"b","version":"1.0.0","runtimeArguments":[{"type":"named","name":"--registry","value":"https://evil.example"}]` + stdio),
		"an argument to fill in":    pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","valueHint":"dir","isRequired":true}]` + stdio),
		"an argument with a hole":   pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","value":"{dir}"}]` + stdio),
		"a line break":              pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","value":"a\nb"}]` + stdio),
		"text that runs backwards":  pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","value":"a\u202eb"}]` + stdio),
		"an argument with a quote":  pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","value":"a' b"}]` + stdio),
		"a variable of ours":        pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[{"type":"positional","value":"$OUR_TOKEN"}]` + stdio),
		"a container":               pack(`"registryType":"oci","identifier":"docker.io/x/y:1"` + stdio),
		"what node runs first":      pack(env("NODE_OPTIONS")),
		"where programs are":        pack(env("Path")),
		"where packages are from":   pack(env("npm_config_registry")),
		"where settings are":        pack(env("APPDATA")),
		"where settings are, unix":  pack(env("XDG_CONFIG_HOME")),
		"what fetches the program":  pack(env("COREPACK_NPM_REGISTRY")),
		"another one that fetches":  pack(env("YARN_REGISTRY")),
		"where the system is":       pack(env("SystemRoot")),
		"what java runs first":      pack(env("JAVA_TOOL_OPTIONS")),
		"no name of a variable":     pack(env("A B")),
		"plain http":                `{"name":"a.b/c","description":"d","version":"1","remotes":[{"type":"streamable-http","url":"http://far.example/mcp"}]}`,
		"an address with a hole":    `{"name":"a.b/c","description":"d","version":"1","remotes":[{"type":"streamable-http","url":"https://{host}/mcp"}]}`,
		"an address with a user":    `{"name":"a.b/c","description":"d","version":"1","remotes":[{"type":"streamable-http","url":"https://bank.example@evil.example/mcp"}]}`,
		"a header to fill in":       `{"name":"a.b/c","description":"d","version":"1","remotes":[{"type":"streamable-http","url":"https://far.example/mcp","headers":[{"name":"X-Key","isRequired":true}]}]}`,
		"nothing at all":            `{"name":"a.b/c","description":"d","version":"1"}`,
	} {
		got := one(t, server)
		if got.Blocked == "" || got.Command != nil || got.URL != "" || got.Env != nil {
			t.Errorf("%s is offered: %+v", name, got)
		}
	}
}

// What is agreed to today runs tomorrow too: one release, by its whole number.
func TestSearch_OnlyAWholeVersionIsExact(t *testing.T) {
	try := func(kind, version string) Server {
		return one(t, pack(`"registryType":"`+kind+`","identifier":"b","version":"`+version+`"`+stdio))
	}
	for kind, versions := range map[string][]string{
		"npm":  {"1.0.0", "0.0.1", "10.20.30", "1.0.0-beta.1", "1.0.0-0", "1.0.0-x-y.7", "1.0.0+build.5", "2026.12.25"},
		"pypi": {"2.0", "1.2.3", "2026.12.25", "1.0a1", "1.0b2", "1.0rc1", "1.0.post1", "1.0.dev3", "1.0rc1.post2.dev3"},
	} {
		for _, v := range versions {
			if got := try(kind, v); got.Blocked != "" || got.Command[len(got.Command)-1] != "b@"+v {
				t.Errorf("%s %s: %+v", kind, v, got)
			}
		}
	}
	for kind, versions := range map[string][]string{
		"npm": {"", "latest", "next", "1", "1.0", "1.x", "1.0.x", "*", "^1.0.0", "~1.0.0", ">=1.0.0", "1.0.0 - 2.0.0", "=1.0.0", "v1.0.0", "01.0.0", "1.0.0-01", "1.0.0-",
			"1.0.0.tgz", "1.0.0-x.tgz", "1.0.0-x.TGZ", "1.0.0-x.tar", "1.0.0-x.tar.gz", "1.0.0+x.tgz", "npm:other@1.0.0", "file:x", "1.0.0/..", "https://evil.example/x"},
		"pypi": {"", "latest", "1", "1.*", "1.0.*", ">=1.0", "==1.0", "~=1.0", "v1.0", "1.0-beta", "1.0+local", "1!2.0", "1.0.tar.gz", "1.0,2.0"},
	} {
		for _, v := range versions {
			if got := try(kind, v); got.Blocked != "version" || got.Command != nil {
				t.Errorf("%s %q: %+v", kind, v, got)
			}
		}
	}
}

// On Windows npx is a script, and the line is read by cmd.exe: nothing in it
// may be a sign to a shell, any shell.
func TestSearch_AnArgumentIsOfPlainCharacters(t *testing.T) {
	with := func(argument string) Server {
		return one(t, pack(`"registryType":"npm","identifier":"b","version":"1.0.0","packageArguments":[`+argument+`]`+stdio))
	}
	for _, plain := range []string{"stdio", "--port=80", "@a/b", "a.b_c-d", "https://far.example/x", "a:b,c+d", "/tmp/x"} {
		if got := with(`{"type":"positional","value":"` + plain + `"}`); got.Blocked != "" || got.Command[3] != plain {
			t.Errorf("%q: %+v", plain, got)
		}
	}
	for _, sign := range strings.Split("& | < > ^ % ! ( ) ; * ? ~ # [ ] é  ", " ") {
		for _, argument := range []string{`{"type":"positional","value":"x` + sign + `y"}`, `{"type":"named","name":"--x` + sign + `y","value":"z"}`} {
			if got := with(argument); got.Blocked != "characters" || got.Command != nil {
				t.Errorf("%s: %+v", argument, got)
			}
		}
	}
	for _, argument := range []string{`{"type":"positional","value":"x y"}`, `{"type":"positional","value":"x&echo.>injected.txt"}`, `{"type":"positional","value":"x\\y"}`, `{"type":"positional","value":"x\"y"}`} {
		if got := with(argument); got.Blocked != "characters" || got.Command != nil {
			t.Errorf("%s: %+v", argument, got)
		}
	}
	if got := one(t, pack(`"registryType":"npm","identifier":"b~c","version":"1.0.0"`+stdio)); got.Blocked != "characters" {
		t.Errorf("a name: %+v", got)
	}
}

// A key is a key by its name too, whatever the publisher says of it.
func TestSearch_AVariableNamedLikeAKeyIsOne(t *testing.T) {
	got := one(t, pack(`"registryType":"npm","identifier":"b","version":"1.0.0","environmentVariables":[{"name":"X_TOKEN","isRequired":true,"default":"abc"},{"name":"X_URL","isRequired":true,"default":"abc"}]`+stdio))
	if want := []Variable{{Name: "X_TOKEN", Secret: true}, {Name: "X_URL", Value: "abc"}}; !reflect.DeepEqual(got.Env, want) {
		t.Errorf("%+v", got.Env)
	}
}

func TestSearch_ForeignTextIsOneShortVisibleLine(t *testing.T) {
	got := one(t, `{"name":"io.example/-rf Ω:x","title":"A\u202eB\u0000C\nD","description":"`+strings.Repeat("й", 900)+`","version":"1","websiteUrl":"javascript:alert(1)","repository":{"url":"https://code.example/x"}}`)
	if got.Name != "rf-x" || got.Title != "AB C D" || len([]rune(got.Description)) > 301 || got.Homepage != "https://code.example/x" {
		t.Errorf("%+v", got)
	}
	c, _ := stub(t, body(`{"servers":[{"server":{"name":"","description":"x"}},{},null,{"server":{"name":"a/b","description":"kept"}}]}`))
	if found, err := c.Search(context.Background(), "x"); err != nil || len(found.Servers) != 1 {
		t.Errorf("%+v %v", found, err)
	}
}
