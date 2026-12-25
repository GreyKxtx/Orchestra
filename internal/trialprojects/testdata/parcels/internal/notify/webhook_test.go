package notify

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"example.test/parcels/internal/parcel"
)

func TestWebhookTriesAgain(t *testing.T) {
	var calls atomic.Int32
	got := make(chan string, 1)
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var body struct{ Number, State string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		got <- body.Number + " " + body.State
	}))
	defer shop.Close()

	hook := New(shop.URL, slog.New(slog.DiscardHandler))
	hook.pause = time.Millisecond
	hook.Changed(parcel.Parcel{Number: "A-1", State: parcel.Sorted})
	hook.Close()

	if s := <-got; s != "A-1 sorted" || calls.Load() != 2 {
		t.Errorf("%q after %d calls", s, calls.Load())
	}
}

func TestWebhookWithoutAddress(t *testing.T) {
	hook := New("", slog.New(slog.DiscardHandler))
	for range queueSize * 2 {
		hook.Changed(parcel.Parcel{})
	}
	hook.Close()
}
