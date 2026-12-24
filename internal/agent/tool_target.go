package agent

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/digest"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/internal/wsview"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol/wire"
)

// toolTarget is the place a call works on, read from its name and arguments
// before it runs: whether a write creates a file is only known then. nil when
// the tool works on no one place, and when a path it names is not the
// project's, so that no such path reaches the client.
func (a *Agent) toolTarget(ctx context.Context, name string, input json.RawMessage) *wire.ToolTarget {
	var args struct {
		Path    string `json:"path"`
		NewPath string `json:"new_path"`
		Pattern string `json:"pattern"`
	}
	// Arguments that do not parse name nothing; the tool will say so itself.
	_ = json.Unmarshal(input, &args)

	one := func(action, p string) *wire.ToolTarget {
		if strings.TrimSpace(p) == "" {
			return nil
		}
		rel, ok := a.projectPath(p)
		if !ok {
			return nil
		}
		return &wire.ToolTarget{Path: rel, Action: action}
	}
	// search is over the whole project unless one place inside it is named.
	search := func(paths ...string) *wire.ToolTarget {
		t := &wire.ToolTarget{Action: wire.ActionSearch}
		for _, p := range paths {
			rel, ok := a.projectPath(p)
			if !ok {
				return nil
			}
			if len(paths) == 1 && rel != "." {
				t.Path = rel
			}
		}
		return t
	}

	switch digest.NormalizeToolName(name) {
	case "read":
		return one(wire.ActionRead, args.Path)
	case "write":
		t := one(wire.ActionEdit, args.Path)
		if t != nil && a.tools != nil && !wsview.Exists(a.tools.View(ctx), t.Path) {
			t.Action = wire.ActionCreate
		}
		return t
	case "edit":
		return one(wire.ActionEdit, args.Path)
	case "fs.delete":
		return one(wire.ActionDelete, args.Path)
	case "fs.rename":
		if one(wire.ActionEdit, args.Path) == nil {
			return nil
		}
		return one(wire.ActionEdit, args.NewPath)
	case "grep":
		// As the tool reads them: one bare string is a list too.
		var grep tools.SearchTextRequest
		_ = json.Unmarshal(input, &grep)
		return search(grep.Paths...)
	case "glob":
		if dir := patternDir(args.Pattern); dir != "" {
			return search(dir)
		}
		return search()
	case "symbols":
		return one(wire.ActionSearch, args.Path)
	case "explore":
		return search()
	case "bash":
		return &wire.ToolTarget{Action: wire.ActionRun}
	}
	return nil
}

// projectPath is p as an event names it: relative to project_root, with
// forward slashes. false when it is not inside it, by name or through a link.
func (a *Agent) projectPath(p string) (string, bool) {
	if a.tools == nil {
		return "", false
	}
	root := a.tools.WorkspaceRoot()
	abs, rel, err := toolpath.ResolveWorkspacePath(root, p)
	// The second check refuses a link that leads nowhere yet.
	if err != nil || fsutil.CheckWriteInWorkspace(root, abs) != nil {
		return "", false
	}
	return path.Clean(rel), true
}

// patternDir is the folder a glob pattern names before its first wildcard.
func patternDir(pattern string) string {
	pattern = strings.ReplaceAll(strings.TrimSpace(pattern), `\`, "/")
	if i := strings.IndexAny(pattern, "*?[{"); i >= 0 {
		pattern = pattern[:i]
	}
	i := strings.LastIndexByte(pattern, '/')
	if i < 0 {
		return ""
	}
	return pattern[:i+1]
}

// changedAtRe reads the end of what write and edit say they did
// (internal/tools/fs, describeChange): the number of lines now there and the
// first of them.
var changedAtRe = regexp.MustCompile(`(\d+) lines?( added| removed)? at line (\d+)$`)

// linesFromResult adds to t the lines a write or an edit says it changed.
func linesFromResult(t *wire.ToolTarget, out []byte) *wire.ToolTarget {
	var res struct {
		Applied string `json:"applied"`
	}
	if t == nil || json.Unmarshal(out, &res) != nil {
		return t
	}
	m := changedAtRe.FindStringSubmatch(res.Applied)
	if m == nil {
		return t
	}
	count, _ := strconv.Atoi(m[1])
	at := *t
	at.StartLine, _ = strconv.Atoi(m[3])
	// Lines that were only removed leave no range, just the place.
	if m[2] != " removed" && count > 0 {
		at.EndLine = at.StartLine + count - 1
	}
	return &at
}
