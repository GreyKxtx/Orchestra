package webtransport

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/orchestra/orchestra/internal/core"
	"github.com/orchestra/orchestra/protocol/wire"
)

// closedSessions implements GET /api/projects/{id}/sessions: the chats of a
// remembered project that is not open, read from its files. No core is started
// for it. The id has to be one of the remembered list; a path is never taken
// from the request.
func closedSessions(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := r.PathValue("id")
		for _, p := range opts.Registry.List() {
			if p.ID == id {
				// Its core answers session.list, and knows what the files do not.
				writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "project_open"})
				return
			}
		}
		var root string
		if opts.Known != nil {
			root, _ = opts.Known.PathForID(id)
		}
		if root == "" {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "unknown_project"})
			return
		}
		rows, partial := readWithin(sessionDirBudget, func(ctx context.Context, fn func(wire.SessionMeta)) error {
			return core.EachSessionOnDisk(ctx, root, fn)
		})
		writeJSONStatus(w, http.StatusOK, map[string]any{"sessions": rows, "partial": partial})
	}
}

// readWithin collects the rows each gives within budget, in session.list's
// order. partial says that there may be more: the time ran out, or the folder
// could not be read. A read that hangs on an unreachable share is left behind
// and ends by itself, as in inspectPaths.
func readWithin(budget time.Duration, each func(context.Context, func(wire.SessionMeta)) error) (rows []wire.SessionMeta, partial bool) {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	found := make(chan wire.SessionMeta)
	done := make(chan error, 1)
	go func() {
		done <- each(ctx, func(m wire.SessionMeta) {
			select {
			case found <- m:
			case <-ctx.Done():
			}
		})
	}()
	rows = []wire.SessionMeta{}
	for reading := true; reading; {
		select {
		case m := <-found:
			rows = append(rows, m)
		case err := <-done:
			// A row that came too late was dropped without an error.
			partial, reading = err != nil || ctx.Err() != nil, false
		case <-ctx.Done():
			partial, reading = true, false
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].UpdatedAt.After(rows[j].UpdatedAt) })
	return rows, partial
}
