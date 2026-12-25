package climate

import (
	"slices"
	"sort"
	"sync"
	"time"
)

// Keep is how long readings are kept.
const Keep = 48 * time.Hour

// History holds the readings of the last days in memory.
type History struct {
	mu       sync.RWMutex
	readings map[string][]Reading // by sensor, in order of time
	watchers map[chan Reading]struct{}
}

// NewHistory gives an empty history.
func NewHistory() *History {
	return &History{readings: map[string][]Reading{}, watchers: map[chan Reading]struct{}{}}
}

// Add keeps a reading and tells the watchers.
func (h *History) Add(r Reading) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.readings[r.Sensor]
	i := sort.Search(len(list), func(i int) bool { return list[i].At.After(r.At) })
	list = slices.Insert(list, i, r)
	old := sort.Search(len(list), func(i int) bool { return list[i].At.After(r.At.Add(-Keep)) })
	h.readings[r.Sensor] = list[old:]
	for w := range h.watchers {
		select {
		case w <- r:
		default: // it is slow and will ask for everything again
		}
	}
}

// Last gives the newest reading of every sensor, by name.
func (h *History) Last() []Reading {
	h.mu.RLock()
	defer h.mu.RUnlock()
	last := make([]Reading, 0, len(h.readings))
	for _, list := range h.readings {
		last = append(last, list[len(list)-1])
	}
	sort.Slice(last, func(i, j int) bool { return last[i].Sensor < last[j].Sensor })
	return last
}

// Since gives the readings of a sensor from a time on.
func (h *History) Since(sensor string, from time.Time) []Reading {
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := h.readings[sensor]
	i := sort.Search(len(list), func(i int) bool { return !list[i].At.Before(from) })
	return slices.Clone(list[i:])
}

// Watch gives every new reading until stop is called.
func (h *History) Watch() (readings <-chan Reading, stop func()) {
	w := make(chan Reading, 16)
	h.mu.Lock()
	h.watchers[w] = struct{}{}
	h.mu.Unlock()
	return w, func() {
		h.mu.Lock()
		delete(h.watchers, w)
		h.mu.Unlock()
	}
}
