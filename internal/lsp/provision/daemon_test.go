package provision

import (
	"slices"
	"strings"
	"testing"
)

func TestWithoutSharedDaemon(t *testing.T) {
	for _, c := range []struct{ command, kept string }{
		{"gopls serve", "gopls serve"},
		{"gopls -remote=auto", "gopls"},
		{"gopls --remote=auto serve", "gopls serve"},
		{"gopls -remote auto -rpc.trace serve", "gopls -rpc.trace serve"},
		{"gopls --remote auto", "gopls"},
		{"gopls serve -remote=auto;mine -logfile x", "gopls serve -logfile x"},
		{"gopls -remote=auto -remote.listen.timeout=1m --remote.debug :0 -remote.logfile=l serve", "gopls serve"},
		// The last one counts.
		{"gopls -remote=host:1 -remote=auto", "gopls"},
		{"gopls -remote=auto -remote=host:1", "gopls -remote=auto -remote=host:1"},
		// A daemon that runs already.
		{"gopls -remote=localhost:37374", "gopls -remote=localhost:37374"},
		{"gopls -remote unix;/tmp/s serve", "gopls -remote unix;/tmp/s serve"},
		{"gopls -remote", "gopls -remote"},
		// Not that flag.
		{"gopls -remotely=auto auto", "gopls -remotely=auto auto"},
		{"gopls remote=auto", "gopls remote=auto"},
	} {
		command := strings.Fields(c.command)
		kept, left := WithoutSharedDaemon(command)
		if got := strings.Join(kept, " "); got != c.kept {
			t.Errorf("%s: kept %q, want %q", c.command, got, c.kept)
		}
		if len(kept)+len(left) != len(command) {
			t.Errorf("%s: %q was left out", c.command, left)
		}
		if !slices.Equal(command, strings.Fields(c.command)) {
			t.Errorf("%s: the command it was given has changed", c.command)
		}
	}
}
