package proof

import (
	"os/exec"
	"strings"
	"testing"
)

func TestClaim_Validate(t *testing.T) {
	good := map[string]Claim{
		"command":          {Kind: Command, Command: "go test ./...", ExpectExit: 1, ExpectStdout: "ok"},
		"by the model":     {Kind: Command, Command: "go test ./...", ByModel: true},
		"with a scope":     {Kind: Command, Command: "go test ./...", Scope: []string{"internal/a", "go.mod"}},
		"shot":             {Kind: Shot, Shot: "shot-1-abcdef01.png"},
		"place":            {Kind: Place, Path: "internal/a.go", Quote: "func A() {"},
		"dots in the name": {Kind: Place, Path: "a..b/c...go", Quote: "x"},
	}
	for name, c := range good {
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string]Claim{
		"no kind":              {Command: "go test"},
		"unknown kind":         {Kind: "word", Command: "go test"},
		"empty command":        {Kind: Command, Command: " \n"},
		"command with a nul":   {Kind: Command, Command: "go test\x00rm"},
		"empty shot":           {Kind: Shot},
		"shot in a folder":     {Kind: Shot, Shot: "a/b.png"},
		"shot above":           {Kind: Shot, Shot: ".."},
		"empty path":           {Kind: Place, Quote: "x"},
		"path above":           {Kind: Place, Path: "../a.go", Quote: "x"},
		"path above, inside":   {Kind: Place, Path: "a/../../b.go", Quote: "x"},
		"path above, windows":  {Kind: Place, Path: `a\..\..\b.go`, Quote: "x"},
		"absolute path":        {Kind: Place, Path: "/etc/passwd", Quote: "x"},
		"path with a drive":    {Kind: Place, Path: "C:/a.go", Quote: "x"},
		"path into git":        {Kind: Place, Path: ".git/config", Quote: "x"},
		"path into records":    {Kind: Place, Path: ".orchestra/state.md", Quote: "x"},
		"empty quote":          {Kind: Place, Path: "a.go", Quote: " \n\t"},
		"scope by the model":   {Kind: Command, Command: "go test", Scope: []string{"a"}, ByModel: true},
		"scope above":          {Kind: Command, Command: "go test", Scope: []string{"a", "../b"}},
		"scope of nothing":     {Kind: Command, Command: "go test", Scope: []string{""}},
		"scope of a text":      {Kind: Command, Command: "go test", Scope: []string{"docs/a.MD"}},
		"scope of a place":     {Kind: Place, Path: "a.go", Quote: "x", Scope: []string{"a"}},
		"a shot and a command": {Kind: Shot, Shot: "a.png", Command: "rm -r x"},
		"a command, a quote":   {Kind: Command, Command: "go test", Quote: "x"},
	}
	for name, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestClaim_DigestIsOfWhatIsProved(t *testing.T) {
	base := Claim{Kind: Command, Command: "go test", Scope: []string{"a", "b"}}
	same := map[string]Claim{
		"who proposed it":        {Kind: Command, Command: "go test", Scope: []string{"a", "b"}, ByModel: true},
		"the order of the scope": {Kind: Command, Command: "go test", Scope: []string{"b", "a"}},
	}
	for name, c := range same {
		if c.Digest() != base.Digest() {
			t.Errorf("%s changes the digest", name)
		}
	}
	other := map[string]Claim{
		"command": {Kind: Command, Command: "go test ", Scope: []string{"a", "b"}},
		"exit":    {Kind: Command, Command: "go test", ExpectExit: 1, Scope: []string{"a", "b"}},
		"stdout":  {Kind: Command, Command: "go test", ExpectStdout: "ok", Scope: []string{"a", "b"}},
		"scope":   {Kind: Command, Command: "go test", Scope: []string{"a"}},
		"no text": {Kind: Command, Command: "go test\xff", Scope: []string{"a", "b"}},
		"no utf8": {Kind: Command, Command: "go test\xfe", Scope: []string{"a", "b"}},
	}
	seen := map[string]string{base.Digest(): "base"}
	for name, c := range other {
		if with, ok := seen[c.Digest()]; ok {
			t.Errorf("%s has the digest of %s", name, with)
		}
		seen[c.Digest()] = name
	}
	if base.Scope[0] != "a" || same["the order of the scope"].Scope[0] != "b" {
		t.Error("the digest sorted the claim's own scope")
	}
}

// The package runs nothing and asks nobody: whoever does says what came of it.
func TestProof_RunsAndAsksNothing(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "os/exec" || dep == "net/http" || strings.HasSuffix(dep, "/internal/permission") {
			t.Errorf("the package reaches %s", dep)
		}
	}
}
