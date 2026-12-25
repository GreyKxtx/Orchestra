package price

import (
	"os"
	"runtime"
	"testing"
)

func TestAll(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a minute")
	}
	if got := Total(1000000, 50); got != 50000000 {
		t.Errorf("Total(1000000, 50) = %d", got)
	}
}

func TestPrinter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no lp")
	}
	if err := Print(3); err != nil {
		t.Error(err)
	}
}

func TestBank(t *testing.T) {
	if url := os.Getenv("BANK_URL"); url != "" {
		if err := Pay(url, 3); err != nil {
			t.Error(err)
		}
		return
	}
	t.Skip("BANK_URL is not set")
}
