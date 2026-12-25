package execpolicy

import (
	"runtime"
	"slices"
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

// gitRepositoryNames are the variables that tell git which repository to work
// on, or which parts of one, in place of the one around its folder.
var gitRepositoryNames = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_IMPLICIT_WORK_TREE": true, "GIT_COMMON_DIR": true,
	"GIT_INDEX_FILE": true, "GIT_PREFIX": true, "GIT_NAMESPACE": true,
	"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_QUARANTINE_PATH": true,
	"GIT_SHALLOW_FILE": true, "GIT_GRAFT_FILE": true, "GIT_CONFIG": true,
}

// WithoutGitRepository returns env without the variables that name a
// repository, for a command that runs in a copy of the project.
func WithoutGitRepository(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return gitRepositoryNames[envKey(name)]
	})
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
