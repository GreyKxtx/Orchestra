package wire

// index.status, index.configure, index.rebuild, index.embed, index.graph, index.outline, index.search. The results that carry CKG types stay in internal/core.

// IndexStatusParams is empty (reserved).
type IndexStatusParams struct{}

type CKGView struct {
	Available bool   `json:"available"`
	DBPath    string `json:"db_path,omitempty"`
	// Watching says the core follows the tree with file notifications, so a
	// refresh looks only at what changed instead of walking.
	Watching          bool           `json:"watching"`
	Files             int            `json:"files"`
	Nodes             int            `json:"nodes"`
	Edges             int            `json:"edges"`
	Embeddings        int            `json:"embeddings"`
	MissingEmbeddings int            `json:"missing_embeddings"`
	Funcs             int            `json:"funcs"`
	Types             int            `json:"types"`
	Packages          int            `json:"packages"`
	Tests             int            `json:"tests"`
	Langs             map[string]int `json:"langs,omitempty"`
}

// IndexLimits is the .orchestra.yml limits block.
type IndexLimits struct {
	ContextKB       int   `json:"context_kb"`
	MaxFiles        int   `json:"max_files"`
	MaxBytesPerFile int64 `json:"max_bytes_per_file"`
}

// IndexEmbed is the embeddings' settings as they resolve, without the key.
type IndexEmbed struct {
	Provider   string `json:"provider,omitempty"`
	APIBase    string `json:"api_base,omitempty"`
	Model      string `json:"model,omitempty"`
	Dimensions int    `json:"dimensions,omitempty"`
	BatchSize  int    `json:"batch_size,omitempty"`
	TimeoutS   int    `json:"timeout_s,omitempty"`
	// AutoIndex and SemanticAutoExplore are absent when the config does not say.
	AutoIndex               *bool `json:"auto_index,omitempty"`
	SemanticAutoExplore     *bool `json:"semantic_auto_explore,omitempty"`
	SemanticAutoExploreTopK int   `json:"semantic_auto_explore_top_k,omitempty"`
}

// IndexStatusResult exposes CKG graph stats and index-related config.
type IndexStatusResult struct {
	ProjectRoot    string      `json:"project_root"`
	ExcludeDirs    []string    `json:"exclude_dirs"`
	ContextLimitKB int         `json:"context_limit_kb"`
	Limits         IndexLimits `json:"limits"`
	Embed          IndexEmbed  `json:"embed"`
	Graph          CKGView     `json:"graph"`
	GraphUIPort    int         `json:"graph_ui_port"`
}

// IndexConfigureResult mirrors saved index settings.
type IndexConfigureResult struct {
	ExcludeDirs    []string    `json:"exclude_dirs"`
	ContextLimitKB int         `json:"context_limit_kb"`
	Limits         IndexLimits `json:"limits"`
	Embed          IndexEmbed  `json:"embed"`
	Persisted      bool        `json:"persisted"`
}

// IndexConfigureParams updates scope + embed settings in .orchestra.yml.
type IndexConfigureParams struct {
	ExcludeDirs             []string `json:"exclude_dirs,omitempty"`
	ContextLimitKB          *int     `json:"context_limit_kb,omitempty"`
	LimitsContextKB         *int     `json:"limits_context_kb,omitempty"`
	LimitsMaxFiles          *int     `json:"limits_max_files,omitempty"`
	LimitsMaxBytesPerFile   *int64   `json:"limits_max_bytes_per_file,omitempty"`
	EmbedAPIBase            string   `json:"embed_api_base,omitempty"`
	EmbedAPIKey             string   `json:"embed_api_key,omitempty"`
	EmbedModel              string   `json:"embed_model,omitempty"`
	EmbedBatchSize          *int     `json:"embed_batch_size,omitempty"`
	EmbedTimeoutS           *int     `json:"embed_timeout_s,omitempty"`
	SemanticAutoExplore     *bool    `json:"semantic_auto_explore,omitempty"`
	SemanticAutoExploreTopK *int     `json:"semantic_auto_explore_top_k,omitempty"`
	Persist                 *bool    `json:"persist,omitempty"`
}

// IndexRebuildParams triggers a synchronous CKG rescan.
type IndexRebuildParams struct{}

// IndexRebuildResult reports post-rebuild stats.
type IndexRebuildResult struct {
	Graph CKGView `json:"graph"`
}

// IndexEmbedParams runs vector indexing for CKG nodes.
type IndexEmbedParams struct {
	Rebuild *bool `json:"rebuild,omitempty"`
	Limit   int   `json:"limit,omitempty"`
}

// IndexEmbedResult summarizes the embed pass.
type IndexEmbedResult struct {
	Model     string `json:"model"`
	Embedded  int    `json:"embedded"`
	Total     int    `json:"total"`
	Remaining int    `json:"remaining"`
	Elapsed   string `json:"elapsed"`
}

// IndexGraphParams selects the granularity of index.graph: "file" (default)
// — folders, files and weighted file-to-file relations, what the Graph view
// draws — or "symbol", every indexed symbol with its relations.
type IndexGraphParams struct {
	Level string `json:"level,omitempty"`
}

// IndexOutlineParams asks for one file's symbols, by workspace-relative path
// with forward slashes — the id of a file node in index.graph.
type IndexOutlineParams struct {
	Path string `json:"path"`
	// Preview off returns the symbol list without reading the file.
	Preview *bool `json:"preview,omitempty"`
	// Symbol, a symbol's fqn in this file, narrows the answer to it and gives
	// its whole text in preview (v29). A symbol comes with stale: true and no
	// preview when the file is not what the graph read and reading it again
	// did not help.
	Symbol string `json:"symbol,omitempty"`
}

// IndexSearchParams looks functions and types up by part of their name (v29).
type IndexSearchParams struct {
	Query string `json:"query"`
	// Limit is at most 50, which is also what 0 means.
	Limit int `json:"limit,omitempty"`
}

// IndexSymbolHit is one symbol index.search found; line is 1-based.
type IndexSymbolHit struct {
	Name string `json:"name"`
	FQN  string `json:"fqn"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	Line int    `json:"line"`
}

// IndexSearchResult is what index.search found, the best match first.
// Available is false when the workspace has no graph store.
type IndexSearchResult struct {
	Available bool             `json:"available"`
	Symbols   []IndexSymbolHit `json:"symbols"`
}
