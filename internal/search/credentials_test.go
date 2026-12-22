package search

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// What grep prints is in the model's next prompt. The search reads no file
// the tools refuse to read: this project's credentials, in any directory and
// under any spelling, and what a link leads to outside the project.

func secretProject(t *testing.T) (root string) {
	t.Helper()
	root = t.TempDir()
	for name, body := range map[string]string{
		"main.go":              "package main // NEEDLE\n",
		".orchestra.yml":       "note: NEEDLE\n",
		".orchestra.env":       "OPENAI_API_KEY=NEEDLE-1\n",
		".orchestra.local.yml": "llm: {api_key: NEEDLE-2}\n",
		"app/.orchestra.env":   "KEY=NEEDLE-3\n",
		"app2/.Orchestra.ENV":  "KEY=NEEDLE-4\n",
		"app/orchestra.env.md": "NEEDLE in the docs\n",
		".ignore":              "!.orchestra.env\n!.orchestra.local.yml\n!.orchestra.yml\n",
		"app/.ignore":          "!.orchestra.env\n",
		"app2/.ignore":         "!.Orchestra.ENV\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func foundFiles(t *testing.T, root string, ms []Match) string {
	t.Helper()
	var names []string
	for _, m := range ms {
		rel, err := filepath.Rel(root, m.FilePath)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, filepath.ToSlash(rel))
	}
	return strings.Join(names, "\n")
}

func checkFound(t *testing.T, root string, ms []Match) {
	t.Helper()
	got := foundFiles(t, root, ms)
	for _, want := range []string{"main.go", ".orchestra.yml", "app/orchestra.env.md"} {
		if !strings.Contains("\n"+got+"\n", "\n"+want+"\n") {
			t.Errorf("%s was not searched:\n%s", want, got)
		}
	}
	for _, m := range ms {
		if strings.Contains(m.LineText, "NEEDLE-") {
			t.Errorf("the search printed %s: %s", m.FilePath, m.LineText)
		}
	}
}

func TestSearchInProject_SkipsTheCredentialFiles(t *testing.T) {
	root := secretProject(t)
	ms, err := SearchInProject(root, "NEEDLE", nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	checkFound(t, root, ms)
}

// ripgrep leaves hidden files out by itself, until an .ignore file the
// project ships, or the user's own ripgrep config, says otherwise.
func TestSearchWithRipgrep_SkipsTheCredentialFiles(t *testing.T) {
	if !HasRipgrep() {
		t.Skip("ripgrep not installed")
	}
	root := secretProject(t)
	ms, err := SearchWithRipgrepContext(context.Background(), root, "NEEDLE", nil, DefaultOptions(), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkFound(t, root, ms)
}

func TestRipgrepArgs_LeaveTheCredentialFilesOut(t *testing.T) {
	args := strings.Join(ripgrepArgs("/p", "q", []string{"dist"}, DefaultOptions(), nil), "\n")
	for _, want := range []string{"--iglob=!.orchestra.env", "--iglob=!.orchestra.local.yml", "--no-follow", "--glob=!dist"} {
		if !strings.Contains(args, want) {
			t.Errorf("%s is missing:\n%s", want, args)
		}
	}
	if !strings.HasSuffix(args, "--\nq\n/p") {
		t.Errorf("the pattern must stay behind --:\n%s", args)
	}
}

func TestParseRipgrepJSON_DropsACredentialFile(t *testing.T) {
	line := `{"type":"match","data":{"path":{"text":"app/.ORCHESTRA.env"},"lines":{"text":"KEY=1\n"},"line_number":1}}`
	if ms := parseRipgrepJSON(t.TempDir(), []byte(line), 0); len(ms) != 0 {
		t.Errorf("got %+v", ms)
	}
}

func TestSearchInProject_DoesNotFollowALink(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(outside, []byte("NEEDLE outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := secretProject(t)
	for link, target := range map[string]string{
		"notes.txt": outside,
		"env.txt":   filepath.Join(root, ".orchestra.env"),
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlinks need a privilege here: %v", err)
			}
			t.Fatal(err)
		}
	}
	ms, err := SearchInProject(root, "NEEDLE", nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got := foundFiles(t, root, ms); strings.Contains(got, "notes.txt") || strings.Contains(got, "env.txt") {
		t.Errorf("the search followed a link:\n%s", got)
	}
}
