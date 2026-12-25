package server

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.test/greenhouse/internal/climate"
)

func start(t *testing.T) *httptest.Server {
	t.Helper()
	journal, _, err := climate.OpenJournal(filepath.Join(t.TempDir(), "r.jsonl"), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(climate.NewHistory(), journal, "secret", ""))
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
		journal.Close()
	})
	return srv
}

func send(t *testing.T, srv *httptest.Server, token, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/readings", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

const north = `{"sensor":"north","temperature":21.5,"humidity":60}`

func TestAdd(t *testing.T) {
	srv := start(t)
	for _, tt := range []struct {
		token, body string
		want        int
	}{
		{"wrong", north, 401},
		{"secret", "{", 400},
		{"secret", `{"sensor":"north","temperature":300,"humidity":60}`, 422},
		{"secret", north, 204},
	} {
		if got := send(t, srv, tt.token, tt.body); got != tt.want {
			t.Errorf("%s with %q: %d, want %d", tt.body, tt.token, got, tt.want)
		}
	}
	res, err := http.Get(srv.URL + "/api/sensors")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), `"level":"fine"`) || strings.Count(string(body), "north") != 1 {
		t.Errorf("%s", body)
	}
}

func TestLive(t *testing.T) {
	srv := start(t)
	res, err := http.Get(srv.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	send(t, srv, "secret", north)
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, `data: {"sensor":"north"`) {
		t.Errorf("%q, %v", line, err)
	}
}
