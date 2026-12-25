package config

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"net"
	neturl "net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/llmauth"
	"github.com/orchestra/orchestra/internal/roles"
	"github.com/orchestra/orchestra/internal/toolspec"
	llmpkg "github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/fsutil"
	"gopkg.in/yaml.v3"
)

// LLM wire/config types live in the llm module; aliases preserve YAML and call sites.
type (
	LLMConfig    = llmpkg.LLMConfig
	RouterConfig = llmpkg.RouterConfig
	ModelPreset  = llmpkg.ModelPreset
)

// AgentConfig controls the agent loop retry and step limits.
type AgentConfig struct {
	// MaxSteps is the hard cap on agent loop iterations.
	MaxSteps int `yaml:"max_steps"`
	// MaxInvalidRetries is the number of extra LLM attempts after a JSON/schema validation failure.
	MaxInvalidRetries int `yaml:"max_invalid_retries"`
	// MaxFinalFailures is the max resolve/apply failures before giving up.
	MaxFinalFailures int `yaml:"max_final_failures"`
	// MaxToolErrors is the max consecutive tool call errors before giving up.
	MaxToolErrors int `yaml:"max_tool_errors"`
	// MaxDeniedRepeats is the max repeated calls to a denied tool before giving up.
	MaxDeniedRepeats int `yaml:"max_denied_repeats"`
	// CompactThresholdPct triggers history compaction when history exceeds this % of MaxPromptBytes.
	// 0 = auto (derived from the model context window, see AutoCompactThresholdPct).
	// Negative (-1) = disabled.
	CompactThresholdPct int `yaml:"compact_threshold_pct"`
	// BytesPerContextToken calibrates prompt token estimates (default 4).
	BytesPerContextToken int `yaml:"bytes_per_context_token,omitempty"`
	// ToolDigestKB replaces tool outputs larger than this in LLM history with a digest (default 16). -1 = off.
	ToolDigestKB int `yaml:"tool_digest_kb,omitempty"`
	// HistoryPruneKeepRecent keeps the last N tool-bearing history atoms full during retroactive prune (default 2).
	HistoryPruneKeepRecent int `yaml:"history_prune_keep_recent,omitempty"`
	// AutoSessionMemory writes explore/grep notes to session memory automatically.
	AutoSessionMemory *bool `yaml:"auto_session_memory,omitempty"`
	// AutoSummaryMemory writes a ModeSummary note to project memory after long turns.
	AutoSummaryMemory *bool `yaml:"auto_summary_memory,omitempty"`
	// WorkingState enables <working_state> inject (default true).
	WorkingState *bool `yaml:"working_state,omitempty"`
	// TurnDigestKeep injects last N rule-based turn digests (default 3; 0 = off).
	TurnDigestKeep *int `yaml:"turn_digest_keep,omitempty"`
	// TurnDigestEveryN writes a mid-run micro-digest every N steps (default 6; 0 = end-of-run only).
	TurnDigestEveryN *int `yaml:"turn_digest_every_n,omitempty"`
	// Profile selects an adaptive execution preset: "" (defaults), "fast", or "precision".
	Profile string `yaml:"profile,omitempty"`
	// ChildMaxSteps caps child agent MaxSteps for task/task_spawn (default 12).
	ChildMaxSteps int `yaml:"child_max_steps,omitempty"`
	// ChildTimeoutS is the child lifetime / sync wait used when the model
	// omits timeout_ms on task / task_spawn (default 600 s).
	ChildTimeoutS int `yaml:"child_timeout_s,omitempty"`
	// TurnBudget caps what one turn's tree of subagents may spend.
	TurnBudget TurnBudgetConfig `yaml:"turn_budget,omitempty"`
}

// TurnBudgetConfig caps one turn's tree of subagents as a whole: how many
// tasks it starts, how many tokens they spend, how long it runs. Each child
// has its own step and time limits, but nothing bounded the tree: a Lead
// could respawn the same failing WorkOrder until the user noticed. Zero means
// the default; a negative value turns a limit off.
type TurnBudgetConfig struct {
	// MaxTasks is how many subagent tasks a turn may start (default 64).
	MaxTasks int `yaml:"max_tasks,omitempty"`
	// MaxTokens caps the tokens the turn has spent (root and children) past
	// which no new task starts (default: no cap — prices differ too much for
	// one number to fit).
	MaxTokens int `yaml:"max_tokens,omitempty"`
	// MaxWallS is how long, from its first task, a turn's tree may run;
	// tasks still running then are cancelled (default 7200 s).
	MaxWallS int `yaml:"max_wall_s,omitempty"`
}

// ApplyOutputDisk writes changes to the workspace (subject to --apply / dry-run).
const ApplyOutputDisk = "disk"

// ApplyOutputPatch exports a unified .patch file and never writes workspace files.
const ApplyOutputPatch = "patch"

// ApplyConfig controls how generated changes are materialised after an agent run.
type ApplyConfig struct {
	// Output is "disk" (default) or "patch".
	Output string `yaml:"output,omitempty"`
	// PatchDir is where .patch files are written when Output=patch.
	// Relative paths are resolved against project_root. Default: .orchestra/patches.
	// A project's stays inside project_root; read it with PatchExportDir.
	PatchDir string `yaml:"patch_dir,omitempty"`
}

// Retention defaults: how many session snapshots and exported patches are
// kept when retention: says nothing.
const (
	DefaultRetentionSessions = 200
	DefaultRetentionPatches  = 50
)

// RetentionConfig bounds what .orchestra keeps (DATA-11). 0 means the
// default; -1 lifts that bound.
type RetentionConfig struct {
	// Sessions is how many session snapshots .orchestra/sessions keeps,
	// newest first (default 200).
	Sessions int `yaml:"sessions,omitempty"`
	// SessionMaxAgeDays removes sessions not touched for this many days
	// (default 0: no age bound).
	SessionMaxAgeDays int `yaml:"session_max_age_days,omitempty"`
	// Patches is how many exported .patch files apply.patch_dir keeps
	// (default 50).
	Patches int `yaml:"patches,omitempty"`
}

// LimitsConfig contains context/IO limits (vNext).
type LimitsConfig struct {
	ContextKB       int   `yaml:"context_kb"`
	MaxFiles        int   `yaml:"max_files"`
	MaxBytesPerFile int64 `yaml:"max_bytes_per_file"`
}

// ExecConfig contains exec.run safety + consent settings (vNext).
type ExecConfig struct {
	Confirm       *bool    `yaml:"confirm"`
	Allow         []string `yaml:"allow,omitempty"` // commands explicitly allowed (basename, e.g. "go", "npm")
	Deny          []string `yaml:"deny,omitempty"`  // commands explicitly denied (takes precedence over Allow)
	TimeoutS      int      `yaml:"timeout_s"`
	OutputLimitKB int      `yaml:"output_limit_kb"`
	// EnvPassthrough names secret-looking environment variables (…_API_KEY,
	// …_TOKEN, …_SECRET, …_PASSWORD) that commands the agent runs still
	// receive, e.g. a key the project's own test suite needs, or NPM_TOKEN
	// for a private registry. All others are removed.
	EnvPassthrough []string `yaml:"env_passthrough,omitempty"`
	// Shadow runs the commands of a preview turn (the core with apply off)
	// in a copy of the workspace carrying the turn's staged edits instead of
	// refusing them: the command sees the model's edits, its writes come
	// back as staged edits, the workspace is untouched. Default true.
	Shadow *bool `yaml:"shadow,omitempty"`
}

// ShadowEnabled reports whether a preview's commands run in a shadow of the
// workspace (exec.shadow, default true).
func (e ExecConfig) ShadowEnabled() bool {
	return e.Shadow == nil || *e.Shadow
}

// IsCommandAllowed reports whether cmd — a program name or a whole shell
// line — may run given the allow/deny lists: every command the line starts
// must be allowed and none denied (execpolicy.CommandAllowed). Called only
// when Confirm=true. An empty Allow list allows nothing.
func (e ExecConfig) IsCommandAllowed(cmd string) bool {
	return e.AllowsCommand(cmd, nil)
}

// AllowsCommand is IsCommandAllowed for a command given with args.
func (e ExecConfig) AllowsCommand(cmd string, args []string) bool {
	ok, _ := execpolicy.CommandAllowed(cmd, args, e.Allow, e.Deny)
	return ok
}

// LSPServerConfig configures a single language server process.
type LSPServerConfig struct {
	Language    string            `yaml:"language"`
	Extensions  []string          `yaml:"extensions"`
	Command     []string          `yaml:"command"`
	Env         map[string]string `yaml:"env,omitempty"`
	Disabled    bool              `yaml:"disabled,omitempty"`
	InitOptions map[string]any    `yaml:"init_options,omitempty"`
}

// LSPConfig holds the native LSP integration settings.
type LSPConfig struct {
	Enabled              *bool             `yaml:"enabled,omitempty"`
	Servers              []LSPServerConfig `yaml:"servers,omitempty"`
	DiagnosticsTimeoutMS int               `yaml:"diagnostics_timeout_ms,omitempty"`
	InitializeTimeoutMS  int               `yaml:"initialize_timeout_ms,omitempty"`
	LazyStart            *bool             `yaml:"lazy_start,omitempty"`
	IdleTTLSeconds       *int              `yaml:"idle_ttl_seconds,omitempty"`
	// AutoInstall controls language-server provisioning: ask | true | false.
	// Empty default = true (auto-install after workspace language detect).
	AutoInstall string `yaml:"auto_install,omitempty"`
	// EnsureSyncBudgetMS: wait this long for sync install before continuing
	// async (empty diags + diagnostics_pending). Default 2500. 0 = always
	// async after consent; negative = always wait (legacy sync).
	EnsureSyncBudgetMS int `yaml:"ensure_sync_budget_ms,omitempty"`
}

