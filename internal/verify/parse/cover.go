package parse

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// maxBlocks is the most blocks a profile may have: some millions of lines of
// code.
const maxBlocks = 1 << 20

// Cover is how many statements there are and how many of them ran.
type Cover struct{ Covered, Total int }

type block struct {
	file, at string
}

type statements struct {
	n   int
	ran bool
}

var coverLine = regexp.MustCompile(`^(.+):(\d{1,9}\.\d{1,9},\d{1,9}\.\d{1,9}) (\d{1,6}) (\d{1,20})$`)

// GoCover reads a cover profile into folders. A block that stands in it more
// than once — with -coverpkg every test binary writes it — is counted once,
// and ran if it ran in one of them. dirOf turns a package into its folder,
// "." for the root; "" leaves the package out.
//
// A profile that is broken or cut gives an error and no numbers: a share of
// half a profile looks like any other.
func GoCover(r io.Reader, dirOf func(importPath string) string) (map[string]Cover, error) {
	blocks := map[block]statements{}
	files := map[string]string{} // one string a file, whatever the number of its blocks
	begun := false
	var bad error
	n := 0
	err := readLines(r, func(line []byte, long bool) {
		n++
		if bad != nil || len(line) == 0 {
			return
		}
		if strings.HasPrefix(string(line[:min(len(line), 6)]), "mode: ") {
			begun = true
			return
		}
		if !begun {
			bad = errors.New("not a cover profile: it does not begin with its mode")
			return
		}
		m := coverLine.FindStringSubmatch(string(line[:min(len(line), maxDiagLine)]))
		if m == nil || long {
			bad = fmt.Errorf("line %d of the cover profile is broken", n)
			return
		}
		file, ok := files[m[1]]
		if !ok {
			file = strings.Clone(m[1])
			files[file] = file
		}
		key := block{file, strings.Clone(m[2])}
		got, known := blocks[key]
		if !known {
			if len(blocks) >= maxBlocks {
				bad = fmt.Errorf("the cover profile has more than %d blocks", maxBlocks)
				return
			}
			got.n, _ = strconv.Atoi(m[3])
		}
		got.ran = got.ran || strings.Trim(m[4], "0") != ""
		blocks[key] = got
	})
	switch {
	case err != nil:
		return nil, fmt.Errorf("read the cover profile: %w", err)
	case bad != nil:
		return nil, bad
	case !begun:
		return nil, errors.New("the cover profile is empty")
	}

	dirs := map[string]string{}
	for file := range files {
		dirs[file] = dirOf(path.Dir(slashes(file)))
	}
	out := map[string]Cover{}
	for key, got := range blocks {
		dir := dirs[key.file]
		if dir == "" {
			continue
		}
		c := out[dir]
		c.Total += got.n
		if got.ran {
			c.Covered += got.n
		}
		out[dir] = c
	}
	return out, nil
}
