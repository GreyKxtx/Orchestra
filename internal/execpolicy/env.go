package execpolicy

import (
	"runtime"
	"strings"
)

// A command the model runs used to inherit the core's whole environment,
// provider keys included: one `env` or `printenv` put them in the transcript,
// and from there in the provider's logs. ScrubEnv drops variables that name a
// secret; exec.env_passthrough brings back the ones a project's own commands
// need (a test suite that calls an API, NPM_TOKEN for a private registry).
//
// The git and gh tools do not run through here: they are the user's own
// programs doing what the user consented to, and keep GH_TOKEN and the rest.

// secretNames are the names of a secret, on their own or as the last word of
// a longer one (GITHUB_TOKEN, DB_PASSWORD).
var secretNames = []string{
	"API_KEY", "APIKEY", "ACCESS_KEY", "PRIVATE_KEY", "TOKEN", "PASSWORD", "PASSWD",
}

// IsSecretEnvName reports whether a variable name looks like it holds a
// credential.
func IsSecretEnvName(name string) bool {
	u := strings.ToUpper(strings.TrimSpace(name))
	if u == "" {
		return false
	}
	if strings.Contains(u, "SECRET") {
		return true
	}
	for _, s := range secretNames {
		if u == s || strings.HasSuffix(u, "_"+s) {
			return true
		}
	}
	return false
}

// ScrubEnv returns env ("NAME=value" entries) without secret-looking
// variables, except those named in keep.
func ScrubEnv(env []string, keep []string) []string {
	kept := make(map[string]bool, len(keep))
	for _, k := range keep {
		kept[envKey(k)] = true
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if name != "" && IsSecretEnvName(name) && !kept[envKey(name)] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// envKey compares names the way the platform does: case-insensitively on
// Windows.
func envKey(name string) string {
	name = strings.TrimSpace(name)
	if runtime.GOOS == "windows" {
		return strings.ToUpper(name)
	}
	return name
}
