package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// indexLimits and indexEmbed give the config's blocks as the wire has them;
// the embeddings' key is not part of the answer.
func indexLimits(l config.LimitsConfig) wire.IndexLimits {
	return wire.IndexLimits{ContextKB: l.ContextKB, MaxFiles: l.MaxFiles, MaxBytesPerFile: l.MaxBytesPerFile}
}

func indexEmbed(e config.EmbedConfig) wire.IndexEmbed {
	return wire.IndexEmbed{
		Provider:                e.Provider,
		APIBase:                 e.APIBase,
		Model:                   e.Model,
		Dimensions:              e.Dimensions,
		BatchSize:               e.BatchSize,
		TimeoutS:                e.TimeoutS,
		AutoIndex:               e.AutoIndex,
		SemanticAutoExplore:     e.SemanticAutoExplore,
		SemanticAutoExploreTopK: e.SemanticAutoExploreTopK,
	}
}

// ckgViewToRPC maps the tools-layer CKG snapshot onto the RPC view.
func ckgViewToRPC(view tools.CKGIndexView) toolsCKGView {
	return toolsCKGView{
		Available:         view.Available,
		DBPath:            view.DBPath,
		Watching:          view.Watching,
		Files:             view.Files,
		Nodes:             view.Nodes,
		Edges:             view.Edges,
		Embeddings:        view.Embeddings,
		MissingEmbeddings: view.MissingEmb,
		Funcs:             view.Funcs,
		Types:             view.Types,
		Packages:          view.Packages,
		Tests:             view.Tests,
		Langs:             view.Langs,
	}
}

// IndexGraphResult is the graph as the UI draws it. Available is false when
// the workspace has no graph store yet; nodes and links are then empty, never
// null. Stats is the same counter set index.status reports — the Graph view
// shows it beside the picture, so it must not cost a second round trip.
type IndexGraphResult struct {
	Available bool            `json:"available"`
	Level     string          `json:"level"`
	Nodes     []ckg.GraphNode `json:"nodes"`
	Links     []ckg.GraphLink `json:"links"`
	Stats     toolsCKGView    `json:"stats"`
}

// IndexOutlineSymbol is a symbol plus the first lines of its source, which is
// what the Graph view shows when a function is opened.
type IndexOutlineSymbol struct {
	ckg.OutlineSymbol
	Preview string `json:"preview,omitempty"`
	// Truncated says the preview stops short of the symbol's last line.
	Truncated bool `json:"truncated,omitempty"`
}

// IndexOutlineResult is one file as the Graph view's detail pane reads it.
type IndexOutlineResult struct {
	Available bool                 `json:"available"`
	Path      string               `json:"path"`
	Language  string               `json:"language"`
	Lines     int                  `json:"lines"`
	Bytes     int                  `json:"bytes"`
	Symbols   []IndexOutlineSymbol `json:"symbols"`
}

const (
	// outlinePreviewLines is how much of one symbol comes back; a screenful,
	// enough to tell what a function does without shipping the file twice.
	outlinePreviewLines = 40
	// outlinePreviewBudget caps the whole answer's preview lines.
	outlinePreviewBudget = 2000
	// outlineMaxFileBytes is the largest file read for previews.
	outlineMaxFileBytes = 2 * 1024 * 1024
)

