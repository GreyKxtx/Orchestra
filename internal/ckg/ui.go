package ckg

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/tools/toolpath"
)

//go:embed ui/index.html
var uiFS embed.FS

type GraphData struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
}

type GraphNode struct {
	ID    string         `json:"id"`
	Group string         `json:"group"` // file, folder, struct, interface, func, method, test, global_var
	Name  string         `json:"name"`
	Meta  map[string]any `json:"meta,omitempty"` // Rich metadata for the Bottom Panel
	// Lines, Bytes and Language are a file node's, from the file on disk
	// (FileSizes). Absent is not known; an empty file says 0.
	Lines    *int   `json:"lines,omitempty"`
	Bytes    *int   `json:"bytes,omitempty"`
	Language string `json:"language,omitempty"`
}

type GraphLink struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Relation string `json:"relation"` // in_file, calls, uses; in_folder in the file-level graph
	// Weight is how many symbol-level relations a file-level link stands
	// for (BuildFileGraphData); zero on symbol-level links.
	Weight int `json:"weight,omitempty"`
}

// BuildFileGraphData is the graph at file granularity: folders and files as
// nodes, containment and file-to-file relations as links, each relation link
// carrying how many symbol-level edges it stands for. The symbol graph of a
// real repository runs to tens of thousands of nodes — too many to lay out,
// and not what "the shape of the project" means to someone looking at it.
// Symbols whose target has no file (external, unresolved) contribute nothing.
func BuildFileGraphData(ctx context.Context, store *Store) (*GraphData, error) {
	defer store.readLock(ctx)()
	return buildFileGraph(ctx, store)
}

// buildFileGraph is BuildFileGraphData under the caller's read lock.
func buildFileGraph(ctx context.Context, store *Store) (*GraphData, error) {
	full, uses, err := buildGraph(ctx, store)
	if err != nil {
		return nil, err
	}
	out := &GraphData{Nodes: []GraphNode{}, Links: []GraphLink{}}
	goFiles, err := readGoFiles(ctx, store)
	if err != nil {
		return nil, err
	}
	filesOf := make(map[string][]string) // symbol id → the files that declare it
	for _, l := range full.Links {
		if l.Relation == "in_file" {
			filesOf[l.Source] = append(filesOf[l.Source], l.Target)
		}
	}
	for _, n := range full.Nodes {
		if n.Group == "file" || n.Group == "folder" {
			out.Nodes = append(out.Nodes, n)
		}
	}

	type pair struct{ from, to string }
	weights := make(map[pair]int)
	relation := make(map[pair]string)
	for _, u := range uses {
		meant, _ := goFiles.meant(u.file, filesOf[u.target])
		for _, to := range meant {
			if to == u.file {
				continue
			}
			p := pair{u.file, to}
			weights[p]++
			if relation[p] == "" || u.relation == "calls" {
				relation[p] = u.relation
			}
		}
	}
	pairs := make([]pair, 0, len(weights))
	for p := range weights {
		pairs = append(pairs, p)
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].from != pairs[j].from {
			return pairs[i].from < pairs[j].from
		}
		return pairs[i].to < pairs[j].to
	})
	for _, p := range pairs {
		out.Links = append(out.Links, GraphLink{Source: p.from, Target: p.to, Relation: relation[p], Weight: weights[p]})
	}

	// Containment: every file and folder hangs off its parent folder. The
	// full graph already has a folder node for every ancestor directory.
	for _, n := range out.Nodes {
		parent := path.Dir(n.ID)
		if parent == "." || parent == "/" || parent == n.ID {
			continue
		}
		out.Links = append(out.Links, GraphLink{Source: n.ID, Target: parent, Relation: "in_folder"})
	}
	return out, nil
}

func sourceHandlerFunc(workspaceRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filePath := r.URL.Query().Get("file")
		startStr := r.URL.Query().Get("start")
		endStr := r.URL.Query().Get("end")
		if filePath == "" || startStr == "" || endStr == "" {
			http.Error(w, "missing params", http.StatusBadRequest)
			return
		}
		// The same resolution every tool uses: no "..", no absolute path, no
		// symlink out of the workspace, and never the credential files.
		fullPath, _, err := toolpath.ResolveWorkspacePath(workspaceRoot, filePath)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		content, err := os.ReadFile(fullPath)
		if err != nil {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		lines := strings.Split(string(content), "\n")
		start := 0
		end := len(lines)
		fmt.Sscanf(startStr, "%d", &start)
		fmt.Sscanf(endStr, "%d", &end)
		if start < 1 {
			start = 1
		}
		if end > len(lines) {
			end = len(lines)
		}
		if start > end {
			start = end
		}
		snippet := ""
		if end > 0 {
			snippet = strings.Join(lines[start-1:end], "\n")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(snippet))
	}
}

