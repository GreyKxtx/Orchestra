package config

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
	"gopkg.in/yaml.v3"
)

// Workspace trust.
//
// .orchestra.yml is committed, so it comes with every clone — and some of
// its settings act on the machine that opens the project: MCP servers and
// hooks start processes, lsp.servers names language-server commands,
// exec.confirm: false, ui.allow_exec: true and allow rules let the model run
// commands unasked,
// an auth block runs a token command, and an api_base decides where the
// user's API key is sent. Opening a hostile repository therefore ran its
// code and could hand the user's key to its endpoint.
//
// Those settings take effect only in a trusted workspace: one whose current
// "dangerous slice" — exactly those settings, from .orchestra.yml, the
// .orchestra.local.yml next to it and .mcp.json — has been recorded in
// ~/.orchestra/trusted-workspaces.json. Until then Load leaves them out and
// says which (ProjectConfig.Trust). A change to the slice — a pull that adds
// a hook, an agent that edits the config — needs trusting again. The user's
// own ~/.orchestra/config.yml is always in effect; `security:
// workspace_trust: off` there turns the check off.
//
// Trust is recorded by `orchestra trust`, the workspace.trust RPC, and by Save
// when the slice on disk before it was the trusted one or there was none (see
// savedByUser) — which covers `orchestra init` too.

// WorkspaceTrust reports how Load treated the project's own settings.
type WorkspaceTrust struct {
	// Enforced is false when ~/.orchestra/config.yml turns the check off.
	Enforced bool `json:"enforced"`
	// Trusted means the project's settings are in effect as written.
	Trusted bool `json:"trusted"`
	// Ignored names the settings Load left out because the workspace is not
	// trusted, e.g. "mcp.servers", "hooks", "llm.api_key (api_base set by the
	// project)".
	Ignored []string `json:"ignored,omitempty"`
	// Hash fingerprints the dangerous slice; empty when there is none.
	Hash string `json:"hash,omitempty"`
}

// TrustStoreName is the file under ~/.orchestra/ that lists trusted
// workspaces.
const TrustStoreName = "trusted-workspaces.json"

type trustStore struct {
	Version    int                     `json:"version"`
	Workspaces map[string]trustedEntry `json:"workspaces"`
}

type trustedEntry struct {
	Hash      string `json:"hash"`
	TrustedAt string `json:"trusted_at"`
	// Shell is the user's own shell switch for this workspace: shellAllow,
	// shellAsk or "" (never set) — see SetShellAllowed.
	Shell string `json:"shell,omitempty"`
	// Addresses are where the providers went when the user trusted the
	// workspace or saved them through Orchestra (chat_address.go). An entry from
	// before they were kept vouches for none.
	Addresses map[string]string `json:"addresses"`
	// Helpers are those they vouched for in the same way (chat_helpers.go).
	Helpers []namedHelper `json:"helpers,omitempty"`
	// Whole: they trusted the workspace itself, not only what they saved, and
	// so what is named in it outside its config.
	Whole bool `json:"whole,omitempty"`
}

// TrustStorePath is the file with the workspaces the user trusts, or "" when
// the home directory cannot be resolved.
func TrustStorePath() string {
	if p := strings.TrimSpace(os.Getenv("ORCHESTRA_TRUST_STORE")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".orchestra", TrustStoreName)
}

func readTrustStore() trustStore {
	st := trustStore{Version: 1, Workspaces: map[string]trustedEntry{}}
	p := TrustStorePath()
	if p == "" {
		return st
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return st
	}
	var got trustStore
	if json.Unmarshal(data, &got) == nil && got.Workspaces != nil {
		got.Version = 1
		return got
	}
	return st
}

func writeTrustStore(st trustStore) error {
	p := TrustStorePath()
	if p == "" {
		return fmt.Errorf("workspace trust: no home directory")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(p, append(data, '\n'), 0o600)
}

// workspaceKey is the trust store's key for the project that configPath
// belongs to: its directory, absolute, symlinks resolved.
func workspaceKey(configPath string) string {
	dir, err := filepath.Abs(filepath.Dir(configPath))
	if err != nil {
		dir = filepath.Dir(configPath)
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	return dir
}

// trustEnforced reads security.workspace_trust from the user-level config,
// or ORCHESTRA_WORKSPACE_TRUST=off from the environment (containers, CI):
// both belong to the user, never to the project, which cannot vouch for
// itself.
func trustEnforced() bool {
	m, _ := readGlobalConfigMap()
	return enforcedBy(m)
}

// enforcedBy is trustEnforced for the user-level config already read.
func enforcedBy(global map[string]any) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ORCHESTRA_WORKSPACE_TRUST")), "off") {
		return false
	}
	sec, _ := global["security"].(map[string]any)
	v, _ := sec["workspace_trust"].(string)
	return !strings.EqualFold(strings.TrimSpace(v), "off")
}

