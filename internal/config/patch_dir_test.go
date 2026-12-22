package config

import (
	"path/filepath"
	"testing"
)

// The user's own config may keep every project's patches in one place; a
// project may not choose one outside itself, whatever file it writes it in.
func TestPatchExportDir(t *testing.T) {
	place := filepath.ToSlash(filepath.Join(t.TempDir(), "patches"))
	cases := []struct {
		name, global, project, local string
		want                         string // "" is a refusal
	}{
		{name: "default", want: "<root>/.orchestra/patches"},
		{name: "the user's absolute one", global: place, want: place},
		{name: "the user's relative one", global: "out", want: "<root>/out"},
		{name: "the user's, out of the project", global: "../out"},
		{name: "the project's", project: "out", want: "<root>/out"},
		{name: "the project's over the user's", global: place, project: "../out"},
		{name: "the project repeating the user's", global: place, project: place},
		{name: "the local overlay's", global: place, local: "../out"},
		{name: "absolute, inside", project: "<root>/out", want: "<root>/out"},
		{name: "a name that only starts like the root", project: "<root>-other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := enforceTrust(t)
			path := writeProject(t, rootHere)
			root := filepath.ToSlash(filepath.Dir(path))
			layer := func(dir string) string {
				if dir == "" {
					return ""
				}
				if rest, ok := cutRoot(dir); ok {
					dir = root + rest
				}
				return "apply:\n  patch_dir: \"" + dir + "\"\n"
			}
			writeGlobal(t, home, layer(c.global))
			writeSibling(t, path, ".orchestra.yml", rootHere+layer(c.project))
			writeSibling(t, path, LocalOverlayName, layer(c.local))
			want := c.want
			if rest, ok := cutRoot(want); ok {
				want = root + rest
			}

			got, err := mustLoad(t, path).PatchExportDir(filepath.Dir(path))
			if want == "" {
				if err == nil {
					t.Fatalf("exports to %q", got)
				}
				return
			}
			if err != nil || filepath.ToSlash(got) != want {
				t.Fatalf("got %q, %v; want %q", got, err, want)
			}
		})
	}
}

func cutRoot(s string) (string, bool) {
	const mark = "<root>"
	if len(s) >= len(mark) && s[:len(mark)] == mark {
		return s[len(mark):], true
	}
	return s, false
}
