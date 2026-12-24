package sessionfile

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/attachments"
)

// A browser screenshot belongs to the chats that name it: the one it was
// taken in (its rows, and its event log, where alone a subagent's shot is
// named) and the forks, which copy rows and never the log. It goes when the
// last of them does.

// chatShots is the shots one chat names, by base name. The value says that
// its own log names the shot: it was taken there.
func chatShots(workspaceRoot, id string) map[string]bool {
	shots := map[string]bool{}
	note := func(tools []UIToolAttachment, own bool) {
		for _, a := range tools {
			if name, ok := attachments.ShotName(a.Path); ok {
				shots[name] = shots[name] || own
			}
		}
	}
	if data, err := readSnapshot(workspaceRoot, id); err == nil {
		var snap Snapshot
		if json.Unmarshal(data, &snap) == nil {
			for _, m := range snap.UIMessages {
				for _, b := range m.ToolBlocks {
					note(b.Attachments, false)
				}
				for _, s := range m.Segments {
					for _, b := range s.Tools {
						note(b.Attachments, false)
					}
				}
			}
		}
	}
	log := filepath.Join(sessionsDir(workspaceRoot), id+".events.jsonl")
	for _, file := range []string{log + ".1", log} {
		// What a broken log still says is enough; the sweep takes the rest.
		_ = eachLine(file, func(line []byte) bool {
			if !bytes.Contains(line, []byte("shot-")) {
				return true
			}
			var event struct {
				Data struct {
					Attachments []UIToolAttachment `json:"attachments"`
				} `json:"data"`
			}
			if json.Unmarshal(line, &event) == nil {
				note(event.Data.Attachments, true)
			}
			return true
		})
	}
	return shots
}

// eachLine calls fn with each line of file, of any length, until it says stop.
func eachLine(file string, fn func([]byte) bool) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 && !fn(line) {
			return nil
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// removeUnnamedShots removes those of a deleted chat's shots that no chat
// left names. Call it once the chat's own files are gone.
func removeUnnamedShots(workspaceRoot string, shots map[string]bool) {
	if len(shots) == 0 {
		return
	}
	names := make([]string, 0, len(shots))
	for name := range shots {
		names = append(names, name)
	}
	// A shot taken in the deleted chat is in no other chat's log: a fork
	// that has it has it in its rows.
	kept := stillNamed(workspaceRoot, names, func(name string) bool { return !shots[name] })
	for _, name := range names {
		if !kept[name] {
			// Best effort: what stays is taken by the sweep a week on.
			_ = attachments.RemoveShot(workspaceRoot, name)
		}
	}
}

// ShotsStillNamed is those of names that a stored chat still names, and all
// of them when a chat cannot be read. It reads every snapshot, and then, for
// the names no snapshot has, the event logs written since the shot was taken.
func ShotsStillNamed(workspaceRoot string, names []string) map[string]bool {
	return stillNamed(workspaceRoot, names, func(string) bool { return true })
}

// logSlack allows for a file system's coarse clock between a shot and the log
// line that names it.
const logSlack = time.Hour

// stillNamed looks for names in the stored chats: in every snapshot, and in
// the logs for those inLogs asks for. It looks for the name alone in the raw
// bytes — a false find only keeps a file — and takes no session's lock.
func stillNamed(workspaceRoot string, names []string, inLogs func(string) bool) map[string]bool {
	found := map[string]bool{}
	all := func() map[string]bool {
		for _, name := range names {
			found[name] = true
		}
		return found
	}
	dir := sessionsDir(workspaceRoot)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return found
	}
	if err != nil {
		return all()
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || CheckID(id) != nil {
			continue // no chat: nothing loads it
		}
		// As a load does: a chat being saved this moment is read again.
		data, err := readSnapshot(workspaceRoot, id)
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since it was listed
		}
		if err != nil || !json.Valid(data) {
			return all()
		}
		for _, name := range names {
			if bytes.Contains(data, []byte(name)) {
				found[name] = true
			}
		}
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".events.jsonl") && !strings.HasSuffix(e.Name(), ".events.jsonl.1") {
			continue
		}
		var written time.Time
		if info, err := e.Info(); err == nil {
			written = info.ModTime()
		}
		var wanted []string
		for _, name := range names {
			if !found[name] && inLogs(name) && (written.IsZero() || !written.Before(shotTaken(name).Add(-logSlack))) {
				wanted = append(wanted, name)
			}
		}
		if len(wanted) == 0 {
			continue
		}
		left := len(wanted)
		err := eachLine(filepath.Join(dir, e.Name()), func(line []byte) bool {
			for _, name := range wanted {
				if !found[name] && bytes.Contains(line, []byte(name)) {
					found[name] = true
					left--
				}
			}
			return left > 0
		})
		if err != nil && !os.IsNotExist(err) {
			return all()
		}
	}
	return found
}

// shotTaken is when a shot was taken, from its name.
func shotTaken(name string) time.Time {
	ms, _, _ := strings.Cut(strings.TrimPrefix(name, "shot-"), "-")
	n, err := strconv.ParseInt(ms, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(n)
}
