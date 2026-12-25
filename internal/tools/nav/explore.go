package nav

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
)

type ExploreCodebaseRequest struct {
	SymbolName string `json:"symbol_name"`
	Depth      int    `json:"depth,omitempty"`     // 1..4, default 2
	Direction  string `json:"direction,omitempty"` // downstream|upstream|both
}

type ExploreCodebaseResponse struct {
	Content string `json:"content"`
}

func (c *Client) ExploreCodebase(ctx context.Context, req ExploreCodebaseRequest) (*ExploreCodebaseResponse, error) {
	var out *ExploreCodebaseResponse
	err := c.withCKG(func(snap CKGAccess) error {
		if snap.Store == nil || snap.Provider == nil {
			return fmt.Errorf("%w; use grep and read", snap.unavailable())
		}
		orch := ckg.NewOrchestratorWithIgnores(snap.Store, c.Root, c.ExcludeDirs)
		if err := orch.UpdateGraph(ctx); err != nil {
			return fmt.Errorf("update ckg: %w", err)
		}
		octx, release, err := c.overlayCtx(ctx, orch)
		if err != nil {
			return err
		}
		defer release()
		content, err := snap.Provider.ExploreSymbol(octx, req.SymbolName, ckg.ExploreOptions{
			Depth:     req.Depth,
			Direction: req.Direction,
		})
		if err != nil {
			return fmt.Errorf("explore symbol: %w", err)
		}
		if slices.Contains(ckg.OverlayGaps(octx), ckg.GapStagedModule) {
			content += "\n\nNote: a go.mod is edited and not applied yet. Files the edits left alone are still under their old module path here, so callers and imports across the renamed module may be missing."
		}
		out = &ExploreCodebaseResponse{Content: content}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FetchCKGContext returns a <ckg_context> block for step-1 prompt injection:
// ranked FQNs plus a depth-1 neighborhood, capped at ~1500 tokens.
//
// It answers from the graph as it is and refreshes it in the background.
// Every agent run — every child of a fan-out too — used to refresh here
// synchronously under the graph's write lock: a scan per run, and the
// children serialized on it (DATA-3). A symbol the tree gained since the
// last pass shows up on the next run; explore refreshes before it answers.
func (c *Client) FetchCKGContext(ctx context.Context, query string) string {
	snap, unlock := c.ckgSnap()
	defer unlock()
	if snap.Store == nil {
		return ""
	}
	orch := ckg.NewOrchestratorWithIgnores(snap.Store, c.Root, c.ExcludeDirs)
	// The turn's ctx ends with the turn; the pass it started should not.
	orch.RefreshInBackground(context.WithoutCancel(ctx))
	nodes, err := snap.Store.FindRelevantNodes(ctx, query, 12)
	if err != nil || len(nodes) == 0 {
		return ""
	}
	return snap.Store.FormatPromptContext(ctx, nodes, 1500)
}

// SeedCKGSymbolForTest registers a symbol line range for E2E / eval harnesses.
func (c *Client) SeedCKGSymbolForTest(ctx context.Context, relPath, fileHash, symbol string, lineStart, lineEnd int) error {
	snap, unlock := c.ckgSnap()
	defer unlock()
	if snap.Store == nil {
		return snap.unavailable()
	}
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return fmt.Errorf("symbol is empty")
	}
	nodes := []ckg.Node{{
		FQN:       "eval." + symbol,
		ShortName: symbol,
		Kind:      "func",
		LineStart: lineStart,
		LineEnd:   lineEnd,
	}}
	snap.Store.LockIndex()
	defer snap.Store.UnlockIndex()
	return snap.Store.SaveFileNodes(ctx, relPath, fileHash, "go", "eval", "eval", nodes, nil)
}
