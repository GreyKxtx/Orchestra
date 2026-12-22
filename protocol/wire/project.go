package wire

// project.check, project.accept. The report itself is
// internal/projectcheck.Report, documented in docs/PROTOCOL.md.

// ProjectCheckParams asks for the project's state. Last returns the report of
// the last check without checking again.
type ProjectCheckParams struct {
	Last bool `json:"last,omitempty"`
}

// ProjectAcceptParams marks a finding of the last check as meant: it is shown
// apart, with the reason, and counts for nothing.
type ProjectAcceptParams struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}

type ProjectAcceptResult struct {
	Accepted bool `json:"accepted"`
}
