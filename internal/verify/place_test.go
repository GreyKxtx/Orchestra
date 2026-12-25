package verify

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/tools/exec"
)

// TestPlaceHelper is the command the test below runs: the test binary saying
// what it finds in its environment.
func TestPlaceHelper(t *testing.T) {
	if os.Getenv("ORCHESTRA_PLACE_HELPER") == "" {
		return
	}
	fmt.Printf("named=[%s] secret=[%s]\n", os.Getenv("PLACE_NAMED"), os.Getenv("PLACE_API_KEY"))
}

func TestPlace_RunKeepsTheEnvironment(t *testing.T) {
	t.Setenv("ORCHESTRA_PLACE_HELPER", "1")
	t.Setenv("PLACE_API_KEY", "kept-back")
	req := exec.RunRequest{Command: os.Args[0], Args: []string{"-test.run=TestPlaceHelper$"}}
	run := func(at Place, req exec.RunRequest) string {
		t.Helper()
		resp, err := at.Run(t.Context(), time.Minute, 32*1024, req)
		if err != nil {
			t.Fatal(err)
		}
		return resp.Stdout
	}

	named := Place{Root: t.TempDir(), Env: append(os.Environ(), "PLACE_NAMED=seen", "PLACE_API_KEY=let-through")}
	if got := run(named, req); !strings.Contains(got, "named=[seen] secret=[let-through]") {
		t.Errorf("the command does not see the environment of the place: %s", got)
	}
	bare := Place{Root: t.TempDir()}
	if got := run(bare, req); !strings.Contains(got, "named=[] secret=[]") {
		t.Errorf("a place without an environment lets a secret through: %s", got)
	}
	// The environment is the place's to give, not the request's.
	req.Env = named.Env
	if got := run(bare, req); !strings.Contains(got, "named=[] secret=[]") {
		t.Errorf("the request brought an environment of its own: %s", got)
	}
}

func TestPlace_RunCutsTheOutput(t *testing.T) {
	resp, err := Place{Root: t.TempDir()}.Run(t.Context(), time.Minute, 4, exec.RunRequest{Command: "echo orchestra"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Stdout != "orch" || !resp.Truncated {
		t.Errorf("response = %+v, want 4 bytes and the word that it was cut", resp)
	}
}