// IndexOutline answers index.outline: a file's indexed symbols, each with the
// first lines of its source. The file is read through the workspace resolver,
// so a path that points outside the workspace is refused rather than read.
func (c *Core) IndexOutline(ctx context.Context, params IndexOutlineParams) (*IndexOutlineResult, error) {
	if c == nil || c.tools == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	rel := strings.TrimSpace(strings.ReplaceAll(params.Path, "\\", "/"))
	if rel == "" {
		return nil, protocol.NewError(protocol.InvalidParams, "path is required", nil)
	}
	res := &IndexOutlineResult{Path: rel, Symbols: []IndexOutlineSymbol{}}

	outline, ok, err := c.tools.CKGFileOutline(ctx, rel)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if ok && outline != nil {
		res.Available = outline.Available
		res.Language = outline.Language
		for _, s := range outline.Symbols {
			res.Symbols = append(res.Symbols, IndexOutlineSymbol{OutlineSymbol: s})
		}
	}

	preview := true
	if params.Preview != nil {
		preview = *params.Preview
	}
	abs, _, err := fsutil.ResolveInWorkspace(c.workspaceRoot, filepath.Join(c.workspaceRoot, filepath.FromSlash(rel)))
	if err != nil {
		return nil, protocol.NewError(protocol.PathTraversal, err.Error(), nil)
	}
	info, statErr := os.Stat(abs)
	if statErr != nil || info.IsDir() || info.Size() > outlineMaxFileBytes {
		return res, nil
	}
	data, readErr := os.ReadFile(abs)
	if readErr != nil {
		return res, nil
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	res.Bytes = len(data)
	res.Lines = len(lines)
	if !preview {
		return res, nil
	}
	budget := outlinePreviewBudget
	for i := range res.Symbols {
		s := &res.Symbols[i]
		start := s.LineStart
		if start < 1 {
			start = 1
		}
		if start > len(lines) {
			continue
		}
		end := s.LineEnd
		if end < start {
			end = start
		}
		if end > len(lines) {
			end = len(lines)
		}
		want := end - start + 1
		take := want
		if take > outlinePreviewLines {
			take = outlinePreviewLines
		}
		if take > budget {
			take = budget
		}
		if take <= 0 {
			break
		}
		s.Preview = strings.Join(lines[start-1:start-1+take], "\n")
		s.Truncated = take < want
		budget -= take
	}
	return res, nil
}

// IndexGraph answers index.graph from the CKG store.
func (c *Core) IndexGraph(ctx context.Context, params IndexGraphParams) (*IndexGraphResult, error) {
	if c == nil || c.tools == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	level := strings.ToLower(strings.TrimSpace(params.Level))
	if level == "" {
		level = "file"
	}
	if level != "file" && level != "symbol" {
		return nil, protocol.NewError(protocol.InvalidParams, "level must be file or symbol", map[string]any{"level": params.Level})
	}
	g, ok, err := c.tools.CKGGraph(ctx, level)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	res := &IndexGraphResult{Available: ok, Level: level, Nodes: []ckg.GraphNode{}, Links: []ckg.GraphLink{}}
	if view, statErr := c.tools.CKGIndexStatus(ctx); statErr == nil {
		res.Stats = ckgViewToRPC(view)
		res.Stats.DBPath = ""
	}
	if ok && g != nil {
		if g.Nodes != nil {
			res.Nodes = g.Nodes
		}
		if g.Links != nil {
			res.Links = g.Links
		}
	}
	return res, nil
}

// IndexStatus returns graph counters and index configuration.
func (c *Core) IndexStatus(_ IndexStatusParams) (*IndexStatusResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	ctx := context.Background()
	view, err := c.tools.CKGIndexStatus(ctx)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	graph := ckgViewToRPC(view)
	exclude := append([]string(nil), c.cfg.ExcludeDirs...)
	ctxKB := c.cfg.ContextLimit
	if c.cfg.Limits.ContextKB > 0 {
		ctxKB = c.cfg.Limits.ContextKB
	}
	emb := c.cfg.ResolvedEmbed()
	return &IndexStatusResult{
		ProjectRoot:    c.cfg.ProjectRoot,
		ExcludeDirs:    exclude,
		ContextLimitKB: ctxKB,
		Limits:         indexLimits(c.cfg.Limits),
		Embed:          indexEmbed(emb),
		Graph:          graph,
		GraphUIPort:    6061,
	}, nil
}

// IndexConfigure hot-saves index scope + embed settings.
func (c *Core) IndexConfigure(ctx context.Context, params IndexConfigureParams) (*IndexConfigureResult, error) {
	c = c.pinned()
	if c == nil || c.cfg == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	persist := true
	if params.Persist != nil {
		persist = *params.Persist
	}

	e, err := c.editConfig(ctx)
	if err != nil {
		return nil, err
	}
	defer e.done()
	cfg := e.cfg

	if params.ExcludeDirs != nil {
		out := make([]string, 0, len(params.ExcludeDirs))
		for _, d := range params.ExcludeDirs {
			t := strings.TrimSpace(d)
			if t != "" {
				out = append(out, t)
			}
		}
		cfg.ExcludeDirs = out
	}
	if params.ContextLimitKB != nil && *params.ContextLimitKB > 0 {
		cfg.ContextLimit = *params.ContextLimitKB
		cfg.Limits.ContextKB = *params.ContextLimitKB
	}
	if params.LimitsContextKB != nil && *params.LimitsContextKB > 0 {
		cfg.Limits.ContextKB = *params.LimitsContextKB
	}
	if params.LimitsMaxFiles != nil && *params.LimitsMaxFiles > 0 {
		cfg.Limits.MaxFiles = *params.LimitsMaxFiles
	}
	if params.LimitsMaxBytesPerFile != nil && *params.LimitsMaxBytesPerFile > 0 {
		cfg.Limits.MaxBytesPerFile = *params.LimitsMaxBytesPerFile
	}

	if base := strings.TrimSpace(params.EmbedAPIBase); base != "" {
		cfg.Embed.APIBase = base
	}
	if key := strings.TrimSpace(params.EmbedAPIKey); key != "" {
		cfg.Embed.APIKey = key
	}
	if model := strings.TrimSpace(params.EmbedModel); model != "" {
		cfg.Embed.Model = model
	}
	if params.EmbedBatchSize != nil && *params.EmbedBatchSize > 0 {
		cfg.Embed.BatchSize = *params.EmbedBatchSize
	}
	if params.EmbedTimeoutS != nil && *params.EmbedTimeoutS > 0 {
		cfg.Embed.TimeoutS = *params.EmbedTimeoutS
	}
	if params.SemanticAutoExplore != nil {
		cfg.Embed.SemanticAutoExplore = params.SemanticAutoExplore
	}
	if params.SemanticAutoExploreTopK != nil && *params.SemanticAutoExploreTopK > 0 {
		cfg.Embed.SemanticAutoExploreTopK = *params.SemanticAutoExploreTopK
	}

	persisted, err := e.commit(persist)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to persist index config: "+err.Error(), nil)
	}

	ctxKB := cfg.ContextLimit
	if cfg.Limits.ContextKB > 0 {
		ctxKB = cfg.Limits.ContextKB
	}
	emb := cfg.ResolvedEmbed()
	return &IndexConfigureResult{
		ExcludeDirs:    append([]string(nil), cfg.ExcludeDirs...),
		ContextLimitKB: ctxKB,
		Limits:         indexLimits(cfg.Limits),
		Embed:          indexEmbed(emb),
		Persisted:      persisted,
	}, nil
}

