package server

import "net/http"

func Routes(mux *http.ServeMux, users, orders http.HandlerFunc) {
	mux.HandleFunc("GET /api/users/{id}", users)
	mux.HandleFunc("/api/orders", orders)
}
