package count

import (
	"bufio"
	"os"
	"sync"
)

// Lines counts the lines of a file and leaves it open.
func Lines(name string) (int, error) {
	file, err := os.Open(name)
	if err != nil {
		return 0, err
	}
	n := 0
	for lines := bufio.NewScanner(file); lines.Scan(); {
		n++
	}
	return n, nil
}

type counter struct {
	mu sync.Mutex
	n  int
}

func (c *counter) add() {
	c.mu.Lock()
	c.n++
}
