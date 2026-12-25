package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// strays are the requests of model clients that were for another machine than
// this one. TestMain makes itself the proxy of all of them, so none gets there;
// a loopback address goes past a proxy.
var strays struct {
	sync.Mutex
	got []string
}

func catchStrays() *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		strays.Lock()
		strays.got = append(strays.got, r.Method+" "+r.Host)
		strays.Unlock()
		http.Error(w, "no test asks another machine", http.StatusBadGateway)
	}))
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		os.Setenv(name, srv.URL)
	}
	for _, name := range []string{"NO_PROXY", "no_proxy"} {
		os.Unsetenv(name)
	}
	return srv
}

// loopbackOnly fails the test when a model client asks another machine in it.
func loopbackOnly(t *testing.T) {
	t.Helper()
	strays.Lock()
	n := len(strays.got)
	strays.Unlock()
	t.Cleanup(func() {
		strays.Lock()
		defer strays.Unlock()
		if len(strays.got) > n {
			t.Errorf("another machine was asked: %v", strays.got[n:])
		}
	})
}

// TestMain points the workspace trust store at a temporary file: a test that
// saves a trusted config records it there, never in the developer's
// ~/.orchestra. The home directory goes there too: the developer's own
// ~/.orchestra/skills made a test of a workspace with no skills fail. And gh is
// a stand-in that lists one issue: no test reaches GitHub under the developer's
// name. Nor does a model client reach a provider.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "orchestra-trust-")
	if err != nil {
		panic(err)
	}
	os.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(dir, "trusted-workspaces.json"))
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	name, script := "gh", "#!/bin/sh\necho '[{\"title\":\"run it\"}]'\n"
	if runtime.GOOS == "windows" {
		name, script = "gh.bat", "@echo [{\"title\":\"run it\"}]\r\n"
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		panic(err)
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv := catchStrays()
	code := m.Run()
	srv.Close()
	os.RemoveAll(dir)
	os.Exit(code)
}
