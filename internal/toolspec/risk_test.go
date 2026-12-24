package toolspec

import "testing"

// An access level asks about a call by its tool's Risk, so a tool that has not
// said what it does may not pass for a harmless one.
func TestEveryToolStatesItsRisk(t *testing.T) {
	for _, s := range All() {
		switch {
		case s.Risk == RiskUnstated:
			t.Errorf("%s does not state its Risk", s.Name)
		case s.Risk == RiskNone && (s.Group == GroupExec || s.Group == GroupWeb || s.Group == GroupBrowser || s.Untrusted || s.ActsForUser) &&
			s.Name != "bash.output" && s.Name != "bash.kill": // a command already allowed
			t.Errorf("%s runs a program or uses the network, and says RiskNone", s.Name)
		case (s.Risk == RiskOwnConsent) != (s.Group == GroupBrowser):
			t.Errorf("%s: only the browser's tools have a consent of their own", s.Name)
		}
	}
}
