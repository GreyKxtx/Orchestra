package mcp

import (
	"fmt"
	"os"
)

// maxToolNameLen is the longest name the protocol gives a tool.
const maxToolNameLen = 128

// plainlyNamed is a server's tools whose names are plain. A name stands in the
// prompt, in the call and in questions to the user as it is, so one with a space, a
// line end or a sign no name needs is not taken, and stderr says so.
func plainlyNamed(server string, tools []MCPTool) []MCPTool {
	out := make([]MCPTool, 0, len(tools))
	for _, t := range tools {
		if !isPlainName(t.Name) {
			fmt.Fprintf(os.Stderr, "mcp: server %q: tool %.200q is left out: its name is not plain (letters, digits and _ - . / :, up to %d)\n", server, t.Name, maxToolNameLen)
			continue
		}
		out = append(out, t)
	}
	return out
}

func isPlainName(name string) bool {
	for _, r := range name {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z', '0' <= r && r <= '9':
		case r == '_', r == '-', r == '.', r == '/', r == ':':
		default:
			return false
		}
	}
	return name != "" && len(name) <= maxToolNameLen
}