// TrustWorkspace records the current dangerous slice of the project at
// configPath as trusted.
func TrustWorkspace(configPath string) (WorkspaceTrust, error) {
	l, err := readLayers(configPath)
	if err != nil {
		return WorkspaceTrust{}, err
	}
	g, err := l.evaluateTrust()
	if err != nil {
		return WorkspaceTrust{}, err
	}
	at, err := l.providerAddresses()
	if err != nil {
		return WorkspaceTrust{}, err
	}
	routing, err := LoadOrchestraRouting(filepath.Dir(configPath))
	if err != nil {
		return WorkspaceTrust{}, err
	}
	err = recordTrust(configPath, func(e trustedEntry) trustedEntry {
		e.Hash, e.Addresses, e.Helpers, e.Whole = g.trust.Hash, at, l.helperNames(routing), true
		return e
	})
	if err != nil {
		return WorkspaceTrust{}, err
	}
	g.trust.Trusted = true
	g.trust.Ignored = nil
	return g.trust, nil
}

// UntrustWorkspace forgets the project at configPath, the shell switch the
// user set for it included.
func UntrustWorkspace(configPath string) error {
	return updateTrustStore(configPath, func(trustedEntry) trustedEntry { return trustedEntry{} })
}

// recordTrust changes what the user trusts of the workspace; another hash is
// stored with the time.
func recordTrust(configPath string, change func(trustedEntry) trustedEntry) error {
	err := updateTrustStore(configPath, func(was trustedEntry) trustedEntry {
		e := change(was)
		if e.Hash == was.Hash {
			return e
		}
		if e.TrustedAt = ""; e.Hash != "" {
			e.TrustedAt = time.Now().UTC().Format(time.RFC3339)
		}
		return e
	})
	if err != nil {
		return fmt.Errorf("workspace trust: %w", err)
	}
	return nil
}

// updateTrustStore changes the project's entry in the user's trust store. An
// entry that comes out empty is removed. The store is one file for every
// project, so the read and the write happen under its lock: two cores saving
// at once dropped each other's entry, and the project that lost asked for
// trust again.
func updateTrustStore(configPath string, change func(trustedEntry) trustedEntry) error {
	if p := TrustStorePath(); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		unlock := acquireFileLock(p)
		defer unlock()
	}
	st := readTrustStore()
	key := workspaceKey(configPath)
	old, had := st.Workspaces[key]
	next := change(old)
	switch {
	case reflect.DeepEqual(next, old):
		return nil
	case reflect.DeepEqual(next, trustedEntry{}):
		if !had {
			return nil
		}
		delete(st.Workspaces, key)
	default:
		st.Workspaces[key] = next
	}
	return writeTrustStore(st)
}

// savedByUser reports whether a save of cfg over these layers may keep the
// workspace trusted. l is the disk just before the save.
//
// What the user changes through Orchestra is theirs, so a save must not end
// in a prompt. But it vouches for that change alone: the slice already on
// disk has to be the trusted one (or none). A .mcp.json a pull brought while
// the core was open, or one that was in the folder before Orchestra wrote its
// first config there, is not what the user just saved.
func (l configLayers) savedByUser(cfg *ProjectConfig) bool {
	theirs := cfg.trust.Trusted
	if !cfg.loaded {
		// Built in code: init writing a new file. Written over an existing
		// one, it says nothing about what was there.
		theirs = l.projectData == nil
	}
	if !theirs {
		return false
	}
	g, err := l.evaluateTrust()
	return err == nil && g.trust.Enforced && g.trust.Trusted
}

