package verify

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRunAcceptance_ExitAndOutput(t *testing.T) {
	at := Place{Root: t.TempDir()}
	for _, tc := range []struct {
		name  string
		check Acceptance
		ok    bool
		says  []string
	}{
		{"exit 0 as expected", Acceptance{Cmd: "echo orchestra", ExpectStdout: "orchestra"}, true, nil},
		{"another exit code", Acceptance{Cmd: "exit 3"}, false, []string{"exit 3", "want 0"}},
		{"the code that is expected", Acceptance{Cmd: "exit 3", ExpectExit: 3}, true, nil},
		{"0 where 3 is expected", Acceptance{Cmd: "exit 0", ExpectExit: 3}, false, []string{"exit 0", "want 3"}},
		{"another output", Acceptance{Cmd: "echo other", ExpectStdout: "orchestra"}, false, []string{`"orchestra"`, "got: other"}},
	} {
		got := RunAcceptance(t.Context(), at, tc.check)
		if got.Name != NameAcceptance || got.Path != tc.check.Cmd || got.Skip || got.OK != tc.ok {
			t.Errorf("%s: %+v, want ok=%v", tc.name, got, tc.ok)
		}
		if tc.ok && got.Detail != "" {
			t.Errorf("%s: a check that passed explains itself: %q", tc.name, got.Detail)
		}
		for _, part := range tc.says {
			if !strings.Contains(got.Detail, part) {
				t.Errorf("%s: detail %q does not say %q", tc.name, got.Detail, part)
			}
		}
	}

	if got := RunAcceptance(t.Context(), at, Acceptance{Cmd: "  "}); !got.Skip || !got.OK || got.Detail != "empty cmd" {
		t.Errorf("a check without a command is skipped: %+v", got)
	}
	gone := Place{Root: at.Root + "/gone"}
	if got := RunAcceptance(t.Context(), gone, Acceptance{Cmd: "echo x"}); got.OK || got.Skip || got.Detail == "" {
		t.Errorf("a check that could not start has not passed: %+v", got)
	}
}

func TestAcceptance_ACommandAloneIsACheck(t *testing.T) {
	var got []Acceptance
	raw := `["go build ./...", {"cmd":"go vet ./...","expect_exit":1,"expect_stdout":"x"}]`
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Acceptance{Cmd: "go build ./..."}) || got[1] != (Acceptance{Cmd: "go vet ./...", ExpectExit: 1, ExpectStdout: "x"}) {
		t.Errorf("checks = %+v", got)
	}
}
