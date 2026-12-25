package core

// Busy reports whether ending a client's connection now would end work: a turn
// or a compaction on any chat this core holds (a turn that waits for the person
// is at work too), or a long call that belongs to none.
//
// Counted beside the chats: session.message (its chat is marked as working only
// after the prompt hooks), agent.run, workflow.run, skill.invoke, tool.call (a
// command or a push can take minutes), index.rebuild, index.embed, the changes
// to the MCP servers and workspace.trust (they start servers), and a sign-in to
// one that waits for the person. session.compact is the chats'. Not counted, as
// ending them loses only an answer that can be asked for again: the reads
// (lists, the graph, the outline, project.check, models, credits, MCP prompts,
// mcp.test) and the settings, which are written in one step.
func (c *Core) Busy() bool {
	if c.longCalls.Load() > 0 {
		return true
	}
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

// working counts a long call until done is called.
func (c *Core) working() (done func()) {
	c.longCalls.Add(1)
	return func() { c.longCalls.Add(-1) }
}