// EffectiveAutoInstall returns ask|true|false (empty → true).
func (c LSPConfig) EffectiveAutoInstall() string {
	switch strings.ToLower(strings.TrimSpace(c.AutoInstall)) {
	case "true", "yes", "1", "always":
		return "true"
	case "false", "no", "0", "never", "off":
		return "false"
	case "ask":
		return "ask"
	case "":
		return "true"
	default:
		return "ask"
	}
}

// MCPServerConfig configures a single MCP server (Phase 8).
type MCPServerConfig struct {
	// Name is the server identifier — tools appear as mcp:<name>:<tool>.
	Name string `yaml:"name"`
	// Command is the executable + args to start the MCP server via stdio.
	// Exactly one of Command and URL must be set.
	Command []string `yaml:"command"`
	// URL is the MCP endpoint of a remote server (Streamable HTTP).
	// Exactly one of Command and URL must be set.
	URL string `yaml:"url,omitempty"`
	// BearerTokenEnv names the environment variable holding the bearer token
	// sent as `Authorization: Bearer …`. Kept out of the config file itself:
	// .orchestra.yml is committed.
	BearerTokenEnv string `yaml:"bearer_token_env,omitempty"`
	// Headers are extra static request headers for a remote server.
	Headers map[string]string `yaml:"headers,omitempty"`
	// AllowInsecureHTTP permits a plaintext http:// URL to a non-loopback
	// host. Off by default — a bearer token over plaintext leaks it.
	AllowInsecureHTTP bool `yaml:"allow_insecure_http,omitempty"`
	// Env is additional environment variables (values support ${VAR} expansion).
	Env map[string]string `yaml:"env,omitempty"`
	// Disabled skips this server without removing it from the config.
	Disabled bool `yaml:"disabled,omitempty"`

	// CallTimeoutS caps a single tools/call duration in seconds. 0 or
	// negative = no per-call timeout (relies on the caller's ctx only).
	// Useful when an MCP server may hang on a slow tool — a single agent
	// step would otherwise wait on the caller's much larger context
	// timeout. M27 in audit ledger.
	CallTimeoutS int `yaml:"call_timeout_s,omitempty"`

	// AllowedTools, if non-empty, restricts which tools from this server
	// are exposed to the agent. Tool names match the bare MCP tool name
	// (not the prefixed `mcp:server:tool` form). Globs supported via
	// `path.Match`. Nil/empty = expose every tool. M31 in audit ledger.
	AllowedTools []string `yaml:"allowed_tools,omitempty"`

	// AllowSampling lets this server ask Orchestra to run an LLM call on its
	// behalf (sampling/createMessage). Off by default: the server writes the
	// prompt and the user pays for the tokens, so this is opt-in per server,
	// and even then every individual request is put to the user for consent.
	AllowSampling bool `yaml:"allow_sampling,omitempty"`

	// AllowElicitation lets this server ask the user for structured input
	// (elicitation/create). Off by default for the same reason in the other
	// direction: the server writes the prompt the user sees, and an
	// unreviewed prompt is a good place to ask for an API key.
	AllowElicitation bool `yaml:"allow_elicitation,omitempty"`

	// OAuth configures OAuth 2.1 authorization for this server, selecting
	// that path instead of BearerTokenEnv (see MCPServerOAuthConfig).
	// Presence, even `oauth: {}`, selects OAuth; the two are mutually
	// exclusive — validateMCPTransport rejects both being set. Only valid
	// on a remote (url:) server: stdio servers have no HTTP requests to
	// authorize.
	OAuth *MCPServerOAuthConfig `yaml:"oauth,omitempty"`
}

// MCPServerOAuthConfig configures OAuth 2.1 (authorization code + PKCE)
// for a remote MCP server. The token itself never lives here or in the
// config file — see internal/mcpauth and `orchestra mcp login`.
type MCPServerOAuthConfig struct {
	// ClientID, if set, is a preregistered OAuth client id. Empty attempts
	// Dynamic Client Registration first, matching the order
	// auth.AuthorizationCodeHandler itself falls back through: Client-ID
	// Metadata Document, preregistered, DCR.
	ClientID string `yaml:"client_id,omitempty"`
	// ClientSecretEnv names the environment variable holding the
	// preregistered client's secret, if it has one. Only meaningful
	// together with ClientID; empty means a public client.
	ClientSecretEnv string `yaml:"client_secret_env,omitempty"`
	// Scopes are requested explicitly during login. Only takes effect for
	// Dynamic Client Registration (ClientID empty): the underlying SDK's
	// AuthorizationCodeHandlerConfig has no field to request scopes when
	// using a preregistered client — it always derives them from the
	// server's own WWW-Authenticate challenge or advertised defaults.
	Scopes []string `yaml:"scopes,omitempty"`
}

// MCPConfig holds the list of MCP servers to connect to.
type MCPConfig struct {
	Servers []MCPServerConfig `yaml:"servers,omitempty"`
}

// WebSearchConfig configures the web.search tool provider.
// Supported providers: "tavily", "brave".
type WebSearchConfig struct {
	Provider   string `yaml:"provider,omitempty"`
	APIKey     string `yaml:"api_key,omitempty"`
	MaxResults int    `yaml:"max_results,omitempty"`
}

// TelemetryConfig sends what a turn did — the agent, its subagents, their
// model calls and tool calls — as OpenTelemetry spans (gen_ai.*) over
// OTLP/HTTP JSON to a collector. Off until an endpoint is set here or in
// OTEL_EXPORTER_OTLP_ENDPOINT; a workspace's own telemetry block applies
// once the workspace is trusted, like its other endpoints.
type TelemetryConfig struct {
	// OTLPEndpoint is the collector's base URL (http://localhost:4318) or
	// its traces URL (…/v1/traces).
	OTLPEndpoint string `yaml:"otlp_endpoint,omitempty"`
	// Headers go on every export, as given (an auth token for a hosted
	// collector goes in OTEL_EXPORTER_OTLP_HEADERS instead of a committed
	// file).
	Headers map[string]string `yaml:"headers,omitempty"`
	// ServiceName is the resource's service.name; "orchestra" when empty.
	ServiceName string `yaml:"service_name,omitempty"`
}

// EmbedConfig configures the embeddings provider used to index CKG nodes
// for semantic_search. OpenAI-compatible HTTP shape — works with OpenAI,
// Ollama (/v1/embeddings), LM Studio, Voyage. When Model is empty the
// embed CLI / semantic_search tool refuse to run.
//
// Prefer Provider + Model (same named gateway as Orchestra roles). APIBase/APIKey
// are legacy overrides; ResolvedEmbed inherits credentials from Provider.
type EmbedConfig struct {
	Provider   string `yaml:"provider,omitempty"`
	APIBase    string `yaml:"api_base,omitempty"`
	APIKey     string `yaml:"api_key,omitempty"`
	Model      string `yaml:"model,omitempty"`
	Dimensions int    `yaml:"dimensions,omitempty"`
	BatchSize  int    `yaml:"batch_size,omitempty"`
	TimeoutS   int    `yaml:"timeout_s,omitempty"`
	// AutoIndex builds the embedding index in the background on core start
	// (default true when model is set; false disables it for paid endpoints).
	AutoIndex *bool `yaml:"auto_index,omitempty"`
	// SemanticAutoExplore runs explore(FQN) for top semantic_search hits (default true when model set).
	SemanticAutoExplore *bool `yaml:"semantic_auto_explore,omitempty"`
	// SemanticAutoExploreTopK is how many hits to enrich with explore summaries (default 2).
	SemanticAutoExploreTopK int `yaml:"semantic_auto_explore_top_k,omitempty"`
}

// WebConfig contains web fetch safety settings.
type WebConfig struct {
	// Confirm gates webfetch: true = require --allow-web flag (default). false = allow without flag.
	Confirm         *bool           `yaml:"confirm"`
	FetchTimeoutS   int             `yaml:"fetch_timeout_s"`
	MaxContentBytes int             `yaml:"max_content_bytes"`
	Search          WebSearchConfig `yaml:"search,omitempty"`
}

// BrowserConfig contains Playwright browser automation settings.
type BrowserConfig struct {
	Headless       bool `yaml:"headless"`
	TimeoutMS      int  `yaml:"timeout_ms"`
	ViewportWidth  int  `yaml:"viewport_width"`
	ViewportHeight int  `yaml:"viewport_height"`
	AllowEval      bool `yaml:"allow_eval"`
}

// PermissionRule is a single entry in the permission ruleset.
// Rules are evaluated in order; the first matching rule determines the outcome.
//
//   - tool: canonical or alias tool name, or "*" to match any tool.
//   - pattern: glob against the tool's subject (command string for bash,
//     URL for webfetch, file path for fs tools). Omit or set to "" to match any subject.
//     Glob syntax: standard path.Match — '*' matches any sequence of non-separator chars,
//     '?' matches a single non-separator char. '**' is NOT supported.
//   - action: "allow", "deny", or "ask" (ask requires PermissionRequester for edit/write/bash).
//
// An explicit "allow" rule permits the tool call even when --allow-exec / --allow-web
// are not set. An explicit "deny" always blocks the call with TOOL_DENIED.
// If no rule matches, the call falls through to the existing consent gates.
type PermissionRule struct {
	Tool    string `yaml:"tool"`
	Pattern string `yaml:"pattern,omitempty"`
	Action  string `yaml:"action"` // "allow" | "deny" | "ask"
	// User marks a rule of ~/.orchestra/config.yml. Load keeps those beside
	// the project's: a deny on either side is final, and where only one side
	// has an answer it is taken (guard.CheckPermissions).
	User bool `yaml:"-"`
}

// PermissionsConfig holds the ordered permission ruleset evaluated before
// every tool call.
type PermissionsConfig struct {
	Rules []PermissionRule `yaml:"rules,omitempty"`
}

