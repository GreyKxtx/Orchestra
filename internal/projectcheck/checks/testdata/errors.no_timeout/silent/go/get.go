package get

import (
	"context"
	"io"
	"net/http"
	"os/exec"
	"time"
)

var client = &http.Client{}

// Page reads an address until ctx is done.
func Page(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func head(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
}

func serve(h http.Handler) error {
	server := &http.Server{Addr: ":8080", Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

type helper struct{ cmd *exec.Cmd }

// start leaves it running: it is waited for in stop.
func (h *helper) start() error {
	cmd := exec.Command("helper")
	h.cmd = cmd
	return cmd.Start()
}

func (h *helper) stop() error { return h.cmd.Wait() }
