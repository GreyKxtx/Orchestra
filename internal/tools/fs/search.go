package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/search"
	"github.com/orchestra/orchestra/protocol"
)

const defaultGrepMaxMatches = 200

func (c *Client) SearchText(ctx context.Context, req SearchTextRequest) (*SearchTextResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "query cannot be empty", nil)
	}

	exclude := c.ExcludeDirs
	if len(req.ExcludeDirs) > 0 {
		exclude = req.ExcludeDirs
	}

	opts := search.DefaultOptions()
	if req.Options.MaxMatchesPerFile > 0 {
		opts.MaxMatchesPerFile = req.Options.MaxMatchesPerFile
	}
	opts.CaseInsensitive = req.Options.CaseInsensitive
	if req.Options.ContextLines >= 0 {
		opts.ContextLines = req.Options.ContextLines
	}

	var matches []search.Match
	if search.HasRipgrep() {
		var scopePaths []string
		stagedOnly := 0
		for _, p := range req.Paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			abs, rel, err := resolveWorkspacePath(c.Root, p)
			if err != nil {
				return nil, err
			}
			if c.onlyStaged(abs, rel) {
				stagedOnly++
				continue
			}
			scopePaths = append(scopePaths, abs)
		}
		// Every scope exists only in the overlay: nothing on disk to search,
		// and rg with no path would search the whole project.
		if stagedOnly == 0 || len(scopePaths) > 0 {
			m, err := search.SearchWithRipgrepContext(ctx, c.Root, query, exclude, opts, scopePaths)
			if err != nil {
				return nil, err
			}
			matches = m
		}
	} else if len(req.Paths) == 0 {
		m, err := search.SearchInProject(c.Root, query, exclude, opts)
		if err != nil {
			return nil, err
		}
		matches = append(matches, m...)
	} else {
		queryLower := strings.ToLower(query)
		for _, p := range req.Paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			abs, rel, err := resolveWorkspacePath(c.Root, p)
			if err != nil {
				return nil, err
			}
			if c.onlyStaged(abs, rel) {
				continue
			}
			st, err := os.Stat(abs)
			if err != nil {
				return nil, err
			}
			if st.IsDir() {
				m, err := search.SearchInProject(abs, query, exclude, opts)
				if err != nil {
					return nil, err
				}
				matches = append(matches, m...)
				continue
			}
			b, err := os.ReadFile(abs)
			if err != nil {
				return nil, err
			}
			matches = append(matches, searchInSingleFile(abs, string(b), query, queryLower, opts)...)
		}
	}

	matches, err := c.withStagedMatches(matches, req.Paths, query, exclude, opts, search.HasRipgrep())
	if err != nil {
		return nil, err
	}

	out := make([]SearchTextMatch, 0, len(matches))
	for _, m := range matches {
		rel, relErr := filepath.Rel(c.Root, m.FilePath)
		if relErr != nil {
			rel = m.FilePath
		}
		rel = filepath.ToSlash(rel)
		out = append(out, SearchTextMatch{
			Path:          rel,
			Line:          m.Line,
			LineText:      m.LineText,
			ContextBefore: m.ContextBefore,
			ContextAfter:  m.ContextAfter,
		})
	}

	maxOut := req.MaxMatches
	if maxOut <= 0 {
		maxOut = defaultGrepMaxMatches
	}

	mtimeCache := make(map[string]time.Time)
	for _, m := range out {
		if _, ok := mtimeCache[m.Path]; ok {
			continue
		}
		abs := filepath.Join(c.Root, filepath.FromSlash(m.Path))
		if st, err := os.Stat(abs); err == nil {
			mtimeCache[m.Path] = st.ModTime()
		}
	}

	sort.Slice(out, func(i, j int) bool {
		ti, tj := mtimeCache[out[i].Path], mtimeCache[out[j].Path]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	if len(out) > maxOut {
		out = out[:maxOut]
	}

	// The enclosing symbol is a graph lookup per match; it is done for the
	// matches that are returned, not for every match the tree had (DATA-6:
	// a common identifier enriched thousands of lines to return 200).
	if c.Hooks.SymbolFQNAtLine != nil {
		for i := range out {
			if !strings.HasSuffix(out[i].Path, ".go") {
				continue
			}
			if fqn := c.Hooks.SymbolFQNAtLine(ctx, out[i].Path, out[i].Line); fqn != "" {
				out[i].SymbolFQN = fqn
			}
		}
	}

	return &SearchTextResponse{Matches: out}, nil
}

// FormatSearchResults renders grep output as human-readable text.
func FormatSearchResults(query string, resp *SearchTextResponse) string {
	if resp == nil || len(resp.Matches) == 0 {
		return fmt.Sprintf("No matches for %q anywhere in the project (exhaustive search).", query)
	}

	var sb strings.Builder
	n := len(resp.Matches)
	sb.WriteString(fmt.Sprintf("Found %d match", n))
	if n != 1 {
		sb.WriteString("es")
	}
	sb.WriteString(fmt.Sprintf(" for %q (exhaustive search across the project):\n", query))

	for _, m := range resp.Matches {
		sb.WriteString("\n")

		kind := classifyMatch(m.Path, m.LineText, query, m.SymbolFQN)

		fqn := m.SymbolFQN
		if idx := strings.LastIndex(fqn, "/"); idx >= 0 {
			fqn = fqn[idx+1:]
		}

		if fqn != "" {
			sb.WriteString(fmt.Sprintf("%s:%d  [in: %s]  %s\n", m.Path, m.Line, fqn, kind))
		} else {
			sb.WriteString(fmt.Sprintf("%s:%d  %s\n", m.Path, m.Line, kind))
		}
		for _, line := range m.ContextBefore {
			sb.WriteString("    " + line + "\n")
		}
		sb.WriteString(">   " + m.LineText + "\n")
		for _, line := range m.ContextAfter {
			sb.WriteString("    " + line + "\n")
		}
	}
	return sb.String()
}

func classifyMatch(filePath, lineText, query, symbolFQN string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".md", ".txt", ".rst", ".adoc", ".json", ".yaml", ".yml", ".toml":
		return "[docs/config]"
	}

	trimmed := strings.TrimSpace(lineText)
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
		return "[comment]"
	}
	if strings.Contains(trimmed, "func ") && strings.Contains(trimmed, query) {
		return "[definition]"
	}
	if symbolFQN != "" {
		lastSeg := symbolFQN
		if idx := strings.LastIndex(symbolFQN, "/"); idx >= 0 {
			lastSeg = symbolFQN[idx+1:]
		}
		if strings.HasSuffix(lastSeg, "."+query) || lastSeg == query {
			return "[definition body]"
		}
	}
	return "[call site]"
}

