package session

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/embed"
	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/llm"
)

type MemoryWriteRequest struct {
	Content string `json:"content"`
	Scope   string `json:"scope,omitempty"`
	// Type decides how the entry is ranked when memory is sliced into a
	// prompt: feedback | user | project | reference. Anything else, empty
	// included, is a project fact.
	Type string `json:"type,omitempty"`
}

type MemoryWriteResponse struct {
	Path    string `json:"path"`
	Written int    `json:"written"`
	Scope   string `json:"scope,omitempty"`
	Type    string `json:"type,omitempty"`
	// Replaced is true when the note restated a fact already in memory and
	// updated it in place instead of adding a second copy.
	Replaced bool `json:"replaced,omitempty"`
}

type MemoryReadRequest struct {
	Layer string `json:"layer,omitempty"`
	Path  string `json:"path,omitempty"`
	MaxKB int    `json:"max_kb,omitempty"`
}

type MemoryReadResponse struct {
	memory.ReadResult
}

type MemorySearchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"`
}

type MemorySearchHit struct {
	Layer   string `json:"layer"`
	Snippet string `json:"snippet"`
}

type MemorySearchResponse struct {
	Hits []MemorySearchHit `json:"hits"`
	// Degraded explains why these are plain substring matches when semantic
	// ranking was configured and then failed, or this chat's words may not go
	// to the service. Empty when embeddings are not
	// configured at all (nothing was promised) or when ranking worked.
	Degraded string `json:"degraded,omitempty"`
}

func (c *Client) MemoryWrite(ctx context.Context, req MemoryWriteRequest) (*MemoryWriteResponse, error) {
	if c == nil {
		return nil, fmt.Errorf("session client is nil")
	}
	store := c.memoryStore()
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "project"
	}
	res, err := store.AppendEntryFrom(scope, memory.NormalizeEntryType(req.Type), req.Content, memorySource(llm.TraceFrom(ctx)))
	if err != nil {
		return nil, err
	}
	return &MemoryWriteResponse{
		Path: res.Path, Written: res.Written, Scope: scope,
		Type: res.Type, Replaced: res.Replaced,
	}, nil
}

// memorySource names who is writing a memory entry: the subagent task, or the
// main agent, and the run. Memory is injected into every later prompt, so a
// note has to stay traceable to the run and agent that wrote it — a subagent
// that read a hostile page could otherwise plant instructions for good.
func memorySource(t llm.Trace) string {
	who := "main agent"
	if t.TaskID != "" {
		who = t.TaskID
	}
	if t.RunID == "" {
		if t.TaskID == "" {
			return ""
		}
		return who
	}
	return who + ", run " + t.RunID
}

func (c *Client) MemoryRead(ctx context.Context, req MemoryReadRequest) (*MemoryReadResponse, error) {
	if c == nil {
		return nil, fmt.Errorf("session client is nil")
	}
	_ = ctx
	store := c.memoryStore()
	maxBytes := req.MaxKB * 1024
	if maxBytes <= 0 {
		cfg := c.memCfg()
		maxBytes = cfg.InjectBytes()
	}
	result := store.Read(req.Layer, req.Path, maxBytes)
	return &MemoryReadResponse{ReadResult: result}, nil
}

func (c *Client) MemorySearch(ctx context.Context, req MemorySearchRequest) (*MemorySearchResponse, error) {
	if c == nil {
		return nil, fmt.Errorf("session client is nil")
	}
	_ = ctx
	q := strings.TrimSpace(req.Query)
	if q == "" {
		return nil, fmt.Errorf("query is empty")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 8
	}
	store := c.memoryStore()
	embCfg, held := c.embedConfig()
	var degraded string
	switch {
	case held != "":
		degraded = held + " — results below are substring matches"
	case strings.TrimSpace(embCfg.Model) != "":
		// The notes go along with the question, also those a chat wrote whose
		// own words may not go there: a note that was saved to the project's
		// memory is the project's text from then on.
		hits, err := memory.SemanticSearchIndexed(ctx, store, c.Root, q, limit, embed.New(embCfg), c.memoryVectorStore())
		switch {
		case err != nil:
			// Configuring embed.model promises semantic ranking. Answering with
			// substring matches anyway and saying nothing is how a dead
			// embedding endpoint stays invisible for an entire field run.
			degraded = fmt.Sprintf("semantic ranking unavailable (%v) — results below are substring matches", err)
		case len(hits) > 0:
			out := make([]MemorySearchHit, 0, len(hits))
			for _, h := range hits {
				out = append(out, MemorySearchHit{Layer: h.Layer, Snippet: h.Snippet})
			}
			return &MemorySearchResponse{Hits: out}, nil
		}
	}
	var hits []MemorySearchHit
	add := func(layer, content string) {
		for _, e := range memory.SearchEntries(content, q, limit-len(hits)) {
			snip := e
			if len(snip) > 400 {
				snip = snip[:400] + "…"
			}
			hits = append(hits, MemorySearchHit{Layer: layer, Snippet: snip})
			if len(hits) >= limit {
				return
			}
		}
	}
	if res := store.Read("repo", "", 256*1024); res.Content != "" {
		add("repo", res.Content)
	}
	// Store.Read reports its failure modes as CONTENT, not as errors: the
	// session layer with no active session answers "no active session_id".
	// Searching that returns a hit indistinguishable from a remembered fact,
	// attributed to a layer that does not exist yet. Skipping the layer beats
	// matching the sentinel by name, which breaks when the wording changes.
	if c.sid() != "" && len(hits) < limit {
		if res := store.Read("session", "", 128*1024); res.Content != "" {
			add("session", res.Content)
		}
	}
	if res := store.Read("global", "", 64*1024); res.Content != "" && len(hits) < limit {
		add("global", res.Content)
	}
	if res := store.Read("orchestra-user", "", 64*1024); res.Content != "" && len(hits) < limit {
		add("orchestra-user", res.Content)
	}
	if res := store.Read("orchestra", "", 64*1024); res.Content != "" && len(hits) < limit {
		add("orchestra", res.Content)
	}
	for _, lh := range lessons.Search(c.Root, q, limit-len(hits)) {
		snip := lh.Snippet
		if lh.Dept != "" {
			snip = "[" + lh.Dept + "] " + snip
		}
		hits = append(hits, MemorySearchHit{Layer: "lessons", Snippet: snip})
		if len(hits) >= limit {
			break
		}
	}
	return &MemorySearchResponse{Hits: hits, Degraded: degraded}, nil
}

func (c *Client) memoryStore() *memory.Store {
	cfg := c.memCfg()
	return memory.NewStore(c.Root, c.sid(), cfg)
}

func (c *Client) AppendSessionMemory(content string) error {
	if c == nil {
		return nil
	}
	_, _, err := c.memoryStore().Append("session", content)
	return err
}
