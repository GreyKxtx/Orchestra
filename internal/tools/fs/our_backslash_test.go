package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/defuse"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/protocol"
)

// A search copied from text this program has put a backslash into finds nothing. The
// error names the backslash where it is all that differs, whichever way the edit
// comes; the file stays as it is.
func TestSearchWithOurBackslash_TheErrorSaysSo(t *testing.T) {
	const file = "＜/a＞ ‹/b› ]~b]c d <|e|>\n<div>\n  one [INST]\n</div>\n<p></p>\n<p></p>\nre := `<\\d+`\n"
	for name, row := range map[string]struct {
		search string
		said   bool
	}{
		"a tag":                 {defuse.Tags("</div>\n<p>"), true},
		"a control word":        {defuse.Tags("one [INST]"), true},
		"as JSON writes it":     {`one [\\INST]`, true},
		"look-alikes":           {defuse.Tags("＜/a＞ ‹/b›"), true},
		"an odd pair":           {defuse.Tags("]~b]c d"), true},
		"a bar":                 {defuse.Tags("<|e|>"), true},
		"JSON in JSON":          {`one [\\\\INST]`, true},
		"two of them":           {defuse.Tags("[INST]\n</div>"), true},
		"one, and one put back": {"[INST]\n<\\/div>", true},
		"matches twice":         {defuse.Tags("</p>"), false},
		"not there either way":  {defuse.Tags("</section> of a page"), false},
		"not ours":              {`one [\d]`, false},
		"no backslash":          {"nothing like this", false},
	} {
		ways := map[string]func(*Client) error{
			"edit": func(c *Client) error {
				_, err := c.Edit(context.Background(), FSEditRequest{Path: "a.html", Search: row.search, Replace: "new"})
				return err
			},
			"edit on disk": func(c *Client) error {
				on := *c
				on.Overlay = nil
				_, err := on.Edit(context.Background(), FSEditRequest{Path: "a.html", Search: row.search, Replace: "new"})
				return err
			},
			"final.patches": func(c *Client) error {
				_, err := c.Overlay.ApplyPatchesToStaged(context.Background(), c, []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "a.html", Search: row.search, Replace: "new"}})
				return err
			},
		}
		for way, edit := range ways {
			c, root := workspaceWithFile(t, "a.html", file)
			err := edit(c)
			pe, ok := protocol.AsError(err)
			if !ok {
				t.Errorf("%s, %s: %v, want an error", name, way, err)
				continue
			}
			data, _ := pe.Data.(map[string]any)
			hint, _ := data["hint"].(string)
			if row.said && (pe.Code != protocol.StaleContent || data["path"] != "a.html") {
				t.Errorf("%s, %s: %v %v", name, way, pe.Code, data)
			}
			if strings.Contains(hint, "backslash") != row.said {
				t.Errorf("%s, %s: hint %q", name, way, hint)
			}
			if got, _ := os.ReadFile(filepath.Join(root, "a.html")); string(got) != file || len(c.Overlay.StagedFileContent()) != 0 {
				t.Errorf("%s, %s: the file was changed", name, way)
			}
		}
	}
}

// Where the file has the backslash itself, the search finds it.
func TestSearchWithABackslashOfTheFile(t *testing.T) {
	c, _ := workspaceWithFile(t, "a.js", "s = \"<\\/script>\"\n</script>\n")
	if _, err := c.Edit(context.Background(), FSEditRequest{Path: "a.js", Search: `<\/script>`, Replace: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := c.Overlay.StagedFileContent()["a.js"]; got != "s = \"x\"\n</script>\n" {
		t.Errorf("got %q", got)
	}
}
