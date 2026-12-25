package ledger

import "testing"

func TestParseAmount(t *testing.T) {
	for in, want := range map[string]Amount{
		"12": 1200, "12.5": 1250, "-3.40": -340, "0.07": 7, "1 250.00": 125000, " 5 ": 500,
	} {
		if got, err := ParseAmount(in); err != nil || got != want {
			t.Errorf("%q: %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".5", "1.234", "1,50", "abc", "--1", "99999999999999999999"} {
		if got, err := ParseAmount(in); err == nil {
			t.Errorf("%q: %d", in, got)
		}
	}
}

func TestAmountString(t *testing.T) {
	for in, want := range map[Amount]string{0: "0.00", 7: "0.07", -340: "-3.40", 125000: "1250.00"} {
		if got := in.String(); got != want {
			t.Errorf("%d: %q, want %q", int64(in), got, want)
		}
	}
}