// AgentDefinition defines a custom named agent in .orchestra.yml.
// Custom agents override the built-in "build" mode behaviour with a different
// system prompt, tool set, and/or model — without breaking the two-layer patch
// contract.
type AgentDefinition struct {
	// Name is required and must be unique; cannot collide with built-in modes.
	Name string `yaml:"name" json:"name"`
	// SystemPrompt replaces the built-in mode system prompt for this agent.
	// .orchestra/system.txt still takes precedence when present.
	SystemPrompt string `yaml:"system_prompt,omitempty" json:"system_prompt,omitempty"`
	// Tools is the explicit tool list.
	//   nil (omitted) → inherit the full build toolset.
	//   []  (empty)   → config load error (caught by validateAgents).
	//   [ls, read, …] → exactly these tools are exposed to the model.
	Tools []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	// Model overrides the model name within the same provider (v1).
	// Provider, api_base, and api_key are inherited from the top-level llm config.
	Model string `yaml:"model,omitempty" json:"model,omitempty"`
	// Provider references a named entry in the top-level providers: map.
	// When set, the agent uses that provider's full LLMConfig (api_base, api_key, etc.)
	// instead of the global llm: config. Model (above) still overrides the provider model.
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty"`
	// Description says what the agent is for. The Orchestrator and every agent
	// that may delegate to it see it in <available_agents>; without it they
	// only have the name to go on.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	// Base is the built-in role whose protocol the agent follows when another
	// agent delegates to it: its write scope, its prompt, its task_result
	// contract (architecture for a department Lead, worker for an
	// implementer, explore or scout for research). Default general.
	Base string `yaml:"base,omitempty" json:"base,omitempty"`
	// Tier picks the model from orchestra.tiers / orchestra_routing.yaml when
	// Provider and Model are both unset (e.g. lead, complex, micro, L4).
	Tier string `yaml:"tier,omitempty" json:"tier,omitempty"`
	// MaxSteps caps the agent's loop as a subagent (still clamped by
	// agent.child_max_steps).
	MaxSteps int `yaml:"max_steps,omitempty" json:"max_steps,omitempty"`
}

// ResolvedBase returns the built-in role the agent runs as when delegated to.
func (a AgentDefinition) ResolvedBase() string {
	if b := strings.ToLower(strings.TrimSpace(a.Base)); b != "" {
		return b
	}
	return "general"
}

// ModeKind classifies how a built-in agent mode may be started. The modes
// themselves are internal/roles' registry; these names keep config's API.
type ModeKind = roles.Kind

const (
	// ModeKindTopLevel can be requested by the user (CLI --mode, RPC agent.run)
	// and can also be spawned as a subagent.
	ModeKindTopLevel = roles.TopLevel
	// ModeKindChildOnly is a subagent role with its own protocol (task_result,
	// WorkOrder, scoped writes). Starting one top-level skips the contract that
	// gives it its input, so the CLI and RPC refuse it.
	ModeKindChildOnly = roles.ChildOnly
	// ModeKindInternal is driven by the runtime itself (history compaction,
	// title, summary) and never selected by a user.
	ModeKindInternal = roles.Internal
)

// ValidAgentTool reports whether name is a valid short tool name usable
// in AgentDefinition.Tools or in a skill's tools: list. The names come from
// toolspec, the table the tool registry is built from.
func ValidAgentTool(name string) bool {
	return toolspec.Nameable(name)
}

// ValidAgentToolNames returns every short tool name allowed in AgentDefinition.Tools,
// sorted for stable UI / RPC catalogs.
func ValidAgentToolNames() []string {
	out := toolspec.NameableNames()
	sort.Strings(out)
	return out
}

// HooksConfig configures tool-call and lifecycle hooks. Every list accepts
// either one command line or a list of {match, command, timeout_ms} specs —
// see HookList.
type HooksConfig struct {
	// Enabled gates all hook execution. Hooks are disabled by default.
	Enabled bool `yaml:"enabled"`
	// PreTool runs before each tool call. A non-zero exit — or a JSON
	// {"decision":"deny"} on stdout — denies the call.
	// Env: ORCH_TOOL_NAME, ORCH_TOOL_INPUT, ORCH_WORKSPACE_ROOT.
	PreTool HookList `yaml:"pre_tool,omitempty"`
	// PostTool runs after each successful tool call.
	// A non-zero exit is logged but does not fail the tool.
	PostTool HookList `yaml:"post_tool,omitempty"`
	// SessionStart runs once when an agent session begins.
	SessionStart HookList `yaml:"session_start,omitempty"`
	// UserPromptSubmit runs before the user's message reaches the model and
	// may deny the turn or append context to it.
	UserPromptSubmit HookList `yaml:"user_prompt_submit,omitempty"`
	// PreCompact runs before history compaction discards anything.
	PreCompact HookList `yaml:"pre_compact,omitempty"`
	// TurnEnd runs after each completed turn.
	TurnEnd HookList `yaml:"turn_end,omitempty"`
	// TimeoutMS is the per-hook subprocess timeout (default: 5000ms).
	TimeoutMS int `yaml:"timeout_ms"`
}

// MemoryConfig controls layered project/session/global memory.
type MemoryConfig struct {
	InjectKB       int    `yaml:"inject_kb,omitempty"`
	LazyKB         int    `yaml:"lazy_kb,omitempty"`
	Mode           string `yaml:"mode,omitempty"` // eager | lazy | hybrid
	GlobalEnabled  *bool  `yaml:"global_enabled,omitempty"`
	SessionEnabled *bool  `yaml:"session_enabled,omitempty"`
	MaxAgentKB     int    `yaml:"max_agent_kb,omitempty"`
}

// UIConfig holds TUI-only presentation preferences.
type UIConfig struct {
	// Theme is a registered theme name (see ui/tui/theme). Empty / unknown
	// values fall back to the default ("neutral").
	Theme string `yaml:"theme,omitempty"`
	// AutoApply controls whether the TUI commits a turn's staged edits as soon
	// as the agent finishes (the default), or holds them for review and writes
	// only what the user accepts.
	//
	// It was documented as read from .orchestra.yml and had no reader at all:
	// the TUI hardcoded "apply", so the one setting a user would reach for to
	// get "show me the diff first" was parsed and discarded. The review path it
	// should have switched on was already built and wired — it was simply
	// unreachable, because the TUI never asked for it.
	//
	// Tri-state on purpose: unset keeps today's behaviour, so nobody's workflow
	// changes under them. Explicit false opts into review-before-write, which
	// costs something real — edits stay in the staging overlay until accepted,
	// so a command the agent runs in that turn (tests, a build) still sees the
	// unedited files.
	AutoApply *bool `yaml:"auto_apply,omitempty"`
	// AllowExec mirrors `--allow-exec` for TUI agent runs (bash/git commit,
	// etc.). In a project it takes effect once the workspace is trusted; the
	// TUI's own switch is kept in the user's trust store and wins over it —
	// read both with ShellAllowed.
	AllowExec bool `yaml:"allow_exec,omitempty"`
}

// ResolvedAutoApply reports whether the TUI commits a turn's edits on its own.
// Unset means yes, which is what the TUI did before the key had a reader.
func (u UIConfig) ResolvedAutoApply() bool {
	if u.AutoApply == nil {
		return true
	}
	return *u.AutoApply
}

// ArchitectureConfig is the owner's word on how the project is built.
type ArchitectureConfig struct {
	// Layers are path prefixes from the top down: a layer may import those
	// below it and none above.
	Layers []string `yaml:"layers,omitempty"`
	// Deny are the links between folders that must not be. Every layer's are in
	// effect together: a list takes none of another file's away.
	Deny []BoundaryRule `yaml:"deny,omitempty"`
}

