package files

import (
	"net/http"
	"path/filepath"
)

const root = "data"

func serve(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	full := filepath.Join(root, name)
	data, err := read(full)
	if err != nil {
		http.Error(w, "no such file", http.StatusNotFound)
		return
	}
	_, _ = w.Write(data)
}
