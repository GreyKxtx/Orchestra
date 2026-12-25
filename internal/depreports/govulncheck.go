// Package depreports reads what other programs answer about a project's
// libraries and about its races: govulncheck, npm, go and the race detector.
//
// It starts nothing. An answer that is empty, cut short or of another kind is
// an error and never "nothing was found"; the error quotes nothing of it. An
// answer cut exactly between two of its parts looks whole: whoever ran the
// program must look at its exit code too. Names and places are as the program
// gave them.
package depreports

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Vuln is one known hole in one version of a library.
type Vuln struct {
	ID      string
	Dep     string
	Version string // "" when the program does not say (npm since 7)
	Fixed   string // "" when there is no fixed version, or none is named
	// Called: the project's code leads to the hole. Only govulncheck looks at
	// that; from npm false says nothing.
	Called bool
	// Places are where the project calls it, "module/file.go:line" from
	// govulncheck, or where the library lies or what it came with, from npm; at
	// most 50.
	Places []string
}

const (
	mostAnswer = 64 << 20
	mostPlaces = 50
)

var (
	errTooLarge = fmt.Errorf("the answer is larger than %d MiB", mostAnswer>>20)
	errNotRead  = errors.New("the answer cannot be read to its end")
	errOther    = errors.New("this is not the answer of the program")
)

// each gives the JSON values of a stream to one by one.
func each(r io.Reader, one func(json.RawMessage) error) error {
	limited := &io.LimitedReader{R: r, N: mostAnswer + 1}
	d := json.NewDecoder(limited)
	for n := 0; ; n++ {
		var value json.RawMessage
		err := d.Decode(&value)
		switch {
		case limited.N <= 0:
			return errTooLarge
		case errors.Is(err, io.EOF) && n > 0:
			return nil
		case errors.Is(err, io.EOF):
			return errors.New("the answer is empty")
		case err != nil && n == 0:
			return errOther
		case err != nil:
			return errNotRead
		case value[0] != '{':
			return errOther
		}
		if err := one(value); err != nil {
			return err
		}
	}
}

// decode reads one value; what does not fit is another answer.
func decode(data []byte, into any) error {
	if json.Unmarshal(data, into) != nil {
		return errOther
	}
	return nil
}

// whole reads an answer that is one object.
func whole(data []byte, into any) error {
	switch {
	case len(data) > mostAnswer:
		return errTooLarge
	case len(strings.TrimSpace(string(data[:min(len(data), 64)]))) == 0 && len(strings.TrimSpace(string(data))) == 0:
		return errors.New("the answer is empty")
	case !json.Valid(data):
		return errNotRead
	}
	return decode(data, into)
}

type step struct {
	Module   string `json:"module"`
	Version  string `json:"version"`
	Function string `json:"function"`
	Position *struct {
		Filename string `json:"filename"`
		Line     int    `json:"line"`
	} `json:"position"`
}

// Govulncheck reads "govulncheck -format json". A hole that is reported for
// the library, for its package and for every call is one record.
func Govulncheck(r io.Reader) ([]Vuln, error) {
	found := holes{}
	known := false
	err := each(r, func(value json.RawMessage) error {
		var message struct {
			Config *struct {
				Protocol string `json:"protocol_version"`
				Level    string `json:"scan_level"`
			} `json:"config"`
			Finding *struct {
				OSV   string  `json:"osv"`
				Fixed string  `json:"fixed_version"`
				Trace []*step `json:"trace"`
			} `json:"finding"`
		}
		if err := decode(value, &message); err != nil {
			return err
		}
		if c := message.Config; c != nil {
			switch {
			case !strings.HasPrefix(c.Protocol, "v1."):
				return errors.New("govulncheck answers in a form this program does not know")
			case c.Level != "symbol":
				return errors.New("govulncheck did not look at what is called")
			}
			known = true
		}
		if !known {
			return errOther // the config comes first
		}
		f := message.Finding
		if f == nil {
			return nil
		}
		if f.OSV == "" || len(f.Trace) == 0 || slices.Contains(f.Trace, nil) || f.Trace[0].Module == "" {
			return errOther
		}
		hole := f.Trace[0]
		v := Vuln{ID: f.OSV, Dep: hole.Module, Version: hole.Version, Fixed: f.Fixed, Called: hole.Function != ""}
		if v.Called {
			// The trace goes from the hole out to the program. The place that
			// can be changed is the first in the project's own code.
			own := f.Trace[len(f.Trace)-1].Module
			for _, at := range f.Trace[1:] {
				if at.Module == own && at.Position != nil && at.Position.Line > 0 {
					v.Places = []string{fmt.Sprintf("%s/%s:%d", at.Module, at.Position.Filename, at.Position.Line)}
					break
				}
			}
		}
		found.add(v)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return found.list(), nil
}

// holes are the records found, one for a hole in a version of a library.
type holes map[[3]string]*Vuln

func (h holes) add(v Vuln) {
	key := [3]string{v.Dep, v.Version, v.ID}
	have := h[key]
	if have == nil {
		have = &Vuln{ID: v.ID, Dep: v.Dep, Version: v.Version}
		h[key] = have
	}
	have.Called = have.Called || v.Called
	have.Fixed = cmp.Or(have.Fixed, v.Fixed)
	have.Places = join(have.Places, v.Places)
}

// join adds places that are not there yet.
func join(have, more []string) []string {
	for _, place := range more {
		if len(have) < mostPlaces && place != "" && !slices.Contains(have, place) {
			have = append(have, place)
		}
	}
	return have
}

func (h holes) list() []Vuln {
	var out []Vuln
	for _, v := range h {
		out = append(out, *v)
	}
	slices.SortFunc(out, func(a, b Vuln) int {
		return cmp.Or(strings.Compare(a.Dep, b.Dep), strings.Compare(a.Version, b.Version), strings.Compare(a.ID, b.ID))
	})
	return out
}
