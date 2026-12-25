package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/diskrun"
	"github.com/orchestra/orchestra/internal/tools/exec"
)

const spectralTimeout = 90 * time.Second

// spectralLint runs `spectral lint` over the OpenAPI artifact when the
// toolchain is available (spec §5.4: openapi: spectral). Returns:
//   - ""            — lint green, or toolchain unavailable (built-in checks
//     from VerifyArtifacts remain the fail-closed floor);
//   - non-empty     — lint findings that must block the freeze.
//
// The document is the version the freeze hashes, which may be staged and not
// on disk yet: it is linted from a copy under .orchestra/tmp.
func spectralLint(ctx context.Context, projectRoot string, doc []byte) string {
	tmpRoot := filepath.Join(projectRoot, ".orchestra", "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return ""
	}
	dir, err := os.MkdirTemp(tmpRoot, "contract-lint-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, contract.ArtifactOpenAPI), doc, 0o644); err != nil {
		return ""
	}
	target, err := filepath.Rel(projectRoot, filepath.Join(dir, contract.ArtifactOpenAPI))
	if err != nil {
		return ""
	}
	target = filepath.ToSlash(target)
	// It runs in the workspace itself, and the project's rules may be code.
	diskrun.Ran(ctx)
	resp, err := exec.Run(ctx, projectRoot, spectralTimeout, 32*1024, exec.RunRequest{
		Command:   "npx",
		Args:      []string{"--no-install", "@stoplight/spectral-cli", "lint", "--fail-severity", "error", target},
		TimeoutMS: int(spectralTimeout / time.Millisecond),
	})
	if err != nil || resp == nil {
		// Toolchain unavailable (no node / package not installed) — skip,
		// do not block: built-ins already validated the document shape.
		return ""
	}
	if resp.ExitCode == 0 {
		return ""
	}
	out := strings.TrimSpace(resp.Stdout)
	if out == "" {
		out = strings.TrimSpace(resp.Stderr)
	}
	// Exit codes 1/2 are lint findings; anything else with empty output is
	// an environment failure — treat as unavailable rather than red.
	if out == "" {
		return ""
	}
	if len(out) > 1200 {
		out = out[:1200] + "..."
	}
	return out
}
