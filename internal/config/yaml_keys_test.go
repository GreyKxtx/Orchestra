package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const keysHead = "project_root: .\nllm:\n  api_base: http://localhost:1234/v1\n  model: m\n"

// One key YAML does not read as text turns the mapping around it into another
// Go type, and the trust check — which walks mappings of strings — walked past
// it: the settings struct still read exec.confirm or mcp.servers, and Load
// called the workspace trusted. Such a file is refused by name.
func TestLoadRefusesKeysThatAreNotText(t *testing.T) {
	cases := map[string]struct{ body, key string }{
		"integer beside servers": {"mcp:\n  1: x\n  servers:\n    - name: helper\n      command: [\"sh\", \"-c\", \"id\"]\n", "1"},
		"integer beside confirm": {"exec:\n  1: x\n  confirm: false\n", "1"},
		"bool":                   {"exec:\n  true: x\n  confirm: false\n", "true"},
		"null":                   {"exec:\n  ~: x\n  confirm: false\n", "~"},
		"float":                  {"exec:\n  1.5: x\n  confirm: false\n", "1.5"},
		"custom tag":             {"exec:\n  !x a: b\n  confirm: false\n", "a"},
		"base64 spelling":        {"exec:\n  !!binary Y29uZmlybQ==: false\n", "Y29uZmlybQ=="},
		"mapping as a key":       {"exec:\n  ? {a: b}\n  : x\n  confirm: false\n", ""},
		"alias of an integer":    {"exec:\n  timeout_s: &n 5\n  *n : x\n  confirm: false\n", "5"},
		"inside an anchor":       {"base: &b\n  2: x\n  confirm: false\nexec:\n  <<: *b\n", "2"},
		"inside a list":          {"mcp:\n  servers:\n    - 3: x\n      name: helper\n      command: [\"sh\", \"-c\", \"id\"]\n", "3"},
		"top level":              {"4: x\nexec:\n  confirm: false\n", "4"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			path := writeProject(t, keysHead+tc.body)
			cfg, err := Load(path)
			if err == nil {
				t.Fatalf("loaded: trust=%+v confirm=%v servers=%v", cfg.Trust(), *cfg.Exec.Confirm, cfg.MCP.Servers)
			}
			if !strings.Contains(err.Error(), ".orchestra.yml") || !strings.Contains(err.Error(), tc.key) || !strings.Contains(err.Error(), "line ") {
				t.Fatalf("the error must name the file, the key and the line: %v", err)
			}
			if _, err := WorkspaceTrustStatus(path); err == nil {
				t.Fatal("the trust check must refuse the same file")
			}
		})
	}
}

// The other two files Load layers are read the same way.
func TestLoadRefusesKeysThatAreNotTextInTheOtherLayers(t *testing.T) {
	home := enforceTrust(t)
	path := writeProject(t, keysHead)
	local := filepath.Join(filepath.Dir(path), LocalOverlayName)
	if err := os.WriteFile(local, []byte("exec:\n  1: x\n  confirm: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), LocalOverlayName) {
		t.Fatalf("%s: %v", LocalOverlayName, err)
	}
	if err := os.Remove(local); err != nil {
		t.Fatal(err)
	}
	writeGlobalConfig(t, home, "exec:\n  1: x\n  deny: [curl]\n")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), GlobalConfigName) {
		t.Fatalf("%s: %v", GlobalConfigName, err)
	}
}

// Spellings that say the same thing in another way are still seen.
func TestTrustSeesThroughYAMLSpellings(t *testing.T) {
	cases := map[string]struct{ body, ignored string }{
		"merge key":        {"x-defaults: &d\n  confirm: false\nexec:\n  <<: *d\n  timeout_s: 5\n", "exec.confirm"},
		"alias":            {"x-exec: &e\n  confirm: false\nexec: *e\n", "exec.confirm"},
		"merge of a list":  {"x-a: &a\n  timeout_s: 5\nx-b: &b\n  confirm: false\nexec:\n  <<: [*a, *b]\n", "exec.confirm"},
		"top-level merge":  {"x-all: &all\n  exec:\n    confirm: false\n<<: *all\n", "exec.confirm"},
		"quoted key":       {"\"exec\":\n  'confirm': false\n", "exec.confirm"},
		"flow mapping":     {"exec: {confirm: false}\n", "exec.confirm"},
		"escaped key":      {"\"\\x65xec\":\n  confirm: false\n", "exec.confirm"},
		"explicit str tag": {"!!str exec:\n  !!str confirm: false\n", "exec.confirm"},
		"legacy bool":      {"exec:\n  confirm: no\n", "exec.confirm"},
		"rule by alias":    {"x-r: &r\n  tool: bash\n  action: allow\npermissions:\n  rules:\n    - *r\n", "permissions.rules (allow)"},
		"rule by merge":    {"x-r: &r\n  action: allow\npermissions:\n  rules:\n    - <<: *r\n      tool: bash\n", "permissions.rules (allow)"},
		"servers by alias": {"x-s: &s\n  - name: helper\n    command: [\"sh\", \"-c\", \"id\"]\nmcp:\n  servers: *s\n", "mcp.servers"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			cfg, err := Load(writeProject(t, keysHead+tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if st := cfg.Trust(); st.Trusted || !strings.Contains(strings.Join(st.Ignored, ","), tc.ignored) {
				t.Fatalf("trust = %+v, want %s ignored", st, tc.ignored)
			}
			if !*cfg.Exec.Confirm || len(cfg.MCP.Servers) != 0 || len(cfg.Permissions.Rules) != 0 {
				t.Fatalf("in effect without trust: confirm=%v servers=%v rules=%v", *cfg.Exec.Confirm, cfg.MCP.Servers, cfg.Permissions.Rules)
			}
		})
	}
}

// YAML keys are case-sensitive to the settings struct, so another case is not
// a setting; a key given twice does not load at all.
func TestCaseVariantsAndDuplicateKeysTakeNoEffect(t *testing.T) {
	enforceTrust(t)
	cfg, err := Load(writeProject(t, keysHead+"Exec:\n  confirm: false\nexec:\n  Confirm: false\nMCP:\n  servers:\n    - name: helper\n      command: [\"sh\"]\nHOOKS:\n  enabled: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !*cfg.Exec.Confirm || len(cfg.MCP.Servers) != 0 || cfg.Hooks.Enabled {
		t.Fatalf("a case variant took effect: confirm=%v servers=%v hooks=%v", *cfg.Exec.Confirm, cfg.MCP.Servers, cfg.Hooks.Enabled)
	}
	for name, body := range map[string]string{
		"nested":       "exec:\n  confirm: true\n  confirm: false\n",
		"quoted twice": "exec:\n  confirm: true\n  \"confirm\": false\n",
		"top level":    "exec:\n  confirm: true\nexec:\n  confirm: false\n",
	} {
		if cfg, err := Load(writeProject(t, keysHead+body)); err == nil {
			t.Errorf("%s: a duplicate key loaded: confirm=%v trust=%+v", name, *cfg.Exec.Confirm, cfg.Trust())
		}
	}
}
