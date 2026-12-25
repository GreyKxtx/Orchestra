package config

import (
	"fmt"
	"maps"
	neturl "net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// What a setting may hold that is nobody's to copy.
const (
	notSecret = iota
	isSecret  // the value is, or may be, a credential
	inAddress // an address, which may carry one: user:pass@host, ?key=…
	inTuning  // settings of the request, among which one may be: not a plain word
)

// secretFields are the settings that may hold a secret: "*" is any one name
// or a list's entry, "**" all that is below. A new one is added here
// (TestSecretFields_KnowsEverySettingThatMayHoldOne).
var secretFields = map[string]int{
	"llm.api_key":                          isSecret,
	"llm.api_base":                         inAddress,
	"llm.auth.**":                          isSecret,
	"llm.extra_body.**":                    inTuning,
	"llm.model_presets.*.api_base":         inAddress,
	"providers.*.api_key":                  isSecret,
	"providers.*.api_base":                 inAddress,
	"providers.*.auth.**":                  isSecret,
	"providers.*.extra_body.**":            inTuning,
	"providers.*.model_presets.*.api_base": inAddress,
	"embed.api_key":                        isSecret,
	"embed.api_base":                       inAddress,
	"web.search.api_key":                   isSecret,
	"mcp.servers.*.command.**":             isSecret,
	"mcp.servers.*.url":                    inAddress,
	"mcp.servers.*.headers.**":             isSecret,
	"mcp.servers.*.env.**":                 isSecret,
	"mcp.servers.*.oauth.**":               isSecret,
	"lsp.servers.*.command.**":             isSecret,
	"lsp.servers.*.env.**":                 isSecret,
	"lsp.servers.*.init_options.**":        isSecret,
	"hooks.*.*.command.**":                 isSecret,
	"telemetry.otlp_endpoint":              inAddress,
	"telemetry.headers.**":                 isSecret,
}

func secretKind(path []string) int {
	for pattern, kind := range secretFields {
		steps, all := strings.CutSuffix(pattern, ".**")
		want := strings.Split(steps, ".")
		if len(path) < len(want) || !all && len(path) != len(want) || all && len(path) == len(want) {
			continue
		}
		fits := true
		for i, w := range want {
			fits = fits && (w == "*" || w == path[i])
		}
		if fits {
			return kind
		}
	}
	return notSecret
}

// eachSetting calls fn for every value under v that is not a collection.
func eachSetting(v any, path []string, fn func(path []string, v any)) {
	switch t := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(t) {
			eachSetting(t[k], append(path[:len(path):len(path)], k), fn)
		}
	case []any:
		for _, e := range t {
			eachSetting(e, append(path[:len(path):len(path)], "[]"), fn)
		}
	default:
		fn(path, v)
	}
}

