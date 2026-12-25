package githistory

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Release is the project as its last release has it.
type Release struct {
	Tag string
	// Files are the wanted files of the release, sorted, by their paths from
	// the project's root.
	Files []string
	// Read gives a file of Files. One it does not give was there and is not
	// known here: a link, a file over 1 MiB, one past 64 MiB in all, or one a
	// partial clone lacks. It is not a file that was missing or empty.
	Read func(path string) ([]byte, bool)
	// Doubt says why this may not be the last release, "" when it is.
	Doubt string
}

var (
	// ErrShallow is a shallow clone without a version tag: git leaves out the
	// tags of the commits that are missing, so there may be releases.
	ErrShallow = errors.New("the clone is shallow and has no version tag: whether there are releases is not known")
	// ErrElsewhere is a repository whose version tags are all on other lines
	// of history: the project was made from none of them.
	ErrElsewhere = errors.New("the current commit comes after none of the version tags")
)

const (
	mostTags        = 16 << 20 // bytes of their list
	mostFiles       = 100_000
	mostFileBytes   = 1 << 20
	mostReleaseSize = 64 << 20
)

// LastRelease is the newest version among the tags the current commit comes
// after, with the files want asks for (all with nil). A pre-release counts only
// where there is nothing else. The project's files are not touched. Without a
// repository or a version tag there is none: nil, nil.
func LastRelease(ctx context.Context, root string, want func(path string) bool) (*Release, error) {
	within, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	rel, err := lastRelease(within, root, want)
	if err != nil {
		return nil, inTime(ctx, within, err)
	}
	return rel, nil
}

func lastRelease(ctx context.Context, root string, want func(string) bool) (*Release, error) {
	repo, err := open(ctx, root)
	if err != nil || repo == nil {
		return nil, err
	}
	all, err := repo.versions(ctx)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		if repo.broken {
			return nil, errors.New("a tag of the repository cannot be read: whether there are releases is not known")
		}
		if repo.shallow {
			return nil, ErrShallow
		}
		return nil, nil
	}
	before, err := repo.versions(ctx, "--merged="+repo.head)
	if err != nil {
		return nil, err
	}
	if len(before) == 0 {
		return nil, ErrElsewhere
	}
	last := newest(before)
	rel := &Release{Tag: last.tag}
	if other := newest(all); other.compare(last) > 0 {
		rel.doubt(other.tag + " is newer, but the current commit does not come after it")
	}
	if repo.shallow {
		rel.doubt("the clone is shallow: a newer release may be missing")
	}
	if repo.broken {
		rel.doubt("a tag of the repository cannot be read: it may be a newer release")
	}
	blobs, err := repo.list(ctx, last.object, want)
	if err != nil {
		return nil, err
	}
	content, err := repo.contents(ctx, blobs)
	if err != nil {
		return nil, err
	}
	object := make(map[string]string, len(blobs))
	for _, b := range blobs {
		rel.Files = append(rel.Files, b.path)
		if b.size >= 0 { // a link may have the content of a file
			object[b.path] = b.object
		}
	}
	slices.Sort(rel.Files)
	rel.Read = func(path string) ([]byte, bool) {
		data, ok := content[object[path]]
		return bytes.Clone(data), ok
	}
	return rel, nil
}

func (r *Release) doubt(why string) {
	if r.Doubt != "" {
		why = r.Doubt + "; " + why
	}
	r.Doubt = why
}

type version struct {
	tag, object string
	numbers     []string // without leading zeros
	pre         string
}

// Dots tell a version from a date or a build number. A tag with a name before
// the version is of a part of the project.
var versionTag = regexp.MustCompile(`^[vV]?([0-9]+(?:\.[0-9]+){1,3})(?:-([0-9A-Za-z][0-9A-Za-z.-]*)|([A-Za-z][0-9A-Za-z.]*))?(?:\+[0-9A-Za-z.-]+)?$`)

func parseVersion(tag string) (version, bool) {
	m := versionTag.FindStringSubmatch(tag)
	if m == nil {
		return version{}, false
	}
	v := version{tag: tag, pre: m[2] + m[3]}
	for _, n := range strings.Split(m[1], ".") {
		v.numbers = append(v.numbers, strings.TrimLeft(n, "0"))
	}
	for len(v.numbers) < 4 {
		v.numbers = append(v.numbers, "")
	}
	return v, true
}

