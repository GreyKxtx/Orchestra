package price

import (
	"os"
	"testing"
)

func open(t *testing.T) {
	t.Helper()
	os.Setenv("SHOP", "open")
	t.Cleanup(func() { os.Unsetenv("SHOP") })
}
