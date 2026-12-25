package api

import (
	"net/http"
	"strings"

	"example.test/parcels/internal/store"
)

func (s *server) listCouriers(w http.ResponseWriter, r *http.Request) {
	list, err := s.db.Couriers(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) addCourier(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "name is required")
		return
	}
	c, err := s.db.AddCourier(r.Context(), store.Courier{Name: in.Name, Phone: in.Phone})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}
