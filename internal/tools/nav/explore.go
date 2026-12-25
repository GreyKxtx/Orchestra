package nav

import (
	"context"
	"fmt"
	"maps"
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

// unreadShown is how many files a note names.
const unreadShown = 10

// The notes on files that are not in an answer as they are now: the turn's own
// edits, and the files on disk.
const (
	unreadStaged    = "Note: the edited version of these files could not be parsed. What is said of them here is from before the edit; use grep and read for them.\n"
	graphNotChecked = "Note: the code graph was not compared with the files since the start. What is said here may be of an earlier version of them; read a file before relying on its lines.\n"
	unreadOnDisk    = "Note: these files could not be read or parsed as they are now. What the code graph has of them, if anything, is from an earlier version; use grep and read for them.\n"
)

// unreadNote is the note with the files under it; "" when there are none.
func unreadNote(note string, files map[string]error) string {
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(note)
	for i, path := range slices.Sorted(maps.Keys(files)) {
		if i == unreadShown {
			fmt.Fprintf(&b, "- … and %d more\n", len(files)-i)
			break
		}
		name := path
		if name == "" {
			name = "."
		}
		fmt.Fprintf(&b, "- %s: %v\n", name, files[path])
	}
	return b.String() + "\n"
}

func (c *Client) ExploreCodebase(ctx context.Context, req ExploreCodebaseRequest) (*ExploreCodebaseResponse, error) {
	note, content, err := c.explore(ctx, req)
	if err != nil {
		if note != "" {
			return nil, fmt.Errorf("%w\n%s", err, note)
		}
		return nil, err
	}
	return &ExploreCodebaseResponse{Content: note + content}, nil
}

// explore answers from the graph, with a note on the files it has not as they
// are now.
func (c *Client) explore(ctx context.Context, req ExploreCodebaseRequest) (note, content string, err error) {
	err = c.withCKG(func(snap CKGAccess) error {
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
		content, err = snap.Provider.ExploreSymbol(octx, req.SymbolName, ckg.ExploreOptions{
			Depth:     req.Depth,
			Direction: req.Direction,
		})
		note = unreadNote(unreadStaged, ckg.UnreadStaged(octx)) + unreadNote(unreadOnDisk, snap.Store.UnreadFiles(octx))
		if err != nil {
			return fmt.Errorf("explore symbol: %w", err)
		}
		return nil
	})
	return note, content, err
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
	checked := snap.Store.LastRefresh() != (ckg.RefreshStats{}) // before the rows are read
	nodes, err := snap.Store.FindRelevantNodes(ctx, query, 12)
	if err != nil || len(nodes) == 0 {
		return ""
	}
	note := unreadNote(unreadOnDisk, snap.Store.UnreadFiles(ctx))
	if !checked {
		// Which files could not be read is known once a pass went over them.
		note = graphNotChecked + "\n" + note
	}
	return snap.Store.FormatPromptContext(ctx, nodes, 1500) + strings.TrimSuffix("\n"+note, "\n")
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
