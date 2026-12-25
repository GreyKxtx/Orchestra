package webtransport

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projects"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/protocol/wire"
)

func TestClosedProjectSessions(t *testing.T) {
	known, err := projects.NewStore(filepath.Join(t.TempDir(), "projects.json"))
	if err != nil {
		t.Fatal(err)
	}
	root, stranger := initWS(t), initWS(t)
	for _, dir := range []string{root, stranger} {
		for _, id := range []string{"first", "second"} {
			if err := sessionfile.Save(dir, &sessionfile.Snapshot{ID: id, Title: id + " chat"}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if _, err := sessionfile.UpdateMarks(root, "first", func(m *sessionfile.Marks) { m.Pinned = true }); err != nil {
		t.Fatal(err)
	}
	if err := known.Add(root); err != nil {
		t.Fatal(err)
	}
	base, reg := startRegistryServer(t, known)
	at := func(id string) string { return base + "/api/projects/" + url.PathEscape(id) + "/sessions" }
	idOf := func(path string) string {
		p, ok := projects.ClosedProject(path)
		if !ok {
			t.Fatalf("no id for %s", path)
		}
		return p.ID
	}

	status, body := doJSON(t, http.MethodGet, at(idOf(root)), nil)
	rows, _ := body["sessions"].([]any)
	if status != http.StatusOK || body["partial"] != false || len(rows) != 2 {
		t.Fatalf("%d %v", status, body)
	}
	newest, _ := rows[0].(map[string]any)
	pinned, _ := rows[1].(map[string]any)
	if newest["id"] != "second" || newest["title"] != "second chat" || newest["status"] != wire.SessionIdle || newest["pinned"] != false {
		t.Errorf("the newest: %v", newest)
	}
	if pinned["id"] != "first" || pinned["pinned"] != true {
		t.Errorf("the pinned one: %v", pinned)
	}
	if open := reg.List(); len(open) != 0 {
		t.Errorf("reading the chats opened the project: %+v", open)
	}
	if _, err := os.Stat(filepath.Join(root, ".orchestra", "ckg.db")); err == nil {
		t.Error("a core was started for the project")
	}

	// Only a project from the list, and by its id alone.
	for _, id := range []string{idOf(stranger), stranger, "sha256:0", ".."} {
		if status, body := doJSON(t, http.MethodGet, at(id), nil); status != http.StatusNotFound || body["sessions"] != nil {
			t.Errorf("%q: %d %v", id, status, body)
		}
	}
	if status, _ := doJSON(t, http.MethodDelete, at(idOf(root)), nil); status != http.StatusMethodNotAllowed {
		t.Errorf("DELETE: %d", status)
	}

	// The same checks as its neighbours.
	for name, header := range map[string][2]string{
		"no token":       {"X-Nothing", ""},
		"another origin": {"Origin", "http://127.0.0.1:1"},
	} {
		req, _ := http.NewRequest(http.MethodGet, at(idOf(root)), nil)
		want := http.StatusUnauthorized
		if name == "another origin" {
			req.Header.Set("Authorization", "Bearer secret")
			want = http.StatusForbidden
		}
		req.Header.Set(header[0], header[1])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d, want %d", name, resp.StatusCode, want)
		}
	}

	// An open project has a core, which knows more than the files say: it
	// answers here too, so the page needs no socket to list the chats.
	if status, body := doJSON(t, http.MethodPost, base+"/api/projects", map[string]any{"path": root}); status != http.StatusCreated {
		t.Fatalf("open: %d %v", status, body)
	}
	if status, body := doJSON(t, http.MethodGet, at(idOf(root)), nil); status != http.StatusOK || body["partial"] != false {
		t.Errorf("open project: %d %v", status, body)
	}
}

func TestClosedProjectSessions_AnswersInTime(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := time.Now()
	rows, partial := readWithin(50*time.Millisecond, func(_ context.Context, fn func(wire.SessionMeta)) error {
		fn(wire.SessionMeta{ID: "read in time"})
		<-release // a share that does not answer
		return nil
	})
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("answered after %v", took)
	}
	if !partial || len(rows) != 1 || rows[0].ID != "read in time" {
		t.Errorf("partial %v, rows %+v", partial, rows)
	}

	rows, partial = readWithin(time.Minute, func(context.Context, func(wire.SessionMeta)) error { return os.ErrPermission })
	if !partial || rows == nil || len(rows) != 0 {
		t.Errorf("a folder that cannot be read: partial %v, rows %+v", partial, rows)
	}
}