// ProjectConfig represents the Orchestra configuration
type ProjectConfig struct {
	// ProjectRoot is absolute after Load: a relative project_root in the file
	// ("." from `orchestra init`) is resolved against the file's own
	// directory — see resolveProjectRoot.
	ProjectRoot string   `yaml:"project_root"`
	ExcludeDirs []string `yaml:"exclude_dirs"`
	// projectRootSpelling is project_root exactly as the loaded file spells
	// it, when that spelling was relative. Save writes it back in place of
	// the resolved ProjectRoot, so a shared, committed config keeps saying "."
	// instead of acquiring one machine's absolute path on every settings
	// round trip. Empty for a config built in memory or loaded with an
	// absolute root. Unexported, so yaml never sees it.
	projectRootSpelling string
	// ContextLimit is the v0.2/v0.3 name kept for backward compatibility.
	// Prefer Limits.ContextKB.
	ContextLimit int               `yaml:"context_limit_kb"`
	Limits       LimitsConfig      `yaml:"limits"`
	LLM          LLMConfig         `yaml:"llm"`
	Agent        AgentConfig       `yaml:"agent"`
	Apply        ApplyConfig       `yaml:"apply,omitempty"`
	Retention    RetentionConfig   `yaml:"retention,omitempty"`
	Exec         ExecConfig        `yaml:"exec"`
	Hooks        HooksConfig       `yaml:"hooks"`
	MCP          MCPConfig         `yaml:"mcp"`
	Web          WebConfig         `yaml:"web"`
	Browser      BrowserConfig     `yaml:"browser"`
	Permissions  PermissionsConfig `yaml:"permissions,omitempty"`
	Agents       []AgentDefinition `yaml:"agents,omitempty"`
	LSP          LSPConfig         `yaml:"lsp,omitempty"`
	UI           UIConfig          `yaml:"ui,omitempty"`
	Memory       MemoryConfig      `yaml:"memory,omitempty"`
	Embed        EmbedConfig       `yaml:"embed,omitempty"`
	// AutoRouter classifies queries when mode=agent (build|plan|explore).
	AutoRouter AutoRouterConfig `yaml:"auto_router,omitempty"`
	// Orchestra configures Lead + worker tiers for mode=orchestra.
	Orchestra OrchestraConfig `yaml:"orchestra,omitempty"`
	// Agency configures agents as an organisation: delegation and message
	// flows, nesting depth, concurrency — see AgencyConfig.
	Agency AgencyConfig `yaml:"agency,omitempty"`
	// Providers is an optional map of named LLM provider configurations.
	// Use in agents: via provider: <name> or with --provider <name> CLI flag.
	Providers map[string]LLMConfig `yaml:"providers,omitempty"`
	// Pricing maps provider → model → per-1M-token USD rates for cost telemetry.
	// Optional; when missing, .orchestra/usage.jsonl records only token counts.
	Pricing PricingConfig `yaml:"pricing,omitempty"`
	// Telemetry exports each turn as OpenTelemetry traces (gen_ai.* spans).
	Telemetry TelemetryConfig `yaml:"telemetry,omitempty"`
	// Architecture is what `orchestra check` holds the project to.
	Architecture ArchitectureConfig `yaml:"architecture,omitempty"`
	// Backlog is where the project's own tasks are kept.
	Backlog BacklogConfig `yaml:"backlog,omitempty"`
	// Routing is the parsed orchestra_routing.yaml (tier → provider/model
	// bindings). Loaded from the config directory by Load; never marshalled
	// back into .orchestra.yml.
	Routing *OrchestraRouting `yaml:"-"`

	// trust is how Load treated the project's own settings (trust.go);
	// untrustedLeaves are the settings it left out, restored on Save.
	trust           WorkspaceTrust
	untrustedLeaves [][]string
	// mcpJSONNames are the servers Load found in .mcp.json: that file's, so
	// Save leaves them out even if the file has changed since.
	mcpJSONNames map[string]bool
	// addedDenies are the exec.deny entries Load took from the layers the
	// project's list would have replaced (keepDenies); not the project's, so
	// Save leaves them out.
	addedDenies map[string]bool
	// addedBoundaries are the architecture.deny entries of the other layers,
	// for the same reason; boundaryFaults is what is wrong with the files'.
	addedBoundaries []BoundaryRule
	boundaryFaults  []error
	// ownEndpoint names the blocks ("embed", "providers.<name>") that take no
	// credential configured for another address (credential_scope.go).
	ownEndpoint map[string]bool
	// keptAt are the credentials of the config with the addresses they are for
	// (KeepCredentials); nil when it was not loaded.
	keptAt map[keptCredential]bool
	// extraHeld are the blocks an untrusted workspace has isolated or sends
	// to an address of its own: they borrow no extra_body either.
	extraHeld map[string]bool
	// project is the config a chat's own was made from, and limited what the
	// files say of the limits a model's own have replaced (chat.go).
	project *ProjectConfig
	limited *statedLimits
	// own is set in the config of a chat whose model the person chose
	// (chat_helpers.go).
	own *chatOwn
	// alone: the blocks take no key from one another or from the user's file
	// by their address (isolateAll).
	alone bool
	// userPatchDir is set when apply.patch_dir is the user's own, from
	// ~/.orchestra/config.yml.
	userPatchDir bool
	// loaded is set by Load; a config built in code (DefaultConfig, init)
	// has no workspace it came from.
	loaded bool
	// envRefs records every ${VAR} Load resolved in a credential field, keyed
	// by config path ("llm.api_key", "providers.gemini.api_key"). Save writes
	// the reference back in place of the value. Unexported, so yaml never
	// sees it — and so a marshalled config can never carry the secrets.
	envRefs map[string]envRef
	// userKeys are the API keys spelled out in the user's own files, and
	// localKeys the api_key fields .orchestra.local.yml sets (key_owner.go).
	userKeys  []userKey
	localKeys []string
	// base is what the config was when the change now in it began: a save
	// writes the difference (planSave). behind is an older one, from before a
	// change that is in effect and not in the file; unsaved says the next save
	// is to take it along (NotSaved).
	base, behind *saveForm
	unsaved      bool
	// fileText is the project's file as this config knows it, savedAt what
	// SavedAt gives.
	fileText []byte
	// blocks are its model settings while view tries what they give.
	blocks map[string]any
	// elsewhere are the texts of the other layers it was loaded over.
	elsewhere map[string]string
	// layers are the files it was loaded over: a save asks what they give
	// (save_view.go).
	layers configLayers
	// lentExtra and lentAuth are what llm has from the entry of its provider.
	lentExtra map[string]any
	lentAuth  *llmpkg.AuthConfig
	// stand is the entry the provider in use has only because none says one.
	stand LLMConfig
	// unnamed is the file whose llm gives nothing for want of a name.
	unnamed string
	// asks: the workspace is not trusted with these settings, or would not be
	// with them (resolve).
	asks    bool
	savedAt time.Time
	// configDir is the folder of the file this config is loaded from or
	// saved to: .orchestra.env is next to it.
	configDir string
}

// ModelPricing is the per-1M-token USD price for one model.
type ModelPricing struct {
	InputPer1M  float64 `yaml:"input_per_1m"`
	OutputPer1M float64 `yaml:"output_per_1m"`
}

// PricingConfig is the nested provider→model pricing map.
// Use "default" as the provider key for fallbacks shared across providers.
type PricingConfig map[string]map[string]ModelPricing

// FindAgent looks up a custom agent by name. Returns nil when not found.
func (c *ProjectConfig) FindAgent(name string) *AgentDefinition {
	for i := range c.Agents {
		if c.Agents[i].Name == name {
			return &c.Agents[i]
		}
	}
	return nil
}

// FindProvider looks up a named provider from the providers: map.
// When the named entry omits api_key/api_base, inherits from top-level llm:
// if the names match (or named provider field equals llm.provider).
func (c *ProjectConfig) FindProvider(name string) (LLMConfig, bool) {
	if c.Providers == nil {
		return LLMConfig{}, false
	}
	name = c.EntryName(name)
	cfg, ok := c.Providers[name]
	if !ok {
		return LLMConfig{}, false
	}
	// Inherit credentials from main llm: when the named slot left them blank.
	sameAsMain := strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(c.LLM.Provider)) ||
		strings.EqualFold(strings.TrimSpace(cfg.Provider), strings.TrimSpace(c.LLM.Provider))
	// One without an address goes to its own default, never with a key that is
	// for another place.
	noBase := strings.TrimSpace(cfg.APIBase) == ""
	if noBase && !sameAsMain {
		cfg.APIBase = llmpkg.DefaultAddress(cfg.Provider, name)
		noBase = cfg.APIBase == ""
	}
	noKey := strings.TrimSpace(cfg.APIKey) == ""
	// Soft inherit: many TUI flows write key only under llm: while providers:
	// hold api_base/model for orchestra roles on the same endpoint.
	// llm's credential is for llm's address: an entry has it there, or takes the
	// two together when it says neither.
	if noBase && sameAsMain {
		if c.joinsLLM(name, cfg) {
			cfg.APIBase = c.LLM.APIBase
		} else {
			cfg.APIBase = llmpkg.DefaultAddress(cfg.Provider, name)
		}
	}
	inherits := sameAsMain || !noBase && NormalizeAPIBase(cfg.APIBase) == NormalizeAPIBase(c.LLM.APIBase)
	// What llm has from an entry that stands for the provider at another place
	// is for that place.
	if inherits && noKey && !noBase && !sameEndpoint(cfg.APIBase, c.LLM.APIBase) &&
		!strings.EqualFold(c.ActiveEntry(), c.EntryName(c.LLM.Provider)) {
		inherits = false
	}
	if c.ownEndpoint["providers."+name] {
		// Only as a pair: llm's key with llm's address.
		inherits = sameEndpoint(cfg.APIBase, c.LLM.APIBase)
	}
	if noKey && inherits {
		cfg.APIKey = c.LLM.APIKey
	}
	// A token source inherits on the same terms as the key, and never over a
	// provider that has a credential of its own, a key or an auth block -- a
	// token wins over a key, so that would authenticate against the wrong
	// identity while looking like it worked.
	// One llm itself has from the provider it names was given for one address
	// and is not lent to another.
	lent := c.LLM.Auth != nil && reflect.DeepEqual(c.LLM.Auth, c.entryAuth()) && !sameEndpoint(cfg.APIBase, c.LLM.APIBase)
	if cfg.TokenSource == nil && cfg.Auth == nil && noKey && inherits && !lent {
		cfg.TokenSource = c.LLM.TokenSource
	}
	// Inherit tuning when the named slot left them at zero/empty — otherwise
	// NewClient omits max_tokens and vLLM may default to ~50k completion tokens.
	// Not into a hosted provider: llm:'s values are a local model's, and a
	// Claude or GPT entry left at 4096 and 0.7 by inheritance cut long answers
	// short and sent a temperature its reasoning models refuse.
	hosted := llmpkg.IsHostedEndpoint(cfg.Provider, cfg.APIBase)
	maxTokens, extra := c.lendable()
	if cfg.MaxTokens <= 0 && maxTokens > 0 && !hosted {
		cfg.MaxTokens = maxTokens
	}
	if cfg.Temperature == 0 && c.LLM.Temperature != 0 && !hosted {
		cfg.Temperature = c.LLM.Temperature
	}
	if cfg.TimeoutS <= 0 && c.LLM.TimeoutS > 0 {
		cfg.TimeoutS = c.LLM.TimeoutS
	}
	if strings.TrimSpace(cfg.ToolChoice) == "" && strings.TrimSpace(c.LLM.ToolChoice) != "" {
		cfg.ToolChoice = c.LLM.ToolChoice
	}
	if len(cfg.ExtraBody) == 0 && len(extra) > 0 && !c.extraHeld["providers."+name] {
		cfg.ExtraBody = inheritedExtraBody(name, cfg, extra)
	}
	return cfg, true
}

