package climate

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// Journal writes readings to a file, one JSON object a line, so that they are
// still there after a restart.
type Journal struct {
	mu   sync.Mutex
	file *os.File
}

// OpenJournal reads the readings that are newer than from, writes the file anew
// with only them and leaves it open for more.
func OpenJournal(name string, from time.Time) (*Journal, []Reading, error) {
	kept, err := readJournal(name, from)
	if err != nil {
		return nil, nil, err
	}
	fresh := name + ".new"
	file, err := os.Create(fresh)
	if err != nil {
		return nil, nil, err
	}
	j := &Journal{file: file}
	for _, r := range kept {
		if err := j.Write(r); err != nil {
			file.Close()
			return nil, nil, err
		}
	}
	if err := file.Close(); err != nil {
		return nil, nil, err
	}
	if err := os.Rename(fresh, name); err != nil {
		return nil, nil, err
	}
	j.file, err = os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0o644)
	return j, kept, err
}

func readJournal(name string, from time.Time) ([]Reading, error) {
	file, err := os.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var kept []Reading
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		var r Reading
		// The last line may be cut when the power went off.
		if json.Unmarshal(lines.Bytes(), &r) == nil && r.At.After(from) {
			kept = append(kept, r)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return kept, nil
}

// Write adds one reading.
func (j *Journal) Write(r Reading) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	_, err = j.file.Write(append(line, '\n'))
	return err
}

// Close closes the file.
func (j *Journal) Close() error { return j.file.Close() }
