//go:build !windows

package ownprocess

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"
)

// limitMemory ends this process once it has taken more than n bytes. A limit
// on addresses would not do: the race detector reserves far more than it uses.
func limitMemory(n uint64) error {
	go func() {
		for ; ; time.Sleep(10 * time.Millisecond) {
			var u syscall.Rusage
			if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
				return
			}
			taken := uint64(u.Maxrss)
			if runtime.GOOS != "darwin" {
				taken *= 1024
			}
			if taken > n {
				fmt.Fprintf(os.Stderr, "took %d bytes of memory, %d are allowed\n", taken, n)
				os.Exit(3)
			}
		}
	}()
	return nil
}
