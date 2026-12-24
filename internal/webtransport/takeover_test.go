package webtransport

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/orchestra/orchestra/internal/sessionfile"
)

func dialAs(t *testing.T, base, id, query, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	header := http.Header{"Authorization": []string{"Bearer secret"}}
	if origin != "" {
		header.Set("Origin", origin)
	}
	return websocket.Dial(ctx, "ws"+base[len("http"):]+"/ws?project="+id+query, &websocket.DialOptions{HTTPHeader: header})
}

// closedWith reads c until it ends and gives the status it was closed with.
func closedWith(c *websocket.Conn) <-chan websocket.StatusCode {
	got := make(chan websocket.StatusCode, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for {
			if _, _, err := c.Read(ctx); err != nil {
				got <- websocket.CloseStatus(err)
				return
			}
		}
	}()
	return got
}

func view(t *testing.T, base, id, window string, shown bool, origin string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"window": window, "shown": shown})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/api/projects/"+id+"/view", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

// A window that shows a project takes its socket from one that only holds it in
// the background, and from nobody else.
func TestWS_TheShownProjectTakesTheSlotFromABackgroundHolder(t *testing.T) {
	base, reg := startProjectServer(t)
	p, err := reg.Open(t.Context(), initWS(t))
	if err != nil {
		t.Fatal(err)
	}
	refused := func(query, origin, why string) {
		t.Helper()
		c, resp, err := dialAs(t, base, p.ID, query, origin)
		if err == nil {
			_ = c.CloseNow()
			t.Fatalf("%s: the slot was given away", why)
		}
		if resp == nil || (resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusForbidden) {
			t.Fatalf("%s: %v", why, resp)
		}
	}

	held, _, err := dialAs(t, base, p.ID, "&window=one&background=1", "")
	if err != nil {
		t.Fatal(err)
	}
	defer held.CloseNow()
	ended := closedWith(held)

	refused("&window=two&background=1", "", "one background dial against another")
	refused("&window=two", "http://127.0.0.1:1", "another origin")

	shown, _, err := dialAs(t, base, p.ID, "&window=two", base)
	if err != nil {
		t.Fatalf("the shown project did not get the slot: %v", err)
	}
	defer shown.CloseNow()
	select {
	case code := <-ended:
		if code != statusTakenOver {
			t.Fatalf("the holder was closed with %d, want %d", code, statusTakenOver)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the background holder kept its socket")
	}
	refused("&window=three", "", "a window that shows the project")
}

// What a window shows changes without a new socket, and only its own holder
// hears of it.
func TestWS_TheHolderSaysWhetherItShowsTheProject(t *testing.T) {
	base, reg := startProjectServer(t)
	p, err := reg.Open(t.Context(), initWS(t))
	if err != nil {
		t.Fatal(err)
	}
	held, _, err := dialAs(t, base, p.ID, "&window=one&background=1", "")
	if err != nil {
		t.Fatal(err)
	}
	defer held.CloseNow()
	_ = closedWith(held)

	if got := view(t, base, p.ID, "one", true, "http://127.0.0.1:1"); got != http.StatusForbidden {
		t.Fatalf("another origin: %d", got)
	}
	if got := view(t, base, p.ID, "one", true, ""); got != http.StatusNoContent {
		t.Fatalf("view: %d", got)
	}
	// Another window cannot say it for the holder.
	view(t, base, p.ID, "two", false, "")
	if c, _, err := dialAs(t, base, p.ID, "&window=two", ""); err == nil {
		_ = c.CloseNow()
		t.Fatal("a project the holder shows was taken")
	}
	view(t, base, p.ID, "one", false, "")
	c, _, err := dialAs(t, base, p.ID, "&window=two", "")
	if err != nil {
		t.Fatalf("a project the holder left was not given: %v", err)
	}
	_ = c.CloseNow()
}

// An open project's chats are read from its core: the page needs no socket to
// list them.
func TestOpenProjectSessionsNeedNoSocket(t *testing.T) {
	base, reg := startProjectServer(t)
	root := initWS(t)
	if err := sessionfile.Save(root, &sessionfile.Snapshot{ID: "one", Title: "a chat"}); err != nil {
		t.Fatal(err)
	}
	p, err := reg.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/projects/"+p.ID+"/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Sessions []struct{ ID, Title string }
		Partial  bool
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, err)
	}
	if len(body.Sessions) != 1 || body.Sessions[0].ID != "one" || body.Partial {
		t.Fatalf("%+v", body)
	}
}
