package attachments

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// shotName is the shape of the names SaveShot gives.
var shotName = regexp.MustCompile(`^shot-[0-9]+-[0-9a-f]{8}\.(png|jpg|gif|webp|bmp)$`)

// IsShotName reports whether base is a name SaveShot could have given.
func IsShotName(base string) bool { return shotName.MatchString(base) }

// ShotName is the base name of rel when rel is a shot as SaveShot returns it:
// that name, directly under Dir, and nothing else.
func ShotName(rel string) (string, bool) {
	base, ok := strings.CutPrefix(rel, Dir+"/")
	return base, ok && IsShotName(base)
}

// RemoveShot removes a screenshot the core keeps. It removes a plain file of
// the project's own attachments folder and follows no link: neither one in
// place of the file nor one in place of the folder or what holds it.
func RemoveShot(workspaceRoot, base string) error {
	if !IsShotName(base) {
		return ErrNotAttachment
	}
	dirAbs, _, err := fsutil.ResolveInWorkspace(workspaceRoot, Dir)
	if err != nil {
		return ErrNotAttachment
	}
	root, err := fsutil.RealPath(workspaceRoot)
	if err != nil {
		return notThere(err)
	}
	dir, err := fsutil.RealPath(dirAbs)
	if err != nil {
		return notThere(err)
	}
	if dir != filepath.Join(root, filepath.FromSlash(Dir)) {
		return ErrNotAttachment
	}
	file := filepath.Join(dir, base)
	info, err := os.Lstat(file)
	if err != nil {
		return notThere(err)
	}
	if !info.Mode().IsRegular() {
		return ErrNotAttachment
	}
	return os.Remove(file)
}
