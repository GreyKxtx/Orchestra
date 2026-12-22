package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/execshell"
)

// npx is a script that starts node, which starts the browser. A server that
// does not answer is given up whole, not by its first process.
func TestClient_AServerGivenUpIsEndedWithWhatItStarted(t *testing.T) {
	sh := execshell.Default()
	if sh.Kind == execshell.KindCmd {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	size := func() int64 {
		st, err := os.Stat(filepath.Join(dir, "beat"))
		if err != nil {
			return 0
		}
		return st.Size()
	}
	c := New(Config{
		WorkDir:     dir,
		CmdOverride: append([]string{sh.Path}, sh.Args(`(for i in $(seq 600); do echo x >> beat; sleep 0.1; done); echo end`)...),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	failed := make(chan error, 1)
	go func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		failed <- c.ensureStarted(ctx)
	}()
	select {
	case err := <-failed:
		if err == nil {
			t.Fatal("a server that never answered was taken for ready")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("still waiting for a server that does not answer")
	}
	if size() == 0 {
		t.Fatal("what the server starts never ran")
	}
	for end := time.Now().Add(6 * time.Second); ; {
		before := size()
		time.Sleep(700 * time.Millisecond)
		if size() == before {
			return
		}
		if time.Now().After(end) {
			t.Fatal("what the server started outlived it")
		}
	}
}