// inheritedExtraBody prepares the main llm.extra_body for a named provider.
// num_ctx describes the MAIN endpoint's local context window (vLLM/Ollama
// RAM budget); inheriting it into a cloud provider fakes a smaller window and
// makes the client preflight reject prompts the real model would accept
// ("prompt too large (~N) for model context num_ctx"). Cloud providers get
// the extras without num_ctx; local providers keep it as before.
func inheritedExtraBody(name string, cfg LLMConfig, extra map[string]any) map[string]any {
	if _, hasNumCtx := extra["num_ctx"]; !hasNumCtx {
		return extra
	}
	provider := strings.TrimSpace(cfg.Provider)
	if provider == "" {
		provider = strings.TrimSpace(name)
	}
	cat, ok := llmpkg.FindCatalogProvider(provider)
	if !ok || cat.Local {
		return extra
	}
	out := make(map[string]any, len(extra))
	for k, v := range extra {
		if k != "num_ctx" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// LLMRegistry exposes llm + providers for the llm sub-module (no config→llm cycle).
func (c *ProjectConfig) LLMRegistry() llmpkg.ProviderRegistry {
	if c == nil {
		return llmpkg.ProviderRegistry{}
	}
	named := maps.Clone(c.Providers)
	for name, p := range c.Providers {
		own := c.ownEndpoint["providers."+name]
		if strings.TrimSpace(p.APIBase) != "" || p.APIKey == "" && p.Auth == nil && p.TokenSource == nil && (len(p.ExtraBody) == 0 || !own) {
			continue
		}
		// The registry gives an entry of llm's provider without an address that
		// of llm. One that has a credential may not have it there.
		main := strings.TrimSpace(c.LLM.Provider)
		if !own && (main == "" || !strings.EqualFold(name, main) && !strings.EqualFold(strings.TrimSpace(p.Provider), main)) {
			continue
		}
		pair, _ := c.FindProvider(name)
		if p.APIBase = pair.APIBase; strings.TrimSpace(p.APIBase) == "" {
			p.APIKey, p.Auth, p.TokenSource, p.ExtraBody = "", nil, nil, nil
		}
		named[name] = p
	}
	return llmpkg.NewProviderRegistry(c.LLM, named)
}

// ResolvedEmbed returns embed settings with credentials inherited from the
// selected named provider (or the main llm: block when provider is empty).
// When Provider is set, that gateway's api_base/api_key win over a stale
// embed.api_base leftover (for example an offline ngrok tunnel).
func (c *ProjectConfig) ResolvedEmbed() EmbedConfig {
	if c == nil {
		return EmbedConfig{}
	}
	out := c.Embed
	own := c.ownEndpoint["embed"]
	prov := strings.TrimSpace(out.Provider)
	if prov != "" {
		resolved, _, ok := llmpkg.ResolveProviderConfig(c.LLMRegistry(), prov)
		if ok {
			base, key := strings.TrimSpace(resolved.APIBase), strings.TrimSpace(resolved.APIKey)
			// Each key with the address it was given for: embed's own is not
			// the gateway's, nor the gateway's embed's.
			if own && base != "" && !sameEndpoint(base, out.APIBase) {
				out.APIKey = ""
			}
			if own && base == "" && strings.TrimSpace(out.APIBase) != "" {
				key = ""
			}
			if base != "" {
				out.APIBase = base
			}
			if key != "" {
				out.APIKey = key
			}
		}
		return out
	}
	if strings.TrimSpace(out.APIBase) == "" {
		out.APIBase = strings.TrimSpace(c.LLM.APIBase)
	}
	if strings.TrimSpace(out.APIKey) == "" && (!own || sameEndpoint(out.APIBase, c.LLM.APIBase)) {
		out.APIKey = strings.TrimSpace(c.LLM.APIKey)
	}
	return out
}

// NormalizeAPIBase trims trailing slashes for endpoint comparison.
func NormalizeAPIBase(u string) string {
	return strings.TrimRight(strings.TrimSpace(u), "/")
}

// EffectiveNumCtx returns the user-configured LLM context window for the
// active model: per-model preset num_ctx, else llm.extra_body.num_ctx.
//
// num_ctx is a local server's setting (Ollama, LM Studio). For a hosted
// endpoint it is none: it never reaches the API, and one left over from the
// local model a project started on made a Claude project measure itself
// against 32K. The window there is the model's (llm.ContextTokensOf).
func (c *ProjectConfig) EffectiveNumCtx() int64 {
	if c == nil {
		return 0
	}
	if llmpkg.IsHostedEndpoint(c.LLM.Provider, c.LLM.APIBase) {
		return 0
	}
	model := strings.TrimSpace(c.LLM.Model)
	if model != "" && c.LLM.ModelPresets != nil {
		if p, ok := c.LLM.ModelPresets[model]; ok && p.NumCtx > 0 {
			return p.NumCtx
		}
	}
	return c.extraBodyNumCtx()
}

// bytesPerContextToken is the byte budget heuristic when deriving MaxPromptBytes
// from num_ctx (≈4 bytes per token for Latin/Cyrillic mixed text + JSON).
const bytesPerContextToken = 4

// EffectiveMaxPromptBytes returns the agent history byte budget. Uses the
// larger of limits.context_kb and a share of num_ctx so compaction aligns with
// the real model window — but never the full window: vLLM requires
// prompt + max_tokens ≤ max_model_len, so history tracks PromptBudgetTokens.
func (c *ProjectConfig) EffectiveMaxPromptBytes() int {
	if c == nil {
		return 0
	}
	bytes := c.PromptBytesWithoutWindow()
	bpt := c.Agent.ResolvedBytesPerContextToken()
	if bpt <= 0 {
		bpt = bytesPerContextToken
	}
	if n := c.EffectiveNumCtx(); n > 0 {
		// Same reserve as llm.PromptBudgetTokens: leave room for max_tokens + safety.
		want := c.LLM.MaxTokens
		if want <= 0 {
			want = 4096
		}
		promptTok := int(n) - want - 2048
		floor := int(n) / 4
		if promptTok < floor {
			promptTok = floor
		}
		fromCtx := promptTok * bpt
		if fromCtx > bytes {
			bytes = fromCtx
		}
	}
	return bytes
}

// PromptBytesWithoutWindow is the agent's history budget for a model whose
// window nobody knows: limits.context_kb.
func (c *ProjectConfig) PromptBytesWithoutWindow() int {
	if c == nil {
		return 0
	}
	kb := c.Limits.ContextKB
	if kb <= 0 && c.ContextLimit > 0 {
		kb = c.ContextLimit
	}
	if kb <= 0 {
		kb = 128
	}
	return kb * 1024
}

// EffectiveCompactThresholdPct resolves the compaction trigger percent,
// scaling the auto (0) setting to the real model context window. Returns 0
// when compaction is disabled.
func (c *ProjectConfig) EffectiveCompactThresholdPct() int {
	if c == nil {
		return 0
	}
	if c.Agent.CompactThresholdPct < 0 {
		return 0
	}
	if c.Agent.CompactThresholdPct > 0 {
		return c.Agent.CompactThresholdPct
	}
	return AutoCompactThresholdPct(int(c.EffectiveNumCtx()))
}

func (c *ProjectConfig) extraBodyNumCtx() int64 {
	if c.LLM.ExtraBody == nil {
		return 0
	}
	v, ok := c.LLM.ExtraBody["num_ctx"]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	}
	return 0
}

// DefaultConfig creates a default configuration for the project root
func DefaultConfig(projectRoot string) *ProjectConfig {
	return &ProjectConfig{
		ProjectRoot: projectRoot,
		ExcludeDirs: []string{
			".git",
			"node_modules",
			"dist",
			"build",
			".orchestra",
		},
		ContextLimit: 50,
		Limits: LimitsConfig{
			ContextKB:       128,
			MaxFiles:        30,
			MaxBytesPerFile: 200 * 1024,
		},
		LLM: LLMConfig{
			APIBase:     "http://localhost:1234/v1",
			Model:       "qwen2.5-coder-7b",
			Temperature: 0.7,
			// No max_tokens: a local server gets llm's own default (4096)
			// and a hosted model answers up to its limit (providerSpec).
			TimeoutS: 600,
			// response_format_type: json_schema — явно; omit на local → auto json_schema
			// supports_json_schema: false — отключить auto/явный json_schema
		},
		Agent: AgentConfig{
			MaxSteps:            128,
			MaxInvalidRetries:   0, // 0 = auto (provider-tuned at launch)
			MaxFinalFailures:    0,
			MaxToolErrors:       0,
			MaxDeniedRepeats:    0,
			CompactThresholdPct: 0, // auto: derived from the model context window
			ToolDigestKB:        48,
			AutoSessionMemory:   boolPtr(true),
			AutoSummaryMemory:   boolPtr(true),
			TurnDigestEveryN:    intPtr(4),
		},
		Exec: ExecConfig{
			Confirm:       boolPtr(true),
			TimeoutS:      30,
			OutputLimitKB: 100,
		},
		Web: WebConfig{
			Confirm:         boolPtr(true),
			FetchTimeoutS:   30,
			MaxContentBytes: 512 * 1024,
		},
		Browser: BrowserConfig{
			Headless:       true,
			TimeoutMS:      30000,
			ViewportWidth:  1280,
			ViewportHeight: 720,
			AllowEval:      false,
		},
	}
}

// Load loads configuration from file, layering three sources — lowest first:
//
//	~/.orchestra/config.yml         user-wide defaults (see global.go)
//	<path>                          the shared, committed project config
//	.orchestra.local.yml next to it machine overrides and secrets
//
// Each layer deep-merges over the previous one, so a project states only what
// differs from the user's defaults.
func Load(path string) (*ProjectConfig, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}
	layers, err := readLayers(path)
	if err != nil {
		return nil, err
	}
	return loadLayers(path, layers, nil, "")
}