func searchInSingleFile(filePath string, content string, query string, queryLower string, opts search.Options) []search.Match {
	var matches []search.Match
	lines := strings.Split(content, "\n")

	for i, line := range lines {
		if len(matches) >= opts.MaxMatchesPerFile {
			break
		}

		lineToSearch := line
		searchQuery := query
		if opts.CaseInsensitive {
			lineToSearch = strings.ToLower(line)
			searchQuery = queryLower
		}

		if strings.Contains(lineToSearch, searchQuery) {
			contextBefore := collectContextLines(lines, i, opts.ContextLines, true)
			contextAfter := collectContextLines(lines, i, opts.ContextLines, false)
			matches = append(matches, search.Match{
				FilePath:      filePath,
				Line:          i + 1,
				LineText:      strings.TrimRight(line, "\r\n"),
				ContextBefore: contextBefore,
				ContextAfter:  contextAfter,
			})
		}
	}

	return matches
}

func collectContextLines(lines []string, currentLine int, contextLines int, before bool) []string {
	var ctx []string
	start := currentLine - contextLines
	end := currentLine

	if before {
		if start < 0 {
			start = 0
		}
		for i := start; i < end; i++ {
			ctx = append(ctx, strings.TrimRight(lines[i], "\r\n"))
		}
		return ctx
	}

	start = currentLine + 1
	end = currentLine + 1 + contextLines
	if end > len(lines) {
		end = len(lines)
	}
	for i := start; i < end; i++ {
		ctx = append(ctx, strings.TrimRight(lines[i], "\r\n"))
	}
	return ctx
}

