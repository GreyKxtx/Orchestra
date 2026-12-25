package depreports

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// NPMAudit reads "npm audit --json", as npm 7 and later write it and as npm 6
// did. A library that is only affected through another gives no record of its
// own. npm since 7 does not say which version is there.
func NPMAudit(data []byte) ([]Vuln, error) {
	var answer struct {
		Version  int                        `json:"auditReportVersion"`
		Vulns    map[string]json.RawMessage `json:"vulnerabilities"`
		Old      map[string]json.RawMessage `json:"advisories"`
		Metadata struct {
			Counts map[string]int `json:"vulnerabilities"`
		} `json:"metadata"`
	}
	if err := whole(data, &answer); err != nil {
		return nil, err
	}
	found := holes{}
	var read func(string, json.RawMessage, holes) error
	parts := answer.Vulns
	switch {
	case answer.Version == 2 && answer.Vulns != nil:
		read = npmNew
	case answer.Version == 0 && answer.Old != nil:
		read, parts = npmOld, answer.Old
	default:
		return nil, errOther
	}
	for name, part := range parts {
		if err := read(name, part, found); err != nil {
			return nil, err
		}
	}
	counted := 0
	for _, n := range answer.Metadata.Counts {
		counted += n
	}
	if len(found) == 0 && (counted > 0 || len(parts) > 0) {
		return nil, errors.New("npm counts vulnerabilities and names none")
	}
	return found.list(), nil
}

func npmNew(name string, part json.RawMessage, found holes) error {
	var v struct {
		Via   []json.RawMessage `json:"via"`
		Nodes []string          `json:"nodes"`
		Fix   json.RawMessage   `json:"fixAvailable"`
	}
	if err := decode(part, &v); err != nil {
		return err
	}
	var fix struct{ Name, Version string }
	if len(v.Fix) > 0 && v.Fix[0] == '{' {
		if err := decode(v.Fix, &fix); err != nil {
			return err
		}
	}
	if fix.Name != name { // the version of what it came with
		fix.Version = ""
	}
	for _, via := range v.Via {
		if via[0] == '"' { // through another library, which has its own record
			continue
		}
		var a struct {
			Source int    `json:"source"`
			URL    string `json:"url"`
		}
		if err := decode(via, &a); err != nil {
			return err
		}
		id := npmID(a.URL, a.Source)
		if id == "" {
			return errOther
		}
		found.add(Vuln{ID: id, Dep: name, Fixed: fix.Version, Places: v.Nodes})
	}
	return nil
}

func npmOld(_ string, part json.RawMessage, found holes) error {
	var a struct {
		ID       int    `json:"id"`
		Name     string `json:"module_name"`
		URL      string `json:"url"`
		Patched  string `json:"patched_versions"`
		Findings []struct {
			Version string   `json:"version"`
			Paths   []string `json:"paths"`
		} `json:"findings"`
	}
	if err := decode(part, &a); err != nil {
		return err
	}
	id := npmID(a.URL, a.ID)
	if id == "" || a.Name == "" || len(a.Findings) == 0 {
		return errOther
	}
	fixed := ""
	if m := fromVersion.FindStringSubmatch(a.Patched); m != nil {
		fixed = m[1]
	}
	for _, f := range a.Findings {
		found.add(Vuln{ID: id, Dep: a.Name, Version: f.Version, Fixed: fixed, Places: f.Paths})
	}
	return nil
}

var (
	advisoryID  = regexp.MustCompile(`^GHSA(?:-[0-9a-z]{4}){1,3}$`)
	fromVersion = regexp.MustCompile(`^>=\s*(\d+\.\d+\.\d+[\w.+-]*)$`)
)

// npmID is the public name of an advisory, or npm's own number.
func npmID(url string, number int) string {
	if id := path.Base(strings.TrimRight(url, "/")); advisoryID.MatchString(id) {
		return id
	}
	if number > 0 {
		return fmt.Sprintf("npm:%d", number)
	}
	return ""
}
