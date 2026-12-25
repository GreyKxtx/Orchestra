package ckg

import (
	"cmp"
	"context"
	"path"
	"slices"
)

// FolderLink is one folder importing from another, by the folders' paths under
// the root; "." is the root itself. Weight is how many pairs of a file and
// what it imports there the link stands for.
type FolderLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Weight int    `json:"weight"`
}

// FolderLinks are the imports between the project's folders. Adding up the
// file links of the graph does not give them: a Go import names a package, so
// one that calls nothing joins no two files. Languages whose imports are not
// read (LinksImports) have no links.
func (o *Orchestrator) FolderLinks(ctx context.Context) ([]FolderLink, error) {
	defer o.store.readLock(ctx)()
	return o.folderLinks(ctx)
}

// ProjectMap is what the graph says of a project at one moment.
type ProjectMap struct {
	Graph   *GraphData // at file level
	Folders []FolderLink
	// indexed is false before the project's first pass: the graph has no files
	// and this process has not been over the tree.
	indexed bool
}

// FileMap is the file-level graph with the links between its folders, both of
// one moment of the graph.
func (o *Orchestrator) FileMap(ctx context.Context) (*ProjectMap, error) {
	defer o.store.readLock(ctx)()
	g, err := buildFileGraph(ctx, o.store)
	if err != nil {
		return nil, err
	}
	links, err := o.folderLinks(ctx)
	if err != nil {
		return nil, err
	}
	m := &ProjectMap{Graph: g, Folders: links, indexed: o.store.LastRefresh() != (RefreshStats{})}
	if !m.indexed {
		if err := o.store.q(ctx).QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM files)").Scan(&m.indexed); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// folderLinks is FolderLinks under the caller's read lock.
func (o *Orchestrator) folderLinks(ctx context.Context) ([]FolderLink, error) {
	imports, err := o.importLinks(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[[2]string]bool{} // a file and what it imports, once
	weights := map[[2]string]int{}
	for _, l := range imports {
		pair := [2]string{l.File, l.Target}
		if l.State != ImportLinked || seen[pair] || hiddenFromGraph(l.File) || hiddenFromGraph(l.Target) {
			continue
		}
		seen[pair] = true
		from, to := path.Dir(l.File), l.Target
		if l.Language != "go" { // a Go import already names a folder
			to = path.Dir(l.Target)
		}
		if from != to {
			weights[[2]string{from, to}]++
		}
	}
	out := make([]FolderLink, 0, len(weights))
	for p, w := range weights {
		out = append(out, FolderLink{Source: p[0], Target: p[1], Weight: w})
	}
	slices.SortFunc(out, func(a, b FolderLink) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Target, b.Target))
	})
	return out, nil
}
