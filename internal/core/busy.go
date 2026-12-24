package core

// Busy reports whether a turn or a compaction is at work on any chat this core
// holds. A turn that waits for the person is at work too.
func (c *Core) Busy() bool {
	for _, id := range c.sessions.IDs() {
		sess, err := c.sessions.Get(id)
		if err != nil {
			continue
		}
		sess.Lock()
		working := sess.IsWorking()
		sess.Unlock()
		if working {
			return true
		}
	}
	return false
}
