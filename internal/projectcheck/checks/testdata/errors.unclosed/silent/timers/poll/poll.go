package poll

import "time"

// Poll asks until it is told to stop.
func Poll(ask func(), stop chan struct{}) {
	ticker := time.NewTicker(time.Second)
	for {
		select {
		case <-ticker.C:
			ask()
		case <-stop:
			return
		}
	}
}
