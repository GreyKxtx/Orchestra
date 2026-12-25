// Package notify tells a shop that a parcel has changed.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"example.test/parcels/internal/parcel"
)

const (
	queueSize = 256
	attempts  = 3
)

// Webhook sends changes one after another, so that the shop gets them in order.
type Webhook struct {
	url    string
	log    *slog.Logger
	client *http.Client
	queue  chan parcel.Parcel
	done   sync.WaitGroup
	pause  time.Duration
}

// New starts sending to url; with an empty url nothing is sent.
func New(url string, log *slog.Logger) *Webhook {
	w := &Webhook{
		url:    url,
		log:    log,
		client: &http.Client{Timeout: 10 * time.Second},
		queue:  make(chan parcel.Parcel, queueSize),
		pause:  time.Second,
	}
	w.done.Add(1)
	go w.run()
	return w
}

// Changed puts a parcel into the queue. It does not wait: when the shop is too
// slow the change is dropped and written to the log.
func (w *Webhook) Changed(p parcel.Parcel) {
	if w.url == "" {
		return
	}
	select {
	case w.queue <- p:
	default:
		w.log.Warn("webhook queue is full", "parcel", p.Number, "state", p.State)
	}
}

// Close sends what is left and stops.
func (w *Webhook) Close() {
	close(w.queue)
	w.done.Wait()
}

func (w *Webhook) run() {
	defer w.done.Done()
	for p := range w.queue {
		var err error
		for i := range attempts {
			if err = w.send(p); err == nil {
				break
			}
			time.Sleep(w.pause << i)
		}
		if err != nil {
			w.log.Error("webhook failed", "parcel", p.Number, "error", err)
		}
	}
}

func (w *Webhook) send(p parcel.Parcel) error {
	body, err := json.Marshal(map[string]any{"number": p.Number, "state": p.State, "at": p.UpdatedAt})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 300 {
		return fmt.Errorf("the shop answered %s", res.Status)
	}
	return nil
}
