package get

import (
	"io"
	"net/http"
	"os/exec"
)

// Page reads an address, however long the other side takes.
func Page(address string) ([]byte, error) {
	resp, err := http.Get(address)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func head() ([]byte, error) {
	return exec.Command("git", "rev-parse", "HEAD").Output()
}

func serve(h http.Handler) error {
	server := &http.Server{Addr: ":8080", Handler: h}
	return server.ListenAndServe()
}
