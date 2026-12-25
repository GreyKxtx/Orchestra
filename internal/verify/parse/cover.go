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

const (
	// maxBlocks is the most blocks a profile may have: some millions of lines
	// of code.
	maxBlocks = 1 << 20
	// maxNames is what the names of its files may take in all.
	maxNames = 16 << 20
)

// Cover is how many statements there are and how many of them ran.
type Cover struct{ Covered, Total int }

// block is a file by its number and the place in it: lines and columns.
type block struct {
	file int32
	at   [4]uint32
}

type statements struct {
	n   int32
	ran bool
}

var coverLine = regexp.MustCompile(`^(.+):(\d{1,9})\.(\d{1,9}),(\d{1,9})\.(\d{1,9}) (\d{1,6}) (\d{1,20})$`)

// GoCover reads a cover profile into folders. A block that stands in it more
// than once — with -coverpkg every test binary writes it — is counted once,
// and ran if it ran in one of them. dirOf turns a package into its folder,
// "." for the root; "" leaves the package out.
//
// A profile that is broken or cut gives an error and no numbers: a share of
// half a profile looks like any other. One cut exactly between two lines cannot
// be told from a whole one: whoever wrote the file has to know that it ended.
func GoCover(r io.Reader, dirOf func(importPath string) string) (map[string]Cover, error) {
	blocks := map[block]statements{}
	numbers := map[string]int32{}
	var files []string // by their numbers
	held := 0
	begun := false
	last := lastByte{r: r}
	var bad error
	n := 0
	err := readLines(&last, func(line []byte, long bool) {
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
		if m == nil || long || len(m[1]) > maxPath {
			bad = fmt.Errorf("line %d of the cover profile is broken", n)
			return
		}
		file, ok := numbers[m[1]]
		if !ok {
			if held += len(m[1]) + 64; held > maxNames {
				bad = fmt.Errorf("the names of the files in the cover profile take more than %d bytes", maxNames)
				return
			}
			name := strings.Clone(m[1])
			file = int32(len(files))
			numbers[name] = file
			files = append(files, name)
		}
		key := block{file: file}
		for i := range key.at {
			at, _ := strconv.ParseUint(m[2+i], 10, 32) // nine digits fit
			key.at[i] = uint32(at)
		}
		got, known := blocks[key]
		if !known {
			if len(blocks) >= maxBlocks {
				bad = fmt.Errorf("the cover profile has more than %d blocks", maxBlocks)
				return
			}
			count, _ := strconv.ParseInt(m[6], 10, 32)
			got.n = int32(count)
		}
		got.ran = got.ran || strings.Trim(m[7], "0") != ""
		blocks[key] = got
	})
	switch {
	case err != nil:
		return nil, fmt.Errorf("read the cover profile: %w", err)
	case bad != nil:
		return nil, bad
	case !begun:
		return nil, errors.New("the cover profile is empty")
	case last.b != '\n':
		return nil, errors.New("the cover profile is cut: its last line has no end")
	}

	dirs := make([]string, len(files))
	for i, file := range files {
		dirs[i] = dirOf(path.Dir(slashes(file)))
	}
	out := map[string]Cover{}
	for key, got := range blocks {
		dir := dirs[key.file]
		if dir == "" {
			continue
		}
		c := out[dir]
		c.Total += int(got.n)
		if got.ran {
			c.Covered += int(got.n)
		}
		out[dir] = c
	}
	return out, nil
}

// lastByte remembers the last byte that was read.
type lastByte struct {
	r io.Reader
	b byte
}

func (l *lastByte) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 {
		l.b = p[n-1]
	}
	return n, err
}
