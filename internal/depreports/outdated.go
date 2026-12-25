package depreports

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Old is a library with a newer version.
type Old struct {
	Dep    string
	Have   string // "" when npm asks for it and it is not installed
	Latest string
	Major  bool // the first number of the version is another; false when Have is not known
	// Released is when the version in use came out; zero from npm, which does
	// not say.
	Released time.Time
}

// GoList reads "go list -m -u -json all". A library that is replaced is left
// out: its version is not the one in use. When some libraries could not be
// looked up, the others are given together with an error. Go offers no new
// major version that has a path of its own (…/v2).
func GoList(r io.Reader) ([]Old, error) {
	var found []Old
	project, failed := false, 0
	err := each(r, func(value json.RawMessage) error {
		var m struct {
			Path, Version string
			Main          bool
			Time          time.Time
			Update        *struct{ Version string }
			Replace       *struct{}
			Error         *struct{}
		}
		if err := decode(value, &m); err != nil {
			return err
		}
		switch {
		case m.Path == "":
			return errOther
		case m.Main:
			project = true
		case m.Error != nil:
			failed++
		case m.Update != nil && m.Replace == nil:
			found = append(found, Old{m.Path, m.Version, m.Update.Version, newMajor(m.Version, m.Update.Version), m.Time})
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, err
	case !project: // "all" begins with the project itself
		return nil, errOther
	case failed > 0:
		err = fmt.Errorf("go could not look up %d of the libraries", failed)
	}
	return sorted(found), err
}

// NPMOutdated reads "npm outdated --json". npm answers "{}" when nothing is.
func NPMOutdated(data []byte) ([]Old, error) {
	var answer map[string]json.RawMessage
	if err := whole(data, &answer); err != nil {
		return nil, err
	}
	if answer == nil {
		return nil, errOther
	}
	var found []Old
	for name, part := range answer {
		type entry struct{ Current, Wanted, Latest string }
		all := make([]entry, 1)
		var err error
		if part[0] == '[' {
			err = decode(part, &all)
		} else {
			err = decode(part, &all[0])
		}
		if err != nil {
			return nil, err
		}
		for _, e := range all {
			switch {
			case e.Latest == "" && e.Wanted == "":
				if name == "error" {
					return nil, errors.New("npm could not look the libraries up")
				}
				return nil, errOther
			case !aVersion.MatchString(e.Latest): // "git", "linked": it has no versions
			case e.Current == e.Latest || compareNumbers(e.Current, e.Latest) > 0:
			default:
				found = append(found, Old{Dep: name, Have: e.Current, Latest: e.Latest, Major: newMajor(e.Current, e.Latest)})
			}
		}
	}
	return sorted(found), nil
}

func sorted(found []Old) []Old {
	slices.SortFunc(found, func(a, b Old) int {
		return cmp.Or(strings.Compare(a.Dep, b.Dep), strings.Compare(a.Have, b.Have), strings.Compare(a.Latest, b.Latest))
	})
	return slices.Compact(found)
}

var aVersion = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:[-+].*)?$`)

func newMajor(have, latest string) bool {
	a, b := aVersion.FindStringSubmatch(have), aVersion.FindStringSubmatch(latest)
	return a != nil && b != nil && a[1] != b[1]
}

// compareNumbers compares the three numbers of two versions; what is no
// version is less.
func compareNumbers(a, b string) int {
	x, y := aVersion.FindStringSubmatch(a), aVersion.FindStringSubmatch(b)
	if x == nil || y == nil {
		return -1
	}
	for i := 1; i <= 3; i++ {
		n, _ := strconv.Atoi(x[i])
		k, _ := strconv.Atoi(y[i])
		if n != k {
			return n - k
		}
	}
	return 0
}
