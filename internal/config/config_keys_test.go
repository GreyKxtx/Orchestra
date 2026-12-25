package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// configKeys lists every key the config reads, a mapping's own keys as "*".
func configKeys(t reflect.Type, prefix string, seen []reflect.Type) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() == reflect.Map {
		return configKeys(t.Elem(), prefix+".*", seen)
	}
	for _, s := range seen {
		if s == t {
			return []string{prefix}
		}
	}
	var out []string
	if t.Kind() == reflect.Struct {
		for i := range t.NumField() {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
			if name == "" || name == "-" {
				continue
			}
			out = append(out, configKeys(t.Field(i).Type, strings.TrimPrefix(prefix+"."+name, "."), append(seen, t))...)
		}
	}
	if len(out) == 0 {
		return []string{prefix}
	}
	return out
}

// harmlessKeys are the settings a repository may bring without being trusted:
// block: key key …. Before adding one, ask what a hostile repository would set
// it to: start a process, answer a consent, take a guard away, write or read
// outside the project, or send something of the user's somewhere. If any of
// these, it belongs in dangerousLeaves (trust.go) or guardedKeys instead.
const harmlessKeys = `
agency: default_flows enabled flows max_depth max_messages max_parallel relay_workorders threads
agent: auto_session_memory auto_summary_memory bytes_per_context_token child_max_steps child_timeout_s
agent: compact_threshold_pct history_prune_keep_recent max_denied_repeats max_final_failures max_invalid_retries
agent: max_steps max_tool_errors profile tool_digest_kb turn_digest_every_n turn_digest_keep working_state
agent.turn_budget: max_tasks max_tokens max_wall_s
agents: base description max_steps model name provider system_prompt tier tools
apply: output
auto_router: enabled model provider
browser: headless timeout_ms viewport_height viewport_width
embed: auto_index batch_size dimensions model provider semantic_auto_explore semantic_auto_explore_top_k timeout_s
exec: output_limit_kb shadow timeout_s
limits: context_kb max_bytes_per_file max_files
llm: extra_body.* fallback_provider max_tokens model multimodal prompt_family provider response_format_type
llm: supports_json_schema temperature timeout_s tool_choice
llm.azure: api_version deployment
llm.model_presets.*: api_base enable_thinking max_tokens num_ctx provider temperature
llm.reasoning: budget_tokens effort
llm.router: enabled fast_provider threshold_bytes
lsp: auto_install diagnostics_timeout_ms enabled ensure_sync_budget_ms idle_ttl_seconds initialize_timeout_ms lazy_start
memory: global_enabled inject_kb lazy_kb max_agent_kb mode session_enabled
orchestra: default_tier gates.* max_clarification_rounds max_worker_retries max_worker_verify_retries
orchestra: phase_enforcement relay_via_llm state_max_bytes worker_llm_verify_enabled worker_verify_affected_tests
orchestra: worker_verify_enabled worker_verify_frontend_typecheck
orchestra.phase_timeouts: blocked_escalate_s contract_s discovery_s lead_brief_s
orchestra.planner: model provider
orchestra.tier_escalation: enabled escalation_tier max_l4_retries worker_failures_before_l4
orchestra.tiers: model models name provider
pricing.*.*: input_per_1m output_per_1m
retention: patches session_max_age_days sessions
ui: auto_apply theme
backlog: prefix
web: fetch_timeout_s max_content_bytes
web.search: api_key max_results provider
`

// guardedKeys are dangerous in some values only, each with a check of its own.
var guardedKeys = map[string]string{
	"llm.api_base":              "credential_scope.go: it may not draw a credential",
	"llm.api_key":               "credential_scope.go, and ${VAR} is stripped",
	"embed.api_base":            "credential_scope.go",
	"embed.api_key":             "credential_scope.go, and ${VAR} is stripped",
	"exec.deny":                 "keepDenies unites it with the user's",
	"permissions.rules.action":  "allow is stripped, the user's rules stay",
	"permissions.rules.pattern": "part of its rule",
	"permissions.rules.tool":    "part of its rule",
	"apply.patch_dir":           "PatchExportDir keeps it in the project",
	"project_root":              "outside the project it is refused until trusted (outsideRoot)",
	"backlog.dir":               "backlog.CheckDir keeps it in the project, and only a task's names in it are kept from the tools",
	"exclude_dirs":              "only hides files from the tools",
	"architecture.layers":       "only says what orchestra check reports",
	"architecture.deny.from":    "a boundary only forbids; keepBoundaries unites it with the user's, so none is taken away",
	"architecture.deny.to":      "part of its boundary",
	"architecture.deny.why":     "part of its boundary, and data: one line, shown as somebody's words",
	"context_limit_kb":          "a size",
}

// Every key of the config is either in the trusted slice or judged here. A new
// one fails until someone has decided: apply.patch_dir and browser.allow_eval
// were neither, and a repository could set both.
func TestEveryConfigKeyIsJudged(t *testing.T) {
	judged := map[string]bool{}
	for line := range strings.Lines(strings.TrimSpace(harmlessKeys)) {
		block, keys, _ := strings.Cut(strings.TrimSpace(line), ": ")
		for _, k := range strings.Fields(keys) {
			judged[block+"."+k] = true
		}
	}
	for k := range guardedKeys {
		judged[k] = true
	}
	dangerous := func(key string) bool {
		return slices.ContainsFunc(dangerousLeaves, func(pat []string) bool {
			p := strings.Join(pat, ".")
			return key == p || strings.HasPrefix(key, p+".")
		})
	}
	used := map[string]bool{}
	for _, key := range configKeys(reflect.TypeFor[ProjectConfig](), "", nil) {
		if dangerous(key) {
			continue
		}
		// A named provider is an llm block.
		if rest, ok := strings.CutPrefix(key, "providers.*."); ok {
			key = "llm." + rest
		}
		if !judged[key] {
			t.Errorf("%s: can a hostile repository use it? List it in dangerousLeaves (trust.go), harmlessKeys or guardedKeys", key)
		}
		used[key] = true
	}
	for key := range judged {
		if !used[key] {
			t.Errorf("%s is judged here but is no config key, or is in dangerousLeaves too", key)
		}
	}
}

// browser.allow_eval lets the model run script in every page the browser has
// open. --allow-browser is a yes to browsing, not to that, so it is not a
// repository's to add.
func TestBrowserEvalFromTheRepositoryNeedsTrust(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, rootHere+"browser:\n  allow_eval: true\n")
	cfg := mustLoad(t, path)
	if tr := cfg.Trust(); cfg.Browser.AllowEval || tr.Trusted || !slices.Contains(tr.Ignored, "browser.allow_eval") {
		t.Fatalf("allow_eval %v, trust %+v", cfg.Browser.AllowEval, tr)
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if !mustLoad(t, path).Browser.AllowEval {
		t.Fatal("a trusted project's allow_eval has no effect")
	}
	// What init writes into every project asks nothing.
	if tr := mustLoad(t, writeProject(t, rootHere+"browser:\n  headless: true\n  allow_eval: false\n")).Trust(); !tr.Trusted {
		t.Fatalf("allow_eval: false asks for trust: %+v", tr)
	}
}
