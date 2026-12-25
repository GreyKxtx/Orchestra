// Package api is the HTTP side of the service.
package api

import (
	"log/slog"
	"net/http"
	"time"

	"example.test/parcels/internal/parcel"
	"example.test/parcels/internal/store"
)

type notifier interface {
	Changed(parcel.Parcel)
}

type server struct {
	db   *store.Store
	hook notifier
	log  *slog.Logger
	now  func() time.Time
}

// New gives the handler of the whole API.
func New(db *store.Store, hook notifier, apiKey string, log *slog.Logger) http.Handler {
	s := &server{db: db, hook: hook, log: log, now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /parcels", s.listParcels)
	mux.HandleFunc("POST /parcels", s.addParcel)
	mux.HandleFunc("GET /parcels/{number}", s.showParcel)
	mux.HandleFunc("POST /parcels/{number}/state", s.moveParcel)
	mux.HandleFunc("GET /couriers", s.listCouriers)
	mux.HandleFunc("POST /couriers", s.addCourier)
	return logged(log, withKey(apiKey, mux))
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok\n"))
}