// withStagedMatches makes a dry run's search answer about the files as read
// and edit see them: the staged overlay over the disk. It searched the disk
// alone (LLM-11): a line the turn had already changed was still found, a line
// it had added was not, and the edit built from the hit failed as stale —
// the loop the model then went round.
//
// A staged file's disk matches are replaced by matches in its staged
// content; a staged file new to the disk is searched too. regex follows the
// disk search: ripgrep's pattern, or a plain substring without it.
func (c *Client) withStagedMatches(matches []search.Match, scope []string, query string, exclude []string, opts search.Options, regex bool) ([]search.Match, error) {
	if !c.isDryRun() || c.Overlay == nil {
		return matches, nil
	}
	staged := c.Overlay.StagedFileContent()
	removed := c.Overlay.removedInView()
	if len(staged) == 0 && len(removed) == 0 {
		return matches, nil
	}
	var scopes []string
	for _, p := range scope {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		_, rel, err := resolveWorkspacePath(c.Root, p)
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, rel)
	}
	kept := matches[:0:0]
	for _, m := range matches {
		rel, err := filepath.Rel(c.Root, m.FilePath)
		if err == nil {
			rel = filepath.ToSlash(rel)
			if _, isStaged := staged[rel]; isStaged {
				continue
			}
			if _, gone := removed[c.Overlay.key(rel)]; gone {
				continue
			}
		}
		kept = append(kept, m)
	}
	var re *regexp.Regexp
	if regex {
		pattern := query
		if opts.CaseInsensitive {
			pattern = "(?i)" + pattern
		}
		re, _ = regexp.Compile(pattern) // not RE2-compatible: fall back to a substring
	}
	paths := make([]string, 0, len(staged))
	for rel := range staged {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		if !inSearchScope(rel, scopes, exclude) {
			continue
		}
		abs := filepath.Join(c.Root, filepath.FromSlash(rel))
		if re != nil {
			kept = append(kept, searchStagedRegex(abs, staged[rel], re, opts)...)
			continue
		}
		kept = append(kept, searchInSingleFile(abs, staged[rel], query, strings.ToLower(query), opts)...)
	}
	return kept, nil
}

// inSearchScope reports whether rel is under one of scopes (all of the
// project when none) and outside the excluded directories.
func inSearchScope(rel string, scopes, exclude []string) bool {
	for _, part := range strings.Split(rel, "/") {
		for _, ex := range exclude {
			if part == ex {
				return false
			}
		}
	}
	if len(scopes) == 0 {
		return true
	}
	for _, s := range scopes {
		if s == "." || s == "" || rel == s || strings.HasPrefix(rel, strings.TrimSuffix(s, "/")+"/") {
			return true
		}
	}
	return false
}

func searchStagedRegex(filePath, content string, re *regexp.Regexp, opts search.Options) []search.Match {
	var out []search.Match
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if len(out) >= opts.MaxMatchesPerFile {
			break
		}
		if !re.MatchString(line) {
			continue
		}
		out = append(out, search.Match{
			FilePath:      filePath,
			Line:          i + 1,
			LineText:      strings.TrimRight(line, "\r\n"),
			ContextBefore: collectContextLines(lines, i, opts.ContextLines, true),
			ContextAfter:  collectContextLines(lines, i, opts.ContextLines, false),
		})
	}
	return out
}

// onlyStaged reports whether a search scope exists in the dry run's overlay
// but not on disk — a file or directory the turn has created. The disk
// search skips it (ripgrep fails on a missing path); withStagedMatches
// covers it.
func (c *Client) onlyStaged(abs, rel string) bool {
	if !c.isDryRun() || c.Overlay == nil {
		return false
	}
	if _, err := os.Stat(abs); err == nil {
		return false
	}
	for p := range c.Overlay.StagedFileContent() {
		if p == rel || strings.HasPrefix(p, strings.TrimSuffix(rel, "/")+"/") {
			return true
		}
	}
	return false
}
