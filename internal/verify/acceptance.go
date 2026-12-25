package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/tools/exec"
)

const acceptanceTimeout = 120 * time.Second

// Acceptance is one runnable acceptance probe.
type Acceptance struct {
	Cmd          string `json:"cmd"`
	ExpectExit   int    `json:"expect_exit,omitempty"`
	ExpectStdout string `json:"expect_stdout,omitempty"`
}

// UnmarshalJSON accepts the object form and a bare command string. The Lead
// prompt lists acceptance_checks[] without a shape, and a 27B Lead wrote
// `["go build ./...", "go test ./..."]` — two whole WorkOrders were refused
// with "cannot unmarshal string into Go struct field" for it (2026-09-18). A
// string is a command expected to exit 0.
func (a *Acceptance) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var cmd string
		if err := json.Unmarshal(b, &cmd); err != nil {
			return err
		}
		*a = Acceptance{Cmd: cmd}
		return nil
	}
	type plain Acceptance
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*a = Acceptance(p)
	return nil
}

// RunAcceptance runs the probe and holds its exit code and output against
// what was expected. A probe without a command is skipped. The command is any
// line of a shell, so the caller must have the person's consent to run it.
func RunAcceptance(ctx context.Context, at Place, a Acceptance) Check {
	cmd := strings.TrimSpace(a.Cmd)
	check := Check{Name: NameAcceptance, Path: cmd, OK: true}
	if cmd == "" {
		check.Skip = true
		check.Detail = "empty cmd"
		return check
	}
	resp, err := at.Run(ctx, acceptanceTimeout, outputLimit, exec.RunRequest{
		Command:   cmd,
		TimeoutMS: int(acceptanceTimeout / time.Millisecond),
	})
	if err != nil {
		check.OK = false
		check.Detail = err.Error()
		return check
	}
	if resp == nil {
		check.OK = false
		check.Detail = "no response from exec"
		return check
	}
	if resp.ExitCode != a.ExpectExit {
		check.OK = false
		check.Detail = fmt.Sprintf("exit %d, want %d; %s", resp.ExitCode, a.ExpectExit, compactOutput(resp.Stderr, resp.Stdout))
		return check
	}
	if want := strings.TrimSpace(a.ExpectStdout); want != "" && !strings.Contains(resp.Stdout, want) {
		check.OK = false
		check.Detail = fmt.Sprintf("stdout does not contain %q; got: %s", want, compactOutput(resp.Stdout, ""))
	}
	return check
}