// StartUIServer serves the CKG visualization on 127.0.0.1:port.
//
// The graph and /api/source expose the project's code, so the server is
// loopback-only and every request carries token: the first page load takes it
// from ?token= (the URL the command prints) and trades it for an HttpOnly
// cookie. It used to listen on every interface with no check at all, which
// published the source tree to the local network.
func StartUIServer(store *Store, workspaceRoot string, port int, token string) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("ckg-ui: a token is required")
	}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/graph", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		data, err := BuildGraphData(ctx, store)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(data)
	})

	// Serve source code snippets
	mux.HandleFunc("/api/source", sourceHandlerFunc(workspaceRoot))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		indexHtml, err := uiFS.ReadFile("ui/index.html")
		if err != nil {
			http.Error(w, "UI not found", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHtml)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	log.Printf("Starting CKG UI server at http://%s/?token=%s", addr, token)
	srv := &http.Server{
		Addr:              addr,
		Handler:           requireUIToken(token, mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv.ListenAndServe()
}

const uiTokenCookie = "orchestra_ckg_ui"

// requireUIToken admits a request that carries token as ?token=, as the
// cookie set on the first load, or as a bearer header. A Host other than the
// loopback address is refused as well, which keeps a DNS-rebinding page from
// reaching the server by name.
func requireUIToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		match := func(v string) bool {
			return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(v)), []byte(token)) == 1
		}
		if q := r.URL.Query().Get("token"); q != "" && match(q) {
			http.SetCookie(w, &http.Cookie{Name: uiTokenCookie, Value: token, Path: "/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode})
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie(uiTokenCookie); err == nil && match(c.Value) {
			next.ServeHTTP(w, r)
			return
		}
		if auth := r.Header.Get("Authorization"); len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") && match(auth[7:]) {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

// BuildGraphData is the graph symbol by symbol. It waits out a refresh, which
// writes a file at a time and links the calls last.
func BuildGraphData(ctx context.Context, store *Store) (*GraphData, error) {
	defer store.readLock(ctx)()
	data, _, err := buildGraph(ctx, store)
	return data, err
}

// hiddenFromGraph says a file of the store is not shown: fixtures and copies
// of other people's code are no part of the project's shape.
func hiddenFromGraph(p string) bool {
	return strings.HasPrefix(p, "testdata") || strings.HasPrefix(p, "vendor")
}

// symbolUse is an edge of the graph from a symbol as one file declares it.
type symbolUse struct{ file, target, relation string }

// buildGraph is BuildGraphData under the caller's read lock, and the edges it
// is made of. A name that several files declare is one node, in all of them.
func buildGraph(ctx context.Context, store *Store) (*GraphData, []symbolUse, error) {
	if store.db == nil {
		return nil, nil, errStoreClosed
	}
	data := &GraphData{
		Nodes: []GraphNode{},
		Links: []GraphLink{},
	}

	// 1. Fetch Files
	fileRows, err := store.q(ctx).QueryContext(ctx, "SELECT id, path, language FROM files")
	if err != nil {
		return nil, nil, err
	}
	defer fileRows.Close()

	fileIDtoPath := make(map[int64]string)
	fileStats := make(map[string]int) // path -> symbol count

	for fileRows.Next() {
		var id int64
		var filePath, lang string
		if err := fileRows.Scan(&id, &filePath, &lang); err != nil {
			return nil, nil, err
		}
		fileIDtoPath[id] = filePath
		if hiddenFromGraph(filePath) {
			continue
		}
		data.Nodes = append(data.Nodes, GraphNode{
			ID:       filePath,
			Group:    "file",
			Name:     path.Base(filePath),
			Language: lang,
			// The count of its symbols is added below.
			Meta: map[string]any{
				"file":     filePath,
				"language": lang,
			},
		})
	}
	if err := fileRows.Err(); err != nil {
		return nil, nil, err
	}

	// 2. Fetch Nodes (v2 schema: fqn, short_name, kind)
	nodeRows, err := store.q(ctx).QueryContext(ctx, "SELECT id, file_id, fqn, short_name, kind, line_start, line_end FROM nodes")
	if err != nil {
		return nil, nil, err
	}
	defer nodeRows.Close()

	nodeIdToGlobalId := make(map[int64]string)
	nodeFile := make(map[int64]string)
	nodeAt := make(map[string]int) // graph node ID → where it is in data.Nodes
	// fqnToGlobalId maps FQN → graph node ID for edge resolution
	fqnToGlobalId := make(map[string]string)

	// Track connections for metadata
	callsCount := make(map[string]int)
	calledByCount := make(map[string]int)

	for nodeRows.Next() {
		var id, fileID int64
		var fqn, shortName, kind string
		var start, end int
		if err := nodeRows.Scan(&id, &fileID, &fqn, &shortName, &kind, &start, &end); err != nil {
			return nil, nil, err
		}
		filePath := fileIDtoPath[fileID]

		// Skip nodes from testdata/vendor
		if hiddenFromGraph(filePath) {
			continue
		}
		fileStats[filePath]++

		// Map v2 kind → UI group. Keep "func" as default.
		group := "func"
		switch kind {
		case "method":
			group = "method"
		case "struct":
			group = "struct"
		case "interface":
			group = "interface"
		case "type":
			group = "struct" // render generic types as struct
		case "element", "style":
			group = kind // a page's components and its rules (web.go)
		}

		// Simple heuristic: if short_name starts with Test, it's a test
		if strings.HasPrefix(shortName, "Test") {
			group = "test"
		}

		// Use FQN as the unique graph ID; short_name as the display label
		globalID := fqn
		nodeIdToGlobalId[id], nodeFile[id] = globalID, filePath
		fqnToGlobalId[fqn] = globalID

		meta := map[string]any{
			"name":       shortName,
			"fqn":        fqn,
			"file":       filePath,
			"line_start": start,
			"line_end":   end,
		}

		node := GraphNode{
			ID:    globalID,
			Group: group,
			Name:  shortName, // JSON "name" backed by short_name
			Meta:  meta,
		}
		if i, ok := nodeAt[globalID]; !ok {
			nodeAt[globalID] = len(data.Nodes)
			data.Nodes = append(data.Nodes, node)
		} else if had, _ := data.Nodes[i].Meta["file"].(string); filePath < had {
			data.Nodes[i] = node
		}

		data.Links = append(data.Links, GraphLink{
			Source:   globalID,
			Target:   filePath,
			Relation: "in_file",
		})
	}

	if err := nodeRows.Err(); err != nil {
		return nil, nil, err
	}

	// Update file symbol counts
	for i, n := range data.Nodes {
		if n.Group == "file" {
			data.Nodes[i].Meta["symbols"] = fileStats[n.ID]
		}
	}

	// 3. Fetch Edges (v2 schema: source_id, target_id, target_fqn, relation)
	// source_id and target_id are FKs to nodes.id; target_fqn is always populated
	// (target_id may be NULL for external/unresolved symbols).
	edgeRows, err := store.q(ctx).QueryContext(ctx, `
		SELECT e.source_id, e.target_id, e.target_fqn, e.relation
		FROM edges e
	`)
	if err != nil {
		return nil, nil, err
	}
	defer edgeRows.Close()

	var uses []symbolUse
	linked := make(map[GraphLink]bool)

	for edgeRows.Next() {
		var sourceID int64
		var targetIDPtr *int64
		var targetFQN, relation string
		if err := edgeRows.Scan(&sourceID, &targetIDPtr, &targetFQN, &relation); err != nil {
			return nil, nil, err
		}
		sourceGlobalID, ok := nodeIdToGlobalId[sourceID]
		if !ok {
			// Source node was skipped (testdata/vendor) or not yet indexed
			continue
		}

		// Prefer target_id lookup (internal node); fall back to target_fqn as label
		var targetGlobalID string
		if targetIDPtr != nil {
			if gid, ok := nodeIdToGlobalId[*targetIDPtr]; ok {
				targetGlobalID = gid
			}
		}
		if targetGlobalID == "" {
			// External symbol: use target_fqn as the graph node ID.
			// If the FQN happens to match an indexed node, use that.
			if gid, ok := fqnToGlobalId[targetFQN]; ok {
				targetGlobalID = gid
			} else {
				targetGlobalID = targetFQN
			}
		}

		uses = append(uses, symbolUse{nodeFile[sourceID], targetGlobalID, relation})
		link := GraphLink{
			Source:   sourceGlobalID,
			Target:   targetGlobalID,
			Relation: relation,
		}
		if linked[link] {
			continue // another body of the name has it too
		}
		linked[link] = true
		data.Links = append(data.Links, link)

		callsCount[sourceGlobalID]++
		calledByCount[targetGlobalID]++
	}

	if err := edgeRows.Err(); err != nil {
		return nil, nil, err
	}

	// Add counts to node metadata
	for i, n := range data.Nodes {
		if n.Group == "func" || n.Group == "method" {
			data.Nodes[i].Meta["calls_out"] = callsCount[n.ID]
			data.Nodes[i].Meta["calls_in"] = calledByCount[n.ID]
		}
	}

	// Build folder hierarchy (use path.Dir for consistent forward slashes)
	folders := make(map[string]bool)
	folderFilesCount := make(map[string]int) // direct children only
	for _, p := range fileIDtoPath {
		if hiddenFromGraph(p) {
			continue
		}
		// Count only direct parent folder
		directParent := path.Dir(p)
		if directParent != "." && directParent != "/" {
			folderFilesCount[directParent]++
		}
		// Build full hierarchy
		dir := path.Dir(p)
		for dir != "." && dir != "/" {
			folders[dir] = true
			dir = path.Dir(dir)
		}
	}

	for f := range folders {
		data.Nodes = append(data.Nodes, GraphNode{
			ID:    f,
			Group: "folder",
			Name:  path.Base(f),
			Meta: map[string]any{
				"path":  f,
				"files": folderFilesCount[f],
			},
		})
	}

	return data, uses, nil
}
