package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/sessionfile"
)

// The first chat a core opens is also when it clears out old ones: idle chats
// leave memory, and those no core holds are pruned. Opening a chat past the age
// limit went through both and deleted the chat being opened.
func TestSessionStart_AnOldChatSurvivesBeingOpened(t *testing.T) {
	c := newChatCore(t, &scriptedLLM{}, func(cfg *config.ProjectConfig) { cfg.Retention.SessionMaxAgeDays = 30 })
	for _, id := range []string{"opened", "forgotten"} {
		saveOldChat(t, c.workspaceRoot, id, time.Now().AddDate(0, 0, -40))
	}
	if _, err := c.SessionStart(SessionStartParams{SessionID: "opened"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionfile.Load(c.workspaceRoot, "opened"); err != nil {
		t.Errorf("the chat that was opened is gone: %v", err)
	}
	if _, err := sessionfile.Load(c.workspaceRoot, "forgotten"); !os.IsNotExist(err) {
		t.Errorf("the other old chat is still there (%v): nothing was pruned", err)
	}
	if _, err := c.sessions.Get("opened"); err != nil {
		t.Errorf("the chat that was opened is not in memory: %v", err)
	}
}

func saveOldChat(t *testing.T, root, id string, at time.Time) {
	t.Helper()
	snap := &sessionfile.Snapshot{Version: sessionfile.Version, ID: id, CreatedAt: at, UpdatedAt: at,
		UIMessages: []sessionfile.UIMessage{{Role: "user", Text: "hi"}, {Role: "assistant", Text: "hello"}}}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".orchestra", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