// loadLayers is Load over files already read. next, when not nil, stands for
// the project's file, under the trust the file has as it is (CheckSave).
// without names a layer (layerNames) to leave out, once the trust is judged.
func loadLayers(path string, layers configLayers, next []byte, without string) (*ProjectConfig, error) {
	// Settings that act on this machine take effect only in a trusted
	// workspace (trust.go); the user's own global config always does.
	gate, err := layers.evaluateTrust()
	if err != nil {
		return nil, err
	}
	if gate.outsideRoot != "" {
		// Not left out like the other settings: the project would then open on
		// files its config does not mean.
		return nil, fmt.Errorf("project_root in %s leads out of the project, to %s, and this workspace is not trusted: "+
			"if that is what you want, run `orchestra trust` in %s; otherwise set `project_root: .`", path, gate.outsideRoot, filepath.Dir(path))
	}
	if next != nil {
		if layers.project, err = parseLayer(filepath.Base(path), next); err != nil {
			return nil, err
		}
		layers.projectData = next
	}
	layers.drop(without)
	data := layers.projectData
	var untrustedLeaves [][]string
	if !gate.trust.Trusted {
		data, untrustedLeaves, err = stripUntrustedYAML(filepath.Base(path), data)
		if err != nil {
			return nil, err
		}
	}

	data, err = mergeGlobalConfig(layers.global, data)
	if err != nil {
		return nil, err
	}

	data, err = mergeLocalOverlay(layers.localData, data, !gate.trust.Trusted)
	if err != nil {
		return nil, err
	}

	if data, err = layers.endpointsInto(data, gate.trust.Trusted); err != nil {
		return nil, err
	}

	var cfg ProjectConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	if err := cfg.keepDenies(layers); err != nil {
		return nil, err
	}
	cfg.keepBoundaries(layers)

	cfg.unnamed = layers.unnamedLLM()
	cfg.applyDefaults()
	cfg.dropInitPlaceholder()
	cfg.resolveProjectRoot(path)
	cfg.trust = gate.trust
	cfg.untrustedLeaves = untrustedLeaves
	cfg.userPatchDir = !layers.projectSets(patchDirPath)
	cfg.loaded = true
	if !gate.trust.Trusted {
		cfg.isolateCredentials(gate.isolated)
	}
	if gate.trust.Enforced && (!gate.trust.Trusted || gate.trust.Hash == "") {
		for _, block := range layers.broughtEndpoints() {
			cfg.keepToOwnEndpoint(block)
			if !gate.trust.Trusted {
				cfg.holdExtraBody(block)
			}
		}
	}

	// Credentials named as ${VAR} resolve here, before Validate reads the
	// endpoints and before llmauth attaches a token source to them.
	cfg.configDir = filepath.Dir(path)
	if err := cfg.settle(envLookup(cfg.configDir), func() error { return cfg.noteUserKeys(layers) }); err != nil {
		return nil, err
	}

	if gate.trust.Trusted && layers.mcpJSON != nil {
		fromMCPJSON, err := parseMCPJSON(layers.mcpJSON)
		if err != nil {
			return nil, err
		}
		cfg.mcpJSONNames = map[string]bool{}
		for _, s := range fromMCPJSON {
			cfg.mcpJSONNames[s.Name] = true
		}
		cfg.MCP.Servers = MergeMCPServers(cfg.MCP.Servers, fromMCPJSON)
	}

	if err := cfg.Validate(); err != nil && !layers.unchecked {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	// Provider resolution happens in five different places (here, plus four
	// in internal/core); attaching the token source once, at load, is what
	// keeps the sixth from being forgotten. LLMConfig travels by value and
	// the function field copies with it, so every downstream resolution and
	// every llm.NewClient call inherits it untouched.
	// A login is the provider's, whichever of its blocks it is asked from.
	if err := llmauth.Attach(context.Background(), cmp.Or(strings.TrimSpace(cfg.LLM.Provider), "llm"), &cfg.LLM); err != nil {
		return nil, err
	}
	for name, p := range cfg.Providers {
		if err := llmauth.Attach(context.Background(), name, &p); err != nil {
			return nil, err
		}
		cfg.Providers[name] = p // ranging over a map yields copies
	}
	// llm goes by the auth block and the extra_body of the provider it names,
	// as it does by its key: a switch to that provider leaves no copy of them in
	// the file. The login is the provider's too, stored under its name.
	cfg.borrow()

	routing, err := LoadOrchestraRouting(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if routing != nil {
		if err := routing.Validate(cfg.Providers); err != nil && !layers.unchecked {
			return nil, err
		}
		cfg.Routing = routing
	}

	cfg.fileText, cfg.layers = layers.projectData, layers
	cfg.elsewhere = elsewhereTexts(layers)
	if err := cfg.keepLoaded(layers); err != nil {
		return nil, err
	}
	if layers.asked {
		return &cfg, nil
	}
	if cfg.base, err = cfg.form(path); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Trust reports whether the workspace's own settings are in effect and, if
// not, which of them Load left out.
func (c *ProjectConfig) Trust() WorkspaceTrust {
	if c == nil {
		return WorkspaceTrust{}
	}
	return c.trust
}

// CheckSave says why SaveKeysOut would refuse to write cfg at path, or why the
// file it would write would not load;
// nil when it would, and when the fault was there without the change: it is not
// the save's. A reason that comes from another layer names it. Nothing is
// written.
func CheckSave(path string, cfg *ProjectConfig) error {
	existing, err := readSavable(path)
	if err != nil {
		return err
	}
	// Rendering records on the config what it was asked to write.
	cfg = cfg.Clone()
	if err := cfg.KeepCredentials(); err != nil {
		return fmt.Errorf("config not saved: %w", err)
	}
	now := readFiles(path)
	data, _, err := planKeysOut(path, existing, now, cfg)
	if err != nil {
		return err
	}
	layers := now.layers
	if now.err != nil {
		return nil
	}
	after := loadFaults(path, layers, data, "")
	if len(after) == 0 {
		return nil
	}
	was := loadFaults(path, layers, nil, "")
	if cfg.base != nil {
		// The fault may be another file's, met once the change has mended the
		// one before it: the unchanged settings would fail over it as well.
		unchanged, err := yaml.Marshal(cfg.base.values)
		if err != nil {
			return err
		}
		was = append(was, loadFaults(path, layers, unchanged, "")...)
	}
	fault := firstNewFault(was, after)
	if fault == nil {
		return nil
	}
	for _, name := range layerNames {
		if strings.Contains(fault.Error(), name) {
			break
		}
		if firstNewFault(loadFaults(path, layers, data, name), []error{fault}) != nil {
			return fmt.Errorf("with %s: %w", name, fault)
		}
	}
	return fault
}

// NewFault is the first fault now has that was did not, nil when a change
// brought none.
func NewFault(was, now *ProjectConfig) error {
	return firstNewFault(was.faults(), now.faults())
}

func firstNewFault(was, now []error) error {
	for _, err := range now {
		if !slices.ContainsFunc(was, func(old error) bool { return sameReason(old, err) }) {
			return err
		}
	}
	return nil
}

// loadFaults is everything Load would refuse the layers for; see loadLayers
// for next and without. One a layer cannot be read over is the only one seen.
func loadFaults(path string, layers configLayers, next []byte, without string) []error {
	layers.unchecked, layers.asked = true, true
	cfg, err := loadLayers(path, layers, next, without)
	if err != nil {
		return []error{err}
	}
	var out []error
	for _, err := range cfg.faults() {
		out = append(out, fmt.Errorf("invalid config: %w", err))
	}
	if cfg.Routing != nil {
		if err := cfg.Routing.Validate(cfg.Providers); err != nil {
			out = append(out, err)
		}
	}
	return out
}

// Save saves configuration to file.
//
// The write is atomic (temp file → fsync → rename): .orchestra.yml is shared
// by every frontend (TUI, VS Code extension, CLI), so a crash or a concurrent
// reader must never observe a half-written config — that would lose all
// user settings at once.
//
// Into a file that is there goes what was changed on cfg since it was loaded
// (or since Edit) and nothing else: what somebody wrote into it meanwhile stays
// theirs, byte for byte, and what other layers hold stays in them. A value
// changed both there and here takes this save's: it is the later act.
//
// A file that does not parse is left alone, and the save is an error: somebody
// is in the middle of editing it.
func Save(path string, cfg *ProjectConfig) error { return save(path, cfg, false) }

// save is Save, or SaveKeysOut with keysOut. It is refused before anything is
// written, the keys included, or not at all.
func save(path string, cfg *ProjectConfig, keysOut bool) error {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Serialise writers across processes (TUI core + extension core on the
	// same project): concurrent load→modify→Save cycles silently drop each
	// other's changes without this.
	unlock := acquireFileLock(path)
	defer unlock()

	existing, err := readSavable(path)
	if err != nil {
		return err
	}

	if err := cfg.KeepCredentials(); err != nil {
		return fmt.Errorf("config not saved: %w", err)
	}
	now := readFiles(path)
	before := now.layers
	// The layers are vouched for only as the change was made over them: bytes
	// that came between the two reads are nobody's word.
	vouch := now.err == nil && bytes.Equal(before.projectData, existing) && before.savedByUser(cfg)

	var data []byte
	var vars []envVar
	refs := cfg.envRefs
	if keysOut {
		data, vars, err = planKeysOut(path, existing, now, cfg)
	} else {
		data, err = planSave(path, existing, now, cfg)
	}
	if err != nil {
		return err
	}
	for _, v := range vars {
		if err := UpsertEnvVar(cfg.envFileDir(), v.name, v.key); err != nil {
			cfg.envRefs = refs
			return fmt.Errorf("store the API key in %s: %w", EnvFileName, err)
		}
	}

	// fsutil's write retries the rename: on Windows it fails for a moment
	// while an antivirus scan or a reader holds the file — the config written
	// just before is the one most likely to be scanned — and a single attempt
	// turned that into a failed save.
	if existing == nil || !bytes.Equal(data, existing) {
		if err := fsutil.AtomicWriteFile(path, data, 0o600); err != nil {
			return fmt.Errorf("failed to replace config file: %w", err)
		}
	}
	whole := cfg.savesWhole(path, existing)
	cfg.noteSaved(path, existing, data, whole)
	if err := cfg.saved(path, whole); err != nil {
		return err
	}
	if vouch {
		hash, vouched, err := before.trustWithProject(data)
		if err != nil {
			return fmt.Errorf("config saved, but recording it as trusted failed: %w", err)
		}
		if vouched {
			cfg.trust.Hash = hash // the next save starts from here
		}
	}
	return nil
}

// renderForSave is the whole config as it may be written to path, where no
// config of its own is known (planWhole): marshalled, with project_root in the
// file's own spelling and every key owned by another file masked back.
func renderForSave(path string, cfg *ProjectConfig) ([]byte, error) {
	out := *cfg
	// A ${VAR} the config named is what goes back on disk, never the secret it
	// resolved to at load: otherwise the first setting the UI saves commits the
	// key along with it.
	out.restoreEnvRefs()
	out.dropInheritedKeys()
	out.dropKeptDenies()
	out.ProjectRoot = cfg.rootSpelledFor(path)
	data, err := yaml.Marshal(&out)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}
	data, err = maskLocalOverlay(path, data)
	if err != nil {
		return nil, err
	}
	// Same reasoning one layer down: values inherited from ~/.orchestra/config.yml
	// are owned by that file and must not be written into the committed config.
	data, err = maskGlobalConfig(path, data, cfg.loaded)
	if err != nil {
		return nil, err
	}
	// Same reasoning again: mcp.servers entries Load() merged in from
	// .mcp.json are owned by that file, not this one.
	data, err = maskMCPJSONServers(path, data, cfg.mcpJSONNames)
	if err != nil {
		return nil, err
	}
	// Settings an untrusted workspace's Load left out are still the file's:
	// saving another setting must not delete them.
	return restoreUntrustedLeaves(path, data, cfg.untrustedLeaves)
}

func (c *ProjectConfig) applyDefaults() {
	// vNext limits: inherit legacy context_limit_kb if limits.context_kb is missing.
	if c.Limits.ContextKB <= 0 && c.ContextLimit > 0 {
		c.Limits.ContextKB = c.ContextLimit
	}
	if c.Limits.ContextKB <= 0 {
		c.Limits.ContextKB = 128
	}
	// Keep legacy field in sync so old code paths still work.
	if c.ContextLimit <= 0 {
		c.ContextLimit = c.Limits.ContextKB
	}
	if c.Limits.MaxFiles <= 0 {
		c.Limits.MaxFiles = 30
	}
	if c.Limits.MaxBytesPerFile <= 0 {
		c.Limits.MaxBytesPerFile = 200 * 1024
	}

	// Exec defaults
	if c.Exec.TimeoutS <= 0 {
		c.Exec.TimeoutS = 30
	}
	if c.Exec.OutputLimitKB <= 0 {
		c.Exec.OutputLimitKB = 100
	}
	// Default confirm=true unless explicitly set.
	if c.Exec.Confirm == nil {
		c.Exec.Confirm = boolPtr(true)
	}

	// Hooks defaults
	if c.Hooks.TimeoutMS <= 0 {
		c.Hooks.TimeoutMS = 5000
	}

	// Web defaults
	if c.Web.Confirm == nil {
		c.Web.Confirm = boolPtr(true)
	}
	if c.Web.FetchTimeoutS <= 0 {
		c.Web.FetchTimeoutS = 30
	}
	if c.Web.MaxContentBytes <= 0 {
		c.Web.MaxContentBytes = 512 * 1024
	}

	// LLM defaults
	if c.LLM.TimeoutS <= 0 {
		c.LLM.TimeoutS = 600
	}

	// Agent defaults (tuned for local models).
	if c.Agent.MaxSteps <= 0 {
		c.Agent.MaxSteps = 128
	}
	// Retry limits: 0 leaves provider-aware FillRetryLimits at launch/RPC.
	// Compact: 0 → auto (window-derived); negative → disabled (stored as -1).
	if c.Agent.CompactThresholdPct < 0 {
		// Keep the "disabled" intent distinguishable from 0 = auto.
		c.Agent.CompactThresholdPct = -1
	}

	// Apply output defaults.
	if c.Apply.Output == "" {
		c.Apply.Output = ApplyOutputDisk
	}
	if c.Apply.PatchDir == "" {
		c.Apply.PatchDir = ".orchestra/patches"
	}
	if c.Retention.Sessions == 0 {
		c.Retention.Sessions = DefaultRetentionSessions
	}
	if c.Retention.Patches == 0 {
		c.Retention.Patches = DefaultRetentionPatches
	}
}

func boolPtr(v bool) *bool { return &v }

func intPtr(v int) *int { return &v }

// resolveProjectRoot makes ProjectRoot absolute, relative to the directory
// the config file is in. That is what a relative project_root means to anyone
// reading the file — `orchestra init` writes "." for "this folder" — and it is
// not what filepath.Abs does with it later: that resolves against the
// process's working directory, which for a core started by `orchestra web` or
// the desktop shell is wherever that process happened to start. Every
// consumer of ProjectRoot — the tools' root, the CKG database, the project
// id, the memory notes — then landed in that directory instead of the
// project's.
func (c *ProjectConfig) resolveProjectRoot(configPath string) {
	raw := strings.TrimSpace(c.ProjectRoot)
	if raw == "" || filepath.IsAbs(raw) {
		return
	}
	dir := filepath.Dir(configPath)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	c.projectRootSpelling = raw
	c.ProjectRoot = resolveRootSpelling(dir, raw)
}

// resolveRootSpelling is the one way a relative project_root is turned into
// a path, used by Load and, to recognise an unchanged root, by Save.
func resolveRootSpelling(dir, spelling string) string {
	return filepath.Clean(filepath.Join(dir, filepath.FromSlash(spelling)))
}

func sameRootPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Validate validates the configuration
func (c *ProjectConfig) Validate() error { return firstFault(c.faults()) }

func firstFault(faults []error) error {
	if len(faults) == 0 {
		return nil
	}
	return faults[0]
}

// faults is everything that is wrong with the configuration: a save that mends
// one fault is not refused for another that was behind it.
func (c *ProjectConfig) faults() []error {
	var out []error
	fail := func(format string, args ...any) { out = append(out, fmt.Errorf(format, args...)) }
	if c.ProjectRoot == "" {
		fail("project_root is required")
	}

	// No model is a project whose model has not been picked yet, not a
	// broken one: it loads, and a turn asks for the pick. A model with no
	// endpoint to send it to is broken.
	if c.LLM.Model != "" && c.LLM.APIBase == "" {
		if p := strings.TrimSpace(c.LLM.Provider); c.unnamed != "" {
			fail("llm.api_base is required: %s", c.nameFirst())
		} else if p != "" {
			fail("llm.api_base is required: no file has an address for the provider %q, and it has no default", p)
		} else {
			fail("llm.api_base is required")
		}
	}
	if c.LLM.TimeoutS <= 0 {
		fail("llm.timeout_s must be > 0")
	}

	if c.ContextLimit <= 0 {
		fail("context_limit_kb must be greater than 0")
	}
	if ep := strings.TrimSpace(c.Telemetry.OTLPEndpoint); ep != "" {
		u, err := neturl.Parse(ep)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fail("telemetry.otlp_endpoint must be an http(s) URL, got %q", ep)
		}
	}

	if c.Limits.ContextKB <= 0 {
		fail("limits.context_kb must be greater than 0")
	}
	if c.Limits.MaxFiles < 0 {
		fail("limits.max_files must be >= 0")
	}
	if c.Limits.MaxBytesPerFile < 0 {
		fail("limits.max_bytes_per_file must be >= 0")
	}

	if c.Exec.TimeoutS <= 0 {
		fail("exec.timeout_s must be > 0")
	}
	if c.Exec.OutputLimitKB <= 0 {
		fail("exec.output_limit_kb must be > 0")
	}

	out = append(out, c.validateAgents()...)
	out = append(out, c.validateOrchestra()...)
	out = append(out, c.validateArchitecture()...)
	if err := c.validateAgency(); err != nil {
		out = append(out, err)
	}
	if err := c.validateAutoRouter(); err != nil {
		out = append(out, err)
	}

	out = append(out, c.validateMCP()...)

	if err := c.validateLSP(); err != nil {
		out = append(out, err)
	}

	switch strings.ToLower(strings.TrimSpace(c.Apply.Output)) {
	case "", ApplyOutputDisk, ApplyOutputPatch:
		// ok (empty normalised in applyDefaults)
	default:
		fail("apply.output must be %q or %q, got %q", ApplyOutputDisk, ApplyOutputPatch, c.Apply.Output)
	}
	switch strings.ToLower(strings.TrimSpace(c.Agent.Profile)) {
	case "", "fast", "precision":
		// ok
	default:
		fail("agent.profile must be empty, \"fast\", or \"precision\", got %q", c.Agent.Profile)
	}

	if err := c.validateMemory(); err != nil {
		out = append(out, err)
	}

	return out
}

// validateMCP enforces MCP server-name invariants used by routing.
// H12 in audit ledger: a server name containing `:` produces a tool name
// like `mcp:foo:bar:baz` which `parseMCPToolName` splits as server=foo
// tool=bar:baz, then findClient("foo") returns nil and every call fails.
// Duplicate names silently make the second server's tools unroutable.
func (c *ProjectConfig) validateMCP() (out []error) {
	seen := map[string]bool{}
	for i, srv := range c.MCP.Servers {
		name := strings.TrimSpace(srv.Name)
		if name == "" {
			out = append(out, fmt.Errorf("mcp.servers[%d]: name is required", i))
		}
		if strings.Contains(name, ":") {
			out = append(out, fmt.Errorf("mcp.servers[%d]: name %q must not contain ':' (tool routing splits on ':')", i, name))
		}
		if seen[name] {
			out = append(out, fmt.Errorf("mcp.servers[%d]: duplicate name %q (each MCP server name must be unique within the project)", i, name))
		}
		seen[name] = true
		if err := validateMCPTransport(i, name, srv); err != nil {
			out = append(out, err)
		}
	}
	return out
}

// validateMCPTransport enforces exactly one transport per server and rejects
// URLs we cannot safely speak to.
//
// The "neither" case used to be invisible: the manager skipped every server
// without a command, so a typo'd key meant the server simply never appeared
// and nothing reported it.
func validateMCPTransport(i int, name string, srv MCPServerConfig) error {
	url := strings.TrimSpace(srv.URL)
	hasCommand := len(srv.Command) > 0

	if srv.OAuth != nil {
		if strings.TrimSpace(srv.BearerTokenEnv) != "" {
			return fmt.Errorf("mcp.servers[%d] (%q): set either oauth or bearer_token_env, not both", i, name)
		}
		if hasCommand || url == "" {
			return fmt.Errorf("mcp.servers[%d] (%q): oauth requires url (a remote server) — stdio servers have no HTTP requests to authorize", i, name)
		}
	}

	switch {
	case hasCommand && url != "":
		return fmt.Errorf("mcp.servers[%d] (%q): set either command (stdio) or url (remote), not both", i, name)
	case !hasCommand && url == "":
		return fmt.Errorf("mcp.servers[%d] (%q): needs a transport — set command for a local server or url for a remote one", i, name)
	case url == "":
		return nil
	}

	parsed, err := neturl.Parse(url)
	if err != nil {
		return fmt.Errorf("mcp.servers[%d] (%q): url is not parseable: %w", i, name, err)
	}
	switch parsed.Scheme {
	case "https":
		return nil
	case "http":
		if srv.AllowInsecureHTTP || isLoopbackHost(parsed.Hostname()) {
			return nil
		}
		return fmt.Errorf("mcp.servers[%d] (%q): plaintext http to %q would send the bearer token in the clear — use https, or set allow_insecure_http: true if you mean it",
			i, name, parsed.Host)
	default:
		return fmt.Errorf("mcp.servers[%d] (%q): url scheme %q is not supported (http or https)", i, name, parsed.Scheme)
	}
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// ValidateMCPOnly validates mcp.servers without loading the full config.
func (c *ProjectConfig) ValidateMCPOnly() error {
	if c == nil {
		return nil
	}
	return firstFault(c.validateMCP())
}

func (c *ProjectConfig) validateLSP() error {
	v := strings.ToLower(strings.TrimSpace(c.LSP.AutoInstall))
	switch v {
	case "", "ask", "true", "false", "yes", "no", "1", "0", "always", "never", "off":
		return nil
	default:
		return fmt.Errorf("lsp.auto_install must be ask, true, or false, got %q", c.LSP.AutoInstall)
	}
}

func (c *ProjectConfig) validateOrchestra() (out []error) {
	o := c.Orchestra
	if o.Planner.Provider != "" {
		if _, ok := c.Providers[o.Planner.Provider]; !ok {
			out = append(out, fmt.Errorf("orchestra.planner.provider %q not defined in providers", o.Planner.Provider))
		}
	}
	seen := map[string]bool{}
	for i, t := range o.Tiers {
		name := strings.TrimSpace(t.Name)
		if name == "" {
			out = append(out, fmt.Errorf("orchestra.tiers[%d]: name is required", i))
		}
		key := strings.ToLower(name)
		if seen[key] {
			out = append(out, fmt.Errorf("orchestra.tiers: duplicate name %q", name))
		}
		seen[key] = true
		if t.Provider != "" {
			if _, ok := c.Providers[t.Provider]; !ok {
				out = append(out, fmt.Errorf("orchestra.tiers[%d] (%q): provider %q not defined in providers", i, name, t.Provider))
			}
		}
	}
	if def := strings.TrimSpace(o.DefaultTier); def != "" && len(o.Tiers) > 0 {
		if o.FindTier(def) == nil {
			out = append(out, fmt.Errorf("orchestra.default_tier %q not found in tiers", def))
		}
	}
	switch o.ResolvedPhaseEnforcement() {
	case "strict", "prompt_only":
	default:
		out = append(out, fmt.Errorf("orchestra.phase_enforcement must be strict or prompt_only, got %q", o.PhaseEnforcement))
	}
	for k, v := range o.Gates {
		switch k {
		case GateGitCommit, GateGitPush, GateContractFreeze:
		default:
			out = append(out, fmt.Errorf("orchestra.gates: unknown gate %q (known: %s, %s, %s)", k, GateGitCommit, GateGitPush, GateContractFreeze))
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "required", "off":
		default:
			out = append(out, fmt.Errorf("orchestra.gates.%s must be required or off, got %q", k, v))
		}
	}
	return out
}

func (c *ProjectConfig) validateAutoRouter() error {
	if c.AutoRouter.Provider == "" {
		return nil
	}
	if _, ok := c.Providers[c.AutoRouter.Provider]; !ok {
		return fmt.Errorf("auto_router.provider %q not defined in providers", c.AutoRouter.Provider)
	}
	return nil
}

// IsBuiltInMode reports whether name is a reserved built-in agent mode.
// Reserved means "a custom agent or skill may not take this name" — it covers
// child-only and internal modes too.
func IsBuiltInMode(name string) bool {
	_, ok := roles.Lookup(name)
	return ok
}

// CheckSkillNameFree reports whether a skill may run under this name.
//
// A name identifies a role, and a project has three doors into one: a
// built-in mode, an entry in agents:, and a skill file. The guards used to sit
// on the doors rather than on the name — `orchestra apply --skill reviewer`
// refused a clash with agents:, while skill_invoke and the RPC skill.invoke
// behind the TUI's /skill ran the same shadowing skill without a word, so
// which role a project got depended on how it was asked for.
//
// A nil config checks the built-in modes only: those are reserved everywhere.
func (c *ProjectConfig) CheckSkillNameFree(name string) error {
	if IsBuiltInMode(name) {
		return fmt.Errorf("skill %q: name collides with a built-in agent mode", name)
	}
	if c != nil && c.FindAgent(name) != nil {
		return fmt.Errorf("skill %q: name collides with an entry in agents: in .orchestra.yml", name)
	}
	return nil
}

// BuiltInModeKind returns the mode's kind and whether it is built in at all.
func BuiltInModeKind(name string) (ModeKind, bool) {
	spec, ok := roles.Lookup(name)
	return spec.Kind, ok
}

// BuiltInModeNames returns reserved agent mode names (sorted).
func BuiltInModeNames() []string {
	var out []string
	for _, spec := range roles.All() {
		out = append(out, spec.Name)
	}
	sort.Strings(out)
	return out
}

// UserSelectableModeNames returns the modes a user may start directly (sorted).
func UserSelectableModeNames() []string {
	var out []string
	for _, spec := range roles.All() {
		if spec.Kind == ModeKindTopLevel {
			out = append(out, spec.Name)
		}
	}
	sort.Strings(out)
	return out
}

// ValidateAgentsOnly validates agents: without a full config reload.
func (c *ProjectConfig) ValidateAgentsOnly() error {
	if c == nil {
		return nil
	}
	return firstFault(c.validateAgents())
}

// validateAgents checks all AgentDefinition entries for correctness.
func (c *ProjectConfig) validateAgents() (out []error) {
	seen := make(map[string]bool, len(c.Agents))
	for i, a := range c.Agents {
		if a.Name == "" {
			out = append(out, fmt.Errorf("agents[%d]: name is required", i))
		}
		if IsBuiltInMode(a.Name) {
			out = append(out, fmt.Errorf("agents[%d]: name %q collides with a built-in agent mode", i, a.Name))
		}
		if seen[a.Name] {
			out = append(out, fmt.Errorf("agents[%d]: duplicate agent name %q", i, a.Name))
		}
		seen[a.Name] = true

		// Tools == nil → inherit; len == 0 → programmer error (useless agent).
		if a.Tools != nil && len(a.Tools) == 0 {
			out = append(out, fmt.Errorf("agents[%d] (%q): tools list is empty; omit the field to inherit the build toolset", i, a.Name))
		}
		for _, t := range a.Tools {
			if !ValidAgentTool(t) {
				out = append(out, fmt.Errorf("agents[%d] (%q): unknown tool name %q", i, a.Name, t))
			}
		}

		// Validate provider reference exists in providers: map.
		if a.Provider != "" {
			if _, ok := c.Providers[a.Provider]; !ok {
				out = append(out, fmt.Errorf("agent %q: provider %q not defined in providers", a.Name, a.Provider))
			}
		}
		if b := strings.TrimSpace(a.Base); b != "" && !IsSpawnableRole(b) {
			out = append(out, fmt.Errorf("agents[%d] (%q): base %q is not a role that can run as a subagent (explore, ask, debug, architecture, general, worker, verifier, product, documentation, scout)", i, a.Name, b))
		}
		if a.MaxSteps < 0 {
			out = append(out, fmt.Errorf("agents[%d] (%q): max_steps must be >= 0", i, a.Name))
		}
	}
	return out
}
