// Package gotool knows what the installed go understands.
package gotool

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// NoStamp are the flags that keep go from stamping what it builds, for which it
// would ask git about the repository. A go before 1.18 stamps nothing and
// refuses the flag, so it gets none.
//
// The installed version decides: a go.mod can only have it run a newer one.
func NoStamp() []string {
	if v := installed(); v != "" && !stamps(v) {
		return nil
	}
	return []string{"-buildvcs=false"}
}

// installed is what `go version` says, asked once; "" when there is no go.
var installed = sync.OnceValue(func() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "version")
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "GO111MODULE=off", "GOTOOLCHAIN=local")
	out, _ := cmd.Output()
	return string(out)
})

var release = regexp.MustCompile(`\bgo1\.(\d+)`)

// stamps reports whether the go that calls itself version stamps programs. One
// between releases names no number and is new enough.
func stamps(version string) bool {
	m := release.FindStringSubmatch(version)
	if m == nil {
		return true
	}
	minor, err := strconv.Atoi(m[1])
	return err != nil || minor >= 18
}
