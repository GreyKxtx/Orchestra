package provision

import "strings"

// WithoutSharedDaemon is a gopls command without -remote=auto and the options
// that go with it (-remote.*), and what was left out. With that flag gopls
// starts a daemon that other editors come to use too. What we start ends when it
// is closed, and the daemon with it, under them. The address of a daemon that
// runs already stays: it is not ours to start or to end.
func WithoutSharedDaemon(command []string) (kept, left []string) {
	if len(command) == 0 {
		return command, nil
	}
	remote := "" // the last one counts, as for package flag
	split := func(at int) (name, value string, words int) {
		arg := command[at]
		trimmed := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		name, value, together := strings.Cut(trimmed, "=")
		if trimmed == arg || name != "remote" && !strings.HasPrefix(name, "remote.") {
			return "", "", 1
		}
		if !together && at+1 < len(command) {
			return name, command[at+1], 2
		}
		return name, value, 1
	}
	kept = []string{command[0]}
	for at := 1; at < len(command); {
		name, value, words := split(at)
		if name == "remote" {
			remote = value
		}
		if name == "" {
			kept = append(kept, command[at:at+words]...)
		} else {
			left = append(left, command[at:at+words]...)
		}
		at += words
	}
	if remote != "auto" && !strings.HasPrefix(remote, "auto;") {
		return command, nil
	}
	return kept, left
}