// IndexRebuild rescans the workspace into the CKG store.
func (c *Core) IndexRebuild(ctx context.Context, _ IndexRebuildParams) (*IndexRebuildResult, error) {
	if c == nil || c.tools == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	defer c.working()()
	// Shared: it is the pass every explore makes, over the whole tree, and
	// the store takes one writer at a time.
	release, err := c.shareRun(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := c.tools.RebuildCKG(ctx); err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	view, err := c.tools.CKGIndexStatus(ctx)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return &IndexRebuildResult{Graph: ckgViewToRPC(view)}, nil
}

// IndexEmbed vectorizes CKG nodes for semantic_search.
func (c *Core) IndexEmbed(ctx context.Context, params IndexEmbedParams) (*IndexEmbedResult, error) {
	if c == nil || c.tools == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	defer c.working()()
	rebuild := false
	if params.Rebuild != nil {
		rebuild = *params.Rebuild
	}
	// Shared, as the background pass at start is: it adds vectors, and takes
	// minutes in which every chat would otherwise wait.
	release, err := c.shareRun(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	res, err := c.tools.RunCKGEmbed(ctx, rebuild, params.Limit)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	return &IndexEmbedResult{
		Model:     res.Model,
		Embedded:  res.Embedded,
		Total:     res.Total,
		Remaining: res.Remaining,
		Elapsed:   res.Elapsed,
	}, nil
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	IndexConfigureParams = wire.IndexConfigureParams
	IndexEmbedParams     = wire.IndexEmbedParams
	IndexEmbedResult     = wire.IndexEmbedResult
	IndexGraphParams     = wire.IndexGraphParams
	IndexOutlineParams   = wire.IndexOutlineParams
	IndexRebuildParams   = wire.IndexRebuildParams
	IndexRebuildResult   = wire.IndexRebuildResult
	IndexStatusParams    = wire.IndexStatusParams
	IndexStatusResult    = wire.IndexStatusResult
	IndexConfigureResult = wire.IndexConfigureResult
	toolsCKGView         = wire.CKGView
)
