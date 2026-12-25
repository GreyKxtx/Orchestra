// Package server is the HTTP side of the greenhouse.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"example.test/greenhouse/internal/climate"
)

type server struct {
	history *climate.History
	journal *climate.Journal
	token   string
}

// New gives the handler. web is the folder with the page, or "".
func New(history *climate.History, journal *climate.Journal, token, web string) http.Handler {
	s := &server{history, journal, token}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/readings", s.add)
	mux.HandleFunc("GET /api/sensors", s.sensors)
	mux.HandleFunc("GET /api/sensors/{name}", s.sensor)
	mux.HandleFunc("GET /api/live", s.live)
	if web != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(web)))
	}
	return mux
}

func (s *server) add(w http.ResponseWriter, r *http.Request) {
	given := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(given), []byte(s.token)) != 1 {
		http.Error(w, "wrong token", http.StatusUnauthorized)
		return
	}
	var reading climate.Reading
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&reading); err != nil {
		http.Error(w, "a reading is a JSON object", http.StatusBadRequest)
		return
	}
	if err := reading.Check(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	// The boards have no clock.
	reading.At = time.Now().UTC()
	if err := s.journal.Write(reading); err != nil {
		log.Printf("a reading of %s is not saved: %v", reading.Sensor, err)
	}
	s.history.Add(reading)
	w.WriteHeader(http.StatusNoContent)
}

type status struct {
	climate.Reading
	Level climate.Level `json:"level"`
}

func (s *server) sensors(w http.ResponseWriter, r *http.Request) {
	list := []status{}
	for _, last := range s.history.Last() {
		list = append(list, status{last, climate.Judge(last, time.Now())})
	}
	answer(w, list)
}

func (s *server) sensor(w http.ResponseWriter, r *http.Request) {
	hours := 24 * time.Hour
	if v := r.URL.Query().Get("period"); v != "" {
		var err error
		if hours, err = time.ParseDuration(v); err != nil || hours <= 0 {
			http.Error(w, "period must be like 6h", http.StatusBadRequest)
			return
		}
	}
	readings := s.history.Since(r.PathValue("name"), time.Now().Add(-hours))
	if readings == nil {
		readings = []climate.Reading{}
	}
	answer(w, readings)
}

// live sends new readings as they come, as server-sent events.
func (s *server) live(w http.ResponseWriter, r *http.Request) {
	out := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	readings, stop := s.history.Watch()
	defer stop()
	alive := time.NewTicker(30 * time.Second)
	defer alive.Stop()
	for {
		if err := out.Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-alive.C:
			fmt.Fprint(w, ": still here\n\n")
		case reading := <-readings:
			data, _ := json.Marshal(status{reading, climate.Judge(reading, time.Now())})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
	}
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}
