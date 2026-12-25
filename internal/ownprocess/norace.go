//go:build !race

package ownprocess

// Race says that the race detector is on: it takes many times the memory and
// the time of what it watches.
const Race = false
