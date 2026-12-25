package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/gotool"
	"github.com/orchestra/orchestra/internal/tools/exec"
)

const buildTimeout = 90 * time.Second

// GoBuild builds one package, or several by a pattern. overlay is the file of
// WriteGoOverlay, "" to build what is on disk. It only compiles.
func GoBuild(ctx context.Context, at Place, pkg, overlay string) Check {
	check := Check{Name: NameGoBuild, Path: pkg, OK: true}
	if !at.Has("go.mod") {
		check.Skip = true
		check.Detail = "no go.mod"
		return check
	}
	// Without the stamp go starts no git, which would read the project's own
	// .git/config: nobody was asked about a program from there.
	args := append([]string{"build", "-o", devNull()}, gotool.NoStamp()...)
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	resp, err := at.Run(ctx, buildTimeout, outputLimit, exec.RunRequest{
		Command:   "go",
		Args:      append(args, pkg),
		TimeoutMS: int(buildTimeout / time.Millisecond),
	})
	if err != nil {
		check.OK = false
		check.Detail = err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		check.Detail = compactOutput(resp.Stderr, resp.Stdout)
	}
	return check
}

// GoTest runs the tests of one package. They are the project's own code, of a
// worker's writing too: it needs the caller's consent.
func GoTest(ctx context.Context, at Place, pkg, overlay string) Check {
	check := Check{Name: NameGoTest, Path: pkg, OK: true}
	if !at.Has("go.mod") {
		check.Skip = true
		check.Detail = "no go.mod"
		return check
	}
	args := append([]string{"test", "-count=1"}, gotool.NoStamp()...)
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	resp, err := at.Run(ctx, buildTimeout, outputLimit, exec.RunRequest{
		Command:   "go",
		Args:      append(args, pkg),
		TimeoutMS: int(buildTimeout / time.Millisecond),
	})
	if err != nil {
		check.OK = false
		check.Detail = err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		check.Detail = compactOutput(resp.Stdout, resp.Stderr)
	}
	return check
}

// GoPackages is the packages of the .go files among paths, as patterns for
// the go command, each once.
func GoPackages(paths []string) []string {
	seen := make(map[string]struct{})
	for _, p := range paths {
		if !strings.HasSuffix(strings.ToLower(p), ".go") {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		dir = strings.TrimPrefix(dir, "./")
		pkg := "."
		if dir != "" && dir != "." {
			pkg = "./" + dir
		}
		seen[pkg] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for pkg := range seen {
		out = append(out, pkg)
	}
	return out
}

// goOverlayDirRel is where overlay files for dry-run builds are written.
// Inside .orchestra/ (ignored by `go ... ./...` for its leading dot) so the
// runtime never writes outside the workspace.
const goOverlayDirRel = ".orchestra/tmp"

// WriteGoOverlay writes every staged .go file to a scratch directory and the
// -overlay JSON that maps each workspace path to its staged copy. The caller
// must run cleanup.
func WriteGoOverlay(root string, staged map[string]string) (overlay string, cleanup func(), err error) {
	base := filepath.Join(root, filepath.FromSlash(goOverlayDirRel))
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", func() {}, err
	}
	dir, err := os.MkdirTemp(base, "goverlay-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	replace := map[string]string{}
	i := 0
	for rel, content := range staged {
		if !strings.HasSuffix(strings.ToLower(rel), ".go") {
			continue
		}
		i++
		tmp := filepath.Join(dir, fmt.Sprintf("f%d.go", i))
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			cleanup()
			return "", func() {}, err
		}
		replace[filepath.Join(root, filepath.FromSlash(rel))] = tmp
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		cleanup()
		return "", func() {}, err
	}
	overlay = filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0o644); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return overlay, cleanup, nil
}

func devNull() string {
	if filepath.Separator == '\\' {
		return "NUL"
	}
	return os.DevNull
}
