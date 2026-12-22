package ckg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An answer from a turn's staged files and a refresh with something to write
// both end, whichever of the store's reads the answer needs. The overlay held
// the store's connection and its reads asked for the graph's lock; the refresh
// held the lock and asked for the connection.
func TestOverlayContext_ReadsEndWhileARefreshWaitsToWrite(t *testing.T) {
	reads := map[string]func(context.Context, *Store, string) error{
		"explore": func(ctx context.Context, s *Store, root string) error {
			_, err := NewProvider(s, root).ExploreSymbol(ctx, "Staged")
			return err
		},
		"breadth first": func(ctx context.Context, s *Store, _ string) error {
			_, err := s.TraverseBFS(ctx, "example.com/app.Staged", DirectionBoth, TraversalOptions{})
			return err
		},
		"depth first": func(ctx context.Context, s *Store, _ string) error {
			_, err := s.TraverseDFS(ctx, "example.com/app.Staged", DirectionBoth, TraversalOptions{})
			return err
		},
		"path": func(ctx context.Context, s *Store, _ string) error {
			p, err := s.FindPath(ctx, "example.com/app.Staged", "example.com/app.Alpha", 0)
			if err == nil && p == nil {
				err = errors.New("no path from Staged to Alpha")
			}
			return err
		},
		"stats": func(ctx context.Context, s *Store, _ string) error {
			_, err := s.IndexStats(ctx, "")
			return err
		},
		"relevant nodes": func(ctx context.Context, s *Store, _ string) error {
			n, err := s.FindRelevantNodes(ctx, "staged", 0)
			if err == nil && len(n) == 0 {
				err = errors.New("Staged is not among the relevant nodes")
			}
			return err
		},
		"stamps": func(ctx context.Context, s *Store, _ string) error {
			_, err := s.FileStamps(ctx)
			return err
		},
		"outline": func(ctx context.Context, s *Store, _ string) error {
			_, err := BuildFileOutline(ctx, s, "a.go")
			return err
		},
	}
	store, _, root := stagedTree(t)
	round := 0
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			round++
			onDisk := fmt.Sprintf("OnDisk%d", round)
			if err := os.WriteFile(filepath.Join(root, "c.go"), []byte("package app\n\nfunc "+onDisk+"() {}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			var octx context.Context
			var release func()
			held := make(chan struct{})
			refreshing := NewOrchestrator(store, root)
			refreshing.afterScan = func() {
				defer close(held)
				octx, release = overlayOf(t, NewOrchestrator(store, root),
					StagedFile{Path: "a.go", Content: []byte("package app\n\nfunc Alpha() {}\n\nfunc Staged() { Alpha() }\n")})
			}
			refreshed := make(chan error, 1)
			go func() { refreshed <- refreshing.UpdateGraph(ctx) }()
			<-held
			time.Sleep(100 * time.Millisecond) // the refresh goes on to its writes

			answered := make(chan error, 1)
			go func() { answered <- read(octx, store, root) }()
			select {
			case err := <-answered:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("the read and the refresh wait for each other")
				cancel() // the refresh gives up, and the read with it goes on
				<-answered
			}
			release()
			if err := <-refreshed; err != nil && ctx.Err() == nil {
				t.Error(err)
			}
			if n, err := store.getNodeByFQN(context.Background(), "example.com/app."+onDisk); ctx.Err() == nil && (err != nil || n == nil) {
				t.Errorf("the refresh did not write the file that changed: %+v %v", n, err)
			}
		})
	}
}

// An overlay given up twice does not take the lock from somebody else.
func TestOverlayContext_ReleaseTwice(t *testing.T) {
	store, orch, _ := stagedTree(t)
	_, release := overlayOf(t, orch, StagedFile{Path: "a.go", Content: []byte("package app\n")})
	release()
	release()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, release, err := orch.OverlayContext(context.Background(), []StagedFile{{Path: "a.go"}}, nil); err != nil {
		t.Errorf("a closed store: %v", err)
	} else {
		release()
	}
}
