package api

import (
	"net/http"
	"strconv"

	"example.test/parcels/internal/parcel"
	"example.test/parcels/internal/store"
)

const (
	defaultPage = 50
	maxPage     = 200
)

func (s *server) listParcels(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{State: parcel.State(q.Get("state")), Limit: defaultPage}
	for name, into := range map[string]*int64{"courier": &f.CourierID, "before": &f.Before} {
		if v := q.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				writeError(w, http.StatusBadRequest, name+" must be a number")
				return
			}
			*into = n
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "limit must be a positive number")
			return
		}
		f.Limit = min(n, maxPage)
	}
	list, err := s.db.Parcels(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) addParcel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Number    string `json:"number"`
		Recipient string `json:"recipient"`
		Address   string `json:"address"`
		Grams     int    `json:"grams"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p := parcel.Parcel{
		Number:    in.Number,
		Recipient: in.Recipient,
		Address:   in.Address,
		Grams:     in.Grams,
		State:     parcel.Accepted,
		UpdatedAt: s.now().UTC(),
	}
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	p, err := s.db.AddParcel(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.hook.Changed(p)
	writeJSON(w, http.StatusCreated, p)
}

func (s *server) showParcel(w http.ResponseWriter, r *http.Request) {
	p, err := s.db.Parcel(r.Context(), r.PathValue("number"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	events, err := s.db.Events(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		parcel.Parcel
		Events []store.Event `json:"events"`
	}{p, events})
}

func (s *server) moveParcel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State     parcel.State `json:"state"`
		CourierID int64        `json:"courier_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.State == parcel.OnTheWay {
		if in.CourierID == 0 {
			writeError(w, http.StatusUnprocessableEntity, "courier_id is required for on_the_way")
			return
		}
		if _, err := s.db.Courier(r.Context(), in.CourierID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	p, err := s.db.UpdateParcel(r.Context(), r.PathValue("number"), func(p parcel.Parcel) (parcel.Parcel, error) {
		moved, err := p.Move(in.State, s.now().UTC())
		if err == nil && in.State == parcel.OnTheWay {
			moved.CourierID = in.CourierID
		}
		return moved, err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.hook.Changed(p)
	writeJSON(w, http.StatusOK, p)
}
