package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// configLayers is one reading of the files a config is layered from. The
// trust check and the merge work on the same bytes: read twice, a file that
// changed in between would be judged in one version and used in another.
type configLayers struct {
	configPath string
	// project is .orchestra.yml, local the .orchestra.local.yml next to it,
	// global the user's own ~/.orchestra/config.yml.
	project, local, global map[string]any
	projectData, localData []byte
	mcpJSON                []byte
	// unchecked reads the settings without asking whether they are valid.
	unchecked bool
	// asked reads them for a question alone: nothing will be saved from them.
	asked bool
	// folder is workspaceKey of configPath, worked out once.
	folder func() string
}

// filesNow are the files a save is made over, read once for all it asks of them.
type filesNow struct {
	layers configLayers
	err    error // why they do not read
}

func readFiles(path string) filesNow {
	l, err := readLayers(path)
	return filesNow{l, err}
}

// usersFile is what the user's own config is called in a reason.
const usersFile = "~/.orchestra/" + GlobalConfigName

// layerNames is what each file layered on the project's is called in a reason.
var layerNames = []string{LocalOverlayName, usersFile, MCPJSONName}

// drop empties the layer of that name (layerNames), if it is one.
func (l *configLayers) drop(name string) {
	switch name {
	case layerNames[0]:
		l.local, l.localData = nil, nil
	case layerNames[1]:
		l.global = nil
	case layerNames[2]:
		l.mcpJSON = nil
	}
}

// reasonPlace is where in a file or a list a fault was met: a save that adds a
// key or an entry above it moves it, and it is the same fault.
var reasonPlace = regexp.MustCompile(`line \d+: |\[\d+\]`)

func sameReason(a, b error) bool {
	return reasonPlace.ReplaceAllString(a.Error(), "") == reasonPlace.ReplaceAllString(b.Error(), "")
}

// loadUnchecked is Load for what a save compares with: the file as it reads,
// valid or not. A fault in one file must not cost another its comments.
func loadUnchecked(path string) (*ProjectConfig, error) {
	layers, err := readLayers(path)
	if err != nil {
		return nil, err
	}
	layers.unchecked = true
	return loadLayers(path, layers, nil, "")
}

// readLayers reads the files Load layers. One that does not exist is empty.
func readLayers(configPath string) (configLayers, error) {
	l := configLayers{configPath: configPath, folder: sync.OnceValue(func() string { return workspaceKey(configPath) })}
	var err error
	if l.projectData, l.project, err = readLayer(configPath); err != nil {
		return l, err
	}
	if l.localData, l.local, err = readLayer(localOverlayPath(configPath)); err != nil {
		return l, err
	}
	if l.global, err = readGlobalConfigMap(); err != nil {
		return l, err
	}
	l.mcpJSON, err = os.ReadFile(filepath.Join(filepath.Dir(configPath), MCPJSONName))
	if err != nil && !os.IsNotExist(err) {
		return l, fmt.Errorf("read %s: %w", MCPJSONName, err)
	}
	return l, nil
}

// endpointsInto puts the model settings of the layers into data, the merged
// config: they are not merged key by key alone (mergeEndpoints).
func (l configLayers) endpointsInto(data []byte, trusted bool) ([]byte, error) {
	merged, err := decodeYAMLMap(data)
	if err != nil {
		return nil, err
	}
	project, local := cloneMap(l.project), cloneMap(l.local)
	if !trusted {
		stripUntrusted(project)
		stripUntrusted(local)
	}
	maps.Copy(merged, mergeEndpoints(l.global, project, local))
	return yaml.Marshal(merged)
}

func readLayer(path string) ([]byte, map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	m, err := parseLayer(filepath.Base(path), data)
	return data, m, err
}

// parseLayer parses one config file into mappings whose keys are all strings.
//
// A key YAML reads as anything else — a number, true, a tagged value — makes
// the whole mapping around it a map[any]any. The settings struct reads such a
// mapping all the same, and everything here that walks map[string]any walks
// past it: `exec: {1: x, confirm: false}` turned command consent off in an
// untrusted workspace without a word, and in the user's own file it would
// hide a deny list from the merge. No setting has such a key, so the file is
// refused rather than half understood.
func parseLayer(name string, data []byte) (map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", name, err)
	}
	if err := checkTextKeys(name, &doc); err != nil {
		return nil, err
	}
	var m map[string]any
	if err := doc.Decode(&m); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", name, err)
	}
	if err := textSettings(m); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", name, err)
	}
	return m, nil
}

// textSettings turns the settings that are a provider, an address or a key into
// the text the settings struct reads them as: `api_key: 0` is the key "0". Whoever
// asks a layer for them asks for a text and would take a number for none. A list
// or a mapping there is no config, trusted or not: the error names the setting.
func textSettings(m map[string]any) error {
	for _, pat := range append([][]string{{"web", "search"}}, endpointBlocks...) {
		for _, p := range expandPath(m, pat) {
			block := blockMap(m, p)
			for _, k := range []string{"provider", "api_base", "api_key"} {
				switch v := block[k].(type) {
				case nil, string:
				case []any, map[string]any:
					return fmt.Errorf("%s.%s takes a text, not a list or a mapping", strings.Join(p, "."), k)
				default:
					if text, ok := scalarText(v); ok {
						block[k] = text
					}
				}
			}
		}
	}
	return nil
}

// scalarText is v, a number, a yes or a date, as a text setting would read it.
func scalarText(v any) (text string, ok bool) {
	data, err := yaml.Marshal(v)
	return text, err == nil && yaml.Unmarshal(data, &text) == nil
}

// checkTextKeys walks the document as written. An alias is not followed: what
// it stands for is in the document too, and walked there.
func checkTextKeys(name string, n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			for key.Kind == yaml.AliasNode {
				key = key.Alias
			}
			if tag := key.ShortTag(); key.Kind == yaml.ScalarNode && (tag == "!!str" || tag == "!!merge") {
				continue
			}
			spelled := key.Value
			if key.Kind != yaml.ScalarNode {
				spelled = "a " + key.ShortTag() + " value"
			}
			return fmt.Errorf("%s: line %d: key %s is not text; setting names are, so quote it (\"%s\") or remove it",
				name, n.Content[i].Line, spelled, spelled)
		}
	}
	for _, c := range n.Content {
		if err := checkTextKeys(name, c); err != nil {
			return err
		}
	}
	return nil
}
