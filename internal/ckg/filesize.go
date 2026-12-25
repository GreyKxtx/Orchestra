package ckg

import (
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// FileSize is a file as it is on disk.
type FileSize struct {
	Lines int
	Bytes int
}

// sizedFile is a size with the stamp of the bytes it was counted from.
type sizedFile struct {
	size         FileSize
	mtimeNS, len int64
}

// CountLines counts a file's lines as an editor numbers them: a last line with
// no newline after it is one too.
func CountLines(data []byte) int {
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// maxSizedRead bounds what is read to count a file's lines. The graph takes in
// files under maxFileBytes, so only one that grew since its pass is larger.
const maxSizedRead = 8 << 20

// FileSizes is the size of every file of the graph that is still on disk, by
// its path under the root. A file is read again only when its time or size
// changed. The disk is read with no lock and no connection of the store held.
func (o *Orchestrator) FileSizes(ctx context.Context) (map[string]FileSize, error) {
	files, err := o.ProjectFiles(ctx)
	if err != nil {
		return nil, err
	}
	// By folder: a folder is listed and resolved once, which costs far less
	// than asking after each of its files.
	folders := map[string]map[string]bool{}
	for _, f := range files {
		dir := path.Dir(f.Path)
		if folders[dir] == nil {
			folders[dir] = map[string]bool{}
		}
		folders[dir][path.Base(f.Path)] = true
	}

	o.store.sizeMu.Lock()
	had := o.store.sizes
	o.store.sizeMu.Unlock()

	now := make(map[string]sizedFile, len(files))
	out := make(map[string]FileSize, len(files))
	for dir, names := range folders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// A folder that now leads out of the project is not looked into.
		real, _, err := fsutil.ResolveInWorkspace(o.root, filepath.Join(o.root, filepath.FromSlash(dir)))
		if err != nil {
			continue
		}
		entries, err := os.ReadDir(real)
		if err != nil {
			continue
		}
		for _, e := range entries {
			// A link is not followed, as the graph does not follow one.
			if !names[e.Name()] || !e.Type().IsRegular() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			rel := path.Join(dir, e.Name())
			s, ok := had[rel]
			if !ok || s.mtimeNS != info.ModTime().UnixNano() || s.len != info.Size() {
				data, err := readUpTo(filepath.Join(real, e.Name()), maxSizedRead)
				if err != nil {
					continue
				}
				s = sizedFile{
					size:    FileSize{Lines: CountLines(data), Bytes: int(info.Size())},
					mtimeNS: info.ModTime().UnixNano(),
					len:     info.Size(),
				}
			}
			now[rel], out[rel] = s, s.size
		}
	}

	o.store.sizeMu.Lock()
	o.store.sizes = now
	o.store.sizeMu.Unlock()
	return out, nil
}

func readUpTo(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}
