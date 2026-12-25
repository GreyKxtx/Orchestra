package tools

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/tools/nav"
)

func (r *Runner) snapshotCKG() (nav.CKGAccess, func()) {
	r.ckgMu.RLock()
	return nav.CKGAccess{Store: r.ckgStore, Provider: r.ckgProvider, Err: r.ckgErr}, r.ckgMu.RUnlock
}

// embedHeld is why a search went by words in a chat whose words may not go to
// the embedding service (config.MayEmbed).
const embedHeld = "semantic ranking is off in this chat: the project names the embedding service or its address, and nobody has trusted this project, so nothing was sent there"

// embedFor is the embedding service for a tool called with ctx, and why there is
// none. The runner is shared by every chat, and what is sent holds the words of
// one, so whoever embeds for a call takes the service from here. The index of
// the code is made in the background from the project's own text
// (WarmupEmbeddings) and is no chat's.
func (r *Runner) embedFor(ctx context.Context) (cfg config.EmbedConfig, held string) {
	r.ckgMu.RLock()
	cfg = r.embedCfg
	r.ckgMu.RUnlock()
	if may := r.TurnAt(ctx).embedGate(); strings.TrimSpace(cfg.Model) != "" && may != nil && !may(cfg) {
		return config.EmbedConfig{}, embedHeld
	}
	return cfg, ""
}

func (r *Runner) navClient(ctx context.Context) *nav.Client {
	if r == nil {
		return nil
	}
	return nav.NewClient(
		r.workspaceRoot,
		r.excludeDirs,
		func() (config.EmbedConfig, string) { return r.embedFor(ctx) },
		r.snapshotCKG,
		func() *lsp.Manager { return r.lspManager },
	).WithStaged(r.stagedFilesAt)
}

// stagedFilesAt is the staged files of the view behind ctx — the task's
// layer over the turn's overlay — with those deleted in it, and a reader of
// them, for the code graph to answer from (LLM-11).
func (r *Runner) stagedFilesAt(ctx context.Context) ([]ckg.StagedFile, func(string) ([]byte, bool)) {
	o := r.overlayAt(ctx)
	if o == nil {
		return nil, nil
	}
	var out []ckg.StagedFile
	for _, p := range o.ListStagedPaths() {
		if c, ok := o.EffectiveContent(p); ok {
			out = append(out, ckg.StagedFile{Path: p, Content: []byte(c)})
		}
	}
	for _, p := range o.RemovedPaths() {
		out = append(out, ckg.StagedFile{Path: p, Gone: true})
	}
	return out, func(rel string) ([]byte, bool) {
		c, ok := o.EffectiveContent(filepath.ToSlash(rel))
		if !ok {
			return nil, false
		}
		return []byte(c), true
	}
}

func (r *Runner) ExploreCodebase(ctx context.Context, req ExploreCodebaseRequest) (*ExploreCodebaseResponse, error) {
	return r.navClient(ctx).ExploreCodebase(ctx, req)
}

func (r *Runner) CodeSymbols(ctx context.Context, req CodeSymbolsRequest) (*CodeSymbolsResponse, error) {
	return r.navClient(ctx).CodeSymbols(ctx, req)
}

func (r *Runner) SemanticSearch(ctx context.Context, req SemanticSearchRequest) (*SemanticSearchResponse, error) {
	return r.navClient(ctx).SemanticSearch(ctx, req)
}

func (r *Runner) RepoMap(ctx context.Context, req RepoMapRequest) (*RepoMapResponse, error) {
	return r.navClient(ctx).RepoMap(ctx, req)
}

func (r *Runner) CKGIndexStatus(ctx context.Context) (CKGIndexView, error) {
	return r.navClient(ctx).CKGIndexStatus(ctx)
}

// CKGGraph is the graph for the UI's Graph view; see nav.Client.CKGGraph.
func (r *Runner) CKGGraph(ctx context.Context, level string) (*CKGGraphData, bool, error) {
	return r.navClient(ctx).CKGGraph(ctx, level)
}

// WithGraph hands do the code graph; see nav.Client.WithGraph.
func (r *Runner) WithGraph(do func(*ckg.Orchestrator) error) (bool, error) {
	return r.navClient(context.Background()).WithGraph(do)
}

// CKGFileOutline is one file's indexed symbols; see nav.Client.CKGFileOutline.
func (r *Runner) CKGFileOutline(ctx context.Context, path string) (*CKGFileOutline, bool, error) {
	return r.navClient(ctx).CKGFileOutline(ctx, path)
}

func (r *Runner) RebuildCKG(ctx context.Context) error {
	return r.navClient(ctx).RebuildCKG(ctx)
}

func (r *Runner) RunCKGEmbed(ctx context.Context, rebuild bool, limit int) (*CKGEmbedResult, error) {
	return r.navClient(ctx).RunCKGEmbed(ctx, rebuild, limit)
}

func (r *Runner) SetIndexRuntime(excludeDirs []string, embedCfg config.EmbedConfig) {
	if r == nil {
		return
	}
	r.ckgMu.Lock()
	defer r.ckgMu.Unlock()
	r.excludeDirs = append([]string(nil), excludeDirs...)
	r.embedCfg = embedCfg
}

func (r *Runner) SeedCKGSymbolForTest(ctx context.Context, relPath, fileHash, symbol string, lineStart, lineEnd int) error {
	return r.navClient(ctx).SeedCKGSymbolForTest(ctx, relPath, fileHash, symbol, lineStart, lineEnd)
}

func (r *Runner) FetchCKGContext(ctx context.Context, query string) string {
	return r.navClient(ctx).FetchCKGContext(ctx, query)
}
