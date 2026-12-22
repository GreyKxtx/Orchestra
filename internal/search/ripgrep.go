package search

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/tools/toolpath"
)

var (
	rgOnce  sync.Once
	rgFound bool
	rgBin   string
)

// HasRipgrep reports whether rg is available in PATH.
// The result is cached after the first call.
func HasRipgrep() bool {
	rgOnce.Do(func() {
		p, err := exec.LookPath("rg")
		if err == nil {
			rgBin = p
			rgFound = true
		}
	})
	return rgFound
}

// rgJSONLine is one NDJSON line from `rg --json`.
type rgJSONLine struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// rgJSONData is the `data` field for `match` and `context` types.
type rgJSONData struct {
	Path struct {
		Text string `json:"text"`
	} `json:"path"`
	LineNumber int `json:"line_number"`
	Lines      struct {
		Text string `json:"text"`
	} `json:"lines"`
}

// rawEntry is an intermediate representation while parsing rg JSON output.
type rawEntry struct {
	path    string
	lineNum int
	text    string
	isMatch bool
}

// SearchWithRipgrepContext is SearchWithRipgrep under ctx: rg is killed
// when the turn that asked is cancelled, instead of running to the end of
// the tree for an answer nobody reads (DATA-6).
func SearchWithRipgrepContext(ctx context.Context, root, query string, excludeDirs []string, opts Options, scopePaths []string) ([]Match, error) {
	if query == "" {
		return nil, fmt.Errorf("query cannot be empty")
	}
	if !HasRipgrep() {
		return nil, fmt.Errorf("ripgrep not available")
	}

	args := ripgrepArgs(root, query, excludeDirs, opts, scopePaths)
	cmd := exec.CommandContext(ctx, rgBin, args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil // exit 1 = no matches found, not an error
		}
		return nil, fmt.Errorf("ripgrep: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return parseRipgrepJSON(root, stdout.Bytes(), opts.ContextLines), nil
}

// ripgrepArgs is the command line of one search.
func ripgrepArgs(root, query string, excludeDirs []string, opts Options, scopePaths []string) []string {
	args := []string{"--json"}
	if opts.CaseInsensitive {
		args = append(args, "-i")
	}
	if opts.ContextLines > 0 {
		args = append(args, fmt.Sprintf("-C%d", opts.ContextLines))
	}
	if opts.MaxMatchesPerFile > 0 {
		args = append(args, fmt.Sprintf("--max-count=%d", opts.MaxMatchesPerFile))
	}
	for _, dir := range excludeDirs {
		args = append(args, "--glob=!**/"+dir+"/**")
		args = append(args, "--glob=!"+dir)
	}
	// ripgrep leaves hidden files out until an .ignore file the project ships
	// or the user's own ripgrep config says otherwise; and links, until that
	// config does.
	for _, name := range toolpath.CredentialFiles() {
		args = append(args, "--iglob=!"+name)
	}
	args = append(args, "--no-follow", "--", query)
	if len(scopePaths) > 0 {
		args = append(args, scopePaths...)
	} else {
		args = append(args, root)
	}
	return args
}

// parseRipgrepJSON parses the NDJSON stream from `rg --json` and converts it
// into Match values. It is a pure function (no I/O) so it is easy to test.
func parseRipgrepJSON(root string, data []byte, contextLines int) []Match {
	var entries []rawEntry
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 2<<20), 2<<20)

	for scanner.Scan() {
		var line rgJSONLine
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			continue
		}
		if line.Type != "match" && line.Type != "context" {
			continue
		}
		var d rgJSONData
		if err := json.Unmarshal(line.Data, &d); err != nil {
			continue
		}
		p := d.Path.Text
		if toolpath.IsCredentialFile(filepath.ToSlash(p)) {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, filepath.FromSlash(p))
		}
		entries = append(entries, rawEntry{
			path:    p,
			lineNum: d.LineNumber,
			text:    strings.TrimRight(d.Lines.Text, "\r\n"),
			isMatch: line.Type == "match",
		})
	}

	var matches []Match
	for i, e := range entries {
		if !e.isMatch {
			continue
		}

		var before []string
		for j := i - 1; j >= 0 && len(before) < contextLines; j-- {
			if entries[j].path != e.path {
				break
			}
			before = append([]string{entries[j].text}, before...)
		}

		var after []string
		for j := i + 1; j < len(entries) && len(after) < contextLines; j++ {
			if entries[j].path != e.path {
				break
			}
			after = append(after, entries[j].text)
		}

		matches = append(matches, Match{
			FilePath:      e.path,
			Line:          e.lineNum,
			LineText:      e.text,
			ContextBefore: before,
			ContextAfter:  after,
		})
	}

	return matches
}
