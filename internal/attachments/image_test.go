package attachments

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func pictureOf(size int) []byte {
	data := make([]byte, size)
	copy(data, "\x89PNG\r\n\x1a\n")
	return data
}

// What a shot is named by can be opened: the limit of saving is the limit of
// reading.
func TestSaveShot_KeepsOnlyWhatReadImageOpens(t *testing.T) {
	root := t.TempDir()
	rel, _, err := SaveShot(root, pictureOf(MaxReadBytes))
	if err != nil {
		t.Fatal(err)
	}
	if data, _, err := ReadImage(root, rel); err != nil || len(data) != MaxReadBytes {
		t.Fatalf("at the limit: %d bytes, %v", len(data), err)
	}
	rel, _, err = SaveShot(root, pictureOf(MaxReadBytes+1))
	if !errors.Is(err, ErrTooLarge) || rel != "" {
		t.Errorf("over the limit: %q, %v", rel, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(Dir))); len(entries) != 1 {
		t.Errorf("%d files", len(entries))
	}
}
