package attachments

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Dir is where a project keeps its chats' attachments, relative to its root.
const Dir = ".orchestra/attachments"

// MaxReadBytes bounds a picture ReadImage hands to a client, and so a shot
// SaveShot keeps: what a chat names can be opened.
const MaxReadBytes = 10 * 1024 * 1024

// imageExt are the pictures a client is shown: the raster types that can be
// told by their content.
var imageExt = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/bmp":  ".bmp",
}

var (
	// ErrNotAttachment is a path that names nothing under Dir, by itself or
	// through a link.
	ErrNotAttachment = errors.New("not a file of " + Dir)
	// ErrNotImage is a file that is no picture.
	ErrNotImage = errors.New("not an image")
	// ErrTooLarge is a file over the limit.
	ErrTooLarge = errors.New("too large")
)

func imageType(data []byte) (mime string, ok bool) {
	mime = http.DetectContentType(data)
	_, ok = imageExt[mime]
	return mime, ok
}

// DecodeImage reads a picture as a tool returns it: base64, bare or in a data
// URI. false for anything else.
func DecodeImage(s string) ([]byte, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "data:") {
		_, body, ok := strings.Cut(s, ";base64,")
		if !ok {
			return nil, false
		}
		s = body
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	_, ok := imageType(data)
	return data, ok
}

// SaveShot keeps a screenshot under Dir, by a name of its own choosing, and
// returns its path relative to the root and its type.
func SaveShot(workspaceRoot string, data []byte) (rel, mime string, err error) {
	mime, ok := imageType(data)
	if !ok {
		return "", "", ErrNotImage
	}
	if len(data) > MaxReadBytes {
		return "", "", fmt.Errorf("screenshot: %w (over %d MB)", ErrTooLarge, MaxReadBytes/(1024*1024))
	}
	var tail [4]byte
	if _, err := rand.Read(tail[:]); err != nil {
		return "", "", fmt.Errorf("screenshot name: %w", err)
	}
	rel = fmt.Sprintf("%s/shot-%d-%s%s", Dir, time.Now().UnixMilli(), hex.EncodeToString(tail[:]), imageExt[mime])
	abs := filepath.Join(workspaceRoot, filepath.FromSlash(rel))
	// Before anything is made: a linked folder would take the file outside.
	if err := fsutil.CheckWriteInWorkspace(workspaceRoot, abs); err != nil {
		return "", "", err
	}
	if err := fsutil.AtomicWriteFile(abs, data, 0o644); err != nil {
		return "", "", fmt.Errorf("screenshot: %w", err)
	}
	return rel, mime, nil
}

// ReadImage reads a picture kept under Dir. name is relative to the root, as
// an event gives it, or absolute, as attachments.store does; either way the
// file it leads to must be inside that folder of this project.
func ReadImage(workspaceRoot, name string) (data []byte, mime string, err error) {
	file, err := attachmentFile(workspaceRoot, name)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", ErrNotAttachment
	}
	if info.Size() > MaxReadBytes {
		return nil, "", ErrTooLarge
	}
	// Bounded as well as checked: the file may grow while it is read.
	data, err = io.ReadAll(io.LimitReader(f, MaxReadBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > MaxReadBytes {
		return nil, "", ErrTooLarge
	}
	mime, ok := imageType(data)
	if !ok {
		return nil, "", ErrNotImage
	}
	return data, mime, nil
}

// attachmentFile is the real file name leads to. The folder's name is taken as
// written, in its own case, and ".." not at all.
func attachmentFile(workspaceRoot, name string) (string, error) {
	rel := filepath.ToSlash(strings.TrimSpace(name))
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return "", ErrNotAttachment
		}
	}
	if filepath.IsAbs(name) {
		inRoot, err := filepath.Rel(workspaceRoot, filepath.Clean(name))
		if err != nil {
			return "", ErrNotAttachment
		}
		rel = filepath.ToSlash(inRoot)
	}
	if !strings.HasPrefix(path.Clean(rel), Dir+"/") {
		return "", ErrNotAttachment
	}
	// Both must hold: the folder is the project's, and the file is the
	// folder's, so that a link in it shows no other file of the project.
	dirAbs, _, err := fsutil.ResolveInWorkspace(workspaceRoot, Dir)
	if err != nil {
		return "", ErrNotAttachment
	}
	dir, err := fsutil.RealPath(dirAbs)
	if err != nil {
		return "", notThere(err)
	}
	file, err := fsutil.RealPath(filepath.Join(workspaceRoot, filepath.FromSlash(path.Clean(rel))))
	if err != nil {
		return "", notThere(err)
	}
	inDir, err := filepath.Rel(dir, file)
	if err != nil || inDir == "." || inDir == ".." || strings.HasPrefix(inDir, ".."+string(filepath.Separator)) {
		return "", ErrNotAttachment
	}
	return file, nil
}

// notThere keeps a missing file's error free of the project's place on disk.
func notThere(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fs.ErrNotExist
	}
	return ErrNotAttachment
}