func (v version) compare(w version) int {
	for i := range v.numbers {
		if c := compareNumbers(v.numbers[i], w.numbers[i]); c != 0 {
			return c
		}
	}
	switch {
	case v.pre == w.pre:
		return 0
	case v.pre == "":
		return 1
	case w.pre == "":
		return -1
	}
	return slices.CompareFunc(strings.Split(v.pre, "."), strings.Split(w.pre, "."), func(a, b string) int {
		an, bn := strings.Trim(a, "0123456789") == "", strings.Trim(b, "0123456789") == ""
		switch {
		case an && bn:
			return compareNumbers(strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0"))
		case an:
			return -1
		case bn:
			return 1
		}
		return strings.Compare(a, b)
	})
}

// compareNumbers takes numbers of any length, without leading zeros.
func compareNumbers(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

func newest(vs []version) version {
	return slices.MaxFunc(vs, func(a, b version) int {
		if (a.pre == "") != (b.pre == "") {
			if a.pre == "" {
				return 1
			}
			return -1
		}
		return cmp.Or(a.compare(b), strings.Compare(a.tag, b.tag))
	})
}

func (r *repository) versions(ctx context.Context, which ...string) ([]version, error) {
	out := limited{most: mostTags}
	args := append([]string{"for-each-ref", "--format=%(refname:strip=2) %(objecttype) %(*objecttype) %(objectname)"}, which...)
	if err := r.run(ctx, nil, &out, append(args, "refs/tags")...); err != nil {
		return nil, err
	}
	var found []version
	for line := range strings.Lines(out.String()) {
		// A name of a ref holds neither spaces nor line ends.
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		object := f[len(f)-1]
		if kind := f[len(f)-2]; kind != "commit" && kind != "tag" || !isHash(object) {
			continue
		}
		if v, ok := parseVersion(f[0]); ok {
			v.object = object
			found = append(found, v)
		}
	}
	return found, nil
}

type blob struct {
	path, object string
	size         int64 // -1 for what is not to be read
}

// list is the files under the project's folder in a commit.
func (r *repository) list(ctx context.Context, object string, want func(string) bool) ([]blob, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := r.run(ctx, nil, pw, "ls-tree", "-r", "-l", "-z", object)
		_ = pw.CloseWithError(err)
		done <- err
	}()
	blobs, err := parseTree(pr, want)
	_ = pr.CloseWithError(io.ErrClosedPipe)
	stop()
	<-done
	return blobs, err
}

func parseTree(r io.Reader, want func(string) bool) ([]blob, error) {
	p := newParser(r)
	p.bytes = 1 << 30 // nothing of it is kept but the names that are wanted
	var blobs []blob
	for {
		entry, err := p.token()
		if err == io.EOF {
			return blobs, nil
		}
		if err != nil {
			return nil, err
		}
		about, path, ok := strings.Cut(entry, "\t")
		f := strings.Fields(about) // mode, type, object, size
		if !ok || len(entry) == mostToken || len(f) != 4 || !isHash(f[2]) || path == "" {
			return nil, errors.New("this is not the output of git ls-tree that is asked for")
		}
		if f[1] != "blob" || want != nil && !want(path) {
			continue
		}
		if len(blobs) == mostFiles {
			return nil, fmt.Errorf("the release has more than %d such files", mostFiles)
		}
		b := blob{path: path, object: f[2], size: -1}
		if f[0] == "100644" || f[0] == "100755" { // a link holds a path, not a file
			if n, err := strconv.ParseInt(f[3], 10, 64); err == nil {
				b.size = n
			}
		}
		blobs = append(blobs, b)
	}
}

// contents reads the blobs that are within the bounds, by object.
func (r *repository) contents(ctx context.Context, blobs []blob) (map[string][]byte, error) {
	var ask bytes.Buffer
	asked, total := map[string]bool{}, int64(0)
	for _, b := range blobs {
		if b.size < 0 || b.size > mostFileBytes || asked[b.object] || total+b.size > mostReleaseSize {
			continue
		}
		total += b.size
		asked[b.object] = true
		ask.WriteString(b.object + "\n")
	}
	content := make(map[string][]byte, len(asked))
	if len(asked) == 0 {
		return content, nil
	}
	out := limited{most: int(total) + len(asked)*128}
	if err := r.run(ctx, &ask, &out, "cat-file", "--batch"); err != nil {
		return nil, err
	}
	in := bufio.NewReader(&out)
	for {
		line, err := in.ReadString('\n')
		if err == io.EOF && line == "" {
			return content, nil
		}
		f := strings.Fields(line)
		if err == nil && len(f) == 2 && f[1] == "missing" {
			continue
		}
		if err != nil || len(f) != 3 || !asked[f[0]] {
			return nil, errors.New("this is not the output of git cat-file that is asked for")
		}
		size, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil || size < 0 || size > mostFileBytes {
			return nil, errors.New("git cat-file gave a file of another size")
		}
		data := make([]byte, size+1) // and the line end after it
		if _, err := io.ReadFull(in, data); err != nil {
			return nil, whole(err)
		}
		content[f[0]] = data[:size:size]
	}
}