// secretText is the text at path when it is, or carries, a secret; "" when it
// does not. A ${NAME} is none.
func secretText(path []string, v any) string {
	text, _ := v.(string)
	if strings.Contains(text, "${") {
		return ""
	}
	switch secretKind(path) {
	case isSecret:
		return strings.TrimSpace(text)
	case inTuning:
		if !isPlain(text) {
			return strings.TrimSpace(text)
		}
	case inAddress:
		if u, err := neturl.Parse(strings.TrimSpace(text)); err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

// plainWord is what a text of extra_body says as a setting: a word or two of
// letters, or a short number. A length of time is one too (plainTime).
var plainWord = regexp.MustCompile(`^([A-Za-z]+([_-][A-Za-z]+)*|[-+.\d]{1,6})$`)

// plainTime is a length of time: 24h, 1h30m, 500ms.
var plainTime = regexp.MustCompile(`^(\d{1,5}ms|(\d{1,5}d)?(\d{1,5}h)?(\d{1,5}m)?(\d{1,5}s)?)$`)

// longestPlain keeps "json_object" a setting and a passphrase a secret.
const longestPlain = 11

// isPlain reports whether a text of extra_body is a setting, such as
// reasoning_effort: high, and can be no secret.
func isPlain(text string) bool {
	text = strings.TrimSpace(text)
	return text == "" || len(text) <= longestPlain && (plainWord.MatchString(text) || plainTime.MatchString(text))
}

// markTexts is v with every text in it that may be a secret replaced by mark.
func markTexts(v any, mark string) any {
	switch t := v.(type) {
	case map[string]any:
		out := maps.Clone(t)
		for k, e := range t {
			out[k] = markTexts(e, mark)
		}
		return out
	case []any:
		out := slices.Clone(t)
		for i, e := range t {
			out[i] = markTexts(e, mark)
		}
		return out
	case string:
		if !isPlain(t) {
			return mark
		}
	}
	return v
}

// marksIn lists the credential marks in v.
func marksIn(v any) []string {
	found := map[string]bool{}
	eachSetting(v, nil, func(_ []string, v any) {
		if s, _ := v.(string); strings.HasPrefix(s, credMark) {
			found[s] = true
		}
	})
	return slices.Sorted(maps.Keys(found))
}

// withoutSecrets takes the keys of an extra_body out that hold what may be a
// secret.
func withoutSecrets(extra map[string]any) {
	for k, v := range extra {
		if len(marksIn(map[string]any{k: markTexts(v, credMark)})) > 0 {
			delete(extra, k)
		}
	}
}

// elsewhereTexts are the texts the files beside the project's hold, with the
// name of the file: what no save copies into it.
func elsewhereTexts(l configLayers) map[string]string {
	out := map[string]string{}
	add := func(name string) func([]string, any) {
		return func(_ []string, v any) {
			if text, ok := v.(string); ok && strings.TrimSpace(text) != "" {
				out[strings.TrimSpace(text)] = name
			}
		}
	}
	for _, v := range readEnvFile(filepath.Join(filepath.Dir(l.configPath), EnvFileName)) {
		add(EnvFileName)(nil, v)
	}
	if servers, err := parseMCPJSON(l.mcpJSON); err == nil && l.mcpJSON != nil {
		for _, s := range servers {
			for _, v := range append(append([]string{s.URL}, s.Command...), append(mapValues(s.Env), mapValues(s.Headers)...)...) {
				add(MCPJSONName)(nil, v)
			}
		}
	}
	eachSetting(l.global, nil, add(usersFile))
	eachSetting(l.local, nil, add(LocalOverlayName))
	return out
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// shortestSecret is how long a text has to be for being the same as another
// layer's to mean that it is a copy: "true" and "1" are everybody's.
const shortestSecret = 8

// copiedSecret refuses a project's file with a secret in it that is another
// layer's, in elsewhere, and was not in the file before.
func copiedSecret(existing, data []byte, elsewhere map[string]string) error {
	was, err := decodeYAMLMap(existing)
	if err != nil {
		return err
	}
	now, err := decodeYAMLMap(data)
	if err != nil {
		return err
	}
	had := map[string]bool{}
	eachSetting(was, nil, func(_ []string, v any) {
		if text, ok := v.(string); ok {
			had[strings.TrimSpace(text)] = true
		}
	})
	eachSetting(now, nil, func(path []string, v any) {
		text := secretText(path, v)
		from := elsewhere[text]
		if err != nil || from == "" || len(text) < shortestSecret || had[text] {
			return
		}
		// The only two a variable is read for (expandEnvRefs).
		advice := "leave it out here, it is in effect from there"
		if last := path[len(path)-1]; (last == "api_key" || last == "api_base") && path[0] != "web" {
			advice = "write ${NAME} there and the value into " + EnvFileName
		}
		err = fmt.Errorf("config not saved: %s would take a copy of a secret in %s into the project's file: %s",
			strings.ReplaceAll(strings.Join(path, "."), ".[]", "[]"), from, advice)
	})
	return err
}

// joined is a with what b adds.
func joined(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, b)
	return out
}