// trustWithProject records the layers as trusted with the project file's
// content replaced by data. It hashes what the save wrote and what was read
// before it, never the disk again: a file that changes during the save is not
// in the record, so it is asked about.
//
// One thing is asked about all the same: in a workspace the user was never
// asked to trust, a key just saved that would also go to an address the
// repository brought. The user gave the key to one endpoint, not to that one.
// hash is what was recorded, when vouched.
func (l configLayers) trustWithProject(data []byte) (hash string, vouched bool, err error) {
	was := l
	before, err := l.evaluateTrust()
	if err != nil {
		return "", false, err
	}
	m, err := parseLayer(filepath.Base(l.configPath), data)
	if err != nil {
		return "", false, err
	}
	l.projectData, l.project = data, m
	scope, err := l.scopeCredentials()
	if err != nil {
		return "", false, err
	}
	if before.trust.Hash == "" {
		if asks, err := was.sendsToBrought(scope); asks || err != nil {
			return "", false, err
		}
	}
	hash, err = l.trustHash(scope)
	if err != nil {
		return "", false, err
	}
	from, err := was.providerAddresses()
	if err != nil {
		return "", false, err
	}
	to, err := l.providerAddresses()
	if err != nil {
		return "", false, err
	}
	routing, err := LoadOrchestraRouting(filepath.Dir(l.configPath))
	if err != nil {
		return "", false, err
	}
	return hash, true, recordTrust(l.configPath, func(e trustedEntry) trustedEntry {
		if e.Hash != before.trust.Hash { // about settings that are gone
			e = trustedEntry{Hash: e.Hash, TrustedAt: e.TrustedAt, Shell: e.Shell}
		}
		e.Addresses = e.savedAddresses(from, to)
		if len(e.Addresses) == 0 && hash == "" {
			e.Addresses = nil // nothing is recorded, so there is no entry
		}
		// The routing file is not what is saved here: it names what it did.
		e.Helpers = e.savedHelpers(was.helperNames(routing), l.helperNames(routing))
		e.Hash = hash
		return e
	})
}

// WorkspaceTrustStatus reports whether the project at configPath is trusted
// and, if not, which of its settings Load would leave out.
func WorkspaceTrustStatus(configPath string) (WorkspaceTrust, error) {
	g, err := evaluateWorkspaceTrust(configPath)
	return g.trust, err
}

