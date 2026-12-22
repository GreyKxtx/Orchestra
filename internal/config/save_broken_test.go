package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A config a person is in the middle of editing does not load, and a save made
// meanwhile put the marshalled struct over it: their text was gone.
func TestSave_LeavesAFileThatDoesNotParseAlone(t *testing.T) {
	// For a syntax error the YAML parser names the line before the one it
	// stopped at.
	for name, tc := range map[string]struct{ text, line string }{
		"bad indent":     {"project_root: .\nllm:\n  model: m\n bad: [\n", "line 3"},
		"wrong type":     {"project_root: .\nexclude_dirs:\n  a: b\n", "line 3"},
		"not a mapping":  {"# mine\n- one\n- two\n", "line 2"},
		"merge conflict": {"project_root: .\n<<<<<<< HEAD\nllm: {}\n", "line 2"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".orchestra.yml")
			if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			err := Save(path, DefaultConfig(dir))
			got, rerr := os.ReadFile(path)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if string(got) != tc.text {
				t.Errorf("the file was overwritten:\n%s", got)
			}
			if err == nil {
				t.Fatal("the save was reported as done")
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tc.line) {
				t.Errorf("the error does not name the file and %s: %v", tc.line, err)
			}
		})
	}
}

func TestSave_FillsAFileWithNothingInIt(t *testing.T) {
	for name, text := range map[string]string{"empty": "", "comments alone": "# later\n", "null": "---\n"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".orchestra.yml")
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Save(path, DefaultConfig(dir)); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A save that is refused moves no key either: the file it was to go with does
// not name its place.
func TestSaveKeysOut_RefusedLeavesTheKeyFileAlone(t *testing.T) {
	path := writeMinimalConfig(t, "project_root: .\nllm: [\n")
	cfg := DefaultConfig(filepath.Dir(path))
	cfg.LLM.APIKey = "sk-new-key"
	if err := SaveKeysOut(path, cfg); err == nil {
		t.Fatal("the save was reported as done")
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(path), EnvFileName)); !os.IsNotExist(err) {
		t.Errorf("%s was written: %q %v", EnvFileName, data, err)
	}
}
