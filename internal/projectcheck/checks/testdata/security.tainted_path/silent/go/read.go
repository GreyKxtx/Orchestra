package files

import (
	"errors"
	"os"
	"path/filepath"
)

func read(name string) ([]byte, error) {
	if !filepath.IsLocal(name) {
		return nil, errors.New("outside")
	}
	return os.ReadFile(name)
}
