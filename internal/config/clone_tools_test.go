package config

import (
	"reflect"
	"testing"
)

// The tools' runner and the turns hold these lists of a published config.
func TestClone_CopiesTheToolsLists(t *testing.T) {
	config := func() *ProjectConfig {
		c := DefaultConfig(t.TempDir())
		c.ProjectRoot = "."
		c.LSP.Servers = []LSPServerConfig{{
			Language: "zz", Extensions: []string{".zz"}, Command: []string{"zz-server", "--stdio"},
			Env: map[string]string{"A": "1"}, InitOptions: map[string]any{"b": 2},
		}}
		c.Exec.EnvPassthrough = []string{"SOME_TOKEN"}
		c.Architecture.Layers = []string{"a -> b"}
		return c
	}
	c := config()
	next := c.Clone()
	if !reflect.DeepEqual(next, c) {
		t.Fatalf("the clone differs:\n%+v\n%+v", next, c)
	}
	s := &next.LSP.Servers[0]
	s.Extensions[0], s.Command[0], s.Env["A"], s.InitOptions["b"] = ".yy", "other", "changed", 3
	s.Language = "yy"
	next.Exec.EnvPassthrough[0] = "OTHER"
	next.Architecture.Layers[0] = "b -> a"
	if want := config(); !reflect.DeepEqual(c, want) {
		t.Errorf("a change of the clone reached the original:\n%+v\n%+v", c, want)
	}

	// An empty list stays one: a difference would restart the servers.
	c.LSP.Servers, c.Exec.EnvPassthrough, c.Architecture.Layers = []LSPServerConfig{}, []string{}, []string{}
	if next := c.Clone(); !reflect.DeepEqual(next, c) {
		t.Errorf("an empty list was changed: %+v", next)
	}
}
