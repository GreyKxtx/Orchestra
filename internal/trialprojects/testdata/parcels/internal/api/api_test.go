package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.test/parcels/internal/parcel"
	"example.test/parcels/internal/store"
)

type recorder struct{ changes []parcel.State }

func (r *recorder) Changed(p parcel.Parcel) { r.changes = append(r.changes, p.State) }

type client struct {
	t *testing.T
	h http.Handler
}

func (c client) do(method, path, body string, want int) map[string]any {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Api-Key", "k")
	res := httptest.NewRecorder()
	c.h.ServeHTTP(res, req)
	if res.Code != want {
		c.t.Fatalf("%s %s: %d, want %d: %s", method, path, res.Code, want, res.Body)
	}
	var out map[string]any
	if strings.HasPrefix(res.Body.String(), "{") {
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			c.t.Fatal(err)
		}
	}
	return out
}

func start(t *testing.T) (client, *recorder) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	hook := &recorder{}
	return client{t, New(db, hook, "k", slog.New(slog.DiscardHandler))}, hook
}

func TestWayOfAParcel(t *testing.T) {
	c, hook := start(t)
	c.do("POST", "/parcels", `{"number":"A-1","recipient":"Somebody","address":"Main street 1","grams":500}`, 201)
	c.do("POST", "/parcels", `{"number":"A-1","recipient":"Somebody","address":"Main street 1","grams":500}`, 409)
	c.do("POST", "/parcels/A-1/state", `{"state":"sorted"}`, 200)
	c.do("POST", "/parcels/A-1/state", `{"state":"on_the_way"}`, 422)
	c.do("POST", "/parcels/A-1/state", `{"state":"on_the_way","courier_id":1}`, 404)
	c.do("POST", "/couriers", `{"name":"Courier"}`, 201)
	c.do("POST", "/parcels/A-1/state", `{"state":"on_the_way","courier_id":1}`, 200)
	c.do("POST", "/parcels/A-1/state", `{"state":"delivered"}`, 200)
	c.do("POST", "/parcels/A-1/state", `{"state":"returned"}`, 409)

	got := c.do("GET", "/parcels/A-1", "", 200)
	if got["state"] != "delivered" || len(got["events"].([]any)) != 4 {
		t.Errorf("%v", got)
	}
	if len(hook.changes) != 4 {
		t.Errorf("told of %v", hook.changes)
	}
}

func TestNeedsTheKey(t *testing.T) {
	c, _ := start(t)
	res := httptest.NewRecorder()
	c.h.ServeHTTP(res, httptest.NewRequest("GET", "/parcels", nil))
	if res.Code != http.StatusUnauthorized {
		t.Errorf("%d without a key", res.Code)
	}
	res = httptest.NewRecorder()
	c.h.ServeHTTP(res, httptest.NewRequest("GET", "/health", nil))
	if res.Code != http.StatusOK {
		t.Errorf("health: %d", res.Code)
	}
}

func TestListIsPaged(t *testing.T) {
	c, _ := start(t)
	for _, n := range []string{"1", "2", "3"} {
		c.do("POST", "/parcels", `{"number":"`+n+`","recipient":"a","address":"b","grams":1}`, 201)
	}
	c.do("GET", "/parcels?limit=x", "", 400)
	req := httptest.NewRequest("GET", "/parcels?limit=2&before=3", nil)
	req.Header.Set("X-Api-Key", "k")
	res := httptest.NewRecorder()
	c.h.ServeHTTP(res, req)
	var list []parcel.Parcel
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Number != "2" {
		t.Errorf("%+v", list)
	}
}
