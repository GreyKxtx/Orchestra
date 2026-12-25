package config

import (
	"fmt"
	"maps"
	neturl "net/url"
	"path/filepath"
	"strings"
)

// What a setting may hold that is nobody's to copy.
const (
	notSecret = iota
	isSecret  // the value is, or may be, a credential
	inAddress // an address, which may carry one: user:pass@host, ?key=…
)

// secretFields are the settings that may hold a secret: "*" is any one name
// or a list's entry, "**" all that is below. A new one is added here
// (TestSecretFields_KnowsEverySettingThatMayHoldOne).
var secretFields = map[string]int{
	"llm.api_key":                          isSecret,
	"llm.api_base":                         inAddress,
	"llm.auth.**":                          isSecret,
	"llm.extra_body.**":                    isSecret,
	"llm.model_presets.*.api_base":         inAddress,
	"providers.*.api_key":                  isSecret,
	"providers.*.api_base":                 inAddress,
	"providers.*.auth.**":                  isSecret,
	"providers.*.extra_body.**":            isSecret,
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
	case inAddress:
		if u, err := neturl.Parse(strings.TrimSpace(text)); err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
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
	eachSetting(l.global, nil, add("~/.orchestra/"+GlobalConfigName))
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
// layer's, in elsewhere, and was not in the file before. keys says whether API
// keys count: before MoveKeysToEnvFile has seen them they do not.
func copiedSecret(existing, data []byte, elsewhere map[string]string, keys bool) error {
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
		if err != nil || from == "" || len(text) < shortestSecret || had[text] || !keys && path[len(path)-1] == "api_key" {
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
