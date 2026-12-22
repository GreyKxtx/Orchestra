package config

import "testing"

// A workspace trusted by an earlier version stays trusted: the fingerprint of
// settings that were dangerous then has not changed, so upgrading does not
// ask about every project again.
func TestTrustHashOfAnAlreadyTrustedSliceIsStable(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, hostileProject)
	st, err := WorkspaceTrustStatus(path)
	if err != nil {
		t.Fatal(err)
	}
	const recorded = "ece61acae5813bb4165071568cce02c55244aa7357a8837ebee842d093bd7029"
	if st.Hash != recorded {
		t.Fatalf("hash = %s, want the one recorded before: %s", st.Hash, recorded)
	}
}
