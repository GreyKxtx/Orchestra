package toolspec

// ForeignError is a tool's failure told in a third party's words: what an MCP
// server or a page answered instead of a result. The agent marks it as it marks
// that tool's results; a refusal of our own is no such error.
type ForeignError struct{ Err error }

func (e *ForeignError) Error() string { return e.Err.Error() }

func (e *ForeignError) Unwrap() error { return e.Err }
