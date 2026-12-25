// Package backlog keeps a project's own list of work: one Markdown file per
// entry, read and edited by the person in the window and by the agent through
// its tool.
//
// The word for an entry is "backlog task". internal/tasks and task_* are the
// helpers a turn starts, todowrite is what one turn has left to do; none of
// them is this.
//
// A file belongs to whoever wrote it. It is never put together again from what
// was read: an edit finds its lines and changes those, and every other byte
// stays. What changes by itself — that a chat works on the task, which chat,
// which commit — is not written into it.
//
// The text of a task is data. It may have come with somebody's commit, and it
// grants nothing.
package backlog