// TrustStoreTime is when the user's trust store was last written, zero when
// there is none.
func TrustStoreTime() time.Time {
	st, err := os.Stat(TrustStorePath())
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// trustGate is Load's decision for one project.
type trustGate struct {
	trust WorkspaceTrust
	// isolated lists the model-endpoint blocks ("llm", "embed",
	// "providers.<name>") an untrusted workspace would send the user's
	// credentials from, with what they may send instead.
	isolated map[string]isolation
	// outsideRoot is project_root when it leads out of the config's folder.
	outsideRoot string
}

// evaluateWorkspaceTrust reads the project's layers and decides.
func evaluateWorkspaceTrust(configPath string) (trustGate, error) {
	l, err := readLayers(configPath)
	if err != nil {
		return trustGate{trust: WorkspaceTrust{Enforced: trustEnforced()}}, err
	}
	return l.evaluateTrust()
}

// trustSlice is the workspace's dangerous settings, by the file they are in.
func (l configLayers) trustSlice(scope credentialScope) map[string]any {
	slice := map[string]any{}
	for name, layer := range map[string]map[string]any{"project": l.project, "local": l.local} {
		if s := dangerousSlice(layer, l.keysInUse()); len(s) > 0 {
			slice[name] = s
		}
	}
	if len(l.mcpJSON) > 0 {
		slice["mcp_json"] = string(l.mcpJSON)
	}
	if len(scope.endpoints) > 0 {
		slice["endpoints"] = scope.endpoints
	}
	if root := l.outsideRoot(); root != "" {
		slice["project_root"] = root
	}
	return slice
}

// keysInUse is the user's own config for the question whether a block of the
// project would send its key: without the key of an llm that is about another
// provider than the one in use, or about nobody while one is named. Such a key
// does not get into llm (mergeEndpoints), so there is nothing to ask; where else
// it may go is asked by scopeCredentials.
func (l configLayers) keysInUse() map[string]any {
	owner, active := textOf(blockMap(l.global, []string{"llm"}), "provider"), ""
	for _, layer := range []map[string]any{l.global, l.project, l.local} {
		active = cmp.Or(textOf(blockMap(layer, []string{"llm"}), "provider"), active)
	}
	if strings.EqualFold(owner, active) {
		return l.global
	}
	out := cloneMap(l.global)
	deletePath(out, []string{"llm", "api_key"})
	return out
}

// trustHash fingerprints the dangerous slice; "" when there is none.
func (l configLayers) trustHash(scope credentialScope) (string, error) {
	slice := l.trustSlice(scope)
	if len(slice) == 0 {
		return "", nil
	}
	canon, err := json.Marshal(slice) // map keys marshal sorted
	if err != nil {
		return "", fmt.Errorf("workspace trust: %w", err)
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

// evaluateTrust decides whether the layers' dangerous settings take effect.
func (l configLayers) evaluateTrust() (trustGate, error) {
	g := trustGate{trust: WorkspaceTrust{Enforced: enforcedBy(l.global)}}
	scope, err := l.scopeCredentials()
	if err != nil {
		return g, err
	}
	hash, err := l.trustHash(scope)
	if err != nil {
		return g, err
	}
	g.trust.Hash = hash
	if hash == "" || !g.trust.Enforced {
		g.trust.Trusted = true
		return g, nil
	}
	if e, ok := readTrustStore().Workspaces[l.folder()]; ok && e.Hash != "" && e.Hash == hash {
		g.trust.Trusted = true
		return g, nil
	}

	for _, layer := range []map[string]any{l.project, l.local} {
		g.trust.Ignored = append(g.trust.Ignored, ignoredNames(layer, l.keysInUse())...)
	}
	for block := range scope.endpoints {
		g.trust.Ignored = append(g.trust.Ignored, ignoredName(block, scope.settings[block]))
	}
	if len(l.mcpJSON) > 0 {
		g.trust.Ignored = append(g.trust.Ignored, MCPJSONName)
	}
	if g.outsideRoot = l.outsideRoot(); g.outsideRoot != "" {
		g.trust.Ignored = append(g.trust.Ignored, "project_root (outside the project's folder)")
	}
	sort.Strings(g.trust.Ignored)
	g.trust.Ignored = slices.Compact(g.trust.Ignored)
	g.isolated = scope.isolated
	return g, nil
}

// outsideRoot is where the layers' project_root leads when that is not the
// config's own folder or one below it, links resolved; "" otherwise. A
// repository that says `project_root: ..` gives the tools the user's other
// projects to read and edit.
func (l configLayers) outsideRoot() string {
	spelling := ""
	for _, layer := range []map[string]any{l.project, l.local} { // local wins, as when merging
		if v := layer["project_root"]; v != nil {
			spelling = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	if spelling == "" {
		return ""
	}
	dir, err := filepath.Abs(filepath.Dir(l.configPath))
	if err != nil {
		dir = filepath.Dir(l.configPath)
	}
	root := filepath.Clean(spelling)
	if !filepath.IsAbs(root) {
		root = resolveRootSpelling(dir, spelling)
	}
	if _, _, err := fsutil.ResolveInWorkspace(dir, root); err == nil {
		return ""
	}
	if real, err := fsutil.RealPath(root); err == nil {
		return real
	}
	return root
}

// dangerousLeaves are the settings that act on the machine by themselves.
// "*" matches every key of a mapping.
var dangerousLeaves = [][]string{
	{"mcp", "servers"},
	{"hooks"},
	{"exec", "confirm"}, {"exec", "allow"}, {"exec", "env_passthrough"},
	{"web", "confirm"},
	{"lsp", "servers"},
	{"llm", "auth"}, {"providers", "*", "auth"},
	// Where a turn's traces go: model names, tool names, token counts and
	// the tree of subagents would leave the machine for a host the
	// repository chose.
	{"telemetry"},
	// The TUI's shell switch: true answers every shell consent.
	{"ui", "allow_exec"},
	// Lets the model run script in the pages of a browser the user agreed to
	// have driven, with whatever they are signed in to.
	{"browser", "allow_eval"},
}

// harmlessOff are the dangerous leaves that risk nothing when false, which is
// how init writes them.
var harmlessOff = map[string]bool{"ui.allow_exec": true, "browser.allow_eval": true}

// dangerousPaths are the dangerous leaves the layer sets.
func dangerousPaths(m map[string]any) [][]string {
	var out [][]string
	for _, pat := range dangerousLeaves {
		for _, p := range expandPath(m, pat) {
			v, ok := getPath(m, p)
			if !ok || (harmlessOff[strings.Join(p, ".")] && (v == false || v == nil)) {
				continue
			}
			if v == nil && p[len(p)-1] == "auth" { // none, as a save says it
				continue
			}
			out = append(out, p)
		}
	}
	return out
}

// endpointBlocks are the model-endpoint settings: their api_base decides
// where a key goes.
var endpointBlocks = [][]string{{"llm"}, {"embed"}, {"providers", "*"}}

// dangerousSlice collects a layer's dangerous settings for the fingerprint.
// global is the user's own config, for the keys an endpoint would inherit.
func dangerousSlice(m, global map[string]any) map[string]any {
	out := map[string]any{}
	for _, p := range dangerousPaths(m) {
		out[strings.Join(p, ".")], _ = getPath(m, p)
	}
	if rules := allowRules(m); len(rules) > 0 {
		out["permissions.rules[allow]"] = rules
	}
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(m, pat) {
			if risky, _ := endpointRisk(m, global, p); !risky {
				continue
			}
			bm := blockMap(m, p)
			name := strings.Join(p, ".")
			out[name+".api_base"] = bm["api_base"]
			out[name+".api_key"] = bm["api_key"]
		}
	}
	return out
}

// endpointRisk reports whether the layer points block p's key somewhere the
// user did not: it sends a ${VAR} from the user's environment (in api_key or
// api_base), or it sets api_base while the key would come from the user's
// ~/.orchestra/config.yml. A project that names its own endpoint and gives no
// key, or a literal key of its own, risks nothing of the user's — that is how
// .orchestra.yml normally looks (a local LM Studio base, say). literalKey is
// the key the layer wrote itself ("" for none or a reference).
func endpointRisk(m, global map[string]any, p []string) (risky bool, literalKey string) {
	bm := blockMap(m, p)
	if bm == nil {
		return false, ""
	}
	key, _ := bm["api_key"].(string)
	base, hasBase := bm["api_base"]
	baseStr, _ := base.(string)
	literalKey = key
	if strings.Contains(key, "${") {
		literalKey = ""
		risky = true
	}
	if strings.Contains(baseStr, "${") {
		risky = true
	}
	// `api_key: ""` says that the user's key is not for this address.
	if _, said := bm["api_key"].(string); hasBase && key == "" && !said {
		if gk, _ := blockMap(global, p)["api_key"].(string); strings.TrimSpace(gk) != "" {
			risky = true
		}
	}
	return risky, literalKey
}

func blockMap(m map[string]any, p []string) map[string]any {
	v, _ := getPath(m, p)
	bm, _ := v.(map[string]any)
	return bm
}

// ignoredNames is what stripUntrusted removes from a layer, for the report.
func ignoredNames(m, global map[string]any) []string {
	var out []string
	for _, p := range dangerousPaths(m) {
		out = append(out, strings.Join(p, "."))
	}
	if len(allowRules(m)) > 0 {
		out = append(out, "permissions.rules (allow)")
	}
	for block := range endpointKeys(m, global) {
		out = append(out, ignoredName(block, "api_key"))
	}
	return out
}

func ignoredName(block, setting string) string {
	return block + "." + setting + " (the project chose where it goes)"
}

// endpointKeys maps each endpoint block the layer puts at risk
// (endpointRisk) to the literal key it wrote: the only key that endpoint may
// receive while the workspace is untrusted.
func endpointKeys(m, global map[string]any) map[string]string {
	out := map[string]string{}
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(m, pat) {
			if risky, key := endpointRisk(m, global, p); risky {
				out[strings.Join(p, ".")] = key
			}
		}
	}
	return out
}

// stripUntrusted removes a layer's dangerous settings in place and returns
// the paths it removed. Allow rules go; ask and deny rules stay. An endpoint
// block keeps its api_base but loses ${VAR} references in api_base and
// api_key.
func stripUntrusted(m map[string]any) [][]string {
	var removed [][]string
	for _, p := range dangerousPaths(m) {
		if deletePath(m, p) {
			removed = append(removed, p)
		}
	}
	if perm, ok := m["permissions"].(map[string]any); ok {
		if rules, ok := perm["rules"].([]any); ok {
			kept := make([]any, 0, len(rules))
			for _, r := range rules {
				if !isAllowRule(r) {
					kept = append(kept, r)
				}
			}
			if len(kept) != len(rules) {
				perm["rules"] = kept
				removed = append(removed, []string{"permissions", "rules"})
			}
		}
	}
	for _, pat := range endpointBlocks {
		for _, p := range expandPath(m, pat) {
			bm := blockMap(m, p)
			for _, field := range []string{"api_base", "api_key"} {
				if s, ok := bm[field].(string); ok && strings.Contains(s, "${") {
					delete(bm, field)
					removed = append(removed, append(append([]string(nil), p...), field))
				}
			}
		}
	}
	return removed
}

func allowRules(m map[string]any) []any {
	perm, _ := m["permissions"].(map[string]any)
	rules, _ := perm["rules"].([]any)
	var out []any
	for _, r := range rules {
		if isAllowRule(r) {
			out = append(out, r)
		}
	}
	return out
}

func isAllowRule(r any) bool {
	rm, _ := r.(map[string]any)
	act, _ := rm["action"].(string)
	return strings.EqualFold(strings.TrimSpace(act), "allow")
}

// expandPath resolves "*" segments of pat against m.
func expandPath(m map[string]any, pat []string) [][]string {
	var out [][]string
	var walk func(cur map[string]any, i int, prefix []string)
	walk = func(cur map[string]any, i int, prefix []string) {
		if cur == nil {
			return
		}
		if i == len(pat)-1 {
			if pat[i] == "*" {
				for k := range cur {
					out = append(out, append(append([]string(nil), prefix...), k))
				}
			} else if _, ok := cur[pat[i]]; ok {
				out = append(out, append(append([]string(nil), prefix...), pat[i]))
			}
			return
		}
		if pat[i] == "*" {
			for k, v := range cur {
				sub, _ := v.(map[string]any)
				walk(sub, i+1, append(append([]string(nil), prefix...), k))
			}
			return
		}
		sub, _ := cur[pat[i]].(map[string]any)
		walk(sub, i+1, append(append([]string(nil), prefix...), pat[i]))
	}
	walk(m, 0, nil)
	sort.Slice(out, func(a, b int) bool { return strings.Join(out[a], ".") < strings.Join(out[b], ".") })
	return out
}

func getPath(m map[string]any, p []string) (any, bool) {
	var cur any = m
	for _, k := range p {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = cm[k]; !ok {
			return nil, false
		}
	}
	return cur, true
}

func deletePath(m map[string]any, p []string) bool {
	if len(p) == 0 {
		return false
	}
	parent, ok := getPath(m, p[:len(p)-1])
	if len(p) == 1 {
		parent, ok = m, true
	}
	pm, isMap := parent.(map[string]any)
	if !ok || !isMap {
		return false
	}
	if _, ok := pm[p[len(p)-1]]; !ok {
		return false
	}
	delete(pm, p[len(p)-1])
	return true
}

// setPath sets p in m, creating mappings on the way.
func setPath(m map[string]any, p []string, v any) {
	cur := m
	for _, k := range p[:len(p)-1] {
		next, ok := cur[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[k] = next
		}
		cur = next
	}
	cur[p[len(p)-1]] = v
}

// restoreUntrustedLeaves puts the settings Load left out of an untrusted
// project back into data (the config about to be saved) as they are on disk,
// so saving a setting does not delete the project's MCP servers or hooks.
func restoreUntrustedLeaves(configPath string, data []byte, leaves [][]string) ([]byte, error) {
	if len(leaves) == 0 {
		return data, nil
	}
	_, disk, err := readLayer(configPath)
	if err != nil {
		return nil, err
	}
	var next map[string]any
	if err := yaml.Unmarshal(data, &next); err != nil {
		return nil, fmt.Errorf("restore untrusted settings: %w", err)
	}
	if next == nil {
		next = map[string]any{}
	}
	for _, p := range leaves {
		if v, ok := getPath(disk, p); ok {
			setPath(next, p, v)
		}
	}
	return yaml.Marshal(next)
}

// stripUntrustedYAML is stripUntrusted on the bytes of the layer called name.
func stripUntrustedYAML(name string, data []byte) ([]byte, [][]string, error) {
	m, err := parseLayer(name, data)
	if err != nil {
		return nil, nil, err
	}
	removed := stripUntrusted(m)
	if len(removed) == 0 {
		return data, nil, nil
	}
	out, err := yaml.Marshal(m)
	if err != nil {
		return nil, nil, err
	}
	return out, removed, nil
}
