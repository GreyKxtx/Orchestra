package trajectory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/orchestra/orchestra/internal/sessionfile"
)

// LastTurn is the turn a session's log says began last, and whether it ended.
// The id is "" when the log has no turn, or there is no log. It reads the log
// from its end, as far back as the last boundary.
func LastTurn(workspaceRoot, sessionID string) (turnID string, ended bool, err error) {
	if err := sessionfile.CheckID(sessionID); err != nil {
		return "", false, err
	}
	p := Path(workspaceRoot, sessionID)
	for _, generation := range []string{p, p + ".1"} {
		turnID, ended, err = lastTurnIn(generation)
		if turnID != "" || err != nil {
			return turnID, ended, err
		}
	}
	return "", false, nil
}

func lastTurnIn(path string) (turnID string, ended bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("trajectory: open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return "", false, fmt.Errorf("trajectory: stat %s: %w", path, err)
	}
	err = eachLineBack(f, st.Size(), func(line []byte) (more bool) {
		// Most lines are not a boundary, and some are a megabyte.
		if !bytes.Contains(line, []byte(TypeTurnStart)) && !bytes.Contains(line, []byte(TypeTurnEnd)) {
			return true
		}
		var ev Event
		if json.Unmarshal(line, &ev) != nil || (ev.Type != TypeTurnStart && ev.Type != TypeTurnEnd) {
			return true
		}
		var turn struct {
			ID string `json:"turn_id"`
		}
		_ = json.Unmarshal(ev.Data, &turn)
		turnID, ended = turn.ID, ev.Type == TypeTurnEnd
		return turnID == ""
	})
	if err != nil {
		return "", false, fmt.Errorf("trajectory: scan %s: %w", path, err)
	}
	return turnID, ended, nil
}
